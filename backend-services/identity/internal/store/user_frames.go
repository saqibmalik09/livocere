package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ItemPrice is one buyable duration package of a store item: "7 days for 500".
type ItemPrice struct {
	ID        int64 `json:"id,string"`
	ItemID    int64 `json:"item_id,string"`
	Days      int   `json:"days"` // 0 = permanent
	CoinPrice int64 `json:"coin_price"`
	SortOrder int   `json:"sort_order"`
}

// ReplaceItemPrices swaps an item's package list for the given one (the admin
// form always submits the full set). IDs come from the caller's id source.
func (s *Store) ReplaceItemPrices(ctx context.Context, itemID int64, prices []ItemPrice) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `DELETE FROM store_item_prices WHERE item_id = $1`, itemID); err != nil {
		return err
	}
	for i, p := range prices {
		if p.Days < 0 || p.CoinPrice < 0 {
			return errors.New("packages cannot be negative")
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO store_item_prices (id, item_id, days, coin_price, sort_order)
			 VALUES ($1, $2, $3, $4, $5)`,
			p.ID, itemID, p.Days, p.CoinPrice, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// PricesByItems loads every package of a page of items in one read.
func (s *Store) PricesByItems(ctx context.Context, itemIDs []int64) (map[int64][]ItemPrice, error) {
	out := make(map[int64][]ItemPrice, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, item_id, days, coin_price, sort_order FROM store_item_prices
		 WHERE item_id = ANY($1) ORDER BY item_id, sort_order, days`, itemIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p ItemPrice
		if err := rows.Scan(&p.ID, &p.ItemID, &p.Days, &p.CoinPrice, &p.SortOrder); err != nil {
			return nil, err
		}
		out[p.ItemID] = append(out[p.ItemID], p)
	}
	return out, rows.Err()
}

// UserFrame is one owned frame: bought or granted, active or parked, and —
// once expires_at passes — expired. Item fields are joined for rendering.
type UserFrame struct {
	ID     int64 `json:"id,string"`
	UserID int64 `json:"user_id,string"`
	ItemID int64 `json:"item_id,string"`
	// Kind mirrors the item's kind (frame · badge · entrance): the active-slot
	// rule is per kind, and every people query filters on it.
	Kind      string     `json:"kind"`
	Source    string     `json:"source"`
	PricePaid int64      `json:"price_paid"`
	Days      int        `json:"days"`
	Active    bool       `json:"active"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	// Joined from store_items.
	ItemTitle  string `json:"item_title"`
	PreviewKey string `json:"preview_key"`
	AssetKey   string `json:"asset_key"`
	AssetMime  string `json:"asset_mime"`
	// Joined for the admin log.
	Username      string `json:"username,omitempty"`
	FullName      string `json:"full_name,omitempty"`
	CategoryID    int64  `json:"category_id,string,omitempty"`
	CategoryTitle string `json:"category_title,omitempty"`
}

// Expired is a read-time judgement; nothing runs a clock over the table.
func (f UserFrame) Expired(now time.Time) bool {
	return f.ExpiresAt != nil && f.ExpiresAt.Before(now)
}

const userFrameCols = `f.id, f.user_id, f.item_id, f.kind, f.source, f.price_paid, f.days, f.active, f.expires_at, f.created_at,
	i.title, i.preview_key, i.asset_key, i.asset_mime`

func scanUserFrame(row rowScanner) (UserFrame, error) {
	var f UserFrame
	err := row.Scan(&f.ID, &f.UserID, &f.ItemID, &f.Kind, &f.Source, &f.PricePaid, &f.Days, &f.Active, &f.ExpiresAt, &f.CreatedAt,
		&f.ItemTitle, &f.PreviewKey, &f.AssetKey, &f.AssetMime)
	return f, err
}

// PurchaseFrameInput is a validated frame purchase about to move money.
type PurchaseFrameInput struct {
	ID         int64 // user_frames row id
	EntryIDs   [2]int64
	UserID     int64
	ItemID     int64
	PriceID    int64
	IdemKey    string
	PlatformID int64 // receives the coins as an append-only ledger row; 0 = log only
}

// PurchaseFrameResult is what the buyer renders.
type PurchaseFrameResult struct {
	Frame   UserFrame
	Balance Balance
	Applied bool
}

// ErrFrameUnavailable: the item or package is gone or inactive.
var ErrFrameUnavailable = errors.New("frame unavailable")

// PurchaseFrame moves the coins and hands over the frame in one transaction:
//
//  1. load the item + chosen package FOR SHARE (active frame items only),
//  2. insert the ownership row (unique idem_key — a retried buy is one buy),
//  3. debit the buyer (wallets CHECK coins >= 0 is the overdraft rule),
//  4. book the coins to the platform account as an append-only ledger row —
//     same shape as the gift cut, so the administrator's take is one SUM,
//  5. take the active slot: the previous active frame is parked, still owned.
func (s *Store) PurchaseFrame(ctx context.Context, in PurchaseFrameInput) (PurchaseFrameResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PurchaseFrameResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var days int
	var price int64
	var status int16
	var kind, itemTitle string
	err = tx.QueryRow(ctx,
		`SELECT p.days, p.coin_price, i.status, i.kind, coalesce(i.title,'')
		 FROM store_item_prices p JOIN store_items i ON i.id = p.item_id
		 WHERE p.id = $1 AND p.item_id = $2`, in.PriceID, in.ItemID,
	).Scan(&days, &price, &status, &kind, &itemTitle)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && status != GiftStatusActive) {
		return PurchaseFrameResult{}, ErrFrameUnavailable
	}
	if err != nil {
		return PurchaseFrameResult{}, err
	}

	// Ownership row first: a replayed idem_key short-circuits before money.
	var frameID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO user_frames (id, user_id, item_id, kind, source, price_paid, days, active, expires_at, idem_key)
		 VALUES ($1, $2, $3, $4, 'purchase', $5, $6, FALSE,
		         CASE WHEN $6::int > 0 THEN now() + make_interval(days => $6::int) END, $7)
		 ON CONFLICT (idem_key) WHERE idem_key <> '' DO NOTHING
		 RETURNING id`,
		in.ID, in.UserID, in.ItemID, kind, price, days, in.IdemKey,
	).Scan(&frameID)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		prev, perr := s.frameByIdem(ctx, in.IdemKey)
		if perr != nil {
			return PurchaseFrameResult{}, perr
		}
		bal, berr := s.GetBalance(ctx, in.UserID)
		if berr != nil {
			return PurchaseFrameResult{}, berr
		}
		return PurchaseFrameResult{Frame: prev, Balance: bal, Applied: false}, nil
	}
	if err != nil {
		return PurchaseFrameResult{}, err
	}

	var bal Balance
	if price > 0 {
		if _, err = tx.Exec(ctx,
			`INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, in.UserID); err != nil {
			return PurchaseFrameResult{}, err
		}
		note := "Store: " + itemTitle
		if itemTitle == "" {
			note = "Store purchase"
		}
		err = tx.QueryRow(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, coins, ref, note)
			     VALUES ($1, $2, $3, $4, $5, $6)
			     RETURNING user_id
			 )
			 UPDATE wallets w SET coins = w.coins + $4, rev = w.rev + 1, updated_at = now()
			 FROM ins WHERE w.user_id = ins.user_id
			 RETURNING w.coins, w.diamonds, w.beans, w.rev`,
			in.EntryIDs[0], in.UserID, WalletFramePurchase, -price, "frame:"+in.IdemKey, note,
		).Scan(&bal.Coins, &bal.Diamonds, &bal.Beans, &bal.Rev)
		if err != nil {
			if CheckViolation(err) {
				return PurchaseFrameResult{}, ErrInsufficientFunds
			}
			return PurchaseFrameResult{}, err
		}
		if in.PlatformID > 0 {
			if _, err = tx.Exec(ctx,
				`INSERT INTO wallet_entries (id, user_id, kind, coins, ref, peer_id, note)
				 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				in.EntryIDs[1], in.PlatformID, WalletPlatformCut, price, "framep:"+in.IdemKey, in.UserID, note,
			); err != nil {
				return PurchaseFrameResult{}, err
			}
		}
	} else if bal, err = s.balanceTx(ctx, tx, in.UserID); err != nil {
		return PurchaseFrameResult{}, err
	}

	// The new item takes its kind's active slot; the old one of the SAME kind
	// parks, still owned. A frame purchase never takes a badge off.
	if _, err = tx.Exec(ctx,
		`UPDATE user_frames SET active = FALSE WHERE user_id = $1 AND kind = $2 AND active AND id <> $3`,
		in.UserID, kind, frameID); err != nil {
		return PurchaseFrameResult{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE user_frames SET active = TRUE WHERE id = $1`, frameID); err != nil {
		return PurchaseFrameResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PurchaseFrameResult{}, err
	}
	f, err := s.GetUserFrame(ctx, frameID)
	if err != nil {
		return PurchaseFrameResult{}, err
	}
	return PurchaseFrameResult{Frame: f, Balance: bal, Applied: true}, nil
}

// GrantFrameInput is a free My Bag grant (dashboard, signup pack, or role pack).
type GrantFrameInput struct {
	ID      int64
	UserID  int64
	ItemID  int64
	Days    int
	Source  string // admin · signup · role
	IdemKey string
}

// GrantFrame is the dashboard assigning a frame: no money moves, the grant
// takes the active slot so the user wears it at once.
func (s *Store) GrantFrame(ctx context.Context, id, userID, itemID int64, days int) (UserFrame, error) {
	return s.GrantFrameSourced(ctx, GrantFrameInput{
		ID: id, UserID: userID, ItemID: itemID, Days: days, Source: "admin",
	})
}

// GrantFrameSourced is GrantFrame with a source and optional idem_key. A
// matching idem_key is a no-op that returns the existing row.
func (s *Store) GrantFrameSourced(ctx context.Context, in GrantFrameInput) (UserFrame, error) {
	if in.Days < 0 {
		in.Days = 0
	}
	if in.Days > 3650 {
		in.Days = 3650
	}
	src := strings.TrimSpace(in.Source)
	if src == "" {
		src = "admin"
	}
	var kind string
	err := s.pool.QueryRow(ctx, `SELECT kind FROM store_items WHERE id = $1`, in.ItemID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserFrame{}, ErrFrameUnavailable
	}
	if err != nil {
		return UserFrame{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserFrame{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var frameID int64
	if err = tx.QueryRow(ctx,
		`INSERT INTO user_frames (id, user_id, item_id, kind, source, price_paid, days, active, expires_at, idem_key)
		 VALUES ($1, $2, $3, $4, $5, 0, $6, FALSE,
		         CASE WHEN $6::int > 0 THEN now() + make_interval(days => $6::int) END, $7)
		 RETURNING id`,
		in.ID, in.UserID, in.ItemID, kind, src, in.Days, in.IdemKey,
	).Scan(&frameID); err != nil {
		if _, ok := UniqueViolation(err); ok && in.IdemKey != "" {
			return s.frameByIdem(ctx, in.IdemKey)
		}
		return UserFrame{}, err
	}
	if _, err = tx.Exec(ctx,
		`UPDATE user_frames SET active = FALSE WHERE user_id = $1 AND kind = $2 AND active AND id <> $3`,
		in.UserID, kind, frameID); err != nil {
		return UserFrame{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE user_frames SET active = TRUE WHERE id = $1`, frameID); err != nil {
		return UserFrame{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserFrame{}, err
	}
	return s.GetUserFrame(ctx, frameID)
}

// ActivateFrame parks whatever is active and activates one owned, unexpired
// frame. ErrNotFound: not theirs; ErrFrameUnavailable: expired.
func (s *Store) ActivateFrame(ctx context.Context, userID, frameID int64) (UserFrame, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return UserFrame{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var expires *time.Time
	var kind string
	err = tx.QueryRow(ctx,
		`SELECT expires_at, kind FROM user_frames WHERE id = $1 AND user_id = $2 FOR UPDATE`,
		frameID, userID).Scan(&expires, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserFrame{}, ErrNotFound
	}
	if err != nil {
		return UserFrame{}, err
	}
	if expires != nil && expires.Before(time.Now()) {
		return UserFrame{}, ErrFrameUnavailable
	}
	if _, err = tx.Exec(ctx,
		`UPDATE user_frames SET active = FALSE WHERE user_id = $1 AND kind = $2 AND active AND id <> $3`,
		userID, kind, frameID); err != nil {
		return UserFrame{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE user_frames SET active = TRUE WHERE id = $1`, frameID); err != nil {
		return UserFrame{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return UserFrame{}, err
	}
	return s.GetUserFrame(ctx, frameID)
}

// DeactivateFrame takes one owned item off (frame, badge, entrance, …)
// without giving it up — it moves to "owned · not active". ErrNotFound if
// it is not theirs.
func (s *Store) DeactivateFrame(ctx context.Context, userID, frameID int64) (UserFrame, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE user_frames SET active = FALSE WHERE id = $1 AND user_id = $2`, frameID, userID)
	if err != nil {
		return UserFrame{}, err
	}
	if tag.RowsAffected() == 0 {
		return UserFrame{}, ErrNotFound
	}
	return s.GetUserFrame(ctx, frameID)
}

// GetUserFrame loads one owned frame with its item joined.
func (s *Store) GetUserFrame(ctx context.Context, id int64) (UserFrame, error) {
	f, err := scanUserFrame(s.pool.QueryRow(ctx,
		`SELECT `+userFrameCols+` FROM user_frames f JOIN store_items i ON i.id = f.item_id WHERE f.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return UserFrame{}, ErrNotFound
	}
	return f, err
}

func (s *Store) frameByIdem(ctx context.Context, idem string) (UserFrame, error) {
	f, err := scanUserFrame(s.pool.QueryRow(ctx,
		`SELECT `+userFrameCols+` FROM user_frames f JOIN store_items i ON i.id = f.item_id WHERE f.idem_key = $1`, idem))
	if errors.Is(err, pgx.ErrNoRows) {
		return UserFrame{}, ErrNotFound
	}
	return f, err
}

// MyFrames lists a user's frames newest first, active first, expired last —
// exactly the order the "my frames" sheet renders. Bounded.
func (s *Store) MyFrames(ctx context.Context, userID int64) ([]UserFrame, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+userFrameCols+`, i.category_id
		 FROM user_frames f JOIN store_items i ON i.id = f.item_id
		 WHERE f.user_id = $1
		 ORDER BY f.active DESC, (f.expires_at IS NOT NULL AND f.expires_at < now()), f.created_at DESC
		 LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserFrame, 0, 8)
	for rows.Next() {
		var f UserFrame
		if err := rows.Scan(&f.ID, &f.UserID, &f.ItemID, &f.Kind, &f.Source, &f.PricePaid, &f.Days, &f.Active, &f.ExpiresAt, &f.CreatedAt,
			&f.ItemTitle, &f.PreviewKey, &f.AssetKey, &f.AssetMime, &f.CategoryID); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FrameBrief is what an avatar (or a room) needs to render one worn item.
type FrameBrief struct {
	Kind      string
	AssetKey  string
	AssetMime string
	// DurationMs / SoundKey / SoundMime matter to entrances: how long the
	// effect holds the room (0 = app default) and what it sounds like.
	DurationMs int
	SoundKey   string
	SoundMime  string
}

// ActiveItems answers "what is each of these people wearing" — every active,
// unexpired kind (frame, badge, entrance) — for a page of user ids in one
// indexed read. Keyed userID → kind → brief.
func (s *Store) ActiveItems(ctx context.Context, ids []int64) (map[int64]map[string]FrameBrief, error) {
	out := make(map[int64]map[string]FrameBrief, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT f.user_id, f.kind, i.asset_key, i.asset_mime, i.duration_ms, i.sound_key, i.sound_mime
		 FROM user_frames f JOIN store_items i ON i.id = f.item_id
		 WHERE f.user_id = ANY($1) AND f.active
		   AND (f.expires_at IS NULL OR f.expires_at > now())`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var b FrameBrief
		if err := rows.Scan(&id, &b.Kind, &b.AssetKey, &b.AssetMime, &b.DurationMs, &b.SoundKey, &b.SoundMime); err != nil {
			return nil, err
		}
		m := out[id]
		if m == nil {
			m = make(map[string]FrameBrief, 3)
			out[id] = m
		}
		m[b.Kind] = b
	}
	return out, rows.Err()
}

// FramePurchaseFilter pages the dashboard log. Newest first; category/kind
// narrow the shop mix so frames are not dumped in with badges.
type FramePurchaseFilter struct {
	Q          string // username / full name prefix
	Kind       string
	CategoryID int64
	BeforeID   int64
	Limit      int
}

// ListFramePurchases is the dashboard's log: who holds what, since when, for
// how much, until when — purchases and admin grants alike.
func (s *Store) ListFramePurchases(ctx context.Context, f FramePurchaseFilter) ([]UserFrame, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	args := make([]any, 0, 6)
	where := make([]string, 0, 4)
	if q := strings.TrimSpace(f.Q); q != "" {
		args = append(args, strings.ToLower(q)+"%")
		n := strconv.Itoa(len(args))
		where = append(where, "(lower(u.username) LIKE $"+n+" OR lower(coalesce(p.full_name,'')) LIKE $"+n+")")
	}
	if k := strings.ToLower(strings.TrimSpace(f.Kind)); k != "" {
		args = append(args, k)
		where = append(where, "f.kind = $"+strconv.Itoa(len(args)))
	}
	if f.CategoryID > 0 {
		args = append(args, f.CategoryID)
		n := strconv.Itoa(len(args))
		where = append(where, `(i.category_id = $`+n+` OR i.category_id IN (
			SELECT id FROM store_categories WHERE parent_id = $`+n+`))`)
	}
	if f.BeforeID > 0 {
		args = append(args, f.BeforeID)
		where = append(where, "f.id < $"+strconv.Itoa(len(args)))
	}
	sql := `SELECT ` + userFrameCols + `, u.username, coalesce(p.full_name,''),
	               i.category_id,
	               CASE WHEN parent.title IS NULL OR parent.title = '' THEN c.title
	                    ELSE parent.title || ' / ' || c.title END
	        FROM user_frames f
	        JOIN store_items i ON i.id = f.item_id
	        JOIN store_categories c ON c.id = i.category_id
	        LEFT JOIN store_categories parent ON parent.id = c.parent_id
	        JOIN users u ON u.id = f.user_id
	        LEFT JOIN profiles p ON p.user_id = u.id`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, f.Limit)
	sql += " ORDER BY f.id DESC LIMIT $" + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserFrame, 0, f.Limit)
	for rows.Next() {
		var row UserFrame
		if err := rows.Scan(&row.ID, &row.UserID, &row.ItemID, &row.Kind, &row.Source, &row.PricePaid, &row.Days, &row.Active, &row.ExpiresAt, &row.CreatedAt,
			&row.ItemTitle, &row.PreviewKey, &row.AssetKey, &row.AssetMime, &row.Username, &row.FullName,
			&row.CategoryID, &row.CategoryTitle); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ExpireUserFrameNow ends a grant immediately: it stays on the log as expired
// and is taken off the wear slot.
func (s *Store) ExpireUserFrameNow(ctx context.Context, id int64) (UserFrame, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE user_frames
		 SET expires_at = now(), active = FALSE
		 WHERE id = $1 AND (expires_at IS NULL OR expires_at > now())`, id)
	if err != nil {
		return UserFrame{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.GetUserFrame(ctx, id); err != nil {
			return UserFrame{}, err
		}
		return UserFrame{}, ErrFrameUnavailable
	}
	return s.GetUserFrame(ctx, id)
}

// RevokeUserFrame removes the grant entirely. Coins already paid stay paid.
func (s *Store) RevokeUserFrame(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE user_frames SET active = FALSE WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err = tx.Exec(ctx, `DELETE FROM user_frames WHERE id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ = pgx.ErrNoRows
