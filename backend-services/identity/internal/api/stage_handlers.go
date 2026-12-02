package api

import (
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/pkg/httpx"
)

// The stage of a live room: co-hosts (video) and seats (audio). Every
// change lands on the room stream as one live_stage snapshot; these
// endpoints are the taps that cause it.

// liveStage: GET the stage as it is now (resync after a dropped stream).
func (h *handlers) liveStage(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.live.Stage(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"stage": v})
}

// liveStageSettings: host policy. Body: {"seats": n, "requests": bool,
// "guest_cam": bool} — any may be omitted.
func (h *handlers) liveStageSettings(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Seats    *int  `json:"seats"`
		Requests *bool `json:"requests"`
		GuestCam *bool `json:"guest_cam"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.live.SetStage(r.Context(), p.UserID, id, broadcast.StageInput{Seats: req.Seats, Requests: req.Requests, GuestCam: req.GuestCam})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"stage": v})
}

// liveStageLock: host or moderator holds seats. Body: {"seat": n,
// "locked": bool} for one seat, or {"all": true, "locked": bool} for the row.
func (h *handlers) liveStageLock(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Seat   int  `json:"seat"`
		Locked bool `json:"locked"`
		All    bool `json:"all"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.live.SetSeatLock(r.Context(), p.UserID, id, req.Seat, req.Locked, req.All)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", map[string]any{"stage": v})
}

// liveStageRequest: a viewer asks to co-host. Body: {"cancel": bool}.
func (h *handlers) liveStageRequest(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Cancel bool `json:"cancel"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Cancel {
		h.live.CancelStageRequest(p.UserID, id)
		httpx.WriteJSON(w, http.StatusOK, "Request withdrawn.", nil)
		return
	}
	if err := h.live.RequestStage(r.Context(), p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Request sent.", nil)
}

// liveStageRequests: the host's queue.
func (h *handlers) liveStageRequests(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, err := h.live.StageRequests(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// liveStageDecide: host accepts, declines or drops. Body: {"user_id","op"}
// with op accept | reject | drop.
func (h *handlers) liveStageDecide(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID string `json:"user_id"`
		Op     string `json:"op"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	switch strings.ToLower(strings.TrimSpace(req.Op)) {
	case "accept":
		err = h.live.AcceptStage(r.Context(), p.UserID, id, user)
	case "reject":
		err = h.live.RejectStage(p.UserID, id, user)
	case "drop":
		err = h.live.DropStage(p.UserID, id, user)
	default:
		err = httpx.E(http.StatusBadRequest, "invalid_op", "op must be accept, reject or drop.")
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Done.", nil)
}

// liveStageTake: sit on an audio seat. Body: {"seat": n} (0 = first free).
// The reply carries the publishing door.
func (h *handlers) liveStageTake(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Seat int `json:"seat"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// A seat is a live microphone; a moderator mic deny keeps them a listener.
	if !micAllowed(p) {
		httpx.WriteError(w, micDisabledError())
		return
	}
	res, err := h.live.TakeSeat(r.Context(), p.UserID, id, req.Seat)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Seated.", res)
}

// liveStageLeave: step down, keep watching. The reply is a viewer seat.
func (h *handlers) liveStageLeave(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	sfu, err := h.live.LeaveStage(p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Left the stage.", map[string]any{"sfu": sfu})
}

// liveStageMute: my mic state for my seat box. Body: {"muted": bool}.
func (h *handlers) liveStageMute(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Muted bool `json:"muted"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Unmuting re-opens the microphone; muting is always allowed.
	if !req.Muted && !micAllowed(p) {
		httpx.WriteError(w, micDisabledError())
		return
	}
	if err := h.live.SetStageMuted(p.UserID, id, req.Muted); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// liveStageCam: my own camera state for my tile. Body: {"on": bool}.
// Hosts use this so video live-time can freeze while the camera is off;
// co-hosts use it for their seat box. The host's guest-cam rule is the door
// for co-hosts, not a switch the host flips for them.
func (h *handlers) liveStageCam(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.live.SetStageCam(p.UserID, id, req.On); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}
