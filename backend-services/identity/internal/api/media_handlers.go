package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/media"
	"xani.dev/pkg/httpx"
)

// partReadWindow is how long one part upload may take on a slow link. The
// server's global ReadTimeout is 10s (right for JSON); a part handler extends
// its own deadline through the ResponseController, per request.
const partReadWindow = 5 * time.Minute

// mediaOpen creates a resumable upload session, or re-attaches to one with the
// same idempotency key.
func (h *handlers) mediaOpen(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Idem       string `json:"idem"`
		Kind       string `json:"kind"`
		Mime       string `json:"mime"`
		Size       int64  `json:"size"`
		Width      int32  `json:"width"`
		Height     int32  `json:"height"`
		DurationMs int32  `json:"duration_ms"`
		CapturedAt string `json:"captured_at"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var captured *time.Time
	if req.CapturedAt != "" {
		if t, err := time.Parse(time.RFC3339, req.CapturedAt); err == nil {
			captured = &t
		}
	}
	view, err := h.media.Open(r.Context(), p.UserID, media.SessionInput{
		Idem: req.Idem, Kind: req.Kind, Mime: req.Mime, Size: req.Size,
		Width: req.Width, Height: req.Height, DurationMs: req.DurationMs, CapturedAt: captured,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"upload": view})
}

// mediaStatus is the resume read: which parts the server already has.
func (h *handlers) mediaStatus(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.Status(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"upload": view})
}

// mediaPart receives one raw chunk. Body is application/octet-stream; the
// SHA-256 of the part travels in X-Part-Sha256 and is verified as the bytes
// stream to storage.
func (h *handlers) mediaPart(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 0 || n > 100_000 {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_part", "Part number is not valid."))
		return
	}
	if r.ContentLength <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusLengthRequired, "length_required", "Part length is missing."))
		return
	}
	if r.ContentLength > 16<<20 {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "part_too_large", "Part is too large."))
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/octet-stream") {
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "unsupported_media_type", "Send raw bytes."))
		return
	}
	// A part may take minutes on a slow link (read from phone + write to Spaces).
	// Extend both deadlines for this request only; JSON handlers keep the server
	// defaults. Without the write extension, http.Server kills the connection
	// mid-PUT and the app sees a non-JSON body ("something unexpected").
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(partReadWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, r.ContentLength)

	view, err := h.media.PutPart(r.Context(), p.UserID, id, int32(n), r.ContentLength, r.Header.Get("X-Part-Sha256"), body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"upload": view})
}

// mediaComplete closes the session with the post form; the post is created in
// `processing` and the pipeline takes over.
func (h *handlers) mediaComplete(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Caption       string `json:"caption"`
		Visibility    string `json:"visibility"`
		AllowComments *bool  `json:"allow_comments"`
		AllowDuet     *bool  `json:"allow_duet"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.Complete(r.Context(), p.UserID, id, media.CompleteInput{
		Caption: req.Caption, Visibility: req.Visibility,
		AllowComments: req.AllowComments, AllowDuet: req.AllowDuet,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Posting.", map[string]any{"post": view})
}

// mediaAbort cancels an open session.
func (h *handlers) mediaAbort(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.media.Abort(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Cancelled.", nil)
}

// postGet reads one post (owner sees processing/failed too).
func (h *handlers) postGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.Post(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"post": view})
}

// postsMine is the caller's grid, keyset paginated.
func (h *handlers) postsMine(w http.ResponseWriter, r *http.Request, p principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	items, next, err := h.media.Mine(r.Context(), p.UserID, before, queryLimit(r, 24, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// postsLiked / postsSaved are the owner's own tabs, keyset paged on post id.
func (h *handlers) postsLiked(w http.ResponseWriter, r *http.Request, p principal) {
	h.postsReacted(w, r, p, "like")
}

func (h *handlers) postsSaved(w http.ResponseWriter, r *http.Request, p principal) {
	h.postsReacted(w, r, p, "save")
}

func (h *handlers) postsReacted(w http.ResponseWriter, r *http.Request, p principal, table string) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	items, next, err := h.media.Reacted(r.Context(), table, p.UserID, before, queryLimit(r, 24, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// postsByUser is another user's grid: live public posts only.
func (h *handlers) postsByUser(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	items, next, err := h.media.UserPosts(r.Context(), p.UserID, id, before, queryLimit(r, 24, 50), 0)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// postText publishes a text-only post.
func (h *handlers) postText(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Text          string `json:"text"`
		Visibility    string `json:"visibility"`
		AllowComments *bool  `json:"allow_comments"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.CreateText(r.Context(), p.UserID, media.CompleteInput{
		Caption: req.Text, Visibility: req.Visibility, AllowComments: req.AllowComments,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Posted.", map[string]any{"post": view})
}

// feed is the For You page. `cursor` empty = head.
func (h *handlers) feed(w http.ResponseWriter, r *http.Request, p principal) {
	items, next, err := h.media.Feed(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryLimit(r, 12, 30))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

func (h *handlers) postLike(w http.ResponseWriter, r *http.Request, p principal) {
	h.react(w, r, p, "like")
}

func (h *handlers) postSave(w http.ResponseWriter, r *http.Request, p principal) {
	h.react(w, r, p, "save")
}

// react sets (on=true) or clears a like/save. Body: {"on": bool}. Missing body
// means on=true so a bare POST from any client is a like.
func (h *handlers) react(w http.ResponseWriter, r *http.Request, p principal, kind string) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	on := true
	if r.ContentLength > 0 {
		var req struct {
			On *bool `json:"on"`
		}
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
		if req.On != nil {
			on = *req.On
		}
	}
	view, err := h.media.React(r.Context(), p.UserID, id, kind, on)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{kind: view})
}

// postView counts a watch. The client decides when a watch is long enough to
// count; the database decides whether it is the first one from this viewer, so
// a repeat is a cheap success rather than an inflated number.
func (h *handlers) postView(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.View(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"view": view})
}

// postComments pages a post's comments, newest first.
func (h *handlers) postComments(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	items, next, err := h.media.Comments(r.Context(), p.UserID, id, q.Get("cursor"), q.Get("sort"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// postUpdate applies an author's edit to their own post.
func (h *handlers) postUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req media.EditInput
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.media.Update(r.Context(), p.UserID, id, req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Updated.", map[string]any{"post": view})
}

// postDelete retires the author's own post.
func (h *handlers) postDelete(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.media.Delete(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]any{"post_id": strconv.FormatInt(id, 10)})
}

// postComment adds a comment; answers with it and the post's new count.
func (h *handlers) postComment(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Body     string `json:"body"`
		ParentID string `json:"parent_id"`
		ImageKey string `json:"image_key"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	parent, _ := strconv.ParseInt(req.ParentID, 10, 64)
	view, count, err := h.media.Comment(r.Context(), p.UserID, id, parent, req.Body, req.ImageKey)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"comment": view, "count": count})
}

// postCommentLike: POST /v1/posts/{id}/comments/{cid}/like body {"on":bool}.
func (h *handlers) postCommentLike(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cid, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || cid <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "bad_id", "Bad comment id."))
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	likes, err := h.media.CommentLike(r.Context(), p.UserID, id, cid, req.On)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"likes": likes, "on": req.On})
}

// commentImage: POST /v1/comments/image — the raw picture; answers its key.
func (h *handlers) commentImage(w http.ResponseWriter, r *http.Request, p principal) {
	body := http.MaxBytesReader(w, r.Body, (4<<20)+1)
	key, err := h.media.PutCommentImage(r.Context(), p.UserID, r.Header.Get("Content-Type"), r.ContentLength, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"image_key": key})
}

func queryLimit(r *http.Request, def, max int) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if n <= 0 || n > max {
		return def
	}
	return n
}
