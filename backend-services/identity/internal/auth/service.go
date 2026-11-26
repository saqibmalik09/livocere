// Package auth implements the identity flows: email signup, Google
// signup/login, multi-identifier login (email OR username OR phone),
// password activation for social accounts, and rotating refresh sessions.
//
// Every attempt — allowed or blocked — is recorded in the auth_attempts
// audit log with device, ip, outcome, and message. Enforcement (device ban,
// identity ban, country ban, max-accounts-per-device) fails closed and runs
// on signup AND login AND refresh.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"net/http"
	"os"
	"strings"
	"time"

	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/notify"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
	"xani.dev/pkg/password"
	"xani.dev/pkg/snowflake"
	"xani.dev/pkg/tokens"
)

// RefreshTTL is the sliding refresh-token lifetime.
//
// Default is 72 days: an active app never sees a login wall because every silent
// renew slides the deadline forward from "now", so the window only ever ends
// after 72 days of no use at all. Override with AUTH_REFRESH_TTL (Go duration,
// e.g. "1728h" or "10m") without a code change.
// Every successful refresh slides the window forward unless sliding is off
// (AUTH_REFRESH_SLIDE=0, or automatic when TTL < 1h for expiry testing).
var RefreshTTL = loadRefreshTTL()

// defaultRefreshTTL is 72 days (72 × 24h). Kept as a constant so the default and
// the "short TTL is a test" heuristic below cannot drift apart.
const defaultRefreshTTL = 72 * 24 * time.Hour

// refreshSlide extends the refresh window on every silent renew. Off = absolute
// session: the deadline set at login/signup is final.
var refreshSlide = loadRefreshSlide()

// RefreshSlide reports whether silent renew extends the session window.
func RefreshSlide() bool { return refreshSlide }

func loadRefreshTTL() time.Duration {
	if v := strings.TrimSpace(os.Getenv("AUTH_REFRESH_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
		slog.Warn("AUTH_REFRESH_TTL invalid; using 72d default", "value", v)
	}
	return defaultRefreshTTL
}

func loadRefreshSlide() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_REFRESH_SLIDE"))) {
	case "0", "false", "no", "off":
		return false
	case "1", "true", "yes", "on":
		return true
	}
	// Short TTLs are for expiry testing — keep the deadline absolute so a 10m
	// session actually ends at 10m even if the access token renews.
	return RefreshTTL >= time.Hour
}

// GoogleClaims are the verified fields we consume from a Google ID token.
type GoogleClaims struct {
	UID           string
	Email         string
	EmailVerified bool
	Name          string
}

// GoogleVerifier validates a Google ID token locally (cached certs).
type GoogleVerifier interface {
	Verify(ctx context.Context, idToken string, audiences []string) (GoogleClaims, error)
}

// Service wires the auth flows.
type Service struct {
	store    *store.Store
	settings *settings.Cache
	ref      *refdata.Cache
	grants   *authz.Engine
	notifier *notify.Dispatcher
	attempts *store.AttemptLogger
	ids      *snowflake.Generator
	issuer   *tokens.Issuer
	verifier *tokens.Verifier
	google   GoogleVerifier
	cell     int
	appName  func() string
	// echoCodes returns verification codes in the API response. Dev only —
	// gated by an env flag so it cannot be switched on by a database edit.
	echoCodes bool
}

// newUserID picks the id a fresh registration carries: a short 7-digit one
// from the store's sequence, so a new member can read their number aloud.
// Existing accounts keep theirs; when the short range is spent (or the read
// fails) the wide snowflake generator takes over and signup never stalls.
func (s *Service) newUserID(ctx context.Context) int64 {
	if id, err := s.store.NextRegistrationID(ctx); err == nil {
		return id
	}
	return s.ids.Next()
}

// Deps are the service's collaborators.
type Deps struct {
	Store     *store.Store
	Settings  *settings.Cache
	RefData   *refdata.Cache
	Grants    *authz.Engine
	Notifier  *notify.Dispatcher
	Attempts  *store.AttemptLogger
	IDs       *snowflake.Generator
	Issuer    *tokens.Issuer
	Google    GoogleVerifier
	Cell      int
	EchoCodes bool
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		store:     d.Store,
		settings:  d.Settings,
		ref:       d.RefData,
		grants:    d.Grants,
		notifier:  d.Notifier,
		attempts:  d.Attempts,
		ids:       d.IDs,
		issuer:    d.Issuer,
		verifier:  d.Issuer.Verifier(),
		google:    d.Google,
		cell:      d.Cell,
		appName:   d.Settings.AppName,
		echoCodes: d.EchoCodes,
	}
}

// Grants exposes the permission resolver to HTTP middleware.
func (s *Service) Grants() *authz.Engine { return s.grants }

// RefData exposes the country/role catalogs to the HTTP layer.
func (s *Service) RefData() *refdata.Cache { return s.ref }

// DeviceInfo is what the client reports about the physical device.
type DeviceInfo struct {
	Key      string // stable client-generated install/device id
	Platform int16
	Model    string
}

// CountryView is the country block clients render. It carries all three forms
// at once — numeric id, alpha-2, calling code — so a client never has to look
// one up from the other.
type CountryView struct {
	ID        int16  `json:"id"`         // 586
	ISO2      string `json:"iso2"`       // "PK"
	ISO3      string `json:"iso3"`       // "PAK"
	Name      string `json:"name"`       // "Pakistan"
	PhoneCode int16  `json:"phone_code"` // 92
}

func countryView(c store.Country) *CountryView {
	return &CountryView{ID: c.ID, ISO2: c.ISO2, ISO3: c.ISO3, Name: c.Name, PhoneCode: c.PhoneCode}
}

// UserView is the account as the client needs it.
type UserView struct {
	ID                  int64        `json:"id,string"` // int64 as a string: JS loses precision past 2^53
	Username            string       `json:"username"`
	FullName            string       `json:"full_name"`
	Email               string       `json:"email"`
	Phone               string       `json:"phone"`
	EmailVerified       bool         `json:"email_verified"`
	AvatarURL           string       `json:"avatar_url"`
	Location            string       `json:"location"`
	Bio                 string       `json:"bio"`
	Birthday            string       `json:"birthday,omitempty"` // YYYY-MM-DD
	Country             *CountryView `json:"country"`
	PasswordLoginActive bool         `json:"password_login_active"`
	CreatedAt           time.Time    `json:"created_at"`
}

// TokenPair is the credential half of a session. Both absolute timestamps and
// relative seconds are sent: clocks on phones are wrong often enough that a
// client should schedule refresh off `expires_in`, not off wall time.
type TokenPair struct {
	TokenType        string    `json:"token_type"`
	AccessToken      string    `json:"access_token"`
	AccessExpiresIn  int64     `json:"access_expires_in"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresIn int64     `json:"refresh_expires_in"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// Session is the result of a successful signup/login/refresh. It is one
// response containing everything the app needs to render its first screen:
// identity, authority, and credentials. No follow-up round trip.
type Session struct {
	User              UserView                  `json:"user"`
	Roles             []string                  `json:"roles"`
	Permissions       []string                  `json:"permissions"`
	ScopedPermissions []authz.ScopePermissions  `json:"scoped_permissions"`
	Memberships       []authz.MembershipContext `json:"memberships"`
	Tokens            TokenPair                 `json:"tokens"`
	Created           bool                      `json:"created"` // true when this call created the account
}

// Access is the authority half of a session: what /v1/auth/me re-syncs on
// cold start. Memberships carry per-context effective permissions so the
// dashboard can switch role context without a second login.
type Access struct {
	User              UserView                  `json:"user"`
	Roles             []string                  `json:"roles"`
	Permissions       []string                  `json:"permissions"`
	ScopedPermissions []authz.ScopePermissions  `json:"scoped_permissions"`
	Memberships       []authz.MembershipContext `json:"memberships"`
}

// SignupEmailInput is the email signup request.
type SignupEmailInput struct {
	FullName string
	Username string
	Email    string
	Password string
	Country  string
	Location string
	Device   DeviceInfo
	IP       string
}

var (
	errBadCredentials = httpx.E(http.StatusUnauthorized, "bad_credentials", "Incorrect username or password.")
	errInvalidSession = httpx.E(http.StatusUnauthorized, "invalid_session", "Session expired. Sign in again.")
)

func blockedErr() *httpx.Error {
	return httpx.E(http.StatusForbidden, "blocked", "This account or device cannot be used. Contact support.")
}

// ─── email signup ────────────────────────────────────────────────────────────

// SignupEmail creates an account with email + password.
func (s *Service) SignupEmail(ctx context.Context, in SignupEmailInput) (Session, error) {
	log := func(deviceID, userID int64, outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindSignupEmail, Identifier: in.Email,
			UserID: userID, DeviceID: deviceID, IP: in.IP, Outcome: outcome, Message: msg,
		})
	}

	if !s.settings.SignupEnabled() {
		return Session{}, httpx.E(http.StatusServiceUnavailable, "feature_disabled", "Signup is temporarily unavailable.")
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Username = strings.TrimSpace(in.Username)
	in.FullName = strings.TrimSpace(in.FullName)
	switch {
	case in.FullName == "" || len(in.FullName) > 80:
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_full_name", "Enter your full name (max 80 characters).")
	case !ValidUsername(in.Username):
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_username", "Username must be 3-30 letters, numbers, dots or underscores.")
	case !ValidEmail(in.Email):
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
	}
	country, countryID, ok := s.resolveCountry(in.Country)
	if !ok {
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_country", "Select your country.")
	}
	if err := password.CheckPolicy(in.Password); err != nil {
		return Session{}, httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}

	deviceID, err := s.registerDevice(ctx, in.Device)
	if err != nil {
		return Session{}, err
	}
	if failed, err := s.enforceSignupGates(ctx, deviceID, in.Device.Key, in.Email, country, func(o int16, m string) { log(deviceID, 0, o, m) }); err != nil || failed != nil {
		if failed != nil {
			return Session{}, failed
		}
		return Session{}, err
	}

	hash, err := password.Hash(in.Password)
	if err != nil {
		return Session{}, fmt.Errorf("hash: %w", err)
	}
	userID := s.newUserID(ctx)
	err = s.store.CreateUser(ctx, store.NewUser{
		ID: userID, Username: in.Username, Email: in.Email,
		Country: country, CountryID: countryID,
		FullName: in.FullName, Location: in.Location, PasswordHash: hash, DeviceID: deviceID,
		RoleID: s.defaultRoleID(),
	})
	if err != nil {
		if constraint, ok := store.UniqueViolation(err); ok {
			log(deviceID, 0, store.OutcomeDuplicate, constraint)
			return Session{}, duplicateError(constraint)
		}
		return Session{}, fmt.Errorf("create user: %w", err)
	}

	log(deviceID, userID, store.OutcomeOK, "account created")
	s.applyRewards(ctx, userID, "signup", 0)
	s.applyRewards(ctx, userID, "role", s.defaultRoleID())
	// Email verification is issued but never gates login: users routinely fail
	// to receive mail on mobile, and locking them out of an account they just
	// created is the single most expensive onboarding bug there is. The flag
	// gates privileged actions instead, via the account.verified_badge
	// permission and per-feature checks.
	s.sendCode(ctx, userID, in.Email, store.PurposeEmailVerify)
	return s.issueSession(ctx, userID, deviceID, false)
}

// ─── login (email OR username OR phone) ──────────────────────────────────────

// LoginInput is the unified login request.
type LoginInput struct {
	Identifier string
	Password   string
	Device     DeviceInfo
	IP         string
}

// Login authenticates by any identifier kind with one endpoint.
func (s *Service) Login(ctx context.Context, in LoginInput) (Session, error) {
	kind, ident := ClassifyIdentifier(in.Identifier)
	log := func(deviceID, userID int64, outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindLogin, Identifier: ident,
			UserID: userID, DeviceID: deviceID, IP: in.IP, Outcome: outcome, Message: msg,
		})
	}

	deviceID, err := s.registerDevice(ctx, in.Device)
	if err != nil {
		return Session{}, err
	}
	if berr := s.checkDeviceBan(ctx, in.Device.Key, func(m string) { log(deviceID, 0, store.OutcomeBlockedDevice, m) }); berr != nil {
		return Session{}, berr
	}

	user, err := s.store.GetUserByIdentifier(ctx, kind, ident)
	if errors.Is(err, store.ErrNotFound) {
		log(deviceID, 0, store.OutcomeBadCredentials, "unknown identifier")
		return Session{}, errBadCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("lookup: %w", err)
	}

	if berr := s.checkUserBans(ctx, user, func(o int16, m string) { log(deviceID, user.ID, o, m) }); berr != nil {
		return Session{}, berr
	}
	if lerr := s.enforceDeviceLimit(ctx, deviceID, user.ID, func(m string) { log(deviceID, user.ID, store.OutcomeDeviceLimit, m) }); lerr != nil {
		return Session{}, lerr
	}

	hash, err := s.store.GetPasswordHash(ctx, user.ID)
	if errors.Is(err, store.ErrNotFound) {
		social, oerr := s.store.HasOAuth(ctx, user.ID)
		if oerr != nil {
			return Session{}, fmt.Errorf("oauth check: %w", oerr)
		}
		if social {
			log(deviceID, user.ID, store.OutcomePasswordLoginInactive, "social account, password not activated")
			return Session{}, httpx.E(http.StatusConflict, "password_login_inactive",
				"This account uses Google sign-in. Sign in with Google, then activate a password in settings.")
		}
		log(deviceID, user.ID, store.OutcomeBadCredentials, "no credentials")
		return Session{}, errBadCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("credentials: %w", err)
	}
	if password.Verify(in.Password, hash) != nil {
		log(deviceID, user.ID, store.OutcomeBadCredentials, "wrong password")
		return Session{}, errBadCredentials
	}

	if err := s.store.LinkUserDevice(ctx, deviceID, user.ID); err != nil {
		return Session{}, fmt.Errorf("link device: %w", err)
	}
	log(deviceID, user.ID, store.OutcomeOK, "login ok")
	return s.issueSession(ctx, user.ID, deviceID, false)
}

// ─── google signup-or-login ──────────────────────────────────────────────────

// GoogleInput is the Google auth request (signup or login, one endpoint).
type GoogleInput struct {
	IDToken string
	Country string
	Device  DeviceInfo
	IP      string
}

// Google verifies the ID token locally and signs the user in, creating the
// account on first use. Such accounts can activate password login later.
func (s *Service) Google(ctx context.Context, in GoogleInput) (Session, error) {
	log := func(deviceID, userID int64, identifier string, outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindGoogle, Identifier: identifier,
			UserID: userID, DeviceID: deviceID, IP: in.IP, Outcome: outcome, Message: msg,
		})
	}

	if !s.settings.GoogleEnabled() {
		return Session{}, httpx.E(http.StatusServiceUnavailable, "feature_disabled", "Google sign-in is temporarily unavailable.")
	}
	audiences := s.settings.GoogleClientIDs()
	if len(audiences) == 0 {
		return Session{}, httpx.E(http.StatusServiceUnavailable, "feature_disabled", "Google sign-in is not configured.")
	}

	claims, err := s.google.Verify(ctx, in.IDToken, audiences)
	if err != nil {
		slog.Info("google token rejected", "err", err)
		return Session{}, httpx.E(http.StatusUnauthorized, "invalid_token", "Google sign-in failed. Try again.")
	}

	deviceID, err := s.registerDevice(ctx, in.Device)
	if err != nil {
		return Session{}, err
	}
	if berr := s.checkDeviceBan(ctx, in.Device.Key, func(m string) { log(deviceID, 0, claims.Email, store.OutcomeBlockedDevice, m) }); berr != nil {
		return Session{}, berr
	}

	// Existing link → login.
	userID, err := s.store.GetOAuthUser(ctx, store.ProviderGoogle, claims.UID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return Session{}, fmt.Errorf("oauth lookup: %w", err)
	}
	if err == nil {
		user, uerr := s.store.GetUserByID(ctx, userID)
		if uerr != nil {
			return Session{}, fmt.Errorf("user lookup: %w", uerr)
		}
		if berr := s.checkUserBans(ctx, user, func(o int16, m string) { log(deviceID, user.ID, claims.Email, o, m) }); berr != nil {
			return Session{}, berr
		}
		if lerr := s.enforceDeviceLimit(ctx, deviceID, user.ID, func(m string) { log(deviceID, user.ID, claims.Email, store.OutcomeDeviceLimit, m) }); lerr != nil {
			return Session{}, lerr
		}
		if err := s.store.LinkUserDevice(ctx, deviceID, user.ID); err != nil {
			return Session{}, fmt.Errorf("link device: %w", err)
		}
		log(deviceID, user.ID, claims.Email, store.OutcomeOK, "google login")
		return s.issueSession(ctx, user.ID, deviceID, false)
	}

	// Verified email matching an existing account → link + login.
	if claims.EmailVerified && claims.Email != "" {
		if user, uerr := s.store.GetUserByIdentifier(ctx, store.ByEmail, strings.ToLower(claims.Email)); uerr == nil {
			if berr := s.checkUserBans(ctx, user, func(o int16, m string) { log(deviceID, user.ID, claims.Email, o, m) }); berr != nil {
				return Session{}, berr
			}
			if lerr := s.enforceDeviceLimit(ctx, deviceID, user.ID, func(m string) { log(deviceID, user.ID, claims.Email, store.OutcomeDeviceLimit, m) }); lerr != nil {
				return Session{}, lerr
			}
			if err := s.store.LinkOAuth(ctx, store.ProviderGoogle, claims.UID, user.ID, claims.Email); err != nil {
				return Session{}, fmt.Errorf("link oauth: %w", err)
			}
			if err := s.store.LinkUserDevice(ctx, deviceID, user.ID); err != nil {
				return Session{}, fmt.Errorf("link device: %w", err)
			}
			log(deviceID, user.ID, claims.Email, store.OutcomeOK, "google linked to existing email account")
			return s.issueSession(ctx, user.ID, deviceID, false)
		}
	}

	// New account.
	if !s.settings.SignupEnabled() {
		return Session{}, httpx.E(http.StatusServiceUnavailable, "feature_disabled", "Signup is temporarily unavailable.")
	}
	// Google gives us no country, so the client reports the SIM/locale country.
	// A missing or unknown value is not fatal here — the account is created
	// without one and the user can set it later, because failing a one-tap
	// social signup over a geo hint would be absurd.
	country, countryID, _ := s.resolveCountry(in.Country)
	if failed, gerr := s.enforceSignupGates(ctx, deviceID, in.Device.Key, claims.Email, country,
		func(o int16, m string) { log(deviceID, 0, claims.Email, o, m) }); gerr != nil || failed != nil {
		if failed != nil {
			return Session{}, failed
		}
		return Session{}, gerr
	}

	username, err := s.availableUsername(ctx, UsernameFromEmail(claims.Email))
	if err != nil {
		return Session{}, err
	}
	newID := s.newUserID(ctx)
	email := ""
	if claims.EmailVerified {
		email = strings.ToLower(claims.Email)
	}
	err = s.store.CreateUser(ctx, store.NewUser{
		ID: newID, Username: username, Email: email,
		Country: country, CountryID: countryID,
		FullName: strings.TrimSpace(claims.Name), DeviceID: deviceID,
		// Google already proved the address, so these accounts skip the
		// verification code entirely.
		EmailVerified: claims.EmailVerified && email != "",
		RoleID:        s.defaultRoleID(),
		OAuthProvider: store.ProviderGoogle, OAuthUID: claims.UID, OAuthEmail: claims.Email,
	})
	if err != nil {
		if constraint, ok := store.UniqueViolation(err); ok {
			log(deviceID, 0, claims.Email, store.OutcomeDuplicate, constraint)
			return Session{}, duplicateError(constraint)
		}
		return Session{}, fmt.Errorf("create user: %w", err)
	}
	log(deviceID, newID, claims.Email, store.OutcomeOK, "google account created")
	s.applyRewards(ctx, newID, "signup", 0)
	s.applyRewards(ctx, newID, "role", s.defaultRoleID())
	return s.issueSession(ctx, newID, deviceID, true)
}

// ─── password activation for social accounts ─────────────────────────────────

// ActivatePassword lets a Google-created account set a password (new +
// confirm) so email/username login works from then on.
func (s *Service) ActivatePassword(ctx context.Context, userID int64, newPassword, confirm, ip string) error {
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{Kind: store.KindPasswordActivate, UserID: userID, IP: ip, Outcome: outcome, Message: msg})
	}
	if newPassword != confirm {
		return httpx.E(http.StatusBadRequest, "password_mismatch", "Passwords do not match.")
	}
	if err := password.CheckPolicy(newPassword); err != nil {
		return httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}
	if _, err := s.store.GetPasswordHash(ctx, userID); err == nil {
		return httpx.E(http.StatusConflict, "already_active", "Password login is already active.")
	} else if !errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("credentials: %w", err)
	}
	hash, err := password.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("hash: %w", err)
	}
	if err := s.store.ActivatePassword(ctx, userID, hash); err != nil {
		if _, ok := store.UniqueViolation(err); ok {
			return httpx.E(http.StatusConflict, "already_active", "Password login is already active.")
		}
		return fmt.Errorf("activate: %w", err)
	}
	log(store.OutcomeOK, "password login activated")
	return nil
}

// ChangePassword updates the password for an account that already has one.
// Requires the current password so a stolen session alone cannot rotate it.
func (s *Service) ChangePassword(ctx context.Context, userID, deviceID int64, current, newPassword, confirm, ip string) error {
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{Kind: store.KindPasswordChange, UserID: userID, IP: ip, Outcome: outcome, Message: msg})
	}
	if newPassword != confirm {
		return httpx.E(http.StatusBadRequest, "password_mismatch", "Passwords do not match.")
	}
	if err := password.CheckPolicy(newPassword); err != nil {
		return httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}
	hash, err := s.store.GetPasswordHash(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return httpx.E(http.StatusConflict, "password_login_inactive",
			"Activate password login first.")
	}
	if err != nil {
		return fmt.Errorf("credentials: %w", err)
	}
	if password.Verify(current, hash) != nil {
		log(store.OutcomeBadCredentials, "wrong current password")
		return httpx.E(http.StatusUnauthorized, "wrong_password", "Current password is incorrect.")
	}
	if current == newPassword {
		return httpx.E(http.StatusBadRequest, "same_password", "Choose a different password.")
	}
	newHash, err := password.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("hash: %w", err)
	}
	if err := s.store.SetPassword(ctx, userID, newHash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	// Changing the password signs out every OTHER device at once: an old login
	// on another phone/browser must not stay active. The cutoff voids every
	// access token issued before now (checked at the edge within the grants
	// cache TTL), exempting this device so the admin who just changed the
	// password keeps their current session; the refresh revoke drops the other
	// devices' families so they cannot silently renew.
	now := time.Now()
	if err := s.store.StampSessionCutoff(ctx, userID, now, deviceID); err != nil {
		return fmt.Errorf("session cutoff: %w", err)
	}
	if s.grants != nil {
		s.grants.Invalidate(userID)
	}
	if err := s.store.RevokeSessionsExceptDevice(ctx, userID, deviceID); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	log(store.OutcomeOK, "password changed; other devices signed out")
	return nil
}

// AdminSetPassword lets an operator set or replace another account's password.
// The new value is hashed with Argon2id — plaintext is never stored or returned.
// All of the target's sessions are revoked so a compromised login cannot linger.
func (s *Service) AdminSetPassword(ctx context.Context, actorID, userID int64, newPassword, confirm, ip string) (bool, error) {
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindPasswordChange, UserID: userID, IP: ip, Outcome: outcome,
			Message: msg,
		})
	}
	if userID <= 0 {
		return false, httpx.E(http.StatusBadRequest, "invalid_user", "Pick an account.")
	}
	if newPassword != confirm {
		return false, httpx.E(http.StatusBadRequest, "password_mismatch", "Passwords do not match.")
	}
	if err := password.CheckPolicy(newPassword); err != nil {
		return false, httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}
	if _, err := s.store.GetAccount(ctx, userID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
		}
		return false, fmt.Errorf("account: %w", err)
	}
	_, err := s.store.GetPasswordHash(ctx, userID)
	hadPassword := err == nil
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return false, fmt.Errorf("credentials: %w", err)
	}
	hash, err := password.Hash(newPassword)
	if err != nil {
		return false, fmt.Errorf("hash: %w", err)
	}
	if err := s.store.SetPassword(ctx, userID, hash); err != nil {
		return false, fmt.Errorf("set password: %w", err)
	}
	// Revoke refresh families AND stamp a cutoff with no exempt device, so every
	// active access token on the target account is rejected at the edge within
	// the grants cache TTL — a compromised login cannot linger for the access
	// token's lifetime.
	if err := s.store.RevokeAllSessions(ctx, userID); err != nil {
		return false, fmt.Errorf("revoke sessions: %w", err)
	}
	if err := s.store.StampSessionCutoff(ctx, userID, time.Now(), 0); err != nil {
		return false, fmt.Errorf("session cutoff: %w", err)
	}
	if s.grants != nil {
		s.grants.Invalidate(userID)
	}
	verb := "set"
	if hadPassword {
		verb = "changed"
	}
	log(store.OutcomeOK, fmt.Sprintf("admin %d %s password; all sessions revoked", actorID, verb))
	return true, nil
}

// CompleteSocialInput is the post-Google onboarding form: identity fields plus
// a password so the account can also sign in with email/username.
type CompleteSocialInput struct {
	FullName        string
	Username        string
	Birthday        string // YYYY-MM-DD
	NewPassword     string
	ConfirmPassword string
}

const minSocialAgeYears = 13

// CompleteSocialProfile updates name/username/birthday and activates password
// login for a freshly created Google account.
func (s *Service) CompleteSocialProfile(ctx context.Context, userID int64, in CompleteSocialInput, ip string) (UserView, error) {
	in.FullName = strings.TrimSpace(in.FullName)
	in.Username = strings.TrimSpace(in.Username)
	in.Birthday = strings.TrimSpace(in.Birthday)
	switch {
	case in.FullName == "" || len(in.FullName) > 80:
		return UserView{}, httpx.E(http.StatusBadRequest, "invalid_full_name", "Enter your full name (max 80 characters).")
	case !ValidUsername(in.Username):
		return UserView{}, httpx.E(http.StatusBadRequest, "invalid_username", "Username must be 3-30 letters, numbers, dots or underscores.")
	}
	born, err := time.Parse("2006-01-02", in.Birthday)
	if err != nil {
		return UserView{}, httpx.E(http.StatusBadRequest, "invalid_birthday", "Enter a valid birthday.")
	}
	age := ageYears(born, time.Now())
	if age < minSocialAgeYears {
		return UserView{}, httpx.E(http.StatusForbidden, "underage", "You must be at least 13 to use this app.")
	}
	if in.NewPassword != in.ConfirmPassword {
		return UserView{}, httpx.E(http.StatusBadRequest, "password_mismatch", "Passwords do not match.")
	}
	if err := password.CheckPolicy(in.NewPassword); err != nil {
		return UserView{}, httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}

	taken, err := s.store.UsernameTakenByOther(ctx, in.Username, userID)
	if err != nil {
		return UserView{}, fmt.Errorf("username probe: %w", err)
	}
	if taken {
		return UserView{}, httpx.E(http.StatusConflict, "duplicate_username", "That username is taken.")
	}

	if err := s.store.UpdateSocialProfile(ctx, userID, in.Username, in.FullName, &born); err != nil {
		if c, ok := store.UniqueViolation(err); ok {
			return UserView{}, duplicateError(c)
		}
		return UserView{}, fmt.Errorf("update profile: %w", err)
	}
	if err := s.ActivatePassword(ctx, userID, in.NewPassword, in.ConfirmPassword, ip); err != nil {
		var hx *httpx.Error
		if errors.As(err, &hx) && hx.Code == "already_active" {
			// Password was set on a previous attempt; profile update still counts.
		} else {
			return UserView{}, err
		}
	}

	acct, err := s.store.GetAccount(ctx, userID)
	if err != nil {
		return UserView{}, fmt.Errorf("reload account: %w", err)
	}
	return s.userView(acct), nil
}

func ageYears(born, now time.Time) int {
	years := now.Year() - born.Year()
	if now.YearDay() < born.YearDay() {
		years--
	}
	return years
}

// ─── refresh rotation with reuse detection ───────────────────────────────────

// Refresh rotates a refresh token and returns a fresh session. A replayed
// (already-rotated) token is treated as theft: the whole family is revoked.
func (s *Service) Refresh(ctx context.Context, rawToken, ip string) (Session, error) {
	hash := sha256.Sum256([]byte(rawToken))
	tok, err := s.store.GetRefreshToken(ctx, hash[:])
	if errors.Is(err, store.ErrNotFound) {
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("refresh lookup: %w", err)
	}
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{Kind: store.KindRefresh, UserID: tok.UserID, DeviceID: tok.DeviceID, IP: ip, Outcome: outcome, Message: msg})
	}

	if !tok.RevokedAt.IsZero() {
		return Session{}, errInvalidSession
	}
	if tok.RotatedTo != 0 {
		// Reuse of a rotated token — someone replayed it. Kill the session family.
		if err := s.store.RevokeFamily(ctx, tok.FamilyID); err != nil {
			slog.Error("revoke family after reuse failed", "err", err)
		}
		log(store.OutcomeTokenReuse, "rotated token replayed; family revoked")
		return Session{}, errInvalidSession
	}
	if time.Now().After(tok.ExpiresAt) {
		return Session{}, errInvalidSession
	}

	user, err := s.store.GetUserByID(ctx, tok.UserID)
	if err != nil {
		return Session{}, errInvalidSession
	}
	if berr := s.checkUserBans(ctx, user, func(o int16, m string) { log(o, m) }); berr != nil {
		_ = s.store.RevokeFamily(ctx, tok.FamilyID)
		return Session{}, berr
	}

	newRaw, newHash, err := newRefreshSecret()
	if err != nil {
		return Session{}, err
	}
	newID := s.ids.Next()
	// Sliding (prod 72h): each renew pushes the deadline forward. Absolute
	// (test / AUTH_REFRESH_SLIDE=0): keep the original login deadline.
	refreshExpires := time.Now().Add(RefreshTTL)
	if !refreshSlide {
		refreshExpires = tok.ExpiresAt
	}
	err = s.store.RotateRefreshToken(ctx, tok.ID, newID, tok.FamilyID, tok.UserID, tok.DeviceID, newHash, refreshExpires)
	if errors.Is(err, store.ErrNotFound) {
		log(store.OutcomeTokenReuse, "rotation race; family revoked")
		_ = s.store.RevokeFamily(ctx, tok.FamilyID)
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("rotate: %w", err)
	}

	log(store.OutcomeOK, "refreshed")
	return s.buildSession(ctx, user.ID, tok.DeviceID, newRaw, refreshExpires, false)
}

// Logout revokes the session family of the presented refresh token.
func (s *Service) Logout(ctx context.Context, rawToken, ip string) error {
	hash := sha256.Sum256([]byte(rawToken))
	tok, err := s.store.GetRefreshToken(ctx, hash[:])
	if errors.Is(err, store.ErrNotFound) {
		return nil // already gone; logout is idempotent
	}
	if err != nil {
		return fmt.Errorf("refresh lookup: %w", err)
	}
	if err := s.store.RevokeFamily(ctx, tok.FamilyID); err != nil {
		return fmt.Errorf("revoke: %w", err)
	}
	// A signed-out device must stop receiving this account's notifications.
	if tok.DeviceID != 0 {
		if err := s.store.ClearDevicePushToken(ctx, tok.DeviceID); err != nil {
			slog.Warn("logout: clear push token", "err", err)
		}
	}
	s.attempts.Log(store.Attempt{Kind: store.KindLogout, UserID: tok.UserID, DeviceID: tok.DeviceID, IP: ip, Outcome: store.OutcomeOK, Message: "logout"})
	return nil
}

// VerifyAccess validates a bearer access token (for authed endpoints).
func (s *Service) VerifyAccess(token string) (tokens.Claims, error) {
	claims, err := s.verifier.Verify(token)
	if err != nil {
		return tokens.Claims{}, httpx.E(http.StatusUnauthorized, "unauthorized", "Sign in required.")
	}
	return claims, nil
}

// ─── shared internals ────────────────────────────────────────────────────────

func (s *Service) registerDevice(ctx context.Context, d DeviceInfo) (int64, error) {
	if len(d.Key) < 8 || len(d.Key) > 128 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_device", "Device key missing or malformed.")
	}
	id, err := s.store.UpsertDevice(ctx, s.ids.Next(), deviceKeyHash(d.Key), d.Platform, d.Model)
	if err != nil {
		return 0, fmt.Errorf("device upsert: %w", err)
	}
	return id, nil
}

// enforceSignupGates runs device ban → identity ban → country ban → device
// account limit. Returns (apiError, nil) when a gate blocks.
func (s *Service) enforceSignupGates(ctx context.Context, deviceID int64, deviceKey, email, country string, log func(outcome int16, msg string)) (*httpx.Error, error) {
	if reason, banned, err := s.store.ActiveBan(ctx, store.BanDevice, deviceKeyHash(deviceKey)); err != nil {
		return nil, fmt.Errorf("ban check: %w", err)
	} else if banned {
		log(store.OutcomeBlockedDevice, "device banned: "+reason)
		return blockedErr(), nil
	}
	if email != "" {
		if reason, banned, err := s.store.ActiveBan(ctx, store.BanEmail, strings.ToLower(email)); err != nil {
			return nil, fmt.Errorf("ban check: %w", err)
		} else if banned {
			log(store.OutcomeBlockedIdentity, "email banned: "+reason)
			return blockedErr(), nil
		}
	}
	if country != "" {
		if reason, banned, err := s.store.ActiveBan(ctx, store.BanCountry, country); err != nil {
			return nil, fmt.Errorf("ban check: %w", err)
		} else if banned {
			log(store.OutcomeCountryBlocked, "country blocked: "+reason)
			return httpx.E(http.StatusForbidden, "country_blocked", "Service is not available in your country."), nil
		}
	}
	count, err := s.store.CountDeviceUsers(ctx, deviceID)
	if err != nil {
		return nil, fmt.Errorf("device count: %w", err)
	}
	if limit := s.settings.MaxAccountsPerDevice(); count >= limit {
		log(store.OutcomeDeviceLimit, fmt.Sprintf("device already has %d accounts (limit %d)", count, limit))
		return httpx.E(http.StatusForbidden, "device_limit", "Maximum number of accounts reached on this device."), nil
	}
	return nil, nil
}

func (s *Service) checkDeviceBan(ctx context.Context, deviceKey string, log func(msg string)) error {
	reason, banned, err := s.store.ActiveBan(ctx, store.BanDevice, deviceKeyHash(deviceKey))
	if err != nil {
		return fmt.Errorf("ban check: %w", err)
	}
	if banned {
		log("device banned: " + reason)
		return blockedErr()
	}
	return nil
}

func (s *Service) checkUserBans(ctx context.Context, user store.User, log func(outcome int16, msg string)) error {
	if user.State == store.UserBanned || user.State == store.UserDeleted {
		log(store.OutcomeBlockedIdentity, "user state blocked")
		return blockedErr()
	}
	if reason, banned, err := s.store.ActiveBan(ctx, store.BanUser, store.UserBanKey(user.ID)); err != nil {
		return fmt.Errorf("ban check: %w", err)
	} else if banned {
		log(store.OutcomeBlockedIdentity, "user banned: "+reason)
		return blockedErr()
	}
	if user.Email != "" {
		if reason, banned, err := s.store.ActiveBan(ctx, store.BanEmail, user.Email); err != nil {
			return fmt.Errorf("ban check: %w", err)
		} else if banned {
			log(store.OutcomeBlockedIdentity, "email banned: "+reason)
			return blockedErr()
		}
	}
	if user.Country != "" {
		if reason, banned, err := s.store.ActiveBan(ctx, store.BanCountry, user.Country); err != nil {
			return fmt.Errorf("ban check: %w", err)
		} else if banned {
			log(store.OutcomeCountryBlocked, "country blocked: "+reason)
			return httpx.E(http.StatusForbidden, "country_blocked", "Service is not available in your country.")
		}
	}
	return nil
}

// enforceDeviceLimit blocks linking one more account to a device past the cap.
func (s *Service) enforceDeviceLimit(ctx context.Context, deviceID, userID int64, log func(msg string)) error {
	linked, err := s.store.DeviceLinked(ctx, deviceID, userID)
	if err != nil {
		return fmt.Errorf("device link check: %w", err)
	}
	if linked {
		return nil
	}
	count, err := s.store.CountDeviceUsers(ctx, deviceID)
	if err != nil {
		return fmt.Errorf("device count: %w", err)
	}
	if limit := s.settings.MaxAccountsPerDevice(); count >= limit {
		log(fmt.Sprintf("device already has %d accounts (limit %d)", count, limit))
		return httpx.E(http.StatusForbidden, "device_limit", "Maximum number of accounts reached on this device.")
	}
	return nil
}

func (s *Service) issueSession(ctx context.Context, userID int64, deviceID int64, created bool) (Session, error) {
	// Signing in is how a pending account deletion is called off. Skipped for a
	// fresh signup, which cannot have one, so login is the only path that pays
	// for the check.
	if !created {
		s.cancelDeletionOnSignIn(ctx, userID)
	}
	raw, hash, err := newRefreshSecret()
	if err != nil {
		return Session{}, err
	}
	now := time.Now()
	id := s.ids.Next()
	if err := s.store.CreateRefreshToken(ctx, id, id, userID, deviceID, hash, now.Add(RefreshTTL)); err != nil {
		return Session{}, fmt.Errorf("refresh create: %w", err)
	}
	return s.buildSession(ctx, userID, deviceID, raw, now.Add(RefreshTTL), created)
}

// buildSession assembles the full payload around an already-persisted refresh
// token. Signup, login, Google and refresh all funnel through here, so all
// four responses are byte-for-byte the same shape.
func (s *Service) buildSession(ctx context.Context, userID, deviceID int64, refreshRaw string, refreshExpires time.Time, created bool) (Session, error) {
	now := time.Now()
	access, err := s.issuer.Issue(userID, deviceID, s.cell, now)
	if err != nil {
		return Session{}, fmt.Errorf("issue access: %w", err)
	}
	account, err := s.store.GetAccount(ctx, userID)
	if err != nil {
		return Session{}, fmt.Errorf("load account: %w", err)
	}
	grants, err := s.grants.For(ctx, userID)
	if err != nil {
		return Session{}, fmt.Errorf("resolve grants: %w", err)
	}

	accessExpires := now.Add(tokens.AccessTTL)
	return Session{
		User:              s.userView(account),
		Roles:             grants.RoleSlugs(),
		Permissions:       grants.GlobalPermissions(),
		ScopedPermissions: grants.ScopedPermissions(),
		Memberships:       grants.Contexts(),
		Tokens: TokenPair{
			TokenType:        "Bearer",
			AccessToken:      access,
			AccessExpiresIn:  int64(tokens.AccessTTL.Seconds()),
			AccessExpiresAt:  accessExpires,
			RefreshToken:     refreshRaw,
			RefreshExpiresIn: int64(time.Until(refreshExpires).Seconds()),
			RefreshExpiresAt: refreshExpires,
		},
		Created: created,
	}, nil
}

func (s *Service) userView(a store.Account) UserView {
	view := UserView{
		ID: a.ID, Username: a.Username, FullName: a.FullName,
		Email: a.Email, Phone: a.Phone, EmailVerified: a.EmailVerified,
		AvatarURL: a.AvatarURL, Location: a.Location, Bio: a.Bio,
		Birthday: a.Birthday, PasswordLoginActive: a.PasswordLoginActive,
		CreatedAt: a.CreatedAt,
	}
	if a.CountryID != 0 {
		if c, ok := s.ref.CountryByID(a.CountryID); ok {
			view.Country = countryView(c)
		}
	} else if a.Country != "" {
		if c, ok := s.ref.CountryByISO2(a.Country); ok {
			view.Country = countryView(c)
		}
	}
	return view
}

// Me returns the current session view without minting new tokens. The client
// calls this on cold start to re-sync permissions that an admin may have
// changed while the app was closed.
func (s *Service) Me(ctx context.Context, userID int64) (Access, error) {
	account, err := s.store.GetAccount(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return Access{}, errInvalidSession
	}
	if err != nil {
		return Access{}, fmt.Errorf("load account: %w", err)
	}
	grants, err := s.grants.For(ctx, userID)
	if err != nil {
		return Access{}, fmt.Errorf("resolve grants: %w", err)
	}
	return Access{
		User:              s.userView(account),
		Roles:             grants.RoleSlugs(),
		Permissions:       grants.GlobalPermissions(),
		ScopedPermissions: grants.ScopedPermissions(),
		Memberships:       grants.Contexts(),
	}, nil
}

// availableUsername probes the base name, then salted variants.
func (s *Service) availableUsername(ctx context.Context, base string) (string, error) {
	candidate := base
	for i := 0; i < 6; i++ {
		taken, err := s.store.UsernameTaken(ctx, candidate)
		if err != nil {
			return "", fmt.Errorf("username probe: %w", err)
		}
		if !taken {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s%04d", base, mrand.IntN(10000))
	}
	// Snowflake suffix is globally unique — guaranteed terminal case.
	return fmt.Sprintf("%s_%d", base, s.ids.Next()%1000000), nil
}

func newRefreshSecret() (raw string, hash []byte, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("refresh secret: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	return raw, sum[:], nil
}

func deviceKeyHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x", sum)
}

func duplicateError(constraint string) *httpx.Error {
	switch constraint {
	case "users_username_key":
		return httpx.E(http.StatusConflict, "duplicate_username", "That username is taken.")
	case "users_email_key":
		return httpx.E(http.StatusConflict, "duplicate_email", "An account with that email already exists.")
	case "users_phone_key":
		return httpx.E(http.StatusConflict, "duplicate_phone", "An account with that phone number already exists.")
	default:
		return httpx.E(http.StatusConflict, "duplicate", "That account already exists.")
	}
}

func (s *Service) applyRewards(ctx context.Context, userID int64, trigger string, roleID int16) {
	if s.store == nil || s.ids == nil || userID < 1 {
		return
	}
	s.store.ApplyRewardRules(ctx, userID, trigger, roleID, s.ids.Next)
}
