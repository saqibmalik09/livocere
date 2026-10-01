package roles

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// DelegateInput lends a subset of one membership's permissions downward.
type DelegateInput struct {
	FromMembershipID int64
	ToMembershipID   int64
	PermissionSlugs  []string
	Reach            int16
	ExpiresAt        *time.Time
}

// Delegate creates a bounded delegation. Rules: the delegator must hold
// memberships.delegate on the source node, own it, and hold every delegated
// permission there with reach ≥ the delegated reach; the target must be a
// descendant; memberships.delegate itself is never delegable; one hop only.
func (s *Service) Delegate(ctx context.Context, a Actor, in DelegateInput) (store.Delegation, error) {
	from, ok := a.Grants.Membership(in.FromMembershipID)
	if !ok {
		return store.Delegation{}, httpx.E(http.StatusForbidden, "not_your_membership", "You can only delegate from your own membership.")
	}
	if from.Reach(mustPerm(a, "memberships.delegate")) < store.ReachSelf && !a.Grants.Platform("memberships.delegate") {
		return store.Delegation{}, errForbidden
	}
	if in.ToMembershipID == in.FromMembershipID {
		return store.Delegation{}, httpx.E(http.StatusBadRequest, "invalid_target", "Pick a downline membership.")
	}
	inside, err := s.st.IsAncestor(ctx, []int64{in.FromMembershipID}, in.ToMembershipID, wholeTree)
	if err != nil {
		return store.Delegation{}, wrap("tree", err)
	}
	if !inside {
		return store.Delegation{}, httpx.E(http.StatusUnprocessableEntity, "not_downline", "Delegations only flow to your own downline.")
	}
	target, err := s.st.GetMembership(ctx, in.ToMembershipID)
	if err != nil {
		return store.Delegation{}, errNoMember
	}
	if target.Status != store.MembershipActive {
		return store.Delegation{}, httpx.E(http.StatusConflict, "target_inactive", "That membership is not active.")
	}
	reach := in.Reach
	if reach < store.ReachSelf || reach > store.ReachDescendants {
		return store.Delegation{}, httpx.E(http.StatusBadRequest, "invalid_reach", "Reach must be self, direct or descendants.")
	}
	if len(in.PermissionSlugs) == 0 || len(in.PermissionSlugs) > 32 {
		return store.Delegation{}, httpx.E(http.StatusBadRequest, "invalid_permissions", "Pick between 1 and 32 permissions.")
	}
	ids := make([]int16, 0, len(in.PermissionSlugs))
	for _, slug := range in.PermissionSlugs {
		slug = strings.TrimSpace(slug)
		if slug == "memberships.delegate" {
			return store.Delegation{}, httpx.E(http.StatusForbidden, "not_delegable", "Delegation rights cannot be delegated.")
		}
		p, ok := s.ref.PermissionBySlug(slug)
		if !ok {
			return store.Delegation{}, httpx.E(http.StatusBadRequest, "unknown_permission", "Unknown permission: "+slug)
		}
		held := from.Reach(p.ID)
		if a.Grants.Platform(slug) {
			held = store.ReachPlatform
		}
		if held < reach {
			return store.Delegation{}, httpx.E(http.StatusForbidden, "escalation", "You cannot delegate "+slug+" further than you hold it.")
		}
		ids = append(ids, p.ID)
	}
	if in.ExpiresAt != nil && in.ExpiresAt.Before(time.Now()) {
		return store.Delegation{}, httpx.E(http.StatusBadRequest, "invalid_expiry", "Expiry must be in the future.")
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.Delegation{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)
	d, err := s.st.CreateDelegationTx(ctx, tx, store.Delegation{
		ID: s.ids(), FromMembershipID: in.FromMembershipID, ToMembershipID: in.ToMembershipID,
		PermissionIDs: ids, Reach: reach, ExpiresAt: in.ExpiresAt, CreatedBy: a.UserID,
	})
	if err != nil {
		return store.Delegation{}, wrap("delegate", err)
	}
	if err := s.audit(ctx, tx, a.UserID, target.UserID, "delegation.create", store.AuditDelegation, d.ID, 0, nil, d); err != nil {
		return store.Delegation{}, wrap("audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return store.Delegation{}, wrap("commit", err)
	}
	s.grants.Invalidate(target.UserID)
	s.notify(ctx, target.UserID, NoticeRoleChange, "Permissions delegated to you",
		"Your upline delegated extra permissions to your membership. Open your roles to see them.", 0)
	return d, nil
}

// RevokeDelegation ends a delegation (the delegator or platform).
func (s *Service) RevokeDelegation(ctx context.Context, a Actor, id int64) (store.Delegation, error) {
	d, err := s.st.GetDelegation(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Delegation{}, httpx.E(http.StatusNotFound, "unknown_delegation", "That delegation does not exist.")
	}
	if err != nil {
		return store.Delegation{}, wrap("delegation", err)
	}
	if _, mine := a.Grants.Membership(d.FromMembershipID); !mine && !a.Grants.Platform("memberships.delegate") {
		return store.Delegation{}, errForbidden
	}
	target, _ := s.st.GetMembership(ctx, d.ToMembershipID)
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.Delegation{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)
	after, err := s.st.RevokeDelegationTx(ctx, tx, id)
	if errors.Is(err, store.ErrNotFound) {
		return d, nil // already revoked: idempotent
	}
	if err != nil {
		return store.Delegation{}, wrap("revoke delegation", err)
	}
	if err := s.audit(ctx, tx, a.UserID, target.UserID, "delegation.revoke", store.AuditDelegation, id, 0, d, after); err != nil {
		return store.Delegation{}, wrap("audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return store.Delegation{}, wrap("commit", err)
	}
	s.grants.Invalidate(target.UserID)
	return after, nil
}

// ListDelegations pages delegations issued from one of the actor's memberships.
func (s *Service) ListDelegations(ctx context.Context, a Actor, fromID int64, cursor string, limit int) ([]store.Delegation, string, error) {
	if _, mine := a.Grants.Membership(fromID); !mine && !a.Grants.Platform("memberships.delegate") {
		return nil, "", errForbidden
	}
	out, err := s.st.ListDelegationsFrom(ctx, fromID, parseCursor(cursor), limit)
	if err != nil {
		return nil, "", wrap("delegations", err)
	}
	return out, nextCursor(out, limit, func(d store.Delegation) int64 { return d.ID }), nil
}

// Audit pages the trail. Platform audit.view sees everything; otherwise only
// rows about a subject inside the actor's memberships.view scope.
func (s *Service) Audit(ctx context.Context, a Actor, q store.AuditQuery) ([]store.AuditEvent, string, error) {
	if !a.Grants.Platform("audit.view") {
		if q.SubjectID == 0 {
			return nil, "", errForbidden
		}
		org, err := s.UserOrganisation(ctx, a, q.SubjectID)
		if err != nil {
			return nil, "", err
		}
		if len(org.Memberships) == 0 {
			return nil, "", errForbidden
		}
		q.EntityID, q.ActorID = 0, 0
	}
	out, err := s.st.ListAudit(ctx, q)
	if err != nil {
		return nil, "", wrap("audit", err)
	}
	return out, nextCursor(out, q.Limit, func(e store.AuditEvent) int64 { return e.ID }), nil
}

func mustPerm(a Actor, slug string) int16 {
	id, _ := a.Grants.PermID(slug)
	return id
}
