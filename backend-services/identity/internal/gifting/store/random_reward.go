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
