package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Game winning ranking: admin-configured levels on a player's cumulative
// game winnings (wallet kind WalletGameWin). Reaching a level grants one
// reward, delivered the way role commission delivers a period — claim in
// the app, auto-claim on a calendar day, or direct credit — always through
// wallet_entries with an idempotency ref.
//
// game_rank_progress is a projection maintained in the same statement as the
// credit (see applyGameWinSQL); game_rank_rewards is the immutable grant
// record. Level config edits never rewrite a granted reward.

// Reward pricing discriminators. Exactly one of the two value columns is
// non-zero on a row: the handler validates it and a database CHECK enforces
// it, so no row can ever carry two prices.
const (
	GameRankRewardFixed   = "fixed"
	GameRankRewardPercent = "percent_of_winnings"
)

// Reward grant sources.
const (
	GameRankSourceLevel = "level"
	GameRankSourceAdmin = "admin"
)

// Reward statuses, same vocabulary as commission_periods.
const (
	GameRankClaimable = "claimable"
	GameRankClaimed   = "claimed"
	GameRankPaid      = "paid"
	GameRankExpired   = "expired"
	GameRankVoid      = "void"
)

// GameRankLevel is one configured rung of the ladder.
type GameRankLevel struct {
	ID          int64  `json:"id,string"`
	Title       string `json:"title"`
	MinWinnings int64  `json:"min_winnings"`
	// RewardKind picks which value column applies: fixed → RewardFixed,
	// percent_of_winnings → RewardPercentBps of MinWinnings.
	RewardKind       string     `json:"reward_kind"`
	RewardPercentBps int        `json:"reward_percent_bps"`
	RewardFixed      int64      `json:"reward_fixed"`
	Currency         string     `json:"currency"`
	ClaimRequired    bool       `json:"claim_required"`
	AutoClaimDay     int16      `json:"auto_claim_day"`
	ClaimExpiryDays  int        `json:"claim_expiry_days"`
	Enabled          bool       `json:"enabled"`
	ArchivedAt       *time.Time `json:"archived_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// RewardAmount is what reaching this level pays, priced on the server from
// the level's own threshold so every player who reaches it earns the same
// and a retry can never compute a different number.
func (l GameRankLevel) RewardAmount() int64 {
	if l.RewardKind == GameRankRewardPercent {
		return l.MinWinnings * int64(l.RewardPercentBps) / 10_000
	}
	return l.RewardFixed
}

const gameRankLevelCols = `id, title, min_winnings, reward_kind, reward_percent_bps, reward_fixed,
	currency, claim_required, auto_claim_day, claim_expiry_days, enabled, archived_at, created_at, updated_at`

func scanGameRankLevel(row pgx.Row) (GameRankLevel, error) {
	var l GameRankLevel
	err := row.Scan(&l.ID, &l.Title, &l.MinWinnings, &l.RewardKind, &l.RewardPercentBps, &l.RewardFixed,
		&l.Currency, &l.ClaimRequired, &l.AutoClaimDay, &l.ClaimExpiryDays, &l.Enabled,
		&l.ArchivedAt, &l.CreatedAt, &l.UpdatedAt)
	if noRows(err) {
		return GameRankLevel{}, ErrNotFound
	}
	return l, err
}

// ListGameRankLevels returns the ladder lowest rung first. includeArchived
// shows soft-deleted rungs so the console can audit old grants.
func (s *Store) ListGameRankLevels(ctx context.Context, includeArchived bool) ([]GameRankLevel, error) {
	sql := `SELECT ` + gameRankLevelCols + ` FROM game_rank_levels`
	if !includeArchived {
		sql += ` WHERE archived_at IS NULL`
	}
	sql += ` ORDER BY min_winnings, id LIMIT 200`
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GameRankLevel, 0, 16)
	for rows.Next() {
		l, err := scanGameRankLevel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetGameRankLevel loads one rung.
func (s *Store) GetGameRankLevel(ctx context.Context, id int64) (GameRankLevel, error) {
	return scanGameRankLevel(s.pool.QueryRow(ctx,
		`SELECT `+gameRankLevelCols+` FROM game_rank_levels WHERE id = $1`, id))
}

// CreateGameRankLevel inserts one rung. The caller assigns the id.
func (s *Store) CreateGameRankLevel(ctx context.Context, l GameRankLevel) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO game_rank_levels (id, title, min_winnings, reward_kind, reward_percent_bps,
		   reward_fixed, currency, claim_required, auto_claim_day, claim_expiry_days, enabled)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		l.ID, l.Title, l.MinWinnings, l.RewardKind, l.RewardPercentBps, l.RewardFixed,
		l.Currency, l.ClaimRequired, l.AutoClaimDay, l.ClaimExpiryDays, l.Enabled)
	return err
}

// UpdateGameRankLevel rewrites one live rung. Already-granted rewards are
// untouched by design — they are the record of what the ladder said then.
func (s *Store) UpdateGameRankLevel(ctx context.Context, l GameRankLevel) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE game_rank_levels SET title = $2, min_winnings = $3, reward_kind = $4,
		   reward_percent_bps = $5, reward_fixed = $6, currency = $7, claim_required = $8,
		   auto_claim_day = $9, claim_expiry_days = $10, enabled = $11, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`,
		l.ID, l.Title, l.MinWinnings, l.RewardKind, l.RewardPercentBps, l.RewardFixed,
		l.Currency, l.ClaimRequired, l.AutoClaimDay, l.ClaimExpiryDays, l.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ArchiveGameRankLevel soft-deletes a rung: it stops being graded and shown,
// every reward already granted under it stays claimable and readable.
func (s *Store) ArchiveGameRankLevel(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE game_rank_levels SET archived_at = now(), enabled = FALSE, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ─── progress ────────────────────────────────────────────────────────────────

// GameRankProgress is one player's standing.
type GameRankProgress struct {
	UserID         int64      `json:"user_id,string"`
	Winnings       int64      `json:"winnings"`
	Wins           int64      `json:"wins"`
	LevelID        int64      `json:"level_id,string"`
	LevelNo        int        `json:"level_no"`
	LevelReachedAt *time.Time `json:"level_reached_at,omitempty"`
	RewardsTotal   int64      `json:"rewards_total"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// GetGameRankProgress reads one player's row. A player who never won reads
// as zeros rather than not-found, so every screen has something to draw.
func (s *Store) GetGameRankProgress(ctx context.Context, userID int64) (GameRankProgress, error) {
	p := GameRankProgress{UserID: userID}
	err := s.pool.QueryRow(ctx,
		`SELECT winnings, wins, level_id, level_no, level_reached_at, rewards_total, updated_at
		 FROM game_rank_progress WHERE user_id = $1`, userID,
	).Scan(&p.Winnings, &p.Wins, &p.LevelID, &p.LevelNo, &p.LevelReachedAt, &p.RewardsTotal, &p.UpdatedAt)
	if noRows(err) {
		return GameRankProgress{UserID: userID}, nil
	}
	return p, err
}

// GameRankProgressRow is one line of the console's ongoing-players table:
// the projection plus the identity the table shows.
type GameRankProgressRow struct {
	GameRankProgress
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	// Claimable is the reward value this player has earned and not taken yet.
	Claimable int64 `json:"claimable"`
}

// GameRankProgressQuery pages the console table. Keyset is (winnings DESC,
// user_id) so a page never repeats or skips a player while wins land.
type GameRankProgressQuery struct {
	AfterWinnings int64 // cursor: last row's winnings (0 with AfterUserID 0 = first page)
	AfterUserID   int64
	MinWinnings   int64 // 0 = every player with a row
	Limit         int
}

// ListGameRankProgress pages players by winnings, biggest first, with the
// open (claimable) reward value per row. One query, no per-row lookup.
func (s *Store) ListGameRankProgress(ctx context.Context, q GameRankProgressQuery) ([]GameRankProgressRow, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	args := []any{q.MinWinnings, q.Limit}
	keyset := ""
	if q.AfterUserID > 0 || q.AfterWinnings > 0 {
		args = append(args, q.AfterWinnings, q.AfterUserID)
		keyset = ` AND (g.winnings, g.user_id) < ($3, $4)`
	}
	rows, err := s.pool.Query(ctx,
		`SELECT g.user_id, g.winnings, g.wins, g.level_id, g.level_no, g.level_reached_at,
		        g.rewards_total, g.updated_at,
		        u.username, coalesce(p.full_name, ''), coalesce(p.avatar_url, ''),
		        coalesce(c.open, 0)
		 FROM game_rank_progress g
		 JOIN users u ON u.id = g.user_id
		 LEFT JOIN profiles p ON p.user_id = g.user_id
		 LEFT JOIN LATERAL (
		     SELECT sum(r.amount) AS open FROM game_rank_rewards r
		      WHERE r.user_id = g.user_id AND r.status = 'claimable'
		 ) c ON TRUE
		 WHERE g.winnings >= $1`+keyset+`
		 ORDER BY g.winnings DESC, g.user_id
		 LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GameRankProgressRow, 0, q.Limit)
	for rows.Next() {
		var r GameRankProgressRow
		if err := rows.Scan(&r.UserID, &r.Winnings, &r.Wins, &r.LevelID, &r.LevelNo,
			&r.LevelReachedAt, &r.RewardsTotal, &r.UpdatedAt,
			&r.Username, &r.FullName, &r.AvatarURL, &r.Claimable); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GameRankActiveSince pages players with game wins since `since`, for the
// background grader. Keyset on user_id, same shape as CreatorActiveSince, so
// each pass walks the daily projection once in bounded slices.
func (s *Store) GameRankActiveSince(ctx context.Context, since time.Time, afterUser int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM game_user_daily
		 WHERE day >= $1 AND user_id > $2 ORDER BY user_id LIMIT $3`, since, afterUser, limit)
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

// ─── rewards ─────────────────────────────────────────────────────────────────

// GameRankReward is one granted reward.
type GameRankReward struct {
	ID           int64      `json:"id,string"`
	UserID       int64      `json:"user_id,string"`
	LevelID      int64      `json:"level_id,string"`
	LevelNo      int        `json:"level_no"`
	Title        string     `json:"title"`
	Source       string     `json:"source"`
	RewardKind   string     `json:"reward_kind"`
	BaseWinnings int64      `json:"base_winnings"`
	Amount       int64      `json:"amount"`
	Currency     string     `json:"currency"`
	Status       string     `json:"status"`
	// IdemKey is the exactly-once key and, for a credit that happens without
	// a user claim (direct or auto-claim), the wallet ref.
	IdemKey   string     `json:"-"`
	GrantedBy int64      `json:"granted_by,string,omitempty"`
	Note      string     `json:"note,omitempty"`
	GrantedAt time.Time  `json:"granted_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	ClaimedAt *time.Time `json:"claimed_at,omitempty"`
	ClaimRef  string     `json:"claim_ref,omitempty"`
}

// GameRankLevelIdem is the grader's exactly-once key: one reward per player
// per level, however often grading runs.
func GameRankLevelIdem(userID, levelID int64) string {
	return "grank:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(levelID, 10)
}

// GameRankAdminIdem is the console's exactly-once key for a manual grant, so
// a double-click or a retried request grants (and pays) once.
func GameRankAdminIdem(adminID int64, clientID string) string {
	return "grankadm:" + strconv.FormatInt(adminID, 10) + ":" + clientID
}

const gameRankRewardCols = `id, user_id, level_id, level_no, title, source, reward_kind,
	base_winnings, amount, currency, status, idem_key, granted_by, note, granted_at, expires_at,
	claimed_at, COALESCE(claim_ref, '')`

func scanGameRankReward(row pgx.Row) (GameRankReward, error) {
	var r GameRankReward
	err := row.Scan(&r.ID, &r.UserID, &r.LevelID, &r.LevelNo, &r.Title, &r.Source, &r.RewardKind,
		&r.BaseWinnings, &r.Amount, &r.Currency, &r.Status, &r.IdemKey, &r.GrantedBy, &r.Note,
		&r.GrantedAt, &r.ExpiresAt, &r.ClaimedAt, &r.ClaimRef)
	if noRows(err) {
		return GameRankReward{}, ErrNotFound
	}
	return r, err
}

// InsertGameRankReward writes one grant in the caller's transaction and adds
// its value to the player's progress row. A reward whose IdemKey was already
// used inserts nothing and reports inserted=false — grants are never
// rewritten, which is what makes grading safe to run from two places at once
// and a console grant safe to retry.
func (s *Store) InsertGameRankReward(ctx context.Context, db DB, r GameRankReward) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO game_rank_rewards (id, user_id, level_id, level_no, title, source, reward_kind,
		   base_winnings, amount, currency, status, idem_key, granted_by, note, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		 ON CONFLICT (idem_key) DO NOTHING`,
		r.ID, r.UserID, r.LevelID, r.LevelNo, r.Title, r.Source, r.RewardKind,
		r.BaseWinnings, r.Amount, r.Currency, r.Status, r.IdemKey, r.GrantedBy, r.Note, r.ExpiresAt)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO game_rank_progress (user_id, rewards_total) VALUES ($1, $2)
		 ON CONFLICT (user_id) DO UPDATE SET
		     rewards_total = game_rank_progress.rewards_total + EXCLUDED.rewards_total,
		     updated_at = now()`, r.UserID, r.Amount); err != nil {
		return false, err
	}
	return true, nil
}

// SetGameRankLevelReached records the rung the grader settled on. Only moves
// forward: a ladder edit that lowers someone's computed level never rewrites
// the "reached" timestamp of a level they already cleared.
func (s *Store) SetGameRankLevelReached(ctx context.Context, db DB, userID, levelID int64, levelNo int) error {
	_, err := db.Exec(ctx,
		`INSERT INTO game_rank_progress (user_id, level_id, level_no, level_reached_at)
		 VALUES ($1, $2, $3, now())
		 ON CONFLICT (user_id) DO UPDATE SET
		     level_id         = EXCLUDED.level_id,
		     level_no         = EXCLUDED.level_no,
		     level_reached_at = now(),
		     updated_at       = now()
		 WHERE game_rank_progress.level_no < EXCLUDED.level_no`,
		userID, levelID, levelNo)
	return err
}

// GrantedGameRankLevelIDs is the set of level ids a player already earned, so
// a grading pass that finds nothing new writes nothing at all.
func (s *Store) GrantedGameRankLevelIDs(ctx context.Context, db DB, userID int64) (map[int64]struct{}, error) {
	rows, err := db.Query(ctx,
		`SELECT level_id FROM game_rank_rewards
		 WHERE user_id = $1 AND source = 'level'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]struct{}, 8)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = struct{}{}
	}
	return out, rows.Err()
}

// ClaimableGameRankRewards locks a player's open rewards FOR UPDATE in the
// caller's transaction. ids narrows to specific rewards (nil = all);
// expired-but-unswept rows are excluded by the expires_at guard.
func (s *Store) ClaimableGameRankRewards(ctx context.Context, db DB, userID int64, ids []int64, at time.Time) ([]GameRankReward, error) {
	args := []any{userID, at}
	sql := `SELECT ` + gameRankRewardCols + ` FROM game_rank_rewards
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
	out := make([]GameRankReward, 0, 4)
	for rows.Next() {
		r, err := scanGameRankReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SetGameRankRewardsClaimed flips locked rows to claimed/paid with the wallet
// ref that moved the money.
func (s *Store) SetGameRankRewardsClaimed(ctx context.Context, db DB, ids []int64, status, ref string, at time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE game_rank_rewards SET status = $2, claim_ref = $3, claimed_at = $4
		 WHERE id = ANY($1) AND status = 'claimable'`, ids, status, ref, at)
	return tag.RowsAffected(), err
}

// ExpireGameRankRewards sweeps lapsed claimables, bounded per call.
func (s *Store) ExpireGameRankRewards(ctx context.Context, at time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE game_rank_rewards SET status = 'expired'
		 WHERE id IN (
		   SELECT id FROM game_rank_rewards
		   WHERE status = 'claimable' AND expires_at IS NOT NULL AND expires_at <= $1
		   LIMIT $2)`, at, limit)
	return tag.RowsAffected(), err
}

// AutoClaimGameRankRewards pages open rewards of one level for the
// auto-claim worker (keyset on reward id).
func (s *Store) AutoClaimGameRankRewards(ctx context.Context, levelID, afterID int64, limit int) ([]GameRankReward, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+gameRankRewardCols+` FROM game_rank_rewards
		 WHERE level_id = $1 AND status = 'claimable' AND id > $2
		 ORDER BY id LIMIT $3`, levelID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GameRankReward, 0, limit)
	for rows.Next() {
		r, err := scanGameRankReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GameRankRewardQuery pages rewards for the player's history and the console.
type GameRankRewardQuery struct {
	UserID   int64 // 0 = any (console)
	LevelID  int64 // 0 = any
	Status   string
	Source   string
	BeforeID int64
	Limit    int
}

// ListGameRankRewards pages grants newest first.
func (s *Store) ListGameRankRewards(ctx context.Context, q GameRankRewardQuery) ([]GameRankReward, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	sql := `SELECT ` + gameRankRewardCols + ` FROM game_rank_rewards WHERE TRUE`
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
	args = append(args, q.Limit)
	sql += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GameRankReward, 0, q.Limit)
	for rows.Next() {
		r, err := scanGameRankReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GameRankClaimedTotal is the player's lifetime claimed/paid reward value.
func (s *Store) GameRankClaimedTotal(ctx context.Context, userID int64) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(amount), 0) FROM game_rank_rewards
		 WHERE user_id = $1 AND status IN ('claimed', 'paid')`, userID).Scan(&total)
	return total, err
}
