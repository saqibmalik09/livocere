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

func (h *handlers) rewardRulesList(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListRewardRules(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) rewardRuleCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Trigger string `json:"trigger"`
		RoleID  int16  `json:"role_id"`
		ItemID  string `json:"item_id"`
		Days    int    `json:"days"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	itemID, _ := strconv.ParseInt(strings.TrimSpace(req.ItemID), 10, 64)
	if itemID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_item", "Pick an item from My Bag."))
		return
	}
	if req.Days < 0 || req.Days > 3650 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_days", "Days must be 0–3650 (0 = permanent)."))
		return
	}
	trig := strings.ToLower(strings.TrimSpace(req.Trigger))
	rule := store.RewardRule{ID: h.ids(), Trigger: trig, ItemID: itemID, Days: req.Days}
	if trig == "role" {
		if req.RoleID < 1 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_role", "Pick a role."))
			return
		}
		rid := req.RoleID
		rule.RoleID = &rid
	}
	out, err := h.store.UpsertRewardRule(r.Context(), rule)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrFrameUnavailable) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_item", "That item is not in My Bag."))
			return
		}
		msg := err.Error()
		if msg == "invalid trigger" {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_trigger", "Choose signup or role."))
			return
		}
		if msg == "role required" {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_role", "Pick a role."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", out)
}

func (h *handlers) rewardRuleDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteRewardRule(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That pack is gone."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Removed.", map[string]any{})
}

func (h *handlers) rewardGrantsList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	var beforeID, itemID int64
	if raw := strings.TrimSpace(q.Get("before_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "before_id must be an integer."))
			return
		}
		beforeID = n
	}
	if raw := strings.TrimSpace(q.Get("item_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_item", "item_id must be an integer."))
			return
		}
		itemID = n
	}
	list, err := h.store.ListRewardGrants(r.Context(), q.Get("trigger"), itemID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	views := make([]map[string]any, 0, len(list))
	for _, f := range list {
		views = append(views, map[string]any{
			"id":         strconv.FormatInt(f.ID, 10),
			"user_id":    strconv.FormatInt(f.UserID, 10),
			"item_id":    strconv.FormatInt(f.ItemID, 10),
			"kind":       f.Kind,
			"source":     f.Source,
			"days":       f.Days,
			"active":     f.Active,
			"expired":    f.Expired(now),
			"created_at": f.CreatedAt,
			"expires_at": f.ExpiresAt,
			"item_title": f.ItemTitle,
			"username":   f.Username,
			"full_name":  f.FullName,
		})
	}
	page := 50
	if limit > 0 && limit <= 100 {
		page = limit
	}
	next := ""
	if len(list) >= page {
		next = strconv.FormatInt(list[len(list)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", views, next)
}

func (h *handlers) rewardPeople(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rule, err := h.store.GetRewardRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That pack is gone."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	var before int64
	if raw := strings.TrimSpace(r.URL.Query().Get("before_id")); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "before_id must be an integer."))
			return
		}
		before = n
	}
	list, err := h.store.ListRewardPeople(r.Context(), rule, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	page := 50
	if limit > 0 && limit <= 100 {
		page = limit
	}
	next := ""
	if len(list) >= page {
		next = strconv.FormatInt(list[len(list)-1].UserID, 10)
	}
	httpx.WriteList(w, "OK", list, next)
}

func (h *handlers) rewardGrantEligible(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rule, err := h.store.GetRewardRule(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That pack is gone."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	n, err := h.store.GrantRewardRuleBatch(r.Context(), rule, h.ids, 50)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Granted.", map[string]any{"granted": n})
}
