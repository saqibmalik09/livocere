package store

import (
	"context"
	"time"
)

// LiveRoom is a broadcast's record.
type LiveRoom struct {
	ID        int64
	HostID    int64
	Kind      string
	Title     string
	StartedAt time.Time
}

// InsertLiveRoom writes the row at start so the room is discoverable and
// survives in history even if the process dies mid-broadcast.
func (s *Store) InsertLiveRoom(ctx context.Context, r LiveRoom) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_rooms (id, host_id, kind, title, started_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO NOTHING`,
		r.ID, r.HostID, r.Kind, r.Title, r.StartedAt)
	return err
}

// EndLiveRoom finalises the row. Idempotent: a second end keeps the first.
func (s *Store) EndLiveRoom(ctx context.Context, id int64, endedAt time.Time, peak int, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms
		 SET ended_at = $2, peak_viewers = GREATEST(peak_viewers, $3), end_reason = $4
		 WHERE id = $1 AND ended_at IS NULL`,
		id, endedAt, peak, reason)
	return err
}
