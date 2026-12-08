package api

import (
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/roles"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Role engine surface. Handlers only parse; every authorization decision is
// taken inside internal/roles against the caller's reach, so the same route
// serves a superadmin (platform), an agency head (its subtree) and a host
// (its own node) and each sees exactly what they may.

func (h *handlers) actor(p principal) roles.Actor {
	return roles.Actor{UserID: p.UserID, Grants: p.Grants}
}

func idem(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("Idempotency-Key"))
}

func queryInt16(r *http.Request, key string) int16 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(key)), 10, 16)
	return int16(n)
}

func queryInt(r *http.Request, key string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(key)))
	return n
}

func queryID(r *http.Request, key string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get(key)), 10, 64)
	return n
}

func pathRef(r *http.Request) string { return strings.TrimSpace(r.PathValue("ref")) }

func writePage[T any](w http.ResponseWriter, items []T, next string) {
	if items == nil {
		items = []T{}
	}
	httpx.WriteList(w, "OK", items, next)
}

// ─── role definitions ────────────────────────────────────────────────────────

func (h *handlers) rolesList(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.ListRoles(r.Context(), h.actor(p), r.URL.Query().Get("include_retired") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

// rolesCatalog is the vocabulary a role editor needs alongside the roles.
func (h *handlers) rolesCatalog(w http.ResponseWriter, r *http.Request, p principal) {
	if !p.Grants.HasAny("roles.view") {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden", "You do not have permission to do that."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"permissions": h.roles.PermissionCatalog(),
		"scopes": []map[string]any{
			{"id": store.ScopeGlobal, "slug": "global", "name": "Platform"},
			{"id": store.ScopeLiveRoom, "slug": "live_room", "name": "Live room"},
			{"id": store.ScopeAgency, "slug": "agency", "name": "Agency"},
			{"id": store.ScopeCountry, "slug": "country", "name": "Country"},
		},
		"reaches": []map[string]any{
			{"id": store.ReachSelf, "slug": "self", "name": "Own membership"},
			{"id": store.ReachDirect, "slug": "direct", "name": "Direct downline"},
			{"id": store.ReachDescendants, "slug": "descendants", "name": "Whole downline"},
			{"id": store.ReachPlatform, "slug": "platform", "name": "Whole platform"},
		},
		"role_statuses": []map[string]any{
			{"id": store.RoleDraft, "slug": "draft"}, {"id": store.RoleActive, "slug": "active"},
			{"id": store.RoleSuspended, "slug": "suspended"}, {"id": store.RoleRetired, "slug": "retired"},
		},
		"membership_statuses": []map[string]any{
			{"id": store.MembershipActive, "slug": "active"}, {"id": store.MembershipSuspended, "slug": "suspended"},
			{"id": store.MembershipRevoked, "slug": "revoked"}, {"id": store.MembershipBlocked, "slug": "blocked"},
		},
		"request_kinds": []map[string]any{
			{"id": store.RequestAssign, "slug": "assign"}, {"id": store.RequestApply, "slug": "apply"},
			{"id": store.RequestTransfer, "slug": "transfer"}, {"id": store.RequestRevoke, "slug": "revoke"},
			{"id": store.RequestReactivate, "slug": "reactivate"},
		},
		"request_statuses": []map[string]any{
			{"id": store.RequestPending, "slug": "pending"}, {"id": store.RequestApproved, "slug": "approved"},
			{"id": store.RequestRejected, "slug": "rejected"}, {"id": store.RequestCancelled, "slug": "cancelled"},
			{"id": store.RequestExpired, "slug": "expired"},
		},
		"dispositions": []map[string]any{
			{"id": store.DispositionKeep, "slug": "keep", "name": "Keep downline in place"},
			{"id": store.DispositionReparent, "slug": "reparent", "name": "Move downline to the upline"},
			{"id": store.DispositionSuspend, "slug": "suspend", "name": "Suspend downline"},
		},
		"referral": h.svc.ReferralSettings(),
	})
}

func (h *handlers) roleGet(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.GetRole(r.Context(), h.actor(p), pathRef(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) roleCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var in roles.CreateRoleInput
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.CreateRole(r.Context(), h.actor(p), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Role created.", out)
}

func (h *handlers) roleUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	var in roles.UpdateRoleInput
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.UpdateRole(r.Context(), h.actor(p), pathRef(r), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role updated.", out)
}

func (h *handlers) rolePermissionsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Permissions []roles.PermReachInput `json:"permissions"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.SetRolePermissions(r.Context(), h.actor(p), pathRef(r), req.Permissions)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Permissions saved.", out)
}

func (h *handlers) roleChildrenPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		ChildRoles []string `json:"child_roles"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.SetRoleChildren(r.Context(), h.actor(p), pathRef(r), req.ChildRoles)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Hierarchy saved.", out)
}

func (h *handlers) roleUplinesPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Uplines []string `json:"upline_roles"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.SetRoleUplines(r.Context(), h.actor(p), pathRef(r), req.Uplines)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Upline roles saved.", out)
}

func (h *handlers) roleFormPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Fields store.FormFields `json:"fields"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.SetRoleForm(r.Context(), h.actor(p), pathRef(r), req.Fields)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Application form saved.", out)
}

// roleApplicationForm is the candidate-facing form: any signed-in user may
// read it (it is what the app renders before they apply).
func (h *handlers) roleApplicationForm(w http.ResponseWriter, r *http.Request, _ principal) {
	out, err := h.roles.ApplicationFormFor(pathRef(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) roleStatusPost(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Status int16 `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.SetRoleStatus(r.Context(), h.actor(p), pathRef(r), req.Status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role status updated.", out)
}

// roleRetire: POST /v1/roles/{ref}/retire — retire a role, deciding what
// happens to its live members (move them to another role, or revoke all).
func (h *handlers) roleRetire(w http.ResponseWriter, r *http.Request, p principal) {
	var req roles.RetireRoleInput
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.RetireRole(r.Context(), h.actor(p), pathRef(r), req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role retired.", out)
}

func (h *handlers) roleDelete(w http.ResponseWriter, r *http.Request, p principal) {
	if err := h.roles.DeleteDraftRole(r.Context(), h.actor(p), pathRef(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Draft deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) roleVersions(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.RoleVersions(r.Context(), h.actor(p), pathRef(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

func (h *handlers) roleMembersList(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	out, next, err := h.roles.RoleMembers(r.Context(), h.actor(p), pathRef(r),
		strings.TrimSpace(q.Get("q")), q.Get("cursor"), queryInt(r, "limit"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

// ─── memberships, upline, downline ───────────────────────────────────────────

func (h *handlers) membershipsList(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	out, next, err := h.roles.ListMemberships(r.Context(), h.actor(p), roles.MembershipListInput{
		RoleRef: q.Get("role"), Status: queryInt16(r, "status"), Q: strings.TrimSpace(q.Get("q")),
		Cursor: q.Get("cursor"), Limit: queryInt(r, "limit"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) membershipGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.GetMembership(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// membershipFinance: GET /v1/memberships/{id}/finance?before=&rc_before= —
// read-only gift totals + recharge and withdrawal history for a downline
// member, membership-view gated. `before` pages withdrawals, `rc_before`
// pages recharges; each list is newest-first.
func (h *handlers) membershipFinance(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	rcBefore, _ := strconv.ParseInt(r.URL.Query().Get("rc_before"), 10, 64)
	out, err := h.roles.Finance(r.Context(), h.actor(p), id, before, rcBefore)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) membershipDownline(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	out, next, err := h.roles.Downline(r.Context(), h.actor(p), id, roles.DownlineInput{
		Depth: queryInt16(r, "depth"), RoleRef: q.Get("role"), Status: queryInt16(r, "status"),
		Q: strings.TrimSpace(q.Get("q")), Cursor: q.Get("cursor"), Limit: queryInt(r, "limit"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) membershipUpline(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Upline(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

func (h *handlers) membershipSummary(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Summary(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

func (h *handlers) membershipRevenue(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Revenue(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

type reasonBody struct {
	Reason string `json:"reason"`
	Note   string `json:"note"`
}

func (h *handlers) membershipTransition(kind string) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		id, err := pathID(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req reasonBody
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
		var (
			out roles.MembershipView
			msg string
		)
		a := h.actor(p)
		switch kind {
		case "suspend":
			out, err = h.roles.Suspend(r.Context(), a, id, req.Reason)
			msg = "Membership suspended."
		case "reactivate":
			out, err = h.roles.Reactivate(r.Context(), a, id, req.Reason)
			msg = "Membership active again."
		case "block":
			out, err = h.roles.Block(r.Context(), a, id, req.Reason)
			msg = "Membership blocked."
		default:
			out, err = h.roles.Unblock(r.Context(), a, id, req.Reason)
			msg = "Block removed."
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, msg, out)
	}
}

type transferBody struct {
	NewParentID  string `json:"new_parent_id"`
	ChildrenOnly bool   `json:"children_only"`
	Note         string `json:"note"`
}

func (h *handlers) parseTransfer(w http.ResponseWriter, r *http.Request) (roles.TransferInput, error) {
	id, err := pathID(r)
	if err != nil {
		return roles.TransferInput{}, err
	}
	var req transferBody
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		return roles.TransferInput{}, err
	}
	parent, err := parseOptionalID(req.NewParentID)
	if err != nil {
		return roles.TransferInput{}, httpx.E(http.StatusBadRequest, "invalid_parent", "new_parent_id is not valid.")
	}
	return roles.TransferInput{
		MembershipID: id, NewParentID: parent, ChildrenOnly: req.ChildrenOnly, Note: req.Note, IdempotencyKey: idem(r),
	}, nil
}

func (h *handlers) membershipTransferPreview(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := h.parseTransfer(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.PreviewTransfer(r.Context(), h.actor(p), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) membershipTransfer(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := h.parseTransfer(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Transfer(r.Context(), h.actor(p), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, requestMessage(out, "Transfer"), out)
}

func (h *handlers) membershipRevoke(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Disposition int16  `json:"disposition"`
		Reason      string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Revoke(r.Context(), h.actor(p), roles.RevokeInput{
		MembershipID: id, Disposition: req.Disposition, Reason: req.Reason, IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, requestMessage(out, "Removal"), out)
}

// membershipLeaveUpline: the member cuts their own link up (role kept). The
// role's policy is the gate; a reason is required and the upline is informed.
func (h *handlers) membershipLeaveUpline(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.LeaveUpline(r.Context(), h.actor(p), id, req.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "You left your upline. They have been informed.", out)
}

// membershipShiftUpline: the member asks to move under a new upline by that
// upline's referral code; the new upline approves or rejects.
func (h *handlers) membershipShiftUpline(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Code string `json:"code"`
		Note string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.ShiftUpline(r.Context(), h.actor(p), roles.ShiftUplineInput{
		MembershipID: id, ReferralCode: req.Code, Note: req.Note, IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Upline change request sent. Your new upline decides it.", out)
}

func (h *handlers) membershipReactivationRequest(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req reasonBody
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.RequestReactivation(r.Context(), h.actor(p), id, req.Note, idem(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, requestMessage(out, "Reactivation"), out)
}

// requestMessage tells the client whether the action completed or is waiting.
func requestMessage(v roles.RequestView, noun string) string {
	if v.Status == store.RequestApproved {
		return noun + " completed."
	}
	return noun + " request sent for approval."
}

// ─── delegations ─────────────────────────────────────────────────────────────

func (h *handlers) delegationCreate(w http.ResponseWriter, r *http.Request, p principal) {
	from, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		ToMembershipID string   `json:"to_membership_id"`
		Permissions    []string `json:"permissions"`
		Reach          int16    `json:"reach"`
		ExpiresAt      string   `json:"expires_at"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	to, err := parseOptionalID(req.ToMembershipID)
	if err != nil || to == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_target", "to_membership_id is required."))
		return
	}
	expires, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Delegate(r.Context(), h.actor(p), roles.DelegateInput{
		FromMembershipID: from, ToMembershipID: to, PermissionSlugs: req.Permissions, Reach: req.Reach, ExpiresAt: expires,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Delegation created.", out)
}

func (h *handlers) delegationsList(w http.ResponseWriter, r *http.Request, p principal) {
	from, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, next, err := h.roles.ListDelegations(r.Context(), h.actor(p), from, r.URL.Query().Get("cursor"), queryInt(r, "limit"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) delegationRevoke(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.RevokeDelegation(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Delegation revoked.", out)
}

// ─── requests: assign / apply / approve / reject / cancel ────────────────────

func (h *handlers) requestAssign(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		UserID       any    `json:"user_id"`
		Role         string `json:"role"`
		ParentID     any    `json:"parent_id"`
		ReferralCode string         `json:"referral_code"`
		ApproveNow   bool           `json:"approve_now"`
		Note         string         `json:"note"`
		Form         map[string]any `json:"form"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, err := coerceID(req.UserID)
	if err != nil || userID == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_user", "Pick a valid account."))
		return
	}
	parent, err := coerceID(req.ParentID)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_parent", "parent_id is not valid."))
		return
	}
	out, err := h.roles.Assign(r.Context(), h.actor(p), roles.AssignInput{
		SubjectUserID: userID, RoleRef: req.Role, ParentID: parent, ReferralCode: req.ReferralCode,
		ApproveNow: req.ApproveNow, Note: req.Note, Form: req.Form, IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, requestMessage(out, "Assignment"), out)
}

func (h *handlers) requestApply(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Role         string         `json:"role"`
		ParentID     string         `json:"parent_id"`
		ReferralCode string         `json:"referral_code"`
		Note         string         `json:"note"`
		Form         map[string]any `json:"form"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	parent, err := parseOptionalID(req.ParentID)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_parent", "parent_id is not valid."))
		return
	}
	out, err := h.roles.Apply(r.Context(), h.actor(p), roles.ApplyInput{
		RoleRef: req.Role, ParentID: parent, ReferralCode: req.ReferralCode, Note: req.Note, Form: req.Form, IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Application sent. You will be notified once it is reviewed.", out)
}

// referralRedeem is the mobile "I have a code" entry: the code fixes both the
// role and the upline, so the body is just the code.
func (h *handlers) referralRedeem(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Code string         `json:"code"`
		Role string         `json:"role"`
		Note string         `json:"note"`
		Form map[string]any `json:"form"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(req.Code) == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_code", "Enter a referral code."))
		return
	}
	out, err := h.roles.Apply(r.Context(), h.actor(p), roles.ApplyInput{
		ReferralCode: req.Code, RoleRef: req.Role, Note: req.Note, Form: req.Form, IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Application sent to your upline for approval.", out)
}

func (h *handlers) referralLookup(w http.ResponseWriter, r *http.Request, _ principal) {
	out, err := h.roles.LookupCode(r.Context(), r.PathValue("code"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// publicJoin: GET /v1/public/join/{code}/{role} — unauthenticated landing for
// a shared application link (web when the app is not installed).
func (h *handlers) publicJoin(w http.ResponseWriter, r *http.Request) {
	out, err := h.roles.PublicJoin(r.Context(), r.PathValue("code"), r.PathValue("role"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// publicApply: POST /v1/public/join/{code}/{role} — submit without signing in.
// Finds or creates a passwordless account from email + name, then opens the
// same apply request an authenticated client would.
func (h *handlers) publicApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email     string         `json:"email"`
		FullName  string         `json:"full_name"`
		Phone     string         `json:"phone"`
		Note      string         `json:"note"`
		Form      map[string]any `json:"form"`
		DeviceKey string         `json:"device_key"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, err := h.svc.EnsureApplicant(r.Context(), auth.EnsureApplicantInput{
		Email: req.Email, FullName: req.FullName, Phone: req.Phone, DeviceKey: req.DeviceKey,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.Apply(r.Context(), roles.Actor{UserID: userID}, roles.ApplyInput{
		RoleRef:        r.PathValue("role"),
		ReferralCode:   r.PathValue("code"),
		Note:           req.Note,
		Form:           req.Form,
		IdempotencyKey: idem(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Application sent. You will be notified once it is reviewed.", out)
}

func (h *handlers) requestsInbox(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status := queryInt16(r, "status")
	if status == 0 {
		status = store.RequestPending
	}
	out, next, err := h.roles.Inbox(r.Context(), h.actor(p), roles.InboxInput{
		Status: status, Kind: queryInt16(r, "kind"), RoleRef: q.Get("role"), Cursor: q.Get("cursor"), Limit: queryInt(r, "limit"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) requestsInboxCount(w http.ResponseWriter, r *http.Request, p principal) {
	n, err := h.roles.InboxCount(r.Context(), h.actor(p))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]int64{"pending": n})
}

func (h *handlers) requestGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.GetRequest(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) requestDecide(kind string) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		id, err := pathID(r)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		var req reasonBody
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
		var (
			out roles.RequestView
			msg string
		)
		a := h.actor(p)
		switch kind {
		case "approve":
			out, err = h.roles.Approve(r.Context(), a, id, req.Note)
			msg = "Request approved."
		case "reject":
			out, err = h.roles.Reject(r.Context(), a, id, req.Reason)
			msg = "Request rejected."
		default:
			out, err = h.roles.Cancel(r.Context(), a, id, req.Reason)
			msg = "Request cancelled."
		}
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, msg, out)
	}
}

// ─── me ──────────────────────────────────────────────────────────────────────

func (h *handlers) myMemberships(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.MyMemberships(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

// myWorkspace is the app's single call for "what can I do in the
// organisation": memberships held, who each reports to, which roles each
// may recruit (with form size), and the actions the caller may take on their
// downline. The server re-checks every action when it is attempted.
func (h *handlers) myWorkspace(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.Workspace(r.Context(), h.actor(p))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) myRoleRequests(w http.ResponseWriter, r *http.Request, p principal) {
	out, next, err := h.roles.MyRequests(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryInt(r, "limit"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) myReferralCodes(w http.ResponseWriter, r *http.Request, p principal) {
	out, err := h.roles.MyReferralCodes(r.Context(), p.UserID, h.publicWeb())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, "")
}

// ─── per-user organisation view (dashboard user page) ────────────────────────

func (h *handlers) userOrganisation(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, err := h.roles.UserOrganisation(r.Context(), h.actor(p), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) userRoleRequests(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, next, err := h.roles.UserRequests(r.Context(), h.actor(p), id, r.URL.Query().Get("cursor"), queryInt(r, "limit"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}

func (h *handlers) rolesAudit(w http.ResponseWriter, r *http.Request, p principal) {
	out, next, err := h.roles.Audit(r.Context(), h.actor(p), store.AuditQuery{
		EntityType: queryInt16(r, "entity_type"), EntityID: queryID(r, "entity_id"),
		SubjectID: queryID(r, "subject_id"), ActorID: queryID(r, "actor_id"),
		BeforeID: queryID(r, "cursor"), Limit: queryInt(r, "limit"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, out, next)
}
