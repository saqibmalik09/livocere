package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/chat"
	"xani.dev/pkg/httpx"
)

// chatMediaWindow bounds one attachment upload on a weak link.
const chatMediaWindow = 5 * time.Minute

// chatOpen finds or creates the caller's direct chat with {"user_id"}.
func (h *handlers) chatOpen(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	other, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	view, err := h.chat.Open(r.Context(), p.UserID, other)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"conversation": view})
}

// chatInbox pages the caller's chats, most recent first.
func (h *handlers) chatInbox(w http.ResponseWriter, r *http.Request, p principal) {
	items, next, err := h.chat.Inbox(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryLimit(r, 50, 100))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// chatGet is one chat's header row.
func (h *handlers) chatGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.Get(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"conversation": view})
}

// chatMessages pages a thread: ?before_seq= walks back, ?after_seq= resumes.
func (h *handlers) chatMessages(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before_seq"), 10, 64)
	after, _ := strconv.ParseInt(q.Get("after_seq"), 10, 64)
	items, err := h.chat.Messages(r.Context(), p.UserID, id, before, after, queryLimit(r, 50, 100))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, "")
}

// chatSend appends a text-like message. Body:
// {"kind","body","reply_to","client_id"}. The reply is the canonical message
// plus the caller's inbox row.
func (h *handlers) chatSend(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Kind     string `json:"kind"`
		Body     string `json:"body"`
		ReplyTo  string `json:"reply_to"`
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, 32<<10); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reply, _ := strconv.ParseInt(strings.TrimSpace(req.ReplyTo), 10, 64)
	res, err := h.chat.Send(r.Context(), p.UserID, id, chat.SendInput{
		Kind: req.Kind, Body: req.Body, ReplyTo: reply, ClientID: req.ClientID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", res)
}

// chatSendMedia stores one attachment and appends its message in one request.
//
// The file is the raw body (Content-Type = its mime); everything else rides in
// the query and headers so the bytes are never wrapped:
//
//	?kind=image|video|voice|document&client_id=&caption=&reply_to=
//	X-File-Name: original name (documents)   X-Media-Ms: duration (voice/video)
func (h *handlers) chatSendMedia(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if r.ContentLength <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusLengthRequired, "length_required", "File length is missing."))
		return
	}
	limits := h.chat.Limits()
	if r.ContentLength > limits.MaxMediaBytes {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "file_too_large", "That file is too large."))
		return
	}
	q := r.URL.Query()
	reply, _ := strconv.ParseInt(strings.TrimSpace(q.Get("reply_to")), 10, 64)
	ms, _ := strconv.ParseInt(strings.TrimSpace(r.Header.Get("X-Media-Ms")), 10, 32)

	rc := http.NewResponseController(w)
	deadline := time.Now().Add(chatMediaWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, limits.MaxMediaBytes+1)

	res, err := h.chat.SendMedia(r.Context(), p.UserID, id, chat.SendInput{
		Kind: q.Get("kind"), Body: q.Get("caption"), ReplyTo: reply, ClientID: q.Get("client_id"),
	}, r.Header.Get("Content-Type"), r.Header.Get("X-File-Name"), int32(ms), r.ContentLength, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", res)
}

// chatAck moves the caller's markers: {"delivered_seq","read_seq"}.
func (h *handlers) chatAck(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		DeliveredSeq int64 `json:"delivered_seq"`
		ReadSeq      int64 `json:"read_seq"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.Ack(r.Context(), p.UserID, id, req.DeliveredSeq, req.ReadSeq)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"conversation": view})
}

// chatTyping forwards {"typing": bool} to the other side. Never stored.
func (h *handlers) chatTyping(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Typing bool `json:"typing"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.chat.Typing(r.Context(), p.UserID, id, req.Typing); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// chatSettings writes pin/mute/archive and the shared disappearing timer.
// Body: {"pinned"?,"muted"?,"archived"?,"vanish_seconds"?}.
func (h *handlers) chatSettings(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Pinned        *bool  `json:"pinned"`
		Muted         *bool  `json:"muted"`
		Archived      *bool  `json:"archived"`
		VanishSeconds *int32 `json:"vanish_seconds"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.SetSettings(r.Context(), p.UserID, id, chat.SettingsInput{
		Pinned: req.Pinned, Muted: req.Muted, Archived: req.Archived, VanishSeconds: req.VanishSeconds,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"conversation": view})
}

// chatClear hides the history so far from the caller.
func (h *handlers) chatClear(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.Clear(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Chat cleared.", map[string]any{"conversation": view})
}

// chatDelete removes the chat from the caller's list.
func (h *handlers) chatDelete(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.chat.Delete(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Chat deleted.", nil)
}

// messageReact sets {"emoji"} or clears it (empty) on one message.
func (h *handlers) messageReact(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.chat.React(r.Context(), p.UserID, id, req.Emoji); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// messageEdit replaces {"body"} of the caller's own message.
func (h *handlers) messageEdit(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	if err := httpx.ReadJSON(w, r, &req, 32<<10); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.Edit(r.Context(), p.UserID, id, req.Body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Edited.", map[string]any{"message": view})
}

// messageUnsend removes the caller's own message for everyone.
func (h *handlers) messageUnsend(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.chat.Unsend(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Unsent.", map[string]any{"message": view})
}

// userBlock sets or clears a block: {"on": bool} (default true).
func (h *handlers) userBlock(w http.ResponseWriter, r *http.Request, p principal) {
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
	if err := h.chat.Block(r.Context(), p.UserID, id, on); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"blocked": on})
}

// userReport files a report: {"reason","conversation_id"?,"message_id"?}.
func (h *handlers) userReport(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason         string `json:"reason"`
		ConversationID string `json:"conversation_id"`
		MessageID      string `json:"message_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	conv, _ := strconv.ParseInt(strings.TrimSpace(req.ConversationID), 10, 64)
	msg, _ := strconv.ParseInt(strings.TrimSpace(req.MessageID), 10, 64)
	if err := h.chat.Report(r.Context(), p.UserID, id, conv, msg, req.Reason); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Thanks. We will review this.", nil)
}
