package rewards

import (
	"context"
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
	// Same floor under plain accumulated — short sessions must not tip the hour.
	plain := mk(ModeRuleCombined, TimeAccumulated)
	plain.MinSessionMs = 44 * minute
	if v := s.Verified(plain, day); v.Ms != 45*minute {
		t.Fatalf("accumulated+min_session verified %d", v.Ms)
	}
	// Repeating with min_session unset: interval itself is the floor (no scrap tip).
	rep := mk(ModeRuleCombined, TimeAccumulated)
	rep.RewardMode = RewardRepeating
	rep.RepeatIntervalMs = 44 * minute
	if v := s.Verified(rep, day); v.Ms != 45*minute {
		t.Fatalf("repeating default min-session verified %d", v.Ms)
	}
}

func TestPiecesForClipsToPeriod(t *testing.T) {
	cal := karachi(t)
	base := at(cal, 2026, time.March, 5, 10, 0)
	// One piece that starts before the day window — only the overlap must count.
	s := &TimeSnapshot{UserID: 1, At: base.Add(2 * time.Hour), SessionStart: map[string]time.Time{}, SessionEnd: map[string]time.Time{}}
	s.Pieces = []piece{{
		SegmentID: 1, RoomID: 1, SessionKey: "r:1", Role: RoleHost, Mode: ModeVideo,
		Day: cal.DayOf(base), Start: base.Add(-30 * time.Minute), End: base.Add(30 * time.Minute), Ms: 60 * minute,
	}}
	p := fixedPolicy(t, 10*minute)
	day := dayPeriod(cal, cal.DayOf(base))
	v := s.Verified(p, day)
	// Day starts at 04:00 Karachi; base is 10:00 so full 30m after day start counts…
	// Piece starts 09:30, day period start is cal.Start(day) = 04:00, so clip keeps 09:30–10:30 = 60m if both in day.
	// Ensure we never count more than the period overlap.
	ps, _ := s.piecesFor(p, day)
	if len(ps) != 1 {
		t.Fatalf("pieces %d", len(ps))
	}
	if ps[0].Start.Before(day.Start) || ps[0].End.After(day.End) {
		t.Fatalf("piece not clipped to period: %+v vs [%v,%v)", ps[0], day.Start, day.End)
	}
	want := ps[0].End.Sub(ps[0].Start).Milliseconds()
	if v.Ms != want || v.Ms != 60*minute {
		t.Fatalf("verified %d want %d (piece ms)", v.Ms, want)
	}
}

func TestHasDayHourCap(t *testing.T) {
	p := &Policy{RewardVersion: store.RewardVersion{MaxPerDay: 1}}
	if !hasDayHourCap(p) {
		t.Fatal("max_per_day")
	}
	p2 := &Policy{RewardVersion: store.RewardVersion{}}
	if hasDayHourCap(p2) {
		t.Fatal("empty")
	}
}

func TestCohostOnly(t *testing.T) {
	host := &Policy{RewardVersion: store.RewardVersion{EligibleRoles: []int16{RoleHost}}}
	co := &Policy{RewardVersion: store.RewardVersion{EligibleRoles: []int16{RoleCohost}}}
	both := &Policy{RewardVersion: store.RewardVersion{EligibleRoles: []int16{RoleHost, RoleCohost}}}
	if cohostOnly(host) || !cohostOnly(co) || cohostOnly(both) {
		t.Fatalf("cohostOnly host=%v co=%v both=%v", cohostOnly(host), cohostOnly(co), cohostOnly(both))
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

// Changing the business timezone remaps which day-label a UTC instant falls
// on. Sessions already lived (and often already paid) under the old calendar
// must not count toward the new "today" — otherwise idle hosts are auto-paid
// without going live after the change.
func TestCountableSinceBlocksTZRemapPayout(t *testing.T) {
	utc := livetime.DefaultCalendar()
	// Host went live 22:00–23:30 UTC on Nov 11 (counts as d:2026-11-11 under UTC).
	liveStart := time.Date(2026, 11, 11, 22, 0, 0, 0, time.UTC)
	liveEnd := time.Date(2026, 11, 11, 23, 30, 0, 0, time.UTC)
	// Operator switches to UTC+5 midnight: that same session now sits inside
	// business day 2026-11-12 ([2026-11-11 19:00 UTC, 2026-11-12 19:00 UTC)).
	pkt, err := livetime.ParseCalendar("Asia/Karachi", "00:00", "monday")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC) // "today" under PKT, host not live
	activated := time.Date(2026, 11, 12, 3, 0, 0, 0, time.UTC)

	s := &TimeSnapshot{SessionStart: map[string]time.Time{}, SessionEnd: map[string]time.Time{}}
	s.addPieces(pkt, 1, 9, "r:9", RoleHost, ModeVideo, liveStart, liveEnd, liveStart.Add(-time.Hour), now, false, false)
	// Without the floor the remapped session would satisfy a 60-minute day campaign.
	per := dayPeriod(pkt, pkt.DayOf(now))
	p := fixedPolicy(t, 60*minute)
	if v := s.Verified(p, per); v.Ms < 60*minute {
		t.Fatalf("precondition: remapped session should count before floor, got %+v (utc day would be %s)", v, utc.DayOf(liveStart))
	}
	s.applyCountableSince(pkt, activated)
	v := s.Verified(p, per)
	if v.Ms != 0 {
		t.Fatalf("after calendar change, idle host must not earn from remapped time: %+v", v)
	}
	if v.HistMs < 60*minute {
		t.Fatalf("pre-activation time should show as historical, got %+v", v)
	}
}

func TestCountableSinceKeepsPostActivationLive(t *testing.T) {
	pkt, err := livetime.ParseCalendar("Asia/Karachi", "00:00", "monday")
	if err != nil {
		t.Fatal(err)
	}
	activated := time.Date(2026, 11, 12, 3, 0, 0, 0, time.UTC)
	// Live after the calendar change — must still count.
	liveStart := time.Date(2026, 11, 12, 4, 0, 0, 0, time.UTC)
	liveEnd := time.Date(2026, 11, 12, 5, 30, 0, 0, time.UTC)
	s := &TimeSnapshot{SessionStart: map[string]time.Time{}, SessionEnd: map[string]time.Time{}}
	s.addPieces(pkt, 1, 9, "r:9", RoleHost, ModeVideo, liveStart, liveEnd, liveStart.Add(-time.Hour), liveEnd, false, false)
	s.applyCountableSince(pkt, activated)
	p := fixedPolicy(t, 60*minute)
	v := s.Verified(p, dayPeriod(pkt, pkt.DayOf(liveEnd)))
	if v.Ms != 90*minute || v.HistMs != 0 {
		t.Fatalf("post-activation live must count: %+v", v)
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

// USER_ROLE_DAYS is a tenure rule: the number of days judged against named
// role grants. Roles are required, de-duplicated, and the leaf wakes on the
// role dirty bit so a grant re-judges it promptly.
func TestRoleDaysCondition(t *testing.T) {
	n, err := parseConditions(json.RawMessage(`{"type":"USER_ROLE_DAYS","op":"lte","value":8,"roles":["star_host"," star_host ","agency"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Type != CondRoleDays || n.Num != 8 || len(n.Roles) != 2 || n.Roles[0] != "star_host" || n.Roles[1] != "agency" {
		t.Fatalf("parsed %+v", n)
	}
	if n.dirtyMask()&DirtyRole == 0 {
		t.Fatalf("dirty mask %b must include roles", n.dirtyMask())
	}
	for _, bad := range []string{
		`{"type":"USER_ROLE_DAYS","op":"gte","value":8}`,                      // no roles named
		`{"type":"USER_ROLE_DAYS","op":"gte","value":8,"roles":["  "]}`,       // only blank roles
		`{"type":"USER_ROLE_DAYS","op":"in","value":8,"roles":["star_host"]}`, // tenure is a number, not a set
		`{"type":"USER_ROLE_DAYS","op":"gte","value":-1,"roles":["star_host"]}`,
	} {
		if _, err := parseConditions(json.RawMessage(bad)); err == nil {
			t.Errorf("must reject %s", bad)
		}
	}
	// A whole version carries it into condition_types for dirty routing.
	s := &Service{settings: fakeSettings{}}
	v := store.RewardVersion{
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated, PeriodKind: PeriodDay,
		RewardMode: RewardFixedLevels, Delivery: DeliveryDirect,
		Levels:     []store.RewardLevel{{ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 1}},
		Conditions: json.RawMessage(`{"type":"USER_ROLE_DAYS","op":"gte","value":3,"roles":["star_host"]}`),
	}
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	if len(v.ConditionTypes) != 1 || v.ConditionTypes[0] != CondRoleDays {
		t.Fatalf("condition_types %v", v.ConditionTypes)
	}
	// The dashboard vocabulary advertises the role picker.
	found := false
	for _, ct := range ConditionTypes() {
		if ct["type"] == CondRoleDays {
			found = ct["roles"] == true && ct["numeric"] == true
		} else if ct["roles"] == true {
			t.Fatalf("%v must not advertise a role picker", ct["type"])
		}
	}
	if !found {
		t.Fatal("USER_ROLE_DAYS missing from ConditionTypes or not flagged roles+numeric")
	}
}

// FACE_VERIFIED is a yes/no rule: value true (JSON or string) parses, it
// wakes on the face dirty bit only, and anything but true is rejected.
func TestFaceVerifiedCondition(t *testing.T) {
	for _, raw := range []string{
		`{"type":"FACE_VERIFIED","op":"eq","value":true}`,
		`{"type":"FACE_VERIFIED","op":"eq","value":"true"}`,
	} {
		n, err := parseConditions(json.RawMessage(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if n.Type != CondFaceVerified || len(n.Values) != 1 || n.Values[0] != "true" {
			t.Fatalf("%s parsed as %+v", raw, n)
		}
		if n.dirtyMask() != DirtyFace {
			t.Fatalf("dirty mask %b, want face only", n.dirtyMask())
		}
	}
	for _, raw := range []string{
		`{"type":"FACE_VERIFIED","op":"eq","value":false}`,
		`{"type":"FACE_VERIFIED","op":"eq","value":"no"}`,
		`{"type":"FACE_VERIFIED","op":"gte","value":true}`,
		`{"type":"FACE_VERIFIED","op":"eq","window":"current_day","value":true}`,
	} {
		if _, err := parseConditions(json.RawMessage(raw)); err == nil {
			t.Errorf("must reject %s", raw)
		}
	}
	// Leaf judgement reads the cached snapshot status: verified passes,
	// every other status (and no record) blocks with FACE_NOT_VERIFIED.
	n, _ := parseConditions(json.RawMessage(`{"type":"FACE_VERIFIED","op":"eq","value":true}`))
	for _, c := range []struct {
		status int16
		pass   bool
	}{{store.FaceVerifiedS, true}, {store.FacePending, false}, {store.FaceReview, false}, {store.FaceRejected, false}, {0, false}} {
		cs := &ConditionSnapshot{face: c.status, faceOK: true}
		ok, trail, reason, err := n.evaluate(evalInput{ctx: context.Background(), cs: cs})
		if err != nil {
			t.Fatal(err)
		}
		if ok != c.pass {
			t.Fatalf("status %d: pass=%v", c.status, ok)
		}
		if !c.pass && (reason != ReasonFaceNotVerified || trail[0].Reason != ReasonFaceNotVerified) {
			t.Fatalf("status %d: reason %q", c.status, reason)
		}
		if trail[0].Actual != c.pass || trail[0].Required != true {
			t.Fatalf("status %d: trail %+v", c.status, trail[0])
		}
	}
	// The dashboard vocabulary advertises it as a boolean rule.
	found := false
	for _, ct := range ConditionTypes() {
		if ct["type"] == CondFaceVerified {
			found = ct["boolean"] == true && !ct["numeric"].(bool)
		}
	}
	if !found {
		t.Fatal("FACE_VERIFIED missing from ConditionTypes or not flagged boolean")
	}
}

// PURCHASED_COINS is a lifetime min/max on coins bought (system top-up +
// seller receive). Window is always lifetime; the dirty bit is purchase-only.
func TestPurchasedCoinsCondition(t *testing.T) {
	n, err := parseConditions(json.RawMessage(`{"type":"PURCHASED_COINS","op":"gte","value":1,"window":"lifetime"}`))
	if err != nil {
		t.Fatal(err)
	}
	if n.Type != CondPurchasedCoins || n.Num != 1 || n.Window != WinLifetime {
		t.Fatalf("parsed %+v", n)
	}
	if n.dirtyMask() != DirtyPurchase {
		t.Fatalf("dirty mask %b, want purchase only", n.dirtyMask())
	}
	for _, raw := range []string{
		`{"type":"PURCHASED_COINS","op":"eq","value":1,"window":"lifetime"}`,
		`{"type":"PURCHASED_COINS","op":"gte","value":1,"window":"period"}`,
		`{"type":"PURCHASED_COINS","op":"gte","value":-1,"window":"lifetime"}`,
	} {
		if _, err := parseConditions(json.RawMessage(raw)); err == nil {
			t.Errorf("must reject %s", raw)
		}
	}
	cs := &ConditionSnapshot{purchased: 0, purchasedOK: true}
	ok, trail, reason, err := n.evaluate(evalInput{ctx: context.Background(), cs: cs})
	if err != nil || ok || reason != ReasonPurchaseNotMet || trail[0].Pass {
		t.Fatalf("zero coins: ok=%v reason=%q trail=%+v err=%v", ok, reason, trail, err)
	}
	cs.purchased = 50
	ok, trail, reason, err = n.evaluate(evalInput{ctx: context.Background(), cs: cs})
	if err != nil || !ok || reason != "" || !trail[0].Pass || trail[0].Actual != float64(50) {
		t.Fatalf("50 coins: ok=%v reason=%q trail=%+v err=%v", ok, reason, trail, err)
	}
	found := false
	for _, ct := range ConditionTypes() {
		if ct["type"] == CondPurchasedCoins {
			found = ct["numeric"] == true && len(ct["windows"].([]string)) == 1 && ct["windows"].([]string)[0] == WinLifetime
		}
	}
	if !found {
		t.Fatal("PURCHASED_COINS missing from ConditionTypes or not lifetime+numeric")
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
	if m.Status != "added" || m.StatusLabel != "Added to wallet" || m.Title != "+100 coins" {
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

// ─── per-level rules + cycle restarts (migration 00068) ─────────────────────

func TestCyclePeriods(t *testing.T) {
	cal := karachi(t)
	// Restart every Monday and Thursday. Sat 10 Oct 2026 sits in the cycle
	// that opened Thu 8 Oct and closes at the start of Mon 12 Oct.
	wk := cycleRule{Weekdays: []int16{1, 4}}
	p := cyclePeriod(cal, livetime.Day{Y: 2026, M: 10, D: 10}, wk)
	if p.Key != "c:2026-10-08:2026-10-12" || !p.Start.Equal(at(cal, 2026, time.October, 8, 4, 0)) || !p.End.Equal(at(cal, 2026, time.October, 12, 4, 0)) {
		t.Fatalf("weekday cycle %s %v..%v", p.Key, p.Start, p.End)
	}
	// A restart day is the first day of its own cycle.
	if cyclePeriod(cal, livetime.Day{Y: 2026, M: 10, D: 12}, wk).Key != "c:2026-10-12:2026-10-15" {
		t.Fatal("restart day opens its cycle")
	}
	// 1st and 15th; "31" means the last day of short months.
	dom := cycleRule{DaysOfMonth: []int16{1, 15}}
	if k := cyclePeriod(cal, livetime.Day{Y: 2026, M: 2, D: 20}, dom).Key; k != "c:2026-02-15:2026-03-01" {
		t.Fatalf("days-of-month cycle %s", k)
	}
	last := cycleRule{DaysOfMonth: []int16{31}}
	if k := cyclePeriod(cal, livetime.Day{Y: 2026, M: 4, D: 10}, last).Key; k != "c:2026-03-31:2026-04-30" {
		t.Fatalf("31st clamps to month end: %s", k)
	}
	// Every 10 days from 1 Oct: 1, 11, 21, 31 Oct … and before the anchor too.
	ev := cycleRule{EveryDays: 10, Anchor: livetime.Day{Y: 2026, M: 10, D: 1}}
	if k := cyclePeriod(cal, livetime.Day{Y: 2026, M: 10, D: 25}, ev).Key; k != "c:2026-10-21:2026-10-31" {
		t.Fatalf("every-N cycle %s", k)
	}
	if k := cyclePeriod(cal, livetime.Day{Y: 2026, M: 9, D: 25}, ev).Key; k != "c:2026-09-21:2026-10-01" {
		t.Fatalf("every-N before anchor %s", k)
	}
	// Keys rebuild their bounds without the version.
	for _, k := range []string{"c:2026-10-08:2026-10-12", "c:2026-03-31:2026-04-30"} {
		q, err := ParsePeriodKey(cal, k)
		if err != nil || q.Key != k || q.Kind != PeriodCycle || !q.End.After(q.Start) {
			t.Fatalf("parse %s → %+v %v", k, q, err)
		}
	}
	for _, bad := range []string{"c:2026-10-08", "c:2026-10-12:2026-10-08", "c:x:y"} {
		if _, err := ParsePeriodKey(cal, bad); err == nil {
			t.Fatalf("must reject %s", bad)
		}
	}
	// periodForPolicy routes cycle versions; other kinds are untouched.
	v := fixedPolicy(t, 10*minute).RewardVersion
	v.PeriodKind, v.CycleWeekdays = PeriodCycle, []int16{1, 4}
	cp, err := newPolicy(v, store.RewardCampaign{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if periodForPolicy(cal, cp, at(cal, 2026, time.October, 10, 12, 0), time.Time{}).Key != "c:2026-10-08:2026-10-12" {
		t.Fatal("periodForPolicy cycle")
	}
	if periodForPolicy(cal, fixedPolicy(t, 10*minute), at(cal, 2026, time.October, 10, 12, 0), time.Time{}).Key != "d:2026-10-10" {
		t.Fatal("periodForPolicy day")
	}
}

func TestLevelConditionsScopedToLevel(t *testing.T) {
	cal := karachi(t)
	v := fixedPolicy(t, 10*minute, 20*minute, 30*minute).RewardVersion
	v.Levels[1].Conditions = json.RawMessage(`{"type":"LIVE_MODE","op":"eq","value":"video"}`)
	p, err := newPolicy(v, store.RewardCampaign{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if p.LevelCond(20*minute) == nil || p.LevelCond(10*minute) != nil || p.LevelCond(30*minute) != nil {
		t.Fatal("level tree must attach to level 2 only")
	}
	if p.dirtyMask()&DirtyTime == 0 {
		t.Fatal("dirty mask must include level trees")
	}
	cs := newConditionSnapshot(nil, cal, 1, at(cal, 2026, time.March, 5, 10, 0), time.Time{})
	in := evalInput{snap: &TimeSnapshot{}, cs: cs, pol: p, per: dayPeriod(cal, livetime.Day{Y: 2026, M: 3, D: 5}), role: RoleHost, mode: ModeAudio}
	// Audio host: level 1 and 3 pass (no rule), level 2 fails with its leaf tagged.
	for _, th := range []int64{10 * minute, 30 * minute} {
		if ok, trail, _, err := p.evaluateFor(in, th); err != nil || !ok || len(trail) != 0 {
			t.Fatalf("level %d: %v %v %v", th/minute, ok, trail, err)
		}
	}
	ok, trail, reason, err := p.evaluateFor(in, 20*minute)
	if err != nil || ok || reason != ReasonModeNotAllowed || len(trail) != 1 || trail[0].LevelNo != 2 || trail[0].Pass {
		t.Fatalf("level 2: ok=%v reason=%s trail=%+v err=%v", ok, reason, trail, err)
	}
	in.mode = ModeVideo
	if ok, _, _, _ := p.evaluateFor(in, 20*minute); !ok {
		t.Fatal("video host passes level 2")
	}
	// Version tree failing fails every level, level trail still appended.
	p.Cond, _ = parseConditions(json.RawMessage(`{"type":"LIVE_ROLE","op":"eq","value":"cohost"}`))
	ok, trail, reason, _ = p.evaluateFor(in, 20*minute)
	if ok || reason != ReasonRoleNotAllowed || len(trail) != 2 || trail[0].LevelNo != 0 || trail[1].LevelNo != 2 {
		t.Fatalf("merged trail %v %s %+v", ok, reason, trail)
	}
}

func TestLevelScheduleAndChainHelpers(t *testing.T) {
	// Mon–Wed only.
	l := store.RewardLevel{DaysOfWeek: []int16{1, 2, 3}}
	thu := livetime.Day{Y: 2026, M: 10, D: 15}
	if open, next := levelScheduleOpen(l, thu); open || next.String() != "2026-10-19" {
		t.Fatalf("thursday closed, opens monday: %v %s", open, next)
	}
	if open, _ := levelScheduleOpen(l, livetime.Day{Y: 2026, M: 10, D: 13}); !open {
		t.Fatal("tuesday open")
	}
	// 31st of each month: April has 30 days, so the 30th counts.
	l = store.RewardLevel{DaysOfMonth: []int16{31}}
	if open, _ := levelScheduleOpen(l, livetime.Day{Y: 2026, M: 4, D: 30}); !open {
		t.Fatal("31st clamps to 30 April")
	}
	// Date range, inclusive; past the end never reopens.
	from, until := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	l = store.RewardLevel{ActiveFrom: &from, ActiveUntil: &until}
	if open, _ := levelScheduleOpen(l, livetime.Day{Y: 2026, M: 10, D: 10}); !open {
		t.Fatal("last day inclusive")
	}
	if open, next := levelScheduleOpen(l, livetime.Day{Y: 2026, M: 10, D: 11}); open || !next.IsZero() {
		t.Fatal("closed for good after the end date")
	}
	if open, next := levelScheduleOpen(l, livetime.Day{Y: 2026, M: 9, D: 29}); open || next.String() != "2026-10-01" {
		t.Fatalf("before the start: %v %s", open, next)
	}
	if open, _ := levelScheduleOpen(store.RewardLevel{}, thu); !open {
		t.Fatal("no schedule = always open")
	}
	p := fixedPolicy(t, 10*minute, 20*minute, 30*minute)
	if p.PreviousThreshold(10*minute) != 0 || p.PreviousThreshold(20*minute) != 10*minute || p.PreviousThreshold(30*minute) != 20*minute || p.PreviousThreshold(25*minute) != 0 {
		t.Fatal("previous threshold")
	}
}

func TestResumeFloorSkipsLowerLevels(t *testing.T) {
	p := fixedPolicy(t, 10*minute, 20*minute, 30*minute)
	if p.ResumeFloor() != 0 {
		t.Fatal("default resumes at level 1")
	}
	p.ResetToLevelNo = 3
	if p.ResumeFloor() != 20*minute {
		t.Fatalf("resume at 3 → floor is level 2's threshold, got %d", p.ResumeFloor())
	}
	// With 25 min verified and the floor applied, only level 3 is outstanding
	// and the next threshold is 30 min, not 10.
	if got := p.ReachedThresholds(p.ResumeFloor(), 25*minute); len(got) != 0 {
		t.Fatalf("levels 1–2 are skipped, got %v", got)
	}
	if p.NextThreshold(p.ResumeFloor()) != 30*minute {
		t.Fatal("next after floor")
	}
	if got := p.ReachedThresholds(p.ResumeFloor(), 35*minute); len(got) != 1 || got[0] != 30*minute {
		t.Fatalf("level 3 pays after the floor: %v", got)
	}
	p.ResetToLevelNo = 9 // beyond the ladder: everything but the top level is skipped
	if p.ResumeFloor() != 30*minute {
		t.Fatal("floor clamps to the ladder")
	}
	rep := repeatingPolicy(t, 10*minute)
	rep.ResetToLevelNo = 3
	if rep.ResumeFloor() != 0 {
		t.Fatal("repeating rewards have no resume level")
	}
}

func TestValidateLevelRulesAndCycle(t *testing.T) {
	s := &Service{settings: fakeSettings{}}
	base := func() store.RewardVersion {
		return store.RewardVersion{
			EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated, PeriodKind: PeriodDay,
			RewardMode: RewardFixedLevels, Delivery: DeliveryDirect,
			Levels: []store.RewardLevel{{ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 1}, {ThresholdMs: 30 * minute, Asset: AssetCoins, Amount: 5}},
		}
	}
	// Level condition types join condition_types; empty trees normalise to {}.
	v := base()
	v.Levels[1].Conditions = json.RawMessage(`{"type":"RECEIVED_GIFT_VALUE","op":"gte","window":"rolling_days","window_n":7,"value":500}`)
	v.Levels[1].DaysOfWeek = []int16{3, 1, 1}
	v.Levels[1].MaxTotal, v.Levels[1].RequiresPrevious = 3, true
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	if len(v.ConditionTypes) != 1 || v.ConditionTypes[0] != CondReceivedValue {
		t.Fatalf("condition_types %v", v.ConditionTypes)
	}
	if string(v.Levels[0].Conditions) != "{}" || len(v.Levels[1].DaysOfWeek) != 2 || v.Levels[1].DaysOfWeek[0] != 1 {
		t.Fatalf("normalised level %+v", v.Levels)
	}
	bad := base()
	bad.Levels[1].Conditions = json.RawMessage(`{"type":"NOPE","op":"gte","value":1}`)
	if err := s.Validate(&bad); err == nil {
		t.Fatal("bad level condition")
	}
	bad = base()
	bad.Levels[0].RequiresPrevious = true
	if err := s.Validate(&bad); err == nil {
		t.Fatal("first level cannot require a previous one")
	}
	bad = base()
	bad.Levels[0].DaysOfWeek = []int16{7}
	if err := s.Validate(&bad); err == nil {
		t.Fatal("weekday range")
	}
	bad = base()
	bad.Levels[0].MaxPerDay = -1
	if err := s.Validate(&bad); err == nil {
		t.Fatal("negative cap")
	}
	// Resume level.
	r := base()
	r.ResetToLevelNo = 2
	if err := s.Validate(&r); err != nil {
		t.Fatal(err)
	}
	r.ResetToLevelNo = 3
	if err := s.Validate(&r); err == nil {
		t.Fatal("no level 3")
	}
	r = base()
	r.ResetToLevelNo, r.PeriodKind = 2, PeriodLifetime
	if err := s.Validate(&r); err == nil {
		t.Fatal("lifetime never restarts")
	}
	// Cycle schedule: exactly one of the three.
	c := base()
	c.PeriodKind = PeriodCycle
	if err := s.Validate(&c); err == nil {
		t.Fatal("cycle needs a schedule")
	}
	c.CycleWeekdays = []int16{4, 1}
	if err := s.Validate(&c); err != nil || c.CycleWeekdays[0] != 1 || c.CycleAnchor != nil {
		t.Fatalf("weekday cycle %v %+v", err, c.CycleWeekdays)
	}
	c.CycleDaysOfMonth = []int16{15}
	if err := s.Validate(&c); err == nil {
		t.Fatal("two schedules at once")
	}
	c = base()
	c.PeriodKind, c.CycleEveryDays = PeriodCycle, 10
	if err := s.Validate(&c); err == nil {
		t.Fatal("every-N needs an anchor")
	}
	anchor := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	c.CycleAnchor = &anchor
	if err := s.Validate(&c); err != nil {
		t.Fatal(err)
	}
	// A day period drops any stray cycle fields.
	d := base()
	d.CycleWeekdays, d.CycleEveryDays, d.CycleAnchor = []int16{1}, 3, &anchor
	if err := s.Validate(&d); err != nil || len(d.CycleWeekdays) != 0 || d.CycleEveryDays != 0 || d.CycleAnchor != nil {
		t.Fatalf("cycle fields cleared for day periods: %v %+v", err, d)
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

// ─── period-shape change: legacy periods never mint ──────────────────────────

// When a version changes the period shape (per-host cycle → calendar week),
// a host's old cycle can still be open while the new week runs. The old
// period must stay a target (its blocked rows drip out to their deadline)
// but tagged legacy, so evaluateTarget never mints new thresholds there —
// otherwise one live hour would pay in both periods.
func TestTargetSetPeriodShapeChange(t *testing.T) {
	cal := karachi(t)
	now := at(cal, 2026, time.November, 3, 12, 0) // Tuesday 3 Nov 2026

	// The active policy now runs on the shared calendar week.
	v := fixedPolicy(t, 10*minute).RewardVersion
	v.PeriodKind = PeriodWeek
	p, err := newPolicy(v, store.RewardCampaign{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	week := periodForPolicy(cal, p, now, time.Time{})
	if week.Key != "w:2026-11-02" {
		t.Fatalf("week key %s", week.Key)
	}

	// A pending row still lives in the host's old per-host cycle, which
	// overlaps the new week (runs to Thu 5 Nov).
	legacy, err := ParsePeriodKey(cal, "c:2026-10-29:2026-11-05")
	if err != nil {
		t.Fatal(err)
	}

	ts := newTargetSet(now)
	ts.add(1, week, true)    // from the active policy
	ts.add(1, legacy, false) // reconstructed from the pending row
	if len(ts.m) != 2 {
		t.Fatalf("want 2 targets, got %d", len(ts.m))
	}
	if tgt := ts.m["1|"+week.Key]; !tgt.current {
		t.Fatal("the active policy's period must mint")
	}
	if tgt := ts.m["1|"+legacy.Key]; tgt.current {
		t.Fatal("a pending-row-only period must not mint")
	}
	// The snapshot span covers the earliest target so old rows are judged
	// on full numbers.
	if !ts.spanStart.Equal(legacy.Start) {
		t.Fatalf("spanStart %v, want %v", ts.spanStart, legacy.Start)
	}

	// Current wins whatever the add order: a pending row in the CURRENT
	// period (the normal case) must never downgrade it …
	ts2 := newTargetSet(now)
	ts2.add(1, week, false)
	ts2.add(1, week, true)
	if !ts2.m["1|"+week.Key].current {
		t.Fatal("re-adding as current must upgrade")
	}
	// … and the reverse order keeps it current too.
	ts3 := newTargetSet(now)
	ts3.add(1, week, true)
	ts3.add(1, week, false)
	if !ts3.m["1|"+week.Key].current {
		t.Fatal("a later pending add must not downgrade")
	}
}
