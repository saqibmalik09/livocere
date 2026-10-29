package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// profileMe returns the whole profile screen — identity, display fields and
// balances — in one cached read.
func (h *handlers) profileMe(w http.ResponseWriter, r *http.Request, p principal) {
	view, err := h.profile.Me(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"profile": view})
}

// profileUpdate is a partial write: only the keys present in the body change.
// Sending the full object would make two devices editing different fields
// overwrite each other.
//
// It is POST rather than PATCH because `HttpURLConnection` on Android cannot
// send PATCH, and a client-side workaround for a verb is not worth a round of
// "why does saving fail only on Android".
func (h *handlers) profileUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		FullName *string `json:"full_name"`
		Bio      *string `json:"bio"`
		Status   *string `json:"status"`
		Location *string `json:"location"`
		Gender   *string `json:"gender"`
		// Country: ISO2 ("BD"), the shape every client already carries
		// (dial-code pickers, flags). "" clears the region; absent leaves it.
		Country *string `json:"country"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := profile.UpdateInput{
		FullName: req.FullName,
		Bio:      req.Bio,
		Status:   req.Status,
		Location: req.Location,
		Gender:   req.Gender,
	}
	// Resolved here, not in the profile package: this layer owns the
	// reference-data cache.
	if req.Country != nil {
		iso2 := strings.ToUpper(strings.TrimSpace(*req.Country))
		if iso2 == "" {
			zero := int16(0)
			in.Country, in.CountryID = req.Country, &zero
		} else if c, ok := h.svc.RefData().CountryByISO2(iso2); ok {
			in.Country, in.CountryID = &c.ISO2, &c.ID
		} else {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_country", "That country is not recognized."))
			return
		}
	}
	view, err := h.profile.Update(r.Context(), p.UserID, in)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Profile saved.", map[string]any{"profile": view})
}

// profileStatus writes "what's on your mind" alone — the endpoint the status
// editor calls while the user types.
func (h *handlers) profileStatus(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Status string `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.profile.SetStatus(r.Context(), p.UserID, req.Status)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"profile": view})
}

// avatarReadWindow bounds a picture upload. Generous enough for a few MB on a
// weak link, short enough that a stalled phone does not hold a connection.
const avatarReadWindow = 2 * time.Minute

// profileAvatar takes the new profile picture as raw image bytes, with the
// type in Content-Type. No multipart and no base64: the phone has already
// downscaled the still, and wrapping it would cost a third more bytes on the
// worst connections for nothing.
//
// The response is the whole profile, so the client repaints from the reply and
// every other device gets the same object on the profile stream.
func (h *handlers) profileAvatar(w http.ResponseWriter, r *http.Request, p principal) {
	if r.ContentLength == 0 {
		httpx.WriteError(w, httpx.E(http.StatusLengthRequired, "length_required", "Picture length is missing."))
		return
	}
	if r.ContentLength > media.DefaultAvatarBytes {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "image_too_large",
			"That picture is too large."))
		return
	}
	mime := r.Header.Get("Content-Type")
	if !strings.HasPrefix(mime, "image/") {
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_image",
			"Send the picture as raw image bytes with an image Content-Type."))
		return
	}
	// Reading megabytes off a phone can outlast the server's JSON-sized
	// deadlines; extend them for this request only.
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(avatarReadWindow)
	_ = rc.SetReadDeadline(deadline)
	_ = rc.SetWriteDeadline(deadline)

	// The service enforces the real ceiling while it spools; this reader stops
	// a client that lied in Content-Length from streaming forever.
	body := http.MaxBytesReader(w, r.Body, media.DefaultAvatarBytes+1)
	view, err := h.profile.SetAvatar(r.Context(), p.UserID, mime, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Picture saved.", map[string]any{"profile": view})
}

// profileUsername changes the handle, once per change window.
func (h *handlers) profileUsername(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Username string `json:"username"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.profile.Rename(r.Context(), p.UserID, req.Username)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Username updated.", map[string]any{"profile": view})
}

// profileUsernameCheck answers the availability hint under the username field
// while the user is still typing. Cheap on purpose: shape and reserved-name
// checks run before anything touches the database.
func (h *handlers) profileUsernameCheck(w http.ResponseWriter, r *http.Request, p principal) {
	result, err := h.profile.CheckUsername(r.Context(), p.UserID, r.URL.Query().Get("u"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", result)
}

// walletMove applies one idempotent wallet movement. Gated on
// `finance.adjust_wallet`: coins and diamonds are money, and no client may
// price or mint them.
func (h *handlers) walletMove(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		UserID   string `json:"user_id"` // int64 as string
		Kind     int16  `json:"kind"`
		Coins    int64  `json:"coins"`
		Diamonds int64  `json:"diamonds"`
		Beans    int64  `json:"beans"`
		Ref      string `json:"ref"` // idempotency key
		Note     string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, convErr := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	if convErr != nil || userID <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_user",
			"That is not a valid account id."))
		return
	}
	kind := req.Kind
	if kind == 0 {
		kind = store.WalletAdjust
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "Staff adjustment"
	}
	balance, err := h.profile.Move(r.Context(), profile.EntryInput{
		UserID: userID, Kind: kind,
		Coins: req.Coins, Diamonds: req.Diamonds, Beans: req.Beans, Ref: req.Ref,
		ActorID: p.UserID, Note: note,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Balance updated.", map[string]any{"balance": balance})
}

// ─── realtime stream ─────────────────────────────────────────────────────────

const (
	// streamHeartbeat keeps the connection alive through proxies that reap idle
	// sockets, and tells the client the stream is healthy when nothing changed.
	streamHeartbeat = 20 * time.Second
	// streamLifetime recycles the connection so a load balancer drain or a token
	// rotation never leaves a phone attached to a stale process. The client
	// reconnects with a full read, which is also how it recovers from drops.
	streamLifetime = 10 * time.Minute
)

// profileStream is the Server-Sent Events channel for one account: profile
// edits and balance movements arrive as they happen.
//
// SSE rather than WebSocket for this surface: it is one-directional, it survives
// every proxy that speaks HTTP/1.1, and it needs no framing layer on the client.
// Chat, which is bidirectional, keeps its own persistent connection.
func (h *handlers) profileStream(w http.ResponseWriter, r *http.Request, p principal) {
	sub := h.profile.Subscribe(p.UserID)
	if sub == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "stream_unavailable",
			"Live updates are busy. The app will keep working."))
		return
	}
	defer sub.Close()

	// This stream is also what "online" means: chat presence counts open
	// streams, and the last one closing starts the last-seen clock.
	if h.chat != nil {
		h.chat.Connected(p.UserID)
		defer h.chat.Disconnected(p.UserID)
	}

	// The server has a 15s write timeout for requests; a stream must opt out of
	// it or it would be cut mid-life. Each write still gets its own deadline.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no") // nginx must not buffer a stream
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

	// First frame is the current state, so a client that just connected is
	// correct without a second call, and a reconnect after a drop resyncs.
	if view, err := h.profile.Me(r.Context(), p.UserID); err == nil {
		if !writeEvent(w, rc, live.Event{Kind: live.KindProfile, Rev: view.Rev, Data: view}) {
			return
		}
	}

	heartbeat := time.NewTicker(streamHeartbeat)
	defer heartbeat.Stop()
	lifetime := time.NewTimer(streamLifetime)
	defer lifetime.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done():
			return
		case <-lifetime.C:
			// Ask for a reconnect instead of dropping silently.
			writeRaw(w, rc, "event: bye\ndata: {\"reason\":\"rotate\"}\n\n")
			return
		case <-heartbeat.C:
			if !writeRaw(w, rc, ": ping\n\n") {
				return
			}
		case ev := <-sub.Events():
			if !writeEvent(w, rc, ev) {
				return
			}
			// Tell a client that fell behind to re-read once, rather than letting
			// it believe a patched view is complete.
			if sub.Dropped() > 0 {
				if !writeRaw(w, rc, "event: resync\ndata: {}\n\n") {
					return
				}
			}
		}
	}
}

func writeEvent(w http.ResponseWriter, rc *http.ResponseController, ev live.Event) bool {
	payload, err := json.Marshal(ev)
	if err != nil {
		return true // skip one bad frame; never kill the stream over it
	}
	return writeRaw(w, rc, "event: "+ev.Kind+"\ndata: "+string(payload)+"\n\n")
}

// writeRaw bounds every frame with its own deadline: a dead peer that never
// ACKs must not pin a goroutine and a connection forever.
func writeRaw(w http.ResponseWriter, rc *http.ResponseController, frame string) bool {
	if err := rc.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return false
	}
	if _, err := w.Write([]byte(frame)); err != nil {
		return false
	}
	return rc.Flush() == nil
}
