package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"xani.dev/identity/internal/games"
	"xani.dev/pkg/httpx"
)

// writeWave speaks Wave's tenant contract (success/message/data), not the
// Xani envelope — Wave's servers parse this shape and ignore ours.
func writeWave(w http.ResponseWriter, status int, success bool, message string, data any) {
	if data == nil {
		data = map[string]any{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": success,
		"message": message,
		"data":    data,
	})
}

// waveUserInfo is GET /wave/game/userInfo — Bearer access token, coins as balance.
func (h *handlers) waveUserInfo(w http.ResponseWriter, r *http.Request) {
	token, ok := httpx.Bearer(r)
	if !ok {
		writeWave(w, http.StatusOK, false, "Missing or invalid token", nil)
		return
	}
	claims, err := h.svc.VerifyAccess(token)
	if err != nil {
		writeWave(w, http.StatusOK, false, "Invalid token or user not found", nil)
		return
	}
	player, err := h.games.UserInfo(r.Context(), claims.UserID)
	if err != nil {
		writeWave(w, http.StatusOK, false, "Invalid token or user not found", nil)
		return
	}
	writeWave(w, http.StatusOK, true, "User info fetched successfully", player)
}

// waveSubmitFlow is POST /wave/game/submitFlow — debit (1) or credit (2) coins.
func (h *handlers) waveSubmitFlow(w http.ResponseWriter, r *http.Request) {
	token, ok := httpx.Bearer(r)
	if !ok {
		writeWave(w, http.StatusOK, false, "Missing or invalid token", nil)
		return
	}
	claims, err := h.svc.VerifyAccess(token)
	if err != nil {
		writeWave(w, http.StatusOK, false, "Invalid token or user not found", nil)
		return
	}

	var req struct {
		BetAmount     int64  `json:"betAmount"`
		Type          int    `json:"type"`
		TransactionID string `json:"transactionId"`
		GameName      string `json:"gameName"`
	}
	// Wave payloads may carry optional fields we do not model; decode loosely.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(&req); err != nil {
		writeWave(w, http.StatusOK, false, "Invalid request body", nil)
		return
	}

	player, err := h.games.SubmitFlow(
		r.Context(), claims.UserID, req.BetAmount, req.Type,
		req.TransactionID, req.GameName,
	)
	if err != nil {
		if games.Insufficient(err) {
			cur, _ := h.games.UserInfo(r.Context(), claims.UserID)
			writeWave(w, http.StatusOK, false, "Not enough balance.", cur)
			return
		}
		msg := "Could not update balance."
		var api *httpx.Error
		if errors.As(err, &api) && api.Message != "" {
			msg = api.Message
		}
		writeWave(w, http.StatusOK, false, msg, nil)
		return
	}
	// A credit (type 2) is a win: a strip on every live room's screen. Off
	// the money path — the credit is already applied and never waits on it.
	// games.win_strip_min lets the dashboard raise the bar for the announce.
	if req.Type == 2 && h.live != nil &&
		req.BetAmount >= int64(h.settings.Int("games.win_strip_min", 1)) {
		go h.live.AnnounceGameWin(claims.UserID, req.BetAmount, req.GameName)
	}
	writeWave(w, http.StatusOK, true, "Balance updated.", player)
}

// gamesCatalog is GET /v1/games/catalog — full-mode listing for the Games tab.
func (h *handlers) gamesCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	cat, err := h.games.Catalog.FullMode(r.Context())
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadGateway, "games_catalog_unavailable",
			"Games are temporarily unavailable. Try again shortly."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"catalog": cat})
}
