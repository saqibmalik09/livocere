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
	// Audience: public | friends | private.
	Audience string
	// PasswordHash is bcrypt of the host's room password; empty unless private.
	PasswordHash string
	// Accounting so far (reload after a restart picks up where it left off).
	PeakViewers   int
	TotalJoins    int
	UniqueViewers int
	HeartbeatAt   time.Time
}

// LiveRoomStats is the periodic flush and the final write.
type LiveRoomStats struct {
	PeakViewers   int
	TotalJoins    int
	UniqueViewers int
	HeartbeatAt   time.Time
}

// InsertLiveRoom writes the row at start so the room is discoverable and
// survives in history even if the process dies mid-broadcast.
func (s *Store) InsertLiveRoom(ctx context.Context, r LiveRoom) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_rooms (id, host_id, kind, title, started_at, cover_url, tint, audience, password_hash, heartbeat_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $5)
		 ON CONFLICT (id) DO NOTHING`,
		r.ID, r.HostID, r.Kind, r.Title, r.StartedAt, r.CoverURL, r.Tint, r.Audience, r.PasswordHash)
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
		     heartbeat_at   = GREATEST(coalesce(heartbeat_at, 'epoch'::timestamptz), $5)
		 WHERE id = $1 AND ended_at IS NULL`,
		id, st.PeakViewers, st.TotalJoins, st.UniqueViewers, st.HeartbeatAt)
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
		     duration_seconds = GREATEST(0, EXTRACT(EPOCH FROM ($2::timestamptz - started_at))::INTEGER)
		 WHERE id = $1 AND ended_at IS NULL`,
		id, endedAt, st.PeakViewers, st.TotalJoins, st.UniqueViewers, reason)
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
		        peak_viewers, total_joins, unique_viewers, coalesce(heartbeat_at, started_at)
		 FROM live_rooms WHERE ended_at IS NULL
		 ORDER BY started_at DESC LIMIT 5000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveRoom
	for rows.Next() {
		var r LiveRoom
		if err := rows.Scan(&r.ID, &r.HostID, &r.Kind, &r.Title, &r.StartedAt, &r.CoverURL, &r.Tint, &r.Audience, &r.PasswordHash,
			&r.PeakViewers, &r.TotalJoins, &r.UniqueViewers, &r.HeartbeatAt); err != nil {
			return nil, err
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
