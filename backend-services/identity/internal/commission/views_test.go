package commission

import (
	"testing"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// exampleBands is the campaign in the product brief, as test data only —
// the app never hardcodes these numbers; it reads program.tiers.
func exampleBands() []store.CommissionTier {
	return []store.CommissionTier{
		{MinDiamonds: 0, MaxDiamonds: 1_999_999, RateBps: 400},
		{MinDiamonds: 2_000_000, MaxDiamonds: 9_999_999, RateBps: 800},
		{MinDiamonds: 10_000_000, MaxDiamonds: 49_999_999, RateBps: 1200},
		{MinDiamonds: 50_000_000, MaxDiamonds: 149_999_999, RateBps: 1600},
		{MinDiamonds: 150_000_000, MaxDiamonds: 0, RateBps: 2000},
	}
}

func barFill(diamonds, start, next int64) float64 {
	if next <= 0 {
		return 1
	}
	span := next - start
	if span < 1 {
		span = 1
	}
	f := float64(diamonds-start) / float64(span)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

func TestHostFromTotalEightPercentBand(t *testing.T) {
	const diamonds int64 = 2_400_000
	h := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: diamonds}, exampleBands(), payPlan{})
	if h.Level != 2 || h.RateBps != 800 {
		t.Fatalf("2.4M host level=%d rate=%d want level 2 at 8%%", h.Level, h.RateBps)
	}
	if h.CurrentMin != 2_000_000 || h.NextTierMin != 10_000_000 {
		t.Fatalf("band floors current=%d next=%d", h.CurrentMin, h.NextTierMin)
	}
	if h.Remaining != 10_000_000-diamonds {
		t.Fatalf("remaining %d want %d", h.Remaining, 10_000_000-diamonds)
	}
	fill := barFill(h.Diamonds, h.CurrentMin, h.NextTierMin)
	if fill <= 0 || fill >= 1 {
		t.Fatalf("progress %v want (0,1)", fill)
	}
}

func TestHostFromTotalTopBandRemainingZero(t *testing.T) {
	h := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: 150_000_000}, exampleBands(), payPlan{})
	if h.Level != 5 || h.RateBps != 2000 {
		t.Fatalf("top host level=%d rate=%d", h.Level, h.RateBps)
	}
	if h.Remaining != 0 || h.NextTierMin != 0 {
		t.Fatalf("top remaining=%d next=%d want 0", h.Remaining, h.NextTierMin)
	}
	if barFill(h.Diamonds, h.CurrentMin, h.NextTierMin) != 1 {
		t.Fatal("top progress bar must be full")
	}
}

func TestHostFromTotalBelowFirstMin(t *testing.T) {
	tiers := []store.CommissionTier{
		{MinDiamonds: 1_000_000, MaxDiamonds: 1_999_999, RateBps: 400},
		{MinDiamonds: 2_000_000, MaxDiamonds: 0, RateBps: 800},
	}
	h := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: 0}, tiers, payPlan{})
	if h.Level != 0 {
		t.Fatalf("below first min: level %d — levelOf meaning must not change", h.Level)
	}
	if h.Remaining != 1_000_000 || h.NextTierMin != 1_000_000 {
		t.Fatalf("below first min remaining=%d next=%d want first floor", h.Remaining, h.NextTierMin)
	}
	if h.RateBps != 0 {
		t.Fatalf("below first min must pay nothing, rate %d", h.RateBps)
	}
}

func TestTeamStandingUsesTeamTotalNotPerHost(t *testing.T) {
	tiers := exampleBands()
	view := ProgramView{
		BaseDiamonds: 2_400_000 + 100_000,
		Estimate:     commissionOf(2_400_000, 800) + commissionOf(100_000, 400),
	}
	applyTeamStanding(&view, tiers, payPlan{})
	if view.CurrentLevel != 2 || view.CurrentRateBps != 800 {
		t.Fatalf("team 2.5M display level=%d rate=%d want 8%% band", view.CurrentLevel, view.CurrentRateBps)
	}
	if view.Remaining != 10_000_000-view.BaseDiamonds {
		t.Fatalf("team remaining %d", view.Remaining)
	}
	// Payment is still the per-host sum, not team-total × 8%.
	if view.Estimate == commissionOf(view.BaseDiamonds, 800) {
		t.Fatal("own total must stay the per-host sum, not team total × display rate")
	}
}

func TestAssembleHostsPageTeamTotalIsVisibleRangeSum(t *testing.T) {
	tiers := exampleBands()
	period := []store.CommissionHostTotal{
		{HostUserID: 1, Username: "a", Diamonds: 2_400_000},
		{HostUserID: 2, Username: "b", Diamonds: 100_000},
	}
	window := []store.CommissionHostTotal{
		{HostUserID: 1, Username: "a", Diamonds: 50_000},
		{HostUserID: 2, Username: "b", Diamonds: 7_000},
	}
	page := assembleHostsPage(period, window, tiers, payPlan{}, "day", "2026-11-01", "2026-11-01")
	if page.TeamDiamonds != 57_000 {
		t.Fatalf("team_diamonds %d want 57000 (visible range sum)", page.TeamDiamonds)
	}
	if page.PeriodDiamonds != 2_500_000 {
		t.Fatalf("period_diamonds %d want full campaign total", page.PeriodDiamonds)
	}
	wantEst := commissionOf(2_400_000, 800) + commissionOf(100_000, 400)
	if page.EstimateDiamonds != wantEst {
		t.Fatalf("estimate %d want %d (per-host campaign math)", page.EstimateDiamonds, wantEst)
	}
	if len(page.Hosts) != 2 {
		t.Fatalf("hosts %d", len(page.Hosts))
	}
	if page.Hosts[0].RangeDiamonds != 50_000 || page.Hosts[0].Diamonds != 2_400_000 {
		t.Fatalf("host 1 range=%d period=%d", page.Hosts[0].RangeDiamonds, page.Hosts[0].Diamonds)
	}
	if page.Hosts[0].Level != 2 || page.Hosts[0].Remaining != 10_000_000-2_400_000 {
		t.Fatalf("level/remaining must follow campaign period, not the day window")
	}
}

func TestHostRangeWindowUsesLiveTimeCalendar(t *testing.T) {
	cal := livetime.DefaultCalendar()           // UTC, Monday week start
	today := livetime.Day{Y: 2026, M: 11, D: 1} // Sunday
	from, to, name := hostRangeWindow(cal, today, "week", "month")
	wantFrom := livetime.Day{Y: 2026, M: 10, D: 26}
	if name != "week" || from != wantFrom || to != today {
		t.Fatalf("week window %s %v..%v want %v..%v", name, from, to, wantFrom, today)
	}
	from, to, name = hostRangeWindow(cal, today, "day", "month")
	if name != "day" || from != today || to != today {
		t.Fatalf("day window %s %v..%v", name, from, to)
	}
	mid := livetime.Day{Y: 2026, M: 11, D: 15}
	mf, mt, _ := hostRangeWindow(cal, mid, "month", "month")
	pf, pt, pname := hostRangeWindow(cal, mid, "period", "month")
	if pname != "period" || mf != pf || mt != pt {
		t.Fatalf("month chip must match period window for a monthly campaign: %v..%v vs %v..%v", mf, mt, pf, pt)
	}
	if mf != (livetime.Day{Y: 2026, M: 11, D: 1}) || mt != mid {
		t.Fatalf("month window %v..%v", mf, mt)
	}
	if got := normalizeHostBucket(""); got != "period" {
		t.Fatalf("empty bucket %q want period", got)
	}
	if got := normalizeHostBucket("all"); got != "period" {
		t.Fatalf("all bucket %q want period", got)
	}
}

func TestNextRateFollowsNextLevelFloor(t *testing.T) {
	tiers := exampleBands()
	cases := []struct {
		diamonds  int64
		level     int
		next      int64
		nextRate  int
		remaining int64
	}{
		{0, 1, 2_000_000, 800, 2_000_000},
		{1_999_999, 1, 2_000_000, 800, 1},
		{2_000_000, 2, 10_000_000, 1200, 8_000_000},
		{49_999_999, 3, 50_000_000, 1600, 1},
		{150_000_000, 5, 0, 0, 0},
	}
	for _, c := range cases {
		h := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: c.diamonds}, tiers, payPlan{})
		if h.Level != c.level || h.NextTierMin != c.next || h.NextRateBps != c.nextRate || h.Remaining != c.remaining {
			t.Fatalf("%d: level=%d next=%d nextRate=%d remaining=%d want %d/%d/%d/%d",
				c.diamonds, h.Level, h.NextTierMin, h.NextRateBps, h.Remaining, c.level, c.next, c.nextRate, c.remaining)
		}
	}
}

func TestProgramPeriodStartsOnCreationDay(t *testing.T) {
	s := &Service{time: livetime.New(livetime.Deps{})} // no settings = UTC calendar
	p := store.CommissionProgram{CreatedAt: time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)}
	month := s.currentPeriod("month", livetime.Day{Y: 2026, M: 11, D: 7})
	got := s.programPeriod(p, month)
	if got.From != (livetime.Day{Y: 2026, M: 11, D: 5}) || got.To != month.To || got.Key != month.Key {
		t.Fatalf("first period %v..%v %s want 2026-11-05..%v %s", got.From, got.To, got.Key, month.To, month.Key)
	}
	next := s.currentPeriod("month", livetime.Day{Y: 2026, M: 12, D: 3})
	if s.programPeriod(p, next).From != next.From {
		t.Fatal("later periods must start on their own first day")
	}
}

func TestBuildChecksReasonIsFirstMissing(t *testing.T) {
	ok := checkFacts{
		Running: true, MatchedRoles: 1, HasMembership: true, Downline: 3, Counted: 3,
		Received: 500, PayingHosts: 1,
	}
	if _, reason := buildChecks(ok); reason != "" {
		t.Fatalf("all matched, reason %q", reason)
	}
	cases := []struct {
		name string
		f    checkFacts
		want string
	}{
		{"role held only as a grant", checkFacts{Running: true, MatchedRoles: 1}, CheckOrgMembership},
		{"empty tree", checkFacts{Running: true, MatchedRoles: 1, HasMembership: true}, CheckDownline},
		{"counted roles exclude everyone", checkFacts{Running: true, MatchedRoles: 1, HasMembership: true, Downline: 4, CountedFilter: true}, CheckCountedRoles},
		{"nothing received", checkFacts{Running: true, MatchedRoles: 1, HasMembership: true, Downline: 2, Counted: 2}, CheckReceived},
		{"below first level", checkFacts{Running: true, MatchedRoles: 1, HasMembership: true, Downline: 2, Counted: 2, Received: 10, FirstLevelMin: 1_000_000}, CheckLevelReached},
		{"program off", checkFacts{MatchedRoles: 1, HasMembership: true, Downline: 2, Counted: 2, Received: 10, PayingHosts: 1}, CheckProgramRunning},
	}
	for _, c := range cases {
		checks, reason := buildChecks(c.f)
		if reason != c.want {
			t.Fatalf("%s: reason %q want %q", c.name, reason, c.want)
		}
		if len(checks) != 7 {
			t.Fatalf("%s: every criterion must be listed, got %d", c.name, len(checks))
		}
	}
}

func TestMatchedRoleIDsMultiRoleUser(t *testing.T) {
	const a, b, c int16 = 3, 7, 11
	got := matchedRoleIDs([]int16{c}, []int16{a, b, c})
	if len(got) != 1 || got[0] != c {
		t.Fatalf("user with A,B,C on a C program matched %v want [C]", got)
	}
	if len(matchedRoleIDs([]int16{c}, []int16{a, b})) != 0 {
		t.Fatal("no C, no match")
	}
}

func TestProgramAdmitsAnyOneOverlappingRole(t *testing.T) {
	const x, y, z int16 = 11, 22, 33
	if !programAdmits([]int16{x}, []int16{x, y, z}) {
		t.Fatal("program role_ids=[X], user roles=[X,Y,Z] must match")
	}
	if programAdmits([]int16{x}, []int16{y, z}) {
		t.Fatal("program role_ids=[X], user roles=[Y,Z] must not match")
	}
}

func TestProgramAdmitsIsIntersectionNotSetEquality(t *testing.T) {
	const x, y, z int16 = 11, 22, 33
	if !programAdmits([]int16{x, y}, []int16{y}) {
		t.Fatal("one overlapping role is enough when the program lists several")
	}
	if !programAdmits([]int16{x}, []int16{x}) {
		t.Fatal("exact one-role overlap must match")
	}
	if programAdmits([]int16{x, y}, []int16{z}) {
		t.Fatal("no overlap must not match")
	}
	if programAdmits(nil, []int16{x}) || programAdmits([]int16{x}, nil) {
		t.Fatal("empty side must not match")
	}
	if programAdmits([]int16{0}, []int16{0, x}) {
		t.Fatal("role id 0 is not a live role")
	}
}

func TestTeamRateSameForEveryHost(t *testing.T) {
	tiers := exampleBands()
	// One host at 20% band volume, one at the 4% band. Team total 2.5M is 8%.
	plan := teamPayPlan(tiers, 2_400_000+100_000, store.CommissionHolding{}, false)
	big := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: 2_400_000}, tiers, plan)
	small := hostFromTotal(store.CommissionHostTotal{HostUserID: 2, Diamonds: 100_000}, tiers, plan)
	if plan.bps != 800 {
		t.Fatalf("team 2.5M rate %d want 8%%", plan.bps)
	}
	if big.RateBps != 800 || small.RateBps != 800 {
		t.Fatalf("hosts must share the team rate, got %d and %d", big.RateBps, small.RateBps)
	}
	if big.CommissionDiamonds != commissionOf(2_400_000, 800) {
		t.Fatalf("big host commission %d", big.CommissionDiamonds)
	}
	if small.CommissionDiamonds != commissionOf(100_000, 800) {
		t.Fatalf("small host commission %d — must not stay on 4%%", small.CommissionDiamonds)
	}
	if small.CommissionDiamonds == commissionOf(100_000, 400) {
		t.Fatal("legacy per-host 4% on the small host")
	}
}

func TestLockedLevelPaysHeldRateEvenWhenTeamIsLow(t *testing.T) {
	tiers := exampleBands()
	held := store.CommissionHolding{LevelNo: 5, RateBps: 2000, QualifyingDiamonds: 150_000_000}
	plan := teamPayPlan(tiers, 100_000, held, true)
	h := hostFromTotal(store.CommissionHostTotal{HostUserID: 1, Diamonds: 100_000}, tiers, plan)
	if h.RateBps != 2000 {
		t.Fatalf("locked 20%%, got %d bps", h.RateBps)
	}
	if h.CommissionDiamonds != commissionOf(100_000, 2000) {
		t.Fatalf("commission %d", h.CommissionDiamonds)
	}
	// This period is below the held min: remaining is what they still need to keep it.
	if plan.lv.Remaining != 150_000_000-100_000 {
		t.Fatalf("maintain remaining %d", plan.lv.Remaining)
	}
}

func TestTeamStandingEstimateIsTeamTimesRate(t *testing.T) {
	tiers := exampleBands()
	plan := teamPayPlan(tiers, 2_500_000, store.CommissionHolding{}, false)
	view := ProgramView{BaseDiamonds: 2_500_000, Estimate: commissionOf(2_500_000, 800)}
	applyTeamStanding(&view, tiers, plan)
	if view.CurrentLevel != 2 || view.CurrentRateBps != 800 {
		t.Fatalf("team standing level=%d rate=%d", view.CurrentLevel, view.CurrentRateBps)
	}
	if view.Estimate != commissionOf(view.BaseDiamonds, view.CurrentRateBps) {
		t.Fatal("team-basis estimate must be team total × the one rate")
	}
}
