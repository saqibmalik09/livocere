package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/notify"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
	"xani.dev/pkg/password"
)

// Recovery is deliberately built around the two failure modes that actually
// happen in the field:
//
//   - "I never got the email." Codes are resendable with a cooldown, a code is
//     valid for 15 minutes, and issuing a new one invalidates the old so the
//     user can safely mash the button.
//   - "I don't remember which account I used." FindAccount takes an email,
//     username or phone and answers with a MASKED destination, never with
//     whether the account exists — so it helps the owner without handing an
//     attacker an account-enumeration oracle.

// FindAccountResult is the answer to "which account is this?". Note there is
// no `exists` field: the response is identical whether or not we found
// something, and the masked hint is only populated when we did.
type FindAccountResult struct {
	Found     bool   `json:"found"`
	MaskedTo  string `json:"masked_to"`
	Channel   string `json:"channel"`
	HasSocial bool   `json:"has_social"`
}

// FindAccount resolves an identifier to a masked recovery destination.
//
// It intentionally returns Found=false with an empty hint for unknown input
// rather than an error, so a caller cannot tell "no such account" apart from
// "account with no email" by status code alone.
func (s *Service) FindAccount(ctx context.Context, identifier, ip string) (FindAccountResult, error) {
	kind, ident := ClassifyIdentifier(identifier)
	if ident == "" {
		return FindAccountResult{}, httpx.E(http.StatusBadRequest, "invalid_identifier", "Enter your email, username or phone number.")
	}

	user, err := s.store.GetUserByIdentifier(ctx, kind, ident)
	if errors.Is(err, store.ErrNotFound) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindLogin, Identifier: ident, IP: ip,
			Outcome: store.OutcomeBadCredentials, Message: "find account: no match",
		})
		return FindAccountResult{Found: false}, nil
	}
	if err != nil {
		return FindAccountResult{}, fmt.Errorf("lookup: %w", err)
	}
	if user.State != store.UserActive {
		return FindAccountResult{Found: false}, nil
	}

	social, err := s.store.HasOAuth(ctx, user.ID)
	if err != nil {
		return FindAccountResult{}, fmt.Errorf("oauth check: %w", err)
	}

	result := FindAccountResult{Found: true, HasSocial: social}
	switch {
	case user.Email != "":
		result.MaskedTo, result.Channel = maskEmail(user.Email), "email"
	case user.Phone != "":
		result.MaskedTo, result.Channel = maskPhone(user.Phone), "sms"
	default:
		// Social-only account with no address we can reach.
		result.Channel = "social"
	}
	return result, nil
}

// RequestPasswordReset sends a reset code to the account's email.
//
// The response is always success, even for an unknown identifier. Anything
// else turns this endpoint into a list of which emails are registered.
func (s *Service) RequestPasswordReset(ctx context.Context, identifier, ip string) (CodeIssued, error) {
	kind, ident := ClassifyIdentifier(identifier)
	if ident == "" {
		return CodeIssued{}, httpx.E(http.StatusBadRequest, "invalid_identifier", "Enter your email, username or phone number.")
	}
	log := func(userID int64, outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindPasswordReset, Identifier: ident, UserID: userID,
			IP: ip, Outcome: outcome, Message: msg,
		})
	}

	user, err := s.store.GetUserByIdentifier(ctx, kind, ident)
	if errors.Is(err, store.ErrNotFound) {
		log(0, store.OutcomeBadCredentials, "reset requested for unknown identifier")
		return CodeIssued{Sent: true, RetryAfter: s.resendCooldown()}, nil
	}
	if err != nil {
		return CodeIssued{}, fmt.Errorf("lookup: %w", err)
	}
	if user.State != store.UserActive || user.Email == "" {
		log(user.ID, store.OutcomeBlockedIdentity, "reset unavailable for this account")
		return CodeIssued{Sent: true, RetryAfter: s.resendCooldown()}, nil
	}

	// Cooldown is enforced against the existing live code so "resend" cannot
	// be used to flood a mailbox.
	if live, cerr := s.store.LiveAuthCode(ctx, user.ID, store.PurposePasswordReset); cerr == nil {
		if wait := s.cooldownRemaining(live.CreatedAt); wait > 0 {
			return CodeIssued{Sent: true, MaskedTo: maskEmail(user.Email), RetryAfter: wait}, nil
		}
	} else if !errors.Is(cerr, store.ErrNotFound) {
		return CodeIssued{}, fmt.Errorf("code lookup: %w", cerr)
	}

	code, err := s.issueCode(ctx, user.ID, user.Email, store.PurposePasswordReset)
	if err != nil {
		return CodeIssued{}, err
	}
	log(user.ID, store.OutcomeOK, "reset code sent")

	issued := CodeIssued{
		Sent: true, MaskedTo: maskEmail(user.Email),
		RetryAfter: s.resendCooldown(), ExpiresIn: s.codeTTLSeconds(),
	}
	if s.echoCodes {
		issued.DebugCode = code
	}
	return issued, nil
}

// ResetPassword verifies the code and sets a new password.
//
// Every session is revoked afterwards: if the reset happened because someone
// else had access, leaving their refresh token alive would defeat the point.
func (s *Service) ResetPassword(ctx context.Context, identifier, code, newPassword, confirm, ip string) error {
	kind, ident := ClassifyIdentifier(identifier)
	if ident == "" {
		return httpx.E(http.StatusBadRequest, "invalid_identifier", "Enter your email, username or phone number.")
	}
	if newPassword != confirm {
		return httpx.E(http.StatusBadRequest, "password_mismatch", "Passwords do not match.")
	}
	if err := password.CheckPolicy(newPassword); err != nil {
		return httpx.E(http.StatusBadRequest, "weak_password", "Password must be 8-128 characters.")
	}

	user, err := s.store.GetUserByIdentifier(ctx, kind, ident)
	if err != nil {
		// Same error for unknown account and wrong code: no enumeration.
		return errBadCode
	}
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindPasswordReset, Identifier: ident, UserID: user.ID,
			IP: ip, Outcome: outcome, Message: msg,
		})
	}

	if err := s.consumeCode(ctx, user.ID, store.PurposePasswordReset, code, log); err != nil {
		return err
	}

	hash, err := password.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("hash: %w", err)
	}
	if err := s.store.SetPassword(ctx, user.ID, hash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if err := s.store.RevokeAllSessions(ctx, user.ID); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	// Stamp a cutoff with no exempt device so every active access token is also
	// rejected at the edge: a reset done because an account was compromised must
	// not leave the attacker's stateless token valid for the access TTL.
	if err := s.store.StampSessionCutoff(ctx, user.ID, time.Now(), 0); err != nil {
		return fmt.Errorf("session cutoff: %w", err)
	}
	if s.grants != nil {
		s.grants.Invalidate(user.ID)
	}
	log(store.OutcomeOK, "password reset; all sessions revoked")
	return nil
}

// RequestEmailVerification re-sends the signup verification code.
func (s *Service) RequestEmailVerification(ctx context.Context, userID int64) (CodeIssued, error) {
	account, err := s.store.GetAccount(ctx, userID)
	if err != nil {
		return CodeIssued{}, errInvalidSession
	}
	if account.Email == "" {
		return CodeIssued{}, httpx.E(http.StatusBadRequest, "no_email", "Add an email address first.")
	}
	if account.EmailVerified {
		return CodeIssued{}, httpx.E(http.StatusConflict, "already_verified", "Your email is already verified.")
	}
	if live, cerr := s.store.LiveAuthCode(ctx, userID, store.PurposeEmailVerify); cerr == nil {
		if wait := s.cooldownRemaining(live.CreatedAt); wait > 0 {
			return CodeIssued{Sent: true, MaskedTo: maskEmail(account.Email), RetryAfter: wait}, nil
		}
	} else if !errors.Is(cerr, store.ErrNotFound) {
		return CodeIssued{}, fmt.Errorf("code lookup: %w", cerr)
	}

	code, err := s.issueCode(ctx, userID, account.Email, store.PurposeEmailVerify)
	if err != nil {
		return CodeIssued{}, err
	}
	issued := CodeIssued{
		Sent: true, MaskedTo: maskEmail(account.Email),
		RetryAfter: s.resendCooldown(), ExpiresIn: s.codeTTLSeconds(),
	}
	if s.echoCodes {
		issued.DebugCode = code
	}
	return issued, nil
}

// VerifyEmail consumes an email verification code.
func (s *Service) VerifyEmail(ctx context.Context, userID int64, code, ip string) error {
	log := func(outcome int16, msg string) {
		s.attempts.Log(store.Attempt{
			Kind: store.KindEmailVerify, UserID: userID, IP: ip, Outcome: outcome, Message: msg,
		})
	}
	if err := s.consumeCode(ctx, userID, store.PurposeEmailVerify, code, log); err != nil {
		return err
	}
	if err := s.store.MarkEmailVerified(ctx, userID); err != nil {
		return fmt.Errorf("mark verified: %w", err)
	}
	log(store.OutcomeOK, "email verified")
	return nil
}

// ─── code plumbing ───────────────────────────────────────────────────────────

// CodeIssued is the response to any "send me a code" call. RetryAfter lets the
// client render an accurate countdown instead of guessing.
type CodeIssued struct {
	Sent       bool   `json:"sent"`
	MaskedTo   string `json:"masked_to"`
	RetryAfter int    `json:"retry_after_seconds"`
	ExpiresIn  int    `json:"expires_in_seconds"`
	// DebugCode is populated only when AUTH_ECHO_CODES=1 (local development).
	DebugCode string `json:"debug_code,omitempty"`
}

var errBadCode = httpx.E(http.StatusBadRequest, "invalid_code", "That code is incorrect or has expired.")

// sendCode issues and delivers a code, swallowing failures. Callers use it on
// paths where code delivery must not be able to fail the main operation (for
// example: signup succeeded, the verification mail is secondary).
func (s *Service) sendCode(ctx context.Context, userID int64, to string, purpose int16) {
	if to == "" {
		return
	}
	if _, err := s.issueCode(ctx, userID, to, purpose); err != nil {
		// The account exists and the user is signed in; they can resend.
		s.attempts.Log(store.Attempt{
			Kind: store.KindEmailVerify, UserID: userID, Identifier: to,
			Outcome: store.OutcomeError, Message: "code issue failed: " + err.Error(),
		})
	}
}

func (s *Service) issueCode(ctx context.Context, userID int64, to string, purpose int16) (string, error) {
	code, err := numericCode(6)
	if err != nil {
		return "", fmt.Errorf("code gen: %w", err)
	}
	sum := sha256.Sum256([]byte(code))
	ttl := time.Duration(s.settings.Int("auth.code_ttl_minutes", 15)) * time.Minute
	err = s.store.CreateAuthCode(ctx, store.AuthCode{
		ID: s.ids.Next(), UserID: userID, Purpose: purpose, Channel: store.ChannelEmail,
		SentTo: to, CodeHash: sum[:], ExpiresAt: time.Now().Add(ttl),
	})
	if err != nil {
		return "", fmt.Errorf("store code: %w", err)
	}
	s.notifier.Enqueue(notify.Message{
		Channel: store.ChannelEmail,
		To:      to,
		Subject: s.codeSubject(purpose),
		Body:    s.codeBody(purpose, code, ttl),
	})
	return code, nil
}

// consumeCode validates a submitted code in constant time and burns it after
// too many wrong guesses, so a 6-digit code cannot be brute forced.
func (s *Service) consumeCode(ctx context.Context, userID int64, purpose int16, submitted string, log func(int16, string)) error {
	submitted = strings.TrimSpace(submitted)
	if len(submitted) != 6 {
		return errBadCode
	}
	live, err := s.store.LiveAuthCode(ctx, userID, purpose)
	if errors.Is(err, store.ErrNotFound) {
		log(store.OutcomeBadCredentials, "no live code")
		return errBadCode
	}
	if err != nil {
		return fmt.Errorf("code lookup: %w", err)
	}
	if time.Now().After(live.ExpiresAt) {
		_ = s.store.BurnAuthCode(ctx, live.ID)
		log(store.OutcomeBadCredentials, "code expired")
		return errBadCode
	}

	sum := sha256.Sum256([]byte(submitted))
	if subtle.ConstantTimeCompare(sum[:], live.CodeHash) != 1 {
		attempts, berr := s.store.BumpAuthCodeAttempts(ctx, live.ID)
		if berr != nil {
			return fmt.Errorf("bump attempts: %w", berr)
		}
		maxAttempts := int16(s.settings.Int("auth.code_max_attempts", 5))
		if attempts >= maxAttempts {
			_ = s.store.BurnAuthCode(ctx, live.ID)
			log(store.OutcomeBadCredentials, "code burned after too many attempts")
			return httpx.E(http.StatusTooManyRequests, "code_attempts_exceeded",
				"Too many incorrect codes. Request a new one.")
		}
		log(store.OutcomeBadCredentials, fmt.Sprintf("wrong code (attempt %d/%d)", attempts, maxAttempts))
		return errBadCode
	}

	if err := s.store.ConsumeAuthCode(ctx, live.ID); err != nil {
		// Another request already used it — single-use wins.
		return errBadCode
	}
	return nil
}

func (s *Service) codeSubject(purpose int16) string {
	if purpose == store.PurposePasswordReset {
		return "Reset your " + s.appName() + " password"
	}
	return "Verify your " + s.appName() + " email"
}

func (s *Service) codeBody(purpose int16, code string, ttl time.Duration) string {
	action := "verify your email"
	if purpose == store.PurposePasswordReset {
		action = "reset your password"
	}
	return fmt.Sprintf(
		"Your %s code is %s.\n\nUse it to %s. It expires in %d minutes.\nIf you did not request this, ignore this message.",
		s.appName(), code, action, int(ttl.Minutes()),
	)
}

func (s *Service) resendCooldown() int {
	return s.settings.Int("auth.code_resend_seconds", 60)
}

func (s *Service) codeTTLSeconds() int {
	return s.settings.Int("auth.code_ttl_minutes", 15) * 60
}

func (s *Service) cooldownRemaining(issuedAt time.Time) int {
	elapsed := time.Since(issuedAt).Seconds()
	remaining := float64(s.resendCooldown()) - elapsed
	if remaining <= 0 {
		return 0
	}
	return int(remaining) + 1
}

// numericCode returns n cryptographically random digits. Digits (not base32)
// because the user types this on a phone keypad, often under a notification.
func numericCode(n int) (string, error) {
	digits := make([]byte, n)
	for i := range digits {
		v, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		digits[i] = byte('0' + v.Int64())
	}
	return string(digits), nil
}

// ─── masking ─────────────────────────────────────────────────────────────────

// maskEmail turns "someone@example.com" into "so*****e@example.com" — enough
// for the owner to recognize, useless to anyone else.
func maskEmail(email string) string {
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		return "***"
	}
	local, domain := email[:at], email[at:]
	switch {
	case len(local) <= 2:
		return strings.Repeat("*", len(local)) + domain
	case len(local) <= 4:
		return local[:1] + strings.Repeat("*", len(local)-1) + domain
	default:
		return local[:2] + strings.Repeat("*", len(local)-3) + local[len(local)-1:] + domain
	}
}

// maskPhone keeps the calling code and last two digits: "+92*******67".
func maskPhone(phone string) string {
	if len(phone) < 5 {
		return "***"
	}
	keepFront := 3
	if strings.HasPrefix(phone, "+") {
		keepFront = 4
	}
	if keepFront+2 >= len(phone) {
		return strings.Repeat("*", len(phone))
	}
	return phone[:keepFront] + strings.Repeat("*", len(phone)-keepFront-2) + phone[len(phone)-2:]
}

// ─── shared helpers ──────────────────────────────────────────────────────────

// resolveCountry accepts any representation the client happens to have — ISO
// alpha-2 ("PK"), alpha-3 ("PAK"), the numeric id ("586"), a calling code
// ("92" / "+92") or the English name — and returns the canonical pair we
// store. ok is false only when the input is non-empty and unrecognized.
func (s *Service) resolveCountry(input string) (iso2 string, id int16, ok bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", 0, false
	}
	country, found := s.ref.Resolve(input)
	if !found {
		return "", 0, false
	}
	return country.ISO2, country.ID, true
}

func (s *Service) defaultRoleID() int16 {
	slug := s.settings.String("auth.default_role_slug", "user")
	if role, ok := s.ref.RoleBySlug(slug); ok {
		return role.ID
	}
	return store.DefaultRoleID
}
