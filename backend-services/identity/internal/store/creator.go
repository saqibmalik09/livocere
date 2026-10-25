package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Creator rewards: feed-post gifts and milestone bonuses. Every user-facing
// read here hits a projection (creator_user_daily, creator_post_stats,
// creator_post_senders, creator_rewards) — never the gifting fact table.
// The projections are written inside the gift transaction (gifting/store
// send.go) and inside EvaluateCreator, so they cannot drift from the ledger.

// Creator reward statuses.
const (
	CreatorRewardPaid      int16 = 1 // credited to the wallet already
	CreatorRewardClaimable int16 = 2 // waiting for POST /v1/creator/claim
	CreatorRewardClaimed   int16 = 3
	CreatorRewardExpired   int16 = 4
)

// CreatorRule is one milestone: "reach <threshold> <metric> → <amount>
// <currency>". Scope 1 awards once per qualifying post, scope 2 once per
// account. Amount is a fixed sum, or basis points of gift earnings when
// RewardKind is percent_of_gifts.
type CreatorRule struct {
	ID           int64     `json:"id,string"`
	Name         string    `json:"name"`
	Enabled      bool      `json:"enabled"`
	PostKind     int16     `json:"post_kind"` // 0 any · 1 video · 2 photo
	Scope        int16     `json:"scope"`     // 1 per post · 2 account
	Metric       string    `json:"metric"`    // views|likes|comments|shares|gift_value|followers
	Threshold    int64     `json:"threshold"`
	RewardKind   string    `json:"reward_kind"` // fixed | percent_of_gifts
	Amount       int64     `json:"amount"`      // fixed amount, or bps
	Currency     string    `json:"currency"`    // coins | diamonds | beans
	Delivery     string    `json:"delivery"`    // direct | claim
	MinFollowers int64     `json:"min_followers"`
	MinGiftValue int64     `json:"min_gift_value"`
	RoleIDs      string    `json:"role_ids"` // CSV; empty = every creator
	Sort         int       `json:"sort"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const creatorRuleCols = `id, name, enabled, post_kind, scope, metric, threshold, reward_kind, amount,
	currency, delivery, min_followers, min_gift_value, role_ids, sort, created_at, updated_at`

func scanCreatorRule(row rowScanner) (CreatorRule, error) {
	var r CreatorRule
	err := row.Scan(&r.ID, &r.Name, &r.Enabled, &r.PostKind, &r.Scope, &r.Metric, &r.Threshold, &r.RewardKind,
		&r.Amount, &r.Currency, &r.Delivery, &r.MinFollowers, &r.MinGiftValue, &r.RoleIDs, &r.Sort, &r.CreatedAt, &r.UpdatedAt)
	if noRows(err) {
		return CreatorRule{}, ErrNotFound
	}
	return r, err
}

// CreatorRules returns every rule, admin order. The rule set is small (an
// admin writes each one by hand); callers cache it.
func (s *Store) CreatorRules(ctx context.Context) ([]CreatorRule, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+creatorRuleCols+` FROM creator_reward_rules ORDER BY sort, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreatorRule{}
	for rows.Next() {
		r, err := scanCreatorRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateCreatorRule inserts a rule (ID assigned by the caller).
func (s *Store) CreateCreatorRule(ctx context.Context, r CreatorRule) (CreatorRule, error) {
	return scanCreatorRule(s.pool.QueryRow(ctx,
		`INSERT INTO creator_reward_rules (id, name, enabled, post_kind, scope, metric, threshold, reward_kind, amount,
		   currency, delivery, min_followers, min_gift_value, role_ids, sort)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		 RETURNING `+creatorRuleCols,
		r.ID, r.Name, r.Enabled, r.PostKind, r.Scope, r.Metric, r.Threshold, r.RewardKind, r.Amount,
		r.Currency, r.Delivery, r.MinFollowers, r.MinGiftValue, r.RoleIDs, r.Sort))
}

// UpdateCreatorRule rewrites a rule in place. Already-granted rewards keep
// their recorded amounts; only future evaluations see the change.
func (s *Store) UpdateCreatorRule(ctx context.Context, r CreatorRule) (CreatorRule, error) {
	return scanCreatorRule(s.pool.QueryRow(ctx,
		`UPDATE creator_reward_rules SET name = $2, enabled = $3, post_kind = $4, scope = $5, metric = $6,
		   threshold = $7, reward_kind = $8, amount = $9, currency = $10, delivery = $11,
		   min_followers = $12, min_gift_value = $13, role_ids = $14, sort = $15, updated_at = now()
		 WHERE id = $1 RETURNING `+creatorRuleCols,
		r.ID, r.Name, r.Enabled, r.PostKind, r.Scope, r.Metric, r.Threshold, r.RewardKind, r.Amount,
		r.Currency, r.Delivery, r.MinFollowers, r.MinGiftValue, r.RoleIDs, r.Sort))
}

// DeleteCreatorRule removes a rule. Granted rewards keep the rule_id for the
// audit trail; only the definition goes.
func (s *Store) DeleteCreatorRule(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM creator_reward_rules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// CreatorReward is one earned reward (a held gift credit or a milestone
// bonus).
type CreatorReward struct {
	ID         int64      `json:"id,string"`
	UserID     int64      `json:"user_id,string"`
	PostID     int64      `json:"post_id,string,omitempty"`
	Kind       int16      `json:"kind"` // 1 gift credit · 2 milestone bonus
	RuleID     int64      `json:"rule_id,string,omitempty"`
	GiftFactID int64      `json:"-"`
	Amount     int64      `json:"amount"`
	Currency   string     `json:"currency"`
	Status     int16      `json:"status"`
	LedgerIdem string     `json:"-"`
	Note       string     `json:"note,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	ClaimedAt  *time.Time `json:"claimed_at,omitempty"`
}

const creatorRewardCols = `id, user_id, post_id, kind, rule_id, gift_fact_id, amount, currency, status, ledger_idem, note, created_at, claimed_at`

func scanCreatorReward(row rowScanner) (CreatorReward, error) {
	var r CreatorReward
	err := row.Scan(&r.ID, &r.UserID, &r.PostID, &r.Kind, &r.RuleID, &r.GiftFactID, &r.Amount, &r.Currency,
		&r.Status, &r.LedgerIdem, &r.Note, &r.CreatedAt, &r.ClaimedAt)
	if noRows(err) {
		return CreatorReward{}, ErrNotFound
	}
	return r, err
}

// CreatorPeriod is one period's totals from the daily projection.
type CreatorPeriod struct {
	GiftCount int64 `json:"gift_count"`
	GiftCoins int64 `json:"gift_coins"`
	Earned    int64 `json:"earned"`
	Bonus     int64 `json:"bonus"`
}

// CreatorTotals is a creator's dashboard header: the same four numbers over
// four windows, from one indexed read of creator_user_daily.
type CreatorTotals struct {
	Today CreatorPeriod `json:"today"`
	Week  CreatorPeriod `json:"week"`
	Month CreatorPeriod `json:"month"`
	Total CreatorPeriod `json:"total"`
}

// CreatorTotals sums the daily projection for one creator. One row per active
// day, so even "total" for a years-old account is a small indexed scan.
func (s *Store) CreatorTotals(ctx context.Context, userID int64, now time.Time) (CreatorTotals, error) {
	day := now.Truncate(24 * time.Hour)
	week := LeaderboardFrom("weekly", now)
	month := LeaderboardFrom("monthly", now)
	var t CreatorTotals
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(sum(gift_count) FILTER (WHERE day >= $2), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $2), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $2), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $2), 0),
		       coalesce(sum(gift_count) FILTER (WHERE day >= $3), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $3), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $3), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $3), 0),
		       coalesce(sum(gift_count) FILTER (WHERE day >= $4), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $4), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $4), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $4), 0),
		       coalesce(sum(gift_count), 0), coalesce(sum(gift_coins), 0), coalesce(sum(earned), 0), coalesce(sum(bonus), 0)
		FROM creator_user_daily WHERE user_id = $1`, userID, day, week, month).Scan(
		&t.Today.GiftCount, &t.Today.GiftCoins, &t.Today.Earned, &t.Today.Bonus,
		&t.Week.GiftCount, &t.Week.GiftCoins, &t.Week.Earned, &t.Week.Bonus,
		&t.Month.GiftCount, &t.Month.GiftCoins, &t.Month.Earned, &t.Month.Bonus,
		&t.Total.GiftCount, &t.Total.GiftCoins, &t.Total.Earned, &t.Total.Bonus)
	return t, err
}

// CreatorClaimable is the waiting money, split by currency because mixed
// currencies cannot be summed.
type CreatorClaimable struct {
	Currency string `json:"currency"`
	Count    int64  `json:"count"`
	Amount   int64  `json:"amount"`
}

// CreatorClaimableTotals sums a creator's claimable rewards per currency.
// Indexed on (user_id, status).
func (s *Store) CreatorClaimableTotals(ctx context.Context, userID int64) ([]CreatorClaimable, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT currency, count(*), coalesce(sum(amount), 0) FROM creator_rewards
		 WHERE user_id = $1 AND status = 2 GROUP BY 1 ORDER BY 3 DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreatorClaimable{}
	for rows.Next() {
		var c CreatorClaimable
		if err := rows.Scan(&c.Currency, &c.Count, &c.Amount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreatorPostRow is one of the creator's posts with its reward numbers.
type CreatorPostRow struct {
	PostID    int64     `json:"post_id,string"`
	Kind      int16     `json:"kind"`
	Caption   string    `json:"caption"`
	CreatedAt time.Time `json:"created_at"`
	Views     int64     `json:"views"`
	Likes     int64     `json:"likes"`
	Comments  int64     `json:"comments"`
	Shares    int64     `json:"shares"`
	GiftCount int64     `json:"gift_count"`
	GiftCoins int64     `json:"gift_coins"`
	Earned    int64     `json:"earned"`
	Bonus     int64     `json:"bonus"`
}

const creatorPostRowSel = `
	SELECT p.id, p.kind, p.caption, p.created_at, p.view_count, p.like_count, p.comment_count, p.share_count,
	       coalesce(c.gift_count, 0), coalesce(c.gift_coins, 0), coalesce(c.earned, 0), coalesce(c.bonus, 0)
	FROM posts p LEFT JOIN creator_post_stats c ON c.post_id = p.id`

func scanCreatorPostRow(row rowScanner) (CreatorPostRow, error) {
	var r CreatorPostRow
	err := row.Scan(&r.PostID, &r.Kind, &r.Caption, &r.CreatedAt, &r.Views, &r.Likes, &r.Comments, &r.Shares,
		&r.GiftCount, &r.GiftCoins, &r.Earned, &r.Bonus)
	if noRows(err) {
		return CreatorPostRow{}, ErrNotFound
	}
	return r, err
}

// CreatorPosts pages a creator's live posts newest-first with their earnings.
// Keyset on post id; one indexed scan plus a PK join per row.
func (s *Store) CreatorPosts(ctx context.Context, authorID, beforeID int64, limit int) ([]CreatorPostRow, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, creatorPostRowSel+`
		WHERE p.author_id = $1 AND p.state = $2 AND ($3 = 0 OR p.id < $3)
		ORDER BY p.id DESC LIMIT $4`, authorID, PostLive, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreatorPostRow{}
	for rows.Next() {
		r, err := scanCreatorPostRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreatorPostDetail is one post's numbers, owner-checked.
func (s *Store) CreatorPostDetail(ctx context.Context, authorID, postID int64) (CreatorPostRow, error) {
	r, err := scanCreatorPostRow(s.pool.QueryRow(ctx, creatorPostRowSel+` WHERE p.id = $1`, postID))
	if err != nil {
		return CreatorPostRow{}, err
	}
	var owner int64
	if err := s.pool.QueryRow(ctx, `SELECT author_id FROM posts WHERE id = $1`, postID).Scan(&owner); err != nil {
		return CreatorPostRow{}, err
	}
	if authorID != 0 && owner != authorID {
		return CreatorPostRow{}, ErrNotFound
	}
	return r, nil
}

// CreatorSender is one supporter on a post's "who gifted this" list.
type CreatorSender struct {
	UserID    int64     `json:"user_id,string"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	AvatarURL string    `json:"avatar_url,omitempty"`
	GiftCount int64     `json:"gift_count"`
	GiftCoins int64     `json:"gift_coins"`
	LastAt    time.Time `json:"last_at"`
}

// CreatorPostSenders lists a post's top gift senders. The per-sender
// projection keeps this a LIMIT-ed index scan however viral the post is.
func (s *Store) CreatorPostSenders(ctx context.Context, postID int64, limit int) ([]CreatorSender, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT s.sender_id, u.username, coalesce(p.full_name, ''), coalesce(p.avatar_url, ''),
		       s.gift_count, s.gift_coins, s.last_at
		FROM creator_post_senders s
		JOIN users u ON u.id = s.sender_id
		LEFT JOIN profiles p ON p.user_id = s.sender_id
		WHERE s.post_id = $1 ORDER BY s.gift_coins DESC, s.sender_id LIMIT $2`, postID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreatorSender{}
	for rows.Next() {
		var c CreatorSender
		if err := rows.Scan(&c.UserID, &c.Username, &c.FullName, &c.AvatarURL, &c.GiftCount, &c.GiftCoins, &c.LastAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreatorRewardsPage pages one user's rewards newest-first, optionally by
// status. Indexed on (user_id, status, id DESC).
func (s *Store) CreatorRewardsPage(ctx context.Context, userID int64, status int16, beforeID int64, limit int) ([]CreatorReward, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+creatorRewardCols+` FROM creator_rewards
		 WHERE user_id = $1 AND ($2 = 0 OR status = $2) AND ($3 = 0 OR id < $3)
		 ORDER BY id DESC LIMIT $4`, userID, status, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CreatorReward{}
	for rows.Next() {
		r, err := scanCreatorReward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ErrClaimBelowMin: the claimable sum has not reached the configured minimum
// in any currency.
var ErrClaimBelowMin = errors.New("store: claim below minimum")

// ErrNothingToClaim: no claimable rewards matched.
var ErrNothingToClaim = errors.New("store: nothing to claim")

// CreatorClaimResult is one claim's outcome.
type CreatorClaimResult struct {
	Claimed    int              `json:"claimed"`
	ByCurrency map[string]int64 `json:"by_currency"`
	Balance    Balance          `json:"-"`
}

// ClaimCreatorRewards pays out a creator's claimable rewards in one
// transaction. Per currency: sums under minTotal stay claimable; with
// maxTotal > 0, rows are taken oldest-first until the cap. Each reward row
// moves the wallet exactly once — the entry ref is the row's ledger_idem, so
// a retried claim re-pays nothing. Held gift credits also settle their
// gifting ledger row (state 6 → 3) so the books agree.
func (s *Store) ClaimCreatorRewards(ctx context.Context, userID int64, only []int64, minTotal, maxTotal int64, nextID func() int64) (CreatorClaimResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return CreatorClaimResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Bounded: a huge backlog claims 500 rows per call; the rest stays
	// claimable for the next tap.
	q := `SELECT ` + creatorRewardCols + ` FROM creator_rewards WHERE user_id = $1 AND status = 2`
	args := []any{userID}
	if len(only) > 0 {
		q += ` AND id = ANY($2)`
		args = append(args, only)
	}
	q += ` ORDER BY id LIMIT 500 FOR UPDATE`
	rows, err := tx.Query(ctx, q, args...)
	if err != nil {
		return CreatorClaimResult{}, err
	}
	var all []CreatorReward
	for rows.Next() {
		r, err := scanCreatorReward(rows)
		if err != nil {
			rows.Close()
			return CreatorClaimResult{}, err
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return CreatorClaimResult{}, err
	}
	if len(all) == 0 {
		return CreatorClaimResult{}, ErrNothingToClaim
	}

	sums := map[string]int64{}
	for _, r := range all {
		sums[r.Currency] += r.Amount
	}
	taken := map[string]int64{}
	pick := make([]CreatorReward, 0, len(all))
	for _, r := range all {
		if minTotal > 0 && sums[r.Currency] < minTotal {
			continue
		}
		if maxTotal > 0 && taken[r.Currency]+r.Amount > maxTotal {
			continue
		}
		taken[r.Currency] += r.Amount
		pick = append(pick, r)
	}
	if len(pick) == 0 {
		return CreatorClaimResult{}, ErrClaimBelowMin
	}

	res := CreatorClaimResult{ByCurrency: map[string]int64{}}
	for _, r := range pick {
		kind := WalletCreatorBonus
		if r.Kind == 1 {
			kind = WalletGiftReceived
		}
		e := WalletEntry{ID: nextID(), UserID: userID, Kind: kind, Ref: r.LedgerIdem, Note: r.Note}
		switch r.Currency {
		case "coins":
			e.Coins = r.Amount
		case "beans":
			e.Beans = r.Amount
		default:
			e.Diamonds = r.Amount
		}
		bal, _, err := s.ApplyEntryTx(ctx, tx, e)
		if err != nil {
			return CreatorClaimResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE creator_rewards SET status = 3, claimed_at = now() WHERE id = $1`, r.ID); err != nil {
			return CreatorClaimResult{}, err
		}
		if r.Kind == 1 {
			// Settle the held allocation. Reward id = allocation id; bound
			// the partitioned-table lookup to the days around the reward.
			if _, err := tx.Exec(ctx,
				`UPDATE gifting.distribution_ledger SET settle_state = 3, settled_at = now(), wallet_entry_id = $2
				 WHERE id = $1 AND settle_state = 6
				   AND created_at >= $3::timestamptz - interval '2 days' AND created_at < $3::timestamptz + interval '2 days'`,
				r.ID, e.ID, r.CreatedAt); err != nil {
				return CreatorClaimResult{}, err
			}
		}
		res.Claimed++
		res.ByCurrency[r.Currency] += r.Amount
		res.Balance = bal
	}
	return res, tx.Commit(ctx)
}

// ─── milestone evaluation ─────────────────────────────────────────────────────

// creatorRoleAllowed reports whether a CSV role list admits any of the
// user's roles. Empty list = everyone.
func creatorRoleAllowed(csv string, roles []int16) bool {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return true
	}
	for _, part := range strings.Split(csv, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			continue
		}
		for _, r := range roles {
			if int(r) == id {
				return true
			}
		}
	}
	return false
}

// creatorMetrics is the measured state a rule's threshold is compared to.
type creatorMetrics struct {
	Views, Likes, Comments, Shares, GiftValue int64
}

func (m creatorMetrics) value(metric string) int64 {
	switch metric {
	case "views":
		return m.Views
	case "likes":
		return m.Likes
	case "comments":
		return m.Comments
	case "shares":
		return m.Shares
	case "gift_value":
		return m.GiftValue
	}
	return 0
}

// evalPost is one recent post inside an evaluation pass.
type evalPost struct {
	ID   int64
	Kind int16
	M    creatorMetrics
}

// EvaluateCreator checks every enabled rule against one creator and grants
// any newly-reached milestones, atomically: the reward row, the wallet move
// (direct delivery) and the projection bumps commit together. Safe to run
// twice — the (rule, user, post) unique index drops duplicates before any
// money moves. Work is bounded: account aggregates are indexed sums and
// per-post rules see only the latest 200 live posts.
//
// Returns the number of bonuses granted.
func (s *Store) EvaluateCreator(ctx context.Context, userID int64, rules []CreatorRule, now time.Time, nextID func() int64) (int, error) {
	if len(rules) == 0 {
		return 0, nil
	}
	roles, err := s.UserActiveRoleIDs(ctx, userID)
	if err != nil {
		return 0, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var followers int64
	if err := tx.QueryRow(ctx, `SELECT follower_count FROM users WHERE id = $1`, userID).Scan(&followers); err != nil {
		if noRows(err) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	var account creatorMetrics
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(sum(view_count), 0), coalesce(sum(like_count), 0), coalesce(sum(comment_count), 0), coalesce(sum(share_count), 0)
		 FROM posts WHERE author_id = $1 AND state = $2`, userID, PostLive).Scan(
		&account.Views, &account.Likes, &account.Comments, &account.Shares); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(ctx,
		`SELECT coalesce(sum(earned), 0) FROM creator_user_daily WHERE user_id = $1`, userID).Scan(&account.GiftValue); err != nil {
		return 0, err
	}

	needPosts := false
	for _, r := range rules {
		if r.Scope == 1 {
			needPosts = true
			break
		}
	}
	var posts []evalPost
	if needPosts {
		rows, err := tx.Query(ctx, `
			SELECT p.id, p.kind, p.view_count, p.like_count, p.comment_count, p.share_count, coalesce(c.earned, 0)
			FROM posts p LEFT JOIN creator_post_stats c ON c.post_id = p.id
			WHERE p.author_id = $1 AND p.state = $2 ORDER BY p.id DESC LIMIT 200`, userID, PostLive)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var p evalPost
			if err := rows.Scan(&p.ID, &p.Kind, &p.M.Views, &p.M.Likes, &p.M.Comments, &p.M.Shares, &p.M.GiftValue); err != nil {
				rows.Close()
				return 0, err
			}
			posts = append(posts, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return 0, err
		}
	}

	// Already-granted set, so the common case (nothing new) writes nothing.
	type grantKey struct {
		rule, post int64
	}
	granted := map[grantKey]bool{}
	rows, err := tx.Query(ctx, `SELECT rule_id, post_id FROM creator_rewards WHERE user_id = $1 AND kind = 2`, userID)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var k grantKey
		if err := rows.Scan(&k.rule, &k.post); err != nil {
			rows.Close()
			return 0, err
		}
		granted[k] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	grant := func(rule CreatorRule, postID int64, m creatorMetrics) error {
		amount := rule.Amount
		if rule.RewardKind == "percent_of_gifts" {
			amount = rule.Amount * m.GiftValue / 10_000
		}
		if amount <= 0 {
			return nil
		}
		id := nextID()
		status := CreatorRewardClaimable
		if rule.Delivery == "direct" {
			status = CreatorRewardPaid
		}
		idem := "cbonus:" + strconv.FormatInt(userID, 10) + ":" + strconv.FormatInt(rule.ID, 10) + ":" + strconv.FormatInt(postID, 10)
		tag, err := tx.Exec(ctx,
			`INSERT INTO creator_rewards (id, user_id, post_id, kind, rule_id, amount, currency, status, ledger_idem, note)
			 VALUES ($1, $2, $3, 2, $4, $5, $6, $7, $8, $9)
			 ON CONFLICT (rule_id, user_id, post_id) WHERE kind = 2 DO NOTHING`,
			id, userID, postID, rule.ID, amount, rule.Currency, status, idem, rule.Name)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil // raced with another evaluation; it granted first
		}
		if rule.Delivery == "direct" {
			e := WalletEntry{ID: nextID(), UserID: userID, Kind: WalletCreatorBonus, Ref: idem, Note: rule.Name}
			switch rule.Currency {
			case "coins":
				e.Coins = amount
			case "beans":
				e.Beans = amount
			default:
				e.Diamonds = amount
			}
			if _, _, err := s.ApplyEntryTx(ctx, tx, e); err != nil {
				return err
			}
		}
		if postID > 0 {
			if _, err := tx.Exec(ctx,
				`INSERT INTO creator_post_stats (post_id, author_id, bonus) VALUES ($1, $2, $3)
				 ON CONFLICT (post_id) DO UPDATE SET bonus = creator_post_stats.bonus + EXCLUDED.bonus, updated_at = now()`,
				postID, userID, amount); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO creator_user_daily (user_id, day, bonus) VALUES ($1, $2, $3)
			 ON CONFLICT (user_id, day) DO UPDATE SET bonus = creator_user_daily.bonus + EXCLUDED.bonus, updated_at = now()`,
			userID, now.Truncate(24*time.Hour), amount); err != nil {
			return err
		}
		return nil
	}

	granting := 0
	for _, rule := range rules {
		if !rule.Enabled || rule.Threshold <= 0 {
			continue
		}
		if followers < rule.MinFollowers {
			continue
		}
		if !creatorRoleAllowed(rule.RoleIDs, roles) {
			continue
		}
		if rule.Scope == 2 {
			if granted[grantKey{rule.ID, 0}] {
				continue
			}
			v := account.value(rule.Metric)
			if rule.Metric == "followers" {
				v = followers
			}
			if v < rule.Threshold || account.GiftValue < rule.MinGiftValue {
				continue
			}
			if err := grant(rule, 0, account); err != nil {
				return granting, err
			}
			granting++
			continue
		}
		for _, p := range posts {
			if rule.PostKind != 0 && rule.PostKind != p.Kind {
				continue
			}
			if granted[grantKey{rule.ID, p.ID}] {
				continue
			}
			if p.M.value(rule.Metric) < rule.Threshold || p.M.GiftValue < rule.MinGiftValue {
				continue
			}
			if err := grant(rule, p.ID, p.M); err != nil {
				return granting, err
			}
			granting++
		}
	}
	return granting, tx.Commit(ctx)
}

// CreatorActiveSince pages creators with recent gift activity, for the
// background sweeper. Keyset on user_id so each pass walks the projection
// once in bounded slices.
func (s *Store) CreatorActiveSince(ctx context.Context, since time.Time, afterUser int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM creator_user_daily
		 WHERE day >= $1 AND user_id > $2 ORDER BY user_id LIMIT $3`, since, afterUser, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ─── admin reads ──────────────────────────────────────────────────────────────

// CreatorOverview is the console's program-health card.
type CreatorOverview struct {
	Today    CreatorPeriod `json:"today"`
	Week     CreatorPeriod `json:"week"`
	Month    CreatorPeriod `json:"month"`
	Total    CreatorPeriod `json:"total"`
	Creators int64         `json:"creators"` // distinct earners, all time
	// Reward rows by status.
	Paid           int64 `json:"paid"`
	PaidAmount     int64 `json:"paid_amount"`
	ClaimableRows  int64 `json:"claimable"`
	ClaimableAmt   int64 `json:"claimable_amount"`
	ClaimedRows    int64 `json:"claimed"`
	ClaimedAmount  int64 `json:"claimed_amount"`
	ExpiredRows    int64 `json:"expired"`
	ExpiredAmount  int64 `json:"expired_amount"`
}

// AdminCreatorOverview aggregates the projections for the console. The
// all-time sums scan the projection tables (admin-only, and the handler
// caches the result), never gifting facts.
func (s *Store) AdminCreatorOverview(ctx context.Context, now time.Time) (CreatorOverview, error) {
	day := now.Truncate(24 * time.Hour)
	week := LeaderboardFrom("weekly", now)
	month := LeaderboardFrom("monthly", now)
	var o CreatorOverview
	if err := s.pool.QueryRow(ctx, `
		SELECT coalesce(sum(gift_count) FILTER (WHERE day >= $1), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $1), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $1), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $1), 0),
		       coalesce(sum(gift_count) FILTER (WHERE day >= $2), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $2), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $2), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $2), 0),
		       coalesce(sum(gift_count) FILTER (WHERE day >= $3), 0), coalesce(sum(gift_coins) FILTER (WHERE day >= $3), 0),
		       coalesce(sum(earned)     FILTER (WHERE day >= $3), 0), coalesce(sum(bonus)      FILTER (WHERE day >= $3), 0),
		       coalesce(sum(gift_count), 0), coalesce(sum(gift_coins), 0), coalesce(sum(earned), 0), coalesce(sum(bonus), 0),
		       count(DISTINCT user_id)
		FROM creator_user_daily`, day, week, month).Scan(
		&o.Today.GiftCount, &o.Today.GiftCoins, &o.Today.Earned, &o.Today.Bonus,
		&o.Week.GiftCount, &o.Week.GiftCoins, &o.Week.Earned, &o.Week.Bonus,
		&o.Month.GiftCount, &o.Month.GiftCoins, &o.Month.Earned, &o.Month.Bonus,
		&o.Total.GiftCount, &o.Total.GiftCoins, &o.Total.Earned, &o.Total.Bonus, &o.Creators); err != nil {
		return CreatorOverview{}, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT status, count(*), coalesce(sum(amount), 0) FROM creator_rewards GROUP BY 1`)
	if err != nil {
		return CreatorOverview{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var status int16
		var n, amt int64
		if err := rows.Scan(&status, &n, &amt); err != nil {
			return CreatorOverview{}, err
		}
		switch status {
		case CreatorRewardPaid:
			o.Paid, o.PaidAmount = n, amt
		case CreatorRewardClaimable:
			o.ClaimableRows, o.ClaimableAmt = n, amt
		case CreatorRewardClaimed:
			o.ClaimedRows, o.ClaimedAmount = n, amt
		case CreatorRewardExpired:
			o.ExpiredRows, o.ExpiredAmount = n, amt
		}
	}
	return o, rows.Err()
}

// AdminCreatorReward is a reward row with its owner named, for the console.
type AdminCreatorReward struct {
	CreatorReward
	Username string `json:"username"`
	FullName string `json:"full_name"`
}

// AdminCreatorRewards pages reward rows for the console, filterable by user,
// status and kind. Keyset on id.
func (s *Store) AdminCreatorRewards(ctx context.Context, userID int64, status, kind int16, beforeID int64, limit int) ([]AdminCreatorReward, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.user_id, r.post_id, r.kind, r.rule_id, r.gift_fact_id, r.amount, r.currency, r.status,
		       r.ledger_idem, r.note, r.created_at, r.claimed_at, u.username, coalesce(p.full_name, '')
		FROM creator_rewards r
		JOIN users u ON u.id = r.user_id
		LEFT JOIN profiles p ON p.user_id = r.user_id
		WHERE ($1 = 0 OR r.user_id = $1) AND ($2 = 0 OR r.status = $2) AND ($3 = 0 OR r.kind = $3)
		  AND ($4 = 0 OR r.id < $4)
		ORDER BY r.id DESC LIMIT $5`, userID, status, kind, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminCreatorReward{}
	for rows.Next() {
		var r AdminCreatorReward
		if err := rows.Scan(&r.ID, &r.UserID, &r.PostID, &r.Kind, &r.RuleID, &r.GiftFactID, &r.Amount, &r.Currency,
			&r.Status, &r.LedgerIdem, &r.Note, &r.CreatedAt, &r.ClaimedAt, &r.Username, &r.FullName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AdminPostGift is one gift on one post, for the console's post view.
type AdminPostGift struct {
	ID        int64     `json:"id,string"`
	SenderID  int64     `json:"sender_id,string"`
	Username  string    `json:"username"`
	GiftTitle string    `json:"gift_title"`
	Count     int       `json:"count"`
	Coins     int64     `json:"coins"`
	Diamonds  int64     `json:"diamonds"`
	CreatedAt time.Time `json:"created_at"`
}

// AdminPostGifts pages one post's gift facts newest-first. post_id is
// required — the partial index (post_id, created_at) makes this the only
// shape of fact read the feature ever does.
func (s *Store) AdminPostGifts(ctx context.Context, postID int64, beforeID int64, limit int) ([]AdminPostGift, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.sender_id, u.username, g.gift_title, g.count, g.total_coins, g.receiver_diamonds, g.created_at
		FROM gifting.gifts g
		JOIN users u ON u.id = g.sender_id
		WHERE g.post_id = $1 AND ($2 = 0 OR g.id < $2)
		ORDER BY g.created_at DESC, g.id DESC LIMIT $3`, postID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminPostGift{}
	for rows.Next() {
		var g AdminPostGift
		if err := rows.Scan(&g.ID, &g.SenderID, &g.Username, &g.GiftTitle, &g.Count, &g.Coins, &g.Diamonds, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
