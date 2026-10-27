package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// ─── Promotional grants ───────────────────────────────────────────────────────
// Bulk-assign a frame/badge/entrance to selected roles (or all users) for a
// timed window. Grants auto-expire at ends_at via user_frames.expires_at
// without any background job. The batch endpoint must be called repeatedly
// (each call grants up to 50 users) until it returns granted=0.

func promoView(p store.RewardPromo) map[string]any {
	roleIDs := make([]string, 0, len(p.RoleIDs))
	for _, id := range p.RoleIDs {
		roleIDs = append(roleIDs, strconv.FormatInt(id, 10))
	}
	return map[string]any{
		"id":          strconv.FormatInt(p.ID, 10),
		"name":        p.Name,
		"item_id":     strconv.FormatInt(p.ItemID, 10),
		"item_kind":   p.ItemKind,
		"item_title":  p.ItemTitle,
		"preview_key": p.PreviewKey,
		"role_ids":    roleIDs,
		"starts_at":   p.StartsAt.UTC().Format(time.RFC3339),
		"ends_at":     p.EndsAt.UTC().Format(time.RFC3339),
		"status":      p.Status,
		"granted":     p.Granted,
		"created_at":  p.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// adminListPromos: GET /v1/admin/reward-promos
func (h *handlers) adminListPromos(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListRewardPromos(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, promoView(p))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": out})
}

// adminCreatePromo: POST /v1/admin/reward-promos
// {"name","item_id","role_ids":[],"starts_at","ends_at"}
// role_ids empty or omitted → all users.
func (h *handlers) adminCreatePromo(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Name     string   `json:"name"`
		ItemID   string   `json:"item_id"`
		RoleIDs  []string `json:"role_ids"`
		StartsAt string   `json:"starts_at"`
		EndsAt   string   `json:"ends_at"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	itemID, _ := strconv.ParseInt(strings.TrimSpace(req.ItemID), 10, 64)
	if itemID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_item", "Provide a valid item_id."))
		return
	}
	startsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.StartsAt))
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_starts_at", "starts_at must be RFC 3339."))
		return
	}
	endsAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.EndsAt))
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_ends_at", "ends_at must be RFC 3339."))
		return
	}
	if !endsAt.After(startsAt) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_window", "ends_at must be after starts_at."))
		return
	}
	if endsAt.Before(time.Now()) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "already_expired", "ends_at is in the past."))
		return
	}
	roleIDs := make([]int64, 0, len(req.RoleIDs))
	for _, s := range req.RoleIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil || id < 1 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_role_id", "role_ids must be numeric IDs."))
			return
		}
		roleIDs = append(roleIDs, id)
	}
	actor := p.UserID
	promo, err := h.store.CreateRewardPromo(r.Context(), store.RewardPromo{
		ID: h.ids(), Name: strings.TrimSpace(req.Name), ItemID: itemID,
		RoleIDs: roleIDs, StartsAt: startsAt, EndsAt: endsAt,
		CreatedBy: &actor,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Promo created.", promoView(promo))
}

// adminGrantPromo: POST /v1/admin/reward-promos/{id}/grant
// Grants up to 50 users this call. Keep calling until granted=0.
// Also auto-ends any promo whose window has already closed.
func (h *handlers) adminGrantPromo(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Housekeeping: flip any overdue active promos to 'ended' (cheap scan
	// via the partial index — effectively a no-op most of the time).
	_ = h.store.EndExpiredPromos(r.Context())

	promo, err := h.store.GetRewardPromo(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Promo not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if promo.Status == "cancelled" || promo.Status == "ended" {
		httpx.WriteJSON(w, http.StatusOK, "Nothing to grant — promo is "+promo.Status+".", map[string]any{"granted": 0, "promo": promoView(promo)})
		return
	}
	if time.Now().Before(promo.StartsAt) {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "not_started", "Promo has not started yet."))
		return
	}
	n, err := h.store.GrantPromoBatch(r.Context(), promo, h.ids, 50)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	promo, _ = h.store.GetRewardPromo(r.Context(), id) // refresh status + counter
	msg := strconv.Itoa(n) + " grant(s) issued this batch."
	if n == 0 {
		msg = "All eligible users have been granted."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{"granted": n, "promo": promoView(promo)})
}

// adminCancelPromo: POST /v1/admin/reward-promos/{id}/cancel
// Expires all active grants immediately and marks the promo cancelled.
func (h *handlers) adminCancelPromo(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	promo, err := h.store.GetRewardPromo(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Promo not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if promo.Status == "cancelled" || promo.Status == "ended" {
		httpx.WriteJSON(w, http.StatusOK, "Already "+promo.Status+".", promoView(promo))
		return
	}
	if err := h.store.ExpirePromoGrants(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	promo, _ = h.store.GetRewardPromo(r.Context(), id)
	httpx.WriteJSON(w, http.StatusOK, "Promo cancelled and all grants expired.", promoView(promo))
}
