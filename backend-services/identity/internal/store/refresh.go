package store

import (
	"context"
	"time"
)

// RefreshToken is one link in a rotating session family.
type RefreshToken struct {
	ID        int64
	FamilyID  int64
	UserID    int64
	DeviceID  int64
	ExpiresAt time.Time
	RotatedTo int64 // 0 when current
	RevokedAt time.Time
}

// CreateRefreshToken starts a family (familyID == id for the first token) or
// extends one during rotation.
func (s *Store) CreateRefreshToken(ctx context.Context, id, familyID, userID, deviceID int64, tokenHash []byte, expires time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO refresh_tokens (id, family_id, user_id, device_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		id, familyID, userID, deviceID, tokenHash, expires,
	)
	return err
}

// GetRefreshToken looks a token up by hash (unique index).
func (s *Store) GetRefreshToken(ctx context.Context, tokenHash []byte) (RefreshToken, error) {
	var t RefreshToken
	var rotatedTo *int64
	var revokedAt *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT id, family_id, user_id, device_id, expires_at, rotated_to, revoked_at
		 FROM refresh_tokens WHERE token_hash = $1`,
		tokenHash,
	).Scan(&t.ID, &t.FamilyID, &t.UserID, &t.DeviceID, &t.ExpiresAt, &rotatedTo, &revokedAt)
	if noRows(err) {
		return RefreshToken{}, ErrNotFound
	}
	if err != nil {
		return RefreshToken{}, err
	}
	if rotatedTo != nil {
		t.RotatedTo = *rotatedTo
	}
	if revokedAt != nil {
		t.RevokedAt = *revokedAt
	}
	return t, nil
}

// RotateRefreshToken atomically marks the old token rotated and inserts its
// successor. The unique hash index makes double-rotation race-safe.
func (s *Store) RotateRefreshToken(ctx context.Context, oldID, newID, familyID, userID, deviceID int64, newHash []byte, expires time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET rotated_to = $2
		 WHERE id = $1 AND rotated_to IS NULL AND revoked_at IS NULL`,
		oldID, newID,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound // lost the race: treat as reuse upstream
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO refresh_tokens (id, family_id, user_id, device_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		newID, familyID, userID, deviceID, newHash, expires,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RevokeFamily kills every live token in a session family (logout, theft).
func (s *Store) RevokeFamily(ctx context.Context, familyID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE family_id = $1 AND revoked_at IS NULL`,
		familyID,
	)
	return err
}
