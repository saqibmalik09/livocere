package store

import (
	"context"
	"fmt"
	"time"
)

// User mirrors the lean users row: identifiers and state only.
type User struct {
	ID            int64
	Username      string
	Email         string // empty when unset
	Phone         string // empty when unset
	Country       string // denormalized ISO alpha-2, read on every ban check
	CountryID     int16  // ISO numeric id, join key for display
	State         int16
	EmailVerified bool
	PhoneVerified bool
	CreatedAt     time.Time
}

// User states.
const (
	UserActive  int16 = 1
	UserBanned  int16 = 2
	UserDeleted int16 = 3
)

// IdentifierKind classifies a login identifier.
type IdentifierKind int

// Identifier kinds.
const (
	ByUsername IdentifierKind = iota
	ByEmail
	ByPhone
)

const userCols = `id, username, coalesce(email::text,''), coalesce(phone,''),
	coalesce(country,''), coalesce(country_id,0), state,
	email_verified_at IS NOT NULL, phone_verified_at IS NOT NULL, created_at`

func scanUser(row interface {
	Scan(dest ...any) error
}) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.Phone, &u.Country, &u.CountryID,
		&u.State, &u.EmailVerified, &u.PhoneVerified, &u.CreatedAt)
	if noRows(err) {
		return User{}, ErrNotFound
	}
	return u, err
}

// GetUserByIdentifier resolves a user by username, email, or phone — each a
// single unique-index lookup.
func (s *Store) GetUserByIdentifier(ctx context.Context, kind IdentifierKind, value string) (User, error) {
	col := "username"
	switch kind {
	case ByEmail:
		col = "email"
	case ByPhone:
		col = "phone"
	}
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE `+col+` = $1`, value))
}

// GetUserByID fetches a user by primary key.
func (s *Store) GetUserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(s.pool.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

// Account is the /v1/auth/me payload: user row joined to its profile in one
// query. Never two round trips for one screen.
type Account struct {
	User
	FullName            string
	Location            string
	AvatarURL           string
	Bio                 string
	Birthday            string // YYYY-MM-DD, empty when unset
	PasswordLoginActive bool   // credentials row present — email/username login works
}

// GetAccount reads the user + profile in a single indexed join.
func (s *Store) GetAccount(ctx context.Context, id int64) (Account, error) {
	var a Account
	var birthday *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, coalesce(u.email::text,''), coalesce(u.phone,''),
		        coalesce(u.country,''), coalesce(u.country_id,0), u.state,
		        u.email_verified_at IS NOT NULL, u.phone_verified_at IS NOT NULL, u.created_at,
		        coalesce(p.full_name,''), coalesce(p.location,''),
		        coalesce(p.avatar_url,''), coalesce(p.bio,''), p.birthday,
		        EXISTS (SELECT 1 FROM credentials c WHERE c.user_id = u.id)
		 FROM users u
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE u.id = $1`, id,
	).Scan(&a.ID, &a.Username, &a.Email, &a.Phone, &a.Country, &a.CountryID, &a.State,
		&a.EmailVerified, &a.PhoneVerified, &a.CreatedAt,
		&a.FullName, &a.Location, &a.AvatarURL, &a.Bio, &birthday,
		&a.PasswordLoginActive)
	if noRows(err) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, err
	}
	if birthday != nil {
		a.Birthday = birthday.Format("2006-01-02")
	}
	return a, nil
}

// MarkEmailVerified is idempotent.
func (s *Store) MarkEmailVerified(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET email_verified_at = now()
		 WHERE id = $1 AND email_verified_at IS NULL`, userID)
	return err
}

// SetCountry updates both the denormalized iso2 and the FK together so they
// can never disagree.
func (s *Store) SetCountry(ctx context.Context, userID int64, iso2 string, countryID int16) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users SET country = $2, country_id = $3 WHERE id = $1`,
		userID, iso2, countryID)
	return err
}

// NewUser holds everything created at signup, written in ONE transaction.
type NewUser struct {
	ID           int64
	Username     string
	Email        string // optional
	Phone        string // optional
	Country      string // optional ISO-3166-1 alpha-2, e.g. "PK"
	CountryID    int16  // optional ISO numeric id, e.g. 586
	FullName     string
	Location     string // optional
	PasswordHash string // empty => social-only account (credentials row skipped)
	DeviceID     int64
	// EmailVerified is true only when the provider already proved it (Google),
	// never on self-declared email signup.
	EmailVerified bool
	// RoleID is the role granted at global scope on creation.
	RoleID int16
	// OAuth link, optional (google signup).
	OAuthProvider int16
	OAuthUID      string
	OAuthEmail    string
}

// NextRegistrationID hands out the short, human-friendly id a new signup
// carries (7 digits, from the user_short_ids sequence). An error — the
// range spent, or the read failing — sends the caller to the wide
// generator; registration never waits on this nicety.
func (s *Store) NextRegistrationID(ctx context.Context) (int64, error) {
	var id int64
	if err := s.pool.QueryRow(ctx, `SELECT nextval('user_short_ids')`).Scan(&id); err != nil {
		return 0, err
	}
	if id > 9_999_999 {
		return 0, fmt.Errorf("short user ids exhausted at %d", id)
	}
	return id, nil
}

// CreateUser inserts users + profiles (+credentials) (+oauth) + user_devices
// atomically. Anything heavier (wallet, recsys seeds, notifications) is an
// event projection elsewhere — signup stays thin.
func (s *Store) CreateUser(ctx context.Context, n NewUser) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`INSERT INTO users (id, username, email, phone, country, country_id, email_verified_at)
		 VALUES ($1, $2, nullif($3,''), nullif($4,''), nullif($5,''), nullif($6,0)::smallint,
		         CASE WHEN $7 THEN now() ELSE NULL END)`,
		n.ID, n.Username, n.Email, n.Phone, n.Country, n.CountryID, n.EmailVerified,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO profiles (user_id, full_name, location) VALUES ($1, $2, nullif($3,''))`,
		n.ID, n.FullName, n.Location,
	); err != nil {
		return err
	}
	if n.PasswordHash != "" {
		if _, err := tx.Exec(ctx,
			`INSERT INTO credentials (user_id, password_hash) VALUES ($1, $2)`,
			n.ID, n.PasswordHash,
		); err != nil {
			return err
		}
	}
	if n.OAuthUID != "" {
		if _, err := tx.Exec(ctx,
			`INSERT INTO oauth_identities (provider, provider_uid, user_id, email)
			 VALUES ($1, $2, $3, nullif($4,''))`,
			n.OAuthProvider, n.OAuthUID, n.ID, n.OAuthEmail,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_devices (device_id, user_id) VALUES ($1, $2)`,
		n.DeviceID, n.ID,
	); err != nil {
		return err
	}
	// The base "user" role is part of the same transaction: every account holds
	// it from the moment they register. RoleID overrides the default only when
	// auth.default_role_slug points elsewhere; zero falls back to User (id 1).
	roleID := n.RoleID
	if roleID == 0 {
		roleID = DefaultRoleID
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id, scope_type, scope_id) VALUES ($1, $2, $3, 0)
		 ON CONFLICT DO NOTHING`,
		n.ID, roleID, ScopeGlobal,
	); err != nil {
		return err
	}
	// Guarantee the User role is always present even if RoleID was overridden.
	if roleID != DefaultRoleID {
		if _, err := tx.Exec(ctx,
			`INSERT INTO user_roles (user_id, role_id, scope_type, scope_id) VALUES ($1, $2, $3, 0)
			 ON CONFLICT DO NOTHING`,
			n.ID, DefaultRoleID, ScopeGlobal,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// SetPassword replaces (or creates) the password credential. Used by password
// reset; revoking the account's sessions is the caller's job so a stolen
// session cannot survive a reset.
func (s *Store) SetPassword(ctx context.Context, userID int64, hash string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO credentials (user_id, password_hash) VALUES ($1, $2)
		 ON CONFLICT (user_id) DO UPDATE SET password_hash = EXCLUDED.password_hash`,
		userID, hash,
	)
	return err
}

// RevokeAllSessions kills every refresh family for an account (password reset,
// forced sign-out, ban).
func (s *Store) RevokeAllSessions(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

// RevokeSessionsExceptDevice kills every refresh family for an account except
// the given device's. A self-service password change uses this so the device
// that performed the change keeps its session while every other device is
// signed out.
func (s *Store) RevokeSessionsExceptDevice(ctx context.Context, userID, keepDeviceID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE user_id = $1 AND device_id <> $2 AND revoked_at IS NULL`,
		userID, keepDeviceID)
	return err
}

// SessionCutoff returns the "tokens issued before this instant are invalid"
// stamp plus the one device exempt from it (0 = none). A zero time means no
// cutoff is in force. Read on the auth hot path through the cached grants
// engine, never per request directly.
func (s *Store) SessionCutoff(ctx context.Context, userID int64) (time.Time, int64, error) {
	var after *time.Time
	var exceptDevice int64
	err := s.pool.QueryRow(ctx,
		`SELECT sessions_valid_after, sessions_valid_except_device FROM users WHERE id = $1`,
		userID,
	).Scan(&after, &exceptDevice)
	if noRows(err) {
		return time.Time{}, 0, ErrNotFound
	}
	if err != nil {
		return time.Time{}, 0, err
	}
	if after == nil {
		return time.Time{}, exceptDevice, nil
	}
	return *after, exceptDevice, nil
}

// StampSessionCutoff invalidates every access token for the account issued
// before `after`, except ones from `exceptDevice` (0 = no exemption). Paired
// with a refresh revoke, this is how a password change signs out other devices
// within the grants cache TTL instead of waiting out the access-token lifetime.
func (s *Store) StampSessionCutoff(ctx context.Context, userID int64, after time.Time, exceptDevice int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE users
		 SET sessions_valid_after = $2, sessions_valid_except_device = $3, updated_at = now()
		 WHERE id = $1`,
		userID, after, exceptDevice)
	return err
}

// GetPasswordHash returns the credential hash; ErrNotFound means password
// login is not activated for this account.
func (s *Store) GetPasswordHash(ctx context.Context, userID int64) (string, error) {
	var hash string
	err := s.pool.QueryRow(ctx,
		`SELECT password_hash FROM credentials WHERE user_id = $1`, userID,
	).Scan(&hash)
	if noRows(err) {
		return "", ErrNotFound
	}
	return hash, err
}

// ActivatePassword inserts the credentials row; fails on conflict if already active.
func (s *Store) ActivatePassword(ctx context.Context, userID int64, hash string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO credentials (user_id, password_hash) VALUES ($1, $2)`,
		userID, hash,
	)
	return err
}

// UpdateSocialProfile writes display name, username and birthday for a social
// onboarding completion. Username conflicts with other accounts return a unique
// violation the service maps to a friendly error.
func (s *Store) UpdateSocialProfile(ctx context.Context, userID int64, username, fullName string, birthday *time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`UPDATE users SET username = $2, updated_at = now() WHERE id = $1`,
		userID, username,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE profiles SET full_name = $2, birthday = $3, updated_at = now() WHERE user_id = $1`,
		userID, fullName, birthday,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UsernameTaken is a fast existence probe used by username generation.
func (s *Store) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM users WHERE username = $1`, username).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

// UsernameTakenByOther is true when another account already owns the username.
func (s *Store) UsernameTakenByOther(ctx context.Context, username string, userID int64) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM users WHERE username = $1 AND id <> $2`, username, userID,
	).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}
