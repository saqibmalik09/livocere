// Package api exposes the identity HTTP surface (versioned /v1).
// Handlers translate JSON ⇄ auth.Service; no business logic lives here.
package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const maxBody = 64 << 10 // 64 KiB — auth payloads are tiny

// New builds the router with rate limits on the abuse-prone routes.
func New(svc *auth.Service, cache *settings.Cache) http.Handler {
	mux := http.NewServeMux()
	h := &handlers{svc: svc, settings: cache}

	authLimit := httpx.NewRateLimiter(30, 10, 100_000)   // 30/min sustained per IP+route
	strictLimit := httpx.NewRateLimiter(60, 20, 100_000) // signup + google (burst covers retries)
	configLimit := httpx.NewRateLimiter(120, 30, 100_000)

	mux.Handle("POST /v1/auth/signup", httpx.LimitMiddleware(strictLimit, http.HandlerFunc(h.signupEmail)))
	mux.Handle("POST /v1/auth/google", httpx.LimitMiddleware(strictLimit, http.HandlerFunc(h.google)))
	mux.Handle("POST /v1/auth/login", httpx.LimitMiddleware(authLimit, http.HandlerFunc(h.login)))
	mux.Handle("POST /v1/auth/refresh", httpx.LimitMiddleware(authLimit, http.HandlerFunc(h.refresh)))
	mux.Handle("POST /v1/auth/logout", httpx.LimitMiddleware(authLimit, http.HandlerFunc(h.logout)))
	mux.Handle("POST /v1/auth/password/activate", httpx.LimitMiddleware(authLimit, http.HandlerFunc(h.activatePassword)))
	mux.Handle("GET /v1/config", httpx.LimitMiddleware(configLimit, http.HandlerFunc(h.config)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	return logMiddleware(rootOr(mux))
}

func rootOr(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{
				"service": "identity",
				"health":  "/healthz",
				"config":  "/v1/config",
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type handlers struct {
	svc      *auth.Service
	settings *settings.Cache
}

type deviceDTO struct {
	Key      string `json:"key"`
	Platform string `json:"platform"` // android | ios | web
	Model    string `json:"model"`
}

func (d deviceDTO) toInfo() auth.DeviceInfo {
	platform := store.PlatformUnknown
	switch strings.ToLower(d.Platform) {
	case "android":
		platform = store.PlatformAndroid
	case "ios":
		platform = store.PlatformIOS
	case "web":
		platform = store.PlatformWeb
	}
	return auth.DeviceInfo{Key: d.Key, Platform: platform, Model: d.Model}
}

func (h *handlers) signupEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName string    `json:"full_name"`
		Username string    `json:"username"`
		Email    string    `json:"email"`
		Password string    `json:"password"`
		Country  string    `json:"country"`
		Location string    `json:"location"`
		Device   deviceDTO `json:"device"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	session, err := h.svc.SignupEmail(r.Context(), auth.SignupEmailInput{
		FullName: req.FullName, Username: req.Username, Email: req.Email,
		Password: req.Password, Country: req.Country, Location: req.Location,
		Device: req.Device.toInfo(), IP: httpx.ClientIP(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, session)
}

func (h *handlers) google(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDToken string    `json:"id_token"`
		Country string    `json:"country"`
		Device  deviceDTO `json:"device"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	session, err := h.svc.Google(r.Context(), auth.GoogleInput{
		IDToken: req.IDToken, Country: req.Country,
		Device: req.Device.toInfo(), IP: httpx.ClientIP(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if session.Created {
		status = http.StatusCreated
	}
	httpx.WriteJSON(w, status, session)
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string    `json:"identifier"` // email OR username OR phone
		Password   string    `json:"password"`
		Device     deviceDTO `json:"device"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	session, err := h.svc.Login(r.Context(), auth.LoginInput{
		Identifier: req.Identifier, Password: req.Password,
		Device: req.Device.toInfo(), IP: httpx.ClientIP(r),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *handlers) refresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	session, err := h.svc.Refresh(r.Context(), req.RefreshToken, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken, httpx.ClientIP(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handlers) activatePassword(w http.ResponseWriter, r *http.Request) {
	claims, err := bearerClaims(h, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.ActivatePassword(r.Context(), claims.UserID, req.NewPassword, req.ConfirmPassword, httpx.ClientIP(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"password_login_active": true})
}

// config is the public bootstrap: app name and enabled features. The app
// name changes from the dashboard (app_settings), never a client release.
func (h *handlers) config(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"app_name":       h.settings.AppName(),
		"signup_enabled": h.settings.SignupEnabled(),
		"google_enabled": h.settings.GoogleEnabled() && len(h.settings.GoogleClientIDs()) > 0,
	})
}

func bearerClaims(h *handlers, r *http.Request) (claims struct {
	UserID   int64
	DeviceID int64
}, err error) {
	header := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return claims, httpx.E(http.StatusUnauthorized, "unauthorized", "Sign in required.")
	}
	verified, err := h.svc.VerifyAccess(token)
	if err != nil {
		return claims, err
	}
	claims.UserID = verified.UserID
	claims.DeviceID = verified.DeviceID
	return claims, nil
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		slog.Info("http",
			"method", r.Method,
			"path", r.URL.Path,
			"ms", time.Since(start).Milliseconds(),
		)
	})
}
