package api

import (
	"net/http"
	"strconv"

	"xani.dev/identity/internal/auth"
	"xani.dev/pkg/httpx"
)

// Permission catalog CRUD + referral settings. Role definitions, memberships,
// approvals and referral codes live in roles_handlers.go.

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

func pathSmallID(r *http.Request) (int16, error) {
	raw := r.PathValue("id")
	n, err := strconv.ParseInt(raw, 10, 16)
	if err != nil || n < 1 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "Role or permission id is invalid.")
	}
	return int16(n), nil
}
