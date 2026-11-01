package commission

import (
	"testing"

	"xani.dev/identity/internal/store"
)

func TestRateForAndLevelOf(t *testing.T) {
	tiers := []store.CommissionTier{
		{MinDiamonds: 0, MaxDiamonds: 100, RateBps: 1000},
		{MinDiamonds: 101, MaxDiamonds: 500, RateBps: 1500},
		{MinDiamonds: 501, MaxDiamonds: 0, RateBps: 2000},
	}
	cases := []struct {
		d, wantBps, wantRemain, wantNext, wantCur int64
		wantNo                                    int
	}{
		{0, 1000, 101, 101, 0, 1},
		{100, 1000, 1, 101, 0, 1},
		{101, 1500, 400, 501, 101, 2},
		{500, 1500, 1, 501, 101, 2},
		{501, 2000, 0, 0, 501, 3},
		{9000, 2000, 0, 0, 501, 3},
	}
	for _, c := range cases {
		if bps := rateFor(tiers, c.d); bps != int(c.wantBps) {
			t.Fatalf("diamonds %d rate %d want %d", c.d, bps, c.wantBps)
		}
		lv := levelOf(tiers, c.d)
		if lv.No != c.wantNo || lv.CurrentMin != c.wantCur || lv.NextMin != c.wantNext || lv.Remaining != c.wantRemain {
			t.Fatalf("diamonds %d level %+v want no=%d cur=%d next=%d remain=%d",
				c.d, lv, c.wantNo, c.wantCur, c.wantNext, c.wantRemain)
		}
		if got := commissionOf(c.d, int(c.wantBps)); got != c.d*c.wantBps/10_000 {
			t.Fatalf("commission %d", got)
		}
	}
	if rateFor(tiers, -1) != 0 {
		t.Fatal("below every level must pay nothing")
	}
}
