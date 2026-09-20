package store

import (
	"context"
	"time"
)

// Code purposes.
const (
	PurposeEmailVerify   int16 = 1
	PurposePasswordReset int16 = 2
)

// Code channels.
const (
	ChannelEmail int16 = 1
	ChannelSMS   int16 = 2
)

// AuthCode is one issued verification/reset code. CodeHash is sha256 of the
// digits — the code itself is never stored, so a dump of this table cannot be
// replayed to take over an account.
type AuthCode struct {
	ID        int64
	UserID    int64
	Purpose   int16
	Channel   int16
	SentTo    string
	CodeHash  []byte
	Attempts  int16
	ExpiresAt time.Time
	CreatedAt time.Time
}

// CreateAuthCode invalidates any live code for the same purpose and issues a
// new one, in one transaction. Only one code per purpose can ever be live, so
// a user who taps "resend" three times is not left with three valid codes.
func (s *Store) CreateAuthCode(ctx context.Context, c AuthCode) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`UPDATE auth_codes SET used_at = now()
		 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
		c.UserID, c.Purpose,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO auth_codes (id, user_id, purpose, channel, sent_to, code_hash, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		c.ID, c.UserID, c.Purpose, c.Channel, c.SentTo, c.CodeHash, c.ExpiresAt,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LiveAuthCode returns the newest unused code for a purpose. ErrNotFound means
// there is nothing to verify or to rate-limit against.
func (s *Store) LiveAuthCode(ctx context.Context, userID int64, purpose int16) (AuthCode, error) {
	var c AuthCode
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, purpose, channel, sent_to, code_hash, attempts, expires_at, created_at
		 FROM auth_codes
		 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL
		 ORDER BY id DESC LIMIT 1`,
		userID, purpose,
	).Scan(&c.ID, &c.UserID, &c.Purpose, &c.Channel, &c.SentTo, &c.CodeHash,
		&c.Attempts, &c.ExpiresAt, &c.CreatedAt)
	if noRows(err) {
		return AuthCode{}, ErrNotFound
	}
	return c, err
}

// BumpAuthCodeAttempts records a wrong guess and returns the new count, so a
// caller can burn the code after N failures without a second round trip.
func (s *Store) BumpAuthCodeAttempts(ctx context.Context, id int64) (int16, error) {
	var attempts int16
	err := s.pool.QueryRow(ctx,
		`UPDATE auth_codes SET attempts = attempts + 1 WHERE id = $1 RETURNING attempts`, id,
	).Scan(&attempts)
	return attempts, err
}

// ConsumeAuthCode marks a code used. It returns ErrNotFound if another request
// already consumed it, which makes verification single-use under concurrency.
func (s *Store) ConsumeAuthCode(ctx context.Context, id int64) error {
	var consumed int64
	err := s.pool.QueryRow(ctx,
		`UPDATE auth_codes SET used_at = now()
		 WHERE id = $1 AND used_at IS NULL RETURNING id`, id,
	).Scan(&consumed)
	if noRows(err) {
		return ErrNotFound
	}
	return err
}

// BurnAuthCode invalidates a code after too many wrong guesses.
func (s *Store) BurnAuthCode(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE auth_codes SET used_at = now() WHERE id = $1`, id)
	return err
}
