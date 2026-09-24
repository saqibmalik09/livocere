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

func (h *handlers) adminUsersList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	var afterAt *time.Time
	var afterID int64
	if raw := strings.TrimSpace(r.URL.Query().Get("after_at")); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_at must be RFC3339."))
			return
		}
		afterAt = &t
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("after_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_id must be an integer."))
			return
		}
		afterID = id
	}
	list, err := h.store.ListAdminUsers(r.Context(), q, afterAt, afterID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if len(list) >= limit {
		last := list[len(list)-1]
		next = last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)
	}
	httpx.WriteList(w, "OK", list, next)
}

func (h *handlers) adminUserGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	detail, err := h.store.GetAdminUserDetail(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", detail)
}

// ─── gift categories ─────────────────────────────────────────────────────────

func (h *handlers) giftCategoriesList(w http.ResponseWriter, r *http.Request, _ principal) {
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
	list, err := h.store.ListGiftCategories(r.Context(), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) giftCategoryCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.store.CreateGiftCategory(r.Context(), h.ids(), strings.TrimSpace(req.Title), req.Description, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Category created.", c)
}

func (h *handlers) giftCategoryUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.store.UpdateGiftCategory(r.Context(), id, req.Title, req.Description, req.Status, req.SortOrder)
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

// ─── gifts ───────────────────────────────────────────────────────────────────

func (h *handlers) giftsList(w http.ResponseWriter, r *http.Request, _ principal) {
	f := store.GiftListFilter{
		Q:     r.URL.Query().Get("q"),
		Sort:  r.URL.Query().Get("sort"),
		Limit: atoi(r.URL.Query().Get("limit")),
	}
	if raw := r.URL.Query().Get("category_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "category_id invalid."))
			return
		}
		f.CategoryID = id
	}
	if raw := r.URL.Query().Get("status"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 16)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be 0 or 1."))
			return
		}
		s := int16(n)
		f.Status = &s
	}
	if raw := r.URL.Query().Get("after_at"); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err == nil {
			f.AfterAt = &t
		}
	}
	if raw := r.URL.Query().Get("after_id"); raw != "" {
		id, _ := strconv.ParseInt(raw, 10, 64)
		f.AfterID = id
	}
	if raw := r.URL.Query().Get("after_price"); raw != "" {
		p, err := strconv.ParseInt(raw, 10, 64)
		if err == nil {
			f.AfterPrice = &p
		}
	}
	f.AfterTitle = r.URL.Query().Get("after_title")

	list, err := h.store.ListGifts(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	page := f.Limit
	if page <= 0 || page > 100 {
		page = 40
	}
	if len(list) >= page {
		last := list[len(list)-1]
		switch f.Sort {
		case "price_asc", "price_desc":
			next = "price|" + strconv.FormatInt(last.CoinPrice, 10) + "|" + strconv.FormatInt(last.ID, 10)
		case "title":
			next = "title|" + last.Title + "|" + strconv.FormatInt(last.ID, 10)
		default:
			next = "newest|" + last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)
		}
	}
	httpx.WriteList(w, "OK", list, next)
}

func (h *handlers) giftGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.store.GetGift(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", g)
}

func (h *handlers) giftCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		CategoryID  string `json:"category_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		CoinPrice   int64  `json:"coin_price"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		ListingKey  string `json:"listing_key"`
		AnimationKey string `json:"animation_key"`
		AnimationMime string `json:"animation_mime"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(req.CategoryID, 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Pick a gift category."))
		return
	}
	if _, err := h.store.GetGiftCategory(r.Context(), catID); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "That category does not exist."))
		return
	}
	if req.CoinPrice < 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_price", "Coin amount cannot be negative."))
		return
	}
	g, err := h.store.CreateGift(r.Context(), store.Gift{
		ID: h.ids(), CategoryID: catID, Title: req.Title, Description: req.Description,
		CoinPrice: req.CoinPrice, ListingKey: req.ListingKey, AnimationKey: req.AnimationKey,
		AnimationMime: req.AnimationMime, Status: req.Status, SortOrder: req.SortOrder,
	})
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_gift", err.Error()))
		return
	}
	full, _ := h.store.GetGift(r.Context(), g.ID)
	httpx.WriteJSON(w, http.StatusCreated, "Gift created.", full)
}

func (h *handlers) giftUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		CategoryID    string `json:"category_id"`
		Title         string `json:"title"`
		Description   string `json:"description"`
		CoinPrice     int64  `json:"coin_price"`
		Status        int16  `json:"status"`
		SortOrder     int    `json:"sort_order"`
		ListingKey    string `json:"listing_key"`
		AnimationKey  string `json:"animation_key"`
		AnimationMime string `json:"animation_mime"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(req.CategoryID, 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", "Pick a gift category."))
		return
	}
	g, err := h.store.UpdateGift(r.Context(), store.Gift{
		ID: id, CategoryID: catID, Title: req.Title, Description: req.Description,
		CoinPrice: req.CoinPrice, ListingKey: req.ListingKey, AnimationKey: req.AnimationKey,
		AnimationMime: req.AnimationMime, Status: req.Status, SortOrder: req.SortOrder,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_gift", err.Error()))
		return
	}
	full, _ := h.store.GetGift(r.Context(), g.ID)
	httpx.WriteJSON(w, http.StatusOK, "Gift updated.", full)
}

func (h *handlers) giftDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.store.GetGift(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Gift not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteGift(r.Context(), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.gifts != nil {
		_ = h.gifts.Drop(r.Context(), existing.ListingKey)
		_ = h.gifts.Drop(r.Context(), existing.AnimationKey)
	}
	httpx.WriteJSON(w, http.StatusOK, "Gift deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) giftUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Gift file storage is not available on this server."))
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	if kind == "" {
		kind = "listing"
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.Put(r.Context(), h.ids(), kind, mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime, "kind": kind,
	})
}

func pathBigID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "Invalid id.")
	}
	return n, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
