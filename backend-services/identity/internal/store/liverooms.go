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
	CoverURL  string
	Tint      string
	// BgURL is the audio-room photo backdrop the host picked from their
	// device; empty means the tinted wash. Independent of CoverURL.
	BgURL string
	// Audience: public | friends | private.
	Audience string
	// PasswordHash is bcrypt of the host's room password; empty unless private.
	PasswordHash string
	// Seats: audio-room seat count (host included); 0 for a video room.
	Seats int
	// StageRequests: whether viewers may ask to join the stage (video co-host).
	StageRequests bool
	// LockedSeats: bitmask of audio seats nobody may sit on (seat n = bit n),
	// set by the host or a moderator mid-broadcast.
	LockedSeats int64
	// KeepOpen: the host asked the room to stay live if they leave.
	KeepOpen bool
	// HostParked: the host has left with KeepOpen; others may still join.
	HostParked bool
	// HostParkedAt is when they left-open; zero if not parked.
	HostParkedAt time.Time
	// Pinned: an admin surfaced this broadcast first in the live directory and
	// the console listing. Survives a restart; clears when the room ends.
	Pinned bool
	// Accounting so far (reload after a restart picks up where it left off).
	PeakViewers   int
	TotalJoins    int
	UniqueViewers int
	HeartbeatAt   time.Time
	GiftCoins     int64
	GiftCount     int
	// ClientID is the host's go-live idempotency key (reload keeps it so a
	// retried start after a deploy still resumes).
	ClientID string
}

// LiveRoomStats is the periodic flush and the final write.
type LiveRoomStats struct {
	PeakViewers   int
	TotalJoins    int
	UniqueViewers int
	HeartbeatAt   time.Time
	// Gifts into the room so far; monotonic, so GREATEST keeps a replay honest.
	GiftCoins int64
	GiftCount int
}

// InsertLiveRoom writes the row at start so the room is discoverable and
// survives in history even if the process dies mid-broadcast.
func (s *Store) InsertLiveRoom(ctx context.Context, r LiveRoom) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_rooms (id, host_id, kind, title, started_at, cover_url, tint, audience, password_hash, heartbeat_at, seats, stage_requests)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $5, $10, $11)
		 ON CONFLICT (id) DO NOTHING`,
		r.ID, r.HostID, r.Kind, r.Title, r.StartedAt, r.CoverURL, r.Tint, r.Audience, r.PasswordHash, r.Seats, r.StageRequests)
	return err
}

// TouchLiveRoom is the periodic flush: peak, joins, heartbeat. A crash between
// flushes loses at most one interval of counters, never the row.
func (s *Store) TouchLiveRoom(ctx context.Context, id int64, st LiveRoomStats) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms
		 SET peak_viewers   = GREATEST(peak_viewers, $2),
		     total_joins    = GREATEST(total_joins, $3),
		     unique_viewers = GREATEST(unique_viewers, $4),
		     heartbeat_at   = GREATEST(coalesce(heartbeat_at, 'epoch'::timestamptz), $5),
		     gift_coins     = GREATEST(gift_coins, $6),
		     gift_count     = GREATEST(gift_count, $7)
		 WHERE id = $1 AND ended_at IS NULL`,
		id, st.PeakViewers, st.TotalJoins, st.UniqueViewers, st.HeartbeatAt, st.GiftCoins, st.GiftCount)
	return err
}

// EndLiveRoom finalises the row. Idempotent: a second end keeps the first.
// Duration is computed in SQL from the stored start so it is always the
// server's clock, never a phone's.
func (s *Store) EndLiveRoom(ctx context.Context, id int64, endedAt time.Time, st LiveRoomStats, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms
		 SET ended_at         = $2,
		     peak_viewers     = GREATEST(peak_viewers, $3),
		     total_joins      = GREATEST(total_joins, $4),
		     unique_viewers   = GREATEST(unique_viewers, $5),
		     end_reason       = $6,
		     gift_coins       = GREATEST(gift_coins, $7),
		     gift_count       = GREATEST(gift_count, $8),
		     duration_seconds = GREATEST(0, EXTRACT(EPOCH FROM ($2::timestamptz - started_at))::INTEGER)
		 WHERE id = $1 AND ended_at IS NULL`,
		id, endedAt, st.PeakViewers, st.TotalJoins, st.UniqueViewers, reason, st.GiftCoins, st.GiftCount)
	return err
}

// LiveRoomHost answers who hosted a room (open or ended): the ledger read-back guard.
func (s *Store) LiveRoomHost(ctx context.Context, id int64) (int64, error) {
	var host int64
	err := s.pool.QueryRow(ctx, `SELECT host_id FROM live_rooms WHERE id = $1`, id).Scan(&host)
	if noRows(err) {
		return 0, ErrNotFound
	}
	return host, err
}

// SetLiveRoomKeepOpen persists the leave-without-close flags so a restart
// does not close a parked room as host_lost.
func (s *Store) SetLiveRoomKeepOpen(ctx context.Context, id int64, keepOpen, hostParked bool, parkedAt time.Time) error {
	var at any
	if hostParked && !parkedAt.IsZero() {
		at = parkedAt
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms SET keep_open = $2, host_parked = $3, host_parked_at = $4 WHERE id = $1 AND ended_at IS NULL`,
		id, keepOpen, hostParked, at)
	return err
}

// SetLiveRoomPinned persists the admin pin flag so a restart keeps a pinned
// broadcast surfaced. Only touches an open room; the flag clears on its own
// when the row is finalised at end.
func (s *Store) SetLiveRoomPinned(ctx context.Context, id int64, pinned bool) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_rooms SET pinned = $2 WHERE id = $1 AND ended_at IS NULL`,
		id, pinned)
	return err
}

// LiveRoomDuration reads the finalised duration for the host's summary card.
func (s *Store) LiveRoomDuration(ctx context.Context, id int64) (int, error) {
	var d int
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(duration_seconds, 0) FROM live_rooms WHERE id = $1`, id).Scan(&d)
	return d, err
}

// OpenLiveRooms returns every room without an end: the boot-time reload after
// a deploy, so a host mid-broadcast keeps their room and their listing slot.
func (s *Store) OpenLiveRooms(ctx context.Context) ([]LiveRoom, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, host_id, kind, title, started_at, cover_url, tint, audience, password_hash,
		        peak_viewers, total_joins, unique_viewers, coalesce(heartbeat_at, started_at), gift_coins, gift_count,
		        seats, stage_requests, locked_seats, coalesce(client_id, ''), coalesce(bg_url, ''),
		        keep_open, host_parked, host_parked_at, pinned
		 FROM live_rooms WHERE ended_at IS NULL
		 ORDER BY started_at DESC LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveRoom
	for rows.Next() {
		var r LiveRoom
		var parkedAt *time.Time
		if err := rows.Scan(&r.ID, &r.HostID, &r.Kind, &r.Title, &r.StartedAt, &r.CoverURL, &r.Tint, &r.Audience, &r.PasswordHash,
			&r.PeakViewers, &r.TotalJoins, &r.UniqueViewers, &r.HeartbeatAt, &r.GiftCoins, &r.GiftCount,
			&r.Seats, &r.StageRequests, &r.LockedSeats, &r.ClientID, &r.BgURL, &r.KeepOpen, &r.HostParked, &parkedAt, &r.Pinned); err != nil {
			return nil, err
		}
		if parkedAt != nil {
			r.HostParkedAt = *parkedAt
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UserCountries maps user id → ISO-2 country for listing flags. One read per page.
func (s *Store) UserCountries(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, coalesce(country,'') FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c string
		if err := rows.Scan(&id, &c); err != nil {
			return nil, err
		}
		out[id] = c
	}
	return out, rows.Err()
}

// UserGenders maps user id → profiles.gender code (0 unset · 1 male · 2 female · 3 prefer_not).
// One read per page, same batch shape as [UserCountries].
func (s *Store) UserGenders(ctx context.Context, ids []int64) (map[int64]int16, error) {
	out := make(map[int64]int16, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, coalesce(gender,0) FROM profiles WHERE user_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var g int16
		if err := rows.Scan(&id, &g); err != nil {
			return nil, err
		}
		out[id] = g
	}
	return out, rows.Err()
}
