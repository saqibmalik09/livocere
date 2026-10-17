package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// LiveGift is one gift sent in a room: who, to whom, what, for how much.
type LiveGift struct {
	ID         int64
	RoomID     int64
	SenderID   int64
	ReceiverID int64
	GiftID     int64
	GiftTitle  string
	UnitCoins  int64
	Count      int
	TotalCoins int64
	Combo      int
	IdemKey    string
	CreatedAt  time.Time
	// ReceiverDiamonds is what the receiver was credited; PlatformDiamonds
	// the platform's cut. They sum to TotalCoins.
	ReceiverDiamonds int64
	PlatformDiamonds int64
}

// SendGiftInput is the money movement the service already validated.
type SendGiftInput struct {
	ID         int64 // live_gifts row id
	EntryIDs   [3]int64
	RoomID     int64
	SenderID   int64
	ReceiverID int64
	GiftID     int64
	GiftTitle  string
	UnitCoins  int64
	Count      int
	Combo      int
	IdemKey    string
	// ReceiverBps is the receiver's share in basis points (9000 = 90 %).
	ReceiverBps int
	// PlatformID receives the remainder as a ledger row; 0 = record the cut
	// on the gift row only (no account to book it to yet).
	PlatformID int64
	// RewardDay is the live-reward business day of this gift (zero: the
	// reward engine is off and nothing extra is written). RewardDirtyMask
	// marks which condition fields changed; RewardDebounce delays the
	// re-evaluation so a gift storm is one evaluation.
	RewardDay       time.Time
	RewardDirtyMask int
	RewardDebounce  time.Duration
}

// SendGiftResult is what the caller renders and broadcasts.
type SendGiftResult struct {
	Gift LiveGift
	// Sender's balance after the debit (or as it stands, on a replay).
	Sender Balance
	// Applied is false when IdemKey was already used: nothing moved.
	Applied bool
	// Totals are both sides' lifetime gifting after this gift (only when
	// Applied), so the level pictures move with the same event.
	Totals map[int64]GiftTotals
}

// ErrInsufficientFunds: the sender's coins did not cover the gift.
var ErrInsufficientFunds = errors.New("insufficient funds")

// SendGift moves the coins and writes the record in one transaction:
//
//  1. the gift row (unique on idem_key — a retried send is one gift),
//  2. the sender's debit (wallets CHECK coins >= 0 is the overdraft rule; no
//     read-then-write, so two taps racing cannot both spend the same coins),
//  3. the receiver's credit in diamonds (ReceiverBps of the total),
//  4. the platform's cut as an append-only ledger row for PlatformID. That
//     account's wallets row is deliberately not touched: every gift in the
//     world would otherwise contend on one row. Its balance is a SUM over
//     its ledger (PlatformLedgerTotals), which scales with no hot spot.
//
// Any failure rolls the whole thing back: there is no state where the record
// exists without the money moving, or the money moved without a record.
func (s *Store) SendGift(ctx context.Context, in SendGiftInput) (SendGiftResult, error) {
	total := in.UnitCoins * int64(in.Count)
	bps := in.ReceiverBps
	if bps <= 0 || bps > 10_000 {
		bps = 10_000
	}
	toReceiver := total * int64(bps) / 10_000
	toPlatform := total - toReceiver
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SendGiftResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// 1. Record. ON CONFLICT DO NOTHING makes a replayed idem_key a no-op.
	var g LiveGift
	err = tx.QueryRow(ctx,
		`INSERT INTO live_gifts (id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, receiver_diamonds, platform_diamonds)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING `+liveGiftCols,
		in.ID, in.RoomID, in.SenderID, in.ReceiverID, in.GiftID, in.GiftTitle, in.UnitCoins, in.Count, total, in.Combo, in.IdemKey, toReceiver, toPlatform,
	).Scan(&g.ID, &g.RoomID, &g.SenderID, &g.ReceiverID, &g.GiftID, &g.GiftTitle, &g.UnitCoins, &g.Count, &g.TotalCoins, &g.Combo, &g.IdemKey, &g.CreatedAt, &g.ReceiverDiamonds, &g.PlatformDiamonds)
	if noRows(err) {
		// Replay: hand back the stored gift and the balance as it stands.
		_ = tx.Rollback(ctx)
		prev, err := s.liveGiftByIdem(ctx, in.IdemKey)
		if err != nil {
			return SendGiftResult{}, err
		}
		bal, err := s.GetBalance(ctx, in.SenderID)
		if err != nil {
			return SendGiftResult{}, err
		}
		return SendGiftResult{Gift: prev, Sender: bal, Applied: false}, nil
	}
	if err != nil {
		return SendGiftResult{}, err
	}

	// 2. Sender debit — an UPDATE, never an upsert. Postgres evaluates CHECK
	// constraints on the proposed insert tuple *before* ON CONFLICT
	// arbitration, so upserting a negative delta trips CHECK (coins >= 0)
	// even when the row holds plenty. The rows are seeded first (no-op when
	// they exist) and the debit updates; an overdraft fails the CHECK on the
	// updated row, which is the one refusal we want.
	var sender Balance
	if total > 0 {
		if _, err = tx.Exec(ctx,
			`INSERT INTO wallets (user_id) VALUES ($1), ($2)
			 ON CONFLICT (user_id) DO NOTHING`,
			in.SenderID, in.ReceiverID,
		); err != nil {
			return SendGiftResult{}, err
		}
		note := giftNote(in.GiftTitle, in.Count)
		err = tx.QueryRow(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, coins, ref, peer_id, note)
			     VALUES ($1, $2, $3, $4, $5, $6, $7)
			     RETURNING user_id
			 )
			 UPDATE wallets w SET
			     coins = w.coins + $4,
			     rev = w.rev + 1,
			     updated_at = now()
			 FROM ins
			 WHERE w.user_id = ins.user_id
			 RETURNING w.coins, w.diamonds, w.beans, w.rev`,
			in.EntryIDs[0], in.SenderID, WalletGiftSent, -total, "gift:"+in.IdemKey, in.ReceiverID, note,
		).Scan(&sender.Coins, &sender.Diamonds, &sender.Beans, &sender.Rev)
		if err != nil {
			if CheckViolation(err) {
				return SendGiftResult{}, ErrInsufficientFunds
			}
			return SendGiftResult{}, err
		}

		// 3. Receiver credit (diamonds, their share).
		if toReceiver > 0 {
			if _, err = tx.Exec(ctx,
				`WITH ins AS (
				     INSERT INTO wallet_entries (id, user_id, kind, diamonds, ref, peer_id, note)
				     VALUES ($1, $2, $3, $4, $5, $6, $7)
				     RETURNING user_id
				 )
				 UPDATE wallets w SET
				     diamonds = w.diamonds + $4,
				     rev = w.rev + 1,
				     updated_at = now()
				 FROM ins
				 WHERE w.user_id = ins.user_id`,
				in.EntryIDs[1], in.ReceiverID, WalletGiftReceived, toReceiver, "giftr:"+in.IdemKey, in.SenderID, note,
			); err != nil {
				return SendGiftResult{}, err
			}
		}
		// 4. Platform cut: ledger only (append), no wallets row.
		if toPlatform > 0 && in.PlatformID > 0 {
			if _, err = tx.Exec(ctx,
				`INSERT INTO wallet_entries (id, user_id, kind, diamonds, ref, peer_id, note)
				 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				in.EntryIDs[2], in.PlatformID, WalletPlatformCut, toPlatform, "giftp:"+in.IdemKey, in.SenderID, note,
			); err != nil {
				return SendGiftResult{}, err
			}
		}
	} else {
		if sender, err = s.balanceTx(ctx, tx, in.SenderID); err != nil {
			return SendGiftResult{}, err
		}
	}

	// 5. Lifetime + day totals for both sides: the level ladders read these.
	totals, err := bumpGiftTotals(ctx, tx, in.SenderID, in.ReceiverID, total, g.CreatedAt)
	if err != nil {
		return SendGiftResult{}, err
	}

	// 6. Live-reward gift conditions: the day cache and the dirty marker ride
	// the same transaction so a gift can never be counted without being
	// paid, or paid without the reward engine hearing about it. RewardDay is
	// the business-calendar day supplied by the caller; zero = not enabled.
	if !in.RewardDay.IsZero() && total > 0 {
		if err := BumpRewardGiftMetrics(ctx, tx, in.SenderID, in.ReceiverID, total, toReceiver, in.RewardDay); err != nil {
			return SendGiftResult{}, err
		}
		if in.RewardDirtyMask != 0 {
			// Each party is woken only for the side of the gift that can
			// change its own conditions (receiver: received bits; sender:
			// sent bits), so a gift to a host does not re-evaluate the viewer.
			for uid, mask := range RewardDirtyParties(in.ReceiverID, in.SenderID, in.RewardDirtyMask) {
				if err := MarkRewardDirty(ctx, tx, uid, mask, in.RewardDebounce); err != nil {
					return SendGiftResult{}, err
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SendGiftResult{}, err
	}
	return SendGiftResult{Gift: g, Sender: sender, Applied: true, Totals: totals}, nil
}

func (s *Store) balanceTx(ctx context.Context, tx pgx.Tx, userID int64) (Balance, error) {
	var b Balance
	err := tx.QueryRow(ctx,
		`SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0), coalesce(w.rev,0)
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id WHERE u.id = $1`, userID,
	).Scan(&b.Coins, &b.Diamonds, &b.Beans, &b.Rev)
	return b, err
}

func (s *Store) liveGiftByIdem(ctx context.Context, idem string) (LiveGift, error) {
	return scanLiveGift(s.pool.QueryRow(ctx,
		`SELECT `+liveGiftCols+` FROM live_gifts WHERE idem_key = $1`, idem))
}

const liveGiftCols = `id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, created_at, receiver_diamonds, platform_diamonds`

func scanLiveGift(row rowScanner) (LiveGift, error) {
	var g LiveGift
	err := row.Scan(&g.ID, &g.RoomID, &g.SenderID, &g.ReceiverID, &g.GiftID, &g.GiftTitle, &g.UnitCoins, &g.Count, &g.TotalCoins, &g.Combo, &g.IdemKey, &g.CreatedAt, &g.ReceiverDiamonds, &g.PlatformDiamonds)
	if noRows(err) {
		return LiveGift{}, ErrNotFound
	}
	return g, err
}

// LiveGiftFilter is a keyset page over the gift ledger. Newest first.
type LiveGiftFilter struct {
	RoomID     int64 // 0 = any
	SenderID   int64 // 0 = any
	ReceiverID int64 // 0 = any
	BeforeID   int64 // keyset cursor: rows with id < BeforeID
	Limit      int
}

// ListLiveGifts pages the ledger newest first. Every filter is an indexed
// prefix (room, sender, receiver, or the global created index).
func (s *Store) ListLiveGifts(ctx context.Context, f LiveGiftFilter) ([]LiveGift, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	args := make([]any, 0, 5)
	where := make([]string, 0, 4)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + itoa(len(args))
	}
	if f.RoomID > 0 {
		where = append(where, "room_id = "+arg(f.RoomID))
	}
	if f.SenderID > 0 {
		where = append(where, "sender_id = "+arg(f.SenderID))
	}
	if f.ReceiverID > 0 {
		where = append(where, "receiver_id = "+arg(f.ReceiverID))
	}
	if f.BeforeID > 0 {
		where = append(where, "id < "+arg(f.BeforeID))
	}
	sql := `SELECT ` + liveGiftCols + ` FROM live_gifts`
	if len(where) > 0 {
		sql += " WHERE " + joinAnd(where)
	}
	sql += " ORDER BY id DESC LIMIT " + arg(f.Limit)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LiveGift, 0, f.Limit)
	for rows.Next() {
		g, err := scanLiveGift(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// LiveGiftTotals sums what a user received / sent, for the statement header.
type LiveGiftTotals struct {
	ReceivedCoins    int64
	ReceivedDiamonds int64
	ReceivedCount    int64
	SentCoins        int64
	SentCount        int64
}

// UserGiftTotals is two indexed aggregates.
func (s *Store) UserGiftTotals(ctx context.Context, userID int64) (LiveGiftTotals, error) {
	var t LiveGiftTotals
	err := s.pool.QueryRow(ctx,
		`SELECT
		   (SELECT coalesce(sum(total_coins),0) FROM live_gifts WHERE receiver_id = $1),
		   (SELECT coalesce(sum(receiver_diamonds),0) FROM live_gifts WHERE receiver_id = $1),
		   (SELECT count(*) FROM live_gifts WHERE receiver_id = $1),
		   (SELECT coalesce(sum(total_coins),0) FROM live_gifts WHERE sender_id = $1),
		   (SELECT count(*) FROM live_gifts WHERE sender_id = $1)`, userID,
	).Scan(&t.ReceivedCoins, &t.ReceivedDiamonds, &t.ReceivedCount, &t.SentCoins, &t.SentCount)
	return t, err
}

// LiveRoomGiftDiamonds sums the diamonds credited for one room's gifts — the
// broadcast service's in-memory 💎 counter seed on reload when the legacy
// gift path (no engine) is active. Indexed by room_id.
func (s *Store) LiveRoomGiftDiamonds(ctx context.Context, roomID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(receiver_diamonds),0) FROM live_gifts WHERE room_id = $1`, roomID).Scan(&n)
	return n, err
}

// PlatformGiftTotals is the platform's take: sum of every cut ever booked
// plus the count of gifts it came from. One aggregate over an indexed table;
// the dashboard reads it, no request path does.
type PlatformGiftTotals struct {
	Diamonds int64
	Coins    int64
	Gifts    int64
}

// PlatformGiftTotals sums the platform cut over the whole ledger.
func (s *Store) PlatformGiftTotals(ctx context.Context) (PlatformGiftTotals, error) {
	var t PlatformGiftTotals
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(platform_diamonds),0), coalesce(sum(total_coins),0), count(*) FROM live_gifts`,
	).Scan(&t.Diamonds, &t.Coins, &t.Gifts)
	return t, err
}

// FirstUserWithRole finds the lowest user id holding a role slug (the
// default owner of the platform cut when none is configured). 0 when nobody.
// Resolves current slug and any role_aliases entry.
func (s *Store) FirstUserWithRole(ctx context.Context, slug string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`SELECT ur.user_id
		 FROM user_roles ur
		 JOIN roles r ON r.id = ur.role_id
		 WHERE (r.slug = $1 OR EXISTS (
		     SELECT 1 FROM role_aliases a WHERE a.role_id = r.id AND a.slug = $1
		 ))
		   AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 ORDER BY ur.user_id LIMIT 1`, slug,
	).Scan(&id)
	if noRows(err) {
		// Memberships are the live grant path for non-default roles.
		err = s.pool.QueryRow(ctx,
			`SELECT m.user_id
			 FROM memberships m
			 JOIN roles r ON r.id = m.role_id
			 WHERE m.status IN (2, 3)
			   AND (r.slug = $1 OR EXISTS (
			       SELECT 1 FROM role_aliases a WHERE a.role_id = r.id AND a.slug = $1
			   ))
			 ORDER BY m.user_id LIMIT 1`, slug,
		).Scan(&id)
		if noRows(err) {
			return 0, nil
		}
	}
	return id, err
}

func joinAnd(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " AND "
		}
		out += p
	}
	return out
}

// giftNote is the ledger label for a gift move: "Rose ×3" / "Rose".
func giftNote(title string, count int) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Gift"
	}
	if count > 1 {
		return title + " ×" + strconv.Itoa(count)
	}
	return title
}
