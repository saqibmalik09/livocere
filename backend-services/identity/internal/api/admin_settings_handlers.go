package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/broadcast"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

const maxFCMBody = 64 << 10 // service-account JSON is a few KiB

// brandingView is the dashboard's settings snapshot. Private keys are never
// returned — only whether FCM is configured. One builder, so the GET and the
// PUT response can never drift apart.
func (h *handlers) brandingView() map[string]any {
	return map[string]any{
		"app_name":                h.settings.AppName(),
		"web_url":                 h.publicWeb(),
		"favicon_key":             h.settings.FaviconKey(),
		"logo_key":                h.settings.LogoKey(),
		"tagline":                 h.settings.Tagline(),
		"default_avatar_key":      h.settings.DefaultAvatarKey(),
		"referral_code_length":    h.settings.ReferralCodeLength(),
		"max_accounts_per_device": h.settings.MaxAccountsPerDevice(),
		"username_change_days":    h.settings.UsernameChangeDays(),
		"gift_receiver_bps":       h.settings.Int(broadcast.KeyReceiverBps, 9_000),
		"gift_platform_user_id":   h.settings.String(broadcast.KeyPlatformUserID, ""),
		// Live join / game-win toast frames (same asset shape as lucky-win).
		"welcome_banner_key":     h.settings.String(settings.KeyWelcomeBannerKey, ""),
		"welcome_banner_active":  h.settings.Bool(settings.KeyWelcomeBannerActive, false),
		"game_win_banner_key":    h.settings.String(settings.KeyGameWinBannerKey, ""),
		"game_win_banner_active": h.settings.Bool(settings.KeyGameWinBannerActive, false),
		"game_win_show_image":    h.settings.Bool(settings.KeyGameWinShowImage, true),
		"game_win_show_name":     h.settings.Bool(settings.KeyGameWinShowName, true),
		"game_win_avatar_key":    h.settings.String(settings.KeyGameWinAvatarKey, ""),
		"game_win_game_key":      h.settings.String(settings.KeyGameWinGameKey, ""),
		// Normal-gift room strip (SVGA) and the three sprites it composites.
		"gift_send_banner_key":    h.settings.String(settings.KeyGiftSendBannerKey, ""),
		"gift_send_banner_active": h.settings.Bool(settings.KeyGiftSendBannerActive, false),
		"gift_send_gift_key":      h.settings.String(settings.KeyGiftSendGiftKey, ""),
		"gift_send_receiver_key":  h.settings.String(settings.KeyGiftSendReceiverKey, ""),
		"gift_send_sender_key":    h.settings.String(settings.KeyGiftSendSenderKey, ""),
		"lucky_win_sound_key":     h.settings.String(settings.KeyLuckyWinSoundKey, ""),
		"lucky_win_sound_active":  h.settings.Bool(settings.KeyLuckyWinSoundActive, false),
		"android_package_name":    h.settings.String(settings.KeyAndroidPackageName, ""),
		"android_sha256_certs":    h.androidSHA256Certs(),
		"android_sha1_certs":      h.androidSHA1Certs(),
		"android_assetlinks_path": "/.well-known/assetlinks.json",
		"app_link_scheme":         h.appLinkScheme(),
		// The debug build is a second app to Google: its own package and its own
		// signing key, so its own Android OAuth client.
		"android_debug_suffix":       h.settings.AndroidDebugSuffix(),
		"android_debug_package_name": h.androidDebugPackage(),
		"android_debug_sha1_certs":   h.androidDebugSHA1Certs(),
		// Google sign-in. The web client is what the apps present as their
		// audience; it is served on /v1/config, so rotating the Google project
		// never needs a client release.
		"google_enabled":                 h.settings.GoogleEnabled(),
		"google_web_client_id":           h.settings.GoogleWebClientID(),
		"google_android_client_id":       h.settings.GoogleAndroidClientID(),
		"google_android_debug_client_id": h.settings.GoogleAndroidDebugClientID(),
		"google_client_ids":              h.settings.GoogleClientIDs(),
		"fcm":                            push.DescribeFCMCredentials(h.settings.FCMCredentialsJSON()),
		"firebase_web":                   firebaseWebView(h.settings.FirebaseWebConfigJSON()),
	}
}

func (h *handlers) adminBrandingGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", h.brandingView())
}

type brandingPutReq struct {
	AppName *string `json:"app_name"`
	// WebURL is the public site shared links point at; "" falls back to
	// APP_WEB_URL.
	WebURL             *string `json:"web_url"`
	FaviconKey         *string `json:"favicon_key"`
	LogoKey            *string `json:"logo_key"`
	Tagline            *string `json:"tagline"`
	DefaultAvatarKey   *string `json:"default_avatar_key"`
	ReferralCodeLength *int    `json:"referral_code_length"`
	// MaxAccountsPerDevice caps how many different accounts may sign in from
	// one physical device (login + signup, enforced server-side).
	MaxAccountsPerDevice *int `json:"max_accounts_per_device"`
	// UsernameChangeDays is how many days a user waits between username
	// changes (enforced in the profile service, read live).
	UsernameChangeDays *int `json:"username_change_days"`
	// GiftReceiverBps is the receiver's share of a gift in basis points
	// (9000 = 90 %); the platform keeps the rest.
	GiftReceiverBps *int `json:"gift_receiver_bps"`
	// GiftPlatformUserID is the account the platform cut is booked to ("" =
	// first superadmin).
	GiftPlatformUserID *string `json:"gift_platform_user_id"`
	// AndroidPackageName is the applicationId of the APK that should open
	// https://{web}/join/... links (e.g. app.xani). Empty disables App Links.
	AndroidPackageName *string `json:"android_package_name"`
	// AndroidSHA256Certs are signing-cert fingerprints (colon-hex SHA-256).
	// Pass a JSON array, or a single string with one fingerprint per line.
	AndroidSHA256Certs any `json:"android_sha256_certs"`
	// AndroidSHA1Certs is the same list in SHA-1 form, which is what a Google
	// OAuth Android client takes. Same accepted shapes.
	AndroidSHA1Certs any `json:"android_sha1_certs"`
	// AndroidDebugSHA1Certs is the debug/sideload signing key's SHA-1.
	AndroidDebugSHA1Certs any `json:"android_debug_sha1_certs"`
	// AndroidDebugSuffix is what the debug build appends to the package name
	// (AGP applicationIdSuffix, e.g. ".debug").
	AndroidDebugSuffix *string `json:"android_debug_suffix"`
	// AppLinkScheme is the custom URL scheme the APK registers (e.g. xani).
	AppLinkScheme *string `json:"app_link_scheme"`
	// WelcomeBannerKey is the media key for the room-wide join toast frame.
	WelcomeBannerKey *string `json:"welcome_banner_key"`
	// WelcomeBannerActive shows the styled frame on joins when a key is set.
	WelcomeBannerActive *bool `json:"welcome_banner_active"`
	// GameWinBannerKey is the media key for the room-wide game-win toast frame.
	GameWinBannerKey *string `json:"game_win_banner_key"`
	// GameWinBannerActive shows the styled frame on game wins when a key is set.
	GameWinBannerActive *bool `json:"game_win_banner_active"`
	// GameWinShowImage puts the game listing/toast icon on the win strip.
	GameWinShowImage *bool `json:"game_win_show_image"`
	// GameWinShowName keeps "in {game}" on the win strip.
	GameWinShowName *bool `json:"game_win_show_name"`
	// GameWinAvatarKey / GameWinGameKey are sprite image keys inside an SVGA
	// win frame: where the app draws the winner's photo and the game's
	// picture. "" lets the app match the artwork's own naming.
	GameWinAvatarKey *string `json:"game_win_avatar_key"`
	GameWinGameKey   *string `json:"game_win_game_key"`
	// GiftSendBannerKey is the media key for the normal-gift room strip (an
	// SVGA the app composites three pictures into).
	GiftSendBannerKey *string `json:"gift_send_banner_key"`
	// GiftSendBannerActive plays that strip on normal gifts when a key is set.
	GiftSendBannerActive *bool `json:"gift_send_banner_active"`
	// Sprite image keys inside that frame: the gift's listing picture, the
	// receiver's photo and the sender's photo. "" lets the app match the
	// artwork's own naming.
	GiftSendGiftKey     *string `json:"gift_send_gift_key"`
	GiftSendReceiverKey *string `json:"gift_send_receiver_key"`
	GiftSendSenderKey   *string `json:"gift_send_sender_key"`
	// LuckyWinSoundKey is the media key for the lucky-win sound (MP3 etc.).
	LuckyWinSoundKey *string `json:"lucky_win_sound_key"`
	// LuckyWinSoundActive plays that sound on a lucky win when a key is set.
	LuckyWinSoundActive *bool `json:"lucky_win_sound_active"`
	// GoogleEnabled is the Google-login kill switch.
	GoogleEnabled *bool `json:"google_enabled"`
	// GoogleWebClientID is the OAuth web client from Google Cloud. Apps read it
	// from /v1/config and the server accepts it as a token audience, so one
	// paste switches the whole deployment to another Google project.
	GoogleWebClientID *string `json:"google_web_client_id"`
	// GoogleAndroidClientID is the Android OAuth client (package + SHA-1),
	// recorded so a half-finished Google setup is visible on the dashboard.
	GoogleAndroidClientID *string `json:"google_android_client_id"`
	// GoogleAndroidDebugClientID is the debug build's Android OAuth client.
	GoogleAndroidDebugClientID *string `json:"google_android_debug_client_id"`
}

// googleClientIDSuffix is the only shape Google issues. Checked so a truncated
// paste fails on save instead of as an unexplained sign-in error on a phone.
const googleClientIDSuffix = ".apps.googleusercontent.com"

func googleClientID(raw, field string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if len(id) > 200 || !strings.HasSuffix(id, googleClientIDSuffix) {
		return "", httpx.E(http.StatusUnprocessableEntity, "invalid_google_client_id",
			"The "+field+" must be the client ID Google Cloud shows, ending in "+googleClientIDSuffix+".")
	}
	return id, nil
}

// androidCerts reads the three shapes the dashboard may send a fingerprint list
// in: one string with a line per entry, a JSON array, or null to clear.
func androidCerts(v any, parse func(string) ([]string, error), code string) ([]string, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case string:
		return parse(t)
	case []any:
		var b strings.Builder
		for _, item := range t {
			if s, ok := item.(string); ok {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
		return parse(b.String())
	default:
		blob, _ := json.Marshal(v)
		var list []string
		if json.Unmarshal(blob, &list) != nil {
			return nil, httpx.E(http.StatusBadRequest, code,
				"Fingerprints must be a string or a string array.")
		}
		return parse(strings.Join(list, "\n"))
	}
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
	if req.LogoKey != nil {
		raw, _ := json.Marshal(strings.TrimSpace(*req.LogoKey))
		if err := h.store.UpsertSetting(r.Context(), settings.KeyLogoKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyLogoKey, raw)
	}
	if req.Tagline != nil {
		line := strings.TrimSpace(*req.Tagline)
		if len([]rune(line)) > 80 {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_tagline",
				"Tagline must be at most 80 characters."))
			return
		}
		raw, _ := json.Marshal(line)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyTagline, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyTagline, raw)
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
		if n < 4 || n > 12 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_length",
				"Referral codes must be between 4 and 12 digits."))
			return
		}
		raw, _ := json.Marshal(n)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyReferralCodeLength, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyReferralCodeLength, raw)
	}
	if req.MaxAccountsPerDevice != nil {
		n := *req.MaxAccountsPerDevice
		if n < 1 || n > 50 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_limit",
				"Accounts per device must be between 1 and 50."))
			return
		}
		raw, _ := json.Marshal(n)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyMaxAccountsPerDevice, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyMaxAccountsPerDevice, raw)
	}
	if req.UsernameChangeDays != nil {
		n := *req.UsernameChangeDays
		if n < 1 || n > 365 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_days",
				"Username change wait must be between 1 and 365 days."))
			return
		}
		raw, _ := json.Marshal(n)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyUsernameChangeDays, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyUsernameChangeDays, raw)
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
	if req.AndroidPackageName != nil {
		pkg := strings.TrimSpace(*req.AndroidPackageName)
		if pkg != "" && !androidPackageRe.MatchString(pkg) {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_package",
				"Android package name looks invalid (e.g. app.xani)."))
			return
		}
		raw, _ := json.Marshal(pkg)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAndroidPackageName, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAndroidPackageName, raw)
	}
	if req.AndroidSHA256Certs != nil {
		certs, err := androidCerts(req.AndroidSHA256Certs, parseAndroidCertsInput, "invalid_sha256")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(certs)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAndroidSHA256Certs, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAndroidSHA256Certs, raw)
	}
	if req.AndroidSHA1Certs != nil {
		certs, err := androidCerts(req.AndroidSHA1Certs, parseAndroidSHA1Input, "invalid_sha1")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(certs)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAndroidSHA1Certs, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAndroidSHA1Certs, raw)
	}
	if req.AndroidDebugSHA1Certs != nil {
		certs, err := androidCerts(req.AndroidDebugSHA1Certs, parseAndroidSHA1Input, "invalid_sha1")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(certs)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAndroidDebugSHA1Certs, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAndroidDebugSHA1Certs, raw)
	}
	if req.AndroidDebugSuffix != nil {
		suffix := strings.ToLower(strings.TrimSpace(*req.AndroidDebugSuffix))
		if suffix != "" && !androidSuffixRe.MatchString(suffix) {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_suffix",
				"Debug suffix must look like .debug — a dot, then lowercase letters, digits, dots or underscores."))
			return
		}
		raw, _ := json.Marshal(suffix)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAndroidDebugSuffix, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAndroidDebugSuffix, raw)
	}
	if req.GoogleEnabled != nil {
		raw, _ := json.Marshal(*req.GoogleEnabled)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGoogleEnabled, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGoogleEnabled, raw)
	}
	if req.GoogleWebClientID != nil {
		id, err := googleClientID(*req.GoogleWebClientID, "web client ID")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(id)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGoogleWebClientID, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGoogleWebClientID, raw)
	}
	if req.GoogleAndroidClientID != nil {
		id, err := googleClientID(*req.GoogleAndroidClientID, "Android client ID")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(id)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGoogleAndroidClientID, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGoogleAndroidClientID, raw)
	}
	if req.GoogleAndroidDebugClientID != nil {
		id, err := googleClientID(*req.GoogleAndroidDebugClientID, "debug Android client ID")
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		raw, _ := json.Marshal(id)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGoogleAndroidDebugClientID, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGoogleAndroidDebugClientID, raw)
	}
	if req.AppLinkScheme != nil {
		scheme := strings.ToLower(strings.TrimSpace(*req.AppLinkScheme))
		for _, r := range scheme {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '+' || r == '-' || r == '.') {
				httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_scheme",
					"App link scheme must be lowercase letters/digits (e.g. xani)."))
				return
			}
		}
		if len(scheme) > 32 {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_scheme",
				"App link scheme is too long (max 32)."))
			return
		}
		raw, _ := json.Marshal(scheme)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyAppLinkScheme, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyAppLinkScheme, raw)
	}
	if req.WelcomeBannerKey != nil {
		key := strings.TrimSpace(*req.WelcomeBannerKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyWelcomeBannerKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyWelcomeBannerKey, raw)
		// Clearing the image also turns Active off so a blank strip is not
		// left "on" with nothing to draw.
		if key == "" {
			off, _ := json.Marshal(false)
			if err := h.store.UpsertSetting(r.Context(), settings.KeyWelcomeBannerActive, off); err != nil {
				httpx.WriteError(w, err)
				return
			}
			h.settings.Put(settings.KeyWelcomeBannerActive, off)
		}
	}
	if req.WelcomeBannerActive != nil {
		raw, _ := json.Marshal(*req.WelcomeBannerActive)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyWelcomeBannerActive, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyWelcomeBannerActive, raw)
	}
	if req.GameWinBannerKey != nil {
		key := strings.TrimSpace(*req.GameWinBannerKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGameWinBannerKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGameWinBannerKey, raw)
		if key == "" {
			off, _ := json.Marshal(false)
			if err := h.store.UpsertSetting(r.Context(), settings.KeyGameWinBannerActive, off); err != nil {
				httpx.WriteError(w, err)
				return
			}
			h.settings.Put(settings.KeyGameWinBannerActive, off)
			// Sprite keys belong to the file that is going away.
			if err := h.clearGameWinSlots(r.Context()); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
	}
	if req.GameWinBannerActive != nil {
		raw, _ := json.Marshal(*req.GameWinBannerActive)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGameWinBannerActive, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGameWinBannerActive, raw)
	}
	if req.GameWinShowImage != nil {
		raw, _ := json.Marshal(*req.GameWinShowImage)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGameWinShowImage, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGameWinShowImage, raw)
	}
	if req.GameWinShowName != nil {
		raw, _ := json.Marshal(*req.GameWinShowName)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGameWinShowName, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGameWinShowName, raw)
	}
	if req.GameWinAvatarKey != nil {
		if err := h.putSpriteSlotKey(r.Context(), settings.KeyGameWinAvatarKey, *req.GameWinAvatarKey); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if req.GameWinGameKey != nil {
		if err := h.putSpriteSlotKey(r.Context(), settings.KeyGameWinGameKey, *req.GameWinGameKey); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if req.GiftSendBannerKey != nil {
		key := strings.TrimSpace(*req.GiftSendBannerKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGiftSendBannerKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGiftSendBannerKey, raw)
		if key == "" {
			off, _ := json.Marshal(false)
			if err := h.store.UpsertSetting(r.Context(), settings.KeyGiftSendBannerActive, off); err != nil {
				httpx.WriteError(w, err)
				return
			}
			h.settings.Put(settings.KeyGiftSendBannerActive, off)
			// Sprite keys belong to the file that is going away.
			if err := h.clearGiftSendSlots(r.Context()); err != nil {
				httpx.WriteError(w, err)
				return
			}
		}
	}
	if req.GiftSendBannerActive != nil {
		raw, _ := json.Marshal(*req.GiftSendBannerActive)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyGiftSendBannerActive, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyGiftSendBannerActive, raw)
	}
	for _, slot := range [...]struct {
		key   string
		value *string
	}{
		{settings.KeyGiftSendGiftKey, req.GiftSendGiftKey},
		{settings.KeyGiftSendReceiverKey, req.GiftSendReceiverKey},
		{settings.KeyGiftSendSenderKey, req.GiftSendSenderKey},
	} {
		if slot.value == nil {
			continue
		}
		if err := h.putSpriteSlotKey(r.Context(), slot.key, *slot.value); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if req.LuckyWinSoundKey != nil {
		key := strings.TrimSpace(*req.LuckyWinSoundKey)
		raw, _ := json.Marshal(key)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyLuckyWinSoundKey, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyLuckyWinSoundKey, raw)
		if key == "" {
			off, _ := json.Marshal(false)
			if err := h.store.UpsertSetting(r.Context(), settings.KeyLuckyWinSoundActive, off); err != nil {
				httpx.WriteError(w, err)
				return
			}
			h.settings.Put(settings.KeyLuckyWinSoundActive, off)
		}
	}
	if req.LuckyWinSoundActive != nil {
		raw, _ := json.Marshal(*req.LuckyWinSoundActive)
		if err := h.store.UpsertSetting(r.Context(), settings.KeyLuckyWinSoundActive, raw); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(settings.KeyLuckyWinSoundActive, raw)
	}
	httpx.WriteJSON(w, http.StatusOK, "Settings saved.", h.brandingView())
}

// maxSpriteKey bounds an SVGA image key. Real ones are short names or hashes;
// anything longer is not a key this file could contain.
const maxSpriteKey = 160

// putSpriteSlotKey stores one SVGA sprite key for an animated strip frame
// (game win, gift send). The value is only ever compared to the keys the app
// decodes out of the frame itself, so an unknown string costs nothing but is
// still bounded.
func (h *handlers) putSpriteSlotKey(ctx context.Context, settingKey, value string) error {
	key := strings.TrimSpace(value)
	if len(key) > maxSpriteKey {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_sprite_key",
			"That image key is too long to be an SVGA sprite key.")
	}
	raw, _ := json.Marshal(key)
	if err := h.store.UpsertSetting(ctx, settingKey, raw); err != nil {
		return err
	}
	h.settings.Put(settingKey, raw)
	return nil
}

// clearGameWinSlots forgets the sprite mapping when the frame it described is
// replaced or removed — keys from the old artwork mean nothing in a new file.
func (h *handlers) clearGameWinSlots(ctx context.Context) error {
	for _, k := range []string{settings.KeyGameWinAvatarKey, settings.KeyGameWinGameKey} {
		if err := h.putSpriteSlotKey(ctx, k, ""); err != nil {
			return err
		}
	}
	return nil
}

// clearGiftSendSlots does the same for the normal-gift strip's three slots.
func (h *handlers) clearGiftSendSlots(ctx context.Context) error {
	for _, k := range []string{
		settings.KeyGiftSendGiftKey,
		settings.KeyGiftSendReceiverKey,
		settings.KeyGiftSendSenderKey,
	} {
		if err := h.putSpriteSlotKey(ctx, k, ""); err != nil {
			return err
		}
	}
	return nil
}

// isSVGA reports an animated SVGA upload. The gift strip composites three
// pictures into named sprites, which only an animation has, so a still is
// refused at the door instead of being stored and silently never playing.
func isSVGA(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(mime)) {
	case "application/x-svga", "image/svga", "application/svga":
		return true
	}
	return false
}

// adminBrandUpload stores a favicon, app logo, default avatar, welcome toast,
// game-win toast frame or gift-send strip and returns its key.
// Query: kind=favicon|logo|avatar|welcome|gamewin|giftsend
func (h *handlers) adminBrandUpload(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.gifts == nil || h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is not available on this server."))
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind")))
	switch kind {
	case "favicon", "logo", "avatar", "welcome", "gamewin", "giftsend", "luckywin":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_kind",
			"kind must be favicon, logo, avatar, welcome, gamewin, giftsend or luckywin."))
		return
	}
	mime := r.Header.Get("Content-Type")
	ext := r.URL.Query().Get("ext")
	body := http.MaxBytesReader(w, r.Body, h.gifts.MaxBytes()+1024)
	defer body.Close()
	storeKind := kind
	if kind == "luckywin" {
		storeKind = "sound"
	}
	key, outMime, err := h.gifts.PutPrefixed(r.Context(), "br", h.ids(), storeKind, mime, ext, body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// The win frame is drawn by every phone in every live room: a still or an
	// SVGA, nothing else. The store already sniffed the real magic (zlib for
	// SVGA 2.0, PK for 1.x) and capped the size, so this is the last gate —
	// a file that got past the picker is dropped again, not left orphaned.
	if kind == "gamewin" && !media.VisualCatalog(outMime) {
		_ = h.gifts.DropPrefixed(r.Context(), "br", key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The game win frame must be a PNG, WebP, JPEG, GIF or SVGA file."))
		return
	}
	// The gift strip carries the two faces and the gift picture inside the
	// artwork: that needs named sprites, so only an animation will do.
	if kind == "giftsend" && !isSVGA(outMime) {
		_ = h.gifts.DropPrefixed(r.Context(), "br", key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The gift strip must be an SVGA animation."))
		return
	}
	if kind == "luckywin" && !strings.HasPrefix(outMime, "audio/") {
		_ = h.gifts.DropPrefixed(r.Context(), "br", key)
		httpx.WriteError(w, httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The lucky win sound must be an audio file (MP3, AAC, M4A, OGG, WAV)."))
		return
	}
	settingKey := settings.KeyFaviconKey
	switch kind {
	case "avatar":
		settingKey = settings.KeyDefaultAvatarKey
	case "logo":
		settingKey = settings.KeyLogoKey
	case "welcome":
		settingKey = settings.KeyWelcomeBannerKey
	case "gamewin":
		settingKey = settings.KeyGameWinBannerKey
	case "giftsend":
		settingKey = settings.KeyGiftSendBannerKey
	case "luckywin":
		settingKey = settings.KeyLuckyWinSoundKey
	}
	raw, _ := json.Marshal(key)
	if err := h.store.UpsertSetting(r.Context(), settingKey, raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settingKey, raw)
	// A fresh welcome / game-win / gift-strip upload turns Active on so the
	// new frame is used immediately — admins can still uncheck it afterward.
	if kind == "welcome" || kind == "gamewin" || kind == "giftsend" || kind == "luckywin" {
		on, _ := json.Marshal(true)
		activeKey := settings.KeyWelcomeBannerActive
		switch kind {
		case "gamewin":
			activeKey = settings.KeyGameWinBannerActive
		case "giftsend":
			activeKey = settings.KeyGiftSendBannerActive
		case "luckywin":
			activeKey = settings.KeyLuckyWinSoundActive
		}
		if err := h.store.UpsertSetting(r.Context(), activeKey, on); err != nil {
			httpx.WriteError(w, err)
			return
		}
		h.settings.Put(activeKey, on)
	}
	// A new frame has its own sprite names; the old mapping would point at
	// keys this file does not contain, so the app would fall back silently.
	if kind == "gamewin" {
		if err := h.clearGameWinSlots(r.Context()); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if kind == "giftsend" {
		if err := h.clearGiftSendSlots(r.Context()); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Uploaded.", map[string]any{
		"key": key, "mime": outMime, "kind": kind,
		"app_name":                h.settings.AppName(),
		"favicon_key":             h.settings.FaviconKey(),
		"logo_key":                h.settings.LogoKey(),
		"default_avatar_key":      h.settings.DefaultAvatarKey(),
		"welcome_banner_key":      h.settings.String(settings.KeyWelcomeBannerKey, ""),
		"welcome_banner_active":   h.settings.Bool(settings.KeyWelcomeBannerActive, false),
		"game_win_banner_key":     h.settings.String(settings.KeyGameWinBannerKey, ""),
		"game_win_banner_active":  h.settings.Bool(settings.KeyGameWinBannerActive, false),
		"game_win_avatar_key":     h.settings.String(settings.KeyGameWinAvatarKey, ""),
		"game_win_game_key":       h.settings.String(settings.KeyGameWinGameKey, ""),
		"gift_send_banner_key":    h.settings.String(settings.KeyGiftSendBannerKey, ""),
		"gift_send_banner_active": h.settings.Bool(settings.KeyGiftSendBannerActive, false),
		"gift_send_gift_key":      h.settings.String(settings.KeyGiftSendGiftKey, ""),
		"gift_send_receiver_key":  h.settings.String(settings.KeyGiftSendReceiverKey, ""),
		"gift_send_sender_key":    h.settings.String(settings.KeyGiftSendSenderKey, ""),
		"lucky_win_sound_key":     h.settings.String(settings.KeyLuckyWinSoundKey, ""),
		"lucky_win_sound_active":  h.settings.Bool(settings.KeyLuckyWinSoundActive, false),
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

// firebaseWebView is the admin/public shape for the web SDK config.
func firebaseWebView(raw []byte) map[string]any {
	out := map[string]any{"configured": false}
	if len(raw) == 0 {
		return out
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil || len(obj) == 0 {
		return out
	}
	out["configured"] = true
	out["config"] = obj
	out["project_id"] = push.ConfigString(obj, "projectId", "project_id")
	out["vapid"] = push.VAPIDFromConfig(obj) != ""
	out["android"] = push.ConfigString(obj, "androidAppId", "android_app_id") != ""
	return out
}

// normalizeFirebaseWeb accepts the Firebase console "Web app" config object.
func normalizeFirebaseWeb(raw []byte) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "{}" || trimmed == "null" {
		return nil, errFirebaseWebEmpty
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return nil, err
	}
	if len(obj) == 0 {
		return nil, errFirebaseWebEmpty
	}
	// Enough to prove this is a web config, not a service account.
	if _, hasType := obj["type"]; hasType {
		if t, _ := obj["type"].(string); t == "service_account" {
			return nil, errFirebaseWebWrong
		}
	}
	if err := push.ApplyVAPID(obj, push.VAPIDFromConfig(obj)); err != nil {
		return nil, err
	}
	if push.ConfigString(obj, "apiKey", "api_key") == "" ||
		push.ConfigString(obj, "projectId", "project_id") == "" ||
		push.ConfigString(obj, "appId", "app_id") == "" {
		return nil, errFirebaseWebEmpty
	}
	// Android FCM registers against the Android app, not the web one.
	if a := push.ConfigString(obj, "androidAppId", "android_app_id"); a != "" && !androidAppID.MatchString(a) {
		return nil, errFirebaseAndroidID
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

var (
	errFirebaseWebEmpty  = errString("empty firebase web config")
	errFirebaseWebWrong  = errString("service account is not web config")
	errFirebaseAndroidID = errString("androidAppId must look like 1:1234567890:android:abc123")
	androidAppID         = regexp.MustCompile(`^\d+:\d+:android:[0-9a-f]+$`)
)

type errString string

func (e errString) Error() string { return string(e) }

// adminFirebaseWebGet returns the stored web config (public by design).
func (h *handlers) adminFirebaseWebGet(w http.ResponseWriter, _ *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"firebase_web": firebaseWebView(h.settings.FirebaseWebConfigJSON()),
	})
}

// adminFirebaseWebPut stores the Firebase web app config JSON for clients.
func (h *handlers) adminFirebaseWebPut(w http.ResponseWriter, r *http.Request, _ principal) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFCMBody))
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusRequestEntityTooLarge, "body_too_large",
			"Web config JSON is too large."))
		return
	}
	normalized, err := normalizeFirebaseWeb(mergeFirebaseWeb(h.settings.FirebaseWebConfigJSON(), body))
	if err != nil {
		msg := "Paste the Firebase web app config JSON (apiKey, projectId, appId…)."
		if err == errFirebaseWebWrong {
			msg = "That looks like a service-account JSON. Paste the Web app config instead."
		} else if err == errFirebaseAndroidID {
			msg = "Android app ID must look like 1:1234567890:android:abc123 (Firebase → Project settings → Your apps → Android)."
		} else if strings.Contains(err.Error(), "web push") || strings.Contains(err.Error(), "VAPID") || strings.Contains(err.Error(), "P-256") {
			msg = "Web Push certificate is not a valid VAPID public key."
		}
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_web_config", msg))
		return
	}
	if err := h.store.UpsertSetting(r.Context(), settings.KeyFirebaseWebConfig, normalized); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settings.KeyFirebaseWebConfig, normalized)
	httpx.WriteJSON(w, http.StatusOK, "Firebase web config saved.", map[string]any{
		"firebase_web": firebaseWebView(normalized),
	})
}

// adminFirebaseWebDelete clears the public web config.
func (h *handlers) adminFirebaseWebDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	if err := h.store.ClearSetting(r.Context(), settings.KeyFirebaseWebConfig); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.settings.Put(settings.KeyFirebaseWebConfig, json.RawMessage("null"))
	httpx.WriteJSON(w, http.StatusOK, "Firebase web config cleared.", map[string]any{
		"firebase_web": firebaseWebView(nil),
	})
}

// mergeFirebaseWeb lets a vapid-only PUT keep the stored web SDK fields.
func mergeFirebaseWeb(stored, incoming []byte) []byte {
	incoming = []byte(strings.TrimSpace(string(incoming)))
	if len(incoming) == 0 {
		return incoming
	}
	var obj map[string]any
	if json.Unmarshal(incoming, &obj) != nil || len(obj) == 0 {
		return incoming
	}
	onlyVapid := true
	for k := range obj {
		if k != "vapidKey" && k != "vapid_key" {
			onlyVapid = false
			break
		}
	}
	if !onlyVapid {
		return incoming
	}
	var base map[string]any
	if json.Unmarshal(stored, &base) != nil || len(base) == 0 {
		return incoming
	}
	if v, ok := obj["vapidKey"]; ok {
		base["vapidKey"] = v
	}
	if v, ok := obj["vapid_key"]; ok {
		base["vapid_key"] = v
	}
	out, err := json.Marshal(base)
	if err != nil {
		return incoming
	}
	return out
}

// adminFirebaseTest checks the saved service account (FCM token) and web config
// (API key + Web Push certificate) against Google. It never sends a push.
func (h *handlers) adminFirebaseTest(w http.ResponseWriter, r *http.Request, _ principal) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	fcmRaw := h.settings.FCMCredentialsJSON()
	fcm := push.ProbeFCM(ctx, fcmRaw)
	webRaw := h.settings.FirebaseWebConfigJSON()
	web := push.WebProbe{Detail: "Web config is not configured."}
	if len(webRaw) > 0 {
		var obj map[string]any
		if json.Unmarshal(webRaw, &obj) == nil {
			web = push.ProbeWebConfig(ctx, obj)
		}
	}
	fcmOn := len(fcmRaw) > 0
	webOn := len(webRaw) > 0
	ok := (fcmOn || webOn) && (!fcmOn || fcm.OK) && (!webOn || web.OK)
	msg := "Connection check finished."
	if ok {
		msg = "Firebase connection looks good."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"ok":  ok,
		"fcm": fcm,
		"web": web,
	})
}
