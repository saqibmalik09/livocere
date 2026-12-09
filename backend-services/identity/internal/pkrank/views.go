package pkrank

import (
	"context"
	"time"

	"xani.dev/identity/internal/store"
)

// LevelView is one rung as the host sees it on their dashboard.
type LevelView struct {
	LevelID     int64  `json:"level_id,string"`
	ID          int64  `json:"id,string"`
	Level       int    `json:"level"`
	LevelNo     int    `json:"level_no"`
	Title       string `json:"title"`
	WinsAtLeast int    `json:"wins_at_least"`
	RewardCoins int64  `json:"reward_coins"`
	// RewardCurrency is what this stage pays in: coins, diamonds or beans.
	RewardCurrency string `json:"reward_currency"`
	// MinReceivedCoins is the NET receive gate: diamonds the host keeps
	// after the gift split. The key is unchanged because shipped app builds
	// read it.
	MinReceivedCoins int64 `json:"min_received_coins"`
	MinSentCoins     int64 `json:"min_sent_coins"`
	ClaimRequired    bool  `json:"claim_required"`
	Enabled          bool  `json:"enabled"`
	Reached          bool  `json:"reached"`
	// RewardStatus is this host's grant for the rung: "" (not granted),
	// claimable, claimed, paid or expired.
	RewardStatus string `json:"reward_status,omitempty"`
}

// StreakView: the snap-style daily streak plus monthly / lifetime counters
// shown on the rank screen and the public profile badge. Separate from
// Standing so a client can read "where I am on the ladder" and "how my
// streak is doing" as two clean sub-objects.
type StreakView struct {
	StreakDays     int   `json:"streak_days"`
	BestStreakDays int   `json:"best_streak_days"`
	LastWinDayMs   int64 `json:"last_win_day_ms,omitempty"`
	MonthlyWins    int   `json:"monthly_wins"`
	MonthlyMonthMs int64 `json:"monthly_month_ms,omitempty"`
	LifetimeWins   int   `json:"lifetime_wins"`
	RewardsTotal   int64 `json:"rewards_total"`
}

// Overview is the whole PK ranking surface in one read.
type Overview struct {
	// Enabled is false when an operator turned the PK ladder off; the client
	// uses it to render a soft-degraded "ladder paused" state rather than a
	// 503, so the streak chip on a profile still shows.
	Enabled bool `json:"enabled"`
	// Config echo so the client can draw thresholds without a second read.
	RandomDurationSec int         `json:"random_duration_sec"`
	Standing          Standing    `json:"standing"`
	Streak            StreakView  `json:"streak"`
	Levels            []LevelView `json:"levels"`
	// Claimables are rewards whose stage carried `claim_required = true` and
	// which are still open; the client renders a Claim button when this is
	// non-empty. ClaimableCoins is the sum for a one-tap claim-all UI.
	Claimables     []store.PkRankReward `json:"claimables"`
	ClaimableCoins int64                `json:"claimable_coins"`
	// Cycle is the ranking period the standing above belongs to (default:
	// one live-time day). Progress resets when it rolls over and the stage
	// reached is paid once; the client draws the countdown from CycleEndsMs
	// so it never has to guess when today ends.
	CycleNo      int   `json:"cycle_no"`
	CycleDays    int   `json:"cycle_days"`
	CycleStartMs int64 `json:"cycle_start_ms"`
	CycleEndsMs  int64 `json:"cycle_ends_ms"`
	// RecentMatches is this host's latest Random PKs — counted wins and
	// the ones that did not count, each with a reason.
	RecentMatches []MatchView `json:"recent_matches"`
}

// MatchView is one Random PK this host finished, as the profile and admin
// console draw it. ReasonText is English, ready to show.
type MatchView struct {
	store.PkWin
	ReasonText string `json:"reason_text"`
	WonAtMs    int64  `json:"won_at_ms"`
}

// Overview reads one host's standing. Grades them in passing (throttled), so
// opening the dashboard also lands any missed rung on the on-demand path.
func (s *Service) Overview(ctx context.Context, userID int64) (Overview, error) {
	ladder, err := s.Ladder(ctx)
	if err != nil {
		return Overview{}, err
	}
	// No ladder configured: still answer with the projection so the profile
	// chip can show streak / monthly without 503.
	cycle := s.CurrentCycle()
	byLevel := map[int64]store.PkRankReward{}
	if len(ladder) > 0 {
		s.MaybeEvaluate(ctx, userID)
		// Scoped to this cycle: a stage paid last cycle must read as "not
		// paid yet" now, because the host has to climb it again.
		grants, err := s.st.ListPkRankRewards(ctx, store.PkRankRewardQuery{
			UserID: userID, Source: store.PkRankSourceLevel,
			CycleNo: &cycle, Limit: maxLevels,
		})
		if err != nil {
			return Overview{}, err
		}
		byLevel = make(map[int64]store.PkRankReward, len(grants))
		for _, g := range grants {
			byLevel[g.LevelID] = g
		}
	}
	proj, err := s.st.GetPkStreak(ctx, userID)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{
		Enabled:           s.Enabled(),
		RandomDurationSec: s.RandomDurationSec(),
		Standing:          StandingOf(ladder, proj.LifetimeWins),
		Streak: StreakView{
			StreakDays:     proj.StreakDays,
			BestStreakDays: proj.BestStreakDays,
			MonthlyWins:    proj.MonthlyWins,
			LifetimeWins:   proj.LifetimeWins,
			RewardsTotal:   proj.RewardsTotal,
		},
		Levels: make([]LevelView, 0, len(ladder)),
	}
	cycleStart, cycleEnd := s.CycleWindow(cycle)
	out.CycleNo, out.CycleDays = cycle, s.CycleDays()
	out.CycleStartMs, out.CycleEndsMs = cycleStart.UnixMilli(), cycleEnd.UnixMilli()
	if proj.LastWinDay != nil {
		out.Streak.LastWinDayMs = proj.LastWinDay.UnixMilli()
	}
	if proj.MonthlyMonth != nil {
		out.Streak.MonthlyMonthMs = proj.MonthlyMonth.UnixMilli()
	}
	for i, l := range ladder {
		v := LevelView{
			LevelID: l.ID, ID: l.ID, Level: i + 1, LevelNo: i + 1, Title: l.Title,
			WinsAtLeast: l.WinsAtLeast, RewardCoins: l.RewardCoins,
			RewardCurrency:   s.PayCurrency(l.RewardCurrency),
			MinReceivedCoins: l.MinReceivedCoins, MinSentCoins: l.MinSentCoins,
			ClaimRequired: l.ClaimRequired,
			Enabled:       l.Enabled,
			Reached:       proj.LifetimeWins >= l.WinsAtLeast,
		}
		if g, ok := byLevel[l.ID]; ok {
			v.RewardStatus = g.Status
			v.RewardCoins = g.Amount
			if g.Currency != "" {
				v.RewardCurrency = g.Currency
			}
		}
		out.Levels = append(out.Levels, v)
	}
	open, err := s.st.ListPkRankRewards(ctx, store.PkRankRewardQuery{
		UserID: userID, Status: store.PkRankClaimable, Limit: 100,
	})
	if err != nil {
		return Overview{}, err
	}
	out.Claimables = open
	for _, r := range open {
		out.ClaimableCoins += r.Amount
	}
	recent, err := s.st.ListPkWins(ctx, store.PkWinQuery{UserID: userID, Limit: 20})
	if err != nil {
		return Overview{}, err
	}
	out.RecentMatches = s.matchViews(recent)
	return out, nil
}

func (s *Service) toMatchView(w store.PkWin) MatchView {
	v := MatchView{PkWin: w, ReasonText: matchReasonText(w, s.RandomDurationSec())}
	if !w.WonAt.IsZero() {
		v.WonAtMs = w.WonAt.UnixMilli()
	}
	return v
}

func (s *Service) matchViews(rows []store.PkWin) []MatchView {
	out := make([]MatchView, 0, len(rows))
	for _, w := range rows {
		out = append(out, s.toMatchView(w))
	}
	return out
}

// Matches pages one host's Random-PK log, newest first.
func (s *Service) Matches(ctx context.Context, userID, beforeID int64, limit int) ([]MatchView, error) {
	rows, err := s.st.ListPkWins(ctx, store.PkWinQuery{UserID: userID, BeforeID: beforeID, Limit: limit})
	if err != nil {
		return nil, err
	}
	return s.matchViews(rows), nil
}

// Badge is the compact streak + monthly projection shown on a public
// profile. One read, no join; the ladder is not consulted so a host with
// no configured ladder still shows a streak.
type Badge struct {
	UserID         int64 `json:"user_id,string"`
	StreakDays     int   `json:"streak_days"`
	BestStreakDays int   `json:"best_streak_days"`
	MonthlyWins    int   `json:"monthly_wins"`
	LifetimeWins   int   `json:"lifetime_wins"`
	MonthlyMonthMs int64 `json:"monthly_month_ms,omitempty"`
}

// Badge for a user's profile view.
func (s *Service) Badge(ctx context.Context, userID int64) (Badge, error) {
	proj, err := s.st.GetPkStreak(ctx, userID)
	if err != nil {
		return Badge{}, err
	}
	b := Badge{
		UserID: userID, StreakDays: proj.StreakDays, BestStreakDays: proj.BestStreakDays,
		MonthlyWins: proj.MonthlyWins, LifetimeWins: proj.LifetimeWins,
	}
	if proj.MonthlyMonth != nil {
		b.MonthlyMonthMs = proj.MonthlyMonth.UnixMilli()
	}
	return b, nil
}

// ProgressPage is a console page of hosts by lifetime wins.
type ProgressPage struct {
	Rows     []ProgressRow `json:"rows"`
	NextWins int           `json:"next_wins,omitempty"`
	NextUser int64         `json:"next_user,string,omitempty"`
}

// ProgressRow is one host in the console table.
type ProgressRow struct {
	store.PkStreakRow
	Live      Standing   `json:"live"`
	LastMatch *MatchView `json:"last_match,omitempty"`
}

// Progress pages hosts, biggest wins first; standing is live.
func (s *Service) Progress(ctx context.Context, q store.PkStreakQuery) (ProgressPage, error) {
	ladder, err := s.Ladder(ctx)
	if err != nil {
		return ProgressPage{}, err
	}
	rows, err := s.st.ListPkStreaks(ctx, q)
	if err != nil {
		return ProgressPage{}, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	latest, err := s.st.LatestPkWinByUsers(ctx, ids)
	if err != nil {
		return ProgressPage{}, err
	}
	out := ProgressPage{Rows: make([]ProgressRow, 0, len(rows))}
	for _, r := range rows {
		row := ProgressRow{
			PkStreakRow: r,
			Live:        StandingOf(ladder, r.LifetimeWins),
		}
		if w, ok := latest[r.UserID]; ok {
			v := s.toMatchView(w)
			row.LastMatch = &v
		}
		out.Rows = append(out.Rows, row)
	}
	if len(rows) == q.Limit && q.Limit > 0 {
		last := rows[len(rows)-1]
		out.NextWins, out.NextUser = last.LifetimeWins, last.UserID
	}
	return out, nil
}

// touch a compile-time use of time to keep gofmt / vet happy when evaluate.go
// shrinks (defensive â€” the record path uses time directly).
var _ = time.Now
