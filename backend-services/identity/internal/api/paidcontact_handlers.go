package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/paidcontact"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Paid chat & calls: senders pay receivers per message / conversation /
// call / minute under admin role-to-role rules or the receiver's own price.
// The console owns the panel and the rules; the app reads its policy card,
// earnings, history and claims.

const permPaidContact = "paid_contact.manage"

func (h *handlers) paidReady(w http.ResponseWriter) bool {
	if h.paid == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Paid chat & calls is not available."))
		return false
	}
	return true
}

// ─── user ────────────────────────────────────────────────────────────────────

// myPaidContact: GET /v1/me/paid-contact — policy card, own rates, promo
// allowance and earnings summary. enabled=false = the app hides the entry.
func (h *handlers) myPaidContact(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	out, err := h.paid.UserOverview(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// myPaidContactRates: PUT /v1/me/paid-contact/rates {message_price, message_unit, …}
func (h *handlers) myPaidContactRates(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	var req store.PaidChannelRates
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	saved, err := h.paid.SetOwnRates(r.Context(), p.UserID, req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"own_rates": saved})
}

// myPaidContactRatesClear: DELETE /v1/me/paid-contact/rates — back to admin rules.
func (h *handlers) myPaidContactRatesClear(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	if err := h.paid.ClearOwnRates(r.Context(), p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Cleared.", map[string]any{"cleared": true})
}

// myPaidContactHistory: GET /v1/me/paid-contact/history?side=earned|paid&status=&range=today|week|month|all&conversation_id=&before=&limit=
func (h *handlers) myPaidContactHistory(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	q := r.URL.Query()
	side := strings.TrimSpace(q.Get("side"))
	switch side {
	case "", "earned", "paid":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_side", "side must be earned or paid."))
		return
	}
	status := strings.TrimSpace(q.Get("status"))
	switch status {
	case "", "paid", "claimable", "claimed", "expired":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	convID, _ := strconv.ParseInt(q.Get("conversation_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.paid.History(r.Context(), p.UserID, side, status, q.Get("range"), convID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"charges": rows})
}

// myPaidContactByPeer: GET /v1/me/paid-contact/by-peer?range=&tz= — earnings
// grouped per chat per day ("from @x on <date>").
func (h *handlers) myPaidContactByPeer(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	q := r.URL.Query()
	rows, err := h.paid.EarnedByPeerDay(r.Context(), p.UserID, q.Get("range"), q.Get("tz"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"groups": rows})
}

// myPaidContactClaim: POST /v1/me/paid-contact/claim {"client_id"}
func (h *handlers) myPaidContactClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.paidReady(w) {
		return
	}
	var req struct {
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.paid.Claim(r.Context(), p.UserID, strings.TrimSpace(req.ClientID))
	if err != nil {
		switch {
		case errors.Is(err, paidcontact.ErrNothingToClaim):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
		case errors.Is(err, paidcontact.ErrBadRequest):
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// ─── console: control panel ──────────────────────────────────────────────────

// adminPaidSettingsGet: GET /v1/admin/settings/paid-contact → {values, controls}
func (h *handlers) adminPaidSettingsGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	values := map[string]any{}
	schema := make([]map[string]any, 0, len(paidcontact.Controls))
	for _, c := range paidcontact.Controls {
		switch c.Kind {
		case "bool":
			values[c.Name] = h.settings.Bool(c.Key, c.Def.(bool))
		case "int":
			values[c.Name] = h.settings.Int(c.Key, c.Def.(int))
		default:
			values[c.Name] = h.settings.String(c.Key, c.Def.(string))
		}
		m := map[string]any{"name": c.Name, "kind": c.Kind, "group": c.Group, "label": c.Label, "help": c.Help}
		if c.Kind == "int" {
			m["min"], m["max"] = c.Min, c.Max
		}
		if len(c.Enum) > 0 {
			m["options"] = c.Enum
		}
		schema = append(schema, m)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"values": values, "controls": schema})
}

// adminPaidSettingsPut: PUT /v1/admin/settings/paid-contact {<control name>: value, …}
func (h *handlers) adminPaidSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Validate everything first so a bad field never leaves a half-saved panel.
	type pending struct {
		key string
		val any
	}
	saves := make([]pending, 0, len(req))
	strs := map[string]string{}
	for _, c := range paidcontact.Controls {
		raw, ok := req[c.Name]
		if !ok {
			continue
		}
		switch c.Kind {
		case "bool":
			var b bool
			if err := json.Unmarshal(raw, &b); err != nil {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be on or off."))
				return
			}
			saves = append(saves, pending{c.Key, b})
		case "int":
			var n int
			if err := json.Unmarshal(raw, &n); err != nil || n < c.Min || n > c.Max {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
					fmt.Sprintf("%s must be between %d and %d.", c.Label, c.Min, c.Max)))
				return
			}
			saves = append(saves, pending{c.Key, n})
		default:
			var s string
			if err := json.Unmarshal(raw, &s); err != nil || len(s) > 200 {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name, c.Label+" must be a short text value."))
				return
			}
			s = strings.TrimSpace(s)
			switch c.Kind {
			case "enum":
				if !contains(c.Enum, s) {
					httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
						c.Label+" must be one of: "+strings.Join(c.Enum, ", ")+"."))
					return
				}
			case "roles":
				s = joinRoleIDs(paidcontact.ParseRoleIDs(s))
			case "datetime":
				if _, ok := paidcontact.ParseTime(s); !ok {
					httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name,
						c.Label+" must be a date and time (RFC 3339, e.g. 2026-12-31T23:59:00Z) or empty."))
					return
				}
			case "username":
				s = strings.TrimPrefix(s, "@")
				if s != "" {
					if id, err := h.store.UserIDByUsername(r.Context(), s); err != nil || id == 0 {
						httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+c.Name, "No account has the username @"+s+"."))
						return
					}
				}
			}
			strs[c.Name] = s
			saves = append(saves, pending{c.Key, s})
		}
	}
	// Cross-field: the promotion window must be ordered.
	start := strs["promo_starts_at"]
	end := strs["promo_ends_at"]
	if start == "" {
		start = h.settings.String("paid_contact.promo_starts_at", "")
	}
	if end == "" {
		end = h.settings.String("paid_contact.promo_ends_at", "")
	}
	if st, ok1 := paidcontact.ParseTime(start); ok1 {
		if en, ok2 := paidcontact.ParseTime(end); ok2 && !st.IsZero() && !en.IsZero() && !en.After(st) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_promo_window", "Promotion end must be after its start."))
			return
		}
	}
	for _, s := range saves {
		b, _ := json.Marshal(s.val)
		if err := h.store.UpsertSetting(r.Context(), s.key, b); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(s.key, b)
	}
	if h.paid != nil {
		h.paid.Invalidate()
	}
	h.adminPaidSettingsGet(w, r, p)
}

func contains(list []string, v string) bool {
	for _, e := range list {
		if e == v {
			return true
		}
	}
	return false
}

func joinRoleIDs(ids []int16) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.Itoa(int(id)))
	}
	return strings.Join(parts, ",")
}

// ─── console: rules ──────────────────────────────────────────────────────────

type paidRateReq struct {
	Label       string  `json:"label"`
	Enabled     bool    `json:"enabled"`
	FromRoleIDs []int16 `json:"from_role_ids"`
	ToRoleIDs   []int16 `json:"to_role_ids"`
	Priority    int     `json:"priority"`
	store.PaidChannelRates
}

func parsePaidRate(req paidRateReq) (store.PaidRate, error) {
	r := store.PaidRate{
		Label: strings.TrimSpace(req.Label), Enabled: req.Enabled, Priority: req.Priority,
		FromRoleIDs: req.FromRoleIDs, ToRoleIDs: req.ToRoleIDs, PaidChannelRates: req.PaidChannelRates,
	}
	if r.FromRoleIDs == nil {
		r.FromRoleIDs = []int16{}
	}
	if r.ToRoleIDs == nil {
		r.ToRoleIDs = []int16{}
	}
	if r.Label == "" || len(r.Label) > 80 {
		return r, httpx.E(http.StatusBadRequest, "invalid_label", "Give the rule a label (max 80 chars).")
	}
	if r.Priority < -1000 || r.Priority > 1000 {
		return r, httpx.E(http.StatusBadRequest, "invalid_priority", "Priority must be between -1000 and 1000.")
	}
	if err := paidcontact.ValidateRates(&r.PaidChannelRates, 0); err != nil {
		return r, err
	}
	return r, nil
}

// adminPaidRates: GET /v1/admin/paid-contact/rates?include_archived=1
func (h *handlers) adminPaidRates(w http.ResponseWriter, r *http.Request, _ principal) {
	rows, err := h.store.ListPaidRates(r.Context(), r.URL.Query().Get("include_archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rates": rows})
}

// adminPaidRateCreate: POST /v1/admin/paid-contact/rates
func (h *handlers) adminPaidRateCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	var req paidRateReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parsePaidRate(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = h.ids()
	if err := h.store.CreatePaidRate(r.Context(), row); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.paid != nil {
		h.paid.Invalidate()
	}
	created, err := h.store.GetPaidRate(r.Context(), row.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", created)
}

// adminPaidRateUpdate: PUT /v1/admin/paid-contact/rates/{id}
func (h *handlers) adminPaidRateUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad rule id."))
		return
	}
	var req paidRateReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parsePaidRate(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = id
	if err := h.store.UpdatePaidRate(r.Context(), row); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Rule not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.paid != nil {
		h.paid.Invalidate()
	}
	updated, err := h.store.GetPaidRate(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", updated)
}

// adminPaidRateDelete: DELETE /v1/admin/paid-contact/rates/{id} (archive)
func (h *handlers) adminPaidRateDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad rule id."))
		return
	}
	if err := h.store.ArchivePaidRate(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Rule not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.paid != nil {
		h.paid.Invalidate()
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"archived": true})
}

// adminPaidCharges: GET /v1/admin/paid-contact/charges?user_id=&side=&status=&conversation_id=&before=&limit=
func (h *handlers) adminPaidCharges(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	convID, _ := strconv.ParseInt(q.Get("conversation_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	status := strings.TrimSpace(q.Get("status"))
	switch status {
	case "", "paid", "claimable", "claimed", "expired":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	rows, err := h.store.ListPaidCharges(r.Context(), store.PaidChargeQuery{
		UserID: userID, Side: strings.TrimSpace(q.Get("side")), Status: status,
		ConversationID: convID, BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"charges": rows})
}

// adminPaidUserRates: GET /v1/admin/paid-contact/user-rates?before=&limit=
func (h *handlers) adminPaidUserRates(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListPaidUserRates(r.Context(), before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"user_rates": rows})
}
