package api

import (
	"net/http"
	"strconv"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/profile"
	"xani.dev/pkg/httpx"
)

// userGet is another account's public header plus the caller's relation to it.
//
// `?visit=1` is the profile screen opening, which is the one caller that counts
// as a visit. Every other reader of this route (a chat header, a post's author)
// is not somebody looking at a profile and must not move the number.
func (h *handlers) userGet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	view, err := h.profile.Person(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if r.URL.Query().Get("visit") == "1" {
		h.profile.Visit(r.Context(), p.UserID, id)
	}
	if roomID, kind, title := personLive(h.live, p.UserID, id, view.FollowsYou); roomID != "" {
		view.LiveRoomID, view.LiveKind, view.LiveTitle = roomID, kind, title
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"user": view})
}

// personLive is the in-memory open room for this host, if the caller may
// see it. No extra DB: friends-only uses FollowsYou already on the view.
// The host's own profile never carries a room (they are already in it).
// Unknown / away / private / not live → empty (fail closed).
func personLive(live *broadcast.Service, viewer, host int64, followsYou bool) (id, kind, title string) {
	if live == nil || host == 0 || viewer == host {
		return "", "", ""
	}
	room, ok := live.HostLive(host)
	if !ok || !room.Live {
		return "", "", ""
	}
	if room.Audience == broadcast.AudiencePrivate {
		return "", "", ""
	}
	if room.Audience == broadcast.AudienceFriends && !followsYou {
		return "", "", ""
	}
	return room.ID, room.Kind, room.Title
}

// profileVisits pages who opened the caller's profile this month, latest first.
func (h *handlers) profileVisits(w http.ResponseWriter, r *http.Request, p principal) {
	items, next, err := h.profile.Visitors(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// userFollow sets (on=true, the default) or clears a follow. Body: {"on": bool}.
func (h *handlers) userFollow(w http.ResponseWriter, r *http.Request, p principal) {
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
	view, err := h.profile.Follow(r.Context(), p.UserID, id, on)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"follow": view})
}

// userFollowers / userFollowing page the two sides of the graph, newest first.
func (h *handlers) userFollowers(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, next, err := h.profile.Followers(r.Context(), p.UserID, id, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	attachPersonLive(h.live, p.UserID, items)
	httpx.WriteList(w, "OK", items, next)
}

func (h *handlers) userFollowing(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, next, err := h.profile.Following(r.Context(), p.UserID, id, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	attachPersonLive(h.live, p.UserID, items)
	httpx.WriteList(w, "OK", items, next)
}

// myBlocked pages the caller's blocked accounts, newest first.
func (h *handlers) myBlocked(w http.ResponseWriter, r *http.Request, p principal) {
	items, next, err := h.profile.Blocked(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// myLiveBlocked pages who the caller keeps out of their own lives.
func (h *handlers) myLiveBlocked(w http.ResponseWriter, r *http.Request, p principal) {
	items, next, err := h.profile.LiveBlocked(r.Context(), p.UserID, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

// myLiveUnblock lifts the caller's own live block on {id}. The host is the
// caller, so nobody can lift another host's block through this route.
func (h *handlers) myLiveUnblock(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.ClearLiveBan(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Unblocked.", map[string]any{"blocked": false})
}

// userSearch answers ?q= with people matching by @username, email or name.
func (h *handlers) userSearch(w http.ResponseWriter, r *http.Request, p principal) {
	items, err := h.profile.Search(r.Context(), p.UserID, r.URL.Query().Get("q"), queryLimit(r, 20, 30))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	attachPersonLive(h.live, p.UserID, items)
	httpx.WriteList(w, "OK", items, "")
}

// attachPersonLive stamps each row with the host's open room when the
// caller may see it. HostLive is in-memory only — no Postgres per row.
func attachPersonLive(live *broadcast.Service, viewer int64, items []profile.PersonView) {
	if live == nil || len(items) == 0 {
		return
	}
	for i := range items {
		host, err := strconv.ParseInt(items[i].ID, 10, 64)
		if err != nil || host == 0 {
			continue
		}
		if roomID, kind, title := personLive(live, viewer, host, items[i].FollowsYou); roomID != "" {
			items[i].LiveRoomID, items[i].LiveKind, items[i].LiveTitle = roomID, kind, title
		}
	}
}

// postStream is the per-post realtime channel: new comments and counter moves
// while a comment sheet is open. Same framing as the profile stream.
func (h *handlers) postStream(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// A private or missing post must not leak its comment traffic.
	if _, err := h.media.Post(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sub := h.media.SubscribePost(id)
	if sub == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "stream_unavailable",
			"Live updates are busy. The app will keep working."))
		return
	}
	defer sub.Close()

	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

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
			writeRaw(w, rc, "event: bye\ndata: {\"reason\":\"rotate\"}\n\n")
			return
		case <-heartbeat.C:
			if !writeRaw(w, rc, ": ping\n\n") {
				return
			}
		case ev := <-sub.Events():
			if !writeEvent(w, rc, live.Event{Kind: ev.Kind, Rev: ev.Rev, Data: ev.Data}) {
				return
			}
			if sub.Dropped() > 0 {
				if !writeRaw(w, rc, "event: resync\ndata: {}\n\n") {
					return
				}
			}
		}
	}
}
