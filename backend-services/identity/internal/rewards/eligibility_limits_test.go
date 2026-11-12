package rewards

import (
	"strings"
	"testing"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

func limitPolicy(maxTotal, maxPerDay int, minIntervalMs int64) *Policy {
	return &Policy{RewardVersion: store.RewardVersion{MaxTotal: maxTotal, MaxPerDay: maxPerDay, MinIntervalMs: minIntervalMs}}
}

// HUD projection must refuse the same way issue() would: at a used-up
// version cap the chip is ineligible and must not tease a next payout.
func TestApplyVersionLimitsMaxTotal(t *testing.T) {
	v := limitPolicy(2, 0, 0)
	view := &CampaignView{Eligible: true, Count: 2, NextMs: 3_600_000, RemainingMs: 600_000, NextAmount: 1000, NextAsset: AssetCoins, NextDueAt: time.Now()}
	applyVersionLimits(v, view, time.Now(), 0, 0)
	if view.Eligible || view.Reason != ReasonMaxTotal {
		t.Fatalf("eligible=%v reason=%q", view.Eligible, view.Reason)
	}
	if view.NextMs != 0 || view.NextAmount != 0 || view.NextAsset != "" || !view.NextDueAt.IsZero() {
		t.Fatalf("next tease must clear at max_total: %+v", view)
	}
}

func TestApplyVersionLimitsMaxPerDayKeepsNext(t *testing.T) {
	v := limitPolicy(0, 2, 0)
	view := &CampaignView{Eligible: true, DayCount: 2, NextMs: 3_600_000, RemainingMs: 0, NextAmount: 500, NextAsset: AssetCoins, NextDueAt: time.Now()}
	applyVersionLimits(v, view, time.Now(), 0, 0)
	if view.Eligible || view.Reason != ReasonMaxPerDay {
		t.Fatalf("eligible=%v reason=%q", view.Eligible, view.Reason)
	}
	// Day cap is temporary — keep the amount so the host sees what resumes tomorrow.
	if view.NextAmount != 500 || view.NextMs != 3_600_000 || !view.NextDueAt.IsZero() {
		t.Fatalf("day cap should clear due only: %+v", view)
	}
}

func TestApplyVersionLimitsMaxPerDayVideo(t *testing.T) {
	v := &Policy{RewardVersion: store.RewardVersion{MaxPerDay: 2, MaxPerDayVideo: 1}}
	view := &CampaignView{Eligible: true, DayCount: 1, NextMs: 3_600_000, NextAmount: 500, NextAsset: AssetCoins, NextDueAt: time.Now()}
	applyVersionLimits(v, view, time.Now(), ModeVideo, 1)
	if view.Eligible || view.Reason != ReasonMaxPerDayVideo {
		t.Fatalf("eligible=%v reason=%q", view.Eligible, view.Reason)
	}
	// Audio still open under the same total day count.
	view2 := &CampaignView{Eligible: true, DayCount: 1, NextAmount: 500}
	applyVersionLimits(v, view2, time.Now(), ModeAudio, 0)
	if !view2.Eligible {
		t.Fatalf("audio must still be eligible: %+v", view2)
	}
}

func TestSimulateMaxPerDayVideo(t *testing.T) {
	v := store.RewardVersion{
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
		PeriodKind: PeriodDay, RewardMode: RewardRepeating, RepeatIntervalMs: 60 * 60 * 1000,
		RepeatAsset: AssetCoins, RepeatAmount: 100, MaxPerDay: 2, MaxPerDayVideo: 1, Delivery: DeliveryDirect,
	}
	// Pure video, nothing paid yet: first hour pays, second hits the video day cap.
	out, err := Simulate(v, SimInput{Role: RoleHost, VideoMs: 2 * 60 * 60 * 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Amounts) != 2 {
		t.Fatalf("want 2 thresholds, got %+v", out)
	}
	if out.Amounts[0].Blocked != "" || out.Amounts[0].Amount != 100 {
		t.Fatalf("first video hour should pay: %+v", out.Amounts[0])
	}
	if out.Amounts[1].Blocked != ReasonMaxPerDayVideo {
		t.Fatalf("second video hour should hit video day cap: %+v", out.Amounts[1])
	}
	// One video already paid today: audio session still pays under the total day cap.
	out2, err := Simulate(v, SimInput{Role: RoleHost, AudioMs: 60 * 60 * 1000, HoursPaidToday: 1, VideoPaidToday: 1, AudioPaidToday: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.Amounts) != 1 || out2.Amounts[0].Blocked != "" {
		t.Fatalf("audio must still pay: %+v", out2)
	}
}

func TestApplyVersionLimitsMinInterval(t *testing.T) {
	v := limitPolicy(0, 0, 60_000)
	last := time.Now().Add(-10 * time.Second)
	view := &CampaignView{Eligible: true, LastRewardAt: &last, NextAmount: 100}
	applyVersionLimits(v, view, time.Now(), 0, 0)
	if view.Eligible || view.Reason != ReasonMinInterval {
		t.Fatalf("eligible=%v reason=%q", view.Eligible, view.Reason)
	}
}

func TestApplyVersionLimitsNoopWhenAlreadyIneligible(t *testing.T) {
	v := limitPolicy(1, 0, 0)
	view := &CampaignView{Eligible: false, Reason: ReasonUserRole, Count: 5, NextAmount: 100}
	applyVersionLimits(v, view, time.Now(), 0, 0)
	if view.Reason != ReasonUserRole || view.NextAmount != 100 {
		t.Fatalf("must not overwrite a prior fail: %+v", view)
	}
}

func TestClampCampaignCap(t *testing.T) {
	cs := CampaignStatus{Eligible: true, MaxTotal: 3, Count: 3, NextMs: 1, RemainingMs: 1, NextAmount: 50, NextAsset: AssetCoins}
	due := time.Now()
	cs.NextDueAt = &due
	clampCampaignCap(&cs)
	if cs.Eligible || cs.Reason != ReasonMaxTotal || cs.NextMs != 0 || cs.NextAmount != 0 || cs.NextDueAt != nil {
		t.Fatalf("%+v", cs)
	}
	// Below the cap: untouched.
	ok := CampaignStatus{Eligible: true, MaxTotal: 3, Count: 2, NextAmount: 50}
	clampCampaignCap(&ok)
	if !ok.Eligible || ok.NextAmount != 50 {
		t.Fatalf("%+v", ok)
	}
}

// Stale-snapshot belt for the daily cap: same business day clamps (keeping
// the "resumes tomorrow" amount), a rolled-over day never blocks fresh earning.
func TestClampDayCap(t *testing.T) {
	due := time.Now()
	cs := CampaignStatus{Eligible: true, MaxPerDay: 2, DayCount: 2, NextMs: 3_600_000, RemainingMs: 60_000, NextAmount: 500, NextAsset: AssetCoins, NextDueAt: &due}
	clampDayCap(&cs, true)
	if cs.Eligible || cs.Reason != ReasonMaxPerDay || cs.NextDueAt != nil {
		t.Fatalf("%+v", cs)
	}
	if cs.NextAmount != 500 || cs.NextMs != 3_600_000 {
		t.Fatalf("day cap must keep the resumes-tomorrow amount: %+v", cs)
	}
	// The snapshot's day already rolled: its used-up count is yesterday's.
	fresh := CampaignStatus{Eligible: true, MaxPerDay: 2, DayCount: 2, NextAmount: 500}
	clampDayCap(&fresh, false)
	if !fresh.Eligible {
		t.Fatalf("rolled day must not clamp: %+v", fresh)
	}
	// Under the cap: untouched.
	under := CampaignStatus{Eligible: true, MaxPerDay: 2, DayCount: 1, NextAmount: 500}
	clampDayCap(&under, true)
	if !under.Eligible {
		t.Fatalf("under cap must not clamp: %+v", under)
	}
}

// The same-day gate feeding clampDayCap must follow the BUSINESS calendar
// (campaign timezone + day-start minute), never UTC or server-local wall
// clock. On a UTC+5 calendar whose day starts at 04:00, a snapshot computed
// at 03:30 local still belongs to yesterday's business day: one real hour
// later (04:30) is a fresh day and yesterday's used-up count must not clamp
// it — while ten minutes later (03:40, same business day) must clamp and
// drop both the "Next:" tease and the progress bar.
func TestClampDayCapBusinessCalendarBoundary(t *testing.T) {
	cal := livetime.Calendar{Loc: time.FixedZone("PKT", 5*3600), DayStartMin: 4 * 60, WeekStart: time.Monday}
	computed := time.Date(2026, 10, 29, 22, 30, 0, 0, time.UTC) // 03:30 PKT Oct 30 → business day Oct 29

	mk := func() CampaignStatus {
		cs := CampaignStatus{Eligible: true, MaxPerDay: 2, DayCount: 2, VerifiedMs: 1_800_000,
			NextMs: 3_600_000, RemainingMs: 1_800_000, NextAmount: 500, NextAsset: AssetCoins, ComputedAt: computed}
		cs.Display = newCampaignDisplay(&cs)
		return cs
	}

	rolled := mk()
	fresh := computed.Add(time.Hour) // 04:30 PKT → business day Oct 30
	clampDayCap(&rolled, cal.DayOf(rolled.ComputedAt) == cal.DayOf(fresh))
	if !rolled.Eligible || rolled.Display.Progress == nil {
		t.Fatalf("fresh business day must not clamp: %+v", rolled)
	}

	same := mk()
	soon := computed.Add(10 * time.Minute) // 03:40 PKT: same business day
	clampDayCap(&same, cal.DayOf(same.ComputedAt) == cal.DayOf(soon))
	if same.Eligible || same.Reason != ReasonMaxPerDay {
		t.Fatalf("same business day must clamp: %+v", same)
	}
	if strings.Contains(same.Display.StatusLine, "Next:") || same.Display.Progress != nil {
		t.Fatalf("clamped display must not tease: %q %+v", same.Display.StatusLine, same.Display.Progress)
	}
}

// Member /me must not mix another platform role's campaign into the list.
func TestMemberFacingCampaignsDropsUserRole(t *testing.T) {
	in := []CampaignStatus{
		{CampaignID: 1, Campaign: "Star", Reason: ReasonUserRole, Conditions: []LeafState{{Type: CondUserRole, Pass: false}}},
		{CampaignID: 2, Campaign: "Host", Eligible: true, Conditions: []LeafState{{Type: CondUserRole, Pass: true}}},
		{CampaignID: 3, Campaign: "Days", Eligible: false, Reason: ReasonQualifiedDaysNotMet, Conditions: []LeafState{
			{Type: CondUserRole, Pass: true},
			{Type: CondQualifiedDays, Pass: false},
		}},
		{CampaignID: 4, Campaign: "Cohost seat", Eligible: false, Reason: ReasonRoleNotAllowed, Conditions: []LeafState{{Type: CondLiveRole, Pass: false}}},
	}
	out := MemberFacingCampaigns(in)
	if len(out) != 3 {
		t.Fatalf("got %d campaigns: %+v", len(out), out)
	}
	for _, c := range out {
		if c.CampaignID == 1 {
			t.Fatal("USER_ROLE mismatch must be omitted")
		}
	}
}
