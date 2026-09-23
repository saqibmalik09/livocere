package api

import (
	"net/http"
	"strings"

	"xani.dev/pkg/httpx"
)

// pushToken registers (or replaces) this device's FCM token so a closed app
// can still ring. Body: {"token":"…","platform":"android"|"ios"}.
func (h *handlers) pushToken(w http.ResponseWriter, r *http.Request, p principal) {
	if h.store == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "push_unavailable", "Push is not available right now."))
		return
	}
	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" || len(token) > 4096 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_token", "A push token is required."))
		return
	}
	var platform int16
	switch strings.ToLower(strings.TrimSpace(req.Platform)) {
	case "android", "1":
		platform = 1
	case "ios", "2":
		platform = 2
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_platform", "Platform must be android or ios."))
		return
	}
	if err := h.store.UpsertPushToken(r.Context(), p.DeviceID, p.UserID, token, platform); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}
