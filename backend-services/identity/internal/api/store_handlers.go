package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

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
	c, err := h.store.CreateStoreCategory(r.Context(), h.ids(), parent, req.Title, req.Description, req.Status, req.SortOrder)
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
	c, err := h.store.UpdateStoreCategory(r.Context(), id, parent, req.ClearParent, req.Title, req.Description, req.Status, req.SortOrder)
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
