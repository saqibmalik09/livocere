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
		{"over the hard ceiling", RandomRewardBody{Tiers: &[]RandomRewardTier{{Bps: 13_001, Weight: 1}}}, false},
		{"over a custom ceiling", RandomRewardBody{MaxBps: ptr(5000), Tiers: &[]RandomRewardTier{{Bps: 6000, Weight: 1}}}, false},
		{"max_bps too high", RandomRewardBody{MaxBps: ptr(20_000)}, false},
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
	})
	s, err := Summarize(KindRandomReward, raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"No win (weight 80)", "Win (weight 20)", "25%", "5000 coins of winnings per sender per day"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q:\n%s", want, s)
		}
	}
}
