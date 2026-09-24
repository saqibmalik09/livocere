package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/pkg/httpx"
)

func (h *handlers) createRole(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Name                string   `json:"name"`
		Slug                string   `json:"slug"`
		Scope               int16    `json:"scope"`
		ParentRoleID        *int16   `json:"parent_role_id"`
		Permissions         []string `json:"permissions"`
		ReferralTargetRoles []string `json:"referral_target_roles"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.svc.CreateRole(r.Context(), auth.CreateRoleInput{
		Name: req.Name, Slug: req.Slug, Scope: req.Scope, ParentRoleID: req.ParentRoleID,
		PermissionSlugs: req.Permissions, ReferralTargetRoleSlugs: req.ReferralTargetRoles,
		ActorID: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Role created.", view)
}

func (h *handlers) updateRole(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathSmallID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Name                string   `json:"name"`
		ParentRoleID        *int16   `json:"parent_role_id"`
		ClearParent         bool     `json:"clear_parent"`
		Permissions         []string `json:"permissions"`
		SetPermissions      *bool    `json:"set_permissions"`
		ReferralTargetRoles []string `json:"referral_target_roles"`
		SetReferralTargets  *bool    `json:"set_referral_targets"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	setPerms := req.Permissions != nil || (req.SetPermissions != nil && *req.SetPermissions)
	setTargets := req.ReferralTargetRoles != nil || (req.SetReferralTargets != nil && *req.SetReferralTargets)
	if req.SetPermissions != nil {
		setPerms = *req.SetPermissions
	}
	if req.SetReferralTargets != nil {
		setTargets = *req.SetReferralTargets
	}
	view, err := h.svc.UpdateRole(r.Context(), auth.UpdateRoleInput{
		RoleID: id, Name: req.Name, ParentRoleID: req.ParentRoleID, ClearParent: req.ClearParent,
		PermissionSlugs: req.Permissions, SetPermissions: setPerms,
		ReferralTargetRoleSlugs: req.ReferralTargetRoles, SetReferralTargets: setTargets,
		ActorID: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role updated.", view)
}

func (h *handlers) deleteRole(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathSmallID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.DeleteRole(r.Context(), id, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) createPermission(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	perm, err := h.svc.CreatePermission(r.Context(), auth.CreatePermissionInput{
		Slug: req.Slug, Name: req.Name, Category: req.Category, ActorID: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Permission created.", perm)
}

func (h *handlers) updatePermission(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathSmallID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Name     string `json:"name"`
		Category string `json:"category"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	perm, err := h.svc.UpdatePermission(r.Context(), id, req.Name, req.Category, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Permission updated.", perm)
}

func (h *handlers) deletePermission(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathSmallID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.DeletePermission(r.Context(), id, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Permission deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) referralSettingsGet(w http.ResponseWriter, r *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", h.svc.ReferralSettings())
}

func (h *handlers) referralSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		CodeLength int `json:"code_length"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.svc.SetReferralCodeLength(r.Context(), req.CodeLength, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Referral settings saved.", view)
}

func (h *handlers) myReferralCodes(w http.ResponseWriter, r *http.Request, p principal) {
	codes, err := h.svc.MyReferralCodes(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ref := h.svc.RefData()
	out := make([]map[string]any, 0, len(codes))
	for _, c := range codes {
		slug, name := "", ""
		if role, ok := ref.RoleByID(c.RoleID); ok {
			slug, name = role.Slug, role.Name
		}
		out = append(out, map[string]any{
			"code": c.Code, "role_id": c.RoleID, "role_slug": slug, "role_name": name,
			"created_at": c.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"codes": out})
}

func (h *handlers) myDownline(w http.ResponseWriter, r *http.Request, p principal) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var afterAt *time.Time
	var afterID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("after_at")); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_at must be RFC3339."))
			return
		}
		afterAt = &t
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("after_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_id must be an integer."))
			return
		}
		afterID = id
	}
	list, err := h.svc.ListDownline(r.Context(), p.UserID, afterAt, afterID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) roleMembers(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathSmallID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	list, err := h.svc.SearchRoleMembers(r.Context(), id, q, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) roleApplicationCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		UserID   string `json:"user_id"`
		Role     string `json:"role"`
		UplineID string `json:"upline_user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, err := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	if err != nil || userID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_user", "Pick a valid account."))
		return
	}
	var uplineID int64
	if raw := strings.TrimSpace(req.UplineID); raw != "" {
		uplineID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || uplineID < 1 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_upline", "Pick a valid upline account."))
			return
		}
	}
	if err := h.svc.ApplyRoleApplication(r.Context(), auth.RoleApplicationInput{
		UserID: userID, RoleSlug: req.Role, UplineID: uplineID, ActorID: p.UserID,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role assigned.", map[string]bool{"assigned": true})
}

func (h *handlers) roleApplicationShiftSource(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.svc.ShiftSource(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", view)
}

func (h *handlers) roleApplicationShiftPreview(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := parseShiftInput(w, r, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prev, err := h.svc.PreviewShiftDownlines(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", prev)
}

func (h *handlers) roleApplicationShiftConfirm(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := parseShiftInput(w, r, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prev, err := h.svc.ShiftDownlines(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Downline shifted.", prev)
}

func parseShiftInput(w http.ResponseWriter, r *http.Request, p principal) (auth.ShiftDownlineInput, error) {
	var req struct {
		FromUserID string `json:"from_user_id"`
		ToUserID   string `json:"to_user_id"`
		ToRole     string `json:"to_role"`
		Mode       string `json:"mode"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		return auth.ShiftDownlineInput{}, err
	}
	fromID, err := strconv.ParseInt(strings.TrimSpace(req.FromUserID), 10, 64)
	if err != nil || fromID < 1 {
		return auth.ShiftDownlineInput{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick the current account.")
	}
	toID, err := strconv.ParseInt(strings.TrimSpace(req.ToUserID), 10, 64)
	if err != nil || toID < 1 {
		return auth.ShiftDownlineInput{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick the destination account.")
	}
	return auth.ShiftDownlineInput{
		FromUserID: fromID, ToUserID: toID, ToRoleSlug: req.ToRole, Mode: req.Mode, ActorID: p.UserID,
	}, nil
}

func pathSmallID(r *http.Request) (int16, error) {
	raw := r.PathValue("id")
	n, err := strconv.ParseInt(raw, 10, 16)
	if err != nil || n < 1 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "Role or permission id is invalid.")
	}
	return int16(n), nil
}
