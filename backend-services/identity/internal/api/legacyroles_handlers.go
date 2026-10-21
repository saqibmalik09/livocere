package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/legacyroles"
	"xani.dev/pkg/httpx"
)

// Legacy import console. Temporary: it exists to carry the previous app's
// role holders and wallets over by email and is switched off once the
// backup is consumed. Same reach as placing people in roles platform-wide,
// or the settings admin who flips feature switches.
var legacyRolesPerms = []string{"admin.assign_roles", "memberships.create", "admin.manage_settings"}

func (h *handlers) legacyReady(w http.ResponseWriter) bool {
	if h.legacy == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "legacy_unavailable", "The legacy import is not configured on this server."))
		return false
	}
	return true
}

// legacyScope reads the optional run / revert scope from the body.
func legacyScope(w http.ResponseWriter, r *http.Request) (legacyroles.RunOptions, bool) {
	var in struct {
		LegacyRole string   `json:"legacy_role"`
		IDs        []string `json:"ids"`
	}
	if r.ContentLength != 0 {
		if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
			httpx.WriteError(w, err)
			return legacyroles.RunOptions{}, false
		}
	}
	opt := legacyroles.RunOptions{LegacyRole: strings.TrimSpace(in.LegacyRole)}
	for _, raw := range in.IDs {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			opt.IDs = append(opt.IDs, id)
		}
	}
	if len(in.IDs) > 0 && len(opt.IDs) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_ids", "Those ids are not valid."))
		return opt, false
	}
	return opt, true
}

// adminLegacyRoles: GET /v1/admin/legacy-roles → summary, mapping, live roles, balances.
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

// adminLegacyRolesMap: PUT /v1/admin/legacy-roles/map {legacy_role, role_id, enabled, auto_approve}
func (h *handlers) adminLegacyRolesMap(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	var in struct {
		LegacyRole  string `json:"legacy_role"`
		RoleID      int16  `json:"role_id"`
		Enabled     bool   `json:"enabled"`
		AutoApprove bool   `json:"auto_approve"`
	}
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.legacy.SetMap(r.Context(), in.LegacyRole, in.RoleID, in.Enabled, in.AutoApprove, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminLegacyRoles(w, r, p)
}

// adminLegacyRolesRun: POST /v1/admin/legacy-roles/run {legacy_role?, ids?} → one pass now.
func (h *handlers) adminLegacyRolesRun(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	if !h.legacy.Enabled() {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "legacy_disabled", "Turn the import on first."))
		return
	}
	opt, ok := legacyScope(w, r)
	if !ok {
		return
	}
	res, err := h.legacy.Sweep(r.Context(), opt)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// adminLegacyRolesRevertPreview: GET /v1/admin/legacy-roles/revert?legacy_role=
// → every request and membership the import created in that scope, i.e.
// exactly what POST with the same scope would undo.
func (h *handlers) adminLegacyRolesRevertPreview(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	items, err := h.legacy.RevertPreview(r.Context(), legacyroles.RunOptions{LegacyRole: strings.TrimSpace(r.URL.Query().Get("legacy_role"))})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, items, "")
}

// adminLegacyRolesRevert: POST /v1/admin/legacy-roles/revert {legacy_role?, ids?}
func (h *handlers) adminLegacyRolesRevert(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	opt, ok := legacyScope(w, r)
	if !ok {
		return
	}
	res, err := h.legacy.Revert(r.Context(), opt, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// adminLegacyRolesClaims: GET /v1/admin/legacy-roles/claims?state=&legacy_role=&q=&before=&limit=&plan=1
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
		Plan:       r.URL.Query().Get("plan") != "0",
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	writePage(w, items, next)
}

// adminLegacyRolesRetry: POST /v1/admin/legacy-roles/claims/{id}/retry
func (h *handlers) adminLegacyRolesRetry(w http.ResponseWriter, r *http.Request, _ principal) {
	h.legacyClaimAction(w, r, h.legacy.Retry)
}

// adminLegacyRolesSkip: POST /v1/admin/legacy-roles/claims/{id}/skip
func (h *handlers) adminLegacyRolesSkip(w http.ResponseWriter, r *http.Request, _ principal) {
	h.legacyClaimAction(w, r, h.legacy.Skip)
}

func (h *handlers) legacyClaimAction(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, id int64) error) {
	if !h.legacyReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := fn(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"ok": true})
}

// ─── balances ────────────────────────────────────────────────────────────────

// adminLegacyBalancesEnabled: PUT /v1/admin/legacy-roles/balances/enabled {enabled}
func (h *handlers) adminLegacyBalancesEnabled(w http.ResponseWriter, r *http.Request, p principal) {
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
	if err := h.legacy.SetBalancesEnabled(r.Context(), in.Enabled); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.adminLegacyRoles(w, r, p)
}

// adminLegacyBalances: GET /v1/admin/legacy-roles/balances?state=&q=&before=&limit=
func (h *handlers) adminLegacyBalances(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.legacyReady(w) {
		return
	}
	items, next, err := h.legacy.ListBalances(r.Context(), legacyroles.BalanceFilter{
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

// adminLegacyBalancesRun: POST /v1/admin/legacy-roles/balances/run {ids?}
func (h *handlers) adminLegacyBalancesRun(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	if !h.legacy.BalancesEnabled() {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "legacy_disabled", "Turn the balances import on first."))
		return
	}
	opt, ok := legacyScope(w, r)
	if !ok {
		return
	}
	res, err := h.legacy.SweepBalances(r.Context(), opt, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// adminLegacyBalancesRevert: POST /v1/admin/legacy-roles/balances/revert {ids?}
func (h *handlers) adminLegacyBalancesRevert(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.legacyReady(w) {
		return
	}
	opt, ok := legacyScope(w, r)
	if !ok {
		return
	}
	res, err := h.legacy.RevertBalances(r.Context(), opt, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// adminLegacyBalanceSkip / Retry: POST /v1/admin/legacy-roles/balances/{id}/skip|retry
func (h *handlers) adminLegacyBalanceSkip(w http.ResponseWriter, r *http.Request, _ principal) {
	h.legacyClaimAction(w, r, h.legacy.SkipBalance)
}

func (h *handlers) adminLegacyBalanceRetry(w http.ResponseWriter, r *http.Request, _ principal) {
	h.legacyClaimAction(w, r, h.legacy.RetryBalance)
}
