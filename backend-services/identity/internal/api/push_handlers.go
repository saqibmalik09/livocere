package api

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// pushToken registers (or replaces) this device's FCM token.
// Body: {"token":"…","platform":"android"|"ios","app_version":"1.4.0"}.
func (h *handlers) pushToken(w http.ResponseWriter, r *http.Request, p principal) {
	if h.store == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "push_unavailable", "Push is not available right now."))
		return
	}
	var req struct {
		Token      string `json:"token"`
		Platform   string `json:"platform"`
		AppVersion string `json:"app_version"`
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
	if p.DeviceID == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "no_device",
			"This session has no device. Sign out and sign in again so the app can register push."))
		return
	}
	var platform int16
	switch strings.ToLower(strings.TrimSpace(req.Platform)) {
	case "ios", "2":
		platform = 2
	case "web", "3":
		platform = 3
	default:
		platform = 1
	}
	version := strings.TrimSpace(req.AppVersion)
	if len(version) > 32 {
		version = version[:32]
	}
	if err := h.store.UpsertPushToken(r.Context(), p.DeviceID, p.UserID, token, platform, version); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// pushTokenDelete unregisters this device (sign-out, or the user turned
// notifications off at the OS and the app wants the server to stop trying).
func (h *handlers) pushTokenDelete(w http.ResponseWriter, r *http.Request, p principal) {
	if h.store == nil || p.DeviceID == 0 {
		httpx.WriteJSON(w, http.StatusOK, "OK", nil)
		return
	}
	if err := h.store.ClearDevicePushToken(r.Context(), p.DeviceID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", nil)
}

// notificationPrefs answers the settings screen: every user-controllable
// category with its label and whether it is on.
func (h *handlers) notificationPrefs(w http.ResponseWriter, r *http.Request, p principal) {
	muted, err := h.store.NotificationMuted(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", prefsBody(muted))
}

// notificationPrefsSet applies a partial update: {"prefs":{"messages":false}}.
func (h *handlers) notificationPrefsSet(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Prefs map[string]bool `json:"prefs"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(req.Prefs) == 0 || len(req.Prefs) > 32 {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_prefs", "Nothing to change."))
		return
	}
	muted, err := h.store.NotificationMuted(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next, ok := push.ApplyPrefs(muted, req.Prefs)
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_prefs", "That notification type is not recognised."))
		return
	}
	if next != muted {
		if err := h.store.SetNotificationMuted(r.Context(), p.UserID, next); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", prefsBody(next))
}

func prefsBody(muted int64) map[string]any {
	on := push.Prefs(muted)
	items := make([]map[string]any, 0, len(on))
	for _, s := range push.Specs() {
		if !s.Toggle {
			continue
		}
		items = append(items, map[string]any{"category": s.Category, "label": s.Label, "enabled": on[s.Category]})
	}
	return map[string]any{"items": items}
}

// adminPushTypes lists the registry for the console (read-only: types are code).
func (h *handlers) adminPushTypes(w http.ResponseWriter, r *http.Request, p principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": push.Specs()})
}

var pushStatsCache struct {
	sync.Mutex
	at   time.Time
	rows []store.PushStatRow
}

// adminPushStats buckets the last 24 h of deliveries by category, state and
// reason. Cached briefly so a console left open cannot hammer the table.
func (h *handlers) adminPushStats(w http.ResponseWriter, r *http.Request, p principal) {
	pushStatsCache.Lock()
	defer pushStatsCache.Unlock()
	if time.Since(pushStatsCache.at) > 30*time.Second {
		rows, err := h.store.PushStats(r.Context(), time.Now().Add(-24*time.Hour))
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		pushStatsCache.rows, pushStatsCache.at = rows, time.Now()
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"window_hours": 24,
		"items":        pushStatsCache.rows,
		"states":       map[int16]string{store.PushPending: "pending", store.PushSent: "sent", store.PushSkipped: "skipped", store.PushFailed: "failed"},
	})
}
