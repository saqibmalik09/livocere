// Package livetime is the authority for verified live time.
//
// Verified time is the interval covered by a server-owned open segment,
// bounded by server-observed presence (the server receipt time of the last
// accepted heartbeat plus an allowance) and finalised by a server transition.
// No client ever supplies a duration or a timestamp that counts.
//
// Two tables carry the truth: live_time_open (one row per open segment, PK
// user_id — one stage per person) and live_time_segments (immutable, written
// once at close). Heartbeats stay in memory and are persisted in batches;
// every transition is one database transaction that the room / seat write
// shares, so a live cannot exist without its time row.
package livetime

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Roles, modes, sources.
const (
	RoleHost   int16 = 1
	RoleCohost int16 = 2

	ModeAudio int16 = 1
	ModeVideo int16 = 2

	SourceLive     int16 = 1
	SourceBackfill int16 = 2

	// CalcVersion is frozen on every row so a later rule change never makes
	// history ambiguous.
	CalcVersion int16 = 1

	GapNone     int16 = 0
	GapClient   int16 = 1
	GapPlatform int16 = 2
	GapMedia    int16 = 3 // host mic muted (audio) or camera off (video)

	// maxPendingSplits bounds the chain of gaps waiting for a tick; a client
	// flapping faster than checkpoints land is noise past this.
	maxPendingSplits = 64
)

// Audit events.
const (
	EvStart         int16 = 1
	EvStop          int16 = 2
	EvHostLost      int16 = 3
	EvMaxLength     int16 = 4
	EvHostRestarted int16 = 5
	EvAdminEnd      int16 = 6
	EvRestricted    int16 = 7
	EvMoved         int16 = 8
	EvCohostJoin    int16 = 9
	EvCohostLeave   int16 = 10
	EvCohostDropped int16 = 11
	EvSplit         int16 = 12
	EvModeChange    int16 = 13
	EvServerReload  int16 = 14
	EvClockStep     int16 = 15
	EvBackfill      int16 = 16
	EvRoomEnded     int16 = 17
	EvMediaOff      int16 = 18
)

// EventName is the dashboard label of an audit event.
func EventName(ev int16) string {
	switch ev {
	case EvStart:
		return "START"
	case EvStop:
		return "STOP"
	case EvHostLost:
		return "HOST_LOST"
	case EvMaxLength:
		return "MAX_LENGTH"
	case EvHostRestarted:
		return "HOST_RESTARTED"
	case EvAdminEnd:
		return "ADMIN_END"
	case EvRestricted:
		return "RESTRICTED"
	case EvMoved:
		return "MOVED"
	case EvCohostJoin:
		return "COHOST_JOIN"
	case EvCohostLeave:
		return "COHOST_LEAVE"
	case EvCohostDropped:
		return "COHOST_DROPPED"
	case EvSplit:
		return "SPLIT"
	case EvModeChange:
		return "MODE_CHANGE"
	case EvServerReload:
		return "SERVER_RELOAD"
	case EvClockStep:
		return "CLOCK_STEP"
	case EvBackfill:
		return "BACKFILL"
	case EvRoomEnded:
		return "ROOM_ENDED"
	case EvMediaOff:
		return "MEDIA_OFF"
	}
	return "EVENT_" + strconv.Itoa(int(ev))
}

// End reasons the ledger writes. Anything not listed as explicit is a
// presence-based end (last_seen + allowance).
const (
	ReasonHostEnded     = "host_ended"
	ReasonHostLost      = "host_lost"
	ReasonHostParked    = "host_parked" // keep-open leave: off the seat, room stays live
	ReasonMaxLength     = "max_length"
	ReasonHostRestarted = "host_restarted"
	ReasonAdminEnded    = "admin_ended"
	ReasonRestricted    = "live_restricted"
	ReasonSplit         = "split"
	ReasonMoved         = "moved"
	ReasonStand         = "stand"
	ReasonKicked        = "kicked"
	ReasonDropped       = "cohost_lost"
	ReasonRoomEnded     = "room_ended"
	ReasonAppClosed     = "app_closed"
	ReasonMediaOff      = "media_off"  // host mic muted (audio) or camera off (video)
	ReasonCameraOff     = "camera_off" // video host camera off longer than the room cap
)

// ModeOf maps a room kind to the ledger mode.
func ModeOf(kind string) int16 {
	if kind == "audio" {
		return ModeAudio
	}
	return ModeVideo
}

// Settings is the slice of the settings cache this package reads.
type Settings interface {
	Int(key string, def int) int
	String(key, def string) string
}

// Setting keys.
const (
	KeyDayTZ            = "live_time.day_tz"
	KeyDayStart         = "live_time.day_start"
	KeyWeekStart        = "live_time.week_start"
	KeyAllowanceBeats   = "live_time.allowance_beats"
	KeyCheckpointMinSec = "live_time.checkpoint_min_sec"
	KeyCheckpointBudget = "live_time.checkpoint_rows_per_sec"
)

// Config is the fixed policy the room layer already runs with.
type Config struct {
	HostBeat   time.Duration // client heartbeat interval for hosts (15s)
	CohostBeat time.Duration // for co-hosts / viewers (20s)
	MaxLength  time.Duration // room cap (12h)
	InstanceID string        // empty: hostname-pid
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Settings Settings
	Config   Config
}

// Service is the ledger authority plus the in-memory proof registry.
type Service struct {
	st         *store.Store
	ids        func() int64
	settings   Settings
	cfg        Config
	instanceID string
	startedAt  time.Time

	mu     sync.Mutex
	byUser map[int64]*track
	byRoom map[int64]map[int64]*track

	// stripes serialise open/close per user on top of the row arbitration,
	// so the common path never hits a constraint error.
	stripes [256]sync.Mutex

	metrics Metrics
	// aggWake pokes the aggregator after a close so a finished session is
	// in the projections within seconds.
	aggWake chan struct{}
	// lastAutoRebuildMs is when this process last started a rebuild on its
	// own (halted aggregator); bounds the retry rate.
	lastAutoRebuildMs atomic.Int64
}

// Metrics are process counters exposed on /metrics.
type Metrics struct {
	Opened, Closed, Splits, Checkpoints, CheckpointRows          atomic.Int64
	DupRefused, ClockSteps, AggBatches, AggSegments, AggFailures atomic.Int64
	Findings, CloseErrors, StaleBeats                            atomic.Int64
	ByReason                                                     sync.Map     // reason → *atomic.Int64
	LastCheckpointInterval                                       atomic.Int64 // ms
	AggHalted                                                    atomic.Bool
}

func (m *Metrics) reason(r string) {
	v, _ := m.ByReason.LoadOrStore(r, new(atomic.Int64))
	v.(*atomic.Int64).Add(1)
}

// proof is the in-memory evidence of one segment.
type proof struct {
	lastSeenMs int64
	firstMs    int64
	beats      int32
	maxGapMs   int32
}

func (p proof) lastSeen() time.Time { return time.UnixMilli(p.lastSeenMs) }
func (p proof) first() *time.Time {
	if p.firstMs == 0 {
		return nil
	}
	t := time.UnixMilli(p.firstMs)
	return &t
}

// pendingSplit: a silence longer than the allowance ended with a return.
// The segment before it is frozen here; the live proof already belongs to
// the segment that starts at returnMs.
type pendingSplit struct {
	proof
	returnMs int64
}

// track is one open segment's live state. Fields are guarded by Service.mu.
type track struct {
	open      store.LiveTimeOpen
	roomStart time.Time
	roomKind  string
	proof
	dirty bool
	// closedMs / pausedMs: already-closed segments of this participant in
	// this room, so the running total shown live needs no read.
	closedMs int64
	pausedMs int64
	// pending splits land on the next checkpoint tick (or inside a close),
	// oldest first.
	pending []pendingSplit
}

// New builds the service.
func New(d Deps) *Service {
	if d.Config.HostBeat <= 0 {
		d.Config.HostBeat = 15 * time.Second
	}
	if d.Config.CohostBeat <= 0 {
		d.Config.CohostBeat = 20 * time.Second
	}
	if d.Config.MaxLength <= 0 {
		d.Config.MaxLength = 12 * time.Hour
	}
	id := d.Config.InstanceID
	if id == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "identity"
		}
		id = host + "-" + strconv.Itoa(os.Getpid())
	}
	return &Service{
		st: d.Store, ids: d.IDs, settings: d.Settings, cfg: d.Config, instanceID: id,
		byUser: make(map[int64]*track, 1024), byRoom: make(map[int64]map[int64]*track, 256),
		aggWake: make(chan struct{}, 1),
	}
}

// InstanceID identifies this process in audit rows.
func (s *Service) InstanceID() string { return s.instanceID }

// Metrics exposes the counters.
func (s *Service) Metrics() *Metrics { return &s.metrics }

// MaxLength is the room cap.
func (s *Service) MaxLength() time.Duration { return s.cfg.MaxLength }

// Allowance is how long a participant may be silent before counting stops:
// allowance_beats × their heartbeat interval. A time rule, never a packet
// count; the beat multiplier only configures it.
func (s *Service) Allowance(role int16) time.Duration {
	beats := 2
	if s.settings != nil {
		if n := s.settings.Int(KeyAllowanceBeats, 2); n >= 1 && n <= 10 {
			beats = n
		}
	}
	iv := s.cfg.HostBeat
	if role == RoleCohost {
		iv = s.cfg.CohostBeat
	}
	return time.Duration(beats) * iv
}

// Calendar is the current accounting day definition from settings.
func (s *Service) Calendar() Calendar {
	if s.settings == nil {
		return DefaultCalendar()
	}
	c, err := ParseCalendar(s.settings.String(KeyDayTZ, "UTC"), s.settings.String(KeyDayStart, "00:00"), s.settings.String(KeyWeekStart, "monday"))
	if err != nil {
		return DefaultCalendar()
	}
	return c
}

// CountableSince is when the current calendar identity last took effect
// (live_time_agg_meta.activated_at). Reward evaluation treats live time
// before this instant as historical so a timezone / day-start change cannot
// remap yesterday's sessions into today's period and auto-pay hosts who
// never went live under the new calendar. Zero means "no floor" (meta
// missing or unset).
func (s *Service) CountableSince(ctx context.Context) time.Time {
	if s == nil || s.st == nil {
		return time.Time{}
	}
	m, err := s.st.LiveTimeAggMeta(ctx, s.st.Pool())
	if err != nil {
		return time.Time{}
	}
	return m.ActivatedAt
}

// Boot records this process lifetime; call once before Reload.
func (s *Service) Boot(ctx context.Context, now time.Time) {
	s.startedAt = now
	if err := s.st.RecordInstanceStart(ctx, s.instanceID, now); err != nil {
		slog.Warn("livetime: instance start", "err", err)
	}
}

// Shutdown persists the final proofs and stamps the lifetime row.
func (s *Service) Shutdown(ctx context.Context, now time.Time) {
	s.Checkpoint(ctx, now)
	if err := s.st.RecordInstanceStop(ctx, s.instanceID, s.startedAt, now); err != nil {
		slog.Warn("livetime: instance stop", "err", err)
	}
}

// ─── errors ──────────────────────────────────────────────────────────────────

// ErrHostingElsewhere: the user has an open live of their own; sitting on
// another stage would silently end it.
var ErrHostingElsewhere = httpx.E(http.StatusConflict, "hosting_elsewhere", "Your live is still open. End it first.")

// ─── open ────────────────────────────────────────────────────────────────────

// OpenInput describes a segment to open.
type OpenInput struct {
	UserID    int64
	RoomID    int64
	Role      int16
	Kind      string
	RoomStart time.Time
	Now       time.Time
	RequestID string
	SeatRow   int64 // live_seat_sessions id for co-hosts
	// GapBeforeMs / GapCause: silence before this segment that must not
	// count (mic mute, camera off). Zero on a fresh go-live.
	GapBeforeMs int
	GapCause    int16
}

// Opened is the result of an open.
type Opened struct {
	SegmentID     int64
	SegmentNo     int
	Replayed      bool  // the same segment was already open
	MovedFromRoom int64 // a segment elsewhere was closed first
}

// Open opens a segment for a participant inside one transaction together
// with the caller's own write (the room row or the seat row). A user already
// open in this room and role is a replay (no-op). A user hosting elsewhere
// cannot sit (ErrHostingElsewhere); a user co-hosting elsewhere is moved.
func (s *Service) Open(ctx context.Context, in OpenInput, also func(ctx context.Context, db store.DB) error) (Opened, error) {
	s.lockUser(in.UserID)
	defer s.unlockUser(in.UserID)

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return Opened{}, err
	}
	defer tx.Rollback(ctx)

	var out Opened
	var moved *store.LiveTimeOpen
	movedReason := ""
	var after []func()

	existing, ok, err := s.st.LiveTimeOpenByUser(ctx, tx, in.UserID)
	if err != nil {
		return Opened{}, err
	}
	if ok {
		switch {
		case existing.RoomID == in.RoomID && existing.Role == in.Role:
			// Replay: same person, same room, same role. Run the caller's
			// write (idempotent) and hand back what is already open.
			if also != nil {
				if err := also(ctx, tx); err != nil {
					return Opened{}, err
				}
			}
			if err := tx.Commit(ctx); err != nil {
				return Opened{}, err
			}
			s.metrics.DupRefused.Add(1)
			return Opened{SegmentID: existing.SegmentID, SegmentNo: existing.SegmentNo, Replayed: true}, nil
		case existing.Role == RoleHost && in.Role == RoleCohost:
			return Opened{}, ErrHostingElsewhere
		default:
			// Co-hosting elsewhere (or a host row the room layer no longer
			// knows): close it under the presence rule, then open here.
			moved = &existing
			movedReason = ReasonMoved
			if existing.Role == RoleHost {
				movedReason = ReasonHostRestarted
			}
			closed, fn, err := s.closeKnownTx(ctx, tx, existing.UserID, existing.RoomID, movedReason, in.Now, map[string]any{"to_room_id": in.RoomID})
			if err != nil {
				return Opened{}, err
			}
			if closed {
				out.MovedFromRoom = existing.RoomID
			}
			after = append(after, fn)
		}
	}

	if also != nil {
		if err := also(ctx, tx); err != nil {
			return Opened{}, err
		}
	}

	row := store.LiveTimeOpen{
		UserID: in.UserID, SegmentID: s.ids(), RoomID: in.RoomID, Role: in.Role, Mode: ModeOf(in.Kind),
		SegmentNo: 1, Ref: refOf(in.RoomID, in.Role, in.SeatRow, 1), StartedAt: in.Now, LastSeenAt: in.Now,
		GapBeforeMs: in.GapBeforeMs, GapCause: in.GapCause,
		AllowanceMs: int(s.Allowance(in.Role) / time.Millisecond), CalcVersion: CalcVersion,
		InstanceID: s.instanceID, OwnerSeenAt: in.Now, RequestID: in.RequestID, SeatRow: in.SeatRow,
	}
	inserted, err := s.st.InsertLiveTimeOpen(ctx, tx, row)
	if err != nil {
		return Opened{}, err
	}
	if !inserted {
		// Lost a race the stripe should have prevented (another instance).
		return Opened{}, httpx.E(http.StatusConflict, "already_live", "You are already on a stage.")
	}
	ev := EvStart
	if in.Role == RoleCohost {
		ev = EvCohostJoin
	}
	detail := map[string]any{"allowance_ms": row.AllowanceMs, "segment_no": 1}
	if moved != nil {
		detail["from_room_id"] = moved.RoomID
	}
	if in.GapBeforeMs > 0 {
		detail["gap_before_ms"] = in.GapBeforeMs
		detail["gap_cause"] = in.GapCause
	}
	if err := s.audit(ctx, tx, in.RoomID, in.UserID, row.SegmentID, in.Now, ev, in.RequestID, detail); err != nil {
		return Opened{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Opened{}, err
	}

	// Committed: now the registry.
	for _, fn := range after {
		fn()
	}
	s.mu.Lock()
	s.dropTrackLocked(in.UserID)
	s.putTrackLocked(&track{open: row, roomStart: in.RoomStart, roomKind: in.Kind, proof: proof{lastSeenMs: in.Now.UnixMilli()}})
	s.mu.Unlock()
	s.loadClosed(ctx, in.RoomID, in.UserID, in.RoomStart, in.Now)
	s.metrics.Opened.Add(1)
	out.SegmentID, out.SegmentNo = row.SegmentID, 1
	return out, nil
}

func refOf(roomID int64, role int16, seatRow int64, no int) string {
	if role == RoleHost {
		return "room:" + strconv.FormatInt(roomID, 10) + ":host:" + strconv.Itoa(no)
	}
	return "room:" + strconv.FormatInt(roomID, 10) + ":seat:" + strconv.FormatInt(seatRow, 10) + ":" + strconv.Itoa(no)
}

// ─── heartbeat ───────────────────────────────────────────────────────────────

// Running is what the HUD shows: the ledger's number for this room.
type Running struct {
	Known      bool  `json:"known"`       // the user holds an open segment in this room
	Counting   bool  `json:"counting"`    // the last proof is younger than the allowance
	VerifiedMs int64 `json:"verified_ms"` // closed segments + current up to min(now, last_seen+allowance)
	PausedMs   int64 `json:"paused_ms"`   // silence not counted in this room
	SegmentNo  int   `json:"segment_no"`
}

// Beat records a server-received heartbeat. It only ever advances the one
// open segment of this user in this room; a stale client beating into a
// room the user left is ignored. A silence longer than the allowance does
// not continue the segment: the return is noted and the split runs on the
// next tick. Returns the running time for the response.
func (s *Service) Beat(userID, roomID int64, now time.Time) Running {
	nowMs := now.UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.byUser[userID]
	if t == nil || t.open.RoomID != roomID {
		s.metrics.StaleBeats.Add(1)
		return Running{}
	}
	allow := int64(t.open.AllowanceMs)
	gap := nowMs - t.lastSeenMs
	if gap > allow {
		// Unobserved time is never counted: freeze this segment's proof at
		// its last beat and start counting a new one from now.
		if len(t.pending) < maxPendingSplits {
			t.pending = append(t.pending, pendingSplit{proof: t.proof, returnMs: nowMs})
		} else {
			// Pathological flapping: fold into the last pending gap rather
			// than grow without bound. The observed slice between is lost,
			// which errs on the side of not paying.
			t.pending[len(t.pending)-1].returnMs = nowMs
		}
		t.proof = proof{lastSeenMs: nowMs, firstMs: nowMs, beats: 1}
		t.dirty = false // the checkpoint must not overwrite the pre-gap proof before the split lands
		return s.runningLocked(t, nowMs)
	}
	if t.beats > 0 && gap > int64(t.maxGapMs) {
		t.maxGapMs = int32(gap)
	}
	if t.firstMs == 0 {
		t.firstMs = nowMs
	}
	t.beats++
	t.lastSeenMs = nowMs
	if len(t.pending) == 0 {
		t.dirty = true
	}
	return s.runningLocked(t, nowMs)
}

// Running answers the HUD without recording a beat.
func (s *Service) Running(userID, roomID int64, now time.Time) Running {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.byUser[userID]
	if t == nil || t.open.RoomID != roomID {
		return Running{}
	}
	return s.runningLocked(t, now.UnixMilli())
}

func (s *Service) runningLocked(t *track, nowMs int64) Running {
	allow := int64(t.open.AllowanceMs)
	closed, paused := t.closedMs, t.pausedMs
	startMs := t.open.StartedAt.UnixMilli()
	segNo := t.open.SegmentNo
	for _, p := range t.pending {
		oldEnd := min64(p.lastSeenMs+allow, p.returnMs)
		closed += max64(0, oldEnd-startMs)
		paused += max64(0, p.returnMs-oldEnd)
		startMs = p.returnMs
		segNo++
	}
	end := min64(nowMs, t.lastSeenMs+allow)
	cur := max64(0, end-startMs)
	return Running{
		Known: true, Counting: nowMs-t.lastSeenMs <= allow,
		VerifiedMs: closed + cur, PausedMs: paused, SegmentNo: segNo,
	}
}

// OpenInRoom lists the participants with open segments in a room (reload:
// rebuild the stage).
func (s *Service) OpenInRoom(roomID int64) []store.LiveTimeOpen {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.LiveTimeOpen, 0, len(s.byRoom[roomID]))
	for _, t := range s.byRoom[roomID] {
		out = append(out, t.open)
	}
	return out
}

// OpenView is one open segment with its running figure (admin "live now").
type OpenView struct {
	Open     store.LiveTimeOpen
	Running  Running
	LastSeen time.Time
	Pending  int
}

// OpenAll lists every open segment in this process with its running figure.
func (s *Service) OpenAll(now time.Time) []OpenView {
	nowMs := now.UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]OpenView, 0, len(s.byUser))
	for _, t := range s.byUser {
		out = append(out, OpenView{Open: t.open, Running: s.runningLocked(t, nowMs), LastSeen: t.lastSeen(), Pending: len(t.pending)})
	}
	return out
}

// OpenCount is how many segments are open in this process.
func (s *Service) OpenCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.byUser)
}

// ─── close ───────────────────────────────────────────────────────────────────

// endFor applies the finalisation rule. Every end is bounded by presence —
// min(now, last_seen + allowance) — and by the room cap. An explicit STOP
// that arrives inside the allowance ends at the request's server time; one
// that arrives after a long silence ends where observation stopped, because
// unobserved time is never counted whatever the reason. max_length ends at
// the cap exactly.
func (s *Service) endFor(open store.LiveTimeOpen, lastSeen, roomStart, now time.Time, reason string) (time.Time, string) {
	end := s.presenceEnd(open, lastSeen, now)
	rule := "explicit"
	if end.Before(now) {
		rule = "last_seen+allowance"
	}
	if reason == ReasonMaxLength && !roomStart.IsZero() {
		end, rule = roomStart.Add(s.cfg.MaxLength), "room_cap"
		if pe := s.presenceEnd(open, lastSeen, now); pe.Before(end) {
			end, rule = pe, "last_seen+allowance"
		}
	}
	if !roomStart.IsZero() {
		if capAt := roomStart.Add(s.cfg.MaxLength); end.After(capAt) {
			end, rule = capAt, "room_cap"
		}
	}
	return end, rule
}

func (s *Service) presenceEnd(open store.LiveTimeOpen, lastSeen, now time.Time) time.Time {
	e := lastSeen.Add(time.Duration(open.AllowanceMs) * time.Millisecond)
	if e.After(now) {
		e = now
	}
	return e
}

// closeRow is the one atomic close: take the open row (only one caller can),
// append the ledger row with the given proof, audit. False when someone else
// already closed it — that caller writes nothing more.
func (s *Service) closeRow(ctx context.Context, tx pgx.Tx, o store.LiveTimeOpen, pf *proof, end time.Time, reason string, now time.Time, extra map[string]any) (bool, error) {
	row, ok, err := s.st.TakeLiveTimeOpen(ctx, tx, o.UserID, o.SegmentID)
	if err != nil || !ok {
		return false, err
	}
	if pf != nil {
		row.LastSeenAt = pf.lastSeen()
		row.FirstBeatAt = pf.first()
		row.Beats, row.MaxBeatGapMs = int(pf.beats), int(pf.maxGapMs)
	}
	detail := map[string]any{"last_seen": row.LastSeenAt.UTC().Format(time.RFC3339Nano), "allowance_ms": row.AllowanceMs}
	for k, v := range extra {
		detail[k] = v
	}
	if end.Before(row.StartedAt) {
		detail["clock_step_ms"] = row.StartedAt.Sub(end).Milliseconds()
		end = row.StartedAt
		s.metrics.ClockSteps.Add(1)
		if err := s.audit(ctx, tx, row.RoomID, row.UserID, row.SegmentID, now, EvClockStep, row.RequestID, detail); err != nil {
			return false, err
		}
	}
	seg := store.LiveTimeSegment{
		ID: row.SegmentID, RoomID: row.RoomID, UserID: row.UserID, Role: row.Role, Mode: row.Mode, SegmentNo: row.SegmentNo,
		Ref: row.Ref, StartedAt: row.StartedAt, EndedAt: end, DurationMs: end.Sub(row.StartedAt).Milliseconds(),
		EndReason: reason, FirstBeatAt: row.FirstBeatAt, LastSeenAt: row.LastSeenAt, Beats: row.Beats,
		MaxBeatGapMs: row.MaxBeatGapMs, GapBeforeMs: row.GapBeforeMs, GapCause: row.GapCause, AllowanceMs: row.AllowanceMs,
		CalcVersion: row.CalcVersion, InstanceID: s.instanceID, Source: SourceLive,
	}
	if err := s.st.InsertLiveTimeSegment(ctx, tx, seg); err != nil {
		return false, err
	}
	detail["ended_at"] = end.UTC().Format(time.RFC3339Nano)
	detail["duration_ms"] = seg.DurationMs
	detail["reason"] = reason
	detail["segment_no"] = row.SegmentNo
	if err := s.audit(ctx, tx, row.RoomID, row.UserID, row.SegmentID, now, eventFor(reason, row.Role), row.RequestID, detail); err != nil {
		return false, err
	}
	if reason == ReasonMoved || reason == ReasonHostRestarted {
		if to, ok := extra["to_room_id"].(int64); ok && to != 0 && to != row.RoomID {
			// The room entered gets the mirror row so neither timeline has a hole.
			d2 := map[string]any{"from_room_id": row.RoomID, "reason": reason}
			if err := s.audit(ctx, tx, to, row.UserID, row.SegmentID, now, EvMoved, row.RequestID, d2); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}

func eventFor(reason string, role int16) int16 {
	switch reason {
	case ReasonHostEnded, "battery", "background", ReasonAppClosed, "ended":
		if role == RoleCohost {
			return EvRoomEnded
		}
		return EvStop
	case ReasonHostLost:
		if role == RoleCohost {
			return EvRoomEnded
		}
		return EvHostLost
	case ReasonHostParked:
		// Keep-open leave: host minutes stop; room stays open for others.
		return EvStop
	case ReasonMediaOff:
		return EvMediaOff
	case ReasonCameraOff:
		if role == RoleCohost {
			return EvRoomEnded
		}
		return EvStop
	case ReasonMaxLength:
		return EvMaxLength
	case ReasonHostRestarted:
		if role == RoleCohost {
			return EvRoomEnded
		}
		return EvHostRestarted
	case ReasonAdminEnded:
		if role == RoleCohost {
			return EvRoomEnded
		}
		return EvAdminEnd
	case ReasonRestricted:
		return EvRestricted
	case ReasonMoved:
		return EvMoved
	case ReasonStand, ReasonKicked:
		return EvCohostLeave
	case ReasonDropped:
		return EvCohostDropped
	case ReasonSplit:
		return EvSplit
	case ReasonRoomEnded:
		return EvRoomEnded
	}
	return EvStop
}

// CloseUser ends one participant's segment in a room (stand, kick, drop).
// The caller's write (seat row close) shares the transaction. False when
// nothing was open.
func (s *Service) CloseUser(ctx context.Context, userID, roomID int64, reason string, now time.Time, also func(ctx context.Context, db store.DB) error) (bool, error) {
	s.lockUser(userID)
	defer s.unlockUser(userID)
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if also != nil {
		if err := also(ctx, tx); err != nil {
			return false, err
		}
	}
	closed, after, err := s.closeKnownTx(ctx, tx, userID, roomID, reason, now, nil)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	after()
	if closed {
		s.metrics.Closed.Add(1)
		s.metrics.reason(reason)
		s.wakeAggregator()
	}
	return closed, nil
}

// closeKnownTx finalises one user's open segment in roomID inside tx, landing
// any pending splits first. The registry is only touched by the returned
// function, which the caller runs after commit.
func (s *Service) closeKnownTx(ctx context.Context, tx pgx.Tx, userID, roomID int64, reason string, now time.Time, extra map[string]any) (bool, func(), error) {
	noop := func() {}
	s.mu.Lock()
	t := s.byUser[userID]
	known := t != nil && t.open.RoomID == roomID
	s.mu.Unlock()

	if !known {
		// Not ours in memory (other instance / after a crash): close the
		// persisted row under the presence rule if it is in this room.
		row, ok, err := s.st.LiveTimeOpenByUser(ctx, tx, userID)
		if err != nil || !ok || row.RoomID != roomID {
			return false, noop, err
		}
		end, rule := s.endFor(row, row.LastSeenAt, time.Time{}, now, reason)
		d := map[string]any{"rule": rule}
		for k, v := range extra {
			d[k] = v
		}
		ok, err = s.closeRow(ctx, tx, row, nil, end, reason, now, d)
		return ok, noop, err
	}

	cur, applySplits, err := s.applySplitsTx(ctx, tx, t, now)
	if err != nil {
		return false, noop, err
	}
	s.mu.Lock()
	pf := t.proof
	roomStart := t.roomStart
	s.mu.Unlock()
	end, rule := s.endFor(cur, pf.lastSeen(), roomStart, now, reason)
	d := map[string]any{"rule": rule}
	for k, v := range extra {
		d[k] = v
	}
	ok, err := s.closeRow(ctx, tx, cur, &pf, end, reason, now, d)
	if err != nil {
		return false, noop, err
	}
	return ok, func() {
		applySplits()
		s.mu.Lock()
		if t := s.byUser[userID]; t != nil && t.open.RoomID == roomID {
			s.dropTrackLocked(userID)
		}
		s.mu.Unlock()
	}, nil
}

// CloseRoom ends every open segment of a room: the host under the reason's
// rule, co-hosts under the presence rule bounded by the room end. The
// caller's write (room row end, seat rows) shares the transaction.
func (s *Service) CloseRoom(ctx context.Context, roomID int64, reason string, now time.Time, also func(ctx context.Context, db store.DB) error) error {
	s.mu.Lock()
	users := make([]int64, 0, len(s.byRoom[roomID]))
	roles := make(map[int64]int16, len(s.byRoom[roomID]))
	for u, t := range s.byRoom[roomID] {
		users = append(users, u)
		roles[u] = t.open.Role
	}
	s.mu.Unlock()
	s.lockUsers(users)
	defer s.unlockUsers(users)

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if also != nil {
		if err := also(ctx, tx); err != nil {
			return err
		}
	}
	var after []func()
	closed := 0
	for _, u := range users {
		r := reason
		if roles[u] == RoleCohost && reason != ReasonMaxLength {
			// Co-hosts end with the room, under their own presence rule.
			r = ReasonRoomEnded
		}
		ok, fn, err := s.closeKnownTx(ctx, tx, u, roomID, r, now, nil)
		if err != nil {
			return err
		}
		after = append(after, fn)
		if ok {
			closed++
		}
	}
	// Rows of this room nobody in this process tracks (crash / other instance).
	strays, err := s.st.LiveTimeOpenInRoom(ctx, tx, roomID)
	if err != nil {
		return err
	}
	for _, o := range strays {
		r := reason
		if o.Role == RoleCohost && reason != ReasonMaxLength {
			r = ReasonRoomEnded
		}
		end, rule := s.endFor(o, o.LastSeenAt, time.Time{}, now, r)
		if _, err := s.closeRow(ctx, tx, o, nil, end, r, now, map[string]any{"rule": rule, "stray": true}); err != nil {
			return err
		}
		closed++
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, fn := range after {
		fn()
	}
	if closed > 0 {
		s.metrics.Closed.Add(int64(closed))
		s.metrics.reason(reason)
		s.wakeAggregator()
	}
	return nil
}

// ─── split ───────────────────────────────────────────────────────────────────

// applySplitsTx lands a track's pending splits inside tx, oldest first: each
// closes the open segment at its last beat + allowance and opens the next at
// the return, with the gap recorded. Returns the row that is open at the end
// and the registry update to run after commit.
func (s *Service) applySplitsTx(ctx context.Context, tx pgx.Tx, t *track, now time.Time) (store.LiveTimeOpen, func(), error) {
	s.mu.Lock()
	pend := append([]pendingSplit(nil), t.pending...)
	cur := t.open
	roomStart := t.roomStart
	s.mu.Unlock()
	if len(pend) == 0 {
		return cur, func() {}, nil
	}
	var closedMs, pausedMs int64
	for _, p := range pend {
		oldSeen := p.lastSeen()
		returnAt := time.UnixMilli(p.returnMs)
		oldEnd := s.presenceEnd(cur, oldSeen, returnAt)
		if capAt := roomStart.Add(s.cfg.MaxLength); !roomStart.IsZero() && oldEnd.After(capAt) {
			oldEnd = capAt
		}
		if oldEnd.Before(cur.StartedAt) {
			oldEnd = cur.StartedAt
		}
		gapMs := max64(0, returnAt.Sub(oldEnd).Milliseconds())
		cause := GapClient
		if up, err := s.st.PlatformWasUp(ctx, oldEnd, returnAt); err == nil && !up {
			cause = GapPlatform
		}

		row, ok, err := s.st.TakeLiveTimeOpen(ctx, tx, cur.UserID, cur.SegmentID)
		if err != nil {
			return cur, nil, err
		}
		if !ok {
			// Closed elsewhere meanwhile: nothing left to split.
			return cur, func() {
				s.mu.Lock()
				t.pending = nil
				s.mu.Unlock()
			}, nil
		}
		seg := store.LiveTimeSegment{
			ID: row.SegmentID, RoomID: row.RoomID, UserID: row.UserID, Role: row.Role, Mode: row.Mode, SegmentNo: row.SegmentNo,
			Ref: row.Ref, StartedAt: row.StartedAt, EndedAt: oldEnd, DurationMs: oldEnd.Sub(row.StartedAt).Milliseconds(),
			EndReason: ReasonSplit, FirstBeatAt: p.first(), LastSeenAt: oldSeen, Beats: int(p.beats), MaxBeatGapMs: int(p.maxGapMs),
			GapBeforeMs: row.GapBeforeMs, GapCause: row.GapCause, AllowanceMs: row.AllowanceMs, CalcVersion: row.CalcVersion,
			InstanceID: s.instanceID, Source: SourceLive,
		}
		if err := s.st.InsertLiveTimeSegment(ctx, tx, seg); err != nil {
			return cur, nil, err
		}
		next := row
		next.SegmentID = s.ids()
		next.SegmentNo = row.SegmentNo + 1
		next.Ref = refOf(row.RoomID, row.Role, row.SeatRow, next.SegmentNo)
		next.StartedAt, next.LastSeenAt = returnAt, returnAt
		next.FirstBeatAt, next.Beats, next.MaxBeatGapMs = nil, 0, 0
		next.GapBeforeMs, next.GapCause = int(gapMs), cause
		next.InstanceID, next.OwnerSeenAt = s.instanceID, now
		if _, err := s.st.InsertLiveTimeOpen(ctx, tx, next); err != nil {
			return cur, nil, err
		}
		detail := map[string]any{
			"last_seen": oldSeen.UTC().Format(time.RFC3339Nano), "ended_at": oldEnd.UTC().Format(time.RFC3339Nano),
			"returned_at": returnAt.UTC().Format(time.RFC3339Nano), "gap_ms": gapMs, "gap_cause": cause,
			"allowance_ms": row.AllowanceMs, "old_segment_id": row.SegmentID, "new_segment_id": next.SegmentID,
			"segment_no": next.SegmentNo,
		}
		if err := s.audit(ctx, tx, row.RoomID, row.UserID, next.SegmentID, now, EvSplit, row.RequestID, detail); err != nil {
			return cur, nil, err
		}
		closedMs += seg.DurationMs
		pausedMs += gapMs
		cur = next
	}
	n := len(pend)
	final := cur
	return final, func() {
		s.mu.Lock()
		t.closedMs += closedMs
		t.pausedMs += pausedMs
		t.open = final
		if len(t.pending) >= n {
			t.pending = t.pending[n:]
		} else {
			t.pending = nil
		}
		t.dirty = true
		s.mu.Unlock()
		s.metrics.Splits.Add(int64(n))
		s.wakeAggregator()
	}, nil
}

// ─── checkpoint ──────────────────────────────────────────────────────────────

// CheckpointInterval is how often proofs are persisted: the configured floor,
// stretched only when the open set would exceed the write budget.
func (s *Service) CheckpointInterval() time.Duration {
	minSec, budget := 3, 10000
	if s.settings != nil {
		if n := s.settings.Int(KeyCheckpointMinSec, 3); n >= 1 && n <= 120 {
			minSec = n
		}
		if n := s.settings.Int(KeyCheckpointBudget, 10000); n >= 100 {
			budget = n
		}
	}
	n := s.OpenCount()
	sec := n / budget
	if sec < minSec {
		sec = minSec
	}
	if sec > 120 {
		sec = 120
	}
	d := time.Duration(sec) * time.Second
	s.metrics.LastCheckpointInterval.Store(d.Milliseconds())
	return d
}

// Checkpoint lands pending splits, then persists every changed proof in one
// statement. Never on a request path.
func (s *Service) Checkpoint(ctx context.Context, now time.Time) {
	// Splits first: a checkpoint must never overwrite a pre-gap proof.
	s.mu.Lock()
	var pend []*track
	for _, t := range s.byUser {
		if len(t.pending) > 0 {
			pend = append(pend, t)
		}
	}
	s.mu.Unlock()
	for _, t := range pend {
		s.mu.Lock()
		uid := t.open.UserID
		s.mu.Unlock()
		s.landSplits(ctx, t, uid, now)
	}

	s.mu.Lock()
	cps := make([]store.LiveTimeCheckpoint, 0, 1024)
	for _, t := range s.byUser {
		if !t.dirty || len(t.pending) > 0 {
			continue
		}
		c := store.LiveTimeCheckpoint{
			SegmentID: t.open.SegmentID, UserID: t.open.UserID, LastSeenAt: time.UnixMilli(t.lastSeenMs),
			Beats: t.beats, MaxBeatGapMs: t.maxGapMs,
		}
		if t.firstMs != 0 {
			c.FirstBeatAt = time.UnixMilli(t.firstMs)
		}
		cps = append(cps, c)
		t.dirty = false
	}
	s.mu.Unlock()
	if !s.startedAt.IsZero() {
		if err := s.st.TouchInstance(ctx, s.instanceID, s.startedAt, now); err != nil {
			slog.Warn("livetime: instance touch", "err", err)
		}
	}
	if len(cps) == 0 {
		return
	}
	const batch = 5000
	for i := 0; i < len(cps); i += batch {
		j := i + batch
		if j > len(cps) {
			j = len(cps)
		}
		n, err := s.st.CheckpointLiveTime(ctx, cps[i:j], now, s.instanceID)
		if err != nil {
			slog.Warn("livetime: checkpoint", "rows", j-i, "err", err)
			s.mu.Lock()
			for _, c := range cps[i:j] {
				if t := s.byUser[c.UserID]; t != nil && t.open.SegmentID == c.SegmentID {
					t.dirty = true
				}
			}
			s.mu.Unlock()
			continue
		}
		s.metrics.CheckpointRows.Add(n)
	}
	s.metrics.Checkpoints.Add(1)
}

func (s *Service) landSplits(ctx context.Context, t *track, uid int64, now time.Time) {
	s.lockUser(uid)
	defer s.unlockUser(uid)
	tx, err := s.st.Begin(ctx)
	if err != nil {
		slog.Warn("livetime: split begin", "err", err)
		return
	}
	defer tx.Rollback(ctx)
	_, after, err := s.applySplitsTx(ctx, tx, t, now)
	if err != nil {
		slog.Warn("livetime: split", "user", uid, "err", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		slog.Warn("livetime: split commit", "user", uid, "err", err)
		return
	}
	after()
}

// ─── reload ──────────────────────────────────────────────────────────────────

// Reload adopts every persisted open segment after a restart: the registry
// is rebuilt from the checkpointed proof (never from "now"), so a host who
// never returns is finalised at their last proof + allowance.
func (s *Service) Reload(ctx context.Context, now time.Time) ([]store.LiveTimeOpen, error) {
	rows, err := s.st.AllLiveTimeOpen(ctx, s.instanceID, now)
	if err != nil {
		return nil, err
	}
	byRoom := map[int64]int{}
	s.mu.Lock()
	for _, o := range rows {
		t := &track{open: o, proof: proof{lastSeenMs: o.LastSeenAt.UnixMilli(), beats: int32(o.Beats), maxGapMs: int32(o.MaxBeatGapMs)}}
		if o.FirstBeatAt != nil {
			t.firstMs = o.FirstBeatAt.UnixMilli()
		}
		s.putTrackLocked(t)
		byRoom[o.RoomID]++
	}
	s.mu.Unlock()
	for _, o := range rows {
		ms, paused, _, err := s.st.LiveTimeClosedInRoom(ctx, o.RoomID, o.UserID, o.StartedAt)
		if err != nil {
			continue
		}
		s.mu.Lock()
		if t := s.byUser[o.UserID]; t != nil {
			t.closedMs, t.pausedMs = ms, paused
		}
		s.mu.Unlock()
	}
	for room, n := range byRoom {
		_ = s.st.InsertLiveTimeAudit(ctx, s.st.Pool(), store.LiveTimeAudit{
			ID: s.ids(), RoomID: room, At: now, Event: EvServerReload, InstanceID: s.instanceID,
			Detail: map[string]any{"open_segments": n},
		})
	}
	if len(rows) > 0 {
		slog.Info("livetime: reloaded open segments", "n", len(rows), "rooms", len(byRoom))
	}
	return rows, nil
}

// SetRoom tells the registry a reloaded segment's room facts (start, kind).
func (s *Service) SetRoom(roomID int64, start time.Time, kind string) {
	s.mu.Lock()
	for _, t := range s.byRoom[roomID] {
		t.roomStart, t.roomKind = start, kind
	}
	s.mu.Unlock()
}

// DropOpen removes a user's open segment from the DB and the registry with
// no ledger write. Only for the "host stuck, cannot go live" recovery path
// when a proper CloseUser/CloseRoom has already failed — the reconciler
// records a finding for the missing segment.
func (s *Service) DropOpen(ctx context.Context, userID int64) error {
	s.lockUser(userID)
	defer s.unlockUser(userID)
	if err := s.st.DropLiveTimeOpen(ctx, userID); err != nil {
		return err
	}
	s.mu.Lock()
	s.dropTrackLocked(userID)
	s.mu.Unlock()
	return nil
}

// CloseOrphans finalises open segments whose room this process does not
// have after reload (the room row is already closed): the participant's
// last proof + allowance, never later.
func (s *Service) CloseOrphans(ctx context.Context, isOpenRoom func(roomID int64) bool, now time.Time) {
	s.mu.Lock()
	var rooms []int64
	for room := range s.byRoom {
		if !isOpenRoom(room) {
			rooms = append(rooms, room)
		}
	}
	s.mu.Unlock()
	for _, room := range rooms {
		if err := s.CloseRoom(ctx, room, ReasonRoomEnded, now, nil); err != nil {
			slog.Warn("livetime: close orphan room", "room", room, "err", err)
		}
	}
}

// ─── registry helpers ────────────────────────────────────────────────────────

// loadClosed fills the running HUD totals from closed segments in this room
// so a resume (unmute, camera on, unpark) does not restart the clock at 0.
func (s *Service) loadClosed(ctx context.Context, roomID, userID int64, since, now time.Time) {
	if s.st == nil {
		return
	}
	if since.IsZero() {
		since = now
	}
	ms, paused, _, err := s.st.LiveTimeClosedInRoom(ctx, roomID, userID, since)
	if err != nil {
		return
	}
	s.mu.Lock()
	if t := s.byUser[userID]; t != nil && t.open.RoomID == roomID {
		t.closedMs, t.pausedMs = ms, paused
	}
	s.mu.Unlock()
}

func (s *Service) putTrackLocked(t *track) {
	s.byUser[t.open.UserID] = t
	m := s.byRoom[t.open.RoomID]
	if m == nil {
		m = make(map[int64]*track, 4)
		s.byRoom[t.open.RoomID] = m
	}
	m[t.open.UserID] = t
}

func (s *Service) dropTrackLocked(userID int64) {
	t := s.byUser[userID]
	if t == nil {
		return
	}
	delete(s.byUser, userID)
	if m := s.byRoom[t.open.RoomID]; m != nil {
		delete(m, userID)
		if len(m) == 0 {
			delete(s.byRoom, t.open.RoomID)
		}
	}
}

func (s *Service) stripe(userID int64) *sync.Mutex {
	return &s.stripes[uint64(userID)%uint64(len(s.stripes))]
}
func (s *Service) lockUser(userID int64)   { s.stripe(userID).Lock() }
func (s *Service) unlockUser(userID int64) { s.stripe(userID).Unlock() }

// lockUsers takes the distinct stripes of a user set in a fixed order.
func (s *Service) lockUsers(users []int64) {
	for _, i := range s.stripeSet(users) {
		s.stripes[i].Lock()
	}
}

func (s *Service) unlockUsers(users []int64) {
	idx := s.stripeSet(users)
	for i := len(idx) - 1; i >= 0; i-- {
		s.stripes[idx[i]].Unlock()
	}
}

func (s *Service) stripeSet(users []int64) []int {
	seen := map[int]struct{}{}
	idx := make([]int, 0, len(users))
	for _, u := range users {
		i := int(uint64(u) % uint64(len(s.stripes)))
		if _, ok := seen[i]; !ok {
			seen[i] = struct{}{}
			idx = append(idx, i)
		}
	}
	sort.Ints(idx)
	return idx
}

func (s *Service) audit(ctx context.Context, db store.DB, roomID, userID, segID int64, at time.Time, ev int16, reqID string, detail map[string]any) error {
	return s.st.InsertLiveTimeAudit(ctx, db, store.LiveTimeAudit{
		ID: s.ids(), RoomID: roomID, UserID: userID, SegmentID: segID, At: at, Event: ev,
		RequestID: reqID, InstanceID: s.instanceID, Detail: detail,
	})
}

func (s *Service) wakeAggregator() {
	select {
	case s.aggWake <- struct{}{}:
	default:
	}
}

// IsUniqueOpenRoom reports the live_rooms one-open-room violation.
func IsUniqueOpenRoom(err error) bool {
	c, ok := store.UniqueViolation(err)
	return ok && c == "live_rooms_one_open"
}

// IsConflict reports a 409 the caller may surface as-is.
func IsConflict(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Status == http.StatusConflict
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
