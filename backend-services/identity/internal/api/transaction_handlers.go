package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// The owner's statement: every way coins left and diamonds arrived, over a
// window the app picks (today by default), then drill-downs — gifts by the
// other person, one person's gifts, store purchases, and raw ledger lines.
//
// All reads are keyed on the caller's own id plus the window, so a statement
// costs the same for a whale as for a lurker.

// txnWindow parses from/to (YYYY-MM-DD, inclusive, in the caller's clock
// given as tz = minutes east of UTC) into a half-open UTC range. Defaults to
// the caller's today; capped at one year.
func txnWindow(r *http.Request) (from, to time.Time, fromDay, toDay string, err error) {
	q := r.URL.Query()
	tz, _ := strconv.Atoi(q.Get("tz"))
	if tz < -14*60 || tz > 14*60 {
		tz = 0
	}
	loc := time.FixedZone("client", tz*60)
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start, end := today, today
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		t, perr := time.ParseInLocation("2006-01-02", raw, loc)
		if perr != nil {
			return from, to, "", "", httpx.E(http.StatusBadRequest, "invalid_range", "from must be YYYY-MM-DD.")
		}
		start = t
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		t, perr := time.ParseInLocation("2006-01-02", raw, loc)
		if perr != nil {
			return from, to, "", "", httpx.E(http.StatusBadRequest, "invalid_range", "to must be YYYY-MM-DD.")
		}
		end = t
	}
	if end.Before(start) {
		start, end = end, start
	}
	if end.Sub(start) > 366*24*time.Hour {
		start = end.AddDate(-1, 0, 0)
	}
	return start.UTC(), end.AddDate(0, 0, 1).UTC(), start.Format("2006-01-02"), end.Format("2006-01-02"), nil
}

// txnCategory is one bucket of the statement summary.
type txnCategory struct {
	Count    int64 `json:"count"`
	Coins    int64 `json:"coins"`    // magnitude
	Diamonds int64 `json:"diamonds"` // magnitude
}

// txnCategoryOf maps a ledger kind to a statement bucket.
func txnCategoryOf(kind int16) string {
	switch kind {
	case store.WalletGiftSent:
		return "gifts_sent"
	case store.WalletFramePurchase:
		return "store"
	case store.WalletGameBet:
		return "game_bets"
	case store.WalletGiftReceived:
		return "gifts_received"
	case store.WalletTopup:
		return "topups"
	case store.WalletGameWin:
		return "game_wins"
	case store.WalletPayout:
		return "withdrawals"
	case store.WalletAdjust:
		return "adjustments"
	default:
		return ""
	}
}

// txnKindsOf is the inverse: which ledger kinds a bucket lists.
func txnKindsOf(category string) []int16 {
	switch category {
	case "gifts_sent":
		return []int16{store.WalletGiftSent}
	case "store":
		return []int16{store.WalletFramePurchase}
	case "game_bets":
		return []int16{store.WalletGameBet}
	case "gifts_received":
		return []int16{store.WalletGiftReceived}
	case "topups":
		return []int16{store.WalletTopup}
	case "game_wins":
		return []int16{store.WalletGameWin}
	case "withdrawals":
		return []int16{store.WalletPayout}
	case "adjustments":
		return []int16{store.WalletAdjust}
	case "games":
		return []int16{store.WalletGameBet, store.WalletGameWin}
	default:
		return nil
	}
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// myTransactions: GET /v1/me/transactions?from&to&tz — the summary by
// category, the window's totals, and each day's movement.
func (h *handlers) myTransactions(w http.ResponseWriter, r *http.Request, p principal) {
	from, to, fromDay, toDay, err := txnWindow(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	totals, err := h.store.LedgerTotals(ctx, p.UserID, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	days, err := h.store.LedgerDays(ctx, p.UserID, from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	bal, err := h.store.GetBalance(ctx, p.UserID)
	if err != nil && err != store.ErrNotFound {
		httpx.WriteError(w, err)
		return
	}

	cats := make(map[string]txnCategory, 8)
	var spentCoins, earnedCoins, earnedDiamonds, withdrawn int64
	for _, t := range totals {
		key := txnCategoryOf(t.Kind)
		if key == "" {
			continue
		}
		c := cats[key]
		c.Count += t.Count
		c.Coins += abs64(t.Coins)
		c.Diamonds += abs64(t.Diamonds)
		cats[key] = c
		if t.Coins < 0 {
			spentCoins += -t.Coins
		} else {
			earnedCoins += t.Coins
		}
		if t.Diamonds > 0 {
			earnedDiamonds += t.Diamonds
		} else {
			withdrawn += -t.Diamonds
		}
	}
	type dayOut struct {
		Day              string `json:"day"`
		Count            int64  `json:"count"`
		SpentCoins       int64  `json:"spent_coins"`
		EarnedCoins      int64  `json:"earned_coins"`
		EarnedDiamonds   int64  `json:"earned_diamonds"`
		WithdrawDiamonds int64  `json:"withdraw_diamonds"`
	}
	outDays := make([]dayOut, 0, len(days))
	for _, d := range days {
		outDays = append(outDays, dayOut{d.Day, d.Count, d.SpentCoins, d.EarnedCoins, d.EarnedDiamonds, d.WithdrawDiamonds})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": fromDay, "to": toDay,
		"balance": map[string]any{"coins": bal.Coins, "diamonds": bal.Diamonds, "beans": bal.Beans},
		"totals": map[string]any{
			"spent_coins": spentCoins, "earned_coins": earnedCoins,
			"earned_diamonds": earnedDiamonds, "withdrawn_diamonds": withdrawn,
		},
		"categories": cats,
		"days":       outDays,
	})
}

// myTransactionGifts: GET /v1/me/transactions/gifts?dir=sent|received&from&to&tz
// — the window's gifts folded by the other person, biggest first.
func (h *handlers) myTransactionGifts(w http.ResponseWriter, r *http.Request, p principal) {
	from, to, fromDay, toDay, err := txnWindow(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	sent := r.URL.Query().Get("dir") != "received"
	ctx := r.Context()
	groups, err := h.store.GiftCounterparts(ctx, p.UserID, sent, from, to, atoi(r.URL.Query().Get("limit")))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ids := make([]int64, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.UserID)
	}
	people, err := h.txnPeople(r, ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type row struct {
		User     levelPerson `json:"user"`
		Count    int64       `json:"count"`
		Coins    int64       `json:"coins"`
		Diamonds int64       `json:"diamonds"`
		LastAtMs int64       `json:"last_at_ms"`
	}
	items := make([]row, 0, len(groups))
	var coins, diamonds, count int64
	for _, g := range groups {
		items = append(items, row{User: people[g.UserID], Count: g.Count, Coins: g.Coins, Diamonds: g.Diamonds, LastAtMs: g.LastAt.UnixMilli()})
		coins += g.Coins
		diamonds += g.Diamonds
		count += g.Count
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": fromDay, "to": toDay, "dir": map[bool]string{true: "sent", false: "received"}[sent],
		"items":  items,
		"totals": map[string]any{"count": count, "coins": coins, "diamonds": diamonds},
	})
}

// myTransactionGiftsWith: GET /v1/me/transactions/gifts/{id}?dir&from&to&tz&before_id&limit
// — every gift between me and one person in the window.
func (h *handlers) myTransactionGiftsWith(w http.ResponseWriter, r *http.Request, p principal) {
	other, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	from, to, fromDay, toDay, err := txnWindow(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	sent := q.Get("dir") != "received"
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	ctx := r.Context()
	gifts, err := h.store.GiftsBetween(ctx, p.UserID, other, sent, from, to, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	people, err := h.txnPeople(r, []int64{other})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type row struct {
		ID         string `json:"id"`
		RoomID     string `json:"room_id"`
		GiftID     string `json:"gift_id"`
		GiftTitle  string `json:"gift_title"`
		UnitCoins  int64  `json:"unit_coins"`
		Count      int    `json:"count"`
		TotalCoins int64  `json:"total_coins"`
		Diamonds   int64  `json:"diamonds"`
		AtMs       int64  `json:"at_ms"`
		ListingURL string `json:"listing_url,omitempty"`
	}
	items := make([]row, 0, len(gifts))
	for _, g := range gifts {
		item := row{
			ID: strconv.FormatInt(g.ID, 10), RoomID: strconv.FormatInt(g.RoomID, 10), GiftID: strconv.FormatInt(g.GiftID, 10),
			GiftTitle: g.GiftTitle, UnitCoins: g.UnitCoins, Count: g.Count, TotalCoins: g.TotalCoins,
			Diamonds: g.ReceiverDiamonds, AtMs: g.CreatedAt.UnixMilli(),
		}
		item.ListingURL = h.live.GiftListingURL(ctx, g.GiftID)
		items = append(items, item)
	}
	next := ""
	if len(items) >= limit {
		next = items[len(items)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": fromDay, "to": toDay, "user": people[other],
		"items": items, "next_cursor": next,
	})
}

// myTransactionStore: GET /v1/me/transactions/store?from&to&tz&before_id&limit
func (h *handlers) myTransactionStore(w http.ResponseWriter, r *http.Request, p principal) {
	from, to, fromDay, toDay, err := txnWindow(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.StorePurchases(r.Context(), p.UserID, from, to, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type row struct {
		ID         string `json:"id"`
		ItemID     string `json:"item_id"`
		Kind       string `json:"kind"`
		Title      string `json:"title"`
		PreviewKey string `json:"preview_key,omitempty"`
		AssetKey   string `json:"asset_key,omitempty"`
		AssetMime  string `json:"asset_mime,omitempty"`
		Coins      int64  `json:"coins"`
		Days       int    `json:"days"`
		ExpiresMs  int64  `json:"expires_at_ms,omitempty"`
		AtMs       int64  `json:"at_ms"`
	}
	items := make([]row, 0, len(rows))
	for _, f := range rows {
		item := row{
			ID: strconv.FormatInt(f.ID, 10), ItemID: strconv.FormatInt(f.ItemID, 10), Kind: f.Kind, Title: f.ItemTitle,
			PreviewKey: f.PreviewKey, AssetKey: f.AssetKey, AssetMime: f.AssetMime,
			Coins: f.PricePaid, Days: f.Days, AtMs: f.CreatedAt.UnixMilli(),
		}
		if f.ExpiresAt != nil {
			item.ExpiresMs = f.ExpiresAt.UnixMilli()
		}
		items = append(items, item)
	}
	next := ""
	if len(items) >= limit {
		next = items[len(items)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": fromDay, "to": toDay, "items": items, "next_cursor": next,
	})
}

// myTransactionEntries: GET /v1/me/transactions/entries?category=&from&to&tz&before_id&limit
// — raw ledger lines of one bucket (top-ups, games, withdrawals, adjustments).
func (h *handlers) myTransactionEntries(w http.ResponseWriter, r *http.Request, p principal) {
	from, to, fromDay, toDay, err := txnWindow(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	category := strings.TrimSpace(q.Get("category"))
	kinds := txnKindsOf(category)
	if category != "" && kinds == nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Unknown category."))
		return
	}
	if kinds == nil {
		kinds = []int16{}
	}
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit := pageOr(atoi(q.Get("limit")), 50)
	rows, err := h.store.LedgerEntries(r.Context(), p.UserID, kinds, from, to, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type row struct {
		ID       string `json:"id"`
		Kind     int16  `json:"kind"`
		Category string `json:"category"`
		Coins    int64  `json:"coins"`
		Diamonds int64  `json:"diamonds"`
		Beans    int64  `json:"beans"`
		AtMs     int64  `json:"at_ms"`
	}
	items := make([]row, 0, len(rows))
	for _, e := range rows {
		items = append(items, row{
			ID: strconv.FormatInt(e.ID, 10), Kind: e.Kind, Category: txnCategoryOf(e.Kind),
			Coins: e.Coins, Diamonds: e.Diamonds, Beans: e.Beans, AtMs: e.CreatedAt.UnixMilli(),
		})
	}
	next := ""
	if len(items) >= limit {
		next = items[len(items)-1].ID
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": fromDay, "to": toDay, "items": items, "next_cursor": next,
	})
}

// txnPeople resolves briefs + levels for the people a statement names.
func (h *handlers) txnPeople(r *http.Request, ids []int64) (map[int64]levelPerson, error) {
	out := make(map[int64]levelPerson, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	ctx := r.Context()
	authors, err := h.store.AuthorsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	totals, err := h.store.GiftTotalsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		a, ok := authors[id]
		if !ok {
			out[id] = levelPerson{ID: strconv.FormatInt(id, 10)}
			continue
		}
		out[id] = h.levelPersonOf(r, a, totals[id])
	}
	return out, nil
}
