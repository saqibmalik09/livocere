package rewards

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"xani.dev/identity/internal/store"
)

// USER_ROLE_DAYS criteria word the tenure window in plain words, both
// directions, including an account that does not hold the role at all.
func TestDisplayRoleDaysCriterion(t *testing.T) {
	early := LeafState{Type: CondRoleDays, Op: OpLte, Required: float64(8), Actual: float64(3), Pass: true, Roles: []string{"star_host"}}
	cv := criterionView(early, PeriodDay)
	if cv.Label != "Within the first 8 days of having role Star host" || cv.Yours != "3 days" || !cv.Pass {
		t.Fatalf("lte wording: %+v", cv)
	}
	held := LeafState{Type: CondRoleDays, Op: OpGte, Required: float64(5), Actual: float64(2), Pass: false, Roles: []string{"star_host", "agency"}}
	cv = criterionView(held, PeriodDay)
	if cv.Label != "Role Star host or Agency held for at least 5 days" || cv.Yours != "2 days" || cv.Pass {
		t.Fatalf("gte wording: %+v", cv)
	}
	none := LeafState{Type: CondRoleDays, Op: OpGte, Required: float64(5), Actual: nil, Pass: false, Roles: []string{"star_host"}}
	cv = criterionView(none, PeriodDay)
	if cv.Yours != "No role yet" || cv.Pass {
		t.Fatalf("no-role wording: %+v", cv)
	}
	// The leaf survives the stored-snapshot JSON round trip with its roles.
	b, err := json.Marshal(none)
	if err != nil {
		t.Fatal(err)
	}
	var back LeafState
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Roles) != 1 || back.Roles[0] != "star_host" {
		t.Fatalf("roles lost in round trip: %+v", back)
	}
}

// Hourly ladder campaign (12-level style): the display block must word the
// level standing, the paid-today counter, the distance to the next level
// and a "Next: …" status from the server's own numbers.
func TestDisplayLadderCampaign(t *testing.T) {
	tiers := `[
		{"kind":"weekly","key":"w3000","name":"Level 1","min_received":3000,"amount":1000,"asset":"diamonds","max_hours_per_day":2},
		{"kind":"weekly","key":"w10000","name":"Level 3","min_received":10000,"amount":5000,"asset":"diamonds","max_hours_per_day":2},
		{"kind":"weekly","key":"w30000","name":"Level 4","min_received":30000,"amount":8000,"asset":"diamonds","max_hours_per_day":2}
	]`
	v := store.RewardVersion{
		ID: 7, CampaignID: 1, RewardMode: RewardRepeating, RepeatIntervalMs: 3_600_000,
		RepeatAsset: AssetDiamonds, RepeatAmount: 1000, PeriodKind: PeriodCycle,
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, Delivery: DeliveryDirect,
		MaxPerDay: 2, MaxTotal: 14, RateTiers: json.RawMessage(tiers),
		TiersWeeklyOn: true, TiersNewHostOn: true,
	}
	p, err := newPolicy(v, store.RewardCampaign{ID: 1, Name: "Hourly ladder", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	tr := p.resolveRateTier(28_000, 400*24*time.Hour) // Level 3, 2000 to Level 4
	view := CampaignView{
		Campaign: p.Campaign, Version: p, Period: Period{Kind: PeriodCycle, Key: "cy:2026-10-26"},
		Verified: Verified{Ms: 4_500_000}, Consumed: 3_600_000,
		NextMs: 7_200_000, RemainingMs: 2_700_000, NextAmount: 5000, NextAsset: AssetDiamonds,
		Eligible: true, Count: 3, MaxTotal: 14, DayCount: 1, DayAmount: 5000,
		Ladder: &tr, Received: 28_000, AccountAge: 400 * 24 * time.Hour,
		Trail: []LeafState{{Type: CondUserRole, Op: OpIn, Window: WinPeriod, Required: []string{"host_or_agency"}, Actual: []string{"host_or_agency"}, Pass: true}},
	}
	cs := (&Service{}).campaignStatus(view, time.Now())
	d := cs.Display
	if d == nil {
		t.Fatal("display must be rendered")
	}
	for _, want := range []string{"Level 3", "5000 diamonds per hour", "1 of 2 paid today", "2000 diamonds to Level 4"} {
		if !strings.Contains(d.LevelLine, want) {
			t.Fatalf("level_line %q missing %q", d.LevelLine, want)
		}
	}
	if !strings.Contains(d.StatusLine, "Next: 5000 diamonds") || !strings.Contains(d.StatusLine, "45m to go") {
		t.Fatalf("status_line %q", d.StatusLine)
	}
	if d.Progress == nil || d.Progress.CurrentMs != 4_500_000 || d.Progress.TargetMs != 7_200_000 {
		t.Fatalf("progress %+v", d.Progress)
	}
	if len(d.Criteria) != 1 || !d.Criteria[0].Pass ||
		d.Criteria[0].Label != "Platform role Host or agency" || d.Criteria[0].Yours != "Host or agency" {
		t.Fatalf("criteria %+v", d.Criteria)
	}
}

// Milestone campaign priced by the gift level (one payout per 7-day
// per-host cycle at 3h): the display words the held level per cycle and the
// countdown; criteria carry the policy's own wording.
func TestDisplayMilestoneCampaign(t *testing.T) {
	cs := CampaignStatus{
		Campaign: "Star host milestone", PeriodKind: PeriodCycle, Eligible: true,
		VerifiedMs: 7_500_000, NextMs: 10_800_000, RemainingMs: 3_300_000,
		NextAmount: 4000, NextAsset: AssetDiamonds, MaxTotal: 1,
		Conditions: []LeafState{
			{Type: CondUserRole, Op: OpIn, Window: WinPeriod, Required: []string{"star_host"}, Actual: []string{"star_host"}, Pass: true},
			{Type: CondFaceVerified, Op: OpEq, Window: WinPeriod, Required: true, Actual: true, Pass: true},
		},
		Ladder: &LadderStatus{Unlocked: true, Milestone: true, TierName: "Level 2", Rate: 4000, Asset: AssetDiamonds,
			ReceivedDiamonds: 12_000, NextTierName: "Level 3", NextTierMin: 20_000, RemainingDiamonds: 8_000},
	}
	d := newCampaignDisplay(&cs)
	if !strings.Contains(d.StatusLine, "Next: 4000 diamonds") || !strings.Contains(d.StatusLine, "55m to go") {
		t.Fatalf("status_line %q", d.StatusLine)
	}
	for _, want := range []string{"Level 2", "4000 diamonds this cycle", "8000 diamonds to Level 3"} {
		if !strings.Contains(d.LevelLine, want) {
			t.Fatalf("level_line %q missing %q", d.LevelLine, want)
		}
	}
	if d.Criteria[0].Label != "Platform role Star host" || d.Criteria[0].Yours != "Star host" {
		t.Fatalf("criteria %+v", d.Criteria[0])
	}
	if d.Criteria[1].Label != "Face verification approved" || d.Criteria[1].Yours != "Verified" {
		t.Fatalf("criteria %+v", d.Criteria[1])
	}
}

// Capped campaigns must never tease: the day-cap clamp regenerates the
// stored display into a "limit" line, the period-cap clamp into "all
// reached", and neither keeps a "Next:" string.
func TestDisplayCappedCampaign(t *testing.T) {
	stale := CampaignStatus{
		Campaign: "Hourly ladder", PeriodKind: PeriodCycle, Eligible: true,
		VerifiedMs: 4_000_000, NextMs: 7_200_000, RemainingMs: 3_200_000,
		NextAmount: 5000, NextAsset: AssetDiamonds, MaxPerDay: 2, DayCount: 2,
	}
	stale.Display = newCampaignDisplay(&stale)
	if !strings.Contains(stale.Display.StatusLine, "Next:") {
		t.Fatalf("precondition: %q", stale.Display.StatusLine)
	}
	clampDayCap(&stale, true)
	line := strings.ToLower(stale.Display.StatusLine)
	if !strings.Contains(line, "limit") || !strings.Contains(line, "tomorrow") {
		t.Fatalf("day-capped status_line %q must say the limit", stale.Display.StatusLine)
	}
	if strings.Contains(stale.Display.StatusLine, "Next:") {
		t.Fatalf("day-capped status_line %q must not tease", stale.Display.StatusLine)
	}
	// Same rule for the bar: the day cap keeps NextMs ("resumes tomorrow"),
	// but no bar may count toward a payout today's cap already refused.
	if stale.Display.Progress != nil {
		t.Fatalf("day-capped display must not draw a bar: %+v", stale.Display.Progress)
	}

	total := CampaignStatus{
		Campaign: "Star host milestone", PeriodKind: PeriodCycle, Eligible: true,
		NextMs: 10_800_000, RemainingMs: 1, NextAmount: 4000, NextAsset: AssetDiamonds,
		MaxTotal: 1, Count: 1,
	}
	total.Display = newCampaignDisplay(&total)
	clampCampaignCap(&total)
	if !strings.Contains(total.Display.StatusLine, "All rewards reached for this cycle") {
		t.Fatalf("period-capped status_line %q", total.Display.StatusLine)
	}
	if strings.Contains(total.Display.StatusLine, "Next:") {
		t.Fatalf("period-capped status_line %q must not tease", total.Display.StatusLine)
	}
	if total.Display.Progress != nil {
		t.Fatalf("period-capped display must not draw a bar: %+v", total.Display.Progress)
	}
}

// A brand-new host — nothing verified, nothing paid this period — must get
// a plain-words status ("Go live 1h to earn your first 1000 diamonds") and
// a 0% progress pair (current 0, target set) so the app draws the bar with
// its target instead of a blank card. Both must survive the snapshot JSON
// round-trip: current_ms is omitempty at 0, and the parser must still read
// the pair as 0 / target.
func TestDisplayFirstTimeHost(t *testing.T) {
	cs := CampaignStatus{
		Campaign: "Hourly rewards", PeriodKind: PeriodDay, Eligible: true,
		VerifiedMs: 0, NextMs: 3_600_000, RemainingMs: 3_600_000,
		NextAmount: 1000, NextAsset: AssetDiamonds,
		Conditions: []LeafState{{Type: CondUserRole, Op: OpIn, Window: WinPeriod, Required: []string{"host"}, Actual: []string{"host"}, Pass: true}},
	}
	cs.Display = newCampaignDisplay(&cs)
	if cs.Display.StatusLine != "Go live 1h to earn your first 1000 diamonds" {
		t.Fatalf("status_line %q", cs.Display.StatusLine)
	}
	if p := cs.Display.Progress; p == nil || p.CurrentMs != 0 || p.TargetMs != 3_600_000 {
		t.Fatalf("progress %+v", cs.Display.Progress)
	}
	b, err := json.Marshal(cs)
	if err != nil {
		t.Fatal(err)
	}
	var back CampaignStatus
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Display == nil || back.Display.StatusLine != cs.Display.StatusLine {
		t.Fatalf("display lost in round-trip: %+v", back.Display)
	}
	if p := back.Display.Progress; p == nil || p.CurrentMs != 0 || p.TargetMs != 3_600_000 {
		t.Fatalf("zero-current progress lost in round-trip: %+v", back.Display.Progress)
	}
	// Any verified time ends the first-time wording: the regular countdown
	// takes over.
	cs.VerifiedMs = 60_000
	if line := displayStatusLine(&cs); !strings.Contains(line, "Next: 1000 diamonds") {
		t.Fatalf("status_line after first minute %q", line)
	}
}

// The stored reward_progress snapshot is a JSON round-trip of
// CampaignStatus: the display block (and its leaf wording, whose
// required/actual become generic JSON values) must survive it.
func TestDisplaySnapshotRoundTrip(t *testing.T) {
	cs := CampaignStatus{
		Campaign: "Star host milestone", PeriodKind: PeriodCycle, Eligible: false,
		Reason: ReasonQualifiedDaysNotMet, TodayMs: 4_800_000,
		Levels:     []LevelView{{ThresholdMs: 10_800_000, Asset: AssetDiamonds, Amount: 4000}},
		Conditions: []LeafState{{Type: CondQualifiedDays, Op: OpGte, Window: WinPeriod, Required: float64(5), Actual: float64(2), Pass: false}},
	}
	cs.Display = newCampaignDisplay(&cs)
	want := cs.Display.StatusLine
	if !strings.Contains(want, "Qualifying days: 2 of 5") || !strings.Contains(want, "today 1h 20m of 3h") {
		t.Fatalf("status_line %q", want)
	}
	b, err := json.Marshal(cs)
	if err != nil {
		t.Fatal(err)
	}
	var back CampaignStatus
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.Display == nil || back.Display.StatusLine != want {
		t.Fatalf("display lost in snapshot round-trip: %+v", back.Display)
	}
	// And the wording regenerates identically from the round-tripped leaves
	// (required/actual now float64/[]any) — the clamp paths rely on this.
	if again := newCampaignDisplay(&back); again.StatusLine != want || again.Criteria[0].Label != cs.Display.Criteria[0].Label {
		t.Fatalf("regenerated wording differs: %q vs %q", again.StatusLine, want)
	}
}
