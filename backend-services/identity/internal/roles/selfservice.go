package roles

// Member self-service: what a person may do about their own place in the
// tree, granted by the role's policy switches instead of engine permissions.
// Everything here fails closed — a missing role, a zero policy or a stale
// membership grants nothing — and every path re-checks ownership and status
// server-side, so the app's buttons are hints, never authority.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// policyOf is the live policy of a role; zero value (all off) when unknown.
func (s *Service) policyOf(roleID int16) store.RolePolicy {
	if r, ok := s.ref.RoleByID(roleID); ok {
		return r.Policy
	}
	return store.RolePolicy{}
}

// ownActiveSeat loads a membership and proves it is the caller's own, active
// one. 404 for strangers (existence is not leaked), 409 for ended seats.
func (s *Service) ownActiveSeat(ctx context.Context, a Actor, id int64) (store.Membership, error) {
	m, err := s.st.GetMembership(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return store.Membership{}, errNoMember
	}
	if err != nil {
		return store.Membership{}, wrap("membership", err)
	}
	if m.UserID != a.UserID {
		return store.Membership{}, errNoMember
	}
	if m.Status != store.MembershipActive {
		return store.Membership{}, httpx.E(http.StatusConflict, "not_active", "This membership is not active.")
	}
	return m, nil
}

// parentMayRemove reports whether the actor is the ACTIVE direct upline of m
// and their seat's role policy allows removing downlines. Used both when a
// removal is opened and when one is decided, so a policy switched off between
// the two kills the path.
func (s *Service) parentMayRemove(ctx context.Context, a Actor, m store.Membership) bool {
	if m.ParentID == 0 {
		return false
	}
	p, err := s.st.GetMembership(ctx, m.ParentID)
	if err != nil || p.UserID != a.UserID || p.Status != store.MembershipActive {
		return false
	}
	return s.policyOf(p.RoleID).Membership.RemoveDownline
}

// LeaveUpline detaches the caller's own membership from its upline. The role
// is kept and their downline moves with them; only the link up is cut. A
// reason is required and the old upline is informed. Deliberately not a
// request: leaving a team never waits for the consent of the team being left.
func (s *Service) LeaveUpline(ctx context.Context, a Actor, membershipID int64, reason string) (MembershipView, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return MembershipView{}, httpx.E(http.StatusBadRequest, "reason_required", "Tell your upline why you are leaving.")
	}
	m, err := s.ownActiveSeat(ctx, a, membershipID)
	if err != nil {
		return MembershipView{}, err
	}
	if m.ParentID == 0 {
		return MembershipView{}, httpx.E(http.StatusConflict, "no_upline", "This membership is already at the top of the tree.")
	}
	if !s.policyOf(m.RoleID).Membership.LeaveUpline {
		return MembershipView{}, httpx.E(http.StatusForbidden, "leave_closed", "This role does not allow leaving the upline.")
	}
	// The member's whole downline moves with them; the same cap that bounds
	// admin transfers bounds this rewrite.
	size, err := s.st.SubtreeSize(ctx, m.ID)
	if err != nil {
		return MembershipView{}, wrap("size", err)
	}
	if size+1 > int64(s.settings.Int("roles.transfer_max_subtree", 200000)) {
		return MembershipView{}, httpx.E(http.StatusUnprocessableEntity, "transfer_blocked", "Your downline exceeds the move limit. Contact support.")
	}
	// The old upline, read before the link is cut — it is who gets informed.
	upline, err := s.st.GetMembership(ctx, m.ParentID)
	if err != nil {
		return MembershipView{}, wrap("upline", err)
	}

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return MembershipView{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)
	if err := s.st.MoveSubtreeTx(ctx, tx, m.ID, 0); err != nil {
		return MembershipView{}, s.moveErr(err)
	}
	if err := s.audit(ctx, tx, a.UserID, a.UserID, "membership.leave_upline", store.AuditMembership, m.ID, 0,
		map[string]any{"parent_id": m.ParentID},
		map[string]any{"parent_id": 0, "reason": push160(reason)}); err != nil {
		return MembershipView{}, wrap("audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return MembershipView{}, wrap("commit", err)
	}

	// Reach trees changed on both sides of the cut link.
	s.grants.Invalidate(a.UserID)
	s.grants.Invalidate(upline.UserID)

	name := s.userName(ctx, a.UserID)
	if name == "" {
		name = "A member"
	}
	s.notify(ctx, upline.UserID, NoticeRoleChange, "Member left your team",
		fmt.Sprintf("%s left your %s team. Reason: %s", name, s.roleBrief(m.RoleID).Title, reason), 0)

	row, err := s.st.GetMembershipRow(ctx, m.ID)
	if err != nil {
		return MembershipView{}, wrap("reload", err)
	}
	return s.membershipView(row), nil
}

// ShiftUplineInput is a member's own ask to move under a new upline,
// identified by that upline's referral code — the one handle members already
// share. Never a silent move: the new upline approves or rejects.
type ShiftUplineInput struct {
	MembershipID   int64
	ReferralCode   string
	Note           string
	IdempotencyKey string
}

// ShiftUpline opens a transfer of the caller's own membership to a new
// upline. The destination's owner decides it (consent to receive); placement,
// cycle and size rules are checked here and re-checked at approval.
func (s *Service) ShiftUpline(ctx context.Context, a Actor, in ShiftUplineInput) (RequestView, error) {
	m, err := s.ownActiveSeat(ctx, a, in.MembershipID)
	if err != nil {
		return RequestView{}, err
	}
	role, ok := s.ref.RoleByID(m.RoleID)
	if !ok {
		return RequestView{}, errNoRole
	}
	if !role.Policy.Membership.ShiftUpline {
		return RequestView{}, httpx.E(http.StatusForbidden, "shift_closed", "This role does not allow moving to another upline.")
	}
	code := strings.TrimSpace(in.ReferralCode)
	if code == "" {
		return RequestView{}, httpx.E(http.StatusBadRequest, "code_required", "Enter the new upline's referral code.")
	}
	info, err := s.LookupCode(ctx, code) // resolves to an ACTIVE membership or refuses
	if err != nil {
		return RequestView{}, err
	}
	dest := info.Membership.ID
	switch {
	case info.Owner.ID == a.UserID:
		return RequestView{}, httpx.E(http.StatusBadRequest, "own_code", "You cannot move under your own code.")
	case dest == m.ParentID:
		return RequestView{}, httpx.E(http.StatusConflict, "already_under", "You are already under that upline.")
	}
	// Structural rules are the same ones an admin transfer obeys.
	destRole, ok := s.ref.RoleByID(info.Membership.Role.ID)
	if !ok {
		return RequestView{}, errNoRole
	}
	if err := placementAllowed(role, &destRole, s.roleTitle); err != nil {
		return RequestView{}, err
	}
	inside, err := s.st.IsAncestor(ctx, []int64{m.ID}, dest, wholeTree)
	if err != nil {
		return RequestView{}, wrap("cycle check", err)
	}
	if inside {
		return RequestView{}, httpx.E(http.StatusUnprocessableEntity, "cycle", "That upline is inside your own downline.")
	}
	size, err := s.st.SubtreeSize(ctx, m.ID)
	if err != nil {
		return RequestView{}, wrap("size", err)
	}
	if size+1 > int64(s.settings.Int("roles.transfer_max_subtree", 200000)) {
		return RequestView{}, httpx.E(http.StatusUnprocessableEntity, "transfer_blocked", "Your downline exceeds the move limit. Contact support.")
	}
	// One open ask at a time — a second code paste must not stack requests.
	open, err := s.st.OpenTransferExists(ctx, a.UserID, m.ID)
	if err != nil {
		return RequestView{}, wrap("pending check", err)
	}
	if open {
		return RequestView{}, httpx.E(http.StatusConflict, "request_open", "You already have a pending upline change. Cancel it first.")
	}
	req := store.RoleRequest{
		ID: s.ids(), Kind: store.RequestTransfer, SubjectUserID: a.UserID, RoleID: m.RoleID,
		MembershipID: m.ID, ParentID: dest, Note: push160(in.Note), RequestedBy: a.UserID,
		ExpiresAt: s.requestTTL(role), IdempotencyKey: in.IdempotencyKey,
	}
	// Never inline: the subject cannot approve their own move; the new upline
	// is notified and decides.
	return s.open(ctx, a, req, false, dest, info.Owner.ID)
}
