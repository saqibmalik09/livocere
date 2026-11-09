package api

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/pkg/httpx"
)

// Console: live broadcasts. All reads come from the warm in-memory live set.

// adminLiveRooms: GET /v1/admin/live/rooms?kind=audio|video|pk&limit=
func (h *handlers) adminLiveRooms(w http.ResponseWriter, r *http.Request, _ principal) {
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	switch kind {
	case "", "audio", "video", "pk":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_kind", "kind must be audio, video or pk."))
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	httpx.WriteJSON(w, http.StatusOK, "OK", h.live.AdminRooms(kind, limit))
}

// adminLiveRoom: GET /v1/admin/live/rooms/{id}
func (h *handlers) adminLiveRoom(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	room, err := h.live.AdminRoom(id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", room)
}

// adminLivePeople: GET /v1/admin/live/rooms/{id}/people?cursor=&limit=
func (h *handlers) adminLivePeople(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	people, err := h.live.AdminPeople(r.Context(), id, cursor, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", people)
}

// adminLiveEnd: POST /v1/admin/live/rooms/{id}/end  body {"reason"} optional.
func (h *handlers) adminLiveEnd(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	sum, err := h.live.AdminEnd(id, strings.TrimSpace(req.Reason))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	slog.Info("admin: live ended", "room", id, "by", p.UserID, "reason", sum.Reason)
	httpx.WriteJSON(w, http.StatusOK, "Broadcast ended.", sum)
}

// adminLiveKeepOpen: POST /v1/admin/live/rooms/{id}/keep-open {"enabled"}
func (h *handlers) adminLiveKeepOpen(w http.ResponseWriter, r *http.Request, p principal) {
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
	if err := h.live.SetKeepOpen(r.Context(), p.UserID, id, req.Enabled, true); err != nil {
		httpx.WriteError(w, err)
		return
	}
	slog.Info("admin: live keep-open", "room", id, "by", p.UserID, "enabled", req.Enabled)
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"enabled": req.Enabled})
}

// adminLivePin: POST /v1/admin/live/rooms/{id}/pin {"pinned"}
func (h *handlers) adminLivePin(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Pinned bool `json:"pinned"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.live.SetPinned(id, req.Pinned); err != nil {
		httpx.WriteError(w, err)
		return
	}
	slog.Info("admin: live pin", "room", id, "by", p.UserID, "pinned", req.Pinned)
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"pinned": req.Pinned})
}
