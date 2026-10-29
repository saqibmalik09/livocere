package store

import (
	"context"
	"time"
)

// RandomRewardDayCoins is how many coins a sender has already won today from
// the random-reward draw (the per-user daily cap probe). No row is zero
// winnings, not an error — most sender/day pairs never appear here.
func (s *Store) RandomRewardDayCoins(ctx context.Context, userID int64, day time.Time) (int64, error) {
	var coins int64
	err := s.pool.QueryRow(ctx,
		`SELECT coins FROM gifting.random_reward_day WHERE user_id = $1 AND day = $2`, userID, day).Scan(&coins)
	if noRows(err) {
		return 0, nil
	}
	return coins, err
}

// RandomRewardWindow is a sender's lucky-gift position over the last `days`
// business days, today included: what they sent, what the platform kept out
// of it, what they have been paid, and what is banked waiting for a payout.
// All zero for a sender with no history, which is the common case.
type RandomRewardWindow struct {
	Sent     int64
	Pool     int64
	Won      int64
	TodayWon int64
	Bank     int64
	Gifts    int
}

// bankLookbackDays is how far back the bank level is carried when a sender
// has not sent for a while. The bank is a running level on the newest row
// rather than a per-day delta, so it has to be read separately from the
// summed columns: if it were summed over the window it would vanish at the
// window roll and quietly forfeit coins the sender was already owed. Beyond
// this many idle days a pending bank is written off — it is bounded by the
// accumulation threshold, so it is small by construction.
const bankLookbackDays = 30

// RandomRewardWindow reads the running band in one round trip. Both halves
// are primary-key range scans on (user_id, day) over at most one row per
// day, so this stays cheap even at the 90-day ceiling the policy allows.
// Only called for gifts whose policy actually turns the band on.
func (s *Store) RandomRewardWindow(ctx context.Context, userID int64, day time.Time, days int) (RandomRewardWindow, error) {
	if days < 1 {
		days = 1
	}
	today := dateOf(day)
	from := today.AddDate(0, 0, -(days - 1))
	bankFrom := today.AddDate(0, 0, -bankLookbackDays)

	var w RandomRewardWindow
	err := s.pool.QueryRow(ctx, `
		WITH win AS (
		    SELECT sent_coins, pool_coins, coins, day
		      FROM gifting.random_reward_day
		     WHERE user_id = $1 AND day BETWEEN $2 AND $3
		), bank AS (
		    SELECT bank_coins, bank_gifts
		      FROM gifting.random_reward_day
		     WHERE user_id = $1 AND day BETWEEN $4 AND $3
		     ORDER BY day DESC
		     LIMIT 1
		)
		SELECT COALESCE((SELECT sum(sent_coins) FROM win), 0),
		       COALESCE((SELECT sum(pool_coins) FROM win), 0),
		       COALESCE((SELECT sum(coins)      FROM win), 0),
		       COALESCE((SELECT coins FROM win WHERE day = $3), 0),
		       COALESCE((SELECT bank_coins FROM bank), 0),
		       COALESCE((SELECT bank_gifts FROM bank), 0)`,
		userID, from, today, bankFrom).
		Scan(&w.Sent, &w.Pool, &w.Won, &w.TodayWon, &w.Bank, &w.Gifts)
	if noRows(err) {
		return RandomRewardWindow{}, nil
	}
	return w, err
}
