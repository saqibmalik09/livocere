package rewards

import (
	"encoding/json"
	"testing"
	"time"

	"xani.dev/identity/internal/store"
)

// The seeded ladder (migration 00070), as the editor stores it.
const seedLadder = `[
 {"kind":"weekly","key":"l1","name":"Level 1","min_received":0,"amount":1000,"asset":"coins","max_hours_per_day":2},
 {"kind":"weekly","key":"l2","name":"Level 2","min_received":150000,"amount":3000,"asset":"coins","max_hours_per_day":2},
 {"kind":"weekly","key":"l3","name":"Level 3","min_received":300000,"amount":5000,"asset":"coins","max_hours_per_day":2},
 {"kind":"weekly","key":"l4","name":"Level 4","min_received":900000,"amount":12000,"asset":"coins","max_hours_per_day":2},
 {"kind":"weekly","key":"l5","name":"Level 5","min_received":1200000,"amount":18000,"asset":"coins","max_hours_per_day":2},
 {"kind":"new_host","key":"new_host","name":"New Signup","new_host_days":6,"amount":4000,"asset":"coins","max_hours_per_day":2}
]`

func ladderPolicy(t *testing.T, tiers string) *Policy {
	t.Helper()
	v := store.RewardVersion{
		ID: 12, CampaignID: 3, VersionNo: 1, Status: "active", EffectiveFrom: ptr(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		EligibleRoles: []int16{RoleHost, RoleCohost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
		PeriodKind: PeriodCycle, CycleWeekdays: []int16{1}, RewardMode: RewardRepeating, RepeatIntervalMs: 60 * minute,
		RepeatAsset: AssetCoins, RepeatAmount: 1000, Delivery: DeliveryDirect, ChangeBehavior: BehaviorNewPeriods,
		RateTiers: json.RawMessage(tiers), TiersWeeklyOn: true, TiersNewHostOn: true,
	}
	p, err := newPolicy(v, store.RewardCampaign{ID: 3, Name: "Weekly host reward", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const day = 24 * time.Hour

// ─── resolver: the one rule every path shares ────────────────────────────────

func TestResolveRateTierPrecedence(t *testing.T) {
	p := ladderPolicy(t, seedLadder)
	if !p.HasLadder() || len(p.RateTiers()) != 6 {
		t.Fatal("ladder not loaded")
	}
	cases := []struct {
		name     string
		received int64
		age      time.Duration
		tier     string
		ok       bool
		next     string
		remain   int64
		newHost  bool
	}{
		{"old host, no gifts → level 1", 0, 400 * day, "l1", true, "l2", 150000, false},
		// Inside the window the new-signup rate is the ONLY rate: weekly
		// levels never apply, whatever was received, and the weekly "next"
		// is not in play (nil) until the window ends.
		{"new host, no gifts → new signup only", 0, 2 * day, "new_host", true, "", 0, true},
		{"new host exactly 6 days → still new", 0, 6 * day, "new_host", true, "", 0, true},
		{"new host 6 days + 1s → weekly from here", 0, 6*day + time.Second, "l1", true, "l2", 150000, false},
		{"new host just under level 2 → new signup", 149999, 1 * day, "new_host", true, "", 0, true},
		{"new host over level 2 → still new signup (exclusive)", 150000, 1 * day, "new_host", true, "", 0, true},
		{"boundary exactly level 3", 300000, 400 * day, "l3", true, "l4", 600000, false},
		{"between 4 and 5", 1000000, 400 * day, "l4", true, "l5", 200000, false},
		{"top level", 5000000, 400 * day, "l5", true, "", 0, false},
		{"unknown account age → never new host", 0, -1, "l1", true, "l2", 150000, false},
	}
	for _, c := range cases {
		r := p.resolveRateTier(c.received, c.age)
		if r.OK != c.ok || r.Tier.Key != c.tier || r.NewHost != c.newHost {
			t.Fatalf("%s: got %+v", c.name, r)
		}
		if c.next == "" {
			if r.Next != nil {
				t.Fatalf("%s: expected no next tier, got %+v", c.name, *r.Next)
			}
		} else if r.Next == nil || r.Next.Key != c.next || r.Remaining != c.remain {
			t.Fatalf("%s: next %+v remaining %d", c.name, r.Next, r.Remaining)
		}
	}
}

func TestResolveRateTierWithoutZeroLevel(t *testing.T) {
	// No level at 0 coins: an old host with few gifts has nothing unlocked
	// (RATE_NOT_UNLOCKED), a new host still gets the starter rate.
	p := ladderPolicy(t, `[
	 {"kind":"weekly","name":"Silver","min_received":1000,"amount":500,"asset":"coins","max_hours_per_day":1},
	 {"kind":"new_host","new_host_days":3,"amount":200,"asset":"coins","max_hours_per_day":2}]`)
	r := p.resolveRateTier(0, 30*day)
	if r.OK {
		t.Fatalf("expected nothing unlocked, got %+v", r)
	}
	if r.Next == nil || r.Remaining != 1000 {
		t.Fatalf("next must still be reported: %+v", r)
	}
	if r = p.resolveRateTier(0, 1*day); !r.OK || !r.NewHost || r.Tier.Amount != 200 {
		t.Fatalf("new host: %+v", r)
	}
	// Exclusive window: even with the weekly threshold reached, a host
	// inside the window is paid the new-signup rate only.
	if r = p.resolveRateTier(1000, 1*day); !r.OK || !r.NewHost || r.Tier.Amount != 200 {
		t.Fatalf("new signup is exclusive inside the window: %+v", r)
	}
}

// ─── group switches: weekly / new signup on-off, flippable while active ──────

func TestLadderToggles(t *testing.T) {
	p := ladderPolicy(t, seedLadder)

	// New-signup off: a young host goes by the weekly ladder from day one.
	p.TiersNewHostOn = false
	if r := p.resolveRateTier(150000, 1*day); !r.OK || r.NewHost || r.Tier.Key != "l2" {
		t.Fatalf("new-signup off → weekly from day one: %+v", r)
	}
	if r := p.resolveRateTier(0, 1*day); !r.OK || r.Tier.Key != "l1" {
		t.Fatalf("new-signup off, no gifts → level 1: %+v", r)
	}

	// Weekly off: hours outside the window are blocked with LADDER_OFF
	// (Off=true distinguishes it from RATE_NOT_UNLOCKED); the new-signup
	// rate still pays inside the window when its own switch is on.
	p.TiersNewHostOn, p.TiersWeeklyOn = true, false
	if r := p.resolveRateTier(500000, 400*day); r.OK || !r.Off {
		t.Fatalf("weekly off → blocked: %+v", r)
	}
	if r := p.resolveRateTier(0, 2*day); !r.OK || !r.NewHost {
		t.Fatalf("weekly off, inside window → new signup still pays: %+v", r)
	}

	// Both off: nothing pays anywhere; the hour waits for a switch.
	p.TiersNewHostOn = false
	if r := p.resolveRateTier(500000, 2*day); r.OK || !r.Off {
		t.Fatalf("both off → blocked: %+v", r)
	}

	// The auditor replays with the switches recorded at pay time.
	if r := p.resolveRateTierState(150000, 400*day, true, true); !r.OK || r.Tier.Key != "l2" {
		t.Fatalf("replay with recorded state: %+v", r)
	}
}

func TestTierAmountCohostFallback(t *testing.T) {
	host := RateTier{Amount: 1000}
	if tierAmount(host, RoleCohost) != 1000 || tierAmount(host, RoleHost) != 1000 {
		t.Fatal("co-host falls back to the host amount")
	}
	co := RateTier{Amount: 1000, AmountCohost: ptr(int64(400))}
	if tierAmount(co, RoleCohost) != 400 || tierAmount(co, RoleHost) != 1000 {
		t.Fatal("explicit co-host amount")
	}
}

func TestEmptyLadderIsPlainRepeating(t *testing.T) {
	p := ladderPolicy(t, `[]`)
	if p.HasLadder() || len(p.RateTiers()) != 0 {
		t.Fatal("empty ladder must not change a repeating reward")
	}
	if p.dirtyMask()&DirtyGiftsReceived != 0 {
		t.Fatal("no ladder → gifts do not wake the host")
	}
	if asset, amount, _ := p.Amount(60*minute, RoleHost); asset != AssetCoins || amount != 1000 {
		t.Fatalf("plain amount: %s %d", asset, amount)
	}
	if ladderPolicy(t, seedLadder).dirtyMask()&DirtyGiftsReceived == 0 {
		t.Fatal("ladder → a received gift re-evaluates the host")
	}
}

// ─── validation (the editor's contract) ──────────────────────────────────────

func TestValidateRateTiers(t *testing.T) {
	s := &Service{settings: fakeSettings{}}
	base := func(tiers string) store.RewardVersion {
		return store.RewardVersion{
			EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
			PeriodKind: PeriodCycle, CycleWeekdays: []int16{1}, RewardMode: RewardRepeating, RepeatIntervalMs: 60 * minute,
			Delivery: DeliveryDirect, RateTiers: json.RawMessage(tiers),
		}
	}
	v := base(seedLadder)
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	// Base rate / asset filled from the first level so the schema's
	// repeat_amount > 0 check holds and the editor may leave them blank.
	if v.RepeatAsset != AssetCoins || v.RepeatAmount != 1000 {
		t.Fatalf("base rate: %s %d", v.RepeatAsset, v.RepeatAmount)
	}
	tiers, err := parseRateTiers(v.RateTiers)
	if err != nil || len(tiers) != 6 || tiers[5].Kind != TierNewHost {
		t.Fatalf("stored ladder: %v %+v", err, tiers)
	}

	// Unordered input is stored sorted; blank keys and names are filled.
	v = base(`[{"kind":"weekly","min_received":500,"amount":2,"asset":"coins"},{"kind":"weekly","min_received":0,"amount":1,"asset":"coins"}]`)
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	tiers, _ = parseRateTiers(v.RateTiers)
	if tiers[0].MinReceived != 0 || tiers[0].Key != "w0" || tiers[0].Name != "Level 2" || tiers[1].Key != "w500" {
		t.Fatalf("defaults: %+v", tiers)
	}

	bad := map[string]string{
		"duplicate threshold": `[{"kind":"weekly","min_received":0,"amount":1,"asset":"coins"},{"kind":"weekly","min_received":0,"amount":2,"asset":"coins"}]`,
		"two new-host levels": `[{"kind":"weekly","min_received":0,"amount":1,"asset":"coins"},{"kind":"new_host","new_host_days":3,"amount":2,"asset":"coins"},{"kind":"new_host","new_host_days":4,"amount":2,"asset":"coins"}]`,
		"zero amount":         `[{"kind":"weekly","min_received":0,"amount":0,"asset":"coins"}]`,
		"unknown asset":       `[{"kind":"weekly","min_received":0,"amount":1,"asset":"gold"}]`,
		"unknown kind":        `[{"kind":"monthly","min_received":0,"amount":1,"asset":"coins"}]`,
		"cap over 24":         `[{"kind":"weekly","min_received":0,"amount":1,"asset":"coins","max_hours_per_day":25}]`,
		"days out of range":   `[{"kind":"weekly","min_received":0,"amount":1,"asset":"coins"},{"kind":"new_host","new_host_days":0,"amount":2,"asset":"coins"}]`,
		"not a list":          `{"kind":"weekly"}`,
	}
	for name, tiers := range bad {
		v := base(tiers)
		if err := s.Validate(&v); err == nil {
			t.Fatalf("%s: expected a validation error", name)
		}
	}
	// A new-host-only ladder is allowed: it pays inside the new-signup
	// window and resolves no tier afterwards (RATE_NOT_UNLOCKED) — the shape
	// of a campaign aimed only at brand-new hosts.
	nh := base(`[{"kind":"new_host","new_host_days":3,"amount":2,"asset":"coins"}]`)
	nh.TiersWeeklyOn, nh.TiersNewHostOn = true, true
	if err := s.Validate(&nh); err != nil {
		t.Fatalf("new host alone: %v", err)
	}
	tiers, _ = parseRateTiers(nh.RateTiers)
	if len(tiers) != 1 || tiers[0].Kind != TierNewHost || tiers[0].NewHostDays != 3 {
		t.Fatalf("new host alone stored %+v", tiers)
	}
	p, err := newPolicy(nh, store.RewardCampaign{Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if tr := p.resolveRateTier(0, 2*24*time.Hour); !tr.OK || !tr.NewHost || tr.Tier.Amount != 2 {
		t.Fatalf("inside window: %+v", tr)
	}
	if tr := p.resolveRateTier(1_000_000, 10*24*time.Hour); tr.OK || tr.Off || tr.Next != nil {
		t.Fatalf("after window nothing unlocks: %+v", tr)
	}

	// A ladder needs a calendar period (the week it measures gifts in).
	v = base(seedLadder)
	v.PeriodKind, v.CycleWeekdays = PeriodLifetime, nil
	if err := s.Validate(&v); err == nil {
		t.Fatal("lifetime period with a ladder must be refused")
	}
	// Fixed levels without a ladder are stored with "[]" exactly as before.
	f := base(`[]`)
	f.RewardMode, f.RepeatIntervalMs = RewardFixedLevels, 0
	f.Levels = []store.RewardLevel{{ThresholdMs: 10 * minute, Asset: AssetCoins, Amount: 1}}
	if err := s.Validate(&f); err != nil || string(f.RateTiers) != "[]" || f.Levels[0].Amount != 1 {
		t.Fatalf("fixed levels: %v %s", err, f.RateTiers)
	}
}

// A fixed level priced by the gift ladder: one milestone payout per period
// at the level the host holds. Hour caps and multi-level ladders are refused.
func TestValidateMilestoneLadder(t *testing.T) {
	s := &Service{settings: fakeSettings{}}
	const milestone = `[
	 {"kind":"weekly","key":"l1","name":"Level 1","min_received":250000,"amount":70000,"asset":"coins"},
	 {"kind":"weekly","key":"l2","name":"Level 2","min_received":600000,"amount":150000,"asset":"coins"}]`
	base := func(tiers string) store.RewardVersion {
		return store.RewardVersion{
			EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
			PeriodKind: PeriodCycle, CyclePerHost: true, CycleEveryDays: 7, RewardMode: RewardFixedLevels,
			Delivery: DeliveryDirect, RateTiers: json.RawMessage(tiers), TiersWeeklyOn: true, TiersNewHostOn: true,
			Levels: []store.RewardLevel{{ThresholdMs: 180 * minute, Asset: AssetCoins}},
		}
	}
	v := base(milestone)
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	tiers, err := parseRateTiers(v.RateTiers)
	if err != nil || len(tiers) != 2 {
		t.Fatalf("milestone ladder must be kept on fixed levels: %v %s", err, v.RateTiers)
	}
	// The level keeps the first tier's price so every reader of levels[] stays valid.
	if v.Levels[0].Amount != 70000 || v.Levels[0].Asset != AssetCoins || v.RepeatIntervalMs != 0 {
		t.Fatalf("level placeholder: %+v", v.Levels[0])
	}
	p, err := newPolicy(v, store.RewardCampaign{ID: 9})
	if err != nil || !p.HasLadder() || p.dirtyMask()&DirtyGiftsReceived == 0 {
		t.Fatalf("policy must load the ladder and wake on gifts: %v", err)
	}
	if tr := p.resolveRateTier(700000, 400*day); !tr.OK || tr.Tier.Key != "l2" || tierAmount(tr.Tier, RoleHost) != 150000 {
		t.Fatalf("tier at issue: %+v", tr)
	}
	if tr := p.resolveRateTier(1000, 400*day); tr.OK {
		t.Fatal("below the first level nothing is unlocked")
	}

	bad := map[string]func(*store.RewardVersion){
		"two levels":        func(v *store.RewardVersion) { v.Levels = append(v.Levels, store.RewardLevel{ThresholdMs: 240 * minute, Asset: AssetCoins}) },
		"hour cap":          func(v *store.RewardVersion) { v.RateTiers = json.RawMessage(seedLadder) },
		"lifetime period":   func(v *store.RewardVersion) { v.PeriodKind, v.CyclePerHost, v.CycleEveryDays = PeriodLifetime, false, 0 },
		"session period":    func(v *store.RewardVersion) { v.PeriodKind, v.TimeRequirement, v.CyclePerHost, v.CycleEveryDays = PeriodSession, TimeSingleSession, false, 0 },
	}
	for name, mut := range bad {
		v := base(milestone)
		mut(&v)
		if err := s.Validate(&v); err == nil {
			t.Fatalf("%s: expected a validation error", name)
		}
	}
}

// ─── gift wake-up split ──────────────────────────────────────────────────────

func TestDirtyBitsMatchStore(t *testing.T) {
	if store.RewardDirtyGiftsReceived != DirtyGiftsReceived || store.RewardDirtyGiftsSent != DirtyGiftsSent || store.RewardDirtyFace != DirtyFace || store.RewardDirtyPurchase != DirtyPurchase {
		t.Fatal("store mirrors of the dirty bits drifted")
	}
	// A gift to a host with a ladder wakes the host only.
	parts := store.RewardDirtyParties(7, 9, DirtyGiftsReceived)
	if len(parts) != 1 || parts[7] != DirtyGiftsReceived {
		t.Fatalf("receiver only: %+v", parts)
	}
	parts = store.RewardDirtyParties(7, 9, DirtyGiftsReceived|DirtyGiftsSent|DirtyRole)
	if parts[7] != DirtyGiftsReceived || parts[9] != DirtyGiftsSent || len(parts) != 2 {
		t.Fatalf("split: %+v", parts)
	}
	if len(store.RewardDirtyParties(7, 9, DirtyRole|DirtyTime)) != 0 {
		t.Fatal("non-gift bits never come from a gift")
	}
	// Self-gift edge: both shares land on the same user.
	if parts = store.RewardDirtyParties(5, 5, DirtyGiftsReceived|DirtyGiftsSent); parts[5] != DirtyGiftsReceived|DirtyGiftsSent {
		t.Fatalf("self: %+v", parts)
	}
}

// ─── per-host cycle: each host's own week ────────────────────────────────────

func TestPerHostCycle(t *testing.T) {
	cal := karachi(t)
	p := ladderPolicy(t, seedLadder)
	p.CyclePerHost = true
	at20 := at(cal, 2026, time.October, 20, 12, 0) // Tuesday 20 Oct 2026

	// Signed up Wednesday 30 Sep 2026; the 6-day new-signup window ends so
	// the weekly count anchors Tuesday 6 Oct: weeks restart every Tuesday.
	created := at(cal, 2026, time.September, 30, 12, 0)
	if k := periodForPolicy(cal, p, at20, created).Key; k != "c:2026-10-20:2026-10-27" {
		t.Fatalf("tuesday host week: %s", k)
	}
	// A host signed up on a Sunday (minus the 6-day offset: anchor Saturday
	// 10 Oct) runs Saturday→Saturday — each host has their own week.
	created2 := at(cal, 2026, time.October, 4, 12, 0) // Sunday → anchor Sat 10 Oct
	if k := periodForPolicy(cal, p, at20, created2).Key; k != "c:2026-10-17:2026-10-24" {
		t.Fatalf("saturday host week: %s", k)
	}
	// Unknown signup degrades to the Monday epoch (2024-01-01 is a Monday).
	if k := periodForPolicy(cal, p, at20, time.Time{}).Key; k != "c:2026-10-19:2026-10-26" {
		t.Fatalf("epoch fallback: %s", k)
	}
	// Without a new-host tier the anchor is the signup day itself.
	noNH := ladderPolicy(t, `[{"kind":"weekly","key":"l1","name":"L1","min_received":0,"amount":1000,"asset":"coins","max_hours_per_day":0}]`)
	noNH.CyclePerHost = true
	if k := periodForPolicy(cal, noNH, at20, created).Key; k != "c:2026-10-14:2026-10-21" {
		t.Fatalf("anchor without new-host tier: %s", k)
	}
	// The stored key rebuilds its bounds with no version and no user.
	per, err := ParsePeriodKey(cal, "c:2026-10-20:2026-10-27")
	if err != nil || per.Start != cal.Start(per.Day) {
		t.Fatalf("key rebuild: %v %+v", err, per)
	}
}

func TestPerHostCycleValidate(t *testing.T) {
	s := &Service{settings: fakeSettings{}}
	v := store.RewardVersion{
		EligibleRoles: []int16{RoleHost}, ModeRule: ModeRuleCombined, TimeRequirement: TimeAccumulated,
		PeriodKind: PeriodCycle, CyclePerHost: true, CycleWeekdays: []int16{1}, RewardMode: RewardRepeating,
		RepeatIntervalMs: 60 * minute, RepeatAsset: AssetCoins, RepeatAmount: 1000, Delivery: DeliveryDirect,
		RateTiers: json.RawMessage(seedLadder),
	}
	if err := s.Validate(&v); err != nil {
		t.Fatal(err)
	}
	if len(v.CycleWeekdays) != 0 || v.CycleAnchor != nil {
		t.Fatalf("per-host cycle must clear the global schedule: %+v", v.CycleWeekdays)
	}
	v.CycleEveryDays = 1
	if err := s.Validate(&v); err == nil {
		t.Fatal("every-1-day per-host cycle must be refused")
	}
	v.CycleEveryDays = 0
	v.PeriodKind = PeriodDay
	if err := s.Validate(&v); err != nil || v.CyclePerHost {
		t.Fatalf("non-cycle period must drop cycle_per_host: %v", err)
	}
}

// ─── snapshot / push dedupe / history bound ──────────────────────────────────

func TestProgressHashIgnoresClock(t *testing.T) {
	a := CampaignStatus{CampaignID: 1, Eligible: true, NextMs: 60 * minute, NextAmount: 1000, ComputedAt: time.Unix(1, 0), Revision: 1,
		Ladder: &LadderStatus{TierKey: "l1", Rate: 1000, ReceivedDiamonds: 10, HoursPaidToday: 1}}
	b := a
	b.ComputedAt, b.Revision, b.RemainingMs, b.VerifiedMs = time.Unix(999, 0), 2, 123, 456
	if progressHash(a) != progressHash(b) {
		t.Fatal("time passing alone must not push")
	}
	c := a
	c.Ladder = &LadderStatus{TierKey: "l2", Rate: 3000, ReceivedDiamonds: 150000, HoursPaidToday: 1}
	if progressHash(a) == progressHash(c) {
		t.Fatal("a level change must push")
	}
	d := a
	d.Ladder = &LadderStatus{TierKey: "l1", Rate: 1000, ReceivedDiamonds: 10, HoursPaidToday: 2}
	if progressHash(a) == progressHash(d) {
		t.Fatal("a paid hour must push")
	}
}

func TestLadderStatusShape(t *testing.T) {
	p := ladderPolicy(t, seedLadder)
	tr := p.resolveRateTier(200000, 400*day)
	view := CampaignView{Campaign: store.RewardCampaign{ID: 3, Name: "W"}, Version: p, Ladder: &tr, Received: 200000,
		AccountAge: 400 * day, DayCount: 1, DayAmount: 3000, NextAmount: 3000, NextAsset: AssetCoins}
	ls := ladderStatus(view)
	if ls.TierKey != "l2" || ls.Rate != 3000 || ls.NextTierName != "Level 3" || ls.RemainingDiamonds != 100000 {
		t.Fatalf("%+v", ls)
	}
	if ls.HoursPaidToday != 1 || ls.CapHoursToday != 2 || ls.TodayTotal != 3000 || !ls.Unlocked || ls.NewHost {
		t.Fatalf("%+v", ls)
	}
	if len(ls.Tiers) != 6 || !ls.Tiers[1].Current || !ls.Tiers[0].Reached || !ls.Tiers[1].Reached || ls.Tiers[2].Reached {
		t.Fatalf("tiers: %+v", ls.Tiers)
	}
	nh := p.resolveRateTier(0, 2*day)
	view.Ladder, view.Received, view.AccountAge = &nh, 0, 2*day
	if ls = ladderStatus(view); !ls.NewHost || ls.NewHostDaysLeft != 4 {
		t.Fatalf("new host days left: %+v", ls)
	}
}

// The chip's step preview never promises more rewards than the limits still
// allow: "max 2 a day" previews two steps (2m → x  4m → x), one already paid
// previews one, a used-up day previews none. The cycle cap and the tier's
// own daily hour cap bind the same way; without caps the preview stays 3.
func TestPreviewStepsRespectLimits(t *testing.T) {
	svc := &Service{}
	at := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

	p := ladderPolicy(t, seedLadder) // every tier: max_hours_per_day 2
	p.MaxPerDay = 2
	tr := p.resolveRateTier(0, 400*day)
	view := CampaignView{Campaign: store.RewardCampaign{ID: 3, Name: "W"}, Version: p, Ladder: &tr}
	for _, c := range []struct {
		name      string
		paidToday int
		want      int
	}{{"fresh day", 0, 2}, {"one paid", 1, 1}, {"day used up", 2, 0}} {
		view.DayCount = c.paidToday
		if got := len(svc.campaignStatus(view, at).Levels); got != c.want {
			t.Fatalf("%s: previewed %d steps, want %d", c.name, got, c.want)
		}
	}
	// Every previewed step is priced at the resolved tier's rate.
	view.DayCount = 0
	for _, l := range svc.campaignStatus(view, at).Levels {
		if l.Amount != tr.Tier.Amount || l.Asset != tr.Tier.Asset {
			t.Fatalf("step priced %d %s, want tier rate", l.Amount, l.Asset)
		}
	}
	// "At most 2 per cycle" with one already paid in the period → 1 step.
	view.MaxTotal, view.Count = 2, 1
	if got := len(svc.campaignStatus(view, at).Levels); got != 1 {
		t.Fatalf("cycle cap: previewed %d steps, want 1", got)
	}
	view.MaxTotal, view.Count = 0, 0
	// No version day cap: the tier's own max 2 hours a day still binds.
	p.MaxPerDay = 0
	view.DayCount = 1
	if got := len(svc.campaignStatus(view, at).Levels); got != 1 {
		t.Fatalf("tier cap: previewed %d steps, want 1", got)
	}
	// No caps anywhere → the usual 3-step preview.
	free := ladderPolicy(t, `[{"kind":"weekly","key":"l1","name":"L1","min_received":0,"amount":1000,"asset":"coins","max_hours_per_day":0}]`)
	ftr := free.resolveRateTier(0, 400*day)
	fview := CampaignView{Campaign: store.RewardCampaign{ID: 3}, Version: free, Ladder: &ftr, DayCount: 1}
	if got := len(svc.campaignStatus(fview, at).Levels); got != 3 {
		t.Fatalf("no caps: previewed %d steps, want 3", got)
	}
}

func TestRangeForClampsToHistoryLimit(t *testing.T) {
	cal := karachi(t)
	now := at(cal, 2026, 3, 20, 12, 0)
	f, _, _ := rangeFor(cal, now, "all", "", "", 40)
	if cal.DayOf(now).AddDays(-39) != f {
		t.Fatalf("all → 40 days: %s", f)
	}
	f, _, _ = rangeFor(cal, now, "custom", "2026-01-01", "2026-03-20", 40)
	if cal.DayOf(now).AddDays(-39) != f {
		t.Fatalf("custom clamped: %s", f)
	}
	f, _, _ = rangeFor(cal, now, "week", "", "", 400)
	if f != cal.WeekOf(cal.DayOf(now)) {
		t.Fatalf("week unchanged under a wide limit: %s", f)
	}
}

// ─── evidence helpers used by notifications and the ledger audit ─────────────

func TestEvidenceHelpers(t *testing.T) {
	ev := []byte(`{"tier_name":"Level 2","rate":3000,"received_diamonds":160000,"hour_no_today":2,"account_age_days":0}`)
	if evidenceString(ev, "tier_name") != "Level 2" || evidenceInt(ev, "rate") != 3000 || evidenceInt(ev, "missing") != 0 {
		t.Fatal("evidence reads")
	}
	if !hasEvidence(ev, "account_age_days") || hasEvidence(ev, "nope") || hasEvidence(nil, "x") {
		t.Fatal("hasEvidence")
	}
	if ordinalHour(store.RewardLedgerRow{Evidence: ev}) != "2nd" {
		t.Fatal("ordinal")
	}
	if ordinalHour(store.RewardLedgerRow{LevelNo: 11}) != "11th" || ordinalHour(store.RewardLedgerRow{LevelNo: 23}) != "23rd" {
		t.Fatal("ordinal suffixes")
	}
}
