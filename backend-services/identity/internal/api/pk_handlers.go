package api

import (
	"net/http"
	"strconv"
	"strings"

	"xani.dev/pkg/httpx"
)

// livePkSearch: host searches live video hosts to invite.
func (h *handlers) livePkSearch(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.live.SearchPkHosts(p.UserID, id, q, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items})
}

// livePkInvite: body {"user_id","duration_sec"}.
func (h *handlers) livePkInvite(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		UserID      string `json:"user_id"`
		DurationSec int    `json:"duration_sec"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	inv, err := h.live.InvitePk(r.Context(), p.UserID, id, user, req.DurationSec)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Invite sent.", map[string]any{"invite": inv})
}

// livePkCancel: body {"invite_id"}.
func (h *handlers) livePkCancel(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		InviteID string `json:"invite_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	invite, _ := strconv.ParseInt(strings.TrimSpace(req.InviteID), 10, 64)
	h.live.CancelPkInvite(p.UserID, id, invite)
	httpx.WriteJSON(w, http.StatusOK, "Cancelled.", nil)
}

// livePkAccept: body {"invite_id"} — returns PkStart with cross-publish seat.
func (h *handlers) livePkAccept(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		InviteID string `json:"invite_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	invite, _ := strconv.ParseInt(strings.TrimSpace(req.InviteID), 10, 64)
	res, err := h.live.AcceptPk(r.Context(), p.UserID, invite)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "PK started.", res)
}

// livePkDecline: body {"invite_id"}.
func (h *handlers) livePkDecline(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		InviteID string `json:"invite_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	invite, _ := strconv.ParseInt(strings.TrimSpace(req.InviteID), 10, 64)
	if err := h.live.DeclinePk(p.UserID, invite); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Declined.", nil)
}

// livePkSeat: a subscribe-only seat in the opponent's SFU room, for anyone
// inside this room while the battle is on. Reply is a RoomJoin.
func (h *handlers) livePkSeat(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	seat, err := h.live.PkWatchSeat(p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", seat)
}

// livePkEnd: either host stops the fight early.
func (h *handlers) livePkEnd(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.live.EndPk(p.UserID, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "PK ended.", nil)
}

// livePkRematch: body {"duration_sec"} optional.
func (h *handlers) livePkRematch(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		DurationSec int `json:"duration_sec"`
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	if err := h.live.RematchPk(p.UserID, id, req.DurationSec); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}
