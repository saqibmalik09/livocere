package store

import (
	"context"
	"time"
)

// User mirrors the lean users row: identifiers and state only.
type User struct {
	ID        int64
	Username  string
	Email     string // empty when unset
	Phone     string // empty when unset
	Country   string
	State     int16
	CreatedAt time.Time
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

const userCols = `id, username, coalesce(email::text,''), coalesce(phone,''), coalesce(country,''), state, created_at`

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
	var u User
	err := s.pool.QueryRow(ctx,
		`SELECT `+userCols+` FROM users WHERE `+col+` = $1`, value,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Phone, &u.Country, &u.State, &u.CreatedAt)
	if noRows(err) {
		return User{}, ErrNotFound
	}
	return u, err
}

// GetUserByID fetches a user by primary key.
func (s *Store) GetUserByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx,
		`SELECT `+userCols+` FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Phone, &u.Country, &u.State, &u.CreatedAt)
	if noRows(err) {
		return User{}, ErrNotFound
	}
	return u, err
}

// NewUser holds everything created at signup, written in ONE transaction.
type NewUser struct {
	ID           int64
	Username     string
	Email        string // optional
	Phone        string // optional
	Country      string // optional ISO-3166-1 alpha-2
	FullName     string
	Location     string // optional
	PasswordHash string // empty => social-only account (credentials row skipped)
	DeviceID     int64
	// OAuth link, optional (google signup).
	OAuthProvider int16
	OAuthUID      string
	OAuthEmail    string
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
		`INSERT INTO users (id, username, email, phone, country)
		 VALUES ($1, $2, nullif($3,''), nullif($4,''), nullif($5,''))`,
		n.ID, n.Username, n.Email, n.Phone, n.Country,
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
	return tx.Commit(ctx)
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

// UsernameTaken is a fast existence probe used by username generation.
func (s *Store) UsernameTaken(ctx context.Context, username string) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM users WHERE username = $1`, username).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}
