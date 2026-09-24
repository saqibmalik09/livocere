package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const bannerPrefix = "bn"

func (h *handlers) bannerCategoriesList(w http.ResponseWriter, r *http.Request, _ principal) {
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
	placement := strings.TrimSpace(r.URL.Query().Get("placement"))
	list, err := h.store.ListBannerCategories(r.Context(), status, placement)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) bannerCategoryCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		ImageKey    string `json:"image_key"`
		Placement   string `json:"placement"`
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
	c, err := h.store.CreateBannerCategory(r.Context(), h.ids(), parent, req.Title, req.Description, req.ImageKey, req.Placement, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Banner created.", c)
}

func (h *handlers) bannerCategoryUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		ImageKey    string `json:"image_key"`
		Placement   string `json:"placement"`
		Status      int16  `json:"status"`
		SortOrder   int    `json:"sort_order"`
		ParentID    string `json:"parent_id"`
		ClearParent bool   `json:"clear_parent"`
		ClearImage  bool   `json:"clear_image"`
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
	c, err := h.store.UpdateBannerCategory(r.Context(), id, parent, req.ClearParent, req.Title, req.Description, req.ImageKey, req.Placement, req.Status, req.SortOrder, req.ClearImage)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Banner not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_category", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", c)
}

func (h *handlers) bannerCategoryDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	existing, err := h.store.GetBannerCategory(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Banner not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteBannerCategory(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Banner not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.gifts != nil && existing.ImageKey != "" {
		_ = h.gifts.DropPrefixed(r.Context(), bannerPrefix, existing.ImageKey)
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]bool{"deleted": true})
}

func (h *handlers) bannerUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Banner file storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), bannerPrefix, h.ids(), "banner", mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime,
	})
}

// publicBanners serves active banners for a placement (splash, home, …).
func (h *handlers) publicBanners(w http.ResponseWriter, r *http.Request) {
	placement := strings.TrimSpace(r.URL.Query().Get("placement"))
	if placement == "" {
		placement = "splash"
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.store.ListActiveBannersByPlacement(r.Context(), placement, limit)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_placement", err.Error()))
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteList(w, "OK", list, "")
}
