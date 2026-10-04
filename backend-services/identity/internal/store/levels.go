package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Level ladders: "sender" ranks by coins given, "receiver" by coins received.
const (
	LevelKindSender   = "sender"
	LevelKindReceiver = "receiver"
)

// LevelTier is one rung of a ladder: reach ThresholdCoins and you wear it.
type LevelTier struct {
	ID             int64     `json:"id,string"`
	Kind           string    `json:"kind"`
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	ThresholdCoins int64     `json:"threshold_coins"`
	AssetKey       string    `json:"asset_key"`
	AssetMime      string    `json:"asset_mime"`
	Status         int16     `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// ErrLevelConflict: another tier of the same ladder already sits at that
// threshold or wears that slug.
var ErrLevelConflict = errors.New("level tier conflict")

const levelTierCols = `id, kind, slug, title, threshold_coins, asset_key, asset_mime, status, created_at, updated_at`

func scanLevelTier(row rowScanner) (LevelTier, error) {
	var t LevelTier
	err := row.Scan(&t.ID, &t.Kind, &t.Slug, &t.Title, &t.ThresholdCoins, &t.AssetKey, &t.AssetMime, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func normalizeLevelTier(t *LevelTier) error {
	t.Kind = strings.ToLower(strings.TrimSpace(t.Kind))
	if t.Kind != LevelKindSender && t.Kind != LevelKindReceiver {
		return errors.New("kind must be sender or receiver")
	}
	t.Slug = strings.TrimSpace(t.Slug)
	if t.Slug == "" {
		return errors.New("slug required")
	}
	if len(t.Slug) > 32 {
		return errors.New("slug is too long")
	}
	t.Title = strings.TrimSpace(t.Title)
	if t.ThresholdCoins < 0 {
		return errors.New("threshold must be zero or more")
	}
	if t.Status != GiftStatusActive && t.Status != GiftStatusInactive {
		t.Status = GiftStatusActive
	}
	t.AssetKey = strings.TrimSpace(t.AssetKey)
	t.AssetMime = strings.TrimSpace(t.AssetMime)
	return nil
}

// CreateLevelTier inserts one rung.
func (s *Store) CreateLevelTier(ctx context.Context, t LevelTier) (LevelTier, error) {
	if err := normalizeLevelTier(&t); err != nil {
		return LevelTier{}, err
	}
	row := s.pool.QueryRow(ctx,
		`INSERT INTO level_tiers (id, kind, slug, title, threshold_coins, asset_key, asset_mime, status)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		 RETURNING `+levelTierCols,
		t.ID, t.Kind, t.Slug, t.Title, t.ThresholdCoins, t.AssetKey, t.AssetMime, t.Status)
	out, err := scanLevelTier(row)
	if _, dup := UniqueViolation(err); dup {
		return LevelTier{}, ErrLevelConflict
	}
	return out, err
}

// UpdateLevelTier patches one rung. An empty AssetKey keeps the picture.
func (s *Store) UpdateLevelTier(ctx context.Context, t LevelTier) (LevelTier, error) {
	if err := normalizeLevelTier(&t); err != nil {
		return LevelTier{}, err
	}
	row := s.pool.QueryRow(ctx,
		`UPDATE level_tiers SET
		   kind = $2, slug = $3, title = $4, threshold_coins = $5,
		   asset_key  = CASE WHEN $6 = '' THEN asset_key  ELSE $6 END,
		   asset_mime = CASE WHEN $6 = '' THEN asset_mime ELSE $7 END,
		   status = $8, updated_at = now()
		 WHERE id = $1
		 RETURNING `+levelTierCols,
		t.ID, t.Kind, t.Slug, t.Title, t.ThresholdCoins, t.AssetKey, t.AssetMime, t.Status)
	out, err := scanLevelTier(row)
	if noRows(err) {
		return LevelTier{}, ErrNotFound
	}
	if _, dup := UniqueViolation(err); dup {
		return LevelTier{}, ErrLevelConflict
	}
	return out, err
}

// GetLevelTier loads one rung.
func (s *Store) GetLevelTier(ctx context.Context, id int64) (LevelTier, error) {
	t, err := scanLevelTier(s.pool.QueryRow(ctx, `SELECT `+levelTierCols+` FROM level_tiers WHERE id = $1`, id))
	if noRows(err) {
		return LevelTier{}, ErrNotFound
	}
	return t, err
}

// DeleteLevelTier removes one rung; people on it drop to the one below.
func (s *Store) DeleteLevelTier(ctx context.Context, id int64) (LevelTier, error) {
	t, err := s.GetLevelTier(ctx, id)
	if err != nil {
		return LevelTier{}, err
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM level_tiers WHERE id = $1`, id); err != nil {
		return LevelTier{}, err
	}
	return t, nil
}

// ListLevelTiers returns one ladder ("" = both) lowest threshold first.
// Bounded: a ladder of thousands of rungs is still one small read.
func (s *Store) ListLevelTiers(ctx context.Context, kind string, status *int16) ([]LevelTier, error) {
	args := make([]any, 0, 2)
	where := make([]string, 0, 2)
	if kind = strings.TrimSpace(kind); kind != "" {
		args = append(args, kind)
		where = append(where, "kind = $"+itoa(len(args)))
	}
	if status != nil {
		args = append(args, *status)
		where = append(where, "status = $"+itoa(len(args)))
	}
	sql := `SELECT ` + levelTierCols + ` FROM level_tiers`
	if len(where) > 0 {
		sql += " WHERE " + joinAnd(where)
	}
	sql += ` ORDER BY kind, threshold_coins, id LIMIT 10000`
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LevelTier, 0, 64)
	for rows.Next() {
		t, err := scanLevelTier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GiftTotals is one user's lifetime gifting.
type GiftTotals struct {
	UserID        int64
	SentCoins     int64
	SentCount     int64
	ReceivedCoins int64
	ReceivedCount int64
}

// GiftTotalsByIDs reads lifetime totals for a page of people: one primary-key
// probe. Missing rows (never gifted) are simply absent.
func (s *Store) GiftTotalsByIDs(ctx context.Context, ids []int64) (map[int64]GiftTotals, error) {
	out := make(map[int64]GiftTotals, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, sent_coins, sent_count, received_coins, received_count
		 FROM user_gift_totals WHERE user_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t GiftTotals
		if err := rows.Scan(&t.UserID, &t.SentCoins, &t.SentCount, &t.ReceivedCoins, &t.ReceivedCount); err != nil {
			return nil, err
		}
		out[t.UserID] = t
	}
	return out, rows.Err()
}

// bumpGiftTotals is the in-transaction write behind every gift: lifetime
// totals for both sides plus the day row. Runs after the ledger insert and
// only when the gift actually applied (a replayed idem_key never gets here).
//
// Returns both sides' lifetime totals after the bump so the caller can place
// them on the level ladders without a second read. A self-gift is one row
// (Postgres refuses to upsert the same key twice in one statement).
func bumpGiftTotals(ctx context.Context, tx pgx.Tx, sender, receiver, coins int64, at time.Time) (map[int64]GiftTotals, error) {
	return BumpGiftTotals(ctx, tx, sender, receiver, coins, at)
}

// BumpGiftTotals is bumpGiftTotals for callers outside the package (the
// gifting engine runs it as a hook inside its own gift transaction).
func BumpGiftTotals(ctx context.Context, tx DB, sender, receiver, coins int64, at time.Time) (map[int64]GiftTotals, error) {
	day := at.UTC().Truncate(24 * time.Hour)
	values := `($1, $3, 1, 0, 0), ($2, 0, 0, $3, 1)`
	dayValues := `($1, $4, $3, 1, 0, 0), ($2, $4, 0, 0, $3, 1)`
	args := []any{sender, receiver, coins}
	dayArgs := []any{sender, receiver, coins, day}
	if sender == receiver {
		values = `($1, $2, 1, $2, 1)`
		dayValues = `($1, $3, $2, 1, $2, 1)`
		args = []any{sender, coins}
		dayArgs = []any{sender, coins, day}
	}
	out := make(map[int64]GiftTotals, 2)
	rows, err := tx.Query(ctx,
		`INSERT INTO user_gift_totals (user_id, sent_coins, sent_count, received_coins, received_count)
		 VALUES `+values+`
		 ON CONFLICT (user_id) DO UPDATE SET
		   sent_coins     = user_gift_totals.sent_coins     + EXCLUDED.sent_coins,
		   sent_count     = user_gift_totals.sent_count     + EXCLUDED.sent_count,
		   received_coins = user_gift_totals.received_coins + EXCLUDED.received_coins,
		   received_count = user_gift_totals.received_count + EXCLUDED.received_count,
		   updated_at     = now()
		 RETURNING user_id, sent_coins, sent_count, received_coins, received_count`,
		args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t GiftTotals
		if err := rows.Scan(&t.UserID, &t.SentCoins, &t.SentCount, &t.ReceivedCoins, &t.ReceivedCount); err != nil {
			rows.Close()
			return nil, err
		}
		out[t.UserID] = t
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO user_gift_daily (user_id, day, sent_coins, sent_count, received_coins, received_count)
		 VALUES `+dayValues+`
		 ON CONFLICT (user_id, day) DO UPDATE SET
		   sent_coins     = user_gift_daily.sent_coins     + EXCLUDED.sent_coins,
		   sent_count     = user_gift_daily.sent_count     + EXCLUDED.sent_count,
		   received_coins = user_gift_daily.received_coins + EXCLUDED.received_coins,
		   received_count = user_gift_daily.received_count + EXCLUDED.received_count`,
		dayArgs...)
	return out, err
}

// GiftDay is one UTC day of one user's gifting.
type GiftDay struct {
	Day           time.Time
	SentCoins     int64
	SentCount     int64
	ReceivedCoins int64
	ReceivedCount int64
}

// GiftDays reads a user's day rows in [from, to] (inclusive, UTC dates),
// oldest first. Bounded to a year: a wider ask is clipped, never scanned.
func (s *Store) GiftDays(ctx context.Context, userID int64, from, to time.Time) ([]GiftDay, error) {
	from = from.UTC().Truncate(24 * time.Hour)
	to = to.UTC().Truncate(24 * time.Hour)
	if to.Before(from) {
		from, to = to, from
	}
	if to.Sub(from) > 366*24*time.Hour {
		from = to.Add(-366 * 24 * time.Hour)
	}
	rows, err := s.pool.Query(ctx,
		`SELECT day, sent_coins, sent_count, received_coins, received_count
		 FROM user_gift_daily
		 WHERE user_id = $1 AND day >= $2 AND day <= $3
		 ORDER BY day`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GiftDay, 0, 64)
	for rows.Next() {
		var d GiftDay
		if err := rows.Scan(&d.Day, &d.SentCoins, &d.SentCount, &d.ReceivedCoins, &d.ReceivedCount); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LevelBoardRow is one person on the dashboard's sender / receiver board.
type LevelBoardRow struct {
	Author Author
	Totals GiftTotals
}

// LevelBoardFilter pages a board. Cursor is (coins, user_id) of the last row.
type LevelBoardFilter struct {
	Kind        string // sender | receiver
	Q           string // username / name prefix
	CursorCoins int64
	CursorUser  int64
	Limit       int
}

// LevelBoard lists people by lifetime coins given (or received), highest
// first — a keyset walk down the (coins DESC, user_id DESC) index with the
// author projection joined on. A name search narrows by prefix on the
// indexed username / full-name columns.
func (s *Store) LevelBoard(ctx context.Context, f LevelBoardFilter) ([]LevelBoardRow, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	col := "t.sent_coins"
	if f.Kind == LevelKindReceiver {
		col = "t.received_coins"
	}
	args := make([]any, 0, 4)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + itoa(len(args))
	}
	where := make([]string, 0, 3)
	where = append(where, col+" > 0")
	if f.CursorUser > 0 {
		where = append(where, "("+col+", t.user_id) < ("+arg(f.CursorCoins)+", "+arg(f.CursorUser)+")")
	}
	if q := strings.ToLower(strings.TrimSpace(f.Q)); q != "" {
		lo, hi := arg(q), arg(q+"~")
		where = append(where, "(u.username >= "+lo+" AND u.username < "+hi+
			" OR lower(coalesce(p.full_name,'')) >= "+lo+" AND lower(coalesce(p.full_name,'')) < "+hi+")")
	}
	sql := `SELECT ` + authorCols + `, t.sent_coins, t.sent_count, t.received_coins, t.received_count
	        FROM user_gift_totals t
	        JOIN users u ON u.id = t.user_id
	        LEFT JOIN profiles p ON p.user_id = u.id
	        WHERE ` + joinAnd(where) + `
	        ORDER BY ` + col + ` DESC, t.user_id DESC
	        LIMIT ` + arg(f.Limit)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LevelBoardRow, 0, f.Limit)
	for rows.Next() {
		var r LevelBoardRow
		a := &r.Author
		t := &r.Totals
		if err := rows.Scan(&a.ID, &a.Username, &a.FullName, &a.AvatarURL, &a.Verified, &a.FollowerCount, &a.Status,
			&a.FrameKey, &a.FrameMime, &a.BadgeKey, &a.BadgeMime, &a.SentCoins, &a.ReceivedCoins,
			&t.SentCoins, &t.SentCount, &t.ReceivedCoins, &t.ReceivedCount); err != nil {
			return nil, err
		}
		t.UserID = a.ID
		out = append(out, r)
	}
	return out, rows.Err()
}
