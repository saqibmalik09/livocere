package api

import (
	"encoding/json"
	"io"
	"net/http"

	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

const maxFCMBody = 64 << 10 // service-account JSON is a few KiB

// adminFCMGet returns whether FCM is configured — never the private key.
func (h *handlers) adminFCMGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	status := push.DescribeFCMCredentials(h.settings.FCMCredentialsJSON())
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"fcm": status})
}

// adminFCMPut stores the Firebase service-account JSON (or multi-account
// wrapper) in app_settings. The in-process cache updates immediately so the
// next call invite uses the new key without a restart.
func (h *handlers) adminFCMPut(w http.ResponseWriter, r *http.Request, _ principal) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFCMBody))
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "body_too_large",
			"Credentials JSON is too large."))
		return
	}
	normalized, err := push.NormalizeFCMCredentials(body)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_credentials",
			"FCM credentials JSON is not valid."))
		return
	}
	if err := h.store.UpsertSetting(r.Context(), settings.KeyFCMCredentials, normalized); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settings.KeyFCMCredentials, normalized)
	status := push.DescribeFCMCredentials(normalized)
	httpx.WriteJSON(w, http.StatusOK, "FCM credentials saved.", map[string]any{"fcm": status})
}

// adminFCMDelete clears stored credentials (push becomes a no-op until set again).
func (h *handlers) adminFCMDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	if err := h.store.ClearSetting(r.Context(), settings.KeyFCMCredentials); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settings.KeyFCMCredentials, json.RawMessage("null"))
	httpx.WriteJSON(w, http.StatusOK, "FCM credentials cleared.", map[string]any{
		"fcm": push.FCMStatus{Configured: false},
	})
}
