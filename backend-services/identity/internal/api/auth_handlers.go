package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

// publicWeb is the site shared links point at: APP_WEB_URL, overridable from
// the dashboard (app.web_url) so a domain move needs no redeploy.
func (h *handlers) publicWeb() string {
	return strings.TrimRight(h.settings.String(settings.KeyAppWebURL, h.webBase), "/")
}

// googleWebClientID is the audience apps request a Google token for. The
// dashboard value wins; a deployment that only ever set GOOGLE_CLIENT_IDS in
// env keeps working off its first entry.
func (h *handlers) googleWebClientID() string {
	if id := h.settings.GoogleWebClientID(); id != "" {
		return id
	}
	if ids := h.settings.GoogleClientIDs(); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

// appLinkScheme is the custom URL scheme the mobile app registers. Dashboard
// override first; otherwise a slug from the product name (never a baked domain).
func (h *handlers) appLinkScheme() string {
	if s := strings.ToLower(strings.TrimSpace(h.settings.String(settings.KeyAppLinkScheme, ""))); s != "" {
		return s
	}
	name := strings.ToLower(h.settings.AppName())
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "app"
	}
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

// config is the public bootstrap. The app name comes from app_settings, so
// rebranding is a dashboard UPDATE and never a client release.
func (h *handlers) config(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"app_name":           h.settings.AppName(),
		"favicon_key":        h.settings.FaviconKey(),
		"logo_key":           h.settings.LogoKey(),
		"tagline":            h.settings.Tagline(),
		"default_avatar_key": h.settings.DefaultAvatarKey(),
		"signup_enabled":     h.settings.SignupEnabled(),
		"google_enabled":     h.settings.GoogleEnabled() && len(h.settings.GoogleClientIDs()) > 0,
		// The OAuth web client the app asks Google for a token for. Public by
		// design (it ships in every Google client), and read at runtime so
		// moving to another Google project never needs an app release.
		"google_web_client_id": h.googleWebClientID(),
		// Ceil so a 10m test TTL does not report 0 hours.
		"session_hours":   int((auth.RefreshTTL + time.Hour - 1) / time.Hour),
		"session_seconds": int(auth.RefreshTTL.Seconds()),
		// false = absolute deadline from login (needed for 10m expiry tests).
		"session_slide":           auth.RefreshSlide(),
		"code_resend_seconds":     h.settings.Int("auth.code_resend_seconds", 60),
		"max_accounts_per_device": h.settings.MaxAccountsPerDevice(),
		// How long a handle is held after a change. Signup and edit-profile both
		// state the window before the user picks, so it has to come from the
		// same setting the server enforces, not a number typed into a screen.
		"username_change_days": h.settings.UsernameChangeDays(),
		// The privacy policy states the deletion window; it reads the one the
		// server enforces so the page can never promise a different number.
		"account_deletion_grace_hours": int(auth.DeletionGrace / time.Hour),
		// The public site a shared link points at. Apps build profile and post
		// links from it, so the brand's domain is never compiled into a client.
		"web_base_url": h.publicWeb(),
		// Android open-in-app: custom scheme + package from branding (dashboard).
		// Share links use web_base_url; landings open the app via scheme://…
		"android_package_name": h.settings.String(settings.KeyAndroidPackageName, ""),
		"app_link_scheme":      h.appLinkScheme(),
		// Media: rows and events carry relative keys; the app prefixes this.
		// Limits are here so the app rejects an oversize file before uploading.
		"media_base_url":          h.mediaBase,
		"media_max_video_seconds": h.media.Limits().MaxVideoSeconds,
		"media_max_video_mb":      h.media.Limits().MaxVideoBytes >> 20,
		"media_max_image_mb":      h.media.Limits().MaxImageBytes >> 20,
		"media_max_caption":       h.media.Limits().MaxCaption,
		// Profile pictures are their own upload with their own (much smaller)
		// ceiling; the app downscales to fit rather than discovering this on a 413.
		"avatar_max_mb": media.DefaultAvatarBytes >> 20,
		"avatar_edge":   media.AvatarEdge,
		// The share of a clip that has to be watched before it counts as a view.
		// A server value keeps every platform counting the same thing.
		"view_threshold_pct": media.ViewThresholdPct,
		// Chat: message length and attachment ceilings, so the composer stops
		// the user at the limit instead of the server refusing after upload.
		"chat_max_body":     h.chat.Limits().MaxBody,
		"chat_max_media_mb": h.chat.Limits().MaxMediaBytes >> 20,
		"chat_max_image_mb": h.chat.Limits().MaxImageBytes >> 20,
		"games_enabled":     h.games != nil && h.games.Catalog != nil,
		// Public Firebase web SDK config (null when unset). Apps use this to
		// init Analytics / Auth / Messaging without a hard-coded google-services.
		"firebase_web": firebasePublicConfig(h.settings.FirebaseWebConfigJSON()),
		// Roles that may leave a live they created without closing it.
		// Empty = nobody. The app intersects this with the signed-in account.
		"keep_open_role_ids": keepOpenRoleIDs(h.settings.String(broadcast.KeyKeepOpenRoleIDs, "")),
	})
}

func keepOpenRoleIDs(s string) []int {
	out := make([]int, 0, 8)
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n <= 0 {
			continue
		}
		out = append(out, n)
	}
	return out
}

func firebasePublicConfig(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
		return nil
	}
	return obj
}

func (h *handlers) signupEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName string    `json:"full_name"`
		Username string    `json:"username"`
		Email    string    `json:"email"`
		Password string    `json:"password"`
		Country  string    `json:"country"` // "PK" | "586" | "92" | "Pakistan"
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
	httpx.WriteJSON(w, http.StatusCreated, "Welcome to "+h.settings.AppName()+".", session)
}

// google is one endpoint for both signup and login: the client cannot know
// which it is, and asking it to guess produces the classic "account already
// exists, please log in instead" dead end.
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
	if session.Created {
		httpx.WriteJSON(w, http.StatusCreated, "Welcome to "+h.settings.AppName()+".", session)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Signed in.", session)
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
	httpx.WriteJSON(w, http.StatusOK, "Signed in.", session)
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
	httpx.WriteJSON(w, http.StatusOK, "Session refreshed.", session)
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
	httpx.WriteJSON(w, http.StatusOK, "Signed out.", map[string]bool{"signed_out": true})
}

// me re-syncs identity and authority on cold start, so a role an admin granted
// while the app was closed takes effect without signing out.
func (h *handlers) me(w http.ResponseWriter, r *http.Request, p principal) {
	access, err := h.svc.Me(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", access)
}

func (h *handlers) activatePassword(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.ActivatePassword(r.Context(), p.UserID, req.NewPassword, req.ConfirmPassword, httpx.ClientIP(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Password login is active. You can now sign in with your email or username.",
		map[string]bool{"password_login_active": true})
}

func (h *handlers) changePassword(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.ChangePassword(r.Context(), p.UserID, p.DeviceID,
		req.CurrentPassword, req.NewPassword, req.ConfirmPassword, httpx.ClientIP(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Password updated.",
		map[string]bool{"password_updated": true})
}

// requestAccountDeletion starts the soft delete. The account stays recoverable
// for the grace window; every session is revoked so the app signs out.
func (h *handlers) requestAccountDeletion(w http.ResponseWriter, r *http.Request, p principal) {
	view, err := h.svc.RequestAccountDeletion(r.Context(), p.UserID, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK,
		"Your account will be deleted in 24 hours. Sign in again before then to keep it.", view)
}

func (h *handlers) completeSocialProfile(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		FullName        string `json:"full_name"`
		Username        string `json:"username"`
		Birthday        string `json:"birthday"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	user, err := h.svc.CompleteSocialProfile(r.Context(), p.UserID, auth.CompleteSocialInput{
		FullName:        req.FullName,
		Username:        req.Username,
		Birthday:        req.Birthday,
		NewPassword:     req.NewPassword,
		ConfirmPassword: req.ConfirmPassword,
	}, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Profile ready. You can also sign in with your username and password.",
		map[string]any{"user": user})
}

// ─── recovery ────────────────────────────────────────────────────────────────

// findAccount answers "which account is this?" with a masked hint. It never
// reveals whether an account exists, so it cannot be used to enumerate users.
func (h *handlers) findAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	result, err := h.svc.FindAccount(r.Context(), req.Identifier, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	message := "If an account matches, we can send a code to it."
	if result.Found && result.Channel == "social" {
		message = "This account signs in with Google."
	}
	httpx.WriteJSON(w, http.StatusOK, message, result)
}

func (h *handlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier string `json:"identifier"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	issued, err := h.svc.RequestPasswordReset(r.Context(), req.Identifier, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK,
		"If that account exists, we sent it a reset code. Check your inbox and spam folder.", issued)
}

func (h *handlers) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Identifier      string `json:"identifier"`
		Code            string `json:"code"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	err := h.svc.ResetPassword(r.Context(), req.Identifier, req.Code,
		req.NewPassword, req.ConfirmPassword, httpx.ClientIP(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Password updated. Sign in with your new password.",
		map[string]bool{"password_reset": true})
}

func (h *handlers) verifyEmail(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), p.UserID, req.Code, httpx.ClientIP(r)); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Email verified.", map[string]bool{"email_verified": true})
}

func (h *handlers) resendEmailCode(w http.ResponseWriter, r *http.Request, p principal) {
	issued, err := h.svc.RequestEmailVerification(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "We sent a new code.", issued)
}
