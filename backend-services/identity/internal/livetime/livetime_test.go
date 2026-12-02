package livetime

import (
	"strings"
	"sync"
	"testing"
	"time"

	"xani.dev/identity/internal/store"
)

type fakeSettings struct {
	ints map[string]int
	strs map[string]string
}

func (f fakeSettings) Int(k string, d int) int {
	if v, ok := f.ints[k]; ok {
		return v
	}
	return d
}

func (f fakeSettings) String(k, d string) string {
	if v, ok := f.strs[k]; ok {
		return v
	}
	return d
}

func newSvc(t *testing.T, set Settings) *Service {
	t.Helper()
	var n int64
	return New(Deps{IDs: func() int64 { n++; return n }, Settings: set, Config: Config{InstanceID: "test-1"}})
}

var t0 = time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)

// openTrack puts an open segment into the registry the way Open does after
// commit, without a database.
func openTrack(s *Service, user, room int64, role int16, at time.Time) *track {
	row := store.LiveTimeOpen{
		UserID: user, SegmentID: s.ids(), RoomID: room, Role: role, Mode: ModeVideo, SegmentNo: 1,
		Ref: refOf(room, role, 0, 1), StartedAt: at, LastSeenAt: at, AllowanceMs: int(s.Allowance(role) / time.Millisecond),
		CalcVersion: CalcVersion, InstanceID: s.instanceID, OwnerSeenAt: at,
	}
	tr := &track{open: row, roomStart: at, roomKind: "video", proof: proof{lastSeenMs: at.UnixMilli()}}
	s.mu.Lock()
	s.putTrackLocked(tr)
	s.mu.Unlock()
	return tr
}

func TestAllowanceIsTimeRule(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	if s.Allowance(RoleHost) != 30*time.Second || s.Allowance(RoleCohost) != 40*time.Second {
		t.Fatalf("defaults %v %v", s.Allowance(RoleHost), s.Allowance(RoleCohost))
	}
	s = newSvc(t, fakeSettings{ints: map[string]int{KeyAllowanceBeats: 3}})
	if s.Allowance(RoleHost) != 45*time.Second {
		t.Fatalf("3 beats = %v", s.Allowance(RoleHost))
	}
	// Out-of-range settings fall back rather than disable the rule.
	s = newSvc(t, fakeSettings{ints: map[string]int{KeyAllowanceBeats: 0}})
	if s.Allowance(RoleHost) != 30*time.Second {
		t.Fatalf("0 beats = %v", s.Allowance(RoleHost))
	}
}

func TestRunningNoHeartbeatFreezesAtAllowance(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	openTrack(s, 7, 100, RoleHost, t0)
	r := s.Running(7, 100, t0.Add(10*time.Second))
	if !r.Known || !r.Counting || r.VerifiedMs != 10_000 || r.PausedMs != 0 || r.SegmentNo != 1 {
		t.Fatalf("10s in: %+v", r)
	}
	r = s.Running(7, 100, t0.Add(30*time.Second))
	if !r.Counting || r.VerifiedMs != 30_000 {
		t.Fatalf("exactly allowance: %+v", r)
	}
	r = s.Running(7, 100, t0.Add(50*time.Minute))
	if r.Counting || r.VerifiedMs != 30_000 {
		t.Fatalf("50min silent must show 30s frozen, not counting: %+v", r)
	}
	// The ledger agrees with the HUD: presence end = start + allowance.
	s.mu.Lock()
	tr := s.byUser[7]
	s.mu.Unlock()
	end, rule := s.endFor(tr.open, tr.lastSeen(), tr.roomStart, t0.Add(50*time.Minute), ReasonHostLost)
	if !end.Equal(t0.Add(30*time.Second)) || rule != "last_seen+allowance" {
		t.Fatalf("end %v rule %s", end, rule)
	}
}

func TestBeatsContinueWithinAllowance(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	openTrack(s, 7, 100, RoleHost, t0)
	now := t0
	for i := 1; i <= 240; i++ { // one hour of 15s beats
		now = t0.Add(time.Duration(i) * 15 * time.Second)
		r := s.Beat(7, 100, now)
		if !r.Counting || r.VerifiedMs != now.Sub(t0).Milliseconds() || r.PausedMs != 0 {
			t.Fatalf("beat %d: %+v", i, r)
		}
	}
	s.mu.Lock()
	tr := s.byUser[7]
	s.mu.Unlock()
	if tr.beats != 240 || tr.maxGapMs != 15_000 || tr.firstMs != t0.Add(15*time.Second).UnixMilli() || !tr.dirty {
		t.Fatalf("proof %+v", tr.proof)
	}
	// Explicit STOP two seconds after the last beat ends at the request time.
	end, rule := s.endFor(tr.open, tr.lastSeen(), tr.roomStart, now.Add(2*time.Second), ReasonHostEnded)
	if !end.Equal(now.Add(2*time.Second)) || rule != "explicit" {
		t.Fatalf("stop end %v %s", end, rule)
	}
	// Loss after the last beat ends at last beat + allowance.
	end, _ = s.endFor(tr.open, tr.lastSeen(), tr.roomStart, now.Add(3*time.Minute), ReasonHostLost)
	if !end.Equal(now.Add(30 * time.Second)) {
		t.Fatalf("lost end %v", end)
	}
}

func TestGapEqualToAllowanceIsNotASplit(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	openTrack(s, 7, 100, RoleHost, t0)
	r := s.Beat(7, 100, t0.Add(30*time.Second))
	if r.SegmentNo != 1 || r.PausedMs != 0 || r.VerifiedMs != 30_000 {
		t.Fatalf("gap == allowance: %+v", r)
	}
	r = s.Beat(7, 100, t0.Add(60*time.Second+time.Millisecond))
	if r.SegmentNo != 2 || r.PausedMs != 1 || r.VerifiedMs != 60_000 {
		t.Fatalf("gap == allowance+1ms must split: %+v", r)
	}
}

func TestGapSplitsAndNeverCountsSilence(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	tr := openTrack(s, 7, 100, RoleHost, t0)
	s.Beat(7, 100, t0.Add(15*time.Second))
	s.Beat(7, 100, t0.Add(30*time.Second)) // last proof at +30s
	// Network dies; the host comes back 5 minutes later.
	back := t0.Add(5*time.Minute + 30*time.Second)
	r := s.Beat(7, 100, back)
	// Verified: 0..30s observed + 30s allowance = 60s. Paused: 4m30s.
	if r.VerifiedMs != 60_000 || r.PausedMs != 270_000 || r.SegmentNo != 2 || !r.Counting {
		t.Fatalf("after return: %+v", r)
	}
	s.mu.Lock()
	pend, dirty, pf := append([]pendingSplit(nil), tr.pending...), tr.dirty, tr.proof
	s.mu.Unlock()
	if len(pend) != 1 || pend[0].lastSeenMs != t0.Add(30*time.Second).UnixMilli() || pend[0].beats != 2 || pend[0].returnMs != back.UnixMilli() {
		t.Fatalf("pending %+v", pend)
	}
	if dirty {
		t.Fatal("a checkpoint must not overwrite the pre-gap proof before the split lands")
	}
	if pf.beats != 1 || pf.lastSeenMs != back.UnixMilli() || pf.firstMs != back.UnixMilli() {
		t.Fatalf("new segment proof %+v", pf)
	}
	// Counting continues from the return.
	r = s.Beat(7, 100, back.Add(15*time.Second))
	if r.VerifiedMs != 75_000 || r.PausedMs != 270_000 || r.SegmentNo != 2 {
		t.Fatalf("after return+15s: %+v", r)
	}
	// Second gap before the first landed: chain, oldest first.
	back2 := back.Add(10 * time.Minute)
	r = s.Beat(7, 100, back2)
	// seg1 60s, seg2 15s + 30s allowance = 45s → 105s; paused 270s + (10m - 45s) = 270 + 555 = 825s.
	if r.VerifiedMs != 105_000 || r.PausedMs != 825_000 || r.SegmentNo != 3 {
		t.Fatalf("second gap: %+v", r)
	}
	s.mu.Lock()
	n := len(tr.pending)
	s.mu.Unlock()
	if n != 2 {
		t.Fatalf("pending chain %d", n)
	}
}

func TestPendingChainIsBounded(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	tr := openTrack(s, 7, 100, RoleHost, t0)
	now := t0
	for i := 0; i < maxPendingSplits+20; i++ {
		now = now.Add(time.Minute)
		s.Beat(7, 100, now)
	}
	s.mu.Lock()
	n := len(tr.pending)
	s.mu.Unlock()
	if n != maxPendingSplits {
		t.Fatalf("pending %d want %d", n, maxPendingSplits)
	}
}

func TestStaleBeatIgnored(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	openTrack(s, 7, 100, RoleHost, t0)
	r := s.Beat(7, 999, t0.Add(time.Second))
	if r.Known {
		t.Fatalf("beat into another room must not be known: %+v", r)
	}
	if s.Running(8, 100, t0).Known {
		t.Fatal("unknown user known")
	}
	if s.metrics.StaleBeats.Load() != 1 {
		t.Fatalf("stale beats %d", s.metrics.StaleBeats.Load())
	}
	// The real segment is untouched.
	s.mu.Lock()
	tr := s.byUser[7]
	s.mu.Unlock()
	if tr.beats != 0 || tr.lastSeenMs != t0.UnixMilli() {
		t.Fatalf("proof moved by stale beat: %+v", tr.proof)
	}
}

func TestRoomCapBoundsEveryRule(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	tr := openTrack(s, 7, 100, RoleHost, t0)
	capAt := t0.Add(12 * time.Hour)
	// Beating past the cap: explicit stop still ends at the cap.
	last := capAt.Add(10 * time.Minute)
	end, rule := s.endFor(tr.open, last, tr.roomStart, last.Add(time.Second), ReasonHostEnded)
	if !end.Equal(capAt) || rule != "room_cap" {
		t.Fatalf("explicit past cap: %v %s", end, rule)
	}
	end, rule = s.endFor(tr.open, last, tr.roomStart, last.Add(time.Hour), ReasonHostLost)
	if !end.Equal(capAt) || rule != "room_cap" {
		t.Fatalf("presence past cap: %v %s", end, rule)
	}
	// max_length with the host still beating ends exactly at the cap …
	end, rule = s.endFor(tr.open, capAt.Add(5*time.Second), tr.roomStart, capAt.Add(9*time.Second), ReasonMaxLength)
	if !end.Equal(capAt) || rule != "room_cap" {
		t.Fatalf("max_length: %v %s", end, rule)
	}
	// … and never pays silence before it.
	end, rule = s.endFor(tr.open, t0.Add(time.Hour), tr.roomStart, capAt.Add(time.Minute), ReasonMaxLength)
	if !end.Equal(t0.Add(time.Hour+30*time.Second)) || rule != "last_seen+allowance" {
		t.Fatalf("max_length after silence: %v %s", end, rule)
	}
	// An explicit STOP after a long silence ends where observation stopped.
	end, rule = s.endFor(tr.open, t0.Add(time.Hour), tr.roomStart, t0.Add(2*time.Hour), ReasonHostEnded)
	if !end.Equal(t0.Add(time.Hour+30*time.Second)) || rule != "last_seen+allowance" {
		t.Fatalf("stop after silence: %v %s", end, rule)
	}
	// A co-host who sat 11h59m in and never beat gets start + allowance (40s),
	// which is still inside the cap; one who sat at 11h59m50s is capped.
	co := openTrack(s, 8, 100, RoleCohost, capAt.Add(-time.Minute))
	co.roomStart = t0
	end, _ = s.endFor(co.open, co.lastSeen(), co.roomStart, capAt.Add(time.Hour), ReasonRoomEnded)
	if !end.Equal(capAt.Add(-time.Minute + 40*time.Second)) {
		t.Fatalf("cohost never beat %v", end)
	}
	co2 := openTrack(s, 9, 100, RoleCohost, capAt.Add(-10*time.Second))
	co2.roomStart = t0
	end, rule = s.endFor(co2.open, co2.lastSeen(), co2.roomStart, capAt.Add(time.Hour), ReasonRoomEnded)
	if !end.Equal(capAt) || rule != "room_cap" {
		t.Fatalf("cohost cap %v %s", end, rule)
	}
	// Without a known room start (stray row) nothing caps below the request.
	end, rule = s.endFor(tr.open, last, time.Time{}, last.Add(time.Second), ReasonHostEnded)
	if !end.Equal(last.Add(time.Second)) || rule != "explicit" {
		t.Fatalf("no room start: %v %s", end, rule)
	}
}

func TestPresenceEndNeverInFuture(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	tr := openTrack(s, 7, 100, RoleHost, t0)
	now := t0.Add(10 * time.Second)
	// Dropped 10s after the last proof: ends now, not at last+30s.
	end, _ := s.endFor(tr.open, t0, tr.roomStart, now, ReasonHostLost)
	if !end.Equal(now) {
		t.Fatalf("presence end in the future: %v", end)
	}
}

func TestMediaOffEventNamed(t *testing.T) {
	if EventName(EvMediaOff) != "MEDIA_OFF" {
		t.Fatalf("got %q", EventName(EvMediaOff))
	}
}

func TestCohostReasonMapping(t *testing.T) {
	if eventFor(ReasonHostEnded, RoleCohost) != EvRoomEnded || eventFor(ReasonHostEnded, RoleHost) != EvStop {
		t.Fatal("host_ended mapping")
	}
	if eventFor(ReasonStand, RoleCohost) != EvCohostLeave || eventFor(ReasonDropped, RoleCohost) != EvCohostDropped {
		t.Fatal("cohost mapping")
	}
	if eventFor(ReasonSplit, RoleHost) != EvSplit || eventFor(ReasonMoved, RoleCohost) != EvMoved {
		t.Fatal("split/moved mapping")
	}
	if eventFor(ReasonMediaOff, RoleHost) != EvMediaOff {
		t.Fatal("media_off mapping")
	}
	for ev := int16(1); ev <= EvMediaOff; ev++ {
		if EventName(ev) == "" || strings.HasPrefix(EventName(ev), "EVENT_") {
			t.Fatalf("event %d unnamed", ev)
		}
	}
}

func TestCheckpointIntervalScalesWithOpenSet(t *testing.T) {
	s := newSvc(t, fakeSettings{ints: map[string]int{KeyCheckpointMinSec: 3, KeyCheckpointBudget: 1000}})
	if s.CheckpointInterval() != 3*time.Second {
		t.Fatalf("empty: %v", s.CheckpointInterval())
	}
	for i := int64(1); i <= 10_000; i++ {
		openTrack(s, i, i, RoleHost, t0)
	}
	if got := s.CheckpointInterval(); got != 10*time.Second {
		t.Fatalf("10k open / 1k budget: %v", got)
	}
	if s.OpenCount() != 10_000 || len(s.OpenInRoom(42)) != 1 {
		t.Fatal("registry")
	}
	if s.metrics.LastCheckpointInterval.Load() != 10_000 {
		t.Fatal("metric")
	}
}

func TestRegistryDropKeepsRoomIndexConsistent(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	openTrack(s, 1, 100, RoleHost, t0)
	openTrack(s, 2, 100, RoleCohost, t0)
	openTrack(s, 3, 100, RoleCohost, t0)
	s.mu.Lock()
	s.dropTrackLocked(2)
	s.dropTrackLocked(2) // idempotent
	s.mu.Unlock()
	if len(s.OpenInRoom(100)) != 2 || s.OpenCount() != 2 {
		t.Fatal("drop")
	}
	s.mu.Lock()
	s.dropTrackLocked(1)
	s.dropTrackLocked(3)
	_, roomLeft := s.byRoom[100]
	s.mu.Unlock()
	if roomLeft {
		t.Fatal("empty room map must be removed")
	}
}

func TestStripeSetSortedDistinct(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	idx := s.stripeSet([]int64{513, 1, 257, 2, 258, -1})
	// 513%256=1, 1, 257%256=1, 2, 258%256=2, -1 → 255 (uint64 wrap)
	if len(idx) != 3 || idx[0] != 1 || idx[1] != 2 || idx[2] != 255 {
		t.Fatalf("%v", idx)
	}
	// lockUsers / unlockUsers pair without deadlock across overlapping sets.
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			users := []int64{int64(i), int64(i + 256), int64(i * 7)}
			s.lockUsers(users)
			s.unlockUsers(users)
		}(i)
	}
	wg.Wait()
}

func TestConcurrentBeatsAreRaceFree(t *testing.T) {
	s := newSvc(t, fakeSettings{})
	for u := int64(1); u <= 64; u++ {
		openTrack(s, u, 100+u%4, RoleHost, t0)
	}
	var wg sync.WaitGroup
	for u := int64(1); u <= 64; u++ {
		wg.Add(1)
		go func(u int64) {
			defer wg.Done()
			for i := 1; i <= 200; i++ {
				s.Beat(u, 100+u%4, t0.Add(time.Duration(i)*10*time.Second))
				s.Running(u, 100+u%4, t0.Add(time.Duration(i)*10*time.Second))
			}
		}(u)
	}
	wg.Wait()
	for u := int64(1); u <= 64; u++ {
		r := s.Running(u, 100+u%4, t0.Add(2000*time.Second))
		if r.VerifiedMs != 2000_000 || r.SegmentNo != 1 {
			t.Fatalf("user %d: %+v", u, r)
		}
	}
}

func TestCalendarFromSettingsFallsBackSafely(t *testing.T) {
	s := newSvc(t, fakeSettings{strs: map[string]string{KeyDayTZ: "Asia/Karachi", KeyDayStart: "09:00"}})
	c := s.Calendar()
	if c.Loc.String() != "Asia/Karachi" || c.DayStartMin != 540 {
		t.Fatalf("%+v", c)
	}
	s = newSvc(t, fakeSettings{strs: map[string]string{KeyDayTZ: "Nowhere/Land"}})
	if !s.Calendar().Same(DefaultCalendar()) {
		t.Fatal("invalid tz must fall back to default, not panic")
	}
	if newSvc(t, nil).Calendar().Loc != time.UTC {
		t.Fatal("nil settings")
	}
}
