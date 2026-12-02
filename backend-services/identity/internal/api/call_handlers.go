package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/call"
	"xani.dev/pkg/httpx"
)

// Signalling frames carry SDP; 64 KiB covers the largest offer with room.
const callBody = 72 << 10

// callStart places a call. Body: {"conversation_id","kind","client_id","relay_only"}.
// Every callee in the chat rings; the reply is the call, ICE servers and, for
// a group, the caller's room token.
func (h *handlers) callStart(w http.ResponseWriter, r *http.Request, p principal) {
	if h.calls == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "calls_unavailable", "Calling is not available right now."))
		return
	}
	if !micAllowed(p) {
		httpx.WriteError(w, micDisabledError())
		return
	}
	var req struct {
		ConversationID string `json:"conversation_id"`
		Kind           string `json:"kind"`
		ClientID       string `json:"client_id"`
		RelayOnly      bool   `json:"relay_only"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	conv, _ := strconv.ParseInt(strings.TrimSpace(req.ConversationID), 10, 64)
	res, err := h.calls.Start(r.Context(), p.UserID, p.DeviceID, conv, call.Kind(req.Kind), req.ClientID, req.RelayOnly)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Calling.", res)
}

// callGet is the resume read after a network hole.
func (h *handlers) callGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.calls.Get(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"call": view})
}

// callIncoming: the ringing call for this account, if any. Called when the
// app comes to the foreground or the stream reconnects, so a ring that started
// while the app was closed is not lost. Reply: {"call": view|null}.
func (h *handlers) callIncoming(w http.ResponseWriter, r *http.Request, p principal) {
	if h.calls == nil {
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"call": nil})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"call": h.calls.Incoming(p.UserID)})
}

// callRing: this device is showing the incoming screen.
func (h *handlers) callRing(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.calls.Ring(r.Context(), p.UserID, p.DeviceID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// callAccept joins. Body: {"relay_only"}. Reply: call, ICE, room token (group).
func (h *handlers) callAccept(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !micAllowed(p) {
		httpx.WriteError(w, micDisabledError())
		return
	}
	var req struct {
		RelayOnly bool `json:"relay_only"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	res, err := h.calls.Accept(r.Context(), p.UserID, p.DeviceID, id, req.RelayOnly)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Joined.", res)
}

// callReject declines. Body: {"reason": "declined"|"busy"}.
func (h *handlers) callReject(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if err := h.calls.Reject(r.Context(), p.UserID, p.DeviceID, id, req.Reason); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// callEnd hangs up. Body: {"reason": "hangup"|"lost"|"failed"}. Idempotent.
func (h *handlers) callEnd(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if err := h.calls.End(r.Context(), p.UserID, p.DeviceID, id, req.Reason); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// callSignal relays SDP / ICE. Body: {"to_user","to_device","type","payload"}.
// The payload is forwarded as-is and never logged.
func (h *handlers) callSignal(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		ToUser   string          `json:"to_user"`
		ToDevice string          `json:"to_device"`
		Type     string          `json:"type"`
		Payload  json.RawMessage `json:"payload"`
	}
	if err := httpx.ReadJSON(w, r, &req, callBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	toUser, _ := strconv.ParseInt(strings.TrimSpace(req.ToUser), 10, 64)
	toDevice, _ := strconv.ParseInt(strings.TrimSpace(req.ToDevice), 10, 64)
	if err := h.calls.Signal(r.Context(), p.UserID, p.DeviceID, id, call.SignalInput{
		ToUser: toUser, ToDevice: toDevice, Type: req.Type, Payload: req.Payload,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// callAdd brings someone into an active call. Body: {"user_id"}. Reply
// carries the caller's own room token when the call just became a group.
func (h *handlers) callAdd(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	room, err := h.calls.Add(r.Context(), p.UserID, p.DeviceID, id, user)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	data := map[string]any{}
	if room != nil {
		data["room"] = room
	}
	httpx.WriteJSON(w, http.StatusOK, "Invited.", data)
}

// callIce refreshes TURN credentials for a long call.
func (h *handlers) callIce(w http.ResponseWriter, r *http.Request, p principal) {
	if h.calls == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "calls_unavailable", "Calling is not available right now."))
		return
	}
	relay := r.URL.Query().Get("relay_only") == "1"
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"ice": h.calls.Ice(p.UserID, relay)})
}

// ─── live ────────────────────────────────────────────────────────────────────

func (h *handlers) liveStart(w http.ResponseWriter, r *http.Request, p principal) {
	if h.live == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "live_unavailable", "Live is not available right now."))
		return
	}
	// Going live opens the host microphone; a moderator mic deny blocks it.
	if !micAllowed(p) {
		httpx.WriteError(w, micDisabledError())
		return
	}
	var req struct {
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		CoverURL string `json:"cover_url"`
		Tint     string `json:"tint"`
		Audience string `json:"audience"`
		Password string `json:"password"`
		// Seats: audio room seats, host included. Requests: video co-host
		// requests open (default yes).
		Seats    int   `json:"seats"`
		Requests *bool `json:"requests"`
		// ClientID: the device's key for this go-live; a retry returns the
		// same room instead of restarting (and losing verified time).
		ClientID string `json:"client_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.live.Start(r.Context(), p.UserID, broadcast.StartInput{
		Kind: req.Kind, Title: req.Title, CoverURL: req.CoverURL, Tint: req.Tint,
		Audience: req.Audience, Password: req.Password, Seats: req.Seats, Requests: req.Requests,
		ClientID: req.ClientID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "You are live.", res)
}

func (h *handlers) liveOpen(w http.ResponseWriter, r *http.Request, p principal) {
	if h.live == nil {
		httpx.WriteList(w, "OK", []any{}, "")
		return
	}
	httpx.WriteList(w, "OK", h.live.Open(r.Context(), p.UserID, queryLimit(r, 50, 500)), "")
}

// liveHeartbeat: host or viewer keepalive. Body {"mode": "sfu"|"hls"} (viewers);
// hosts also send {"muted","camera_off"} so mute / camera-off can freeze
// verified time without waiting for a separate stage call.
// Answers with the room as it is now, so the count and "still live" ride here.
func (h *handlers) liveHeartbeat(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Mode      string `json:"mode"`
		Muted     *bool  `json:"muted"`
		CameraOff *bool  `json:"camera_off"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", h.live.Heartbeat(p.UserID, id, req.Mode, req.Muted, req.CameraOff))
}

func (h *handlers) liveGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.live.Get(id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"room": view})
}

// liveCover: raw image bytes (image/* Content-Type) → {"cover_url": key}.
// The key goes into the next liveStart as cover_url and onto the listing card.
func (h *handlers) liveCover(w http.ResponseWriter, r *http.Request, p principal) {
	if h.covers == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "covers_unavailable", "Cover pictures are unavailable right now."))
		return
	}
	if r.ContentLength == 0 {
		httpx.WriteError(w, httpx.E(http.StatusLengthRequired, "length_required", "Picture length is missing."))
		return
	}
	if r.ContentLength > h.covers.MaxBytes() {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "image_too_large", "That picture is too large."))
		return
	}
	mime := r.Header.Get("Content-Type")
	if !strings.HasPrefix(mime, "image/") {
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_image", "Send the picture as raw image bytes with an image Content-Type."))
		return
	}
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(avatarReadWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, h.covers.MaxBytes()+1)
	key, err := h.covers.Put(r.Context(), p.UserID, mime, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Cover saved.", map[string]any{"cover_url": key})
}

// liveJoin: body (optional) {"password"} for a locked room.
func (h *handlers) liveJoin(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	res, err := h.live.Join(r.Context(), p.UserID, id, req.Password, h.reconnectGrace)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// liveLeave: body {"mode": "sfu"|"hls"} — what join handed out.
func (h *handlers) liveLeave(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.live.Leave(p.UserID, id)
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// liveKeepOpen: the host's three-dot "don't close my room" toggle.
// Body: {"enabled": true|false}. Enforced against dashboard role ids.
func (h *handlers) liveKeepOpen(w http.ResponseWriter, r *http.Request, p principal) {
	if h.live == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "live_unavailable", "Live is not available right now."))
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.live.SetKeepOpen(r.Context(), p.UserID, id, req.Enabled, false); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"enabled": req.Enabled})
}

// liveEnd closes the host's room and answers with the summary card numbers.
// Body (optional): {"reason": "host_ended"|"lost"|"battery"|"background"|"app_closed"}.
// The reason is recorded; the time credited never depends on it (the ledger
// ends at the last server-observed proof, whatever the device says).
func (h *handlers) liveEnd(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	reason := ""
	switch req.Reason {
	case "host_ended", "lost", "battery", "background", "app_closed":
		reason = req.Reason
	}
	sum, err := h.live.End(r.Context(), p.UserID, id, reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Live ended.", map[string]any{"summary": sum})
}

// liveStyle: the host repaints the room mid-broadcast.
// Body: {"tint": "#RRGGBB", "bg_url": "lb/…"} — colour, photo key, or both.
// A colour without bg_url clears a photo so the wash shows. The room's
// wash, every viewer's backdrop and the Live tab's card all follow from
// the one live_style frame.
func (h *handlers) liveStyle(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Tint  string  `json:"tint"`
		BgURL *string `json:"bg_url"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.live.SetStyle(r.Context(), p.UserID, id, req.Tint, req.BgURL); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Background updated.", nil)
}

// liveBg: raw image bytes (image/* Content-Type) → {"bg_url": key}.
// The key goes into liveStyle as bg_url and onto every device in the audio room.
func (h *handlers) liveBg(w http.ResponseWriter, r *http.Request, p principal) {
	if h.bgs == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "bg_unavailable", "Background pictures are unavailable right now."))
		return
	}
	if r.ContentLength == 0 {
		httpx.WriteError(w, httpx.E(http.StatusLengthRequired, "length_required", "Picture length is missing."))
		return
	}
	if r.ContentLength > h.bgs.MaxBytes() {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "image_too_large", "That picture is too large."))
		return
	}
	mime := r.Header.Get("Content-Type")
	if !strings.HasPrefix(mime, "image/") {
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_image", "Send the picture as raw image bytes with an image Content-Type."))
		return
	}
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(avatarReadWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)
	body := http.MaxBytesReader(w, r.Body, h.bgs.MaxBytes()+1)
	key, err := h.bgs.Put(r.Context(), p.UserID, mime, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Background saved.", map[string]any{"bg_url": key})
}

// liveGuest: host invites a viewer to publish. Body: {"user_id"}.
func (h *handlers) liveGuest(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	if err := h.live.Guest(r.Context(), p.UserID, id, user); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Invited.", nil)
}

// liveChat: one line into the room. Body: {"text","client_id","sticker_id",
// "to_user_id"} — text, a sticker from the tray, or both, optionally aimed at
// one person in the room. Ephemeral — fanned out on live_chat, never stored.
// client_id settles the sender's bubble.
func (h *handlers) liveChat(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Text      string `json:"text"`
		ClientID  string `json:"client_id"`
		StickerID string `json:"sticker_id"`
		ToUserID  string `json:"to_user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	stickerID, _ := strconv.ParseInt(strings.TrimSpace(req.StickerID), 10, 64)
	toUser, _ := strconv.ParseInt(strings.TrimSpace(req.ToUserID), 10, 64)
	line, err := h.live.Chat(r.Context(), p.UserID, id, broadcast.ChatInput{
		Text: req.Text, ClientID: req.ClientID, StickerID: stickerID, ToUserID: toUser,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sent.", map[string]any{"message": line})
}

// livePeople: who is in the room. Query: limit, cursor (joined_at_ms of the
// last viewer on the previous page). Reply: {"items":[…],"viewers":n}.
func (h *handlers) livePeople(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	people, err := h.live.People(r.Context(), p.UserID, id, cursor, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", people)
}
