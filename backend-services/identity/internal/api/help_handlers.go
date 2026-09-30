package api

import (
	"errors"
	"net/http"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const supportMediaPrefix = "sp"

// ─── Help articles (public + vote) ───────────────────────────────────────────

func (h *handlers) helpArticlesList(w http.ResponseWriter, r *http.Request, p principal) {
	list, err := h.store.ListHelpArticles(r.Context(), true, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// List cards omit long body to keep the payload small.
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

func (h *handlers) helpArticleGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	a, err := h.store.GetHelpArticle(r.Context(), id, p.UserID)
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

func (h *handlers) helpArticleVote(w http.ResponseWriter, r *http.Request, p principal) {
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
	a, err := h.store.VoteHelpArticle(r.Context(), id, p.UserID, req.Vote)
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

// ─── Admin help articles ─────────────────────────────────────────────────────

func (h *handlers) adminHelpArticlesList(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListHelpArticles(r.Context(), false, 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) adminHelpArticleCreate(w http.ResponseWriter, r *http.Request, _ principal) {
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
	a, err := h.store.CreateHelpArticle(r.Context(), h.ids(), req.Title, req.Body, req.Status, req.SortOrder)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_article", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Article created.", a)
}

func (h *handlers) adminHelpArticleUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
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
	a, err := h.store.UpdateHelpArticle(r.Context(), id, req.Title, req.Body, req.Status, req.SortOrder)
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

func (h *handlers) adminHelpArticleDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteHelpArticle(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Article not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]bool{"deleted": true})
}

// ─── Support tickets (user) ──────────────────────────────────────────────────

func (h *handlers) supportTicketMedia(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), supportMediaPrefix, h.ids(), "ticket", mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{"key": key, "mime": outMime})
}

func (h *handlers) supportTicketCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req struct {
		Subject        string   `json:"subject"`
		Body           string   `json:"body"`
		AttachmentKeys []string `json:"attachment_keys"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.store.CreateSupportTicket(r.Context(), h.ids(), p.UserID, req.Subject, req.Body, req.AttachmentKeys)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_ticket", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Report submitted.", t)
}

func (h *handlers) supportTicketsMine(w http.ResponseWriter, r *http.Request, p principal) {
	list, err := h.store.ListMySupportTickets(r.Context(), p.UserID, 50)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) supportTicketGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.store.GetSupportTicket(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	staff := p.Grants != nil && p.Grants.CanSlug("admin.manage_help", store.ScopeGlobal, 0)
	if t.UserID != p.UserID && !staff {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
		return
	}
	replies, err := h.store.ListSupportReplies(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"ticket": t, "replies": replies})
}

func (h *handlers) supportTicketReply(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.store.GetSupportTicket(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	staff := p.Grants != nil && p.Grants.CanSlug("admin.manage_help", store.ScopeGlobal, 0)
	if t.UserID != p.UserID && !staff {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
		return
	}
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	// Dashboard staff replies are staff; ticket owners reply as themselves even if they also have the perm.
	isStaff := staff && t.UserID != p.UserID
	reply, err := h.store.AddSupportReply(r.Context(), h.ids(), id, p.UserID, req.Body, isStaff)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_reply", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Reply sent.", reply)
}

// ─── Admin support tickets ───────────────────────────────────────────────────

func (h *handlers) adminSupportTicketsList(w http.ResponseWriter, r *http.Request, _ principal) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	list, err := h.store.ListSupportTicketsAdmin(r.Context(), status, 100)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", err.Error()))
		return
	}
	payload := map[string]any{"items": list}
	if total, err := h.store.CountSupportTickets(r.Context(), status); err == nil {
		payload["total"] = total
	}
	if status == "" {
		if pending, err := h.store.CountSupportTickets(r.Context(), store.TicketPending); err == nil {
			payload["pending"] = pending
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", payload)
}

func (h *handlers) adminSupportTicketStatus(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	t, err := h.store.UpdateSupportTicketStatus(r.Context(), id, req.Status)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", err.Error()))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Status updated.", t)
}

func (h *handlers) adminSupportTicketReply(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	reply, err := h.store.AddSupportReply(r.Context(), h.ids(), id, p.UserID, req.Body, true)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Report not found."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_reply", err.Error()))
		return
	}
	if ticket, terr := h.store.GetSupportTicket(r.Context(), id); terr == nil && h.media != nil {
		h.media.NotifySupportReply(r.Context(), ticket.UserID, ticket.ID, ticket.Subject, req.Body)
	}
	httpx.WriteJSON(w, http.StatusCreated, "Reply sent.", reply)
}
