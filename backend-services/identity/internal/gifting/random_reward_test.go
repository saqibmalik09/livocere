package gifting

import (
	"strings"
	"testing"
)

func TestDrawTierRespectsWeights(t *testing.T) {
	tiers := []RandomRewardTier{
		{Label: "no win", Bps: 0, Weight: 99},
		{Label: "win", Bps: 2000, Weight: 1},
	}
	const n = 20_000
	wins := 0
	for i := 0; i < n; i++ {
		bps, ok := DrawTier(tiers)
		if !ok {
			t.Fatal("DrawTier reported not-ok on a valid table")
		}
		if bps != 0 && bps != 2000 {
			t.Fatalf("unexpected bps %d", bps)
		}
		if bps == 2000 {
			wins++
		}
	}
	// Expected ~1% (200 of 20000); a wide band keeps this stable in CI.
	if wins < 50 || wins > 600 {
		t.Fatalf("win tier drawn %d/%d times, expected roughly 1%%", wins, n)
	}
}

func TestDrawTierEmptyTable(t *testing.T) {
	if _, ok := DrawTier(nil); ok {
		t.Fatal("empty table should report not-ok")
	}
	if _, ok := DrawTier([]RandomRewardTier{{Bps: 10, Weight: 0}}); ok {
		t.Fatal("all-zero-weight table should report not-ok")
	}
}

func TestClampWinValueStaysInPlatformShareAfterGuard(t *testing.T) {
	// Gift worth 1000 value; platform kept 300 of it; guard reserves 20% of
	// the gift (200). Only 100 is free for a win, however large the draw.
	if v := clampWinValue(1000, 5000, 300, 2000); v != 100 {
		t.Fatalf("clamp to platform-minus-guard: got %d want 100", v)
	}
	// A tiny draw well under the ceiling passes through untouched.
	if v := clampWinValue(1000, 50, 300, 2000); v != 5 {
		t.Fatalf("small draw unclamped: got %d want 5", v)
	}
	// Guard larger than what the platform actually kept: never negative.
	if v := clampWinValue(1000, 5000, 100, 5000); v != 0 {
		t.Fatalf("guard exceeds platform share: got %d want 0", v)
	}
}

func TestClampDayCapLimitsRemainingWinnings(t *testing.T) {
	if v := clampDayCap(500, 0, 0); v != 500 {
		t.Fatalf("no cap passes through: got %d", v)
	}
	if v := clampDayCap(500, 400, 700); v != 300 {
		t.Fatalf("partial remainder: got %d want 300", v)
	}
	if v := clampDayCap(500, 700, 700); v != 0 {
		t.Fatalf("already used up: got %d want 0", v)
	}
}

// band is a BandInput for a sender whose window has a pool big enough not
// to be the binding constraint, so each test below exercises the one clamp
// it names. A 10_000-coin send with a 10_000-coin pool is "the platform
// kept everything", which no real split does — the funding tests set a
// realistic pool themselves.
func band(b RunningBand, sent, pool, drawn int64) BandInput {
	return BandInput{Band: b, SentCoins: sent, PoolCoins: pool, DrawnCoins: drawn}
}

func TestPlanBandDrawPaysImmediatelyWithoutAccumulation(t *testing.T) {
	d := planBandDraw(band(RunningBand{}, 1000, 1000, 300))
	if d.Release != 300 || d.Bank != 0 || d.Gifts != 0 {
		t.Fatalf("got release=%d bank=%d gifts=%d want 300/0/0", d.Release, d.Bank, d.Gifts)
	}
}

func TestPlanBandDrawCeilingCountsWhatIsAlreadyOwed(t *testing.T) {
	// Sent 1000 across the window, already paid 300 and holding 100 in the
	// bank: at a 50% ceiling only 100 more may ever be drawn. Cand is what
	// the draw added — Release is larger here because with accumulation off
	// the held 100 goes out with it.
	in := band(RunningBand{Sent: 900, Pool: 10_000, Won: 300, Bank: 100}, 100, 0, 999)
	in.MaxReturnBps = 5000
	if d := planBandDraw(in); d.Cand != 100 || d.Release != 200 {
		t.Fatalf("ceiling: got cand=%d release=%d want 100/200", d.Cand, d.Release)
	}
	// Already at the ceiling pays nothing rather than going negative.
	in.Band.Won = 500
	in.Band.Bank = 0
	if d := planBandDraw(in); d.Release != 0 {
		t.Fatalf("at the ceiling: got %d want 0", d.Release)
	}
}

func TestPlanBandDrawFloorTopsUpALosingDraw(t *testing.T) {
	// Sent 1000, won nothing, may not be more than 30% down: the floor is
	// 700 and this gift drew zero, so the top-up has to produce all of it.
	in := band(RunningBand{Sent: 900, Pool: 10_000}, 100, 0, 0)
	in.MaxLossBps = 3000
	if d := planBandDraw(in); d.Release != 700 {
		t.Fatalf("floor top-up: got %d want 700", d.Release)
	}
	// A sender already above the floor is left alone.
	in.Band.Won = 800
	if d := planBandDraw(in); d.Release != 0 {
		t.Fatalf("above the floor: got %d want 0", d.Release)
	}
}

func TestPlanBandDrawFundingClampBeatsTheFloor(t *testing.T) {
	// Same 70% floor, but the platform only kept 50 coins of the sender's
	// 1000: the promise is honoured only as far as that share reaches, and
	// never into the receiver's or an upline's slice.
	in := band(RunningBand{Sent: 900, Pool: 45}, 100, 5, 0)
	in.MaxLossBps = 3000
	if d := planBandDraw(in); d.Release != 50 {
		t.Fatalf("funding clamp: got %d want 50", d.Release)
	}
	// The guard comes out of the same pool before anything is payable.
	in.GuardBps = 200 // 2% of 1000 sent = 20 coins the platform keeps
	if d := planBandDraw(in); d.Release != 30 {
		t.Fatalf("guard inside the clamp: got %d want 30", d.Release)
	}
}

func TestPlanBandDrawAccumulatesUntilThreshold(t *testing.T) {
	in := band(RunningBand{Sent: 900, Pool: 10_000, Bank: 40, Gifts: 1}, 100, 0, 30)
	in.AccumCoins = 100
	d := planBandDraw(in)
	if d.Release != 0 || d.Bank != 70 || d.Gifts != 2 {
		t.Fatalf("below threshold: got release=%d bank=%d gifts=%d want 0/70/2", d.Release, d.Bank, d.Gifts)
	}
	// Crossing it pays the whole bank at once and starts over.
	in.DrawnCoins = 60
	d = planBandDraw(in)
	if d.Release != 100 || d.Bank != 0 || d.Gifts != 0 {
		t.Fatalf("at threshold: got release=%d bank=%d gifts=%d want 100/0/0", d.Release, d.Bank, d.Gifts)
	}
}

func TestPlanBandDrawGiftCountReleasesASmallBank(t *testing.T) {
	// The coin threshold is miles away, but the gift count is what stops a
	// quiet sender's bank sitting there forever.
	in := band(RunningBand{Sent: 900, Pool: 10_000, Bank: 5, Gifts: 4}, 100, 0, 1)
	in.AccumCoins = 10_000
	in.AccumGifts = 5
	if d := planBandDraw(in); d.Release != 6 || d.Gifts != 0 {
		t.Fatalf("gift-count release: got release=%d gifts=%d want 6/0", d.Release, d.Gifts)
	}
}

func TestPlanBandDrawReleasesALeftoverBankWhenAccumulationIsTurnedOff(t *testing.T) {
	// Accumulation was on, a bank built up, an admin switched it off: the
	// next gift pays it rather than stranding coins the sender was owed.
	d := planBandDraw(band(RunningBand{Sent: 1000, Pool: 10_000, Bank: 250, Gifts: 3}, 100, 0, 10))
	if d.Release != 260 || d.Bank != 0 {
		t.Fatalf("leftover bank: got release=%d bank=%d want 260/0", d.Release, d.Bank)
	}
}

func TestPlanBandDrawDayCapStillBoundsTheWindow(t *testing.T) {
	// A 7-day window may be far from its ceiling while today's cap is used
	// up; the day cap is what has to win.
	in := band(RunningBand{Sent: 9000, Pool: 100_000, Won: 500, TodayWon: 180}, 1000, 0, 900)
	in.PerUserDayCoins = 200
	if d := planBandDraw(in); d.Release != 20 {
		t.Fatalf("day cap: got %d want 20", d.Release)
	}
}

func TestPlanBandDrawHouseFundedPaysBeyondPool(t *testing.T) {
	// Same thin pool as the funding-clamp test: without house funding the
	// 400× draw would be crushed to 50 coins. With it on, the draw pays.
	in := band(RunningBand{}, 50, 2, 20_000)
	in.HouseFunded = true
	if d := planBandDraw(in); d.Release != 20_000 {
		t.Fatalf("house funded: got %d want 20000", d.Release)
	}
	in.HouseFunded = false
	if d := planBandDraw(in); d.Release != 2 {
		t.Fatalf("not house funded: got %d want 2", d.Release)
	}
	// Max return still bounds a house-funded draw (50% of 50 sent = 25).
	in.HouseFunded = true
	in.MaxReturnBps = 5000
	if d := planBandDraw(in); d.Release != 25 {
		t.Fatalf("house funded still honors max return: got %d want 25", d.Release)
	}
}

func TestPlanBandDrawNeverNegative(t *testing.T) {
	// Pool already overdrawn relative to what has been paid: pays nothing,
	// and does not claw anything back.
	in := band(RunningBand{Sent: 1000, Pool: 10, Won: 500}, 0, 0, 100)
	in.MaxLossBps = 9000
	if d := planBandDraw(in); d.Release != 0 || d.Bank != 0 {
		t.Fatalf("overdrawn: got release=%d bank=%d want 0/0", d.Release, d.Bank)
	}
}

func TestResolveRandomRewardNoPolicyIsOff(t *testing.T) {
	rs := &ruleSet{cat: testCatalog(), rand: map[scopeKey][]rule{}}
	rr := rs.resolveRandomReward(20)
	if len(rr.Tiers) != 0 {
		t.Fatalf("no policy anywhere in the chain must leave Tiers empty, got %+v", rr.Tiers)
	}
}

func TestResolveRandomRewardFieldByField(t *testing.T) {
	rs := &ruleSet{cat: testCatalog(), rand: map[scopeKey][]rule{}}
	globalTiers := []RandomRewardTier{{Bps: 0, Weight: 9}, {Bps: 1000, Weight: 1}}
	luxuryTiers := []RandomRewardTier{{Bps: 0, Weight: 4}, {Bps: 3000, Weight: 1}}
	global := RandomRewardBody{Tiers: &globalTiers, PlatformGuardBps: ptr(3000)}
	luxury := RandomRewardBody{Tiers: &luxuryTiers}
	rs.rand[scopeKey{ScopeGlobal, 0}] = []rule{{VersionID: 1, Rand: &global}}
	rs.rand[scopeKey{ScopeCategory, 2}] = []rule{{VersionID: 2, Rand: &luxury}}

	// Ferrari (under Luxury → category 2): tiers from the nearer scope,
	// platform_guard_bps inherited from global.
	rr := rs.resolveRandomReward(20)
	if len(rr.Tiers) != 2 || rr.Tiers[1].Bps != 3000 {
		t.Fatalf("tiers should come from Luxury: %+v", rr.Tiers)
	}
	if rr.PlatformGuardBps != 3000 {
		t.Fatalf("platform_guard_bps should inherit from global: %d", rr.PlatformGuardBps)
	}
	if rr.VersionID != 2 {
		t.Fatalf("pinned version should be the most specific contributor: %d", rr.VersionID)
	}

	// Rose (category 1 only): no rule there, falls through to global.
	r2 := rs.resolveRandomReward(10)
	if len(r2.Tiers) != 2 || r2.Tiers[1].Bps != 1000 {
		t.Fatalf("rose should see the global tiers: %+v", r2.Tiers)
	}

	// Built-in defaults apply when nothing in the chain sets a field.
	if rr.MaxBps != maxRandomRewardBps {
		t.Fatalf("max_bps default: %d", rr.MaxBps)
	}
	if !rr.Notify {
		t.Fatal("notify defaults to true")
	}
}

func TestValidateRandomReward(t *testing.T) {
	cases := []struct {
		name string
		b    RandomRewardBody
		ok   bool
	}{
		{"inherit all", RandomRewardBody{}, true},
		{"simple tiers", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: 0, Weight: 9}, {Bps: 2000, Weight: 1}}}, true},
		{"empty tiers", RandomRewardBody{Tiers: &[]RandomRewardTier{}}, false},
		{"zero weight", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: 0, Weight: 0}}}, false},
		{"negative bps", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: -1, Weight: 1}}}, false},
		{"over the hard ceiling", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: maxRandomRewardBps + 1, Weight: 1}}}, false},
		{"over a custom ceiling", RandomRewardBody{MaxBps: ptr(5000), Tiers: &[]RandomRewardTier{{Bps: 6000, Weight: 1}}}, false},
		{"max_bps too high", RandomRewardBody{MaxBps: ptr(maxRandomRewardBps + 1)}, false},
		{"400x jackpot", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: 4_000_000, Weight: 1}}}, true},
		{"house funded", RandomRewardBody{HouseFunded: ptr(true)}, true},
		{"negative guard", RandomRewardBody{PlatformGuardBps: ptr(-1)}, false},
		{"guard over 100%", RandomRewardBody{PlatformGuardBps: ptr(10_001)}, false},
		{"negative day cap", RandomRewardBody{PerUserDayCoins: ptr(int64(-1))}, false},
		{"message too long", RandomRewardBody{Message: ptr(strings.Repeat("x", 281))}, false},
	}
	for _, c := range cases {
		err := ValidateRandomReward(c.b)
		if (err == nil) != c.ok {
			t.Errorf("%s: err=%v ok=%v", c.name, err, c.ok)
		}
	}
}

func TestRenderWinMessage(t *testing.T) {
	if got := renderWinMessage("", 42); got != "Lucky! You won 42 coins back on that gift." {
		t.Fatalf("default message: %q", got)
	}
	if got := renderWinMessage("You got {coins}!", 7); got != "You got 7!" {
		t.Fatalf("custom template: %q", got)
	}
}

func TestSummarizeRandomReward(t *testing.T) {
	raw := body(t, RandomRewardBody{
		Tiers:            &[]RandomRewardTier{{Label: "No win", Bps: 0, Weight: 80}, {Label: "Win", Bps: 2000, Weight: 20}},
		PlatformGuardBps: ptr(2500),
		PerUserDayCoins:  ptr(int64(5000)),
		HouseFunded:      ptr(true),
	})
	s, err := Summarize(KindRandomReward, raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"No win (weight 80)", "Win (weight 20)", "25%", "5000 coins of winnings per sender per day", "paid from the platform"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q:\n%s", want, s)
		}
	}
}
