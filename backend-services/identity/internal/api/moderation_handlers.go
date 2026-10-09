package api

import (
	"net/http"
	"strconv"
	"strings"

	"xani.dev/pkg/httpx"
)

// Live-room moderation, hearts and chat reactions (broadcast/moderation.go).

// liveMods: the host's moderator list. Reply: {"items":[{user, expires_ms}]}.
func (h *handlers) liveMods(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.live.Moderators(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// liveSetMod: body {"user_id","days"}; days <= 0 removes. Host only.
func (h *handlers) liveSetMod(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
		Days   int    `json:"days"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	v, err := h.live.SetModerator(r.Context(), p.UserID, id, user, req.Days)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"moderator": v})
}

// liveModerate: body {"user_id","action":"mute|unmute|block|unblock|kick","minutes"}.
// Reply: {"until_ms": n} (0 when nothing is timed).
func (h *handlers) liveModerate(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID  string `json:"user_id"`
		Action  string `json:"action"`
		Minutes int    `json:"minutes"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	until, err := h.live.Moderate(r.Context(), p.UserID, id, user, strings.ToLower(strings.TrimSpace(req.Action)), req.Minutes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"until_ms": until})
}

// liveBanned: everyone blocked or kicked in this broadcast, newest first.
// Host and moderators only; the list is session memory and dies with the room.
func (h *handlers) liveBanned(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.live.SessionBans(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// liveLike: body {"n"} hearts tapped since the last call. Reply: {"likes": total}.
func (h *handlers) liveLike(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		N int `json:"n"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	total, err := h.live.Like(p.UserID, id, req.N)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"likes": total})
}

// liveChatReact: body {"line_id","emoji","remove"}.
func (h *handlers) liveChatReact(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		LineID string `json:"line_id"`
		Emoji  string `json:"emoji"`
		Remove bool   `json:"remove"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	line, _ := strconv.ParseInt(strings.TrimSpace(req.LineID), 10, 64)
	if err := h.live.ReactChat(r.Context(), p.UserID, id, line, req.Emoji, req.Remove); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}
