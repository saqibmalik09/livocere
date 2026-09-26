package store

import (
	"context"
	"time"
)

// ─── live moderation ─────────────────────────────────────────────────────────

// Moderator is one person a host trusts in their rooms, until Expires.
type Moderator struct {
	UserID  int64
	Expires time.Time
}

// SetModerator appoints (or re-appoints with a new expiry) user as a moderator
// of host's lives.
func (s *Store) SetModerator(ctx context.Context, host, user int64, until time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_moderators (host_id, user_id, expires_at) VALUES ($1, $2, $3)
		 ON CONFLICT (host_id, user_id) DO UPDATE SET expires_at = EXCLUDED.expires_at`,
		host, user, until)
	return err
}

func (s *Store) RemoveModerator(ctx context.Context, host, user int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM live_moderators WHERE host_id = $1 AND user_id = $2`, host, user)
	return err
}

// Moderators lists host's current (unexpired) moderators, longest-standing first.
func (s *Store) Moderators(ctx context.Context, host int64) ([]Moderator, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, expires_at FROM live_moderators
		 WHERE host_id = $1 AND expires_at > now() ORDER BY created_at, user_id LIMIT 200`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Moderator, 0, 8)
	for rows.Next() {
		var m Moderator
		if err := rows.Scan(&m.UserID, &m.Expires); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetLiveBan keeps user out of host's lives until the given moment.
func (s *Store) SetLiveBan(ctx context.Context, host, user, by int64, until time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_bans (host_id, user_id, until_at, by_user_id) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (host_id, user_id) DO UPDATE SET until_at = EXCLUDED.until_at, by_user_id = EXCLUDED.by_user_id`,
		host, user, until, by)
	return err
}

func (s *Store) ClearLiveBan(ctx context.Context, host, user int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM live_bans WHERE host_id = $1 AND user_id = $2`, host, user)
	return err
}

// LiveBanUntil answers when user's ban from host's lives ends; zero when
// there is none in force. One primary-key probe on every join.
func (s *Store) LiveBanUntil(ctx context.Context, host, user int64) (time.Time, error) {
	var until time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce((SELECT until_at FROM live_bans WHERE host_id = $1 AND user_id = $2 AND until_at > now()), 'epoch'::timestamptz)`,
		host, user).Scan(&until)
	if err != nil {
		return time.Time{}, err
	}
	if until.Unix() <= 0 {
		return time.Time{}, nil
	}
	return until, nil
}
