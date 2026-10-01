package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/stories"
	"xani.dev/pkg/httpx"
)

// Stories (24-hour status) and the activity lane. See internal/stories.

const storyReadWindow = 90 * time.Second

func (h *handlers) storiesReady(w http.ResponseWriter) bool {
	if h.stories == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "stories_unavailable", "Stories are unavailable right now."))
		return false
	}
	return true
}

// storyRail: GET /v1/stories?user_id= — every poster with a live story the
// caller may see. Reply: {"items":[{user, stories:[…], unseen, mine}]}.
func (h *handlers) storyRail(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("user_id")), 10, 64)
	items, err := h.stories.Rail(r.Context(), p.UserID, user)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// storyPost: POST /v1/stories body {"kind","media_key","text","bg","audience"}.
func (h *handlers) storyPost(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	var req struct {
		Kind     string `json:"kind"`
		MediaKey string `json:"media_key"`
		Text     string `json:"text"`
		Bg       string `json:"bg"`
		Audience string `json:"audience"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.stories.Post(r.Context(), p.UserID, stories.Input{
		Kind: req.Kind, MediaKey: req.MediaKey, Text: req.Text, Bg: req.Bg, Audience: req.Audience,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Posted.", map[string]any{"story": v})
}

// storyMedia: PUT /v1/stories/media — raw image/video bytes with a
// Content-Type; reply {"media_key": key} to pass into storyPost.
func (h *handlers) storyMedia(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(storyReadWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, (40<<20)+1)
	key, err := h.stories.PutMedia(r.Context(), p.UserID, r.Header.Get("Content-Type"), r.ContentLength, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"media_key": key})
}

// storyDelete: DELETE /v1/stories/{id}.
func (h *handlers) storyDelete(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.stories.Delete(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", nil)
}

// storyView: POST /v1/stories/{id}/view — the caller watched it.
func (h *handlers) storyView(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.stories.MarkViewed(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// storyViewers: GET /v1/stories/{id}/viewers — owner only.
func (h *handlers) storyViewers(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.stories.Viewers(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// activityList: GET /v1/activity?cursor=&limit= — the caller's lane.
func (h *handlers) activityList(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.storiesReady(w) {
		return
	}
	q := r.URL.Query()
	cursor, _ := strconv.ParseInt(strings.TrimSpace(q.Get("cursor")), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, next, err := h.stories.Activities(r.Context(), p.UserID, cursor, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "next_cursor": next})
}

// noticesList: GET /v1/notices?before=&limit= — inbox notifications tab.
func (h *handlers) noticesList(w http.ResponseWriter, r *http.Request, p principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Notices are not available."))
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	items, next, err := h.media.Notices(r.Context(), p.UserID, before, queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// noticesUnread: GET /v1/notices/unread — badge count for the notifications tab.
func (h *handlers) noticesUnread(w http.ResponseWriter, r *http.Request, p principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Notices are not available."))
		return
	}
	n, err := h.media.UnreadNotices(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"count": n})
}

// noticesSeen: POST /v1/notices/seen {last_id?} — the tab was opened; clear the badge.
func (h *handlers) noticesSeen(w http.ResponseWriter, r *http.Request, p principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Notices are not available."))
		return
	}
	var req struct {
		LastID string `json:"last_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	lastID, _ := strconv.ParseInt(req.LastID, 10, 64)
	if err := h.media.MarkNoticesSeen(r.Context(), p.UserID, lastID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{})
}
