package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// PK winning ranking: admin-configured stages on how many eligible Random-PK
// wins a host has stacked up. Each stage grants one coin reward through the
// same wallet_entries ledger with an idempotency ref, same shape as
// game_rank_rewards. The projection (pk_streaks) is maintained in the same
// transaction as the pk_wins INSERT so a retried finishPk cannot ever
// double-count the streak or the lifetime total.

// Reward grant sources.
const (
	PkRankSourceLevel = "level"
	PkRankSourceAdmin = "admin"
)

// Reward statuses, same vocabulary as game_rank_rewards / commission_periods.
const (
	PkRankClaimable = "claimable"
	PkRankClaimed   = "claimed"
	PkRankPaid      = "paid"
	PkRankExpired   = "expired"
	PkRankVoid      = "void"
)

// PkRankLevel is one configured rung.
type PkRankLevel struct {
	ID          int64  `json:"id,string"`
	LevelNo     int    `json:"level_no"`
	Title       string `json:"title"`
	WinsAtLeast int    `json:"wins_at_least"`
	RewardCoins int64  `json:"reward_coins"`
	// RewardCurrency is what this stage pays in: coins, diamonds or beans.
	// The column name RewardCoins is kept because old clients read it.
	RewardCurrency string `json:"reward_currency"`
	// MinReceivedCoins gates on the diamonds the host KEEPS after the gift
	// split (net receive), not the gross coins the audience spent. The column
	// name predates that rule and is left alone — live clients read it.
	MinReceivedCoins int64      `json:"min_received_coins"`
	MinSentCoins     int64      `json:"min_sent_coins"`
	ClaimRequired    bool       `json:"claim_required"`
	ClaimExpiryDays  int        `json:"claim_expiry_days"`
	Enabled          bool       `json:"enabled"`
	ArchivedAt       *time.Time `json:"archived_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

const pkRankLevelCols = `id, level_no, title, wins_at_least, reward_coins,
	reward_currency, min_received_coins, min_sent_coins, claim_required,
	claim_expiry_days, enabled, archived_at, created_at, updated_at`

func scanPkRankLevel(row pgx.Row) (PkRankLevel, error) {
	var l PkRankLevel
	err := row.Scan(&l.ID, &l.LevelNo, &l.Title, &l.WinsAtLeast, &l.RewardCoins,
		&l.RewardCurrency,
		&l.MinReceivedCoins, &l.MinSentCoins, &l.ClaimRequired, &l.ClaimExpiryDays,
		&l.Enabled, &l.ArchivedAt, &l.CreatedAt, &l.UpdatedAt)
	if noRows(err) {
		return PkRankLevel{}, ErrNotFound
	}
	return l, err
}

// ListPkRankLevels returns the ladder lowest rung first. includeArchived
// surfaces soft-deleted rungs so the console can audit old grants.
func (s *Store) ListPkRankLevels(ctx context.Context, includeArchived bool) ([]PkRankLevel, error) {
	sql := `SELECT ` + pkRankLevelCols + ` FROM pk_rank_levels`
	if !includeArchived {
		sql += ` WHERE archived_at IS NULL`
	}
	sql += ` ORDER BY wins_at_least, id LIMIT 200`
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkRankLevel, 0, 8)
	for rows.Next() {
		l, err := scanPkRankLevel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetPkRankLevel loads one rung.
func (s *Store) GetPkRankLevel(ctx context.Context, id int64) (PkRankLevel, error) {
	return scanPkRankLevel(s.pool.QueryRow(ctx,
		`SELECT `+pkRankLevelCols+` FROM pk_rank_levels WHERE id = $1`, id))
}

// CreatePkRankLevel inserts one rung. The caller assigns the id.
func (s *Store) CreatePkRankLevel(ctx context.Context, l PkRankLevel) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO pk_rank_levels (id, level_no, title, wins_at_least, reward_coins,
		   reward_currency, min_received_coins, min_sent_coins, claim_required,
		   claim_expiry_days, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		l.ID, l.LevelNo, l.Title, l.WinsAtLeast, l.RewardCoins, l.RewardCurrency,
		l.MinReceivedCoins, l.MinSentCoins, l.ClaimRequired, l.ClaimExpiryDays, l.Enabled)
	return err
}

// UpdatePkRankLevel rewrites one live rung. Grants already earned are
// untouched by design â€” they are the record of what the ladder said then.
func (s *Store) UpdatePkRankLevel(ctx context.Context, l PkRankLevel) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE pk_rank_levels SET level_no = $2, title = $3, wins_at_least = $4,
		   reward_coins = $5, reward_currency = $6, min_received_coins = $7,
		   min_sent_coins = $8, claim_required = $9, claim_expiry_days = $10,
		   enabled = $11, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`,
		l.ID, l.LevelNo, l.Title, l.WinsAtLeast, l.RewardCoins, l.RewardCurrency,
		l.MinReceivedCoins, l.MinSentCoins, l.ClaimRequired, l.ClaimExpiryDays, l.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ArchivePkRankLevel soft-deletes a rung: it stops being graded and shown,
// every reward already granted under it stays claimable and readable.
func (s *Store) ArchivePkRankLevel(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE pk_rank_levels SET archived_at = now(), enabled = FALSE, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// â”€â”€â”€ wins / streak â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// PkWin is one side of a finished Random PK — a counted win, a loss, a
// draw, or a cancelled / too-short fight. Unique on (pk_id, round, user_id)
// so a replayed finishPk inserts nothing the second time.
type PkWin struct {
	ID               int64     `json:"id,string"`
	UserID           int64     `json:"user_id,string"`
	OpponentID       int64     `json:"opponent_id,string"`
	OpponentUsername string    `json:"opponent_username,omitempty"`
	OpponentName     string    `json:"opponent_name,omitempty"`
	PkID             int64     `json:"pk_id,string"`
	Round            int       `json:"round"`
	RoomID           int64     `json:"room_id,string"`
	DurationSec      int       `json:"duration_sec"`
	ElapsedSec       int       `json:"elapsed_sec"`
	ReceivedCoins    int64     `json:"received_coins"`
	SentCoins        int64     `json:"sent_coins"`
	ReceivedDiamonds int64     `json:"received_diamonds"`
	Result           string    `json:"result"`
	Counted          bool      `json:"counted"`
	SkipReason       string    `json:"skip_reason,omitempty"`
	EndReason        string    `json:"end_reason,omitempty"`
	GateNeedReceived int64     `json:"gate_need_received,omitempty"`
	GateNeedSent     int64     `json:"gate_need_sent,omitempty"`
	WonAt            time.Time `json:"won_at"`
}

const pkWinCols = `id, user_id, opponent_id, pk_id, round, room_id,
	duration_sec, elapsed_sec, received_coins, sent_coins, received_diamonds,
	result, counted, skip_reason, end_reason, gate_need_received, gate_need_sent, won_at`

func scanPkWin(row interface{ Scan(dest ...any) error }) (PkWin, error) {
	var w PkWin
	err := row.Scan(&w.ID, &w.UserID, &w.OpponentID, &w.PkID, &w.Round, &w.RoomID,
		&w.DurationSec, &w.ElapsedSec, &w.ReceivedCoins, &w.SentCoins, &w.ReceivedDiamonds,
		&w.Result, &w.Counted, &w.SkipReason, &w.EndReason, &w.GateNeedReceived, &w.GateNeedSent,
		&w.WonAt)
	return w, err
}

// InsertPkWin inserts one side of a finished Random PK; returns inserted=false
// when (pk_id, round, user_id) already exists (idempotency on a replayed finishPk).
func (s *Store) InsertPkWin(ctx context.Context, db DB, w PkWin) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO pk_wins (id, user_id, opponent_id, pk_id, round, room_id,
		   duration_sec, elapsed_sec, received_coins, sent_coins, received_diamonds,
		   result, counted, skip_reason, end_reason, gate_need_received, gate_need_sent, won_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		 ON CONFLICT (pk_id, round, user_id) DO NOTHING`,
		w.ID, w.UserID, w.OpponentID, w.PkID, w.Round, w.RoomID,
		w.DurationSec, w.ElapsedSec, w.ReceivedCoins, w.SentCoins, w.ReceivedDiamonds,
		w.Result, w.Counted, w.SkipReason, w.EndReason, w.GateNeedReceived, w.GateNeedSent, w.WonAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// EnsurePkStreak inserts an empty projection so a host who played a Random
// PK (even a loss / cancel / gift-min miss) appears on Hosts in progress.
func (s *Store) EnsurePkStreak(ctx context.Context, db DB, userID int64) error {
	_, err := db.Exec(ctx,
		`INSERT INTO pk_streaks (user_id, updated_at) VALUES ($1, now())
		 ON CONFLICT (user_id) DO UPDATE SET updated_at = now()`, userID)
	return err
}

// PkWinQuery pages one host's match log, newest first.
type PkWinQuery struct {
	UserID   int64
	BeforeID int64
	Limit    int
}

// ListPkWins returns one host's Random-PK log (wins, losses, draws, cancels).
func (s *Store) ListPkWins(ctx context.Context, q PkWinQuery) ([]PkWin, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 20
	}
	args := []any{q.UserID, q.Limit}
	before := ""
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		before = ` AND w.id < $3`
	}
	rows, err := s.pool.Query(ctx,
		`SELECT w.id, w.user_id, w.opponent_id, coalesce(u.username, ''), coalesce(p.full_name, ''),
		        w.pk_id, w.round, w.room_id, w.duration_sec, w.elapsed_sec,
		        w.received_coins, w.sent_coins, w.received_diamonds,
		        w.result, w.counted, w.skip_reason, w.end_reason,
		        w.gate_need_received, w.gate_need_sent, w.won_at
		 FROM pk_wins w
		 LEFT JOIN users u ON u.id = w.opponent_id
		 LEFT JOIN profiles p ON p.user_id = w.opponent_id
		 WHERE w.user_id = $1`+before+`
		 ORDER BY w.id DESC
		 LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkWin, 0, q.Limit)
	for rows.Next() {
		var w PkWin
		if err := rows.Scan(&w.ID, &w.UserID, &w.OpponentID, &w.OpponentUsername, &w.OpponentName,
			&w.PkID, &w.Round, &w.RoomID, &w.DurationSec, &w.ElapsedSec,
			&w.ReceivedCoins, &w.SentCoins, &w.ReceivedDiamonds,
			&w.Result, &w.Counted, &w.SkipReason, &w.EndReason,
			&w.GateNeedReceived, &w.GateNeedSent, &w.WonAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// LatestPkWinByUsers returns the newest match log row per host.
func (s *Store) LatestPkWinByUsers(ctx context.Context, ids []int64) (map[int64]PkWin, error) {
	out := make(map[int64]PkWin, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (user_id) `+pkWinCols+`
		 FROM pk_wins
		 WHERE user_id = ANY($1)
		 ORDER BY user_id, id DESC`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		w, err := scanPkWin(rows)
		if err != nil {
			return nil, err
		}
		out[w.UserID] = w
	}
	return out, rows.Err()
}

// PkStreak is one host's projection: snap-style daily streak + monthly bucket
// + lifetime count + the ladder standing the grader last settled on.
type PkStreak struct {
	UserID         int64      `json:"user_id,string"`
	StreakDays     int        `json:"streak_days"`
	BestStreakDays int        `json:"best_streak_days"`
	LastWinDay     *time.Time `json:"last_win_day,omitempty"`
	MonthlyMonth   *time.Time `json:"monthly_month,omitempty"`
	MonthlyWins    int        `json:"monthly_wins"`
	// LifetimeWins counts wins in the CURRENT cycle: progress resets every
	// cycle by product rule. The name is kept because the admin console and
	// shipped app builds read it; pk_wins remains the all-time record.
	LifetimeWins int `json:"lifetime_wins"`
	// CycleNo is the cycle the counters above belong to. A win for a newer
	// cycle settles and zeroes the row first.
	CycleNo        int        `json:"cycle_no"`
	LevelID        int64      `json:"level_id,string"`
	LevelNo        int        `json:"level_no"`
	LevelReachedAt *time.Time `json:"level_reached_at,omitempty"`
	RewardsTotal   int64      `json:"rewards_total"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// GetPkStreak reads one host's projection. Never not-found: missing row
// reads as zeros so every surface has something to draw.
func (s *Store) GetPkStreak(ctx context.Context, userID int64) (PkStreak, error) {
	p := PkStreak{UserID: userID}
	err := s.pool.QueryRow(ctx,
		`SELECT streak_days, best_streak_days, last_win_day, monthly_month,
		        monthly_wins, lifetime_wins, cycle_no, level_id, level_no,
		        level_reached_at, rewards_total, updated_at
		 FROM pk_streaks WHERE user_id = $1`, userID,
	).Scan(&p.StreakDays, &p.BestStreakDays, &p.LastWinDay, &p.MonthlyMonth,
		&p.MonthlyWins, &p.LifetimeWins, &p.CycleNo, &p.LevelID, &p.LevelNo,
		&p.LevelReachedAt, &p.RewardsTotal, &p.UpdatedAt)
	if noRows(err) {
		return PkStreak{UserID: userID}, nil
	}
	return p, err
}

// ApplyPkWinStreak updates the streak projection for a counted win. The
// caller shares the same transaction as the pk_wins insert (`db` is a Tx)
// so the projection can never drift from the log.
//
// Rules (match product spec):
//   - Same day as last win: monthly_wins++, lifetime_wins++; streak unchanged.
//   - Day after last win:   streak_days++, monthly_wins++, lifetime_wins++.
//   - Any other gap:        streak_days = 1 (a new streak starts today).
//   - best_streak_days keeps the running max.
//   - monthly bucket rolls when `today`'s month differs from monthly_month.
//
// `today` is the UTC calendar day of the win (callers use time.Now().UTC()).
// `cycleNo` is the cycle the win belongs to: when the stored row is parked on
// an older cycle every counter restarts at this win, because progress does
// not carry across cycles. rewards_total is deliberately NOT reset — it is
// the lifetime money paid out and the console reports on it.
//
// The caller must settle the previous cycle BEFORE calling this, or the
// reward owed for it is lost. Service.recordSide does exactly that.
//
// Returns the fresh projection so the engine can pick the next-stage ladder.
func (s *Store) ApplyPkWinStreak(ctx context.Context, db DB, userID int64, today time.Time, cycleNo int) (PkStreak, error) {
	day := today.UTC().Format("2006-01-02")
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	var out PkStreak
	err := db.QueryRow(ctx,
		`INSERT INTO pk_streaks (user_id, streak_days, best_streak_days,
		     last_win_day, monthly_month, monthly_wins, lifetime_wins,
		     cycle_no, updated_at)
		 VALUES ($1, 1, 1, $2::date, $3::date, 1, 1, $4, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     streak_days      = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 1
		         WHEN pk_streaks.last_win_day = EXCLUDED.last_win_day
		             THEN pk_streaks.streak_days
		         WHEN pk_streaks.last_win_day = EXCLUDED.last_win_day - INTERVAL '1 day'
		             THEN pk_streaks.streak_days + 1
		         ELSE 1
		     END,
		     best_streak_days = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 1
		         ELSE GREATEST(pk_streaks.best_streak_days,
		             CASE
		                 WHEN pk_streaks.last_win_day = EXCLUDED.last_win_day
		                     THEN pk_streaks.streak_days
		                 WHEN pk_streaks.last_win_day = EXCLUDED.last_win_day - INTERVAL '1 day'
		                     THEN pk_streaks.streak_days + 1
		                 ELSE 1
		             END)
		     END,
		     last_win_day     = EXCLUDED.last_win_day,
		     monthly_month    = EXCLUDED.monthly_month,
		     monthly_wins     = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 1
		         WHEN pk_streaks.monthly_month = EXCLUDED.monthly_month
		             THEN pk_streaks.monthly_wins + 1
		         ELSE 1
		     END,
		     lifetime_wins    = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 1
		         ELSE pk_streaks.lifetime_wins + 1
		     END,
		     level_id         = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 0
		         ELSE pk_streaks.level_id
		     END,
		     level_no         = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN 0
		         ELSE pk_streaks.level_no
		     END,
		     level_reached_at = CASE
		         WHEN pk_streaks.cycle_no <> EXCLUDED.cycle_no THEN NULL
		         ELSE pk_streaks.level_reached_at
		     END,
		     cycle_no         = EXCLUDED.cycle_no,
		     updated_at       = now()
		 RETURNING streak_days, best_streak_days, last_win_day, monthly_month,
		           monthly_wins, lifetime_wins, cycle_no, level_id, level_no,
		           level_reached_at, rewards_total, updated_at`,
		userID, day, month, cycleNo).Scan(&out.StreakDays, &out.BestStreakDays, &out.LastWinDay,
		&out.MonthlyMonth, &out.MonthlyWins, &out.LifetimeWins, &out.CycleNo,
		&out.LevelID, &out.LevelNo, &out.LevelReachedAt, &out.RewardsTotal, &out.UpdatedAt)
	if err != nil {
		return PkStreak{}, err
	}
	out.UserID = userID
	return out, nil
}

// PkStreaksToSettle pages hosts still parked on a cycle older than `cycle`
// who have wins to settle. Keyset by user_id so the sweeper is bounded.
func (s *Store) PkStreaksToSettle(ctx context.Context, cycle int, afterUser int64, limit int) ([]PkStreak, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, lifetime_wins, cycle_no
		 FROM pk_streaks
		 WHERE cycle_no < $1 AND lifetime_wins > 0 AND user_id > $2
		 ORDER BY user_id
		 LIMIT $3`, cycle, afterUser, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkStreak, 0, limit)
	for rows.Next() {
		var p PkStreak
		if err := rows.Scan(&p.UserID, &p.LifetimeWins, &p.CycleNo); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ResetPkStreakCycle zeroes one host's cycle progress and parks the row on
// `cycle`. Conditional on the row still being on an older cycle, so a
// concurrent settler or an in-flight win cannot double-reset and wipe wins
// that already belong to the new cycle. rewards_total survives: it is the
// lifetime payout total, not cycle progress.
func (s *Store) ResetPkStreakCycle(ctx context.Context, db DB, userID int64, cycle int) error {
	_, err := db.Exec(ctx,
		`UPDATE pk_streaks SET
		     streak_days      = 0,
		     best_streak_days = 0,
		     last_win_day     = NULL,
		     monthly_month    = NULL,
		     monthly_wins     = 0,
		     lifetime_wins    = 0,
		     level_id         = 0,
		     level_no         = 0,
		     level_reached_at = NULL,
		     cycle_no         = $2,
		     updated_at       = now()
		 WHERE user_id = $1 AND cycle_no < $2`, userID, cycle)
	return err
}

// BreakPkStreak zeroes the streak for a host who lost a Random PK (the
// product rule: a loss breaks it). No-op if the projection does not exist
// or the streak is already 0.
func (s *Store) BreakPkStreak(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE pk_streaks SET streak_days = 0, updated_at = now()
		 WHERE user_id = $1 AND streak_days > 0`, userID)
	return err
}

// SweepPkStreakIdle breaks streaks for users whose last counted win was
// before the given day (so an idle day without a win breaks the chain).
// Returns the number of rows updated per call so the worker can page.
//
// `today` is the current UTC day; the condition is `last_win_day < today - 1`
// (a win yesterday still keeps the streak alive today).
func (s *Store) SweepPkStreakIdle(ctx context.Context, today time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	day := today.UTC().Format("2006-01-02")
	tag, err := s.pool.Exec(ctx,
		`UPDATE pk_streaks SET streak_days = 0, updated_at = now()
		 WHERE user_id IN (
		   SELECT user_id FROM pk_streaks
		   WHERE streak_days > 0
		     AND (last_win_day IS NULL OR last_win_day < $1::date - INTERVAL '1 day')
		   LIMIT $2
		 )`, day, limit)
	return tag.RowsAffected(), err
}

// SetPkStreakLevel records the rung the grader settled on; moves forward
// only so a ladder edit that lowers someone's computed level never rewrites
// the "reached" stamp of a level they already cleared.
func (s *Store) SetPkStreakLevel(ctx context.Context, db DB, userID, levelID int64, levelNo int) error {
	_, err := db.Exec(ctx,
		`INSERT INTO pk_streaks (user_id, level_id, level_no, level_reached_at, updated_at)
		 VALUES ($1, $2, $3, now(), now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     level_id         = EXCLUDED.level_id,
		     level_no         = EXCLUDED.level_no,
		     level_reached_at = now(),
		     updated_at       = now()
		 WHERE pk_streaks.level_no < EXCLUDED.level_no`,
		userID, levelID, levelNo)
	return err
}

// PkStreakRow is one host for the console table (projection + identity).
type PkStreakRow struct {
	PkStreak
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Claimable int64  `json:"claimable"`
}

// PkStreakQuery pages the console table. Keyset is (lifetime_wins DESC,
// user_id) so a page never repeats or skips while wins land.
type PkStreakQuery struct {
	AfterWins   int
	AfterUserID int64
	MinWins     int
	Limit       int
	// Q matches username or display name. Empty = everyone who has a
	// ranking row or any recorded PK (Random or Friend).
	Q string
}

// ListPkStreaks pages hosts who have a ranking row OR any recorded PK,
// biggest cycle wins first, with the open (claimable) reward value per row.
func (s *Store) ListPkStreaks(ctx context.Context, q PkStreakQuery) ([]PkStreakRow, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 200
	}
	args := []any{q.MinWins, q.Limit, q.Q}
	keyset := ""
	if q.AfterUserID > 0 || q.AfterWins > 0 {
		args = append(args, q.AfterWins, q.AfterUserID)
		keyset = ` AND (coalesce(g.lifetime_wins, 0), h.user_id) < ($4, $5)`
	}
	rows, err := s.pool.Query(ctx,
		`SELECT coalesce(g.user_id, h.user_id), coalesce(g.streak_days, 0),
		        coalesce(g.best_streak_days, 0), g.last_win_day,
		        g.monthly_month, coalesce(g.monthly_wins, 0),
		        coalesce(g.lifetime_wins, 0), coalesce(g.cycle_no, 0),
		        coalesce(g.level_id, 0), coalesce(g.level_no, 0),
		        g.level_reached_at, coalesce(g.rewards_total, 0),
		        coalesce(g.updated_at, now()),
		        u.username, coalesce(p.full_name, ''), coalesce(p.avatar_url, ''),
		        coalesce(c.open, 0)
		 FROM (
		     SELECT user_id FROM pk_streaks
		     UNION
		     SELECT user_id FROM pk_wins
		 ) h
		 JOIN users u ON u.id = h.user_id
		 LEFT JOIN pk_streaks g ON g.user_id = h.user_id
		 LEFT JOIN profiles p ON p.user_id = h.user_id
		 LEFT JOIN LATERAL (
		     SELECT sum(r.amount) AS open FROM pk_rank_rewards r
		      WHERE r.user_id = h.user_id AND r.status = 'claimable'
		 ) c ON TRUE
		 WHERE coalesce(g.lifetime_wins, 0) >= $1
		   AND ($3 = '' OR u.username ILIKE '%' || $3 || '%'
		        OR coalesce(p.full_name, '') ILIKE '%' || $3 || '%')`+keyset+`
		 ORDER BY coalesce(g.lifetime_wins, 0) DESC, h.user_id
		 LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkStreakRow, 0, q.Limit)
	for rows.Next() {
		var r PkStreakRow
		if err := rows.Scan(&r.UserID, &r.StreakDays, &r.BestStreakDays, &r.LastWinDay,
			&r.MonthlyMonth, &r.MonthlyWins, &r.LifetimeWins, &r.CycleNo,
			&r.LevelID, &r.LevelNo, &r.LevelReachedAt, &r.RewardsTotal,
			&r.UpdatedAt,
			&r.Username, &r.FullName, &r.AvatarURL, &r.Claimable); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PkRankActiveSince pages users with any eligible win since `since`, for
// the background grader. Keyset on user_id.
func (s *Store) PkRankActiveSince(ctx context.Context, since time.Time, afterUser int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM pk_wins
		 WHERE counted = TRUE AND won_at >= $1 AND user_id > $2 ORDER BY user_id LIMIT $3`, since, afterUser, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// â”€â”€â”€ rewards â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// PkRankReward is one granted reward.
type PkRankReward struct {
	ID          int64  `json:"id,string"`
	UserID      int64  `json:"user_id,string"`
	LevelID     int64  `json:"level_id,string"`
	LevelNo     int    `json:"level_no"`
	Title       string `json:"title"`
	Source      string `json:"source"`
	WinsAtGrant int    `json:"wins_at_grant"`
	// CycleNo is the cycle this grant settled. 0 for console grants and for
	// rows written before cycle settlement existed.
	CycleNo   int        `json:"cycle_no"`
	Amount    int64      `json:"amount"`
	Currency  string     `json:"currency"`
	Status    string     `json:"status"`
	IdemKey   string     `json:"-"`
	GrantedBy int64      `json:"granted_by,string,omitempty"`
	Note      string     `json:"note,omitempty"`
	GrantedAt time.Time  `json:"granted_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	ClaimedAt *time.Time `json:"claimed_at,omitempty"`
	ClaimRef  string     `json:"claim_ref,omitempty"`
}

// PkRankLevelIdem is the grader's exactly-once key: one reward per host per
// level per CYCLE, however often settlement runs.
//
// The cycle segment is load-bearing. Progress resets every cycle, so the same
// host reaches the same stage again and again; without it the second cycle's
// grant would collide with the first on the unique idem_key index and the
// host would silently never be paid again. Grants written before cycles
// existed used the two-part key and are untouched by this format.
func PkRankLevelIdem(userID int64, cycleNo int, levelID int64) string {
	return "pkrank:" + strconv.FormatInt(userID, 10) +
		":c" + strconv.Itoa(cycleNo) +
		":" + strconv.FormatInt(levelID, 10)
}

// PkRankAdminIdem is the console's exactly-once key for a manual grant.
func PkRankAdminIdem(adminID int64, clientID string) string {
	return "pkrankadm:" + strconv.FormatInt(adminID, 10) + ":" + clientID
}

const pkRankRewardCols = `id, user_id, level_id, level_no, title, source,
	wins_at_grant, cycle_no, amount, currency, status, idem_key, granted_by, note,
	granted_at, expires_at, claimed_at, COALESCE(claim_ref, '')`

func scanPkRankReward(row pgx.Row) (PkRankReward, error) {
	var r PkRankReward
	err := row.Scan(&r.ID, &r.UserID, &r.LevelID, &r.LevelNo, &r.Title, &r.Source,
		&r.WinsAtGrant, &r.CycleNo, &r.Amount, &r.Currency, &r.Status, &r.IdemKey, &r.GrantedBy,
		&r.Note, &r.GrantedAt, &r.ExpiresAt, &r.ClaimedAt, &r.ClaimRef)
	if noRows(err) {
		return PkRankReward{}, ErrNotFound
	}
	return r, err
}

// InsertPkRankReward writes one grant in the caller's transaction and adds
// its value to the user's streak projection. A reward whose IdemKey was
// already used inserts nothing and reports inserted=false â€” grants are
// never rewritten.
func (s *Store) InsertPkRankReward(ctx context.Context, db DB, r PkRankReward) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO pk_rank_rewards (id, user_id, level_id, level_no, title, source,
		   wins_at_grant, cycle_no, amount, currency, status, idem_key, granted_by,
		   note, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		 ON CONFLICT (idem_key) DO NOTHING`,
		r.ID, r.UserID, r.LevelID, r.LevelNo, r.Title, r.Source,
		r.WinsAtGrant, r.CycleNo, r.Amount, r.Currency, r.Status, r.IdemKey, r.GrantedBy,
		r.Note, r.ExpiresAt)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO pk_streaks (user_id, rewards_total, updated_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     rewards_total = pk_streaks.rewards_total + EXCLUDED.rewards_total,
		     updated_at    = now()`, r.UserID, r.Amount); err != nil {
		return false, err
	}
	return true, nil
}

// GrantedPkRankLevelIDs is the set of level ids a user already earned in one
// cycle. Scoped to the cycle because progress resets: a stage paid last cycle
// must not block the same stage being paid again this cycle.
func (s *Store) GrantedPkRankLevelIDs(ctx context.Context, db DB, userID int64, cycleNo int) (map[int64]struct{}, error) {
	rows, err := db.Query(ctx,
		`SELECT level_id FROM pk_rank_rewards
		 WHERE user_id = $1 AND source = 'level' AND cycle_no = $2`, userID, cycleNo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]struct{}, 4)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// ClaimablePkRankRewards locks open rewards FOR UPDATE for a user. ids
// narrows (nil = all); expired-but-unswept rows are excluded by the guard.
func (s *Store) ClaimablePkRankRewards(ctx context.Context, db DB, userID int64, ids []int64, at time.Time) ([]PkRankReward, error) {
	args := []any{userID, at}
	sql := `SELECT ` + pkRankRewardCols + ` FROM pk_rank_rewards
	        WHERE user_id = $1 AND status = 'claimable'
	          AND (expires_at IS NULL OR expires_at > $2)`
	if len(ids) > 0 {
		args = append(args, ids)
		sql += ` AND id = ANY($3)`
	}
	sql += ` ORDER BY id FOR UPDATE`
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkRankReward, 0, 4)
	for rows.Next() {
		r, err := scanPkRankReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetPkRankRewardsClaimed flips locked rows to claimed/paid with the ref.
func (s *Store) SetPkRankRewardsClaimed(ctx context.Context, db DB, ids []int64, status, ref string, at time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE pk_rank_rewards SET status = $2, claim_ref = $3, claimed_at = $4
		 WHERE id = ANY($1) AND status = 'claimable'`, ids, status, ref, at)
	return tag.RowsAffected(), err
}

// ExpirePkRankRewards sweeps lapsed claimables, bounded per call.
func (s *Store) ExpirePkRankRewards(ctx context.Context, at time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE pk_rank_rewards SET status = 'expired'
		 WHERE id IN (
		   SELECT id FROM pk_rank_rewards
		   WHERE status = 'claimable' AND expires_at IS NOT NULL AND expires_at <= $1
		   LIMIT $2)`, at, limit)
	return tag.RowsAffected(), err
}

// PkRankRewardQuery pages rewards.
type PkRankRewardQuery struct {
	UserID   int64 // 0 = any (console)
	LevelID  int64
	Status   string
	Source   string
	BeforeID int64
	// CycleNo restricts to one ranking cycle. Nil means every cycle, which
	// is what the reward-history views want; the live dashboard passes the
	// current cycle so last cycle's payout does not read as this cycle's.
	CycleNo *int
	Limit   int
}

// ListPkRankRewards pages grants newest first.
func (s *Store) ListPkRankRewards(ctx context.Context, q PkRankRewardQuery) ([]PkRankReward, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	sql := `SELECT ` + pkRankRewardCols + ` FROM pk_rank_rewards WHERE TRUE`
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		sql += cond + strconv.Itoa(len(args))
	}
	if q.UserID > 0 {
		add(` AND user_id = $`, q.UserID)
	}
	if q.LevelID > 0 {
		add(` AND level_id = $`, q.LevelID)
	}
	if q.Status != "" {
		add(` AND status = $`, q.Status)
	}
	if q.Source != "" {
		add(` AND source = $`, q.Source)
	}
	if q.BeforeID > 0 {
		add(` AND id < $`, q.BeforeID)
	}
	if q.CycleNo != nil {
		add(` AND cycle_no = $`, *q.CycleNo)
	}
	args = append(args, q.Limit)
	sql += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PkRankReward, 0, q.Limit)
	for rows.Next() {
		r, err := scanPkRankReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PkMonthlyWins counts eligible wins in the UTC calendar month that `at`
// is in. One range scan over pk_wins_user_month.
func (s *Store) PkMonthlyWins(ctx context.Context, userID int64, at time.Time) (int, error) {
	first := time.Date(at.UTC().Year(), at.UTC().Month(), 1, 0, 0, 0, 0, time.UTC)
	next := first.AddDate(0, 1, 0)
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)::int FROM pk_wins
		 WHERE user_id = $1 AND counted = TRUE AND won_at >= $2 AND won_at < $3`, userID, first, next).Scan(&n)
	return n, err
}
