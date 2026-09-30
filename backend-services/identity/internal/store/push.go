package store

import (
	"context"
	"fmt"
)

// PushToken is one device's FCM registration.
type PushToken struct {
	DeviceID int64
	UserID   int64
	Token    string
	Platform int16 // 1 android · 2 ios
}

// UpsertPushToken replaces the token for this device. A reinstall that gets a
// new FCM token must not leave the old one delivering to a ghost. The same FCM
// string can also move between device rows (account switch / reinstall before
// the old row dies): clear the UNIQUE(token) holder first so the upsert cannot
// fail and leave the account with no live token.
func (s *Store) UpsertPushToken(ctx context.Context, deviceID, userID int64, token string, platform int16) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("upsert push token begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		DELETE FROM device_push_tokens
		WHERE token = $1 AND device_id <> $2`, token, deviceID); err != nil {
		return fmt.Errorf("upsert push token clear: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO device_push_tokens (device_id, user_id, token, platform, updated_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (device_id) DO UPDATE
		SET user_id = EXCLUDED.user_id,
		    token = EXCLUDED.token,
		    platform = EXCLUDED.platform,
		    updated_at = now()`,
		deviceID, userID, token, platform,
	); err != nil {
		return fmt.Errorf("upsert push token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("upsert push token commit: %w", err)
	}
	return nil
}

// ClearPushToken drops a token the provider said is dead (Unregistered).
func (s *Store) ClearPushToken(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_push_tokens WHERE token = $1`, token)
	if err != nil {
		return fmt.Errorf("clear push token: %w", err)
	}
	return nil
}

// ClearDevicePushToken clears whatever this device had registered.
func (s *Store) ClearDevicePushToken(ctx context.Context, deviceID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_push_tokens WHERE device_id = $1`, deviceID)
	if err != nil {
		return fmt.Errorf("clear device push token: %w", err)
	}
	return nil
}

// PushTokensForUsers returns every live token for the given accounts. Bounded
// by the number of devices those accounts have, not by a table scan.
func (s *Store) PushTokensForUsers(ctx context.Context, userIDs []int64) ([]PushToken, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT t.device_id, t.user_id, t.token, t.platform
		FROM device_push_tokens t
		WHERE t.user_id = ANY($1)
		UNION
		SELECT t.device_id, t.user_id, t.token, t.platform
		FROM device_push_tokens t
		JOIN user_devices ud ON ud.device_id = t.device_id
		WHERE ud.user_id = ANY($1)`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("push tokens: %w", err)
	}
	defer rows.Close()
	out := make([]PushToken, 0, len(userIDs))
	for rows.Next() {
		var t PushToken
		if err := rows.Scan(&t.DeviceID, &t.UserID, &t.Token, &t.Platform); err != nil {
			return nil, fmt.Errorf("scan push token: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
