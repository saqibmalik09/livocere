package roles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// RequestView is a request with everything a list or a decision drawer
// needs, resolved in bulk (never one query per row).
type RequestView struct {
	store.RoleRequest
	Role          RoleBrief        `json:"role"`
	Subject       store.UserBrief  `json:"subject"`
	RequestedByU  store.UserBrief  `json:"requested_by_user"`
	DecidedByU    *store.UserBrief `json:"decided_by_user,omitempty"`
	Parent        *MembershipBrief `json:"parent,omitempty"`
	Membership    *MembershipBrief `json:"membership,omitempty"`
	CanDecide     bool             `json:"can_decide"`
	CanCancel     bool             `json:"can_cancel"`
	KindLabel     string           `json:"kind_label"`
	StatusLabel   string           `json:"status_label"`
	DownlineCount int64            `json:"downline_count,omitempty"`
	// ReferralCode is the upline's code this placement was requested with.
	ReferralCode string `json:"referral_code,omitempty"`
	// Form is the role's application form so answers in form_data can be
	// labelled without a second call.
	Form store.FormFields `json:"form,omitempty"`
}

var kindLabels = map[int16]string{
	store.RequestAssign: "assign", store.RequestApply: "apply", store.RequestTransfer: "transfer",
	store.RequestRevoke: "revoke", store.RequestReactivate: "reactivate",
}

var statusLabels = map[int16]string{
	store.RequestDraft: "draft", store.RequestPending: "pending", store.RequestApproved: "approved",
	store.RequestRejected: "rejected", store.RequestCancelled: "cancelled", store.RequestExpired: "expired",
}

func (s *Service) requestViews(ctx context.Context, a Actor, reqs []store.RoleRequest) ([]RequestView, error) {
	ids := make([]int64, 0, len(reqs)*3)
	codeIDs := make([]int64, 0, len(reqs))
	for _, r := range reqs {
		ids = append(ids, r.SubjectUserID, r.RequestedBy)
		if r.DecidedBy != 0 {
			ids = append(ids, r.DecidedBy)
		}
		if r.ReferralCodeID != 0 {
			codeIDs = append(codeIDs, r.ReferralCodeID)
		}
	}
	users, err := s.st.GetUserBriefs(ctx, ids)
	if err != nil {
		return nil, wrap("users", err)
	}
	codes, err := s.st.GetReferralCodesByIDs(ctx, codeIDs)
	if err != nil {
		return nil, wrap("codes", err)
	}
	out := make([]RequestView, 0, len(reqs))
	for _, r := range reqs {
		v := RequestView{
			RoleRequest: r, Role: s.roleBrief(r.RoleID), Subject: users[r.SubjectUserID], RequestedByU: users[r.RequestedBy],
			KindLabel: kindLabels[r.Kind], StatusLabel: statusLabels[r.Status], ReferralCode: codes[r.ReferralCodeID],
		}
		if len(r.FormData) > 0 {
			if role, ok := s.ref.RoleByID(r.RoleID); ok {
				v.Form = role.Form
			}
		}
		if r.DecidedBy != 0 {
			d := users[r.DecidedBy]
			v.DecidedByU = &d
		}
		v.Parent = s.membershipBrief(ctx, r.ParentID)
		v.Membership = s.membershipBrief(ctx, r.MembershipID)
		if r.Status == store.RequestPending {
			ok, err := s.canDecide(ctx, a, r)
			if err != nil {
				return nil, err
			}
			v.CanDecide = ok
			// A subject who may decide declines via reject; offering cancel
			// too would be two buttons for the same outcome.
			v.CanCancel = r.RequestedBy == a.UserID || (r.SubjectUserID == a.UserID && !ok) || a.Grants.Platform("requests.cancel_any")
			if r.Kind == store.RequestTransfer || r.Kind == store.RequestRevoke {
				if n, err := s.st.SubtreeSize(ctx, r.MembershipID); err == nil {
					v.DownlineCount = n
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// ─── who may decide ──────────────────────────────────────────────────────────

// canDecide applies the role's approval policy: platform mode needs platform
// reach; parent mode accepts any ancestor holding requests.approve over the
// requested upline (transfers need both source and destination). Nobody
// approves a request about themselves unless they hold platform reach —
// with one exception: an assignment someone else opened *about you* is yours
// to accept or reject, because joining a tree requires your consent. The
// placement itself was already authorised when the requester created it.
func (s *Service) canDecide(ctx context.Context, a Actor, r store.RoleRequest) (bool, error) {
	if r.Kind == store.RequestAssign && r.SubjectUserID == a.UserID && r.RequestedBy != a.UserID {
		return true, nil
	}
	// A member's own leave takes effect at once: a departure needs no consent
	// (the same philosophy as LeaveUpline — leaving never waits for the team
	// being left). Scoped to a revoke the member opened on their own seat; a
	// removal opened by anyone else still needs the usual reach or policy.
	if r.Kind == store.RequestRevoke && r.SubjectUserID == a.UserID && r.RequestedBy == a.UserID {
		return true, nil
	}
	// Policy-based consent — no engine permission needed, the role's own
	// switches grant it (and switching one off kills in-flight requests):
	//  * a member's own shift-upline lands on the destination node; its owner
	//    accepts or rejects people moving under them;
	//  * a removal (or a member's ask to leave the role) of a direct child is
	//    the direct upline's to decide when their role allows it.
	if r.SubjectUserID != a.UserID {
		switch r.Kind {
		case store.RequestTransfer:
			if r.RequestedBy == r.SubjectUserID && !r.ChildrenOnly && r.ParentID != 0 &&
				s.policyOf(r.RoleID).Membership.ShiftUpline {
				if p, err := s.st.GetMembership(ctx, r.ParentID); err == nil &&
					p.UserID == a.UserID && p.Status == store.MembershipActive {
					return true, nil
				}
			}
		case store.RequestRevoke:
			if m, err := s.st.GetMembership(ctx, r.MembershipID); err == nil && s.parentMayRemove(ctx, a, m) {
				return true, nil
			}
		}
	}
	if a.Grants == nil || !a.Grants.HasAny("requests.approve") {
		return false, nil
	}
	platform := a.Grants.Platform("requests.approve")
	if r.SubjectUserID == a.UserID && !platform {
		return false, nil
	}
	role, ok := s.ref.RoleByID(r.RoleID)
	if !ok {
		return false, nil
	}
	if role.Policy.Approval.Mode == "platform" {
		return platform, nil
	}
	switch r.Kind {
	case store.RequestAssign, store.RequestApply:
		return s.covers(ctx, a, "requests.approve", r.ParentID)
	case store.RequestTransfer:
		ok, err := s.covers(ctx, a, "requests.approve", r.MembershipID)
		if err != nil || !ok {
			return ok, err
		}
		return s.covers(ctx, a, "requests.approve", r.ParentID)
	case store.RequestRevoke, store.RequestReactivate:
		return s.covers(ctx, a, "requests.approve", r.MembershipID)
	}
	return false, nil
}

// ─── create: assign / apply / redeem ─────────────────────────────────────────

// AssignInput places someone in a role under an upline. The upline is either
// a membership id or the upline's referral code (the code's owner becomes
// the upline and the approver). The request stays Pending unless ApproveNow
// is set and the actor is an eligible approver.
type AssignInput struct {
	SubjectUserID  int64
	RoleRef        string
	ParentID       int64  // 0 = top of the tree (when no ReferralCode)
	ReferralCode   string // upline's code; wins over ParentID when set
	ApproveNow     bool
	Note           string
	Form           map[string]any // role's application form, filled in on the member's behalf
	IdempotencyKey string
}

// Assign is the dashboard / upline "add a member" action.
func (s *Service) Assign(ctx context.Context, a Actor, in AssignInput) (RequestView, error) {
	role, err := s.roleByRef(in.RoleRef)
	if err != nil {
		return RequestView{}, err
	}
	parentID, codeID := in.ParentID, int64(0)
	if code := strings.TrimSpace(in.ReferralCode); code != "" {
		info, err := s.LookupCode(ctx, code)
		if err != nil {
			return RequestView{}, err
		}
		if info.Owner.ID == in.SubjectUserID {
			return RequestView{}, httpx.E(http.StatusBadRequest, "own_code", "A person cannot join under their own referral code.")
		}
		opens := false
		for _, t := range info.TargetRoles {
			if t.ID == role.ID {
				opens = true
				break
			}
		}
		if !opens {
			return RequestView{}, httpx.E(http.StatusUnprocessableEntity, "code_role_mismatch",
				fmt.Sprintf("%s's code (%s) cannot onboard a %s.", personName(info.Owner), info.Membership.Role.Title, role.Title))
		}
		parentID = info.Membership.ID
		if rc, err := s.st.FindReferralCode(ctx, code); err == nil {
			codeID = rc.ID
		}
	}
	if err := s.requireCreate(ctx, a, parentID); err != nil {
		return RequestView{}, err
	}
	// The dashboard may skip the form (admins placing someone directly); the
	// app always sends it. Answers, when present, must satisfy the role's form.
	var formData json.RawMessage
	if len(in.Form) > 0 || !a.Grants.Platform("memberships.create") {
		var err error
		if formData, err = validateForm(role, in.Form); err != nil {
			return RequestView{}, err
		}
	}
	// "Approve now" only counts when the role's policy allows it AND the
	// caller is a platform-reach approver (the dashboard administrator).
	// An upline placing someone in their own subtree always opens a pending
	// request: create-and-approve in one call put a downline into a role
	// without that person ever accepting. Refused here, not in the UI, because
	// app builds already in the wild still send approve_now=true — the field
	// stays in the contract, it is simply not honoured for them, and they get
	// the pending request back, which is the correct outcome.
	inlineApprove := in.ApproveNow && role.Policy.Approval.AutoApprove &&
		a.Grants != nil && a.Grants.Platform("requests.approve")
	return s.openPlacement(ctx, a, placement{
		kind: store.RequestAssign, subjectID: in.SubjectUserID, role: role, parentID: parentID, codeID: codeID,
		note: in.Note, form: formData, idem: in.IdempotencyKey,
		tryInline: inlineApprove,
	})
}

func personName(u store.UserBrief) string {
	if n := strings.TrimSpace(u.FullName); n != "" {
		return n
	}
	return "@" + u.Username
}

// requireCreate gates memberships.create (or the legacy admin.assign_roles
// platform grant) against the destination upline node.
func (s *Service) requireCreate(ctx context.Context, a Actor, parentID int64) error {
	if err := s.require(ctx, a, "memberships.create", parentID); err == nil {
		return nil
	} else if !errors.Is(err, errForbidden) {
		return err
	}
	// Legacy dashboard permission: treat as platform-wide create.
	if a.Grants != nil && a.Grants.Platform("admin.assign_roles") {
		return nil
	}
	return errForbidden
}

// ApplyInput is the user's own application, optionally through a referral
// code, with the role's application form answers.
type ApplyInput struct {
	RoleRef        string
	ParentID       int64
	ReferralCode   string
	Note           string
	Form           map[string]any
	IdempotencyKey string
}

// Apply lets the caller ask for a role. With a code the upline is the code's
// membership; without one the role must allow self-application and either
// take a chosen upline or sit at the top. Never auto-approved.
func (s *Service) Apply(ctx context.Context, a Actor, in ApplyInput) (RequestView, error) {
	var (
		role     store.Role
		parentID = in.ParentID
		codeID   int64
	)
	if code := strings.TrimSpace(in.ReferralCode); code != "" {
		info, err := s.LookupCode(ctx, code)
		if err != nil {
			return RequestView{}, err
		}
		if len(info.TargetRoles) == 0 {
			return RequestView{}, httpx.E(http.StatusConflict, "code_no_roles", "That code cannot onboard anyone right now.")
		}
		ref := strings.TrimSpace(in.RoleRef)
		if ref == "" && len(info.TargetRoles) == 1 {
			ref = fmt.Sprint(info.TargetRoles[0].ID)
		}
		if ref == "" {
			return RequestView{}, httpx.E(http.StatusBadRequest, "role_required", "Choose which role you are applying for.")
		}
		role, err = s.roleByRef(ref)
		if err != nil {
			return RequestView{}, err
		}
		allowed := false
		for _, t := range info.TargetRoles {
			if t.ID == role.ID {
				allowed = true
			}
		}
		if !allowed {
			return RequestView{}, httpx.E(http.StatusUnprocessableEntity, "code_role_mismatch", "That code does not open the role you chose.")
		}
		if !role.Policy.Recruitment.ReferralApply {
			return RequestView{}, httpx.E(http.StatusForbidden, "referral_closed", "This role is not accepting applications by referral.")
		}
		if info.Owner.ID == a.UserID {
			return RequestView{}, httpx.E(http.StatusBadRequest, "own_code", "You cannot use your own referral code.")
		}
		parentID = info.Membership.ID
		if rc, err := s.st.FindReferralCode(ctx, code); err == nil {
			codeID = rc.ID
		}
	} else {
		var err error
		role, err = s.roleByRef(in.RoleRef)
		if err != nil {
			return RequestView{}, err
		}
		if !role.Policy.Recruitment.SelfApply {
			return RequestView{}, httpx.E(http.StatusForbidden, "self_apply_closed",
				"This role is by invitation only. Ask your upline for a referral code.")
		}
	}
	if err := s.requireFaceVerified(ctx, role, a.UserID); err != nil {
		return RequestView{}, err
	}
	formData, err := validateForm(role, in.Form)
	if err != nil {
		return RequestView{}, err
	}
	return s.openPlacement(ctx, a, placement{
		kind: store.RequestApply, subjectID: a.UserID, role: role, parentID: parentID, codeID: codeID,
		note: in.Note, form: formData, idem: in.IdempotencyKey,
	})
}

// requireFaceVerified gates applications for roles whose policy demands a
// verified face. Checked at apply AND re-checked at approval time — the
// identity may have been flagged or rejected since the request was opened.
// Fail closed: a status read error blocks, it never waves the check through.
func (s *Service) requireFaceVerified(ctx context.Context, role store.Role, subjectID int64) error {
	if !role.Policy.Face.Required || !s.settings.Bool(settings.KeyFaceEnabled, false) {
		return nil
	}
	st, err := s.st.FaceStatus(ctx, subjectID)
	if err != nil {
		return wrap("face status", err)
	}
	if st != store.FaceVerifiedS {
		return httpx.E(http.StatusForbidden, "face_required",
			"This role requires face verification. Complete it in the app and try again.")
	}
	return nil
}

// validateForm checks a candidate's answers against the role's application
// form. A role without a form accepts an empty submission.
func validateForm(role store.Role, answers map[string]any) (json.RawMessage, error) {
	if answers == nil {
		answers = map[string]any{}
	}
	data, err := role.Form.Validate(answers)
	if err != nil {
		var fe store.ErrFormAnswer
		if errors.As(err, &fe) {
			return nil, httpx.E(http.StatusUnprocessableEntity, "form_invalid", fe.Msg).
				WithFields(map[string]any{fe.Key: fe.Msg})
		}
		return nil, httpx.E(http.StatusUnprocessableEntity, "form_invalid", err.Error())
	}
	return data, nil
}

// placement is everything openPlacement needs to validate and open a request.
type placement struct {
	kind      int16
	subjectID int64
	role      store.Role
	parentID  int64
	codeID    int64
	note      string
	form      json.RawMessage
	idem      string
	tryInline bool // approve in the same transaction when the actor may decide
}

// openPlacement validates a would-be membership and opens the request. With
// tryInline, an eligible approver's request is approved in the same
// transaction: still one request, two audit rows, never a silent grant.
func (s *Service) openPlacement(ctx context.Context, a Actor, p placement) (RequestView, error) {
	role := p.role
	if role.Status != store.RoleActive {
		return RequestView{}, httpx.E(http.StatusConflict, "role_inactive", "That role is not accepting members.")
	}
	if _, err := s.activeUser(ctx, p.subjectID); err != nil {
		return RequestView{}, err
	}
	parentRole, parent, err := s.parentRoleOf(ctx, p.parentID)
	if err != nil {
		return RequestView{}, err
	}
	if err := placementAllowed(role, parentRole, s.roleTitle); err != nil {
		return RequestView{}, err
	}
	if p.parentID != 0 && parent.UserID == p.subjectID {
		return RequestView{}, httpx.E(http.StatusBadRequest, "self_upline", "A person cannot report to themselves.")
	}
	if _, err := s.st.LiveMembership(ctx, p.subjectID, role.ID, store.ScopeGlobal, 0); err == nil {
		return RequestView{}, httpx.E(http.StatusConflict, "already_member", "This account already holds that role.")
	} else if !errors.Is(err, store.ErrNotFound) {
		return RequestView{}, wrap("membership check", err)
	}
	blocked, err := s.st.BlockedMembership(ctx, p.subjectID, role.ID)
	if err != nil {
		return RequestView{}, wrap("block check", err)
	}
	if blocked {
		return RequestView{}, httpx.E(http.StatusForbidden, "blocked", "This account is blocked from that role.")
	}

	req := store.RoleRequest{
		ID: s.ids(), Kind: p.kind, SubjectUserID: p.subjectID, RoleID: role.ID, ParentID: p.parentID,
		ReferralCodeID: p.codeID, Note: push160(p.note), FormData: p.form, RequestedBy: a.UserID,
		ExpiresAt: s.requestTTL(role), IdempotencyKey: p.idem,
	}
	return s.open(ctx, a, req, p.tryInline, p.parentID, parent.UserID)
}

// open inserts the request, audits it, optionally approves inline, notifies.
func (s *Service) open(ctx context.Context, a Actor, req store.RoleRequest, tryInline bool, approverNode, approverUser int64) (RequestView, error) {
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
	replay := created.ID != req.ID // idempotency hit
	if !replay {
		if err := s.audit(ctx, tx, a.UserID, created.SubjectUserID, "request.open", store.AuditRequest, created.ID, created.ID, nil, created); err != nil {
			return RequestView{}, wrap("audit", err)
		}
	}
	decided := created
	inline := false
	if !replay && tryInline && created.Status == store.RequestPending {
		ok, err := s.canDecide(ctx, a, created)
		if err != nil {
			return RequestView{}, err
		}
		if ok {
			decided, err = s.executeApproval(ctx, tx, a, created, "")
			if err != nil {
				return RequestView{}, err
			}
			inline = true
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RequestView{}, wrap("commit", err)
	}
	if inline {
		s.afterApproval(ctx, decided)
	} else if !replay {
		s.notifyOpened(ctx, decided, approverUser)
	}
	views, err := s.requestViews(ctx, a, []store.RoleRequest{decided})
	if err != nil {
		return RequestView{}, err
	}
	return views[0], nil
}

// ─── transfer / revoke / reactivate ──────────────────────────────────────────

// TransferInput moves a membership (or only its children) under a new upline.
type TransferInput struct {
	MembershipID   int64
	NewParentID    int64 // 0 = top of the tree
	ChildrenOnly   bool
	Note           string
	IdempotencyKey string
}

// TransferPreview is what the confirmation screen shows before committing.
type TransferPreview struct {
	Membership   MembershipBrief  `json:"membership"`
	From         *MembershipBrief `json:"from,omitempty"`
	To           *MembershipBrief `json:"to,omitempty"`
	ChildrenOnly bool             `json:"children_only"`
	Moving       int64            `json:"moving"`         // nodes that change ancestry
	DirectMoving int64            `json:"direct_moving"`  // direct children moving (children_only)
	MaxAllowed   int64            `json:"max_allowed"`
	Blockers     []string         `json:"blockers"`       // policy problems; empty = can proceed
}

// PreviewTransfer validates a move without changing anything.
func (s *Service) PreviewTransfer(ctx context.Context, a Actor, in TransferInput) (TransferPreview, error) {
	m, err := s.st.GetMembershipRow(ctx, in.MembershipID)
	if errors.Is(err, store.ErrNotFound) {
		return TransferPreview{}, errNoMember
	}
	if err != nil {
		return TransferPreview{}, wrap("membership", err)
	}
	if err := s.require(ctx, a, "memberships.transfer", m.ID); err != nil {
		return TransferPreview{}, err
	}
	if err := s.require(ctx, a, "memberships.transfer", in.NewParentID); err != nil {
		return TransferPreview{}, httpx.E(http.StatusForbidden, "forbidden_destination", "You do not manage the destination upline.")
	}
	prev := TransferPreview{
		Membership:   s.briefOf(m),
		From:         s.membershipBrief(ctx, m.ParentID),
		To:           s.membershipBrief(ctx, in.NewParentID),
		ChildrenOnly: in.ChildrenOnly,
		MaxAllowed:   int64(s.settings.Int("roles.transfer_max_subtree", 200000)),
		Blockers:     []string{},
	}
	if m.Status != store.MembershipActive && m.Status != store.MembershipSuspended {
		prev.Blockers = append(prev.Blockers, "The membership has ended; nothing to move.")
	}
	if !in.ChildrenOnly && in.NewParentID == m.ParentID {
		prev.Blockers = append(prev.Blockers, "Already under that upline.")
	}
	if in.NewParentID == m.ID {
		prev.Blockers = append(prev.Blockers, "A membership cannot be its own upline.")
	}
	newParentRole, newParent, err := s.parentRoleOf(ctx, in.NewParentID)
	if err != nil {
		var he *httpx.Error
		if errors.As(err, &he) {
			prev.Blockers = append(prev.Blockers, he.Message)
		} else {
			return TransferPreview{}, err
		}
	}
	if in.NewParentID != 0 && newParent.UserID == m.UserID && !in.ChildrenOnly {
		prev.Blockers = append(prev.Blockers, "A person cannot report to themselves.")
	}
	if in.NewParentID != 0 {
		inside, err := s.st.IsAncestor(ctx, []int64{m.ID}, in.NewParentID, wholeTree)
		if err != nil {
			return TransferPreview{}, wrap("cycle check", err)
		}
		if inside && !in.ChildrenOnly {
			prev.Blockers = append(prev.Blockers, "The destination is inside this member's own downline.")
		}
		if inside && in.ChildrenOnly && in.NewParentID != m.ID {
			// Moving children under one of their siblings/descendants would
			// create a cycle for that branch.
			prev.Blockers = append(prev.Blockers, "The destination is inside the downline being moved.")
		}
	}
	if in.ChildrenOnly {
		n, err := s.st.CountDirectChildren(ctx, m.ID)
		if err != nil {
			return TransferPreview{}, wrap("count", err)
		}
		prev.DirectMoving = n
		total, err := s.st.SubtreeSize(ctx, m.ID)
		if err != nil {
			return TransferPreview{}, wrap("size", err)
		}
		prev.Moving = total
		if n == 0 {
			prev.Blockers = append(prev.Blockers, "No direct downlines to move.")
		}
		// Every child role must be placeable under the destination role.
		ids, err := s.st.DirectChildren(ctx, m.ID, 500)
		if err != nil {
			return TransferPreview{}, wrap("children", err)
		}
		seen := map[int16]bool{}
		for _, cid := range ids {
			c, err := s.st.GetMembership(ctx, cid)
			if err != nil {
				continue
			}
			if seen[c.RoleID] {
				continue
			}
			seen[c.RoleID] = true
			cr, ok := s.ref.RoleByID(c.RoleID)
			if !ok {
				continue
			}
			if perr := placementAllowed(cr, newParentRole, s.roleTitle); perr != nil {
				var he *httpx.Error
				if errors.As(perr, &he) {
					prev.Blockers = append(prev.Blockers, he.Message)
				}
			}
		}
	} else {
		total, err := s.st.SubtreeSize(ctx, m.ID)
		if err != nil {
			return TransferPreview{}, wrap("size", err)
		}
		prev.Moving = total + 1
		role, _ := s.ref.RoleByID(m.RoleID)
		if perr := placementAllowed(role, newParentRole, s.roleTitle); perr != nil {
			var he *httpx.Error
			if errors.As(perr, &he) {
				prev.Blockers = append(prev.Blockers, he.Message)
			}
		}
	}
	if prev.Moving > prev.MaxAllowed {
		prev.Blockers = append(prev.Blockers, fmt.Sprintf("Subtree of %d exceeds the %d-node limit; move branches separately.", prev.Moving, prev.MaxAllowed))
	}
	return prev, nil
}

// Transfer opens (and, for eligible approvers, completes) a move.
func (s *Service) Transfer(ctx context.Context, a Actor, in TransferInput) (RequestView, error) {
	prev, err := s.PreviewTransfer(ctx, a, in)
	if err != nil {
		return RequestView{}, err
	}
	if len(prev.Blockers) > 0 {
		return RequestView{}, httpx.E(http.StatusUnprocessableEntity, "transfer_blocked", prev.Blockers[0])
	}
	m, err := s.st.GetMembership(ctx, in.MembershipID)
	if err != nil {
		return RequestView{}, errNoMember
	}
	role, _ := s.ref.RoleByID(m.RoleID)
	req := store.RoleRequest{
		ID: s.ids(), Kind: store.RequestTransfer, SubjectUserID: m.UserID, RoleID: m.RoleID, MembershipID: m.ID,
		ParentID: in.NewParentID, ChildrenOnly: in.ChildrenOnly, Note: push160(in.Note), RequestedBy: a.UserID,
		ExpiresAt: s.requestTTL(role), IdempotencyKey: in.IdempotencyKey,
	}
	approverUser := int64(0)
	if p, err := s.st.GetMembership(ctx, in.NewParentID); err == nil {
		approverUser = p.UserID
	}
	return s.open(ctx, a, req, true, in.NewParentID, approverUser)
}

// RevokeInput ends a membership with a disposition for its children.
type RevokeInput struct {
	MembershipID   int64
	Disposition    int16
	Reason         string
	IdempotencyKey string
}

// Revoke opens (and, for eligible approvers, completes) a removal. A member's
// own leave completes at once — the membership ends, every surface (profile,
// dashboard, rewards) follows immediately; the old upline is informed.
func (s *Service) Revoke(ctx context.Context, a Actor, in RevokeInput) (RequestView, error) {
	m, err := s.st.GetMembership(ctx, in.MembershipID)
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, errNoMember
	}
	if err != nil {
		return RequestView{}, wrap("membership", err)
	}
	if m.Status != store.MembershipActive && m.Status != store.MembershipSuspended {
		return RequestView{}, httpx.E(http.StatusConflict, "already_ended", "That membership has already ended.")
	}
	self := m.UserID == a.UserID
	if !self {
		if err := s.require(ctx, a, "memberships.revoke", m.ID); err != nil {
			// Second door, by role policy instead of permission: the ACTIVE
			// direct upline of a member may remove them when the upline's own
			// role allows it. A reason is mandatory on this path — the member
			// is told why.
			if !s.parentMayRemove(ctx, a, m) {
				return RequestView{}, err
			}
			if strings.TrimSpace(in.Reason) == "" {
				return RequestView{}, httpx.E(http.StatusBadRequest, "reason_required", "Give the member a reason for the removal.")
			}
		}
	}
	if in.Disposition < store.DispositionKeep || in.Disposition > store.DispositionSuspend {
		in.Disposition = store.DispositionKeep
	}
	if m.RoleID == store.RoleSuperAdmin {
		var n int64
		if n, err = s.st.CountRoleMemberships(ctx, m.RoleID); err == nil && n <= 1 {
			return RequestView{}, httpx.E(http.StatusConflict, "last_admin", "The last administrator cannot be removed.")
		}
	}
	role, _ := s.ref.RoleByID(m.RoleID)
	req := store.RoleRequest{
		ID: s.ids(), Kind: store.RequestRevoke, SubjectUserID: m.UserID, RoleID: m.RoleID, MembershipID: m.ID,
		Disposition: in.Disposition, Reason: push160(in.Reason), RequestedBy: a.UserID,
		ExpiresAt: s.requestTTL(role), IdempotencyKey: in.IdempotencyKey,
	}
	approverUser := int64(0)
	if m.ParentID != 0 {
		if p, err := s.st.GetMembership(ctx, m.ParentID); err == nil {
			approverUser = p.UserID
		}
	}
	// Inline for everyone: an eligible approver completes the removal on the
	// spot (as before), and canDecide now lets the member complete their own
	// leave immediately instead of waiting for an upline who may never act.
	return s.open(ctx, a, req, true, m.ParentID, approverUser)
}

// RequestReactivation asks to restore a suspended membership (the member or
// an upline may raise it; an eligible approver completes it at once).
func (s *Service) RequestReactivation(ctx context.Context, a Actor, membershipID int64, note, idem string) (RequestView, error) {
	m, err := s.st.GetMembership(ctx, membershipID)
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, errNoMember
	}
	if err != nil {
		return RequestView{}, wrap("membership", err)
	}
	if m.Status != store.MembershipSuspended {
		return RequestView{}, httpx.E(http.StatusConflict, "not_suspended", "Only a suspended membership can be reactivated.")
	}
	self := m.UserID == a.UserID
	if !self {
		if err := s.require(ctx, a, "memberships.suspend", m.ID); err != nil {
			return RequestView{}, err
		}
	}
	role, _ := s.ref.RoleByID(m.RoleID)
	req := store.RoleRequest{
		ID: s.ids(), Kind: store.RequestReactivate, SubjectUserID: m.UserID, RoleID: m.RoleID, MembershipID: m.ID,
		Note: push160(note), RequestedBy: a.UserID, ExpiresAt: s.requestTTL(role), IdempotencyKey: idem,
	}
	approverUser := int64(0)
	if m.ParentID != 0 {
		if p, err := s.st.GetMembership(ctx, m.ParentID); err == nil {
			approverUser = p.UserID
		}
	}
	return s.open(ctx, a, req, !self, m.ParentID, approverUser)
}

// ─── decisions ───────────────────────────────────────────────────────────────

// Approve completes a pending request. Idempotent: approving an approved
// request returns it unchanged; any other terminal state is a conflict.
func (s *Service) Approve(ctx context.Context, a Actor, id int64, note string) (RequestView, error) {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return RequestView{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)

	req, err := s.st.LockRequestTx(ctx, tx, id)
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, errNoRequest
	}
	if err != nil {
		return RequestView{}, wrap("lock", err)
	}
	if req.Status == store.RequestApproved {
		return s.viewOne(ctx, a, req)
	}
	if req.Status != store.RequestPending {
		return RequestView{}, httpx.E(http.StatusConflict, "already_decided", "This request is "+statusLabels[req.Status]+".")
	}
	if req.ExpiresAt != nil && req.ExpiresAt.Before(time.Now()) {
		return RequestView{}, httpx.E(http.StatusConflict, "expired", "This request has expired.")
	}
	ok, err := s.canDecide(ctx, a, req)
	if err != nil {
		return RequestView{}, err
	}
	if !ok {
		return RequestView{}, errForbidden
	}
	decided, err := s.executeApproval(ctx, tx, a, req, note)
	if err != nil {
		return RequestView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RequestView{}, wrap("commit", err)
	}
	s.afterApproval(ctx, decided)
	return s.viewOne(ctx, a, decided)
}

// executeApproval re-validates against current state and performs the change
// inside the caller's transaction. Every guard here repeats at approval time
// on purpose: the world may have moved since the request was opened.
func (s *Service) executeApproval(ctx context.Context, tx pgx.Tx, a Actor, req store.RoleRequest, note string) (store.RoleRequest, error) {
	role, ok := s.ref.RoleByID(req.RoleID)
	if !ok {
		return store.RoleRequest{}, errNoRole
	}
	if role.Status != store.RoleActive {
		return store.RoleRequest{}, httpx.E(http.StatusConflict, "role_inactive", "That role is no longer active; reject the request instead.")
	}
	if _, err := s.activeUser(ctx, req.SubjectUserID); err != nil {
		return store.RoleRequest{}, err
	}

	switch req.Kind {
	case store.RequestAssign, store.RequestApply:
		if req.Kind == store.RequestApply && !isLegacyRequest(req) {
			if err := s.requireFaceVerified(ctx, role, req.SubjectUserID); err != nil {
				return store.RoleRequest{}, err
			}
		}
		parentRole, parent, err := s.parentRoleOf(ctx, req.ParentID)
		if err != nil {
			return store.RoleRequest{}, err
		}
		if err := placementAllowed(role, parentRole, s.roleTitle); err != nil {
			return store.RoleRequest{}, err
		}
		if req.ParentID != 0 && parent.UserID == req.SubjectUserID {
			return store.RoleRequest{}, httpx.E(http.StatusBadRequest, "self_upline", "A person cannot report to themselves.")
		}
		blocked, err := s.st.BlockedMembership(ctx, req.SubjectUserID, role.ID)
		if err != nil {
			return store.RoleRequest{}, wrap("block check", err)
		}
		if blocked {
			return store.RoleRequest{}, httpx.E(http.StatusForbidden, "blocked", "This account is blocked from that role.")
		}
		m, err := s.st.CreateMembershipTx(ctx, tx, store.CreateMembershipInput{
			ID: s.ids(), UserID: req.SubjectUserID, RoleID: role.ID, ParentID: req.ParentID,
			ScopeType: req.ScopeType, ScopeID: req.ScopeID, RequestID: req.ID, ApprovedBy: a.UserID,
			ReferralCodeID: req.ReferralCodeID,
		})
		if err != nil {
			if c, dup := store.UniqueViolation(err); dup && c == "memberships_live_key" {
				return store.RoleRequest{}, httpx.E(http.StatusConflict, "already_member", "This account already holds that role.")
			}
			if errors.Is(err, store.ErrParentNotActive) {
				return store.RoleRequest{}, httpx.E(http.StatusConflict, "upline_inactive", "The upline is no longer active.")
			}
			return store.RoleRequest{}, wrap("create membership", err)
		}
		if err := s.audit(ctx, tx, a.UserID, req.SubjectUserID, "membership.create", store.AuditMembership, m.ID, req.ID, nil, m); err != nil {
			return store.RoleRequest{}, wrap("audit", err)
		}

	case store.RequestTransfer:
		m, err := s.st.GetMembership(ctx, req.MembershipID)
		if err != nil {
			return store.RoleRequest{}, errNoMember
		}
		newParentRole, _, err := s.parentRoleOf(ctx, req.ParentID)
		if err != nil {
			return store.RoleRequest{}, err
		}
		max := int64(s.settings.Int("roles.transfer_max_subtree", 200000))
		size, err := s.st.SubtreeSize(ctx, m.ID)
		if err != nil {
			return store.RoleRequest{}, wrap("size", err)
		}
		if size+1 > max {
			return store.RoleRequest{}, httpx.E(http.StatusUnprocessableEntity, "transfer_blocked", "Subtree exceeds the transfer limit.")
		}
		if req.ChildrenOnly {
			ids, err := s.st.DirectChildren(ctx, m.ID, int(max))
			if err != nil {
				return store.RoleRequest{}, wrap("children", err)
			}
			for _, cid := range ids {
				c, err := s.st.GetMembership(ctx, cid)
				if err != nil {
					continue
				}
				cr, _ := s.ref.RoleByID(c.RoleID)
				if err := placementAllowed(cr, newParentRole, s.roleTitle); err != nil {
					return store.RoleRequest{}, err
				}
				if err := s.st.MoveSubtreeTx(ctx, tx, cid, req.ParentID); err != nil {
					return store.RoleRequest{}, s.moveErr(err)
				}
				if err := s.audit(ctx, tx, a.UserID, c.UserID, "membership.transfer", store.AuditMembership, cid, req.ID,
					map[string]int64{"parent_id": c.ParentID}, map[string]int64{"parent_id": req.ParentID}); err != nil {
					return store.RoleRequest{}, wrap("audit", err)
				}
			}
		} else {
			if err := placementAllowed(role, newParentRole, s.roleTitle); err != nil {
				return store.RoleRequest{}, err
			}
			if err := s.st.MoveSubtreeTx(ctx, tx, m.ID, req.ParentID); err != nil {
				return store.RoleRequest{}, s.moveErr(err)
			}
			if err := s.audit(ctx, tx, a.UserID, m.UserID, "membership.transfer", store.AuditMembership, m.ID, req.ID,
				map[string]int64{"parent_id": m.ParentID}, map[string]int64{"parent_id": req.ParentID}); err != nil {
				return store.RoleRequest{}, wrap("audit", err)
			}
		}

	case store.RequestRevoke:
		m, err := s.st.SetMembershipStatusTx(ctx, tx, req.MembershipID,
			[]int16{store.MembershipActive, store.MembershipSuspended}, store.MembershipRevoked, req.Reason)
		if errors.Is(err, store.ErrNotFound) {
			return store.RoleRequest{}, httpx.E(http.StatusConflict, "already_ended", "That membership has already ended.")
		}
		if err != nil {
			return store.RoleRequest{}, wrap("revoke", err)
		}
		switch req.Disposition {
		case store.DispositionReparent:
			ids, err := s.st.DirectChildren(ctx, m.ID, s.settings.Int("roles.transfer_max_subtree", 200000))
			if err != nil {
				return store.RoleRequest{}, wrap("children", err)
			}
			for _, cid := range ids {
				if err := s.st.MoveSubtreeTx(ctx, tx, cid, m.ParentID); err != nil {
					return store.RoleRequest{}, s.moveErr(err)
				}
			}
		case store.DispositionSuspend:
			if _, err := s.st.SuspendChildrenTx(ctx, tx, m.ID, "Upline removed"); err != nil {
				return store.RoleRequest{}, wrap("suspend children", err)
			}
		}
		if err := s.audit(ctx, tx, a.UserID, m.UserID, "membership.revoke", store.AuditMembership, m.ID, req.ID,
			map[string]int16{"status": store.MembershipActive}, map[string]any{"status": m.Status, "disposition": req.Disposition}); err != nil {
			return store.RoleRequest{}, wrap("audit", err)
		}

	case store.RequestReactivate:
		m, err := s.st.SetMembershipStatusTx(ctx, tx, req.MembershipID, []int16{store.MembershipSuspended}, store.MembershipActive, "")
		if errors.Is(err, store.ErrNotFound) {
			return store.RoleRequest{}, httpx.E(http.StatusConflict, "not_suspended", "That membership is not suspended.")
		}
		if err != nil {
			return store.RoleRequest{}, wrap("reactivate", err)
		}
		if err := s.audit(ctx, tx, a.UserID, m.UserID, "membership.reactivate", store.AuditMembership, m.ID, req.ID, nil, m); err != nil {
			return store.RoleRequest{}, wrap("audit", err)
		}
	default:
		return store.RoleRequest{}, httpx.E(http.StatusBadRequest, "invalid_kind", "Unknown request kind.")
	}

	decided, err := s.st.DecideRequestTx(ctx, tx, req.ID, req.Version, store.RequestApproved, a.UserID, push160(note))
	if errors.Is(err, store.ErrNotFound) {
		return store.RoleRequest{}, httpx.E(http.StatusConflict, "already_decided", "This request was decided by someone else a moment ago.")
	}
	if err != nil {
		return store.RoleRequest{}, wrap("decide", err)
	}
	if err := s.audit(ctx, tx, a.UserID, req.SubjectUserID, "request.approve", store.AuditRequest, req.ID, req.ID, req, decided); err != nil {
		return store.RoleRequest{}, wrap("audit", err)
	}
	return decided, nil
}

func (s *Service) moveErr(err error) error {
	switch {
	case errors.Is(err, store.ErrCycle):
		return httpx.E(http.StatusUnprocessableEntity, "cycle", "That move would place a member under their own downline.")
	case errors.Is(err, store.ErrParentNotActive):
		return httpx.E(http.StatusConflict, "upline_inactive", "The destination upline is not active.")
	case errors.Is(err, store.ErrNotFound):
		return httpx.E(http.StatusUnprocessableEntity, "unknown_upline", "The destination upline does not exist.")
	}
	return wrap("move", err)
}

// afterApproval runs the side effects that must never roll back a decision.
func (s *Service) afterApproval(ctx context.Context, req store.RoleRequest) {
	s.grants.Invalidate(req.SubjectUserID)
	role := s.roleBrief(req.RoleID)
	switch req.Kind {
	case store.RequestAssign, store.RequestApply:
		if m, err := s.st.LiveMembership(ctx, req.SubjectUserID, req.RoleID, store.ScopeGlobal, 0); err == nil {
			if r, ok := s.ref.RoleByID(req.RoleID); ok && canRecruit(r) {
				if _, err := s.EnsureReferralCode(ctx, m); err != nil {
					slog.Warn("roles: referral code after approval", "err", err)
				}
			}
		}
		body := fmt.Sprintf("You are now a %s. Open your roles to see your upline and referral code.", role.Title)
		if approver := s.userName(ctx, req.DecidedBy); approver != "" && req.DecidedBy != req.SubjectUserID {
			body = fmt.Sprintf("%s approved your request — you are now a %s. Open your roles to see your upline and referral code.", approver, role.Title)
		}
		s.notify(ctx, req.SubjectUserID, NoticeRoleDecision, "Role approved", body, req.ID)
	case store.RequestTransfer:
		s.notify(ctx, req.SubjectUserID, NoticeRoleChange, "Upline changed",
			fmt.Sprintf("Your %s membership now reports to a new upline.", role.Title), req.ID)
	case store.RequestRevoke:
		body := fmt.Sprintf("Your %s membership has ended.", role.Title)
		if reason := strings.TrimSpace(req.Reason); reason != "" {
			body = fmt.Sprintf("Your %s membership has ended. Reason: %s", role.Title, reason)
		}
		s.notify(ctx, req.SubjectUserID, NoticeRoleChange, "Role removed", body, req.ID)
		if req.RequestedBy == req.SubjectUserID {
			// Self-leave: the old upline hears it (parity with LeaveUpline).
			// The revoked row still carries parent_id.
			if m, err := s.st.GetMembership(ctx, req.MembershipID); err == nil && m.ParentID != 0 {
				if p, err := s.st.GetMembership(ctx, m.ParentID); err == nil && p.UserID != req.SubjectUserID {
					name := s.userName(ctx, req.SubjectUserID)
					if name == "" {
						name = "A member"
					}
					ub := fmt.Sprintf("%s left the %s role.", name, role.Title)
					if reason := strings.TrimSpace(req.Reason); reason != "" {
						ub += " Reason: " + reason
					}
					s.notify(ctx, p.UserID, NoticeRoleChange, "Member left your team", ub, req.ID)
				}
			}
		}
	case store.RequestReactivate:
		s.notify(ctx, req.SubjectUserID, NoticeRoleChange, "Role reactivated",
			fmt.Sprintf("Your %s membership is active again.", role.Title), req.ID)
	}
	if req.RequestedBy != req.SubjectUserID && req.DecidedBy != req.RequestedBy {
		// The requester hears the outcome with names: who accepted or who
		// approved, never just a request code.
		subjectName := s.userName(ctx, req.SubjectUserID)
		if subjectName == "" {
			subjectName = "The member"
		}
		title, body := "Request approved", fmt.Sprintf("Your %s request %s was approved.", kindLabels[req.Kind], req.Code)
		if req.Kind == store.RequestAssign || req.Kind == store.RequestApply {
			if req.DecidedBy == req.SubjectUserID {
				title = "Request accepted"
				body = fmt.Sprintf("%s accepted your request and is now a %s.", subjectName, role.Title)
			} else if approver := s.userName(ctx, req.DecidedBy); approver != "" {
				body = fmt.Sprintf("Your request to add %s as %s was approved by %s.", subjectName, role.Title, approver)
			} else {
				body = fmt.Sprintf("Your request to add %s as %s was approved.", subjectName, role.Title)
			}
		}
		s.notify(ctx, req.RequestedBy, NoticeRoleDecision, title, body, req.ID)
	}
}

func (s *Service) notifyOpened(ctx context.Context, req store.RoleRequest, approverUser int64) {
	role := s.roleBrief(req.RoleID)
	if approverUser != 0 && approverUser != req.RequestedBy {
		s.notify(ctx, approverUser, NoticeRoleRequest, "Approval needed",
			fmt.Sprintf("%s request %s for %s is waiting for you.", capitalize(kindLabels[req.Kind]), req.Code, role.Title), req.ID)
	}
	if req.SubjectUserID != req.RequestedBy {
		// The subject's copy reads like a request from a person, not a system
		// log line: who is asking, from which role to which, and that the tap
		// lands on accept / reject.
		from := s.userName(ctx, req.RequestedBy)
		if from == "" {
			from = "Your upline"
		}
		body := fmt.Sprintf("%s wants to add you as %s.", from, role.Title)
		if req.Kind == store.RequestAssign {
			if rows, err := s.st.ListUserMemberships(ctx, req.SubjectUserID, true); err == nil {
				for _, m := range rows {
					if m.RoleID != req.RoleID && m.Status == store.MembershipActive {
						body = fmt.Sprintf("%s wants to change your role from %s to %s.",
							from, s.roleBrief(m.RoleID).Title, role.Title)
						break
					}
				}
			}
			body += " Tap to accept or reject."
		}
		s.notify(ctx, req.SubjectUserID, NoticeRoleRequest, "Role request from "+from, body, req.ID)
	}
}

// Reject closes a pending request with a reason.
func (s *Service) Reject(ctx context.Context, a Actor, id int64, reason string) (RequestView, error) {
	return s.close(ctx, a, id, store.RequestRejected, reason, "request.reject")
}

// Cancel withdraws a pending request: the requester, the subject, or anyone
// with requests.cancel_any.
func (s *Service) Cancel(ctx context.Context, a Actor, id int64, reason string) (RequestView, error) {
	return s.close(ctx, a, id, store.RequestCancelled, reason, "request.cancel")
}

func (s *Service) close(ctx context.Context, a Actor, id int64, to int16, reason, action string) (RequestView, error) {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return RequestView{}, wrap("begin", err)
	}
	defer tx.Rollback(ctx)
	req, err := s.st.LockRequestTx(ctx, tx, id)
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, errNoRequest
	}
	if err != nil {
		return RequestView{}, wrap("lock", err)
	}
	if req.Status == to {
		return s.viewOne(ctx, a, req)
	}
	if req.Status != store.RequestPending {
		return RequestView{}, httpx.E(http.StatusConflict, "already_decided", "This request is "+statusLabels[req.Status]+".")
	}
	switch to {
	case store.RequestRejected:
		ok, err := s.canDecide(ctx, a, req)
		if err != nil {
			return RequestView{}, err
		}
		if !ok {
			return RequestView{}, errForbidden
		}
		if strings.TrimSpace(reason) == "" {
			return RequestView{}, httpx.E(http.StatusBadRequest, "reason_required", "Give a reason for rejecting.")
		}
	case store.RequestCancelled:
		if req.RequestedBy != a.UserID && req.SubjectUserID != a.UserID && !a.Grants.Platform("requests.cancel_any") {
			return RequestView{}, errForbidden
		}
	}
	decided, err := s.st.DecideRequestTx(ctx, tx, req.ID, req.Version, to, a.UserID, push160(reason))
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, httpx.E(http.StatusConflict, "already_decided", "This request was decided by someone else a moment ago.")
	}
	if err != nil {
		return RequestView{}, wrap("decide", err)
	}
	if err := s.audit(ctx, tx, a.UserID, req.SubjectUserID, action, store.AuditRequest, req.ID, req.ID, req, decided); err != nil {
		return RequestView{}, wrap("audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RequestView{}, wrap("commit", err)
	}
	role := s.roleBrief(req.RoleID)
	if to == store.RequestRejected {
		body := fmt.Sprintf("Your %s request for %s was rejected.", kindLabels[req.Kind], role.Title)
		if r := strings.TrimSpace(reason); r != "" {
			body += " Reason: " + r
		}
		s.notify(ctx, req.SubjectUserID, NoticeRoleDecision, "Request rejected", body, req.ID)
		if req.RequestedBy != req.SubjectUserID {
			s.notify(ctx, req.RequestedBy, NoticeRoleDecision, "Request rejected", body, req.ID)
		}
	}
	return s.viewOne(ctx, a, decided)
}

// ─── reads ───────────────────────────────────────────────────────────────────

// GetRequest returns one request if the actor is involved or may decide it.
func (s *Service) GetRequest(ctx context.Context, a Actor, id int64) (RequestView, error) {
	req, err := s.st.GetRequest(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return RequestView{}, errNoRequest
	}
	if err != nil {
		return RequestView{}, wrap("request", err)
	}
	if req.SubjectUserID != a.UserID && req.RequestedBy != a.UserID {
		visible, err := s.canSee(ctx, a, req)
		if err != nil {
			return RequestView{}, err
		}
		if !visible {
			return RequestView{}, errForbidden
		}
	}
	return s.viewOne(ctx, a, req)
}

// canSee is the read gate: anyone whose requests.view or requests.approve
// reach covers the request's upline (or the membership it acts on) may open
// it. Deliberately wider than canDecide — the approval policy (platform mode,
// self-subject) gates the decision, never the reading, so every row an inbox
// lists opens instead of answering 403 on tap.
func (s *Service) canSee(ctx context.Context, a Actor, r store.RoleRequest) (bool, error) {
	nodes := []int64{r.ParentID}
	if r.MembershipID != 0 && r.MembershipID != r.ParentID {
		nodes = append(nodes, r.MembershipID)
	}
	for _, slug := range []string{"requests.view", "requests.approve"} {
		for _, id := range nodes {
			ok, err := s.covers(ctx, a, slug, id)
			if err != nil || ok {
				return ok, err
			}
		}
	}
	// A request pointing at the actor's own node (an application, an assign, a
	// shift-upline) waits on them — it is always theirs to read.
	if r.ParentID != 0 {
		if p, err := s.st.GetMembership(ctx, r.ParentID); err == nil && p.UserID == a.UserID {
			return true, nil
		}
	}
	return s.canDecide(ctx, a, r)
}

func (s *Service) viewOne(ctx context.Context, a Actor, req store.RoleRequest) (RequestView, error) {
	views, err := s.requestViews(ctx, a, []store.RoleRequest{req})
	if err != nil {
		return RequestView{}, err
	}
	return views[0], nil
}

// InboxInput filters the approver inbox / request history.
type InboxInput struct {
	Status  int16
	Kind    int16
	RoleRef string
	Cursor  string
	Limit   int
}

// consentScope widens a permission scope with the caller's own active seats:
// a request pointing at one of them (an application, an assign, a member's
// shift-upline) waits on the caller, so it lists even when the seat's role
// holds no requests.* permission. Seats whose role may remove downlines also
// see their direct children's revoke requests (a member asking to leave).
func (s *Service) consentScope(ctx context.Context, a Actor, sc *store.RequestScope) {
	rows, err := s.st.ListUserMemberships(ctx, a.UserID, true)
	if err != nil {
		return // fail closed: the permission scope alone still applies
	}
	for _, m := range rows {
		if m.Status != store.MembershipActive {
			continue
		}
		sc.SelfIDs = append(sc.SelfIDs, m.ID)
		if s.policyOf(m.RoleID).Membership.RemoveDownline {
			sc.DirectIDs = append(sc.DirectIDs, m.ID)
		}
	}
}

// Inbox pages requests inside the actor's approval scope (server-side).
func (s *Service) Inbox(ctx context.Context, a Actor, in InboxInput) ([]RequestView, string, error) {
	sc := s.requestScope(a, "requests.view", "requests.approve")
	s.consentScope(ctx, a, &sc)
	if sc.Empty() {
		return nil, "", errForbidden
	}
	q := store.RequestQuery{Status: in.Status, Kind: in.Kind, Limit: in.Limit, BeforeID: parseCursor(in.Cursor), Scope: &sc}
	if strings.TrimSpace(in.RoleRef) != "" {
		r, err := s.roleByRef(in.RoleRef)
		if err != nil {
			return nil, "", err
		}
		q.RoleID = r.ID
	}
	reqs, err := s.st.ListRequests(ctx, q)
	if err != nil {
		return nil, "", wrap("inbox", err)
	}
	views, err := s.requestViews(ctx, a, reqs)
	if err != nil {
		return nil, "", err
	}
	return views, nextCursor(views, q.Limit, func(v RequestView) int64 { return v.ID }), nil
}

// InboxCount is the pending badge for the actor's scope.
func (s *Service) InboxCount(ctx context.Context, a Actor) (int64, error) {
	sc := s.requestScope(a, "requests.approve")
	s.consentScope(ctx, a, &sc)
	return s.st.CountPendingRequests(ctx, sc)
}

// MyRequests pages requests about the caller or raised by the caller.
func (s *Service) MyRequests(ctx context.Context, userID int64, cursor string, limit int) ([]RequestView, string, error) {
	q := store.RequestQuery{SubjectID: userID, Limit: limit, BeforeID: parseCursor(cursor)}
	reqs, err := s.st.ListRequests(ctx, q)
	if err != nil {
		return nil, "", wrap("my requests", err)
	}
	raised, err := s.st.ListRequests(ctx, store.RequestQuery{RequestedBy: userID, Limit: limit, BeforeID: parseCursor(cursor)})
	if err != nil {
		return nil, "", wrap("my requests", err)
	}
	seen := make(map[int64]bool, len(reqs))
	for _, r := range reqs {
		seen[r.ID] = true
	}
	for _, r := range raised {
		if !seen[r.ID] {
			reqs = append(reqs, r)
		}
	}
	sortRequestsDesc(reqs)
	if limit > 0 && len(reqs) > limit {
		reqs = reqs[:limit]
	}
	views, err := s.requestViews(ctx, Actor{UserID: userID}, reqs)
	if err != nil {
		return nil, "", err
	}
	return views, nextCursor(views, limit, func(v RequestView) int64 { return v.ID }), nil
}

// UserRequests pages a person's history for someone who may see their tree.
func (s *Service) UserRequests(ctx context.Context, a Actor, userID int64, cursor string, limit int) ([]RequestView, string, error) {
	if userID == a.UserID {
		return s.MyRequests(ctx, userID, cursor, limit)
	}
	org, err := s.UserOrganisation(ctx, a, userID)
	if err != nil {
		return nil, "", err
	}
	if len(org.Memberships) == 0 && !a.Grants.Platform("requests.view") {
		return nil, "", errForbidden
	}
	reqs, err := s.st.ListRequests(ctx, store.RequestQuery{SubjectID: userID, Limit: limit, BeforeID: parseCursor(cursor)})
	if err != nil {
		return nil, "", wrap("requests", err)
	}
	views, err := s.requestViews(ctx, a, reqs)
	if err != nil {
		return nil, "", err
	}
	return views, nextCursor(views, limit, func(v RequestView) int64 { return v.ID }), nil
}

func sortRequestsDesc(reqs []store.RoleRequest) {
	for i := 1; i < len(reqs); i++ {
		for j := i; j > 0 && reqs[j].ID > reqs[j-1].ID; j-- {
			reqs[j], reqs[j-1] = reqs[j-1], reqs[j]
		}
	}
}

// ─── expiry sweeper ──────────────────────────────────────────────────────────

// Run expires stale pending requests on a bounded cadence.
func (s *Service) Run(ctx context.Context) {
	go func() {
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.sweep(ctx)
			}
		}
	}()
}

func (s *Service) sweep(ctx context.Context) {
	for i := 0; i < 20; i++ {
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		expired, err := s.st.ExpireRequests(cctx, 500)
		cancel()
		if err != nil {
			slog.Warn("roles: expire sweep", "err", err)
			return
		}
		for _, r := range expired {
			_ = s.st.AppendAudit(ctx, store.AuditEvent{
				ID: s.ids(), SubjectUserID: r.SubjectUserID, Action: "request.expire", EntityType: store.AuditRequest,
				EntityID: r.ID, RequestID: r.ID, After: mustJSON(r),
			})
			role := s.roleBrief(r.RoleID)
			s.notify(ctx, r.SubjectUserID, NoticeRoleDecision, "Request expired",
				fmt.Sprintf("Your %s request for %s was not decided in time and has expired.", kindLabels[r.Kind], role.Title), r.ID)
		}
		if len(expired) < 500 {
			return
		}
	}
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func push160(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 500 {
		return s[:500]
	}
	return s
}
