package roles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Legacy import surface. internal/legacyroles carries role holders of the
// previous app into this one; it needs a few things from the engine and
// nothing else: the parent–child placement rule, a way to open an ordinary
// request (pending for the upline, or approved on the spot when the operator
// chose so), and a way to undo exactly what it did.

// LegacyIdemPrefix marks requests opened by the legacy import. Everything
// about them is a regular application except the face check: the old app
// vouched for these members, and an imported member whose role requires a
// verified face would otherwise be impossible to approve.
const LegacyIdemPrefix = "legacy:"

func isLegacyRequest(r store.RoleRequest) bool {
	return strings.HasPrefix(r.IdempotencyKey, LegacyIdemPrefix)
}

// PlacementAllowed reports whether a `role` membership may sit directly
// under a `parentRole` membership (nil = top of the tree). Same rule the
// engine applies at open and at approval.
func (s *Service) PlacementAllowed(role store.Role, parentRole *store.Role) error {
	return placementAllowed(role, parentRole, s.roleTitle)
}

// LegacyPlacement is one imported member to place.
type LegacyPlacement struct {
	SubjectID int64
	RoleID    int16
	ParentID  int64 // upline membership; 0 = top of the tree
	Idem      string
	Note      string
	// ApproveNow places the member immediately instead of leaving the
	// request with the upline. ApprovedBy is the operator who chose that
	// mode in the dashboard; they are recorded as the approver (0 = system).
	ApproveNow bool
	ApprovedBy int64
}

// OpenLegacyPlacement opens an apply-kind request for the subject in the
// role under the upline, on the subject's own behalf. The role's application
// form and face gate are skipped by construction; every other guard (active
// role, active user, allowed placement, already a member, blocked, one open
// request per person+role) runs as usual.
//
// Without ApproveNow the request stays pending and the upline gets the same
// "Approval needed" notice as for any application. With it, the request is
// created and approved in one transaction through the engine's own approval
// path (same re-validation, membership creation, audit and "Role approved"
// notice); the upline is not asked.
func (s *Service) OpenLegacyPlacement(ctx context.Context, in LegacyPlacement) (RequestView, error) {
	role, ok := s.ref.RoleByID(in.RoleID)
	if !ok {
		return RequestView{}, errNoRole
	}
	idem := in.Idem
	if !strings.HasPrefix(idem, LegacyIdemPrefix) {
		idem = LegacyIdemPrefix + idem
	}
	p := placement{
		kind: store.RequestApply, subjectID: in.SubjectID, role: role, parentID: in.ParentID,
		note: in.Note, form: json.RawMessage(`{}`), idem: idem,
	}
	if !in.ApproveNow {
		return s.openPlacement(ctx, Actor{UserID: in.SubjectID}, p)
	}
	return s.openLegacyApproved(ctx, p, Actor{UserID: in.ApprovedBy})
}

// openLegacyApproved creates the request and approves it in one transaction.
// executeApproval repeats every placement guard against current state, so no
// check is skipped by not going through openPlacement first; what is skipped
// is only the upline's consent, which the operator gave for the whole role.
func (s *Service) openLegacyApproved(ctx context.Context, p placement, approver Actor) (RequestView, error) {
	subject := Actor{UserID: p.subjectID}
	req := store.RoleRequest{
		ID: s.ids(), Kind: p.kind, SubjectUserID: p.subjectID, RoleID: p.role.ID, ParentID: p.parentID,
		Note: push160(p.note), FormData: p.form, RequestedBy: p.subjectID,
		ExpiresAt: s.requestTTL(p.role), IdempotencyKey: p.idem,
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return RequestView{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)

	created, err := s.st.CreateRequestTx(ctx, tx, req)
	if errors.Is(err, store.ErrDuplicateRequest) {
		return RequestView{}, httpx.E(http.StatusConflict, "request_open", "There is already a pending request for this person and role.")
	}
	if err != nil {
		return RequestView{}, wrap("create request", err)
	}
	if created.ID == req.ID {
		if err := s.audit(ctx, tx, subject.UserID, created.SubjectUserID, "request.open", store.AuditRequest, created.ID, created.ID, nil, created); err != nil {
			return RequestView{}, wrap("audit", err)
		}
	}
	decided := created
	approved := false
	switch created.Status {
	case store.RequestApproved: // idempotent replay of an earlier pass
	case store.RequestPending:
		decided, err = s.executeApproval(ctx, tx, approver, created, "Imported from the previous app; placed by the import.")
		if err != nil {
			return RequestView{}, err
		}
		approved = true
	default:
		return RequestView{}, httpx.E(http.StatusConflict, "already_decided", "This request is "+statusLabels[created.Status]+".")
	}
	if err := tx.Commit(ctx); err != nil {
		return RequestView{}, wrap("commit", err)
	}
	if approved {
		s.afterApproval(ctx, decided)
	}
	views, err := s.requestViews(ctx, subject, []store.RoleRequest{decided})
	if err != nil {
		return RequestView{}, err
	}
	return views[0], nil
}

// RevertLegacyPlacement undoes what the import did for one request and
// nothing else. A still-pending request is cancelled; an approved one has the
// membership it created revoked, with that membership's own children moved
// up to its upline so nobody loses their place. Refuses requests the import
// did not open, and memberships the request did not create.
func (s *Service) RevertLegacyPlacement(ctx context.Context, requestID, actorID int64) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return wrap("begin", err)
	}
	defer tx.Rollback(ctx)

	req, err := s.st.LockRequestTx(ctx, tx, requestID)
	if errors.Is(err, store.ErrNotFound) {
		return errNoRequest
	}
	if err != nil {
		return wrap("lock", err)
	}
	if !isLegacyRequest(req) {
		return httpx.E(http.StatusForbidden, "not_legacy", "That request was not opened by the import.")
	}
	const reason = "Legacy import reverted"

	switch req.Status {
	case store.RequestPending:
		decided, err := s.st.DecideRequestTx(ctx, tx, req.ID, req.Version, store.RequestCancelled, actorID, reason)
		if err != nil {
			return wrap("cancel", err)
		}
		if err := s.audit(ctx, tx, actorID, req.SubjectUserID, "request.cancel", store.AuditRequest, req.ID, req.ID, req, decided); err != nil {
			return wrap("audit", err)
		}
		return tx.Commit(ctx)

	case store.RequestApproved:
		m, err := s.st.LiveMembership(ctx, req.SubjectUserID, req.RoleID, req.ScopeType, req.ScopeID)
		if errors.Is(err, store.ErrNotFound) {
			return nil // already gone
		}
		if err != nil {
			return wrap("membership", err)
		}
		if m.RequestID != req.ID {
			return httpx.E(http.StatusConflict, "not_imported", "This membership was not created by the import.")
		}
		revoked, err := s.st.SetMembershipStatusTx(ctx, tx, m.ID,
			[]int16{store.MembershipActive, store.MembershipSuspended}, store.MembershipRevoked, reason)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		}
		if err != nil {
			return wrap("revoke", err)
		}
		children, err := s.st.DirectChildren(ctx, m.ID, s.settings.Int("roles.transfer_max_subtree", 200000))
		if err != nil {
			return wrap("children", err)
		}
		for _, cid := range children {
			if err := s.st.MoveSubtreeTx(ctx, tx, cid, m.ParentID); err != nil {
				return s.moveErr(err)
			}
		}
		if err := s.audit(ctx, tx, actorID, m.UserID, "membership.revoke", store.AuditMembership, m.ID, req.ID,
			map[string]int16{"status": m.Status}, map[string]any{"status": revoked.Status, "reason": reason}); err != nil {
			return wrap("audit", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return wrap("commit", err)
		}
		s.grants.Invalidate(m.UserID)
		s.notify(ctx, m.UserID, NoticeRoleChange, "Role removed",
			fmt.Sprintf("Your %s membership from the previous app was withdrawn.", s.roleBrief(m.RoleID).Title), req.ID)
		return nil
	}
	return nil // rejected / cancelled / expired: nothing to undo
}
