package api

import (
	"net/http"

	"xani.dev/identity/internal/legacyroles"
	"xani.dev/pkg/httpx"
)

// Legacy role import console. Temporary: it exists to carry the previous
// app's role holders over by email and is switched off once the backup is
// consumed. Same reach as placing people in roles platform-wide, or the
// settings admin who flips feature switches.
var legacyRolesPerms = []string{"admin.assign_roles", "memberships.create", "admin.manage_settings"}

func (h *handlers) legacyReady(w http.ResponseWriter) bool {
	if h.legacy == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "legacy_unavailable", "The legacy import is not configured on this server."))
		return false
	}
	return true
}

// adminLegacyRoles: GET /v1/admin/legacy-roles → summary, mapping, live roles.
func (h *handlers) adminLegacyRoles(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	out, err := h.legacy.Summary(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// adminLegacyRolesEnabled: PUT /v1/admin/legacy-roles/enabled {enabled}
func (h *handlers) adminLegacyRolesEnabled(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.legacy.SetEnabled(r.Context(), in.Enabled); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminLegacyRoles(w, r, p)
}

// adminLegacyRolesMap: PUT /v1/admin/legacy-roles/map {legacy_role, role_id, enabled}
func (h *handlers) adminLegacyRolesMap(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	var in struct {
		LegacyRole string `json:"legacy_role"`
		RoleID     int16  `json:"role_id"`
		Enabled    bool   `json:"enabled"`
	}
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.legacy.SetMap(r.Context(), in.LegacyRole, in.RoleID, in.Enabled); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminLegacyRoles(w, r, p)
}

// adminLegacyRolesRun: POST /v1/admin/legacy-roles/run → one full pass now.
func (h *handlers) adminLegacyRolesRun(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	if !h.legacy.Enabled() {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "legacy_disabled", "Turn the import on first."))
		return
	}
	res, err := h.legacy.Sweep(r.Context(), true)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// adminLegacyRolesClaims: GET /v1/admin/legacy-roles/claims?state=&legacy_role=&q=&before=&limit=
func (h *handlers) adminLegacyRolesClaims(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	items, next, err := h.legacy.List(r.Context(), legacyroles.ListFilter{
		State:      queryInt16(r, "state"),
		LegacyRole: r.URL.Query().Get("legacy_role"),
		Query:      r.URL.Query().Get("q"),
		Before:     queryID(r, "before"),
		Limit:      queryInt(r, "limit"),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, items, next)
}

// adminLegacyRolesRetry: POST /v1/admin/legacy-roles/claims/{id}/retry
func (h *handlers) adminLegacyRolesRetry(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.legacy.Retry(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"retried": true})
}
