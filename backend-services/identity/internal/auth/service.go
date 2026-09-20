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
	"strings"
	"time"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
	"xani.dev/pkg/password"
	"xani.dev/pkg/snowflake"
	"xani.dev/pkg/tokens"
)

// RefreshTTL is the sliding refresh-token lifetime.
const RefreshTTL = 60 * 24 * time.Hour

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
	attempts *store.AttemptLogger
	ids      *snowflake.Generator
	issuer   *tokens.Issuer
	verifier *tokens.Verifier
	google   GoogleVerifier
	cell     int
}

// New builds the service.
func New(s *store.Store, cache *settings.Cache, attempts *store.AttemptLogger, ids *snowflake.Generator, issuer *tokens.Issuer, google GoogleVerifier, cell int) *Service {
	return &Service{
		store:    s,
		settings: cache,
		attempts: attempts,
		ids:      ids,
		issuer:   issuer,
		verifier: issuer.Verifier(),
		google:   google,
		cell:     cell,
	}
}

// DeviceInfo is what the client reports about the physical device.
type DeviceInfo struct {
	Key      string // stable client-generated install/device id
	Platform int16
	Model    string
}

// Session is the result of a successful signup/login/refresh.
type Session struct {
	UserID        int64     `json:"user_id,string"`
	Username      string    `json:"username"`
	Created       bool      `json:"created,omitempty"` // true when google auth created the account
	AccessToken   string    `json:"access_token"`
	AccessExpires time.Time `json:"access_expires"`
	RefreshToken  string    `json:"refresh_token"`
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
	in.Country = strings.ToUpper(strings.TrimSpace(in.Country))
	switch {
	case in.FullName == "" || len(in.FullName) > 80:
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_full_name", "Enter your full name (max 80 characters).")
	case !ValidUsername(in.Username):
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_username", "Username must be 3-30 letters, numbers, dots or underscores.")
	case !ValidEmail(in.Email):
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
	case !ValidCountry(in.Country):
		return Session{}, httpx.E(http.StatusBadRequest, "invalid_country", "Country must be a 2-letter code.")
	}
	if err := password.CheckPolicy(in.Password); err != nil {
		return Session{}, httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}

	deviceID, err := s.registerDevice(ctx, in.Device)
	if err != nil {
		return Session{}, err
	}
	if failed, err := s.enforceSignupGates(ctx, deviceID, in.Device.Key, in.Email, in.Country, func(o int16, m string) { log(deviceID, 0, o, m) }); err != nil || failed != nil {
		if failed != nil {
			return Session{}, failed
		}
		return Session{}, err
	}

	hash, err := password.Hash(in.Password)
	if err != nil {
		return Session{}, fmt.Errorf("hash: %w", err)
	}
	userID := s.ids.Next()
	err = s.store.CreateUser(ctx, store.NewUser{
		ID: userID, Username: in.Username, Email: in.Email, Country: in.Country,
		FullName: in.FullName, Location: in.Location, PasswordHash: hash, DeviceID: deviceID,
	})
	if err != nil {
		if constraint, ok := store.UniqueViolation(err); ok {
			log(deviceID, 0, store.OutcomeDuplicate, constraint)
			return Session{}, duplicateError(constraint)
		}
		return Session{}, fmt.Errorf("create user: %w", err)
	}

	log(deviceID, userID, store.OutcomeOK, "account created")
	return s.issueSession(ctx, userID, in.Username, deviceID, false)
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
	return s.issueSession(ctx, user.ID, user.Username, deviceID, false)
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
		return s.issueSession(ctx, user.ID, user.Username, deviceID, false)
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
			return s.issueSession(ctx, user.ID, user.Username, deviceID, false)
		}
	}

	// New account.
	if !s.settings.SignupEnabled() {
		return Session{}, httpx.E(http.StatusServiceUnavailable, "feature_disabled", "Signup is temporarily unavailable.")
	}
	country := strings.ToUpper(strings.TrimSpace(in.Country))
	if !ValidCountry(country) {
		country = ""
	}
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
	newID := s.ids.Next()
	email := ""
	if claims.EmailVerified {
		email = strings.ToLower(claims.Email)
	}
	err = s.store.CreateUser(ctx, store.NewUser{
		ID: newID, Username: username, Email: email, Country: country,
		FullName: strings.TrimSpace(claims.Name), DeviceID: deviceID,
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
	return s.issueSession(ctx, newID, username, deviceID, true)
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
	err = s.store.RotateRefreshToken(ctx, tok.ID, newID, tok.FamilyID, tok.UserID, tok.DeviceID, newHash, time.Now().Add(RefreshTTL))
	if errors.Is(err, store.ErrNotFound) {
		log(store.OutcomeTokenReuse, "rotation race; family revoked")
		_ = s.store.RevokeFamily(ctx, tok.FamilyID)
		return Session{}, errInvalidSession
	}
	if err != nil {
		return Session{}, fmt.Errorf("rotate: %w", err)
	}

	access, err := s.issuer.Issue(tok.UserID, tok.DeviceID, s.cell, time.Now())
	if err != nil {
		return Session{}, fmt.Errorf("issue access: %w", err)
	}
	log(store.OutcomeOK, "refreshed")
	return Session{
		UserID: tok.UserID, Username: user.Username,
		AccessToken: access, AccessExpires: time.Now().Add(tokens.AccessTTL),
		RefreshToken: newRaw,
	}, nil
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

func (s *Service) issueSession(ctx context.Context, userID int64, username string, deviceID int64, created bool) (Session, error) {
	raw, hash, err := newRefreshSecret()
	if err != nil {
		return Session{}, err
	}
	id := s.ids.Next()
	if err := s.store.CreateRefreshToken(ctx, id, id, userID, deviceID, hash, time.Now().Add(RefreshTTL)); err != nil {
		return Session{}, fmt.Errorf("refresh create: %w", err)
	}
	access, err := s.issuer.Issue(userID, deviceID, s.cell, time.Now())
	if err != nil {
		return Session{}, fmt.Errorf("issue access: %w", err)
	}
	return Session{
		UserID: userID, Username: username, Created: created,
		AccessToken: access, AccessExpires: time.Now().Add(tokens.AccessTTL),
		RefreshToken: raw,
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
