package store

import (
	"context"
	"encoding/json"
)

// LoadSettings reads every app_settings row (small, bounded table).
func (s *Store) LoadSettings(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT key, value FROM app_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]json.RawMessage, 16)
	for rows.Next() {
		var key string
		var value json.RawMessage
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, rows.Err()
}

// UpsertSetting writes one app_settings row. value must be valid JSON.
func (s *Store) UpsertSetting(ctx context.Context, key string, value json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_settings (key, value, updated_at)
		VALUES ($1, $2::jsonb, now())
		ON CONFLICT (key) DO UPDATE
		SET value = EXCLUDED.value, updated_at = now()`,
		key, value)
	return err
}

// ClearSetting resets a key to JSON null (configured=false without deleting the row).
func (s *Store) ClearSetting(ctx context.Context, key string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE app_settings SET value = 'null'::jsonb, updated_at = now()
		WHERE key = $1`, key)
	return err
}
