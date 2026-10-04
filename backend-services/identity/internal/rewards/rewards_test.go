package rewards

import (
	"encoding/json"
	"testing"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Fixtures live in the Karachi business calendar with a 04:00 day start,
// so every assertion exercises the timezone + day-boundary logic the
// Rewards and Live Time pages share.
func karachi(t *testing.T) livetime.Calendar {
	t.Helper()
	cal, err := livetime.ParseCalendar("Asia/Karachi", "04:00", "monday")
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func at(cal livetime.Calendar, y int, m time.Month, d, hh, mm int) time.Time {
	return time.Date(y, m, d, hh, mm, 0, 0, cal.Loc)
}

func ptr[T any](v T) *T { return &v }

func fixedPolicy(t *testing.T, levels ...int64) *Policy {
	t.Helper()
	v := store.RewardVersion{
		ID: 10, CampaignID: 1, VersionNo: 1, Status: "active", EffectiveFrom: ptr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		EligibleRoles: []int16{RoleHost, RoleCohost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
		PeriodKind: PeriodDay, RewardMode: RewardFixedLevels, Delivery: DeliveryDirect, ChangeBehavior: BehaviorNewPeriods,
	}
	for i, th := range levels {
		v.Levels = append(v.Levels, store.RewardLevel{LevelNo: i + 1, ThresholdMs: th, Asset: AssetCoins, Amount: int64(100 * (i + 1)), AmountCohost: ptr(int64(50 * (i + 1)))})
	}
	p, err := newPolicy(v, store.RewardCampaign{ID: 1, Name: "Daily", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func repeatingPolicy(t *testing.T, interval int64) *Policy {
	t.Helper()
	v := store.RewardVersion{
		ID: 11, CampaignID: 2, VersionNo: 1, Status: "active", EffectiveFrom: ptr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
		PeriodKind: PeriodDay, RewardMode: RewardRepeating, RepeatIntervalMs: interval, RepeatAsset: AssetCoins, RepeatAmount: 10,
		Delivery: DeliveryDirect, ChangeBehavior: BehaviorNewPeriods,
	}
	p, err := newPolicy(v, store.RewardCampaign{ID: 2, Name: "Every 10", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const minute = int64(60_000)

// ─── state machine ───────────────────────────────────────────────────────────

func TestTransitionForwardOnly(t *testing.T) {
	ok := [][2]string{
		{StReached, StBlocked}, {StReached, StEligible}, {StReached, StSuperseded}, {StReached, StExpired},
		{StBlocked, StEligible}, {StBlocked, StSuperseded}, {StBlocked, StExpired},
		{StEligible, StIssued}, {StEligible, StClaimable}, {StEligible, StBlocked}, {StEligible, StCancelled},
		{StClaimable, StClaimed}, {StClaimable, StExpired}, {StClaimable, StCancelled},
		{StIssued, StReversed}, {StClaimed, StReversed},
	}
	for _, p := range ok {
		if !Transition(p[0], p[1]) {
			t.Errorf("%s → %s should be allowed", p[0], p[1])
		}
	}
	bad := [][2]string{
		{StIssued, StEligible}, {StIssued, StBlocked}, {StIssued, StCancelled}, {StClaimed, StClaimable},
		{StReversed, StIssued}, {StExpired, StEligible}, {StSuperseded, StEligible}, {StCancelled, StEligible},
		{StReached, StIssued}, {StBlocked, StIssued}, {StReached, StCancelled},
	}
	for _, p := range bad {
		if Transition(p[0], p[1]) {
			t.Errorf("%s → %s must be rejected", p[0], p[1])
		}
	}
	for _, st := range []string{StExpired, StSuperseded, StCancelled, StReversed} {
		if len(allowed[st]) != 0 || !terminal(st) {
			t.Errorf("%s must be terminal", st)
		}
	}
}

// ─── period keys ─────────────────────────────────────────────────────────────

func TestPeriodKeysFollowBusinessCalendar(t *testing.T) {
	cal := karachi(t)
	// 03:30 local on 2 Mar is still business day 1 Mar (day starts 04:00).
	early := at(cal, 2026, time.March, 2, 3, 30)
	d := periodFor(cal, PeriodDay, 0, early)
	if d.Key != "d:2026-03-01" {
		t.Fatalf("day key before 04:00 = %s, want d:2026-03-01", d.Key)
	}
	if !d.Start.Equal(at(cal, 2026, time.March, 1, 4, 0)) || !d.End.Equal(at(cal, 2026, time.March, 2, 4, 0)) {
		t.Fatalf("day bounds %v..%v", d.Start, d.End)
	}
	late := at(cal, 2026, time.March, 2, 4, 0)
	if periodFor(cal, PeriodDay, 0, late).Key != "d:2026-03-02" {
		t.Fatal("04:00 must open the new business day")
	}
	// Week of Sunday 1 Mar 2026 starts Monday 23 Feb.
	w := periodFor(cal, PeriodWeek, 0, early)
	if w.Key != "w:2026-02-23" {
		t.Fatalf("week key = %s", w.Key)
	}
	m := periodFor(cal, PeriodMonth, 0, early)
	if m.Key != "m:2026-03" {
		t.Fatalf("month key = %s", m.Key)
	}
	r := periodFor(cal, PeriodRolling, 7, early)
	if r.Key != "r7:2026-03-01" || !r.Start.Equal(at(cal, 2026, time.February, 23, 4, 0)) {
		t.Fatalf("rolling key %s start %v", r.Key, r.Start)
	}
	if periodFor(cal, PeriodLifetime, 0, early).Key != "life" {
		t.Fatal("lifetime key")
	}
	// Round trip.
	for _, k := range []string{d.Key, w.Key, m.Key, r.Key, "life", "s:r:42", "s:c:42"} {
		p, err := ParsePeriodKey(cal, k)
		if err != nil || p.Key != k {
			t.Fatalf("parse %s → %v %v", k, p.Key, err)
		}
	}
	if _, err := ParsePeriodKey(cal, "x:1"); err == nil {
		t.Fatal("unknown key must fail")
	}
	if SessionKey(RoleHost, 42, 7) != "r:42" || SessionKey(RoleCohost, 42, 7) != "c:42" || SessionKey(RoleCohost, 42, 0) != "c:42" {
		t.Fatal("session keys must depend on room only")
	}
	if IdemKey(1, 2, "d:2026-03-01", 600000) != "rw:1:2:d:2026-03-01:600000" {
		t.Fatal("idem key format")
	}
}

// ─── snapshot slicing / verified / reached-at ───────────────────────────────

func snapWith(cal livetime.Calendar, pieces ...piece) *TimeSnapshot {
	s := &TimeSnapshot{SessionStart: map[string]time.Time{}, SessionEnd: map[string]time.Time{}}
	for _, p := range pieces {
		s.noteSession(p.SessionKey, p.Start, p.End)
		s.addPieces(cal, p.SegmentID, p.RoomID, p.SessionKey, p.Role, p.Mode, p.Start, p.End, p.Start.Add(-time.Hour*24*30), p.End.Add(time.Hour), p.Historical, p.Open)
	}
	s.clipOverlaps()
	return s
}

func TestSnapshotSlicesAtDayStartAndCountsOnce(t *testing.T) {
	cal := karachi(t)
	// One 2h segment from 03:00 to 05:00 on 2 Mar crosses the 04:00 boundary.
	start := at(cal, 2026, time.March, 2, 3, 0)
	s := snapWith(cal, piece{SegmentID: 1, RoomID: 9, SessionKey: "r:9", Role: RoleHost, Mode: ModeVideo, Start: start, End: start.Add(2 * time.Hour)})
	if len(s.Pieces) != 2 {
		t.Fatalf("pieces = %d, want 2", len(s.Pieces))
	}
	if s.Pieces[0].Day.String() != "2026-03-01" || s.Pieces[0].Ms != 60*minute {
		t.Fatalf("first slice %v %d", s.Pieces[0].Day, s.Pieces[0].Ms)
	}
	if s.Pieces[1].Day.String() != "2026-03-02" || s.Pieces[1].Ms != 60*minute {
		t.Fatalf("second slice %v %d", s.Pieces[1].Day, s.Pieces[1].Ms)
	}
	p := fixedPolicy(t, 30*minute, 90*minute)
	d1 := dayPeriod(cal, livetime.Day{Y: 2026, M: 3, D: 1})
	d2 := dayPeriod(cal, livetime.Day{Y: 2026, M: 3, D: 2})
	if v := s.Verified(p, d1); v.Ms != 60*minute || v.VideoMs != 60*minute || v.HostMs != 60*minute {
		t.Fatalf("day1 verified %+v", v)
	}
	if v := s.Verified(p, d2); v.Ms != 60*minute {
		t.Fatalf("day2 verified %+v", v)
	}
	// 30-minute threshold on day 1 is reached at 03:30 local exactly.
	r := s.ReachedAt(p, d1, 30*minute)
	if !r.OK || !r.At.Equal(start.Add(30*time.Minute)) || r.Role != RoleHost || r.Mode != ModeVideo {
		t.Fatalf("reach = %+v", r)
	}
	if s.ReachedAt(p, d1, 90*minute).OK {
		t.Fatal("90 min not reached on day 1")
	}
	// The reward day for that reach is business day 1 Mar even though the
	// wall clock says 2 Mar 03:30.
	if cal.DayOf(r.At).String() != "2026-03-01" {
		t.Fatalf("reward day = %s", cal.DayOf(r.At))
	}
}

func TestSnapshotOverlapClipsAndCounts(t *testing.T) {
	cal := karachi(t)
	base := at(cal, 2026, time.March, 5, 10, 0)
	s := snapWith(cal,
		piece{SegmentID: 1, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeVideo, Start: base, End: base.Add(20 * time.Minute)},
		piece{SegmentID: 2, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeVideo, Start: base.Add(10 * time.Minute), End: base.Add(30 * time.Minute)},
	)
	if s.Overlaps != 1 {
		t.Fatalf("overlaps = %d", s.Overlaps)
	}
	p := fixedPolicy(t, 25*minute)
	if v := s.Verified(p, dayPeriod(cal, cal.DayOf(base))); v.Ms != 30*minute {
		t.Fatalf("overlap must count once: %d", v.Ms)
	}
}

func TestSnapshotResetWindowsCutTime(t *testing.T) {
	cal := karachi(t)
	base := at(cal, 2026, time.March, 5, 10, 0)
	day := dayPeriod(cal, cal.DayOf(base))
	p := fixedPolicy(t, 25*minute)
	mk := func() *TimeSnapshot {
		return snapWith(cal,
			piece{SegmentID: 1, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeVideo, Start: base, End: base.Add(30 * time.Minute)},
			piece{SegmentID: 2, RoomID: 2, SessionKey: "r:2", Role: RoleHost, Mode: ModeVideo, Start: base.Add(40 * time.Minute), End: base.Add(50 * time.Minute)},
		)
	}
	// Today-style reset: from day start until 10:35 — the first session is
	// gone, the second (after the reset instant) still counts in full.
	s := mk()
	s.applyResets([]store.RewardTimeReset{{FromAt: cal.Start(cal.DayOf(base)), ToAt: base.Add(35 * time.Minute)}})
	if v := s.Verified(p, day); v.Ms != 10*minute {
		t.Fatalf("after reset verified = %d, want 10m", v.Ms)
	}
	if s.ResetMs != 30*minute || len(s.Pieces) != 1 {
		t.Fatalf("reset_ms=%d pieces=%d", s.ResetMs, len(s.Pieces))
	}
	if r := s.ReachedAt(p, day, 25*minute); r.OK {
		t.Fatalf("25m must not be reached after reset")
	}
	// Window strictly inside a piece splits it in two and removes exactly the window.
	s = mk()
	s.applyResets([]store.RewardTimeReset{{FromAt: base.Add(5 * time.Minute), ToAt: base.Add(12 * time.Minute)}})
	if v := s.Verified(p, day); v.Ms != 33*minute {
		t.Fatalf("split verified = %d, want 33m", v.Ms)
	}
	if s.ResetMs != 7*minute || len(s.Pieces) != 3 {
		t.Fatalf("split reset_ms=%d pieces=%d", s.ResetMs, len(s.Pieces))
	}
	// Revoked windows are never passed in; an unrelated window changes nothing.
	s = mk()
	s.applyResets([]store.RewardTimeReset{{FromAt: base.Add(-2 * time.Hour), ToAt: base.Add(-time.Hour)}})
	if v := s.Verified(p, day); v.Ms != 40*minute || s.ResetMs != 0 {
		t.Fatalf("unrelated window verified = %d reset_ms=%d", v.Ms, s.ResetMs)
	}
}

func TestModeRulesAndSingleSession(t *testing.T) {
	cal := karachi(t)
	base := at(cal, 2026, time.March, 5, 10, 0)
	s := snapWith(cal,
		piece{SegmentID: 1, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeAudio, Start: base, End: base.Add(40 * time.Minute)},
		piece{SegmentID: 2, RoomID: 2, SessionKey: "r:2", Role: RoleHost, Mode: ModeVideo, Start: base.Add(time.Hour), End: base.Add(time.Hour + 25*time.Minute)},
		piece{SegmentID: 3, RoomID: 2, SessionKey: "r:2", Role: RoleHost, Mode: ModeVideo, Start: base.Add(2 * time.Hour), End: base.Add(2*time.Hour + 20*time.Minute)},
	)
	day := dayPeriod(cal, cal.DayOf(base))
	mk := func(rule, req string) *Policy {
		p := fixedPolicy(t, 30*minute)
		p.ModeRule, p.TimeRequirement = rule, req
		return p
	}
	cases := []struct {
		rule, req string
		want      int64
	}{
		{ModeRuleCombined, TimeAccumulated, 85 * minute},
		{ModeRuleAudio, TimeAccumulated, 40 * minute},
		{ModeRuleVideo, TimeAccumulated, 45 * minute},
		{ModeRuleEither, TimeAccumulated, 45 * minute},
		{ModeRuleEach, TimeAccumulated, 40 * minute},
		{ModeRuleCombined, TimeSingleSession, 45 * minute}, // room 2 reconnect = one session
		{ModeRuleAudio, TimeSingleSession, 40 * minute},
	}
	for _, c := range cases {
		if v := s.Verified(mk(c.rule, c.req), day); v.Ms != c.want {
			t.Errorf("%s/%s = %d, want %d", c.rule, c.req, v.Ms, c.want)
		}
	}
	// Session period for room 2: 45 minutes, threshold 30 reached 5 min
	// into the second segment (25 + 5).
	p := mk(ModeRuleCombined, TimeSingleSession)
	per := sessionPeriod(cal, "r:2", s.SessionStart["r:2"], s.SessionEnd["r:2"])
	r := s.ReachedAt(p, per, 30*minute)
	if !r.OK || !r.At.Equal(base.Add(2*time.Hour+5*time.Minute)) {
		t.Fatalf("session reach %+v", r)
	}
	// min-session filter drops the 25+20 room only if the *session* total is below.
	q := mk(ModeRuleCombined, TimeAccumulatedMinSes)
	q.MinSessionMs = 44 * minute
	if v := s.Verified(q, day); v.Ms != 45*minute {
		t.Fatalf("min-session verified %d", v.Ms)
	}
}

func TestHistoricalExcludedButShown(t *testing.T) {
	cal := karachi(t)
	base := at(cal, 2026, time.March, 5, 10, 0)
	s := snapWith(cal,
		piece{SegmentID: 1, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeVideo, Start: base, End: base.Add(30 * time.Minute), Historical: true},
		piece{SegmentID: 2, RoomID: 2, SessionKey: "r:2", Role: RoleHost, Mode: ModeVideo, Start: base.Add(time.Hour), End: base.Add(time.Hour + 10*time.Minute)},
	)
	p := fixedPolicy(t, 20*minute)
	v := s.Verified(p, dayPeriod(cal, cal.DayOf(base)))
	if v.Ms != 10*minute || v.HistMs != 30*minute {
		t.Fatalf("verified %+v", v)
	}
	p.IncludeHistorical = true
	if v := s.Verified(p, dayPeriod(cal, cal.DayOf(base))); v.Ms != 40*minute || v.HistMs != 0 {
		t.Fatalf("with historical %+v", v)
	}
}

// ─── thresholds / repeating / amounts ────────────────────────────────────────

func TestReachedThresholdsAndRepeating(t *testing.T) {
	p := fixedPolicy(t, 10*minute, 30*minute, 60*minute)
	if got := p.ReachedThresholds(0, 35*minute); len(got) != 2 || got[0] != 10*minute || got[1] != 30*minute {
		t.Fatalf("fixed reached %v", got)
	}
	if got := p.ReachedThresholds(30*minute, 35*minute); len(got) != 0 {
		t.Fatalf("consumed must not re-pay: %v", got)
	}
	if p.NextThreshold(35*minute) != 60*minute || p.NextThreshold(60*minute) != 0 {
		t.Fatal("next threshold")
	}
	asset, amt, _ := p.Amount(30*minute, RoleCohost)
	if asset != AssetCoins || amt != 100 {
		t.Fatalf("cohost amount %s %d", asset, amt)
	}
	if _, amt, _ := p.Amount(30*minute, RoleHost); amt != 200 {
		t.Fatalf("host amount %d", amt)
	}

	r := repeatingPolicy(t, 10*minute)
	if got := r.ReachedThresholds(0, 35*minute); len(got) != 3 || got[2] != 30*minute {
		t.Fatalf("repeating reached %v", got)
	}
	// Version change: old interval 15 paid up to 45; new interval 10 must
	// start at 50 (first boundary strictly above 45), never 40.
	if got := r.ReachedThresholds(45*minute, 65*minute); len(got) != 2 || got[0] != 50*minute || got[1] != 60*minute {
		t.Fatalf("repeating after version change %v", got)
	}
	if r.NextThreshold(45*minute) != 50*minute {
		t.Fatal("repeating next")
	}
	if r.LevelNo(30*minute) != 3 {
		t.Fatal("repeating level no")
	}
}

// ─── version resolution ──────────────────────────────────────────────────────

func TestResolveVersionDeterministic(t *testing.T) {
	cal := karachi(t)
	camp := store.RewardCampaign{ID: 1, Status: "active"}
	v1 := fixedPolicy(t, 10*minute)
	v1.ID, v1.VersionNo = 1, 1
	v1.EffectiveFrom = ptr(at(cal, 2026, time.March, 1, 4, 0))
	v1.EffectiveTo = ptr(at(cal, 2026, time.March, 5, 12, 0))
	v1.Campaign = camp
	v2 := fixedPolicy(t, 20*minute)
	v2.ID, v2.VersionNo = 2, 2
	v2.EffectiveFrom = ptr(at(cal, 2026, time.March, 5, 12, 0))
	v2.Campaign = camp
	set := &Set{byCamp: map[int64][]*Policy{1: {v1, v2}}, campaigns: []store.RewardCampaign{camp}}

	now := at(cal, 2026, time.March, 5, 15, 0)
	dayStart := at(cal, 2026, time.March, 5, 4, 0)
	// new_periods: the period started under v1 → v1 even though v2 is current.
	v2.ChangeBehavior = BehaviorNewPeriods
	if p := set.Resolve(1, dayStart, time.Time{}, now); p == nil || p.ID != 1 {
		t.Fatalf("new_periods resolved %v", p)
	}
	// Tomorrow's period → v2.
	if p := set.Resolve(1, at(cal, 2026, time.March, 6, 4, 0), time.Time{}, at(cal, 2026, time.March, 6, 5, 0)); p == nil || p.ID != 2 {
		t.Fatal("new period must take v2")
	}
	// new_sessions: session that began 11:00 → v1; one that began 13:00 → v2.
	v2.ChangeBehavior = BehaviorNewSessions
	if p := set.Resolve(1, dayStart, at(cal, 2026, time.March, 5, 11, 0), now); p.ID != 1 {
		t.Fatal("session started under v1")
	}
	if p := set.Resolve(1, dayStart, at(cal, 2026, time.March, 5, 13, 0), now); p.ID != 2 {
		t.Fatal("session started under v2")
	}
	// immediate: always current.
	v2.ChangeBehavior = BehaviorImmediate
	if p := set.Resolve(1, dayStart, at(cal, 2026, time.March, 5, 11, 0), now); p.ID != 2 {
		t.Fatal("immediate must take current")
	}
	// Before any version: nil.
	if p := set.Resolve(1, at(cal, 2026, time.February, 1, 4, 0), time.Time{}, at(cal, 2026, time.February, 1, 5, 0)); p != nil {
		t.Fatal("no version before first effective_from")
	}
	// Period started before the campaign existed, evaluated after: first version applies.
	v2.ChangeBehavior = BehaviorNewPeriods
	if p := set.Resolve(1, at(cal, 2026, time.February, 23, 4, 0), time.Time{}, at(cal, 2026, time.March, 1, 5, 0)); p == nil || p.ID != 1 {
		t.Fatal("new campaign pays the current period from activation")
	}
	// Disabled campaign → nil.
	camp.Status = "disabled"
	v1.Campaign, v2.Campaign = camp, camp
	if ids := set.ActiveCampaigns(now); len(ids) != 0 {
		t.Fatal("disabled campaign must not be active")
	}
}

// ─── conditions ──────────────────────────────────────────────────────────────

func TestConditionTreeValidation(t *testing.T) {
	good := json.RawMessage(`{"all":[{"type":"SESSION_TIME","op":"gte","value":600000},{"any":[{"type":"LIVE_ROLE","op":"in","value":["host"]},{"type":"USER_ROLE","op":"in","value":["vip"]}]}]}`)
	n, err := parseConditions(good)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]bool{}
	n.typesIn(types)
	if !types[CondSessionTime] || !types[CondLiveRole] || !types[CondUserRole] || len(types) != 3 {
		t.Fatalf("types %v", types)
	}
	if n.dirtyMask()&DirtyRole == 0 || n.dirtyMask()&DirtyGiftsReceived != 0 {
		t.Fatalf("dirty mask %b", n.dirtyMask())
	}
	bad := []string{
		`{"type":"NOPE","op":"gte","value":1}`,
		`{"type":"SESSION_TIME","op":"in","value":1}`,
		`{"type":"RECEIVED_GIFT_VALUE","op":"gte","window":"bogus","value":1}`,
		`{"all":[{"all":[{"all":[{"all":[{"type":"SESSION_TIME","op":"gte","value":1}]}]}]}]}`,
	}
	for _, b := range bad {
		if _, err := parseConditions(json.RawMessage(b)); err == nil {
			t.Errorf("must reject %s", b)
		}
	}
	if n, err := parseConditions(json.RawMessage(`{}`)); err != nil || n != nil {
		t.Fatal("empty object = no conditions")
	}
}

// ─── validation of a version ─────────────────────────────────────────────────

func TestValidateVersion(t *testing.T) {
	s := &Service{settings: fakeSettings{}}
	v := store.RewardVersion{
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated, PeriodKind: PeriodDay,
		RewardMode: RewardFixedLevels, Delivery: DeliveryDirect,
		Levels: []store.RewardLevel{{ThresholdMs: 30 * minute, Asset: AssetCoins, Amount: 5}, {ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 1}},
	}
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	if v.Levels[0].ThresholdMs != 10*minute || v.Levels[0].LevelNo != 1 || v.Levels[1].LevelNo != 2 {
		t.Fatal("levels must be sorted and numbered")
	}
	if v.ChangeBehavior != BehaviorNewPeriods || v.ClaimRule != ClaimImmediate {
		t.Fatal("defaults")
	}
	dup := v
	dup.Levels = []store.RewardLevel{{ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 1}, {ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 2}}
	if err := s.Validate(&dup); err == nil {
		t.Fatal("duplicate thresholds")
	}
	ss := v
	ss.TimeRequirement = TimeSingleSession
	if err := s.Validate(&ss); err == nil {
		t.Fatal("single_session needs session period")
	}
	ss.PeriodKind = PeriodSession
	if err := s.Validate(&ss); err != nil {
		t.Fatal(err)
	}
	rep := v
	rep.RewardMode, rep.RepeatIntervalMs, rep.RepeatAsset, rep.RepeatAmount = RewardRepeating, 10*minute, AssetCoins, 1
	if err := s.Validate(&rep); err != nil || len(rep.Levels) != 0 {
		t.Fatalf("repeating %v", err)
	}
	roll := v
	roll.PeriodKind, roll.RollingDays = PeriodRolling, 60
	if err := s.Validate(&roll); err == nil {
		t.Fatal("rolling window over limit")
	}
	claim := v
	claim.Delivery, claim.ClaimRule = DeliveryClaim, ClaimCalendarDays
	if err := s.Validate(&claim); err == nil {
		t.Fatal("calendar_days needs days")
	}
	claim.ClaimDaysOfMonth = []int16{1, 15}
	if err := s.Validate(&claim); err != nil {
		t.Fatal(err)
	}
}

type fakeSettings struct{}

func (fakeSettings) Int(_ string, def int) int          { return def }
func (fakeSettings) String(_ string, def string) string { return def }
func (fakeSettings) Bool(_ string, def bool) bool       { return def }

// ─── message rendering / claim window ────────────────────────────────────────

func TestRenderMessageInBusinessCalendar(t *testing.T) {
	cal := karachi(t)
	reached := at(cal, 2026, time.March, 2, 3, 30) // wall clock 2 Mar, business day 1 Mar
	issued := reached.Add(4 * time.Second)
	l := store.RewardLedgerRow{
		ID: 7, EntryKind: EntryEarn, Asset: AssetCoins, Amount: 100, RequiredMs: 30 * minute, VerifiedMs: 31 * minute, Role: RoleHost,
		Status: LedIssued, RewardDay: cal.DayOf(reached).Date(), ThresholdReachedAt: reached, IssuedAt: &issued,
		BalanceBefore: ptr(int64(900)), BalanceAfter: ptr(int64(1000)),
	}
	m := Render(cal, l, "Daily")
	if m.Day != "2026-03-01" {
		t.Fatalf("day = %s", m.Day)
	}
	if m.ReachedAt != "Mon 02 Mar 03:30:00" || m.AddedAt != "Mon 02 Mar 03:30:04" {
		t.Fatalf("times %q %q", m.ReachedAt, m.AddedAt)
	}
	if m.Status != "added" || m.StatusLabel != "Added" || m.Title != "+100 coins" {
		t.Fatalf("status/title %q %q %q", m.Status, m.StatusLabel, m.Title)
	}
	if m.Before == nil || *m.Before != 900 || *m.After != 1000 {
		t.Fatal("balance before/after")
	}
	if !contains([]string{m.Detail}, m.Detail) || len(m.Detail) == 0 || m.TZ != "Asia/Karachi" {
		t.Fatal("detail/tz")
	}
	// Claimable rendering.
	l.Status, l.IssuedAt, l.BalanceBefore, l.BalanceAfter = LedClaimable, nil, nil, nil
	if m := Render(cal, l, "Daily"); m.Status != "claimable" || m.AddedAt != "" {
		t.Fatalf("claimable %+v", m)
	}
}

func TestClaimWindowCalendarDays(t *testing.T) {
	cal := karachi(t)
	p := fixedPolicy(t, 10*minute)
	p.Delivery, p.ClaimRule, p.ClaimDaysOfMonth = DeliveryClaim, ClaimCalendarDays, []int16{1, 15}
	now := at(cal, 2026, time.March, 5, 10, 0)
	from, until := claimWindow(p, cal, now)
	if !from.Equal(at(cal, 2026, time.March, 15, 4, 0)) || until == nil || !until.Equal(at(cal, 2026, time.March, 16, 4, 0)) {
		t.Fatalf("window %v..%v", from, until)
	}
	p.ClaimRule, p.ClaimAfterMs, p.ClaimExpiresMs = ClaimRelative, int64(time.Hour/time.Millisecond), int64(24*time.Hour/time.Millisecond)
	from, until = claimWindow(p, cal, now)
	if !from.Equal(now.Add(time.Hour)) || !until.Equal(now.Add(25*time.Hour)) {
		t.Fatalf("relative %v..%v", from, until)
	}
}

func TestSimulate(t *testing.T) {
	p := fixedPolicy(t, 10*minute, 30*minute)
	out, err := Simulate(p.RewardVersion, SimInput{Role: RoleHost, AudioMs: 5 * minute, VideoMs: 20 * minute})
	if err != nil {
		t.Fatal(err)
	}
	if out.Verified != 25*minute || len(out.Thresholds) != 1 || out.Thresholds[0] != 10*minute || out.NextMs != 30*minute {
		t.Fatalf("sim %+v", out)
	}
	out, _ = Simulate(p.RewardVersion, SimInput{Role: 99, VideoMs: 60 * minute})
	if out.Reason != ReasonRoleNotAllowed {
		t.Fatal("role not allowed")
	}
}
