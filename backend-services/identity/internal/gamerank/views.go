package gamerank

import (
	"context"

	"xani.dev/identity/internal/store"
)

// LevelView is one rung as a player sees it: the threshold, what it pays
// (already priced on the server — the phone never multiplies a percentage),
// and whether they have it.
type LevelView struct {
	LevelID     int64  `json:"level_id,string"`
	Level       int    `json:"level"`
	Title       string `json:"title"`
	MinWinnings int64  `json:"min_winnings"`
	// RewardKind / RewardPercentBps are shown as a label ("5% of 1,000,000");
	// RewardAmount is the number that will actually be paid.
	RewardKind       string `json:"reward_kind"`
	RewardPercentBps int    `json:"reward_percent_bps,omitempty"`
	RewardAmount     int64  `json:"reward_amount"`
	Currency         string `json:"currency"`
	ClaimRequired    bool   `json:"claim_required"`
	Reached          bool   `json:"reached"`
	// RewardStatus is this player's grant for the rung: "" (not granted),
	// claimable, claimed, paid or expired.
	RewardStatus string `json:"reward_status,omitempty"`
}

// Overview is the player's whole ranking surface in one read: where they
// stand, the ladder, and anything waiting to be claimed. It backs both the
// profile progress bar and the leaderboard's level badge, so those two can
// never disagree.
type Overview struct {
	Standing
	Winnings int64 `json:"winnings"`
	Wins     int64 `json:"wins"`
	// RewardsTotal is the lifetime value granted; ClaimableTotal the part
	// still waiting. Claimable lists the rows a claim would settle.
	RewardsTotal   int64                  `json:"rewards_total"`
	ClaimableTotal int64                  `json:"claimable_total"`
	Claimable      []store.GameRankReward `json:"claimable"`
	Levels         []LevelView            `json:"levels"`
}

// Overview reads one player's standing. It also grades them in passing
// (throttled), so opening the screen is what lands a level for anyone the
// sweeper has not reached yet — one read, no extra round trip on the game
// hot path.
func (s *Service) Overview(ctx context.Context, userID int64) (Overview, error) {
	ladder, err := s.Ladder(ctx)
	if err != nil {
		return Overview{}, err
	}
	// No ladder configured: grading has nothing to decide and the level reads
	// are pointless, so a console that does not run this feature costs two
	// indexed reads — enough to still show a reward granted by hand.
	byLevel := map[int64]store.GameRankReward{}
	if len(ladder) > 0 {
		s.MaybeEvaluate(ctx, userID)
		// One query for every grant this player holds; the ladder is capped
		// at maxLevels, so this is a bounded read, not a per-level lookup.
		grants, err := s.st.ListGameRankRewards(ctx, store.GameRankRewardQuery{
			UserID: userID, Source: store.GameRankSourceLevel, Limit: maxLevels,
		})
		if err != nil {
			return Overview{}, err
		}
		byLevel = make(map[int64]store.GameRankReward, len(grants))
		for _, g := range grants {
			byLevel[g.LevelID] = g
		}
	}
	progress, err := s.st.GetGameRankProgress(ctx, userID)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{
		Standing: StandingOf(ladder, progress.Winnings),
		Winnings: progress.Winnings,
		Wins:     progress.Wins,
		Levels:   make([]LevelView, 0, len(ladder)),
	}
	for i, l := range ladder {
		v := LevelView{
			LevelID: l.ID, Level: i + 1, Title: l.Title, MinWinnings: l.MinWinnings,
			RewardKind: l.RewardKind, RewardAmount: l.RewardAmount(),
			Currency: l.Currency, ClaimRequired: l.ClaimRequired,
			Reached: progress.Winnings >= l.MinWinnings,
		}
		if l.RewardKind == store.GameRankRewardPercent {
			v.RewardPercentBps = l.RewardPercentBps
		}
		if g, ok := byLevel[l.ID]; ok {
			v.RewardStatus = g.Status
			// What they were actually granted beats what the rung says now:
			// a later config edit never changes a reward already earned.
			v.RewardAmount = g.Amount
			v.Currency = g.Currency
		}
		out.Levels = append(out.Levels, v)
	}
	// Claimables include console grants, so one claim button clears
	// everything owed — the same shape the commission screen uses.
	open, err := s.st.ListGameRankRewards(ctx, store.GameRankRewardQuery{
		UserID: userID, Status: store.GameRankClaimable, Limit: 100,
	})
	if err != nil {
		return Overview{}, err
	}
	out.Claimable = open
	for _, r := range open {
		out.ClaimableTotal += r.Amount
	}
	out.RewardsTotal = progress.RewardsTotal
	return out, nil
}

// ProgressPage is one page of the console's ongoing-players table, with each
// row's standing recomputed against the live ladder — so editing a threshold
// shows its effect immediately, without a backfill over every player.
type ProgressPage struct {
	Rows []ProgressRow `json:"rows"`
	// NextWinnings / NextUser are the cursor for the following page; both 0
	// means this was the last page.
	NextWinnings int64 `json:"next_winnings,omitempty"`
	NextUser     int64 `json:"next_user,string,omitempty"`
}

// ProgressRow is one player in the console table.
type ProgressRow struct {
	store.GameRankProgressRow
	// Live is the standing the current ladder gives these winnings, next
	// threshold and remaining amount included.
	Live Standing `json:"live"`
}

// Progress pages players for the console, biggest winners first.
func (s *Service) Progress(ctx context.Context, q store.GameRankProgressQuery) (ProgressPage, error) {
	ladder, err := s.Ladder(ctx)
	if err != nil {
		return ProgressPage{}, err
	}
	rows, err := s.st.ListGameRankProgress(ctx, q)
	if err != nil {
		return ProgressPage{}, err
	}
	out := ProgressPage{Rows: make([]ProgressRow, 0, len(rows))}
	for _, r := range rows {
		out.Rows = append(out.Rows, ProgressRow{
			GameRankProgressRow: r,
			Live:                StandingOf(ladder, r.Winnings),
		})
	}
	if len(rows) == q.Limit && q.Limit > 0 {
		last := rows[len(rows)-1]
		out.NextWinnings, out.NextUser = last.Winnings, last.UserID
	}
	return out, nil
}

// DecorateBoard fills the level badge on leaderboard rows from the live
// ladder, using the winnings each row already carries. No query: the board
// is at most 15 rows and the ladder is in memory.
func (s *Service) DecorateBoard(ctx context.Context, rows []store.LeaderboardRow) {
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return
	}
	for i := range rows {
		st := StandingOf(ladder, rows[i].Winnings)
		rows[i].Level, rows[i].LevelTitle = st.Level, st.Title
	}
}
