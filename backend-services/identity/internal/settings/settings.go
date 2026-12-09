// Package settings caches app_settings in-process and refreshes in the
// background. Product config (app name, device limits, provider keys) is a
// dashboard UPDATE away — no deploy, and reads on the auth hot path are a
// lock-free-ish map hit, never a DB query.
package settings

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/store"
)

// Keys (documented registry — add here, seed in migration).
const (
	KeyAppName = "app.name"
	// KeyAppWebURL overrides APP_WEB_URL: the public site shared links point
	// at, so moving the domain is a dashboard edit and not a redeploy.
	KeyAppWebURL        = "app.web_url"
	KeyFaviconKey       = "app.favicon_key"
	KeyDefaultAvatarKey = "app.default_avatar_key"
	// KeyLogoKey is the product logo (square, full colour): the app's splash,
	// sign-in screens and notification large icon. Distinct from the favicon,
	// which is sized for a browser tab.
	KeyLogoKey = "app.logo_key"
	// KeyTagline is the line under the wordmark on the splash ("" = none).
	KeyTagline = "app.tagline"
	// Live room "X has joined" toast frame (absolute URL resolved at fan-out).
	// Distinct from per-user entrance effects in the store.
	KeyWelcomeBannerKey    = "live.welcome_banner_key"
	KeyWelcomeBannerActive = "live.welcome_banner_active"
	// Live room "X won in game" toast frame (same PNG shape as welcome/lucky).
	KeyGameWinBannerKey    = "live.game_win_banner_key"
	KeyGameWinBannerActive = "live.game_win_banner_active"
	// Whether the win strip shows the game listing/toast icon and "in {game}".
	// Unset = on (the existing strip wording and a catalog image when we have one).
	KeyGameWinShowImage = "live.game_win_show_image"
	KeyGameWinShowName  = "live.game_win_show_name"
	// When the game-win frame is an SVGA, which of its sprite image keys the
	// app replaces with the winner's photo and with the game's picture. Picked
	// in the dashboard from the keys decoded out of that very file; unset lets
	// the app fall back to the artwork's own naming (…avatar…, …game…).
	KeyGameWinAvatarKey = "live.game_win_avatar_key"
	KeyGameWinGameKey   = "live.game_win_game_key"
	// Live room "X sent a gift to Y" strip: an SVGA the app composites the
	// sender's photo, the receiver's photo and the gift's listing picture
	// into. Normal gifts only — a lucky win keeps its own strip.
	KeyGiftSendBannerKey    = "live.gift_send_banner_key"
	KeyGiftSendBannerActive = "live.gift_send_banner_active"
	// Which of that file's sprite image keys each picture replaces. Picked in
	// the dashboard from the keys decoded out of that very file; unset lets
	// the app fall back to the artwork's own naming.
	KeyGiftSendGiftKey     = "live.gift_send_gift_key"
	KeyGiftSendReceiverKey = "live.gift_send_receiver_key"
	KeyGiftSendSenderKey   = "live.gift_send_sender_key"
	// Lucky-win sound played to the room when a random-reward draw pays.
	// Off or missing keeps the gift silent aside from the gift's own sound.
	KeyLuckyWinSoundKey    = "live.lucky_win_sound_key"
	KeyLuckyWinSoundActive = "live.lucky_win_sound_active"
	// CSV of role ids that may leave a live they created without closing it.
	KeyKeepOpenRoleIDs = "live.keep_open_role_ids"
	// JSON {roleId: seconds}. 0 or omitted = the room stays until End.
	KeyKeepOpenLimits = "live.keep_open_limits"
	// Android App Links (Digital Asset Links). Served at /.well-known/assetlinks.json
	// on the public website host so https://host/join/... opens the installed APK.
	KeyAndroidPackageName = "android.package_name"
	KeyAndroidSHA256Certs = "android.sha256_certs" // JSON array of colon-hex SHA-256 fingerprints
	// KeyAndroidSHA1Certs is the same signing certs as SHA-1, which is the only
	// form Google Cloud accepts for an Android OAuth client. Recorded so the
	// dashboard can show exactly what to paste there.
	KeyAndroidSHA1Certs = "android.sha1_certs" // JSON array of colon-hex SHA-1 fingerprints
	// KeyAndroidDebugSHA1Certs is the debug/sideload signing key. Google issues
	// one Android OAuth client per package + fingerprint, so a debug build
	// (different suffix, different key) needs its own entry or sign-in fails on
	// it while release works.
	KeyAndroidDebugSHA1Certs = "android.debug_sha1_certs"
	// KeyAndroidDebugSuffix is what the debug build appends to the package name
	// (AGP applicationIdSuffix). Dashboard-set so the suffix is not guessed.
	KeyAndroidDebugSuffix = "android.debug_suffix"
	// KeyAppLinkScheme is the custom URL scheme the APK registers (e.g. "xani").
	// Web landings use it to open the installed app without baking the website host.
	KeyAppLinkScheme        = "android.app_link_scheme"
	KeyMaxAccountsPerDevice = "auth.max_accounts_per_device"
	KeySignupEnabled        = "auth.signup_enabled"
	KeyGoogleEnabled        = "auth.google_enabled"
	KeyGoogleClientIDs      = "auth.google_client_ids"
	// KeyGoogleWebClientID is the OAuth *web* client the apps present as their
	// audience. Served on /v1/config so rotating the Google project is a
	// dashboard edit, not a client release, and always an allowed audience.
	KeyGoogleWebClientID = "auth.google_web_client_id"
	// KeyGoogleAndroidClientID is the Android OAuth client (package + SHA-1).
	// The APK never names it — Credential Manager only sends the web client —
	// but it must exist in the same Google project, so it is recorded here to
	// make a missing one visible instead of a silent sign-in failure.
	KeyGoogleAndroidClientID = "auth.google_android_client_id"
	// KeyGoogleAndroidDebugClientID is the Android OAuth client for the debug
	// build's package + signing key.
	KeyGoogleAndroidDebugClientID = "auth.google_android_debug_client_id"
	// KeyFCMCredentials holds the Firebase service-account JSON (or a multi-
	// account wrapper). Rotated from the admin API / dashboard — not a file.
	KeyFCMCredentials = "push.fcm_credentials"
	// KeyFirebaseWebConfig is the public Firebase web app config (apiKey,
	// projectId, appId…). Safe to expose on /v1/config for mobile/web clients.
	KeyFirebaseWebConfig = "push.firebase_web"
	// KeyReferralCodeLength is how many characters each referral code has.
	KeyReferralCodeLength = "referral.code_length"
	// KeyUsernameChangeDays is how many days an account waits between
	// username changes. Dashboard-set; the profile service reads it live.
	KeyUsernameChangeDays = "profile.username_change_days"

	// Face verification. Enabled ships off until the xani-face sidecar is
	// deployed; every other knob has a safe default and is dashboard-set.
	KeyFaceEnabled = "face.enabled"
	// KeyFaceAutoApprove: a clean capture (liveness + quality pass, no
	// ambiguous neighbour) verifies without a human. Ambiguity always waits.
	KeyFaceAutoApprove = "face.auto_approve"
	// Cosine-similarity bands. >= match: same face. review..match: ambiguous,
	// goes to a human. Model-specific — calibrate before trusting auto-approve.
	KeyFaceMatchThreshold  = "face.match_threshold"
	KeyFaceReviewThreshold = "face.review_threshold"
	// KeyFaceMaxAccountsPerFace: how many accounts one physical face may
	// verify (1 = strict). Account N+1 on the same face is an anomaly.
	KeyFaceMaxAccountsPerFace = "face.max_accounts_per_face"
	KeyFaceMinQuality         = "face.min_quality"
	KeyFaceMaxPerHour         = "face.max_attempts_per_hour"
	KeyFaceMaxPerDay          = "face.max_attempts_per_day"
	KeyFaceChallengeTTLSecs   = "face.challenge_ttl_secs"

	// PK winning ranking + Random PK (see internal/pkrank). Defaults are
	// seeded by 00104_pk_rank.sql; admins can override each from the dashboard.
	KeyPkRankEnabled          = "pk.rank.enabled"
	KeyPkRankRewardCurrency   = "pk.rank.reward_currency"
	KeyPkRankCycleDays        = "pk.rank.cycle_days"
	KeyPkRandomDurationSec    = "pk.random.duration_sec"
	KeyPkRandomPairTimeoutSec = "pk.random.pair_timeout_sec"
	KeyPkRandomPoolSize       = "pk.random.pool_size"
	KeyPkRandomCandTTLSec     = "pk.random.candidate_ttl_sec"
)

const refreshEvery = 30 * time.Second

// Cache holds the current settings snapshot.
type Cache struct {
	store *store.Store
	mu    sync.RWMutex
	data  map[string]json.RawMessage
	// envGoogleIDs is the bootstrap fallback when the DB list is empty.
	envGoogleIDs []string
	stop         chan struct{}
	stopped      chan struct{}
}

// New loads the initial snapshot and starts the refresher.
func New(ctx context.Context, s *store.Store, envGoogleIDs []string) (*Cache, error) {
	data, err := s.LoadSettings(ctx)
	if err != nil {
		return nil, err
	}
	c := &Cache{
		store:        s,
		data:         data,
		envGoogleIDs: envGoogleIDs,
		stop:         make(chan struct{}),
		stopped:      make(chan struct{}),
	}
	go c.refresh()
	return c, nil
}

// Close stops the background refresher.
func (c *Cache) Close() {
	close(c.stop)
	<-c.stopped
}

func (c *Cache) refresh() {
	defer close(c.stopped)
	ticker := time.NewTicker(refreshEvery)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			data, err := c.store.LoadSettings(ctx)
			cancel()
			if err != nil {
				slog.Warn("settings refresh failed; keeping last snapshot", "err", err)
				continue // stale-but-working beats failing the hot path
			}
			c.mu.Lock()
			c.data = data
			c.mu.Unlock()
		}
	}
}

func (c *Cache) raw(key string) (json.RawMessage, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.data[key]
	return v, ok
}

func (c *Cache) str(key, def string) string {
	if v, ok := c.raw(key); ok {
		var s string
		if json.Unmarshal(v, &s) == nil && s != "" {
			return s
		}
	}
	return def
}

func (c *Cache) num(key string, def int) int {
	if v, ok := c.raw(key); ok {
		var n int
		if json.Unmarshal(v, &n) == nil && n > 0 {
			return n
		}
	}
	return def
}

func (c *Cache) boolean(key string, def bool) bool {
	if v, ok := c.raw(key); ok {
		var b bool
		if json.Unmarshal(v, &b) == nil {
			return b
		}
	}
	return def
}

// AppName is the dashboard-editable product name (never hardcoded).
func (c *Cache) AppName() string { return c.str(KeyAppName, "Xani") }

// FaviconKey is the relative media key for the product favicon (empty = unset).
func (c *Cache) FaviconKey() string { return c.str(KeyFaviconKey, "") }

// LogoKey is the relative media key for the product logo (empty = unset).
func (c *Cache) LogoKey() string { return c.str(KeyLogoKey, "") }

// Tagline is the splash line under the wordmark (empty = none).
func (c *Cache) Tagline() string { return c.str(KeyTagline, "") }

// DefaultAvatarKey is the relative media key used when a profile has no photo.
func (c *Cache) DefaultAvatarKey() string { return c.str(KeyDefaultAvatarKey, "") }

// String reads an arbitrary string setting, for keys without a named accessor.
func (c *Cache) String(key, def string) string { return c.str(key, def) }

// JSON decodes an object/array setting into v; false when absent or unreadable.
func (c *Cache) JSON(key string, v any) bool {
	raw, ok := c.raw(key)
	if !ok || len(raw) == 0 {
		return false
	}
	return json.Unmarshal(raw, v) == nil
}

// StringList reads a JSON string-array setting.
func (c *Cache) StringList(key string) []string {
	if v, ok := c.raw(key); ok {
		var list []string
		if json.Unmarshal(v, &list) == nil {
			return list
		}
	}
	return nil
}

// Int reads an arbitrary integer setting.
func (c *Cache) Int(key string, def int) int { return c.num(key, def) }

// Float reads an arbitrary numeric setting (def when absent or non-positive).
func (c *Cache) Float(key string, def float64) float64 {
	if v, ok := c.raw(key); ok {
		var f float64
		if json.Unmarshal(v, &f) == nil && f > 0 {
			return f
		}
	}
	return def
}

// Bool reads an arbitrary boolean setting.
func (c *Cache) Bool(key string, def bool) bool { return c.boolean(key, def) }

// MaxAccountsPerDevice caps distinct accounts per physical device.
func (c *Cache) MaxAccountsPerDevice() int { return c.num(KeyMaxAccountsPerDevice, 3) }

// UsernameChangeDays is how many days an account waits between username changes.
func (c *Cache) UsernameChangeDays() int { return c.num(KeyUsernameChangeDays, 30) }

// SignupEnabled is the global signup kill switch.
func (c *Cache) SignupEnabled() bool { return c.boolean(KeySignupEnabled, true) }

// GoogleEnabled is the Google-login kill switch.
func (c *Cache) GoogleEnabled() bool { return c.boolean(KeyGoogleEnabled, true) }

// GoogleWebClientID is the OAuth web client the apps use as their audience
// ("" = not configured, which hides the Google button).
func (c *Cache) GoogleWebClientID() string { return c.str(KeyGoogleWebClientID, "") }

// GoogleAndroidClientID is the Android OAuth client, recorded for the dashboard.
func (c *Cache) GoogleAndroidClientID() string { return c.str(KeyGoogleAndroidClientID, "") }

// GoogleAndroidDebugClientID is the same for the debug build.
func (c *Cache) GoogleAndroidDebugClientID() string {
	return c.str(KeyGoogleAndroidDebugClientID, "")
}

// AndroidDebugSuffix is what the debug build appends to the package name.
func (c *Cache) AndroidDebugSuffix() string { return c.str(KeyAndroidDebugSuffix, ".debug") }

// GoogleClientIDs returns allowed OAuth audiences: the dashboard's web client
// first (so pasting it once is enough to sign in), then any extra audiences,
// then the env bootstrap. Deduplicated — a repeated audience is not an error.
func (c *Cache) GoogleClientIDs() []string {
	out := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	add(c.GoogleWebClientID())
	if v, ok := c.raw(KeyGoogleClientIDs); ok {
		var ids []string
		if json.Unmarshal(v, &ids) == nil {
			for _, id := range ids {
				add(id)
			}
		}
	}
	if len(out) == 0 {
		return c.envGoogleIDs
	}
	return out
}

// FCMCredentialsJSON returns the stored push credential blob, or nil when
// unset / null / empty object. Never logs the value.
func (c *Cache) FCMCredentialsJSON() []byte {
	v, ok := c.raw(KeyFCMCredentials)
	if !ok || len(v) == 0 {
		return nil
	}
	switch string(v) {
	case "null", "{}", "[]":
		return nil
	}
	return append([]byte(nil), v...)
}

// FirebaseWebConfigJSON returns the public Firebase web SDK config, or nil.
func (c *Cache) FirebaseWebConfigJSON() []byte {
	v, ok := c.raw(KeyFirebaseWebConfig)
	if !ok || len(v) == 0 {
		return nil
	}
	switch string(v) {
	case "null", "{}", "[]":
		return nil
	}
	return append([]byte(nil), v...)
}

// ReferralCodeLength is how many digits each user referral code has (4–12).
// Codes are numeric so people can read them aloud and type them on a phone.
func (c *Cache) ReferralCodeLength() int {
	n := c.num(KeyReferralCodeLength, 6)
	if n < 4 {
		return 4
	}
	if n > 12 {
		return 12
	}
	return n
}

// Put updates one key in the in-process snapshot immediately after a
// successful DB write so callers do not wait for the 30s refresher.
func (c *Cache) Put(key string, value json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.data == nil {
		c.data = make(map[string]json.RawMessage, 16)
	}
	c.data[key] = append(json.RawMessage(nil), value...)
}
