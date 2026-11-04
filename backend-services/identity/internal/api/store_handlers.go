package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func (h *handlers) storeCategoriesList(w http.ResponseWriter, r *http.Request, _ principal) {
	var status *int16
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		status = &s
	}
	list, err := h.store.ListStoreCategories(r.Context(), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) storeCategoryCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		ParentID    string `json:"parent_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var parent *int64
	if strings.TrimSpace(req.ParentID) != "" {
		id, err := strconv.ParseInt(req.ParentID, 10, 64)
		if err != nil || id < 1 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_parent", "Invalid parent category."))
			return
		}
		parent = &id
	}
	c, err := h.store.CreateStoreCategory(r.Context(), h.ids(), parent, req.Title, req.Description, req.Icon, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Category created.", c)
}

func (h *handlers) storeCategoryUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Icon        string `json:"icon"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		ParentID    string `json:"parent_id"`
		ClearParent bool   `json:"clear_parent"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var parent *int64
	if !req.ClearParent && strings.TrimSpace(req.ParentID) != "" {
		pid, err := strconv.ParseInt(req.ParentID, 10, 64)
		if err != nil || pid < 1 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_parent", "Invalid parent category."))
			return
		}
		parent = &pid
	}
	c, err := h.store.UpdateStoreCategory(r.Context(), id, parent, req.ClearParent, req.Title, req.Description, req.Icon, req.Status, req.SortOrder)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Category not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Category updated.", c)
}

func (h *handlers) storeCategoryDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteStoreCategory(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Category not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Category deleted.", map[string]bool{"deleted": true})
}

// ─── Store items (frames, VIP, entrance effects, bubbles) ───────────────────

const shopPrefix = "sh"

func (h *handlers) storeItemsList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	f := store.StoreItemFilter{Kind: q.Get("kind")}
	if raw := strings.TrimSpace(q.Get("category_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "category_id must be an integer."))
			return
		}
		f.CategoryID = id
	}
	if raw := strings.TrimSpace(q.Get("status")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		f.Status = &s
	}
	list, err := h.store.ListStoreItems(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ids := make([]int64, 0, len(list))
	for _, it := range list {
		ids = append(ids, it.ID)
	}
	prices, err := h.store.PricesByItems(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, it := range list {
		p := prices[it.ID]
		if p == nil {
			p = []store.ItemPrice{}
		}
		out = append(out, map[string]any{"item": it, "prices": p})
	}
	httpx.WriteList(w, "OK", out, "")
}

type storeItemReq struct {
	CategoryID   string `json:"category_id"`
	Kind         string `json:"kind"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	CoinPrice    int64  `json:"coin_price"`
	DurationDays int    `json:"duration_days"`
	PreviewKey   string `json:"preview_key"`
	PreviewMime  string `json:"preview_mime"`
	AssetKey     string `json:"asset_key"`
	AssetMime    string `json:"asset_mime"`
	// DurationMs: how long the effect holds the screen (entrances); 0 = the
	// app's default of five seconds. SoundKey/SoundMime: an optional audio
	// file (mp3/wav/aac/ogg) played to the room while the effect shows.
	DurationMs int    `json:"duration_ms"`
	SoundKey   string `json:"sound_key"`
	SoundMime  string `json:"sound_mime"`
	Status     int16  `json:"status"`
	SortOrder  int    `json:"sort_order"`
	// Prices: the duration packages ("1 day 100", "7 days 500", custom…).
	// The form submits the full set; nil leaves the stored set alone.
	Prices []struct {
		Days      int   `json:"days"`
		CoinPrice int64 `json:"coin_price"`
	} `json:"prices"`
}

// savePrices replaces an item's package list when the request carries one.
func (h *handlers) savePrices(r *http.Request, itemID int64, req storeItemReq) error {
	if req.Prices == nil {
		return nil
	}
	prices := make([]store.ItemPrice, 0, len(req.Prices))
	for _, p := range req.Prices {
		prices = append(prices, store.ItemPrice{ID: h.ids(), Days: p.Days, CoinPrice: p.CoinPrice})
	}
	return h.store.ReplaceItemPrices(r.Context(), itemID, prices)
}

func (r storeItemReq) toItem(id int64) (store.StoreItem, error) {
	catID, err := strconv.ParseInt(strings.TrimSpace(r.CategoryID), 10, 64)
	if err != nil || catID < 1 {
		return store.StoreItem{}, errors.New("choose a category")
	}
	return store.StoreItem{
		ID: id, CategoryID: catID, Kind: r.Kind, Title: r.Title, Description: r.Description,
		CoinPrice: r.CoinPrice, DurationDays: r.DurationDays,
		PreviewKey: r.PreviewKey, PreviewMime: r.PreviewMime,
		AssetKey: r.AssetKey, AssetMime: r.AssetMime,
		DurationMs: r.DurationMs, SoundKey: r.SoundKey, SoundMime: r.SoundMime,
		Status: r.Status, SortOrder: r.SortOrder,
	}, nil
}

func (h *handlers) storeItemCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req storeItemReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	it, err := req.toItem(h.ids())
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_item", err.Error()))
		return
	}
	out, err := h.store.CreateStoreItem(r.Context(), it)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_item", err.Error()))
		return
	}
	if err := h.savePrices(r, out.ID, req); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_prices", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Item created.", out)
}

func (h *handlers) storeItemUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req storeItemReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	it, err := req.toItem(id)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_item", err.Error()))
		return
	}
	// The old row: a replaced upload's blob is dropped after a successful save.
	prev, _ := h.store.GetStoreItem(r.Context(), id)
	out, err := h.store.UpdateStoreItem(r.Context(), it)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Item not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_item", err.Error()))
		return
	}
	if h.gifts != nil {
		if prev.PreviewKey != "" && prev.PreviewKey != out.PreviewKey {
			_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, prev.PreviewKey)
		}
		if prev.AssetKey != "" && prev.AssetKey != out.AssetKey {
			_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, prev.AssetKey)
		}
		if prev.SoundKey != "" && prev.SoundKey != out.SoundKey {
			_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, prev.SoundKey)
		}
	}
	if err := h.savePrices(r, out.ID, req); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_prices", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", out)
}

func (h *handlers) storeItemDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.store.DeleteStoreItem(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Item not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.gifts != nil {
		_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, existing.PreviewKey)
		_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, existing.AssetKey)
		if existing.SoundKey != "" {
			_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, existing.SoundKey)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]bool{"deleted": true})
}

// storeItemUpload stores a preview image, the wearable asset, or an entrance
// sound. kind=preview is the shop card (JPEG/PNG/WebP/GIF/SVG/SVGA);
// kind=asset takes PNG/WebP/GIF, SVGA, Lottie JSON or MP4; kind=sound takes
// audio (mp3/wav/aac/ogg…) — the same families the gift pipeline already plays.
func (h *handlers) storeItemUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Store file storage is not available on this server."))
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	if kind != "preview" && kind != "asset" && kind != "sound" {
		kind = "asset"
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), shopPrefix, h.ids(), kind, mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if kind == "preview" && !media.VisualCatalog(outMime) {
		_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The preview must be JPEG, PNG, WebP, GIF, SVG or SVGA."))
		return
	}
	if kind == "sound" && !strings.HasPrefix(outMime, "audio/") {
		_ = h.gifts.DropPrefixed(r.Context(), shopPrefix, key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The sound must be an audio file (MP3, WAV, AAC, M4A or OGG)."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime,
	})
}
