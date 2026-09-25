package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// levelPrefix namespaces level pictures in object storage.
const levelPrefix = "lv"

// levelPerson is a person as the levels dashboard and the app's record
// screen show them: the author brief, lifetime totals, both rungs.
type levelPerson struct {
	ID            string       `json:"id"`
	Username      string       `json:"username"`
	FullName      string       `json:"full_name"`
	AvatarURL     string       `json:"avatar_url,omitempty"`
	FrameURL      string       `json:"frame_url,omitempty"`
	FrameMime     string       `json:"frame_mime,omitempty"`
	BadgeURL      string       `json:"badge_url,omitempty"`
	BadgeMime     string       `json:"badge_mime,omitempty"`
	SentCoins     int64        `json:"sent_coins"`
	SentCount     int64        `json:"sent_count"`
	ReceivedCoins int64        `json:"received_coins"`
	ReceivedCount int64        `json:"received_count"`
	SenderLevel   *levels.View `json:"sender_level,omitempty"`
	ReceiverLevel *levels.View `json:"receiver_level,omitempty"`
	// SenderNext / ReceiverNext: the bar for the next rung (0 = top or no
	// ladder), so a progress line needs no second read.
	SenderNext   int64 `json:"sender_next"`
	ReceiverNext int64 `json:"receiver_next"`
}

func (h *handlers) levelPersonOf(r *http.Request, a store.Author, t store.GiftTotals) levelPerson {
	ctx := r.Context()
	p := levelPerson{
		ID: strconv.FormatInt(a.ID, 10), Username: a.Username, FullName: a.FullName, AvatarURL: a.AvatarURL,
		FrameURL: a.FrameKey, FrameMime: a.FrameMime, BadgeURL: a.BadgeKey, BadgeMime: a.BadgeMime,
		SentCoins: t.SentCoins, SentCount: t.SentCount, ReceivedCoins: t.ReceivedCoins, ReceivedCount: t.ReceivedCount,
	}
	if h.levels == nil {
		return p
	}
	p.SenderLevel = h.levels.Sender(ctx, t.SentCoins)
	p.ReceiverLevel = h.levels.Receiver(ctx, t.ReceivedCoins)
	p.SenderNext = nextBar(p.SenderLevel, h.levels.FirstBar(ctx, store.LevelKindSender))
	p.ReceiverNext = nextBar(p.ReceiverLevel, h.levels.FirstBar(ctx, store.LevelKindReceiver))
	return p
}

func nextBar(v *levels.View, first int64) int64 {
	if v == nil {
		return first
	}
	return v.NextCoins
}

func (h *handlers) levelsChanged() {
	if h.levels != nil {
		h.levels.Invalidate()
	}
}

// ─── app ─────────────────────────────────────────────────────────────────────

// levelsCatalog: both ladders, for the record screen's progress strip.
func (h *handlers) levelsCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.levels == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Levels are not available."))
		return
	}
	cat, err := h.levels.Catalog(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", cat)
}

// myGiftStats: the caller's lifetime totals, current rungs and the day rows
// in [from, to] (YYYY-MM-DD, UTC; default the last 30 days, max a year).
func (h *handlers) myGiftStats(w http.ResponseWriter, r *http.Request, p principal) {
	ctx := r.Context()
	q := r.URL.Query()
	to := time.Now().UTC().Truncate(24 * time.Hour)
	from := to.AddDate(0, 0, -29)
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_range", "to must be YYYY-MM-DD."))
			return
		}
		to = t
	}
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_range", "from must be YYYY-MM-DD."))
			return
		}
		from = t
	}
	if to.Before(from) {
		from, to = to, from
	}
	if to.Sub(from) > 366*24*time.Hour {
		from = to.AddDate(-1, 0, 0)
	}
	authors, err := h.store.AuthorsByIDs(ctx, []int64{p.UserID})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	totals, err := h.store.GiftTotalsByIDs(ctx, []int64{p.UserID})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	days, err := h.store.GiftDays(ctx, p.UserID, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type dayDTO struct {
		Day           string `json:"day"`
		SentCoins     int64  `json:"sent_coins"`
		SentCount     int64  `json:"sent_count"`
		ReceivedCoins int64  `json:"received_coins"`
		ReceivedCount int64  `json:"received_count"`
	}
	out := make([]dayDTO, 0, len(days))
	var rangeSent, rangeRecv, rangeSentN, rangeRecvN int64
	for _, d := range days {
		out = append(out, dayDTO{
			Day: d.Day.UTC().Format("2006-01-02"), SentCoins: d.SentCoins, SentCount: d.SentCount,
			ReceivedCoins: d.ReceivedCoins, ReceivedCount: d.ReceivedCount,
		})
		rangeSent += d.SentCoins
		rangeRecv += d.ReceivedCoins
		rangeSentN += d.SentCount
		rangeRecvN += d.ReceivedCount
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"me":   h.levelPersonOf(r, authors[p.UserID], totals[p.UserID]),
		"from": from.Format("2006-01-02"),
		"to":   to.Format("2006-01-02"),
		"range": map[string]int64{
			"sent_coins": rangeSent, "sent_count": rangeSentN,
			"received_coins": rangeRecv, "received_count": rangeRecvN,
		},
		"days": out,
	})
}

// ─── admin: tiers ────────────────────────────────────────────────────────────

func (h *handlers) levelTiersList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	var status *int16
	if raw := strings.TrimSpace(q.Get("status")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		status = &s
	}
	list, err := h.store.ListLevelTiers(r.Context(), q.Get("kind"), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

type levelTierReq struct {
	Kind           string `json:"kind"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	ThresholdCoins int64  `json:"threshold_coins"`
	AssetKey       string `json:"asset_key"`
	AssetMime      string `json:"asset_mime"`
	Status         int16  `json:"status"`
}

func (req levelTierReq) tier(id int64) store.LevelTier {
	return store.LevelTier{
		ID: id, Kind: req.Kind, Slug: req.Slug, Title: req.Title, ThresholdCoins: req.ThresholdCoins,
		AssetKey: req.AssetKey, AssetMime: req.AssetMime, Status: req.Status,
	}
}

func writeLevelErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Level not found."))
	case errors.Is(err, store.ErrLevelConflict):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "level_conflict",
			"Another level on this ladder already uses that slug or coin amount."))
	default:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_level", err.Error()))
	}
}

func (h *handlers) levelTierCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req levelTierReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(req.AssetKey) == "" {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "asset_required", "Upload a picture for this level."))
		return
	}
	t, err := h.store.CreateLevelTier(r.Context(), req.tier(h.ids()))
	if err != nil {
		writeLevelErr(w, err)
		return
	}
	h.levelsChanged()
	httpx.WriteJSON(w, http.StatusCreated, "Level created.", t)
}

func (h *handlers) levelTierUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req levelTierReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	prev, err := h.store.GetLevelTier(r.Context(), id)
	if err != nil {
		writeLevelErr(w, err)
		return
	}
	t, err := h.store.UpdateLevelTier(r.Context(), req.tier(id))
	if err != nil {
		writeLevelErr(w, err)
		return
	}
	h.levelsChanged()
	if h.gifts != nil && t.AssetKey != prev.AssetKey && prev.AssetKey != "" {
		_ = h.gifts.DropPrefixed(r.Context(), levelPrefix, prev.AssetKey)
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", t)
}

func (h *handlers) levelTierDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	prev, err := h.store.DeleteLevelTier(r.Context(), id)
	if err != nil {
		writeLevelErr(w, err)
		return
	}
	h.levelsChanged()
	if h.gifts != nil && prev.AssetKey != "" {
		_ = h.gifts.DropPrefixed(r.Context(), levelPrefix, prev.AssetKey)
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) levelUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Level file storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), levelPrefix, h.ids(), "level", mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{"key": key, "mime": outMime})
}

// ─── admin: who stands where ─────────────────────────────────────────────────

// levelUsers pages people by coins given (kind=sender) or received
// (kind=receiver), highest first. Cursor is the last row's coins + user id.
func (h *handlers) levelUsers(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	kind := strings.ToLower(strings.TrimSpace(q.Get("kind")))
	if kind != store.LevelKindReceiver {
		kind = store.LevelKindSender
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	f := store.LevelBoardFilter{Kind: kind, Q: q.Get("q"), Limit: limit}
	if raw := strings.TrimSpace(q.Get("cursor_user")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "cursor_user must be an integer."))
			return
		}
		coins, err := strconv.ParseInt(strings.TrimSpace(q.Get("cursor_coins")), 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "cursor_coins must be an integer."))
			return
		}
		f.CursorUser, f.CursorCoins = id, coins
	}
	rows, err := h.store.LevelBoard(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]levelPerson, 0, len(rows))
	for _, row := range rows {
		out = append(out, h.levelPersonOf(r, row.Author, row.Totals))
	}
	next := ""
	if len(rows) >= limit {
		last := rows[len(rows)-1]
		coins := last.Totals.SentCoins
		if kind == store.LevelKindReceiver {
			coins = last.Totals.ReceivedCoins
		}
		next = strconv.FormatInt(coins, 10) + "|" + strconv.FormatInt(last.Author.ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// levelUser is one person's header for the dashboard detail page; the
// gifting history underneath comes from /v1/admin/live-gifts?user_id=&dir=.
func (h *handlers) levelUser(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	authors, err := h.store.AuthorsByIDs(r.Context(), []int64{id})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, ok := authors[id]
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "User not found."))
		return
	}
	totals, err := h.store.GiftTotalsByIDs(r.Context(), []int64{id})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", h.levelPersonOf(r, a, totals[id]))
}
