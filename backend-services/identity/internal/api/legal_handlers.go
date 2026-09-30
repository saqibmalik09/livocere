package api

import (
	"errors"
	"net/http"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// ─── Legal articles (public + vote) ──────────────────────────────────────────

func (h *handlers) legalArticlesList(w http.ResponseWriter, r *http.Request, p principal) {
	list, err := h.store.ListLegalArticles(r.Context(), true, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	type card struct {
		ID           int64  `json:"id,string"`
		Title        string `json:"title"`
		Status       int16  `json:"status"`
		SortOrder    int    `json:"sort_order"`
		LikeCount    int    `json:"like_count"`
		DislikeCount int    `json:"dislike_count"`
		MyVote       int16  `json:"my_vote"`
		Preview      string `json:"preview"`
	}
	out := make([]card, 0, len(list))
	for _, a := range list {
		preview := a.Body
		if len(preview) > 160 {
			preview = preview[:160] + "…"
		}
		out = append(out, card{
			ID: a.ID, Title: a.Title, Status: a.Status, SortOrder: a.SortOrder,
			LikeCount: a.LikeCount, DislikeCount: a.DislikeCount, MyVote: a.MyVote, Preview: preview,
		})
	}
	w.Header().Set("Cache-Control", "private, max-age=30")
	httpx.WriteList(w, "OK", out, "")
}

func (h *handlers) legalArticleGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.store.GetLegalArticle(r.Context(), id, p.UserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if a.Status != store.HelpStatusPublished {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", a)
}

func (h *handlers) legalArticleVote(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Vote int16 `json:"vote"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.store.VoteLegalArticle(r.Context(), id, p.UserID, req.Vote)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_vote", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", a)
}

// ─── Admin legal articles ────────────────────────────────────────────────────

func (h *handlers) adminLegalArticlesList(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListLegalArticles(r.Context(), false, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) adminLegalArticleCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Title     string `json:"title"`
		Body      string `json:"body"`
		Status    int16  `json:"status"`
		SortOrder int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.store.CreateLegalArticle(r.Context(), h.ids(), req.Title, req.Body, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_article", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Article created.", a)
}

func (h *handlers) adminLegalArticleUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Title     string `json:"title"`
		Body      string `json:"body"`
		Status    int16  `json:"status"`
		SortOrder int    `json:"sort_order"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.store.UpdateLegalArticle(r.Context(), id, req.Title, req.Body, req.Status, req.SortOrder)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_article", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", a)
}

func (h *handlers) adminLegalArticleDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteLegalArticle(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]any{})
}
