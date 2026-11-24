package roles

import (
	"context"

	"xani.dev/identity/internal/store"
)

// RecruitOption is one role a membership may bring people into, with what
// the caller can do about it: assign directly (and approve on the spot), or
// only hand out their referral code and let the person apply.
type RecruitOption struct {
	Role       RoleBrief `json:"role"`
	FormFields int       `json:"form_fields"` // questions the candidate answers (0 = none)
	CanAssign  bool      `json:"can_assign"`  // POST /v1/requests/assign under this membership
	ApproveNow bool      `json:"approve_now"` // the assign can be approved inline by the caller
	ViaCode    bool      `json:"via_code"`    // people may apply with this membership's referral code
}

// WorkspaceActions are the operations the caller may attempt on members in
// this membership's downline. Each is re-checked server-side on use.
type WorkspaceActions struct {
	Assign       bool `json:"assign"`
	Approve      bool `json:"approve"`
	Suspend      bool `json:"suspend"`
	Block        bool `json:"block"`
	Revoke       bool `json:"revoke"`
	Transfer     bool `json:"transfer"`
	ViewDownline bool `json:"view_downline"`
	ViewUpline   bool `json:"view_upline"`
	// Role-policy self-service (no engine permission behind these):
	// LeaveUpline cuts the caller's own link up (role kept, reason required);
	// ShiftUpline asks to move under a new upline (that upline approves);
	// RemoveDownline removes a direct downline (reason required).
	LeaveUpline    bool `json:"leave_upline"`
	ShiftUpline    bool `json:"shift_upline"`
	RemoveDownline bool `json:"remove_downline"`
}

// WorkspaceMembership is one of the caller's seats with everything the app
// needs to render its management screen without a second round-trip.
type WorkspaceMembership struct {
	MembershipView
	Upline  *MembershipBrief `json:"upline,omitempty"`
	Recruit []RecruitOption  `json:"recruit"`
	Actions WorkspaceActions `json:"actions"`
}

// Workspace is the caller's organisation home.
type Workspace struct {
	User            store.UserBrief       `json:"user"`
	Memberships     []WorkspaceMembership `json:"memberships"`
	PendingApprovals int64                `json:"pending_approvals"`
	// Permissions held platform-wide (not through a membership).
	Permissions []string `json:"permissions"`
}

// Workspace builds the caller's organisation home in one call: live
// memberships, each with its upline, the roles it may recruit (with form
// size and whether the caller can assign/approve directly or only share a
// code) and the downline actions the caller holds through that seat.
func (s *Service) Workspace(ctx context.Context, a Actor) (Workspace, error) {
	user, err := s.st.GetUserBrief(ctx, a.UserID)
	if err != nil {
		return Workspace{}, wrap("user", err)
	}
	rows, err := s.st.ListUserMemberships(ctx, a.UserID, true)
	if err != nil {
		return Workspace{}, wrap("memberships", err)
	}
	out := Workspace{User: user, Memberships: make([]WorkspaceMembership, 0, len(rows))}
	if a.Grants != nil {
		out.Permissions = a.Grants.GlobalPermissions()
	}
	if out.Permissions == nil {
		out.Permissions = []string{}
	}
	parentIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		if r.ParentID != 0 {
			parentIDs = append(parentIDs, r.ParentID)
		}
	}
	uplines := map[int64]MembershipBrief{}
	if len(parentIDs) > 0 {
		prows, err := s.st.GetMembershipRows(ctx, parentIDs)
		if err != nil {
			return Workspace{}, wrap("uplines", err)
		}
		for _, p := range prows {
			uplines[p.ID] = s.briefOf(p)
		}
	}
	for _, r := range rows {
		wm := WorkspaceMembership{MembershipView: s.membershipView(r), Recruit: []RecruitOption{}}
		if up, ok := uplines[r.ParentID]; ok {
			wm.Upline = &up
		}
		wm.Actions = s.workspaceActions(a, r.Membership)
		if r.Status == store.MembershipActive {
			wm.Recruit = s.recruitOptions(a, r.Membership, wm.Actions)
		}
		out.Memberships = append(out.Memberships, wm)
	}
	if n, err := s.InboxCount(ctx, a); err == nil {
		out.PendingApprovals = n
	}
	return out, nil
}

// workspaceActions resolves what the caller may do through one seat: a
// permission counts when held platform-wide or through this membership at
// the needed reach (self for acting at the node, direct+ for the downline).
func (s *Service) workspaceActions(a Actor, m store.Membership) WorkspaceActions {
	if a.Grants == nil {
		return WorkspaceActions{}
	}
	mg, mine := a.Grants.Membership(m.ID)
	held := func(slug string, min int16) bool {
		if a.Grants.Platform(slug) {
			return true
		}
		if !mine {
			return false
		}
		id, ok := a.Grants.PermID(slug)
		if !ok || a.Grants.Denied(id) {
			return false
		}
		return mg.Reach(id) >= min
	}
	pol := s.policyOf(m.RoleID).Membership
	active := m.Status == store.MembershipActive
	return WorkspaceActions{
		Assign:       held("memberships.create", store.ReachSelf) || a.Grants.Platform("admin.assign_roles"),
		Approve:      held("requests.approve", store.ReachSelf),
		Suspend:      held("memberships.suspend", store.ReachDirect),
		Block:        held("memberships.block", store.ReachDirect),
		Revoke:       held("memberships.revoke", store.ReachDirect),
		Transfer:     held("memberships.transfer", store.ReachDirect),
		// Workspace seats are always the caller's: they may always open their
		// own team (Downline allows own direct without hierarchy.*). The grant
		// still gates viewing someone else's seat elsewhere.
		ViewDownline: true,
		ViewUpline:   held("hierarchy.view_upline", store.ReachSelf) || held("memberships.view", store.ReachSelf),
		// Policy switches of the seat's own role; the server re-checks on use.
		LeaveUpline:    active && m.ParentID != 0 && pol.LeaveUpline,
		ShiftUpline:    active && pol.ShiftUpline,
		RemoveDownline: active && pol.RemoveDownline,
	}
}

// recruitOptions lists the active roles that may sit directly under this
// membership's role, and how the caller can bring people into each.
func (s *Service) recruitOptions(a Actor, m store.Membership, actions WorkspaceActions) []RecruitOption {
	owner, ok := s.ref.RoleByID(m.RoleID)
	if !ok {
		return []RecruitOption{}
	}
	out := make([]RecruitOption, 0, 4)
	seen := map[int16]bool{}
	add := func(r store.Role) {
		if seen[r.ID] || r.Status != store.RoleActive {
			return
		}
		seen[r.ID] = true
		viaCode := r.Policy.Recruitment.ReferralApply
		if !actions.Assign && !viaCode {
			return
		}
		// Inline approval must match the server (see Assign): the role's policy
		// must allow "approve now" and the caller must be a platform-reach
		// approver, in every approval mode. Never offer a checkbox the server
		// would silently ignore — and app builds already in the wild draw that
		// checkbox from this flag alone, so false here takes it off their
		// add-member form too.
		approveNow := r.Policy.Approval.AutoApprove && actions.Assign &&
			a.Grants != nil && a.Grants.Platform("requests.approve")
		out = append(out, RecruitOption{
			Role: s.roleBrief(r.ID), FormFields: len(r.Form),
			CanAssign: actions.Assign, ApproveNow: approveNow, ViaCode: viaCode,
		})
	}
	for _, r := range s.ref.Roles() {
		if r.ID == owner.ID {
			continue
		}
		for _, up := range r.UplineRoleIDs {
			if up == owner.ID {
				add(r)
				break
			}
		}
	}
	for _, id := range owner.ReferralTargets {
		if r, ok := s.ref.RoleByID(id); ok {
			add(r)
		}
	}
	if owner.AllowSameRoleChild {
		add(owner)
	}
	return out
}
