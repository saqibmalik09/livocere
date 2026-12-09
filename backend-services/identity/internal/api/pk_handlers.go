package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/broadcast"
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

// livePkRematch: kept for older clients; a match is one round and does not restart.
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

// livePkRandom: host asks the server to pair them with a random opponent for
// a fixed-duration PK (5 min by default). Returns the inviter's PkStart —
// the host whose room is `left` in the resulting PkView.
//
// Unlike /pk/invite, there is no body: duration, pool and timeout come from
// the dashboard (pk.random.*). The pk-rank engine is the only reader of those
// knobs, so this handler asks it when wired, and falls back to defaults
// otherwise.
func (h *handlers) livePkRandom(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	deps := broadcast.PkRandomDeps{
		DurationSec:     300,
		PoolSize:        20,
		CandidateTTLSec: 3,
		PairTimeout:     60 * time.Second,
	}
	if h.pkrank != nil {
		deps.DurationSec = h.pkrank.RandomDurationSec()
		deps.PoolSize = h.pkrank.RandomPoolSize()
		deps.CandidateTTLSec = h.pkrank.RandomCandidateTTLSec()
		deps.PairTimeout = time.Duration(h.pkrank.RandomPairTimeoutSec()) * time.Second
	}
	res, err := h.live.PairRandomPk(r.Context(), p.UserID, id, deps)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Random PK matched.", res)
}

// livePkRandomCancel: the caller changed their mind; expire any pending
// random invites they own so a candidate's "Accept" no longer binds them.
func (h *handlers) livePkRandomCancel(w http.ResponseWriter, r *http.Request, p principal) {
	h.live.CancelRandomPk(p.UserID)
	httpx.WriteJSON(w, http.StatusOK, "Cancelled.", nil)
}
