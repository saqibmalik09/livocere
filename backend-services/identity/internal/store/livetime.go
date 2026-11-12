package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is what a ledger write runs on: the pool, or a transaction the caller
// shares with the room / seat write so a live can never exist without its
// time row.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// LiveTimeOpen is one currently open segment (live_time_open).
type LiveTimeOpen struct {
	UserID       int64
	SegmentID    int64
	RoomID       int64
	Role         int16
	Mode         int16
	SegmentNo    int
	Ref          string
	StartedAt    time.Time
	LastSeenAt   time.Time
	FirstBeatAt  *time.Time
	Beats        int
	MaxBeatGapMs int
	GapBeforeMs  int
	GapCause     int16
	AllowanceMs  int
	CalcVersion  int16
	InstanceID   string
	OwnerSeenAt  time.Time
	RequestID    string
	SeatRow      int64
}

// LiveTimeSegment is one closed, immutable ledger row.
type LiveTimeSegment struct {
	ID           int64
	RoomID       int64
	UserID       int64
	Role         int16
	Mode         int16
	SegmentNo    int
	Ref          string
	StartedAt    time.Time
	EndedAt      time.Time
	DurationMs   int64
	EndReason    string
	FirstBeatAt  *time.Time
	LastSeenAt   time.Time
	Beats        int
	MaxBeatGapMs int
	GapBeforeMs  int
	GapCause     int16
	AllowanceMs  int
	CalcVersion  int16
	InstanceID   string
	Source       int16
	AggState     int16
}

// LiveTimeAudit is one transition (never a heartbeat).
type LiveTimeAudit struct {
	ID         int64
	RoomID     int64
	UserID     int64
	SegmentID  int64
	At         time.Time
	Event      int16
	RequestID  string
	InstanceID string
	Detail     map[string]any
}

const liveTimeOpenCols = `user_id, segment_id, room_id, role, mode, segment_no, ref, started_at, last_seen_at,
	first_beat_at, beats, max_beat_gap_ms, gap_before_ms, gap_cause, allowance_ms, calc_version, instance_id,
	owner_seen_at, request_id, seat_row`

func scanLiveTimeOpen(row pgx.Row) (LiveTimeOpen, error) {
	var o LiveTimeOpen
	err := row.Scan(&o.UserID, &o.SegmentID, &o.RoomID, &o.Role, &o.Mode, &o.SegmentNo, &o.Ref, &o.StartedAt, &o.LastSeenAt,
		&o.FirstBeatAt, &o.Beats, &o.MaxBeatGapMs, &o.GapBeforeMs, &o.GapCause, &o.AllowanceMs, &o.CalcVersion, &o.InstanceID,
		&o.OwnerSeenAt, &o.RequestID, &o.SeatRow)
	return o, err
}

// InsertLiveTimeOpen opens a segment. False when the user already holds an
// open segment (the PK is the one-stage-per-person rule).
func (s *Store) InsertLiveTimeOpen(ctx context.Context, db DB, o LiveTimeOpen) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO live_time_open (`+liveTimeOpenCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		 ON CONFLICT (user_id) DO NOTHING`,
		o.UserID, o.SegmentID, o.RoomID, o.Role, o.Mode, o.SegmentNo, o.Ref, o.StartedAt, o.LastSeenAt,
		o.FirstBeatAt, o.Beats, o.MaxBeatGapMs, o.GapBeforeMs, o.GapCause, o.AllowanceMs, o.CalcVersion, o.InstanceID,
		o.OwnerSeenAt, o.RequestID, o.SeatRow)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// LiveTimeOpenByUser reads a user's open segment, if any.
func (s *Store) LiveTimeOpenByUser(ctx context.Context, db DB, userID int64) (LiveTimeOpen, bool, error) {
	o, err := scanLiveTimeOpen(db.QueryRow(ctx, `SELECT `+liveTimeOpenCols+` FROM live_time_open WHERE user_id = $1`, userID))
	if noRows(err) {
		return LiveTimeOpen{}, false, nil
	}
	return o, err == nil, err
}

// TakeLiveTimeOpen removes the open row and hands it back: the one atomic
// step every close goes through. Exactly one caller gets a row; the rest see
// false and write nothing.
func (s *Store) TakeLiveTimeOpen(ctx context.Context, db DB, userID, segmentID int64) (LiveTimeOpen, bool, error) {
	o, err := scanLiveTimeOpen(db.QueryRow(ctx,
		`DELETE FROM live_time_open WHERE user_id = $1 AND ($2::bigint = 0 OR segment_id = $2::bigint) RETURNING `+liveTimeOpenCols,
		userID, segmentID))
	if noRows(err) {
		return LiveTimeOpen{}, false, nil
	}
	return o, err == nil, err
}

// LiveTimeOpenInRoom lists the open segments of one room.
func (s *Store) LiveTimeOpenInRoom(ctx context.Context, db DB, roomID int64) ([]LiveTimeOpen, error) {
	rows, err := db.Query(ctx, `SELECT `+liveTimeOpenCols+` FROM live_time_open WHERE room_id = $1`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeOpen
	for rows.Next() {
		o, err := scanLiveTimeOpen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// AllLiveTimeOpen loads every open segment (boot reload) and stamps this
// instance as the owner.
func (s *Store) AllLiveTimeOpen(ctx context.Context, instanceID string, now time.Time) ([]LiveTimeOpen, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE live_time_open SET instance_id = $1, owner_seen_at = $2 RETURNING `+liveTimeOpenCols, instanceID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeOpen
	for rows.Next() {
		o, err := scanLiveTimeOpen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LiveTimeClosedInRoom sums the already-closed segments of one participant in
// one room (reload rebuilds the running total shown on the HUD from it).
func (s *Store) LiveTimeClosedInRoom(ctx context.Context, roomID, userID int64, since time.Time) (ms, pausedMs int64, segments int, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(duration_ms),0), coalesce(sum(gap_before_ms),0), count(*) FROM live_time_segments
		 WHERE room_id = $1 AND user_id = $2 AND started_at >= $3::timestamptz - INTERVAL '13 hours'`, roomID, userID, since).
		Scan(&ms, &pausedMs, &segments)
	return
}

// LiveTimeCheckpoint is one open segment's in-memory proof, persisted in a batch.
type LiveTimeCheckpoint struct {
	SegmentID    int64
	UserID       int64
	LastSeenAt   time.Time
	FirstBeatAt  time.Time // zero = none yet
	Beats        int32
	MaxBeatGapMs int32
}

// CheckpointLiveTime persists a batch of proofs in one statement. Values only
// ever move forward, so a late or replayed batch cannot roll a row back; a
// closed segment has no row and is skipped by the join.
func (s *Store) CheckpointLiveTime(ctx context.Context, cps []LiveTimeCheckpoint, ownerSeen time.Time, instanceID string) (int64, error) {
	if len(cps) == 0 {
		return 0, nil
	}
	ids := make([]int64, len(cps))
	users := make([]int64, len(cps))
	seen := make([]time.Time, len(cps))
	first := make([]*time.Time, len(cps))
	beats := make([]int32, len(cps))
	gaps := make([]int32, len(cps))
	for i, c := range cps {
		ids[i], users[i], seen[i], beats[i], gaps[i] = c.SegmentID, c.UserID, c.LastSeenAt, c.Beats, c.MaxBeatGapMs
		if !c.FirstBeatAt.IsZero() {
			t := c.FirstBeatAt
			first[i] = &t
		}
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE live_time_open o
		 SET last_seen_at    = GREATEST(o.last_seen_at, v.seen),
		     first_beat_at   = coalesce(o.first_beat_at, v.first),
		     beats           = GREATEST(o.beats, v.beats),
		     max_beat_gap_ms = GREATEST(o.max_beat_gap_ms, v.gap),
		     owner_seen_at   = $7,
		     instance_id     = $8
		 FROM unnest($1::bigint[], $2::bigint[], $3::timestamptz[], $4::timestamptz[], $5::int[], $6::int[])
		      AS v(id, user_id, seen, first, beats, gap)
		 WHERE o.segment_id = v.id AND o.user_id = v.user_id`,
		ids, users, seen, first, beats, gaps, ownerSeen, instanceID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// InsertLiveTimeSegment appends a closed row to the ledger. Idempotent on the
// row id so a replayed close cannot double a segment.
func (s *Store) InsertLiveTimeSegment(ctx context.Context, db DB, g LiveTimeSegment) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_segments (id, room_id, user_id, role, mode, segment_no, ref, started_at, ended_at, duration_ms,
		   end_reason, first_beat_at, last_seen_at, beats, max_beat_gap_ms, gap_before_ms, gap_cause, allowance_ms,
		   calc_version, instance_id, source, agg_state)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,0)
		 ON CONFLICT (started_at, ref) DO NOTHING`,
		g.ID, g.RoomID, g.UserID, g.Role, g.Mode, g.SegmentNo, g.Ref, g.StartedAt, g.EndedAt, g.DurationMs,
		g.EndReason, g.FirstBeatAt, g.LastSeenAt, g.Beats, g.MaxBeatGapMs, g.GapBeforeMs, g.GapCause, g.AllowanceMs,
		g.CalcVersion, g.InstanceID, g.Source)
	return err
}

// InsertLiveTimeAudit records one transition.
func (s *Store) InsertLiveTimeAudit(ctx context.Context, db DB, a LiveTimeAudit) error {
	detail, _ := json.Marshal(a.Detail)
	if a.Detail == nil {
		detail = []byte("{}")
	}
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_audit (id, room_id, user_id, segment_id, at, event, request_id, instance_id, detail)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (id) DO NOTHING`,
		a.ID, a.RoomID, a.UserID, a.SegmentID, a.At, a.Event, a.RequestID, a.InstanceID, detail)
	return err
}

// ─── aggregation ─────────────────────────────────────────────────────────────

const liveTimeSegmentCols = `id, room_id, user_id, role, mode, segment_no, ref, started_at, ended_at, duration_ms, end_reason,
	first_beat_at, last_seen_at, beats, max_beat_gap_ms, gap_before_ms, gap_cause, allowance_ms, calc_version, instance_id,
	source, agg_state`

func scanLiveTimeSegment(row pgx.Row) (LiveTimeSegment, error) {
	var g LiveTimeSegment
	err := row.Scan(&g.ID, &g.RoomID, &g.UserID, &g.Role, &g.Mode, &g.SegmentNo, &g.Ref, &g.StartedAt, &g.EndedAt, &g.DurationMs,
		&g.EndReason, &g.FirstBeatAt, &g.LastSeenAt, &g.Beats, &g.MaxBeatGapMs, &g.GapBeforeMs, &g.GapCause, &g.AllowanceMs,
		&g.CalcVersion, &g.InstanceID, &g.Source, &g.AggState)
	return g, err
}

// ClaimLiveTimeSegments locks a batch of un-aggregated rows for this
// transaction; other workers skip them.
func (s *Store) ClaimLiveTimeSegments(ctx context.Context, tx pgx.Tx, limit int) ([]LiveTimeSegment, error) {
	rows, err := tx.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE agg_state = 0 ORDER BY started_at, id LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// MarkLiveTimeAggregated flips the claimed rows to 2 inside the same transaction.
func (s *Store) MarkLiveTimeAggregated(ctx context.Context, tx pgx.Tx, ids []int64, starts []time.Time) error {
	_, err := tx.Exec(ctx,
		`UPDATE live_time_segments g SET agg_state = 2
		 FROM unnest($1::bigint[], $2::timestamptz[]) v(id, started_at)
		 WHERE g.id = v.id AND g.started_at = v.started_at AND g.agg_state = 0`, ids, starts)
	return err
}

// LiveTimeDelta is what one day slice adds to a projection row.
type LiveTimeDelta struct {
	HostVideoMs, HostAudioMs, CohostVideoMs, CohostAudioMs, HistMs int64
}

// Total is host + cohost across both modes.
func (d LiveTimeDelta) Total() int64 {
	return d.HostVideoMs + d.HostAudioMs + d.CohostVideoMs + d.CohostAudioMs
}

func (d *LiveTimeDelta) add(o LiveTimeDelta) {
	d.HostVideoMs += o.HostVideoMs
	d.HostAudioMs += o.HostAudioMs
	d.CohostVideoMs += o.CohostVideoMs
	d.CohostAudioMs += o.CohostAudioMs
	d.HistMs += o.HistMs
}

// Add sums two deltas.
func (d LiveTimeDelta) Add(o LiveTimeDelta) LiveTimeDelta { d.add(o); return d }

// UpsertLiveTimeDaily adds a delta to a day row and returns the revision after it.
func (s *Store) UpsertLiveTimeDaily(ctx context.Context, db DB, userID int64, day time.Time, d LiveTimeDelta) (int, error) {
	var rev int
	err := db.QueryRow(ctx,
		`INSERT INTO live_time_daily (user_id, day, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now())
		 ON CONFLICT (user_id, day) DO UPDATE SET
		   host_video_ms = live_time_daily.host_video_ms + EXCLUDED.host_video_ms,
		   host_audio_ms = live_time_daily.host_audio_ms + EXCLUDED.host_audio_ms,
		   cohost_video_ms = live_time_daily.cohost_video_ms + EXCLUDED.cohost_video_ms,
		   cohost_audio_ms = live_time_daily.cohost_audio_ms + EXCLUDED.cohost_audio_ms,
		   hist_ms = live_time_daily.hist_ms + EXCLUDED.hist_ms,
		   rev = live_time_daily.rev + 1, updated_at = now()
		 RETURNING rev`,
		userID, day, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs).Scan(&rev)
	return rev, err
}

// UpsertLiveTimeMonthly adds a delta to a month row.
func (s *Store) UpsertLiveTimeMonthly(ctx context.Context, db DB, userID int64, month time.Time, d LiveTimeDelta) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_monthly (user_id, month, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now())
		 ON CONFLICT (user_id, month) DO UPDATE SET
		   host_video_ms = live_time_monthly.host_video_ms + EXCLUDED.host_video_ms,
		   host_audio_ms = live_time_monthly.host_audio_ms + EXCLUDED.host_audio_ms,
		   cohost_video_ms = live_time_monthly.cohost_video_ms + EXCLUDED.cohost_video_ms,
		   cohost_audio_ms = live_time_monthly.cohost_audio_ms + EXCLUDED.cohost_audio_ms,
		   hist_ms = live_time_monthly.hist_ms + EXCLUDED.hist_ms,
		   rev = live_time_monthly.rev + 1, updated_at = now()`,
		userID, month, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs)
	return err
}

// UpsertLiveTimeTotals adds a delta to the lifetime row.
func (s *Store) UpsertLiveTimeTotals(ctx context.Context, db DB, userID int64, d LiveTimeDelta) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_totals (user_id, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, 1, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		   host_video_ms = live_time_totals.host_video_ms + EXCLUDED.host_video_ms,
		   host_audio_ms = live_time_totals.host_audio_ms + EXCLUDED.host_audio_ms,
		   cohost_video_ms = live_time_totals.cohost_video_ms + EXCLUDED.cohost_video_ms,
		   cohost_audio_ms = live_time_totals.cohost_audio_ms + EXCLUDED.cohost_audio_ms,
		   hist_ms = live_time_totals.hist_ms + EXCLUDED.hist_ms,
		   rev = live_time_totals.rev + 1, updated_at = now()`,
		userID, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs)
	return err
}

// LiveTimeEvent is one verified delta on the reward outbox.
type LiveTimeEvent struct {
	ID          int64
	UserID      int64
	SegmentID   int64
	RoomID      int64
	Day         time.Time
	Role        int16
	Mode        int16
	DeltaMs     int64
	DailyRev    int
	CalcVersion int16
}

// InsertLiveTimeEvent appends to the outbox; (segment, day) is unique.
func (s *Store) InsertLiveTimeEvent(ctx context.Context, db DB, e LiveTimeEvent) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_events (id, user_id, segment_id, room_id, day, role, mode, delta_ms, daily_rev, calc_version)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (segment_id, day) DO NOTHING`,
		e.ID, e.UserID, e.SegmentID, e.RoomID, e.Day, e.Role, e.Mode, e.DeltaMs, e.DailyRev, e.CalcVersion)
	return err
}

// LiveTimeAggMeta is the calendar the projections were built with.
type LiveTimeAggMeta struct {
	DayTZ        string
	DayStartMin  int
	WeekStart    int
	CalcVersion  int
	ActivatedAt  time.Time
	RebuildState json.RawMessage
}

// LiveTimeAggMeta reads the projection calendar.
func (s *Store) LiveTimeAggMeta(ctx context.Context, db DB) (LiveTimeAggMeta, error) {
	var m LiveTimeAggMeta
	err := db.QueryRow(ctx,
		`SELECT day_tz, day_start_min, week_start, calc_version, activated_at, rebuild_state FROM live_time_agg_meta WHERE id = 1`).
		Scan(&m.DayTZ, &m.DayStartMin, &m.WeekStart, &m.CalcVersion, &m.ActivatedAt, &m.RebuildState)
	return m, err
}

// SetLiveTimeAggMeta activates a calendar (after a rebuild). activated_at
// advances only when the calendar identity (tz / day-start / week-start)
// actually changes — a same-calendar rebuild must not reset the rewards
// countable-since floor (that would drop legitimate live time).
func (s *Store) SetLiveTimeAggMeta(ctx context.Context, db DB, tz string, dayStartMin, weekStart int) error {
	_, err := db.Exec(ctx,
		`UPDATE live_time_agg_meta SET
		   day_tz = $1,
		   day_start_min = $2,
		   week_start = $3,
		   activated_at = CASE
		     WHEN day_tz IS DISTINCT FROM $1
		       OR day_start_min IS DISTINCT FROM $2
		       OR week_start IS DISTINCT FROM $3
		     THEN now()
		     ELSE activated_at
		   END,
		   rebuild_state = '{}'::jsonb
		 WHERE id = 1`,
		tz, dayStartMin, weekStart)
	return err
}

// SetLiveTimeRebuildState records rebuild progress for the dashboard.
func (s *Store) SetLiveTimeRebuildState(ctx context.Context, state any) error {
	b, _ := json.Marshal(state)
	_, err := s.pool.Exec(ctx, `UPDATE live_time_agg_meta SET rebuild_state = $1 WHERE id = 1`, b)
	return err
}

// ─── rebuild ─────────────────────────────────────────────────────────────────

// LiveTimeSegmentsForUserBetween lists aggregated ledger rows overlapping a window.
func (s *Store) LiveTimeSegmentsForUserBetween(ctx context.Context, db DB, userID int64, from, to time.Time) ([]LiveTimeSegment, error) {
	rows, err := db.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE user_id = $1 AND agg_state = 2 AND started_at < $3::timestamptz AND ended_at > $2::timestamptz
		   AND started_at >= $2::timestamptz - INTERVAL '13 hours'
		 ORDER BY started_at`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// LiveTimeSegmentsForRewards lists closed ledger rows overlapping a window,
// whatever their agg_state: the reward TimeSnapshot's documented contract is
// "closed segments, any agg_state", so verified time never depends on the
// aggregator having caught up. The rebuild paths keep the agg_state=2 read
// above — including pending rows there would double-count once the
// aggregator folds them in.
func (s *Store) LiveTimeSegmentsForRewards(ctx context.Context, db DB, userID int64, from, to time.Time) ([]LiveTimeSegment, error) {
	rows, err := db.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE user_id = $1 AND started_at < $3::timestamptz AND ended_at > $2::timestamptz
		   AND started_at >= $2::timestamptz - INTERVAL '13 hours'
		 ORDER BY started_at`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetLiveTimeDaily overwrites one day row (rebuild).
func (s *Store) SetLiveTimeDaily(ctx context.Context, db DB, userID int64, day time.Time, d LiveTimeDelta) error {
	if d.Total() == 0 {
		_, err := db.Exec(ctx, `DELETE FROM live_time_daily WHERE user_id = $1 AND day = $2`, userID, day)
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_daily (user_id, day, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now())
		 ON CONFLICT (user_id, day) DO UPDATE SET
		   host_video_ms = EXCLUDED.host_video_ms, host_audio_ms = EXCLUDED.host_audio_ms,
		   cohost_video_ms = EXCLUDED.cohost_video_ms, cohost_audio_ms = EXCLUDED.cohost_audio_ms,
		   hist_ms = EXCLUDED.hist_ms, rev = live_time_daily.rev + 1, updated_at = now()`,
		userID, day, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs)
	return err
}

// LockLiveTimeDaily takes the day row lock so a rebuild and the aggregator
// serialise on the same key.
func (s *Store) LockLiveTimeDaily(ctx context.Context, tx pgx.Tx, userID int64, day time.Time) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('live_time_daily'), hashtext($1::text || ':' || $2::text))`,
		userID, day.Format("2006-01-02"))
	return err
}

// RebuildLiveTimeMonthlyFromDaily recomputes one user's month from day rows.
func (s *Store) RebuildLiveTimeMonthlyFromDaily(ctx context.Context, db DB, userID int64, month, next time.Time) error {
	_, err := db.Exec(ctx,
		`WITH agg AS (
		   SELECT coalesce(sum(host_video_ms),0) hv, coalesce(sum(host_audio_ms),0) ha,
		          coalesce(sum(cohost_video_ms),0) cv, coalesce(sum(cohost_audio_ms),0) ca, coalesce(sum(hist_ms),0) h
		   FROM live_time_daily WHERE user_id = $1 AND day >= $2 AND day < $3)
		 INSERT INTO live_time_monthly (user_id, month, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 SELECT $1, $2, hv, ha, cv, ca, h, 1, now() FROM agg
		 ON CONFLICT (user_id, month) DO UPDATE SET
		   host_video_ms = EXCLUDED.host_video_ms, host_audio_ms = EXCLUDED.host_audio_ms,
		   cohost_video_ms = EXCLUDED.cohost_video_ms, cohost_audio_ms = EXCLUDED.cohost_audio_ms,
		   hist_ms = EXCLUDED.hist_ms, rev = live_time_monthly.rev + 1, updated_at = now()`,
		userID, month, next)
	return err
}

// RebuildLiveTimeTotals recomputes one user's lifetime row from the ledger.
func (s *Store) RebuildLiveTimeTotals(ctx context.Context, db DB, userID int64) error {
	_, err := db.Exec(ctx,
		`WITH agg AS (
		   SELECT coalesce(sum(duration_ms) FILTER (WHERE role = 1 AND mode = 2),0) hv,
		          coalesce(sum(duration_ms) FILTER (WHERE role = 1 AND mode = 1),0) ha,
		          coalesce(sum(duration_ms) FILTER (WHERE role = 2 AND mode = 2),0) cv,
		          coalesce(sum(duration_ms) FILTER (WHERE role = 2 AND mode = 1),0) ca,
		          coalesce(sum(duration_ms) FILTER (WHERE source = 2),0) h
		   FROM live_time_segments WHERE user_id = $1 AND agg_state = 2)
		 INSERT INTO live_time_totals (user_id, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 SELECT $1, hv, ha, cv, ca, h, 1, now() FROM agg
		 ON CONFLICT (user_id) DO UPDATE SET
		   host_video_ms = EXCLUDED.host_video_ms, host_audio_ms = EXCLUDED.host_audio_ms,
		   cohost_video_ms = EXCLUDED.cohost_video_ms, cohost_audio_ms = EXCLUDED.cohost_audio_ms,
		   hist_ms = EXCLUDED.hist_ms, rev = live_time_totals.rev + 1, updated_at = now()`,
		userID)
	return err
}

// LiveTimePendingForUser lists a user's closed segments the aggregator has
// not folded in yet (so live figures include them).
func (s *Store) LiveTimePendingForUser(ctx context.Context, userID int64) ([]LiveTimeSegment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE user_id = $1 AND agg_state = 0 AND started_at > now() - INTERVAL '2 days' ORDER BY started_at LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// LiveTimeBacklog counts un-aggregated rows and the oldest open row.
func (s *Store) LiveTimeBacklog(ctx context.Context) (int64, *time.Time, error) {
	var n int64
	var oldest *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT (SELECT count(*) FROM live_time_segments WHERE agg_state = 0),
		        (SELECT min(started_at) FROM live_time_open)`).Scan(&n, &oldest)
	return n, oldest, err
}

// LiveTimeSegmentsPage walks the whole ledger by keyset (full rebuild).
func (s *Store) LiveTimeSegmentsPage(ctx context.Context, afterStart time.Time, afterID int64, limit int) ([]LiveTimeSegment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE agg_state = 2 AND (started_at, id) > ($1, $2) ORDER BY started_at, id LIMIT $3`, afterStart, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SwapLiveTimeProjections replaces daily and monthly with freshly built shadow
// tables in one transaction, so no reader ever sees a mixed calendar.
func (s *Store) SwapLiveTimeProjections(ctx context.Context, tx pgx.Tx) error {
	for _, t := range []string{"live_time_daily", "live_time_monthly"} {
		if _, err := tx.Exec(ctx, `DROP TABLE `+t); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE `+t+`_shadow RENAME TO `+t); err != nil {
			return err
		}
	}
	return nil
}

// PrepareLiveTimeShadow (re)creates the empty shadow projection tables.
func (s *Store) PrepareLiveTimeShadow(ctx context.Context) error {
	for _, t := range []string{"live_time_daily", "live_time_monthly"} {
		if _, err := s.pool.Exec(ctx, `DROP TABLE IF EXISTS `+t+`_shadow`); err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `CREATE TABLE `+t+`_shadow (LIKE `+t+` INCLUDING ALL)`); err != nil {
			return err
		}
	}
	return nil
}

// AddLiveTimeShadow adds a delta to the shadow day + month rows.
func (s *Store) AddLiveTimeShadow(ctx context.Context, db DB, userID int64, day, month time.Time, d LiveTimeDelta) error {
	if _, err := db.Exec(ctx,
		`INSERT INTO live_time_daily_shadow (user_id, day, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now())
		 ON CONFLICT (user_id, day) DO UPDATE SET
		   host_video_ms = live_time_daily_shadow.host_video_ms + EXCLUDED.host_video_ms,
		   host_audio_ms = live_time_daily_shadow.host_audio_ms + EXCLUDED.host_audio_ms,
		   cohost_video_ms = live_time_daily_shadow.cohost_video_ms + EXCLUDED.cohost_video_ms,
		   cohost_audio_ms = live_time_daily_shadow.cohost_audio_ms + EXCLUDED.cohost_audio_ms,
		   hist_ms = live_time_daily_shadow.hist_ms + EXCLUDED.hist_ms, rev = live_time_daily_shadow.rev + 1`,
		userID, day, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO live_time_monthly_shadow (user_id, month, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms, rev, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, now())
		 ON CONFLICT (user_id, month) DO UPDATE SET
		   host_video_ms = live_time_monthly_shadow.host_video_ms + EXCLUDED.host_video_ms,
		   host_audio_ms = live_time_monthly_shadow.host_audio_ms + EXCLUDED.host_audio_ms,
		   cohost_video_ms = live_time_monthly_shadow.cohost_video_ms + EXCLUDED.cohost_video_ms,
		   cohost_audio_ms = live_time_monthly_shadow.cohost_audio_ms + EXCLUDED.cohost_audio_ms,
		   hist_ms = live_time_monthly_shadow.hist_ms + EXCLUDED.hist_ms, rev = live_time_monthly_shadow.rev + 1`,
		userID, month, d.HostVideoMs, d.HostAudioMs, d.CohostVideoMs, d.CohostAudioMs, d.HistMs)
	return err
}

// ─── reads ───────────────────────────────────────────────────────────────────

// LiveTimeTotalsRow reads one user's lifetime projection (zero when none).
func (s *Store) LiveTimeTotalsRow(ctx context.Context, userID int64) (LiveTimeDelta, error) {
	var d LiveTimeDelta
	err := s.pool.QueryRow(ctx,
		`SELECT host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms FROM live_time_totals WHERE user_id = $1`, userID).
		Scan(&d.HostVideoMs, &d.HostAudioMs, &d.CohostVideoMs, &d.CohostAudioMs, &d.HistMs)
	if noRows(err) {
		return LiveTimeDelta{}, nil
	}
	return d, err
}

// LiveTimeDayRow is one accounting day of one user.
type LiveTimeDayRow struct {
	UserID int64
	Day    time.Time
	LiveTimeDelta
	Sessions int
}

// LiveTimeDaysBetween reads a user's day rows in [from, to] (inclusive labels),
// newest first, with the distinct-room count per day from the ledger.
func (s *Store) LiveTimeDaysBetween(ctx context.Context, userID int64, from, to time.Time, limit int) ([]LiveTimeDayRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, day, host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms
		 FROM live_time_daily WHERE user_id = $1 AND day >= $2 AND day <= $3 ORDER BY day DESC LIMIT $4`,
		userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeDayRow
	for rows.Next() {
		var r LiveTimeDayRow
		if err := rows.Scan(&r.UserID, &r.Day, &r.HostVideoMs, &r.HostAudioMs, &r.CohostVideoMs, &r.CohostAudioMs, &r.HistMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LiveTimeSumBetween sums a user's day rows over a label range.
func (s *Store) LiveTimeSumBetween(ctx context.Context, userID int64, from, to time.Time) (LiveTimeDelta, error) {
	var d LiveTimeDelta
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(host_video_ms),0), coalesce(sum(host_audio_ms),0), coalesce(sum(cohost_video_ms),0),
		        coalesce(sum(cohost_audio_ms),0), coalesce(sum(hist_ms),0)
		 FROM live_time_daily WHERE user_id = $1 AND day >= $2 AND day <= $3`, userID, from, to).
		Scan(&d.HostVideoMs, &d.HostAudioMs, &d.CohostVideoMs, &d.CohostAudioMs, &d.HistMs)
	return d, err
}

// LiveTimeMonthRow reads one user's month projection.
func (s *Store) LiveTimeMonthRow(ctx context.Context, userID int64, month time.Time) (LiveTimeDelta, error) {
	var d LiveTimeDelta
	err := s.pool.QueryRow(ctx,
		`SELECT host_video_ms, host_audio_ms, cohost_video_ms, cohost_audio_ms, hist_ms FROM live_time_monthly WHERE user_id = $1 AND month = $2`,
		userID, month).Scan(&d.HostVideoMs, &d.HostAudioMs, &d.CohostVideoMs, &d.CohostAudioMs, &d.HistMs)
	if noRows(err) {
		return LiveTimeDelta{}, nil
	}
	return d, err
}

// LiveTimeSession is one room's verified time for one user.
type LiveTimeSession struct {
	RoomID      int64
	UserID      int64
	Role        int16
	Kind        string
	Title       string
	StartedAt   time.Time
	EndedAt     time.Time
	VerifiedMs  int64
	AudioMs     int64
	VideoMs     int64
	PausedMs    int64
	Segments    int
	Beats       int
	MaxGapMs    int
	EndReason   string
	Source      int16
	RoomEndedAt *time.Time
	RoomEnd     string
}

const liveTimeSessionSQL = `
	SELECT g.room_id, g.user_id, min(g.role), coalesce(min(r.kind),''), coalesce(min(r.title),''),
	       min(g.started_at), max(g.ended_at), sum(g.duration_ms),
	       coalesce(sum(g.duration_ms) FILTER (WHERE g.mode = 1),0), coalesce(sum(g.duration_ms) FILTER (WHERE g.mode = 2),0),
	       coalesce(sum(g.gap_before_ms),0), count(*), coalesce(sum(g.beats),0), coalesce(max(g.max_beat_gap_ms),0),
	       (array_agg(g.end_reason ORDER BY g.segment_no DESC))[1], max(g.source), min(r.ended_at), coalesce(min(r.end_reason),'')
	FROM live_time_segments g LEFT JOIN live_rooms r ON r.id = g.room_id
	WHERE g.user_id = $1 AND g.started_at >= $2 AND g.started_at < $3
	GROUP BY g.room_id, g.user_id
	ORDER BY min(g.started_at) DESC LIMIT $4`

func scanSessions(rows pgx.Rows) ([]LiveTimeSession, error) {
	defer rows.Close()
	var out []LiveTimeSession
	for rows.Next() {
		var x LiveTimeSession
		if err := rows.Scan(&x.RoomID, &x.UserID, &x.Role, &x.Kind, &x.Title, &x.StartedAt, &x.EndedAt, &x.VerifiedMs,
			&x.AudioMs, &x.VideoMs, &x.PausedMs, &x.Segments, &x.Beats, &x.MaxGapMs, &x.EndReason, &x.Source,
			&x.RoomEndedAt, &x.RoomEnd); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// LiveTimeSessionsBetween lists a user's sessions whose segments start in [from, to).
func (s *Store) LiveTimeSessionsBetween(ctx context.Context, userID int64, from, to time.Time, limit int) ([]LiveTimeSession, error) {
	rows, err := s.pool.Query(ctx, liveTimeSessionSQL, userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	return scanSessions(rows)
}

// LiveTimeRoomSegments lists every ledger row of one room (timeline).
func (s *Store) LiveTimeRoomSegments(ctx context.Context, roomID int64, roomStart time.Time) ([]LiveTimeSegment, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+liveTimeSegmentCols+` FROM live_time_segments
		 WHERE room_id = $1 AND started_at >= $2::timestamptz - INTERVAL '1 minute' AND started_at < $2::timestamptz + INTERVAL '13 hours'
		 ORDER BY user_id, segment_no`, roomID, roomStart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeSegment
	for rows.Next() {
		g, err := scanLiveTimeSegment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// LiveTimeRoomAudit lists a room's transitions in order.
func (s *Store) LiveTimeRoomAudit(ctx context.Context, roomID int64) ([]LiveTimeAudit, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, room_id, user_id, segment_id, at, event, request_id, instance_id, detail
		 FROM live_time_audit WHERE room_id = $1 ORDER BY at, id LIMIT 2000`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeAudit
	for rows.Next() {
		var a LiveTimeAudit
		var detail []byte
		if err := rows.Scan(&a.ID, &a.RoomID, &a.UserID, &a.SegmentID, &a.At, &a.Event, &a.RequestID, &a.InstanceID, &detail); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(detail, &a.Detail)
		out = append(out, a)
	}
	return out, rows.Err()
}

// LiveRoomBrief is the room header a timeline needs.
type LiveRoomBrief struct {
	ID        int64
	HostID    int64
	Kind      string
	Title     string
	StartedAt time.Time
	EndedAt   *time.Time
	EndReason string
	ClientID  string
}

// LiveRoomBrief reads one room's header.
func (s *Store) LiveRoomBrief(ctx context.Context, id int64) (LiveRoomBrief, error) {
	var b LiveRoomBrief
	err := s.pool.QueryRow(ctx,
		`SELECT id, host_id, kind, title, started_at, ended_at, coalesce(end_reason,''), coalesce(client_id,'') FROM live_rooms WHERE id = $1`, id).
		Scan(&b.ID, &b.HostID, &b.Kind, &b.Title, &b.StartedAt, &b.EndedAt, &b.EndReason, &b.ClientID)
	if noRows(err) {
		return b, ErrNotFound
	}
	return b, err
}

// LiveTimePlatformDay is one accounting day across the platform.
type LiveTimePlatformDay struct {
	Day   time.Time
	Hosts int
	LiveTimeDelta
}

// LiveTimePlatformDays sums every user per day over a label range.
func (s *Store) LiveTimePlatformDays(ctx context.Context, from, to time.Time) ([]LiveTimePlatformDay, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT day, count(*), sum(host_video_ms), sum(host_audio_ms), sum(cohost_video_ms), sum(cohost_audio_ms), sum(hist_ms)
		 FROM live_time_daily WHERE day >= $1 AND day <= $2 GROUP BY day ORDER BY day DESC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimePlatformDay
	for rows.Next() {
		var r LiveTimePlatformDay
		if err := rows.Scan(&r.Day, &r.Hosts, &r.HostVideoMs, &r.HostAudioMs, &r.CohostVideoMs, &r.CohostAudioMs, &r.HistMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LiveTimeTopHosts lists the users with the most time on one day.
func (s *Store) LiveTimeTopHosts(ctx context.Context, from, to time.Time, limit int) ([]LiveTimeDayRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, min(day), sum(host_video_ms), sum(host_audio_ms), sum(cohost_video_ms), sum(cohost_audio_ms), sum(hist_ms)
		 FROM live_time_daily WHERE day >= $1 AND day <= $2 GROUP BY user_id
		 ORDER BY sum(host_video_ms + host_audio_ms + cohost_video_ms + cohost_audio_ms) DESC LIMIT $3`, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeDayRow
	for rows.Next() {
		var r LiveTimeDayRow
		if err := rows.Scan(&r.UserID, &r.Day, &r.HostVideoMs, &r.HostAudioMs, &r.CohostVideoMs, &r.CohostAudioMs, &r.HistMs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ─── findings / instances / partitions ───────────────────────────────────────

// LiveTimeFinding is one reconciliation result.
type LiveTimeFinding struct {
	ID         int64
	Kind       string
	Severity   int16
	UserID     int64
	RoomID     int64
	Day        *time.Time
	Detail     map[string]any
	FoundAt    time.Time
	ResolvedAt *time.Time
}

// InsertLiveTimeFinding records a finding; an identical open one is kept.
func (s *Store) InsertLiveTimeFinding(ctx context.Context, f LiveTimeFinding) error {
	detail, _ := json.Marshal(f.Detail)
	if f.Detail == nil {
		detail = []byte("{}")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_time_findings (id, kind, severity, user_id, room_id, day, detail)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`,
		f.ID, f.Kind, f.Severity, f.UserID, f.RoomID, f.Day, detail)
	return err
}

// LiveTimeFindings pages open (or all) findings newest first.
func (s *Store) LiveTimeFindings(ctx context.Context, includeResolved bool, beforeID int64, limit int) ([]LiveTimeFinding, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, kind, severity, user_id, room_id, day, detail, found_at, resolved_at FROM live_time_findings
		 WHERE ($1::boolean OR resolved_at IS NULL) AND ($2::bigint = 0 OR id < $2::bigint) ORDER BY id DESC LIMIT $3`,
		includeResolved, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeFinding
	for rows.Next() {
		var f LiveTimeFinding
		var detail []byte
		if err := rows.Scan(&f.ID, &f.Kind, &f.Severity, &f.UserID, &f.RoomID, &f.Day, &detail, &f.FoundAt, &f.ResolvedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(detail, &f.Detail)
		out = append(out, f)
	}
	return out, rows.Err()
}

// ResolveLiveTimeFinding closes one finding.
func (s *Store) ResolveLiveTimeFinding(ctx context.Context, id, by int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE live_time_findings SET resolved_at = now(), resolved_by = $2 WHERE id = $1 AND resolved_at IS NULL`, id, by)
	return err
}

// ResolveLiveTimeFindingsFor closes every open finding of a kind for a user/day (after a rebuild).
func (s *Store) ResolveLiveTimeFindingsFor(ctx context.Context, userID int64, by int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE live_time_findings SET resolved_at = now(), resolved_by = $2 WHERE user_id = $1 AND resolved_at IS NULL`, userID, by)
	return err
}

// OpenLiveTimeFindingCount is the badge number.
func (s *Store) OpenLiveTimeFindingCount(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM live_time_findings WHERE resolved_at IS NULL`).Scan(&n)
	return n, err
}

// RecordInstanceStart writes this process's lifetime row.
func (s *Store) RecordInstanceStart(ctx context.Context, instanceID string, at time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO live_time_instance_runs (instance_id, started_at, seen_at) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, instanceID, at)
	return err
}

// TouchInstance bumps the liveness stamp (one row per checkpoint tick).
func (s *Store) TouchInstance(ctx context.Context, instanceID string, started, at time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_time_instance_runs SET seen_at = GREATEST(seen_at, $3) WHERE instance_id = $1 AND started_at = $2`, instanceID, started, at)
	return err
}

// RecordInstanceStop stamps the graceful stop.
func (s *Store) RecordInstanceStop(ctx context.Context, instanceID string, started, at time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE live_time_instance_runs SET stopped_at = $3, seen_at = GREATEST(seen_at, $3) WHERE instance_id = $1 AND started_at = $2`, instanceID, started, at)
	return err
}

// LiveTimeOpenOfDeadInstances lists open rows whose owning process has
// neither stopped gracefully nor been seen since `deadBefore`. A quiet
// participant on a healthy instance is never in this list.
func (s *Store) LiveTimeOpenOfDeadInstances(ctx context.Context, deadBefore time.Time) ([]LiveTimeOpen, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+liveTimeOpenCols+` FROM live_time_open o
		 WHERE o.owner_seen_at < $1 AND NOT EXISTS (
		   SELECT 1 FROM live_time_instance_runs i
		   WHERE i.instance_id = o.instance_id AND i.stopped_at IS NULL AND i.seen_at >= $1)
		 LIMIT 1000`, deadBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeOpen
	for rows.Next() {
		o, err := scanLiveTimeOpen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// PlatformWasUp reports whether some instance was running throughout
// [from, to]: a gap with no instance alive is the platform's, not the client's.
func (s *Store) PlatformWasUp(ctx context.Context, from, to time.Time) (bool, error) {
	var up bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM live_time_instance_runs
		   WHERE started_at <= $1 AND (stopped_at IS NULL OR stopped_at >= $2))`, from, to).Scan(&up)
	return up, err
}

// EnsureLiveTimePartition creates one monthly partition if missing.
func (s *Store) EnsureLiveTimePartition(ctx context.Context, month time.Time) error {
	name := "live_time_segments_" + month.Format("200601")
	next := month.AddDate(0, 1, 0)
	_, err := s.pool.Exec(ctx,
		`CREATE TABLE IF NOT EXISTS `+name+` PARTITION OF live_time_segments FOR VALUES FROM ('`+
			month.Format("2006-01-02")+`') TO ('`+next.Format("2006-01-02")+`')`)
	return err
}

// LiveTimeDefaultPartitionRows counts rows that landed in the default partition.
func (s *Store) LiveTimeDefaultPartitionRows(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM live_time_segments_default`).Scan(&n)
	return n, err
}

// ─── reconciliation queries ──────────────────────────────────────────────────

// LiveTimeOverlaps finds ledger rows of one user that overlap each other.
func (s *Store) LiveTimeOverlaps(ctx context.Context, since time.Time, limit int) ([][2]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, b.id FROM live_time_segments a
		 JOIN live_time_segments b ON b.user_id = a.user_id AND b.id <> a.id
		   AND b.started_at >= a.started_at AND b.started_at < a.ended_at
		   AND b.started_at >= $1::timestamptz - INTERVAL '13 hours'
		 WHERE a.started_at >= $1::timestamptz LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out [][2]int64
	for rows.Next() {
		var p [2]int64
		if err := rows.Scan(&p[0], &p[1]); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LiveTimeOpenStale lists open rows nobody has checkpointed for longer than age.
func (s *Store) LiveTimeOpenStale(ctx context.Context, before time.Time) ([]LiveTimeOpen, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+liveTimeOpenCols+` FROM live_time_open WHERE owner_seen_at < $1 LIMIT 1000`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeOpen
	for rows.Next() {
		o, err := scanLiveTimeOpen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LiveTimeOpenClosedRooms lists open rows whose room already ended.
func (s *Store) LiveTimeOpenClosedRooms(ctx context.Context) ([]LiveTimeOpen, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+liveTimeOpenCols+` FROM live_time_open o WHERE EXISTS (SELECT 1 FROM live_rooms r WHERE r.id = o.room_id AND r.ended_at IS NOT NULL) LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeOpen
	for rows.Next() {
		o, err := scanLiveTimeOpen(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// LiveTimeEventMismatches finds aggregated segments whose events do not sum to their duration.
func (s *Store) LiveTimeEventMismatches(ctx context.Context, since time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT g.id FROM live_time_segments g
		 LEFT JOIN live_time_events e ON e.segment_id = g.id
		 WHERE g.agg_state = 2 AND g.started_at >= $1
		 GROUP BY g.id, g.duration_ms HAVING coalesce(sum(e.delta_ms),0) <> g.duration_ms LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LiveTimeDailyVsLedger returns users whose day rows disagree with their ledger
// over a window (ledger sliced by the caller's calendar is authoritative; here
// a cheap total-vs-total check over the whole window catches drift).
func (s *Store) LiveTimeTotalsVsDaily(ctx context.Context, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT t.user_id FROM live_time_totals t
		 JOIN (SELECT user_id, sum(host_video_ms + host_audio_ms + cohost_video_ms + cohost_audio_ms) ms FROM live_time_daily GROUP BY user_id) d
		   ON d.user_id = t.user_id
		 WHERE d.ms <> t.host_video_ms + t.host_audio_ms + t.cohost_video_ms + t.cohost_audio_ms LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LiveTimeDaysOfUser lists the distinct day labels a user's ledger touched (rebuild scope).
func (s *Store) LiveTimeDayLabels(ctx context.Context, userID int64) ([]time.Time, error) {
	rows, err := s.pool.Query(ctx, `SELECT day FROM live_time_daily WHERE user_id = $1 ORDER BY day`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ─── backfill sources ────────────────────────────────────────────────────────

// BackfillRoom is one historical room without a ledger row yet.
type BackfillRoom struct {
	ID        int64
	HostID    int64
	Kind      string
	StartedAt time.Time
	EndedAt   time.Time
	EndReason string
}

// LiveRoomsForBackfill pages ended rooms that have no host ledger row.
func (s *Store) LiveRoomsForBackfill(ctx context.Context, afterID int64, limit int) ([]BackfillRoom, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.host_id, r.kind, r.started_at, r.ended_at, coalesce(r.end_reason,'')
		 FROM live_rooms r
		 WHERE r.ended_at IS NOT NULL AND r.id > $1::bigint
		   AND NOT EXISTS (SELECT 1 FROM live_time_segments g WHERE g.room_id = r.id AND g.user_id = r.host_id
		                   AND g.started_at >= r.started_at - INTERVAL '1 minute' AND g.started_at < r.started_at + INTERVAL '13 hours')
		   -- an open row still to be closed by the reconciler would otherwise double this room
		   AND NOT EXISTS (SELECT 1 FROM live_time_open o WHERE o.room_id = r.id)
		 ORDER BY r.id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BackfillRoom
	for rows.Next() {
		var b BackfillRoom
		if err := rows.Scan(&b.ID, &b.HostID, &b.Kind, &b.StartedAt, &b.EndedAt, &b.EndReason); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// BackfillSeat is one historical sitting.
type BackfillSeat struct {
	ID     int64
	UserID int64
	SatAt  time.Time
	LeftAt *time.Time
}

// SeatSessionsOfRoom lists a room's sittings (backfill).
func (s *Store) SeatSessionsOfRoom(ctx context.Context, roomID int64) ([]BackfillSeat, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, sat_at, left_at FROM live_seat_sessions WHERE room_id = $1 ORDER BY sat_at`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BackfillSeat
	for rows.Next() {
		var b BackfillSeat
		if err := rows.Scan(&b.ID, &b.UserID, &b.SatAt, &b.LeftAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// OpenSeatRow is one sitting still open (reload rebuilds the stage from it).
type OpenSeatRow struct {
	ID     int64
	UserID int64
	Seat   int
	SatAt  time.Time
}

// OpenSeatRows lists a room's open sittings.
func (s *Store) OpenSeatRows(ctx context.Context, roomID int64) ([]OpenSeatRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, user_id, seat, sat_at FROM live_seat_sessions WHERE room_id = $1 AND left_at IS NULL ORDER BY sat_at`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenSeatRow
	for rows.Next() {
		var r OpenSeatRow
		if err := rows.Scan(&r.ID, &r.UserID, &r.Seat, &r.SatAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ─── live_rooms additions ────────────────────────────────────────────────────

// InsertLiveRoomTx writes the room row inside the caller's transaction (with
// the start idempotency key). A unique violation on live_rooms_one_open means
// another open room exists for this host.
func (s *Store) InsertLiveRoomTx(ctx context.Context, db DB, r LiveRoom, clientID string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_rooms (id, host_id, kind, title, started_at, cover_url, tint, audience, password_hash, heartbeat_at, seats, stage_requests, client_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $5, $10, $11, NULLIF($12, ''))
		 ON CONFLICT (id) DO NOTHING`,
		r.ID, r.HostID, r.Kind, r.Title, r.StartedAt, r.CoverURL, r.Tint, r.Audience, r.PasswordHash, r.Seats, r.StageRequests, clientID)
	return err
}

// EndLiveRoomTx finalises the row inside the caller's transaction.
func (s *Store) EndLiveRoomTx(ctx context.Context, db DB, id int64, endedAt time.Time, st LiveRoomStats, reason string) error {
	_, err := db.Exec(ctx,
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

// OpenLiveRoomOfHost reads the host's open room id and start key, if any.
func (s *Store) OpenLiveRoomOfHost(ctx context.Context, host int64) (id int64, clientID string, startedAt time.Time, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT id, coalesce(client_id,''), started_at FROM live_rooms WHERE host_id = $1 AND ended_at IS NULL`, host).
		Scan(&id, &clientID, &startedAt)
	if noRows(err) {
		return 0, "", time.Time{}, nil
	}
	return
}

// OpenSeatSessionTx / CloseSeatSessionTx / CloseRoomSeatSessionsTx: the seat
// rows inside the ledger transaction.
func (s *Store) OpenSeatSessionTx(ctx context.Context, db DB, id, roomID, userID int64, seat int, satAt time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO live_seat_sessions (id, room_id, user_id, seat, sat_at) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
		id, roomID, userID, seat, satAt)
	return err
}

func (s *Store) CloseSeatSessionTx(ctx context.Context, db DB, id int64, leftAt time.Time) error {
	_, err := db.Exec(ctx, `UPDATE live_seat_sessions SET left_at = $2 WHERE id = $1 AND left_at IS NULL`, id, leftAt)
	return err
}

func (s *Store) CloseRoomSeatSessionsTx(ctx context.Context, db DB, roomID int64, leftAt time.Time) error {
	_, err := db.Exec(ctx, `UPDATE live_seat_sessions SET left_at = $2 WHERE room_id = $1 AND left_at IS NULL`, roomID, leftAt)
	return err
}

// DropLiveTimeOpen removes a user's open time row with no ledger write. Used
// only when a ledger close has failed and the host must not stay stuck; the
// reconciler / audit will flag the missing segment.
func (s *Store) DropLiveTimeOpen(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM live_time_open WHERE user_id = $1`, userID)
	return err
}
