package store

import (
	"context"
	"time"
)

// OpenSeatSession records that user sat down on seat of room at sitAt. One
// row per sitting: leaving and coming back is two rows, so the record says
// how long each stay was.
func (s *Store) OpenSeatSession(ctx context.Context, id, roomID, userID int64, seat int, satAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_seat_sessions (id, room_id, user_id, seat, sat_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (id) DO NOTHING`,
		id, roomID, userID, seat, satAt)
	return err
}

// CloseSeatSession stamps the end of one sitting. Idempotent.
func (s *Store) CloseSeatSession(ctx context.Context, id int64, leftAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_seat_sessions SET left_at = $2 WHERE id = $1 AND left_at IS NULL`,
		id, leftAt)
	return err
}

// CloseRoomSeatSessions ends every open sitting in a room — the room ended.
func (s *Store) CloseRoomSeatSessions(ctx context.Context, roomID int64, leftAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_seat_sessions SET left_at = $2 WHERE room_id = $1 AND left_at IS NULL`,
		roomID, leftAt)
	return err
}

// SetLiveRoomStage persists the host's stage policy so a restart restores it.
func (s *Store) SetLiveRoomStage(ctx context.Context, id int64, seats int, requests bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms SET seats = $2, stage_requests = $3 WHERE id = $1 AND ended_at IS NULL`,
		id, seats, requests)
	return err
}

// SetLiveRoomLocks persists the seat-lock bitmask so a restart restores
// exactly which seats the host or a moderator held.
func (s *Store) SetLiveRoomLocks(ctx context.Context, id int64, mask int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms SET locked_seats = $2 WHERE id = $1 AND ended_at IS NULL`,
		id, mask)
	return err
}

// SetLiveRoomTint persists a mid-broadcast banner repaint so a restart
// restores the colour and photo the host picked, not the ones they started with.
func (s *Store) SetLiveRoomTint(ctx context.Context, id int64, tint, bgURL string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms SET tint = $2, bg_url = $3 WHERE id = $1 AND ended_at IS NULL`,
		id, tint, bgURL)
	return err
}
