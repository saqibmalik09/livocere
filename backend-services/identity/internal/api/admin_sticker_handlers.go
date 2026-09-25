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

const stickerPrefix = "st"

// stickerCatalogChanged drops the app-facing tray cache after an admin write.
func (h *handlers) stickerCatalogChanged() {
	if h.live != nil {
		h.live.InvalidateStickerCatalog()
	}
}

func (h *handlers) stickerCategoriesList(w http.ResponseWriter, r *http.Request, _ principal) {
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
	list, err := h.store.ListStickerCategories(r.Context(), status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) stickerCategoryCreate(w http.ResponseWriter, r *http.Request, _ principal) {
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
	c, err := h.store.CreateStickerCategory(r.Context(), h.ids(), strings.TrimSpace(req.Title), req.Description, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_category", err.Error()))
		return
	}
	h.stickerCatalogChanged()
	httpx.WriteJSON(w, http.StatusCreated, "Category created.", c)
}

func (h *handlers) stickerCategoryUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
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
	c, err := h.store.UpdateStickerCategory(r.Context(), id, req.Title, req.Description, req.Status, req.SortOrder)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Category not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_category", err.Error()))
		return
	}
	h.stickerCatalogChanged()
	httpx.WriteJSON(w, http.StatusOK, "Saved.", c)
}

func (h *handlers) stickersList(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	f := store.StickerListFilter{Q: q.Get("q"), Limit: limit}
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
	if raw := strings.TrimSpace(q.Get("after_at")); raw != "" {
		t, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			t, err = time.Parse(time.RFC3339, raw)
		}
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_at must be RFC3339."))
			return
		}
		f.AfterAt = &t
	}
	if raw := strings.TrimSpace(q.Get("after_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "after_id must be an integer."))
			return
		}
		f.AfterID = id
	}
	list, err := h.store.ListStickers(r.Context(), f)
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

func (h *handlers) stickerGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	g, err := h.store.GetSticker(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Sticker not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", g)
}

func (h *handlers) stickerCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		CategoryID  string `json:"category_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		ImageKey    string `json:"image_key"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(strings.TrimSpace(req.CategoryID), 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_category", "Choose a category."))
		return
	}
	if _, err := h.store.GetStickerCategory(r.Context(), catID); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_category", "Category not found."))
		return
	}
	g, err := h.store.CreateSticker(r.Context(), store.Sticker{
		ID: h.ids(), CategoryID: catID, Title: req.Title, Description: req.Description,
		ImageKey: strings.TrimSpace(req.ImageKey), Status: req.Status, SortOrder: req.SortOrder,
	})
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_sticker", err.Error()))
		return
	}
	h.stickerCatalogChanged()
	full, _ := h.store.GetSticker(r.Context(), g.ID)
	httpx.WriteJSON(w, http.StatusCreated, "Sticker created.", full)
}

func (h *handlers) stickerUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		CategoryID  string `json:"category_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
		ImageKey    string `json:"image_key"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	catID, err := strconv.ParseInt(strings.TrimSpace(req.CategoryID), 10, 64)
	if err != nil || catID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_category", "Choose a category."))
		return
	}
	g, err := h.store.UpdateSticker(r.Context(), store.Sticker{
		ID: id, CategoryID: catID, Title: req.Title, Description: req.Description,
		ImageKey: strings.TrimSpace(req.ImageKey), Status: req.Status, SortOrder: req.SortOrder,
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Sticker not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_sticker", err.Error()))
		return
	}
	h.stickerCatalogChanged()
	full, _ := h.store.GetSticker(r.Context(), g.ID)
	httpx.WriteJSON(w, http.StatusOK, "Saved.", full)
}

func (h *handlers) stickerDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.store.DeleteSticker(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Sticker not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.stickerCatalogChanged()
	if h.gifts != nil {
		_ = h.gifts.DropPrefixed(r.Context(), stickerPrefix, existing.ImageKey)
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) stickerUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Sticker file storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), stickerPrefix, h.ids(), "option", mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime,
	})
}
