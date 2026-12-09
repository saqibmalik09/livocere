package gifting

import (
	crand "crypto/rand"
	"math/big"
	"strconv"
	"strings"
)

// DrawTier picks one tier by weight using a CSPRNG (never math/rand: this
// pays real coins). ok is false only on an empty/zero-weight table, which
// ValidateRandomReward already refuses to save — a defensive no-win, never a
// panic. bps 0 is a legitimate tier (the usual "no win this round" outcome).
func DrawTier(tiers []RandomRewardTier) (bps int, ok bool) {
	var total int64
	for _, t := range tiers {
		total += int64(t.Weight)
	}
	if total <= 0 {
		return 0, false
	}
	n, err := crand.Int(crand.Reader, big.NewInt(total))
	if err != nil {
		return 0, false
	}
	pick := n.Int64()
	var acc int64
	for _, t := range tiers {
		acc += int64(t.Weight)
		if pick < acc {
			return t.Bps, true
		}
	}
	// Unreachable while total matches the summed weights, but never panics.
	return 0, true
}

// clampWinValue bounds a drawn payout (bps of the gift's distributable
// value) to what the platform's own share can actually cover after its
// guard floor — a win never dips into the receiver's, an upline's or the
// guard's slice. Pure arithmetic, no I/O; never negative.
func clampWinValue(planValue, drawnBps, platformValue, guardBps int64) int64 {
	drawnValue := planValue * drawnBps / 10_000
	guardValue := planValue * guardBps / 10_000
	if available := platformValue - guardValue; drawnValue > available {
		drawnValue = available
	}
	if drawnValue < 0 {
		drawnValue = 0
	}
	return drawnValue
}

// clampDayCap bounds a candidate win by what is left of a sender's per-day
// winnings cap. capCoins <= 0 means no cap (the candidate passes through
// unchanged) — the common case, since most scopes never set one.
func clampDayCap(cand, alreadyWon, capCoins int64) int64 {
	if capCoins <= 0 {
		return cand
	}
	remain := capCoins - alreadyWon
	if remain < 0 {
		remain = 0
	}
	if cand > remain {
		cand = remain
	}
	return cand
}

// RunningBand is one sender's position over the policy window before the
// gift being sent: everything the band needs that is not in the gift itself.
// Coins throughout, because the band is a ratio of coins sent to coins won
// and mixing in the value scale would make it drift with the conversion.
type RunningBand struct {
	Sent int64 // coins sent on gifts this policy covers
	Pool int64 // the platform's share of those gifts: all a win can be paid from
	Won  int64 // coins already paid back
	Bank int64 // won but held back, waiting for the accumulation threshold
	// TodayWon is Won narrowed to the current business day, for the
	// per-day cap, which stays a day cap even when the window is longer.
	TodayWon int64
	Gifts    int // gifts since the last payout
}

// BandDraw is what one gift does to a sender's running band: how much the
// draw added after every clamp, how much of the bank is paid out now, and
// the two running levels to persist. Release is what the sender actually
// sees — it is 0 on every gift that only tops the bank up.
type BandDraw struct {
	Cand    int64
	Release int64
	Bank    int64
	Gifts   int
}

// BandInput is one gift measured against the sender's window. Separate from
// ResolvedRandomReward so the arithmetic below can be read and tested
// without a policy, a catalog or a database.
type BandInput struct {
	Band       RunningBand
	SentCoins  int64 // this gift
	PoolCoins  int64 // the platform's share of this gift
	DrawnCoins int64 // what the tier drew for this gift, before any clamp

	MaxReturnBps    int
	MaxLossBps      int
	GuardBps        int
	PerUserDayCoins int64
	AccumCoins      int64
	AccumGifts      int
	// HouseFunded skips the pool funding clamp: the draw (and any loss-floor
	// top-up) is paid from the platform rather than this sender's leftover
	// share. Max return, max loss and the day cap still apply.
	HouseFunded bool
}

// planBandDraw is clampWinValue widened from one gift to a window: the same
// rule that a payout comes only out of the platform's own share, measured
// across every gift the sender made in the window instead of just this one.
// That widening is the whole point — the platform's share of a 100-coin
// gift is a handful of coins and rounds away to nothing, while its share of
// a day's sending is an amount worth paying.
//
// Order matters and is deliberate: the ceiling and the floor say what the
// sender is owed, the funding clamp says what can actually be paid, and it
// runs last so it overrides both. A floor the platform's share cannot cover
// brings the sender as close to it as the share allows and no further —
// never into the receiver's or an upline's slice.
//
// Pure arithmetic, no I/O, never negative.
func planBandDraw(in BandInput) BandDraw {
	sent := in.Band.Sent + in.SentCoins
	pool := in.Band.Pool + in.PoolCoins
	// Everything already promised this window, paid or merely banked. The
	// bank counts: it is owed to the sender, so letting a later gift draw
	// against it again would pay the same coins twice.
	owed := in.Band.Won + in.Band.Bank

	cand := in.DrawnCoins
	if in.MaxReturnBps > 0 {
		if room := sent*int64(in.MaxReturnBps)/10_000 - owed; cand > room {
			cand = room
		}
	}
	if in.MaxLossBps > 0 && in.MaxLossBps < 10_000 {
		if floor := sent * int64(10_000-in.MaxLossBps) / 10_000; owed+cand < floor {
			cand = floor - owed
		}
	}
	// The per-day cap is still a day cap: it bounds what the window may add
	// today, not what the window may hold.
	if in.PerUserDayCoins > 0 {
		cand = clampDayCap(cand, in.Band.TodayWon+in.Band.Bank, in.PerUserDayCoins)
	}
	if !in.HouseFunded {
		if avail := pool - sent*int64(in.GuardBps)/10_000 - owed; cand > avail {
			cand = avail
		}
	}
	if cand < 0 {
		cand = 0
	}

	bank := in.Band.Bank + cand
	gifts := in.Band.Gifts + 1
	// No accumulation configured pays immediately — and pays out any bank
	// left over from when it was configured, so turning the setting off
	// never strands coins a sender was already owed.
	if in.AccumCoins <= 0 && in.AccumGifts <= 0 {
		return BandDraw{Cand: cand, Release: bank}
	}
	ready := (in.AccumCoins > 0 && bank >= in.AccumCoins) || (in.AccumGifts > 0 && gifts >= in.AccumGifts)
	if !ready {
		return BandDraw{Cand: cand, Bank: bank, Gifts: gifts}
	}
	return BandDraw{Cand: cand, Release: bank}
}

// renderWinMessage substitutes "{coins}" in the configured (or default) win
// message. Never includes anything beyond the amount: no tokens, no PII.
func renderWinMessage(tmpl string, coins int64) string {
	if strings.TrimSpace(tmpl) == "" {
		tmpl = DefaultRandomWinMessage
	}
	return strings.ReplaceAll(tmpl, "{coins}", strconv.FormatInt(coins, 10))
}
