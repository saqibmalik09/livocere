package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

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
		// #region agent log
		agentDebugLog("H5", "wave_handlers.go:waveSubmitFlow", "missing bearer", map[string]any{})
		// #endregion
		writeWave(w, http.StatusOK, false, "Missing or invalid token", nil)
		return
	}
	claims, err := h.svc.VerifyAccess(token)
	if err != nil {
		// #region agent log
		agentDebugLog("H5", "wave_handlers.go:waveSubmitFlow", "token verify failed", map[string]any{
			"err": err.Error(),
		})
		// #endregion
		writeWave(w, http.StatusOK, false, "Invalid token or user not found", nil)
		return
	}

	var req struct {
		BetAmount     int64  `json:"betAmount"`
		Type          int    `json:"type"`
		TransactionID string `json:"transactionId"`
		GameName      string `json:"gameName"`
		GameID        int64  `json:"gameId"`
		// Optional absolute toast/listing URL from Wave. Ignored unless http(s).
		GameImageURL string `json:"gameImageUrl"`
	}
	// Wave payloads may carry optional fields we do not model; decode loosely.
	rawBody, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	if err := dec.Decode(&req); err != nil {
		// #region agent log
		agentDebugLog("H1", "wave_handlers.go:waveSubmitFlow", "json decode failed", map[string]any{
			"err":  err.Error(),
			"body": string(rawBody),
		})
		// #endregion
		writeWave(w, http.StatusOK, false, "Invalid request body", nil)
		return
	}
	// #region agent log
	agentDebugLog("H1", "wave_handlers.go:waveSubmitFlow", "decoded submitFlow", map[string]any{
		"userId": claims.UserID, "type": req.Type, "betAmount": req.BetAmount,
		"txId": req.TransactionID, "gameName": req.GameName, "body": string(rawBody),
	})
	// #endregion

	before, _ := h.games.UserInfo(r.Context(), claims.UserID)
	player, err := h.games.SubmitFlow(
		r.Context(), claims.UserID, req.BetAmount, req.Type,
		req.TransactionID, req.GameName,
	)
	if err != nil {
		if games.Insufficient(err) {
			cur, _ := h.games.UserInfo(r.Context(), claims.UserID)
			// #region agent log
			agentDebugLog("H2", "wave_handlers.go:waveSubmitFlow", "insufficient funds", map[string]any{
				"userId": claims.UserID, "type": req.Type, "betAmount": req.BetAmount,
				"balanceBefore": before.Balance, "balanceNow": cur.Balance,
			})
			// #endregion
			writeWave(w, http.StatusOK, false, "Not enough balance.", cur)
			return
		}
		msg := "Could not update balance."
		code := ""
		var api *httpx.Error
		if errors.As(err, &api) && api.Message != "" {
			msg = api.Message
			code = api.Code
		}
		// #region agent log
		agentDebugLog("H2", "wave_handlers.go:waveSubmitFlow", "SubmitFlow error", map[string]any{
			"userId": claims.UserID, "type": req.Type, "betAmount": req.BetAmount,
			"txId": req.TransactionID, "code": code, "msg": msg, "err": err.Error(),
			"balanceBefore": before.Balance,
		})
		// #endregion
		writeWave(w, http.StatusOK, false, msg, nil)
		return
	}
	// #region agent log
	expected := req.BetAmount
	if req.Type == 1 {
		expected = -req.BetAmount
	} else if req.Type != 2 {
		expected = 0
	}
	agentDebugLog("H3", "wave_handlers.go:waveSubmitFlow", "SubmitFlow ok", map[string]any{
		"userId": claims.UserID, "type": req.Type, "betAmount": req.BetAmount,
		"txId": req.TransactionID, "balanceBefore": before.Balance,
		"balanceAfter": player.Balance, "delta": player.Balance - before.Balance,
		"expectedDelta": expected,
	})
	// #endregion
	// #region agent log
	if req.Type == 2 && player.Balance == before.Balance {
		agentDebugLog("H3", "wave_handlers.go:waveSubmitFlow", "credit applied but balance unchanged", map[string]any{
			"userId": claims.UserID, "betAmount": req.BetAmount, "txId": req.TransactionID,
			"balance": player.Balance,
		})
	}
	if req.Type == 2 && player.Balance-before.Balance != req.BetAmount && player.Balance != before.Balance {
		agentDebugLog("H4", "wave_handlers.go:waveSubmitFlow", "credit delta mismatch vs amount", map[string]any{
			"userId": claims.UserID, "betAmount": req.BetAmount,
			"delta": player.Balance - before.Balance, "balanceAfter": player.Balance,
		})
	}
	// #endregion
	// A credit (type 2) is a win: a strip on every live room's screen. Off
	// the money path — the credit is already applied and never waits on it.
	// games.win_strip_min lets the dashboard raise the bar for the announce.
	if req.Type == 2 && h.live != nil &&
		req.BetAmount >= int64(h.settings.Int("games.win_strip_min", 1)) {
		gameID := req.GameID
		if gameID <= 0 {
			gameID = gameIDFromWinTx(req.TransactionID)
		}
		gameLabel := strings.TrimSpace(req.GameName)
		if h.games != nil && h.games.Catalog != nil {
			if pretty := h.games.Catalog.LookupListingName(r.Context(), gameLabel, gameID); pretty != "" {
				gameLabel = pretty
			}
		}
		imageURL := absHTTPURL(req.GameImageURL)
		if imageURL == "" && h.games != nil && h.games.Catalog != nil {
			imageURL = h.games.Catalog.LookupListingImage(r.Context(), gameLabel, gameID)
		}
		if imageURL != "" && !strings.HasPrefix(imageURL, "http://") && !strings.HasPrefix(imageURL, "https://") && h.games != nil && h.games.MediaBase != "" {
			imageURL = strings.TrimRight(h.games.MediaBase, "/") + "/" + strings.TrimLeft(imageURL, "/")
		}
		go h.live.AnnounceGameWin(claims.UserID, req.BetAmount, gameLabel, imageURL)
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

// absHTTPURL keeps only a full http(s) URL. Relative keys and javascript:
// schemes never reach the live strip.
func absHTTPURL(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return s
	}
	return ""
}

// gameIDFromWinTx reads Wave's deterministic win id "win-{gameId}-{round}-…".
func gameIDFromWinTx(tx string) int64 {
	s := strings.TrimSpace(tx)
	if !strings.HasPrefix(s, "win-") {
		return 0
	}
	rest := strings.TrimPrefix(s, "win-")
	head, _, _ := strings.Cut(rest, "-")
	n, err := strconv.ParseInt(head, 10, 64)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}
