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

// renderWinMessage substitutes "{coins}" in the configured (or default) win
// message. Never includes anything beyond the amount: no tokens, no PII.
func renderWinMessage(tmpl string, coins int64) string {
	if strings.TrimSpace(tmpl) == "" {
		tmpl = DefaultRandomWinMessage
	}
	return strings.ReplaceAll(tmpl, "{coins}", strconv.FormatInt(coins, 10))
}
