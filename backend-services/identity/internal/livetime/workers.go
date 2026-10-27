package livetime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"xani.dev/identity/internal/store"
)

// ─── aggregator ──────────────────────────────────────────────────────────────

const (
	aggBatch     = 500
	aggPoll      = 2 * time.Second
	rebuildPage  = 2000
	rebuildSleep = 5 * time.Second // let in-flight aggregator batches drain after the halt flag
)

// RunAggregator folds closed segments into the day / month / lifetime
// projections and the reward outbox. Wakes on every close, polls otherwise.
// Halts (and reports) when the projections were built with a different
// calendar than settings now say — a rebuild must run first.
func (s *Service) RunAggregator(ctx context.Context) {
	t := time.NewTicker(aggPoll)
	defer t.Stop()
	for {
		for {
			n, err := s.aggregateBatch(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.metrics.AggFailures.Add(1)
				slog.Warn("livetime: aggregate", "err", err)
				break
			}
			if n < aggBatch {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.aggWake:
		case <-t.C:
		}
	}
}

type dayKey struct {
	user int64
	day  Day
}

// aggregateBatch processes up to aggBatch claimed segments in one transaction.
func (s *Service) aggregateBatch(ctx context.Context) (int, error) {
	cal := s.Calendar()
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	meta, err := s.st.LiveTimeAggMeta(ctx, tx)
	if err != nil {
		return 0, err
	}
	if rebuildInFlight(meta) {
		s.metrics.AggHalted.Store(true)
		// A rebuild that stopped publishing progress (the process that ran
		// it is gone) would hold the aggregator forever; start it over.
		if rebuildStale(meta, time.Now()) {
			s.autoRebuild(cal, "stale rebuild")
		}
		return 0, nil
	}
	if !metaMatches(meta, cal) {
		if !s.metrics.AggHalted.Swap(true) {
			slog.Error("livetime: aggregator halted, projections built with another calendar",
				"meta_tz", meta.DayTZ, "meta_start", meta.DayStartMin, "settings_tz", cal.Loc.String(), "settings_start", cal.DayStartMin)
			_ = s.st.InsertLiveTimeFinding(ctx, store.LiveTimeFinding{
				ID: s.ids(), Kind: "tz_mismatch", Severity: 3,
				Detail: map[string]any{"meta_tz": meta.DayTZ, "meta_day_start_min": meta.DayStartMin, "settings_tz": cal.Loc.String(), "settings_day_start_min": cal.DayStartMin},
			})
			s.metrics.Findings.Add(1)
		}
		// Projections are derived from the ledger: re-project under the
		// calendar settings now say, rather than stay dark until an admin
		// finds the finding.
		s.autoRebuild(cal, "calendar mismatch")
		return 0, nil
	}
	s.metrics.AggHalted.Store(false)

	segs, err := s.st.ClaimLiveTimeSegments(ctx, tx, aggBatch)
	if err != nil || len(segs) == 0 {
		return 0, err
	}

	// Slice every segment, collect the (user, day) keys, lock them in a
	// fixed order so a concurrent per-day rebuild (same lock) serialises.
	type piece struct {
		seg   store.LiveTimeSegment
		slice Slice
		delta store.LiveTimeDelta
	}
	pieces := make([]piece, 0, len(segs)*2)
	keys := map[dayKey]struct{}{}
	for _, g := range segs {
		if g.DurationMs == 0 {
			continue
		}
		for _, sl := range cal.DaySlices(g.StartedAt, g.EndedAt) {
			if sl.Ms == 0 {
				continue
			}
			pieces = append(pieces, piece{seg: g, slice: sl, delta: deltaFor(g, sl.Ms)})
			keys[dayKey{g.UserID, sl.Day}] = struct{}{}
		}
	}
	sorted := make([]dayKey, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].user != sorted[j].user {
			return sorted[i].user < sorted[j].user
		}
		return sorted[i].day.Before(sorted[j].day)
	})
	for _, k := range sorted {
		if err := s.st.LockLiveTimeDaily(ctx, tx, k.user, k.day.Date()); err != nil {
			return 0, err
		}
	}

	totals := map[int64]store.LiveTimeDelta{}
	for _, p := range pieces {
		rev, err := s.st.UpsertLiveTimeDaily(ctx, tx, p.seg.UserID, p.slice.Day.Date(), p.delta)
		if err != nil {
			return 0, err
		}
		if err := s.st.UpsertLiveTimeMonthly(ctx, tx, p.seg.UserID, MonthOf(p.slice.Day).Date(), p.delta); err != nil {
			return 0, err
		}
		if err := s.st.InsertLiveTimeEvent(ctx, tx, store.LiveTimeEvent{
			ID: s.ids(), UserID: p.seg.UserID, SegmentID: p.seg.ID, RoomID: p.seg.RoomID, Day: p.slice.Day.Date(),
			Role: p.seg.Role, Mode: p.seg.Mode, DeltaMs: p.slice.Ms, DailyRev: rev, CalcVersion: p.seg.CalcVersion,
		}); err != nil {
			return 0, err
		}
		totals[p.seg.UserID] = totals[p.seg.UserID].Add(p.delta)
	}
	users := make([]int64, 0, len(totals))
	for u := range totals {
		users = append(users, u)
	}
	sort.Slice(users, func(i, j int) bool { return users[i] < users[j] })
	for _, u := range users {
		if err := s.st.UpsertLiveTimeTotals(ctx, tx, u, totals[u]); err != nil {
			return 0, err
		}
	}

	ids := make([]int64, len(segs))
	starts := make([]time.Time, len(segs))
	for i, g := range segs {
		ids[i], starts[i] = g.ID, g.StartedAt
	}
	if err := s.st.MarkLiveTimeAggregated(ctx, tx, ids, starts); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	s.metrics.AggBatches.Add(1)
	s.metrics.AggSegments.Add(int64(len(segs)))
	return len(segs), nil
}

func deltaFor(g store.LiveTimeSegment, ms int64) store.LiveTimeDelta {
	var d store.LiveTimeDelta
	switch {
	case g.Role == RoleHost && g.Mode == ModeAudio:
		d.HostAudioMs = ms
	case g.Role == RoleHost:
		d.HostVideoMs = ms
	case g.Mode == ModeAudio:
		d.CohostAudioMs = ms
	default:
		d.CohostVideoMs = ms
	}
	if g.Source == SourceBackfill {
		d.HistMs = ms
	}
	return d
}

func metaMatches(m store.LiveTimeAggMeta, c Calendar) bool {
	return m.DayTZ == c.Loc.String() && m.DayStartMin == c.DayStartMin && m.WeekStart == int(c.WeekStart)
}

func rebuildInFlight(m store.LiveTimeAggMeta) bool {
	return len(m.RebuildState) > 2 && strings.Contains(string(m.RebuildState), `"phase":"running"`)
}

// rebuildStaleAfter: a running rebuild publishes progress every page; this
// long without one means the process running it is gone.
const rebuildStaleAfter = 10 * time.Minute

// autoRebuildBackoff bounds how often a halted aggregator retries the rebuild.
const autoRebuildBackoff = 5 * time.Minute

// rebuildStale reports a "running" state nobody has updated for too long.
func rebuildStale(m store.LiveTimeAggMeta, now time.Time) bool {
	if rebuildRunning.Load() {
		return false // this process is running it
	}
	var p RebuildProgress
	if err := json.Unmarshal(m.RebuildState, &p); err != nil || p.Phase != "running" {
		return false
	}
	last := p.UpdatedAt
	if last.IsZero() {
		last = p.StartedAt
	}
	return !last.IsZero() && now.Sub(last) > rebuildStaleAfter
}

// autoRebuild starts a full re-projection in the background, at most once
// per backoff window per process. RebuildAll itself refuses to run twice.
func (s *Service) autoRebuild(cal Calendar, why string) {
	now := time.Now().UnixMilli()
	last := s.lastAutoRebuildMs.Load()
	if now-last < autoRebuildBackoff.Milliseconds() || !s.lastAutoRebuildMs.CompareAndSwap(last, now) {
		return
	}
	slog.Warn("livetime: starting automatic rebuild", "why", why, "tz", cal.Loc.String(), "day_start", cal.DayStartString())
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		if err := s.RebuildAll(ctx, cal); err != nil && !errors.Is(err, errRebuildRunning) {
			slog.Error("livetime: automatic rebuild", "why", why, "err", err)
		}
	}()
}

// AggregatorState is the health line for the dashboard.
type AggregatorState struct {
	Halted       bool       `json:"halted"`
	MetaTZ       string     `json:"meta_tz"`
	MetaDayStart string     `json:"meta_day_start"`
	MetaWeek     string     `json:"meta_week_start"`
	SettingsTZ   string     `json:"settings_tz"`
	SettingsDay  string     `json:"settings_day_start"`
	SettingsWeek string     `json:"settings_week_start"`
	ActivatedAt  time.Time  `json:"activated_at"`
	Rebuild      any        `json:"rebuild,omitempty"`
	Backlog      int64      `json:"backlog"`
	OldestOpen   *time.Time `json:"oldest_open,omitempty"`
}

// ─── rebuild ─────────────────────────────────────────────────────────────────

// RebuildDay recomputes one user's one accounting day from the ledger under
// the active calendar, then the month and lifetime rows. Serialises with the
// aggregator on the day lock.
func (s *Service) RebuildDay(ctx context.Context, userID int64, day Day) (store.LiveTimeDelta, error) {
	cal := s.Calendar()
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.LiveTimeDelta{}, err
	}
	defer tx.Rollback(ctx)
	if err := s.st.LockLiveTimeDaily(ctx, tx, userID, day.Date()); err != nil {
		return store.LiveTimeDelta{}, err
	}
	from, to := cal.Window(day, day)
	segs, err := s.st.LiveTimeSegmentsForUserBetween(ctx, tx, userID, from, to)
	if err != nil {
		return store.LiveTimeDelta{}, err
	}
	var sum store.LiveTimeDelta
	for _, g := range segs {
		for _, sl := range cal.DaySlices(g.StartedAt, g.EndedAt) {
			if sl.Day == day {
				sum = sum.Add(deltaFor(g, sl.Ms))
			}
		}
	}
	if err := s.st.SetLiveTimeDaily(ctx, tx, userID, day.Date(), sum); err != nil {
		return sum, err
	}
	m := MonthOf(day)
	if err := s.st.RebuildLiveTimeMonthlyFromDaily(ctx, tx, userID, m.Date(), NextMonth(day).Date()); err != nil {
		return sum, err
	}
	if err := s.st.RebuildLiveTimeTotals(ctx, tx, userID); err != nil {
		return sum, err
	}
	return sum, tx.Commit(ctx)
}

// RebuildUser recomputes every accounting day a user's ledger touches.
func (s *Service) RebuildUser(ctx context.Context, userID int64) (int, error) {
	cal := s.Calendar()
	days := map[Day]struct{}{}
	labels, err := s.st.LiveTimeDayLabels(ctx, userID)
	if err != nil {
		return 0, err
	}
	for _, l := range labels {
		days[DayFromDate(l)] = struct{}{}
	}
	segs, err := s.st.LiveTimeSegmentsForUserBetween(ctx, s.st.Pool(), userID, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Now().Add(48*time.Hour))
	if err != nil {
		return 0, err
	}
	for _, g := range segs {
		for _, sl := range cal.DaySlices(g.StartedAt, g.EndedAt) {
			days[sl.Day] = struct{}{}
		}
	}
	list := make([]Day, 0, len(days))
	for d := range days {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Before(list[j]) })
	for _, d := range list {
		if _, err := s.RebuildDay(ctx, userID, d); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// RebuildProgress is published in agg_meta.rebuild_state.
type RebuildProgress struct {
	Phase     string    `json:"phase"` // running · done · failed
	TZ        string    `json:"tz"`
	DayStart  string    `json:"day_start"`
	WeekStart string    `json:"week_start"`
	StartedAt time.Time `json:"started_at"`
	Segments  int64     `json:"segments"`
	UpdatedAt time.Time `json:"updated_at"`
	Error     string    `json:"error,omitempty"`
}

var rebuildRunning atomic.Bool

var errRebuildRunning = errors.New("a rebuild is already running")

// RebuildAll re-projects the whole ledger under cal into shadow tables and
// swaps them in with the new calendar in one transaction. The aggregator
// halts while the rebuild flag is set, so no segment is lost between the
// page walk and the swap. Totals are calendar-independent and untouched.
func (s *Service) RebuildAll(ctx context.Context, cal Calendar) error {
	if !rebuildRunning.CompareAndSwap(false, true) {
		return errRebuildRunning
	}
	defer rebuildRunning.Store(false)

	prog := RebuildProgress{Phase: "running", TZ: cal.Loc.String(), DayStart: cal.DayStartString(), WeekStart: strings.ToLower(cal.WeekStart.String()), StartedAt: time.Now(), UpdatedAt: time.Now()}
	fail := func(err error) error {
		prog.Phase, prog.Error, prog.UpdatedAt = "failed", err.Error(), time.Now()
		_ = s.st.SetLiveTimeRebuildState(ctx, prog)
		slog.Error("livetime: rebuild-all failed", "err", err)
		return err
	}
	if err := s.st.SetLiveTimeRebuildState(ctx, prog); err != nil {
		return err
	}
	// Any aggregator batch that read the meta row before the flag commits
	// finishes within this window; everything after sees the flag and halts.
	select {
	case <-ctx.Done():
		return fail(ctx.Err())
	case <-time.After(rebuildSleep):
	}
	if err := s.st.PrepareLiveTimeShadow(ctx); err != nil {
		return fail(err)
	}
	var afterStart time.Time
	var afterID int64
	for {
		page, err := s.st.LiveTimeSegmentsPage(ctx, afterStart, afterID, rebuildPage)
		if err != nil {
			return fail(err)
		}
		if len(page) == 0 {
			break
		}
		tx, err := s.st.Begin(ctx)
		if err != nil {
			return fail(err)
		}
		for _, g := range page {
			for _, sl := range cal.DaySlices(g.StartedAt, g.EndedAt) {
				if sl.Ms == 0 {
					continue
				}
				if err := s.st.AddLiveTimeShadow(ctx, tx, g.UserID, sl.Day.Date(), MonthOf(sl.Day).Date(), deltaFor(g, sl.Ms)); err != nil {
					tx.Rollback(ctx)
					return fail(err)
				}
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return fail(err)
		}
		last := page[len(page)-1]
		afterStart, afterID = last.StartedAt, last.ID
		prog.Segments += int64(len(page))
		prog.UpdatedAt = time.Now()
		_ = s.st.SetLiveTimeRebuildState(ctx, prog)
		if len(page) < rebuildPage {
			break
		}
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback(ctx)
	if err := s.st.SwapLiveTimeProjections(ctx, tx); err != nil {
		return fail(err)
	}
	if err := s.st.SetLiveTimeAggMeta(ctx, tx, cal.Loc.String(), cal.DayStartMin, int(cal.WeekStart)); err != nil {
		return fail(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fail(err)
	}
	slog.Info("livetime: rebuild-all done", "segments", prog.Segments, "tz", prog.TZ, "day_start", prog.DayStart)
	s.wakeAggregator()
	return nil
}

// ─── checkpoints ─────────────────────────────────────────────────────────────

// RunCheckpoints persists proofs on the adaptive interval until ctx ends.
// The final checkpoint belongs to Shutdown, which the caller runs after.
func (s *Service) RunCheckpoints(ctx context.Context) {
	for {
		d := s.CheckpointInterval()
		select {
		case <-ctx.Done():
			return
		case <-time.After(d):
		}
		cctx, cancel := context.WithTimeout(context.Background(), d)
		s.Checkpoint(cctx, time.Now())
		cancel()
	}
}

// ─── reconciler ──────────────────────────────────────────────────────────────

const (
	reconcileEvery = 5 * time.Minute
	instanceDead   = 3 * time.Minute
)

// RunReconciler periodically proves the ledger against itself and against
// the room tables and records findings; it also finalises open rows whose
// owning process died without a graceful stop.
func (s *Service) RunReconciler(ctx context.Context) {
	t := time.NewTicker(reconcileEvery)
	defer t.Stop()
	// First pass shortly after boot so a crash's leftovers surface fast.
	first := time.NewTimer(30 * time.Second)
	defer first.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-first.C:
		case <-t.C:
		}
		s.Reconcile(ctx, time.Now())
	}
}

// Reconcile runs one pass.
func (s *Service) Reconcile(ctx context.Context, now time.Time) {
	found := 0
	note := func(f store.LiveTimeFinding) {
		f.ID = s.ids()
		if err := s.st.InsertLiveTimeFinding(ctx, f); err == nil {
			found++
		}
	}

	// 1. Rows of dead processes: close under the presence rule.
	if rows, err := s.st.LiveTimeOpenOfDeadInstances(ctx, now.Add(-instanceDead)); err == nil {
		for _, o := range rows {
			if s.ownsLocked(o.UserID, o.SegmentID) {
				continue // adopted by this process since the query
			}
			reason := ReasonHostLost
			if o.Role == RoleCohost {
				reason = ReasonDropped
			}
			if err := s.closeStray(ctx, o, reason, now, map[string]any{"reconciler": true, "dead_instance": o.InstanceID}); err != nil {
				slog.Warn("livetime: reconcile close dead-instance row", "user", o.UserID, "err", err)
				continue
			}
			note(store.LiveTimeFinding{Kind: "open_dead_instance", Severity: 2, UserID: o.UserID, RoomID: o.RoomID,
				Detail: map[string]any{"instance_id": o.InstanceID, "last_seen": o.LastSeenAt.UTC().Format(time.RFC3339), "closed_as": reason}})
		}
	} else {
		slog.Warn("livetime: reconcile dead instances", "err", err)
	}

	// 2. Open rows whose room already ended (a close that lost its ledger half).
	if rows, err := s.st.LiveTimeOpenClosedRooms(ctx); err == nil {
		for _, o := range rows {
			reason := ReasonRoomEnded
			if err := s.closeStray(ctx, o, reason, now, map[string]any{"reconciler": true, "room_closed": true}); err != nil {
				continue
			}
			note(store.LiveTimeFinding{Kind: "open_in_closed_room", Severity: 3, UserID: o.UserID, RoomID: o.RoomID,
				Detail: map[string]any{"last_seen": o.LastSeenAt.UTC().Format(time.RFC3339)}})
		}
	}

	// 3. Overlapping ledger rows for one user (should be impossible: PK user_id on open).
	if pairs, err := s.st.LiveTimeOverlaps(ctx, now.Add(-48*time.Hour), 200); err == nil {
		for _, p := range pairs {
			note(store.LiveTimeFinding{Kind: "overlap", Severity: 3, Detail: map[string]any{"segment_a": p[0], "segment_b": p[1]}})
		}
	}

	// 4. Events that do not sum to their segment.
	if ids, err := s.st.LiveTimeEventMismatches(ctx, now.Add(-48*time.Hour), 200); err == nil {
		for _, id := range ids {
			note(store.LiveTimeFinding{Kind: "event_mismatch", Severity: 3, Detail: map[string]any{"segment_id": id}})
		}
	}

	// 5. Lifetime vs sum of days.
	if users, err := s.st.LiveTimeTotalsVsDaily(ctx, 200); err == nil {
		for _, u := range users {
			note(store.LiveTimeFinding{Kind: "totals_drift", Severity: 2, UserID: u})
		}
	}

	// 6. Rows that fell into the default partition (a month nobody created).
	if n, err := s.st.LiveTimeDefaultPartitionRows(ctx); err == nil && n > 0 {
		note(store.LiveTimeFinding{Kind: "default_partition_rows", Severity: 2, Detail: map[string]any{"rows": n}})
	}

	if found > 0 {
		s.metrics.Findings.Add(int64(found))
		slog.Warn("livetime: reconcile findings", "n", found)
	}
}

func (s *Service) ownsLocked(userID, segID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.byUser[userID]
	return t != nil && t.open.SegmentID == segID
}

// closeStray finalises a persisted open row this process does not track,
// using its checkpointed proof. Nothing in memory changes.
func (s *Service) closeStray(ctx context.Context, o store.LiveTimeOpen, reason string, now time.Time, extra map[string]any) error {
	s.lockUser(o.UserID)
	defer s.unlockUser(o.UserID)
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	brief, err := s.st.LiveRoomBrief(ctx, o.RoomID)
	roomStart := time.Time{}
	if err == nil {
		roomStart = brief.StartedAt
	}
	end, rule := s.endFor(o, o.LastSeenAt, roomStart, now, reason)
	if brief.EndedAt != nil && brief.EndedAt.Before(end) {
		end, rule = *brief.EndedAt, "room_end"
	}
	d := map[string]any{"rule": rule, "stray": true}
	for k, v := range extra {
		d[k] = v
	}
	ok, err := s.closeRow(ctx, tx, o, nil, end, reason, now, d)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// A track for this very segment (a sit that raced a room end) has no
	// row any more; drop it so the registry cannot leak or count further.
	s.mu.Lock()
	if t := s.byUser[o.UserID]; t != nil && t.open.SegmentID == o.SegmentID {
		s.dropTrackLocked(o.UserID)
	}
	s.mu.Unlock()
	if ok {
		s.metrics.Closed.Add(1)
		s.metrics.reason(reason)
		s.wakeAggregator()
	}
	return nil
}

// ─── partitions ──────────────────────────────────────────────────────────────

// RunPartitionMaintainer keeps three months of ledger partitions ahead.
func (s *Service) RunPartitionMaintainer(ctx context.Context) {
	s.ensurePartitions(ctx, time.Now())
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.ensurePartitions(ctx, time.Now())
		}
	}
}

func (s *Service) ensurePartitions(ctx context.Context, now time.Time) {
	y, m, _ := now.UTC().Date()
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= 3; i++ {
		if err := s.st.EnsureLiveTimePartition(ctx, first.AddDate(0, i, 0)); err != nil {
			slog.Warn("livetime: ensure partition", "month", first.AddDate(0, i, 0).Format("2006-01"), "err", err)
		}
	}
}

// ─── backfill ────────────────────────────────────────────────────────────────

// Backfill writes ledger rows for rooms that ended before the ledger existed
// (source=2, calc_version=0). Durations are normalised to the room cap and
// marked historical; they are never confused with verified time. Returns the
// number of rooms processed.
func (s *Service) Backfill(ctx context.Context, maxRooms int) (int, error) {
	var after int64
	done := 0
	for done < maxRooms {
		limit := 200
		if rem := maxRooms - done; rem < limit {
			limit = rem
		}
		rooms, err := s.st.LiveRoomsForBackfill(ctx, after, limit)
		if err != nil {
			return done, err
		}
		if len(rooms) == 0 {
			break
		}
		for _, r := range rooms {
			if err := s.backfillRoom(ctx, r); err != nil {
				return done, fmt.Errorf("room %d: %w", r.ID, err)
			}
			after = r.ID
			done++
		}
		if len(rooms) < limit {
			break
		}
	}
	if done > 0 {
		s.wakeAggregator()
	}
	return done, nil
}

func (s *Service) backfillRoom(ctx context.Context, r store.BackfillRoom) error {
	end := r.EndedAt
	if capAt := r.StartedAt.Add(s.cfg.MaxLength); end.After(capAt) {
		end = capAt
	}
	if end.Before(r.StartedAt) {
		end = r.StartedAt
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	now := time.Now()
	host := store.LiveTimeSegment{
		ID: s.ids(), RoomID: r.ID, UserID: r.HostID, Role: RoleHost, Mode: ModeOf(r.Kind), SegmentNo: 1,
		Ref: refOf(r.ID, RoleHost, 0, 1), StartedAt: r.StartedAt, EndedAt: end, DurationMs: end.Sub(r.StartedAt).Milliseconds(),
		EndReason: nonEmpty(r.EndReason, "historical"), LastSeenAt: end, AllowanceMs: 0, CalcVersion: 0,
		InstanceID: s.instanceID, Source: SourceBackfill,
	}
	if err := s.st.InsertLiveTimeSegment(ctx, tx, host); err != nil {
		return err
	}
	seats, err := s.st.SeatSessionsOfRoom(ctx, r.ID)
	if err != nil {
		return err
	}
	for _, st := range seats {
		if st.UserID == r.HostID {
			continue
		}
		left := end
		if st.LeftAt != nil && st.LeftAt.Before(end) {
			left = *st.LeftAt
		}
		sat := st.SatAt
		if sat.Before(r.StartedAt) {
			sat = r.StartedAt
		}
		if !left.After(sat) {
			continue
		}
		seg := store.LiveTimeSegment{
			ID: s.ids(), RoomID: r.ID, UserID: st.UserID, Role: RoleCohost, Mode: ModeOf(r.Kind), SegmentNo: 1,
			Ref: refOf(r.ID, RoleCohost, st.ID, 1), StartedAt: sat, EndedAt: left, DurationMs: left.Sub(sat).Milliseconds(),
			EndReason: "historical", LastSeenAt: left, CalcVersion: 0, InstanceID: s.instanceID, Source: SourceBackfill,
		}
		if err := s.st.InsertLiveTimeSegment(ctx, tx, seg); err != nil {
			return err
		}
	}
	if err := s.audit(ctx, tx, r.ID, r.HostID, host.ID, now, EvBackfill, "", map[string]any{
		"room_started": r.StartedAt.UTC().Format(time.RFC3339), "room_ended": r.EndedAt.UTC().Format(time.RFC3339),
		"duration_ms": host.DurationMs, "cohosts": len(seats),
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ─── metrics ─────────────────────────────────────────────────────────────────

// WriteMetrics emits the counters in Prometheus text exposition format.
func (s *Service) WriteMetrics(w io.Writer) {
	m := &s.metrics
	line := func(name, help string, v int64) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n%s %d\n", name, help, name, name, v)
	}
	gauge := func(name, help string, v int64) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", name, help, name, name, v)
	}
	gauge("livetime_open_segments", "open segments tracked by this process", int64(s.OpenCount()))
	line("livetime_segments_opened_total", "segments opened", m.Opened.Load())
	line("livetime_segments_closed_total", "segments closed", m.Closed.Load())
	line("livetime_splits_total", "gap splits applied", m.Splits.Load())
	line("livetime_checkpoints_total", "checkpoint ticks", m.Checkpoints.Load())
	line("livetime_checkpoint_rows_total", "proof rows persisted", m.CheckpointRows.Load())
	gauge("livetime_checkpoint_interval_ms", "current checkpoint interval", m.LastCheckpointInterval.Load())
	line("livetime_duplicate_opens_total", "replayed opens", m.DupRefused.Load())
	line("livetime_clock_steps_total", "ends clamped to start", m.ClockSteps.Load())
	line("livetime_stale_beats_total", "heartbeats for a room the user is not in", m.StaleBeats.Load())
	line("livetime_close_errors_total", "close transactions that failed", m.CloseErrors.Load())
	line("livetime_agg_batches_total", "aggregator batches", m.AggBatches.Load())
	line("livetime_agg_segments_total", "segments aggregated", m.AggSegments.Load())
	line("livetime_agg_failures_total", "aggregator batch failures", m.AggFailures.Load())
	halted := int64(0)
	if m.AggHalted.Load() {
		halted = 1
	}
	gauge("livetime_agg_halted", "1 when the aggregator is halted on a calendar mismatch or rebuild", halted)
	line("livetime_findings_total", "reconciliation findings recorded", m.Findings.Load())
	fmt.Fprintf(w, "# HELP livetime_closes_by_reason_total segment closes by end reason\n# TYPE livetime_closes_by_reason_total counter\n")
	m.ByReason.Range(func(k, v any) bool {
		fmt.Fprintf(w, "livetime_closes_by_reason_total{reason=%q} %d\n", k.(string), v.(*atomic.Int64).Load())
		return true
	})
}

// ─── reads for APIs ──────────────────────────────────────────────────────────

// UserNow is a user's running figure merged with projections.
type UserNow struct {
	TodayMs    int64 `json:"today_ms"`
	WeekMs     int64 `json:"week_ms"`
	MonthMs    int64 `json:"month_ms"`
	LifetimeMs int64 `json:"lifetime_ms"`
	HistMs     int64 `json:"historical_ms"`
	Live       bool  `json:"live"`
	RoomID     int64 `json:"room_id,omitempty"`
	RunningMs  int64 `json:"running_ms"` // the open segment's verified part, not yet in the ledger
	Counting   bool  `json:"counting"`
	PausedMs   int64 `json:"paused_ms"`
	Pending    int64 `json:"pending_ms"` // closed, not yet aggregated (ledger-only)
	// ByDay is the time NOT yet in live_time_daily (pending segments + the
	// open session), per business-day label, so a by-day display can put
	// each slice on its own day instead of lumping it all into today.
	ByDay map[string]int64 `json:"by_day,omitempty"`
}

// UserNow composes today / week / month / lifetime for a user at `now`,
// including the open segment and segments closed but not yet aggregated, so
// the host, the dashboard and the ledger agree to the second.
func (s *Service) UserNow(ctx context.Context, userID int64, now time.Time) (UserNow, error) {
	cal := s.Calendar()
	today := cal.DayOf(now)
	week := cal.WeekOf(today)
	month := MonthOf(today)
	out := UserNow{ByDay: map[string]int64{}}

	tot, err := s.st.LiveTimeTotalsRow(ctx, userID)
	if err != nil {
		return out, err
	}
	out.LifetimeMs, out.HistMs = tot.Total(), tot.HistMs
	d, err := s.st.LiveTimeSumBetween(ctx, userID, today.Date(), today.Date())
	if err != nil {
		return out, err
	}
	out.TodayMs = d.Total()
	w, err := s.st.LiveTimeSumBetween(ctx, userID, week.Date(), today.Date())
	if err != nil {
		return out, err
	}
	out.WeekMs = w.Total()
	mrow, err := s.st.LiveTimeMonthRow(ctx, userID, month.Date())
	if err != nil {
		return out, err
	}
	out.MonthMs = mrow.Total()

	// Closed but not yet folded in: slice them exactly like the aggregator will.
	pending, err := s.st.LiveTimePendingForUser(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, g := range pending {
		for _, sl := range cal.DaySlices(g.StartedAt, g.EndedAt) {
			out.Pending += sl.Ms
			s.addLive(&out, cal, sl, today, week, month)
		}
	}

	// The open segment, bounded by presence.
	s.mu.Lock()
	t := s.byUser[userID]
	var open store.LiveTimeOpen
	var pend []pendingSplit
	var pf proof
	if t != nil {
		open, pend, pf = t.open, append([]pendingSplit(nil), t.pending...), t.proof
	}
	s.mu.Unlock()
	if t != nil {
		out.Live, out.RoomID = true, open.RoomID
		nowMs := now.UnixMilli()
		allow := int64(open.AllowanceMs)
		startMs := open.StartedAt.UnixMilli()
		for _, p := range pend {
			oldEnd := min64(p.lastSeenMs+allow, p.returnMs)
			if oldEnd > startMs {
				for _, sl := range cal.DaySlices(time.UnixMilli(startMs), time.UnixMilli(oldEnd)) {
					out.RunningMs += sl.Ms
					s.addLive(&out, cal, sl, today, week, month)
				}
			}
			out.PausedMs += max64(0, p.returnMs-oldEnd)
			startMs = p.returnMs
		}
		end := min64(nowMs, pf.lastSeenMs+allow)
		if end > startMs {
			for _, sl := range cal.DaySlices(time.UnixMilli(startMs), time.UnixMilli(end)) {
				out.RunningMs += sl.Ms
				s.addLive(&out, cal, sl, today, week, month)
			}
		}
		out.Counting = nowMs-pf.lastSeenMs <= allow
	}
	return out, nil
}

func (s *Service) addLive(out *UserNow, cal Calendar, sl Slice, today, week, month Day) {
	out.LifetimeMs += sl.Ms
	if out.ByDay != nil {
		out.ByDay[sl.Day.String()] += sl.Ms
	}
	if sl.Day == today {
		out.TodayMs += sl.Ms
	}
	if !sl.Day.Before(week) && !today.Before(sl.Day) {
		out.WeekMs += sl.Ms
	}
	if MonthOf(sl.Day) == month {
		out.MonthMs += sl.Ms
	}
}

// RunningInRoom is the open-segment contribution for one user in one room,
// what a session list adds to its live row.
func (s *Service) RunningInRoom(userID, roomID int64, now time.Time) (Running, bool) {
	r := s.Running(userID, roomID, now)
	return r, r.Known
}

// Health is the aggregator / backlog line for the dashboard.
func (s *Service) Health(ctx context.Context) (AggregatorState, error) {
	cal := s.Calendar()
	meta, err := s.st.LiveTimeAggMeta(ctx, s.st.Pool())
	if err != nil {
		return AggregatorState{}, err
	}
	st := AggregatorState{
		Halted: s.metrics.AggHalted.Load(), MetaTZ: meta.DayTZ, MetaDayStart: fmt.Sprintf("%02d:%02d", meta.DayStartMin/60, meta.DayStartMin%60),
		MetaWeek: strings.ToLower(time.Weekday(meta.WeekStart).String()), SettingsTZ: cal.Loc.String(), SettingsDay: cal.DayStartString(),
		SettingsWeek: strings.ToLower(cal.WeekStart.String()), ActivatedAt: meta.ActivatedAt,
	}
	if len(meta.RebuildState) > 2 {
		var v any
		if err := json.Unmarshal(meta.RebuildState, &v); err == nil {
			st.Rebuild = v
		}
	}
	n, oldest, err := s.st.LiveTimeBacklog(ctx)
	if err != nil {
		return st, err
	}
	st.Backlog = n
	st.OldestOpen = oldest
	return st, nil
}
