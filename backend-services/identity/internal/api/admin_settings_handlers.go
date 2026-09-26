package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

const maxFCMBody = 64 << 10 // service-account JSON is a few KiB

// adminBrandingGet returns dashboard-editable product branding + FCM status.
// Private keys are never returned — only whether FCM is configured.
func (h *handlers) adminBrandingGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"app_name":            h.settings.AppName(),
		"web_url":             h.publicWeb(),
		"favicon_key":         h.settings.FaviconKey(),
		"default_avatar_key":  h.settings.DefaultAvatarKey(),
		"referral_code_length":  h.settings.ReferralCodeLength(),
		"gift_receiver_bps":     h.settings.Int(broadcast.KeyReceiverBps, 9_000),
		"gift_platform_user_id": h.settings.String(broadcast.KeyPlatformUserID, ""),
		"fcm":                   push.DescribeFCMCredentials(h.settings.FCMCredentialsJSON()),
	})
}

type brandingPutReq struct {
	AppName *string `json:"app_name"`
	// WebURL is the public site shared links point at; "" falls back to
	// APP_WEB_URL.
	WebURL             *string `json:"web_url"`
	FaviconKey         *string `json:"favicon_key"`
	DefaultAvatarKey   *string `json:"default_avatar_key"`
	ReferralCodeLength *int    `json:"referral_code_length"`
	// GiftReceiverBps is the receiver's share of a gift in basis points
	// (9000 = 90 %); the platform keeps the rest.
	GiftReceiverBps *int `json:"gift_receiver_bps"`
	// GiftPlatformUserID is the account the platform cut is booked to ("" =
	// first superadmin).
	GiftPlatformUserID *string `json:"gift_platform_user_id"`
}

// adminBrandingPut updates branding fields (partial). Cleared image keys use "".
func (h *handlers) adminBrandingPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req brandingPutReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.AppName != nil {
		name := strings.TrimSpace(*req.AppName)
		if name == "" || len(name) > 64 {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_app_name",
				"App name must be 1–64 characters."))
			return
		}
		raw, _ := json.Marshal(name)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAppName, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAppName, raw)
	}
	if req.WebURL != nil {
		url := strings.TrimRight(strings.TrimSpace(*req.WebURL), "/")
		if url != "" && !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_web_url",
				"Web URL must start with https:// (or http:// for a local server)."))
			return
		}
		raw, _ := json.Marshal(url)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAppWebURL, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAppWebURL, raw)
	}
	if req.FaviconKey != nil {
		key := strings.TrimSpace(*req.FaviconKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyFaviconKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyFaviconKey, raw)
	}
	if req.DefaultAvatarKey != nil {
		key := strings.TrimSpace(*req.DefaultAvatarKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyDefaultAvatarKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyDefaultAvatarKey, raw)
	}
	if req.ReferralCodeLength != nil {
		n := *req.ReferralCodeLength
		if n < 3 || n > 12 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_length",
				"Referral code length must be between 3 and 12."))
			return
		}
		raw, _ := json.Marshal(n)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyReferralCodeLength, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyReferralCodeLength, raw)
	}
	if req.GiftReceiverBps != nil {
		n := *req.GiftReceiverBps
		if n < 0 || n > 10_000 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_split",
				"Receiver share must be between 0 and 10000 basis points."))
			return
		}
		raw, _ := json.Marshal(n)
		if err := h.store.UpsertSetting(r.Context(), broadcast.KeyReceiverBps, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(broadcast.KeyReceiverBps, raw)
	}
	if req.GiftPlatformUserID != nil {
		id := strings.TrimSpace(*req.GiftPlatformUserID)
		if id != "" {
			if _, err := strconv.ParseInt(id, 10, 64); err != nil {
				httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_user",
					"Platform account must be a user id."))
				return
			}
		}
		raw, _ := json.Marshal(id)
		if err := h.store.UpsertSetting(r.Context(), broadcast.KeyPlatformUserID, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(broadcast.KeyPlatformUserID, raw)
	}
	httpx.WriteJSON(w, http.StatusOK, "Settings saved.", map[string]any{
		"app_name":              h.settings.AppName(),
		"web_url":               h.publicWeb(),
		"favicon_key":           h.settings.FaviconKey(),
		"default_avatar_key":    h.settings.DefaultAvatarKey(),
		"referral_code_length":  h.settings.ReferralCodeLength(),
		"gift_receiver_bps":     h.settings.Int(broadcast.KeyReceiverBps, 9_000),
		"gift_platform_user_id": h.settings.String(broadcast.KeyPlatformUserID, ""),
		"fcm":                   push.DescribeFCMCredentials(h.settings.FCMCredentialsJSON()),
	})
}

// adminBrandUpload stores a favicon or default avatar image and returns its key.
// Query: kind=favicon|avatar
func (h *handlers) adminBrandUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	switch kind {
	case "favicon", "avatar":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_kind",
			"kind must be favicon or avatar."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), "br", h.ids(), kind, mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	settingKey := settings.KeyFaviconKey
	if kind == "avatar" {
		settingKey = settings.KeyDefaultAvatarKey
	}
	raw, _ := json.Marshal(key)
	if err := h.store.UpsertSetting(r.Context(), settingKey, raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settingKey, raw)
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime, "kind": kind,
		"app_name":            h.settings.AppName(),
		"favicon_key":         h.settings.FaviconKey(),
		"default_avatar_key":  h.settings.DefaultAvatarKey(),
	})
}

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
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_credentials",
			"Paste a Firebase service-account JSON object (not empty {})."))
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
