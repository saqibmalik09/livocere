package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// ─── The frames shop (signed-in users) ───────────────────────────────────────

// frameItemView is one buyable frame with its duration packages.
type frameItemView struct {
	store.StoreItem
	Prices []store.ItemPrice `json:"prices"`
}

// framesCatalog: GET /v1/store/frames — the whole shop: every active item of
// every kind (frame · badge · entrance) with its duration packages, plus the
// active categories to group them under. `?kind=` narrows to one kind. Keys
// are storage keys; the client resolves them like it does avatar_url.
func (h *handlers) framesCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	active := int16(store.GiftStatusActive)
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	items, err := h.store.ListStoreItems(r.Context(), store.StoreItemFilter{Kind: kind, Status: &active})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ids := make([]int64, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ID)
	}
	prices, err := h.store.PricesByItems(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]frameItemView, 0, len(items))
	for _, it := range items {
		p := prices[it.ID]
		if p == nil {
			p = []store.ItemPrice{}
		}
		out = append(out, frameItemView{StoreItem: it, Prices: p})
	}
	cats, err := h.store.ListStoreCategories(r.Context(), &active)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"categories": cats, "items": out,
	})
}

// framesPurchase: POST /v1/store/frames/purchase
// {"item_id","price_id","client_id"}. Coins leave the buyer, land on the
// administrator's ledger, and the new frame takes the active slot. Idempotent
// on client_id: a retried tap buys once. 409 insufficient_funds.
func (h *handlers) framesPurchase(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		ItemID   string `json:"item_id"`
		PriceID  string `json:"price_id"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	itemID, _ := strconv.ParseInt(strings.TrimSpace(req.ItemID), 10, 64)
	priceID, _ := strconv.ParseInt(strings.TrimSpace(req.PriceID), 10, 64)
	if itemID < 1 || priceID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_frame", "Pick a frame and a duration."))
		return
	}
	idem := strings.TrimSpace(req.ClientID)
	if idem == "" || len(idem) > 64 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	res, err := h.store.PurchaseFrame(r.Context(), store.PurchaseFrameInput{
		ID:       h.ids(),
		EntryIDs: [2]int64{h.ids(), h.ids()},
		UserID:   p.UserID, ItemID: itemID, PriceID: priceID,
		IdemKey:    "u" + strconv.FormatInt(p.UserID, 10) + ":" + idem,
		PlatformID: h.live.PlatformAccount(r.Context()),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInsufficientFunds):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "insufficient_funds", "Not enough coins."))
		case errors.Is(err, store.ErrFrameUnavailable):
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "frame_unavailable", "That frame is no longer available."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Purchased.", map[string]any{
		"frame":   frameView(res.Frame, time.Now()),
		"applied": res.Applied,
		"balance": map[string]int64{
			"coins": res.Balance.Coins, "diamonds": res.Balance.Diamonds,
			"beans": res.Balance.Beans, "rev": res.Balance.Rev,
		},
	})
}

// frameView decorates an owned frame with the read-time expired flag.
func frameView(f store.UserFrame, now time.Time) map[string]any {
	v := map[string]any{
		"id": strconv.FormatInt(f.ID, 10), "item_id": strconv.FormatInt(f.ItemID, 10),
		"user_id": strconv.FormatInt(f.UserID, 10), "kind": f.Kind, "source": f.Source,
		"price_paid": f.PricePaid, "days": f.Days, "active": f.Active,
		"created_at": f.CreatedAt, "created_at_ms": f.CreatedAt.UnixMilli(), "expired": f.Expired(now),
		"item_title": f.ItemTitle, "preview_key": f.PreviewKey,
		"asset_key": f.AssetKey, "asset_mime": f.AssetMime,
	}
	if f.ExpiresAt != nil {
		v["expires_at"] = f.ExpiresAt
		v["expires_at_ms"] = f.ExpiresAt.UnixMilli()
	}
	if f.Username != "" {
		v["username"] = f.Username
		v["full_name"] = f.FullName
	}
	if f.CategoryID != 0 {
		v["category_id"] = strconv.FormatInt(f.CategoryID, 10)
	}
	if f.CategoryTitle != "" {
		v["category_title"] = f.CategoryTitle
	}
	return v
}

// storeShelf: GET /v1/store/shelf — the profile's category boxes: every
// active top-level category in admin order with what is for sale there and
// what the caller already owns (worn / parked / expired / newest), plus the
// free-items summary. Small by construction; the app caches it and repaints
// from cache.
func (h *handlers) storeShelf(w http.ResponseWriter, r *http.Request, p principal) {
	shelf, err := h.store.StoreShelf(r.Context(), p.UserID, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", shelf)
}

// myFrames: GET /v1/me/frames — everything owned: active first, then owned,
// then expired, each telling the client when it lapses.
func (h *handlers) myFrames(w http.ResponseWriter, r *http.Request, p principal) {
	list, err := h.store.MyFrames(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(list))
	for _, f := range list {
		out = append(out, frameView(f, now))
	}
	httpx.WriteList(w, "OK", out, "")
}

// frameActivate: POST /v1/me/frames/{id}/activate — wear an owned, unexpired
// frame; whatever was active parks, its clock still running.
func (h *handlers) frameActivate(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.store.ActivateFrame(r.Context(), p.UserID, id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "You do not own that frame."))
		case errors.Is(err, store.ErrFrameUnavailable):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "frame_expired", "That frame has expired."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	h.publishWear(r.Context(), p.UserID)
	httpx.WriteJSON(w, http.StatusOK, "Activated.", frameView(f, time.Now()))
}

// frameDeactivate: POST /v1/me/frames/{id}/deactivate — take an owned item
// off without giving it up (frame, badge, entrance, …). Still owned until
// expiry; nothing of that kind is worn until they activate again.
func (h *handlers) frameDeactivate(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.store.DeactivateFrame(r.Context(), p.UserID, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "You do not own that item."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.publishWear(r.Context(), p.UserID)
	httpx.WriteJSON(w, http.StatusOK, "Deactivated.", frameView(f, time.Now()))
}

// ─── Dashboard ───────────────────────────────────────────────────────────────

// adminAssignFrame: POST /v1/admin/users/{id}/frame {"item_id","days"} — a
// free grant that the user wears at once; it shows up in their listing and in
// the purchases log as source=admin.
func (h *handlers) adminAssignFrame(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	userID, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		ItemID string `json:"item_id"`
		Days   int    `json:"days"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	itemID, _ := strconv.ParseInt(strings.TrimSpace(req.ItemID), 10, 64)
	if itemID < 1 || req.Days < 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_frame", "Pick a frame and a duration."))
		return
	}
	f, err := h.store.GrantFrame(r.Context(), h.ids(), userID, itemID, req.Days)
	if err != nil {
		if errors.Is(err, store.ErrFrameUnavailable) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "frame_unavailable", "That frame does not exist."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.publishWear(r.Context(), userID)
	httpx.WriteJSON(w, http.StatusCreated, "Assigned.", frameView(f, time.Now()))
}

// adminFramePurchases: GET /v1/admin/frame-purchases?q=&before_id=&limit= —
// the log page: who holds what, for how much, until when.
func (h *handlers) adminFramePurchases(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	catID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("category_id")), 10, 64)
	list, err := h.store.ListFramePurchases(r.Context(), store.FramePurchaseFilter{
		Q: q.Get("q"), Kind: q.Get("kind"), CategoryID: catID, BeforeID: before, Limit: atoi(q.Get("limit")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	out := make([]map[string]any, 0, len(list))
	for _, f := range list {
		out = append(out, frameView(f, now))
	}
	next := ""
	if len(list) > 0 && len(list) >= pageOr(atoi(q.Get("limit")), 50) {
		next = strconv.FormatInt(list[len(list)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

func (h *handlers) adminFramePurchaseExpire(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := h.store.ExpireUserFrameNow(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That purchase is gone."))
			return
		}
		if errors.Is(err, store.ErrFrameUnavailable) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "already_expired", "That item is already expired."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.publishWear(r.Context(), f.UserID)
	httpx.WriteJSON(w, http.StatusOK, "Expired.", frameView(f, time.Now()))
}

func (h *handlers) adminFramePurchaseRevoke(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Need the owner before the row is deleted so we can push a wear clear.
	prev, _ := h.store.GetUserFrame(r.Context(), id)
	if err := h.store.RevokeUserFrame(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "That purchase is gone."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if prev.UserID > 0 {
		h.publishWear(r.Context(), prev.UserID)
	}
	httpx.WriteJSON(w, http.StatusOK, "Revoked.", map[string]any{})
}

// publishWear pushes the account's current worn frame/badge/entrance onto their
// stream. Empty keys clear a stale ring on every device at once.
func (h *handlers) publishWear(ctx context.Context, userID int64) {
	if h.hub == nil || userID < 1 {
		return
	}
	worn, err := h.store.ActiveItems(ctx, []int64{userID})
	if err != nil {
		return
	}
	kinds := worn[userID]
	frame, badge, entrance := kinds["frame"], kinds["badge"], kinds["entrance"]
	h.hub.Publish(userID, live.Event{
		Kind: live.KindWear,
		Data: map[string]any{
			"user_id":        strconv.FormatInt(userID, 10),
			"frame_url":      frame.AssetKey,
			"frame_mime":     frame.AssetMime,
			"badge_url":      badge.AssetKey,
			"badge_mime":     badge.AssetMime,
			"entrance_url":   entrance.AssetKey,
			"entrance_mime":  entrance.AssetMime,
			"entrance_ms":    entrance.DurationMs,
			"entrance_sound": entrance.SoundKey,
		},
	})
}
