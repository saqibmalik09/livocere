package store

import (
	"context"
	"errors"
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
}

// SendGiftInput is the money movement the service already validated.
type SendGiftInput struct {
	ID         int64 // live_gifts row id
	EntryIDs   [2]int64
	RoomID     int64
	SenderID   int64
	ReceiverID int64
	GiftID     int64
	GiftTitle  string
	UnitCoins  int64
	Count      int
	Combo      int
	IdemKey    string
}

// SendGiftResult is what the caller renders and broadcasts.
type SendGiftResult struct {
	Gift LiveGift
	// Sender's balance after the debit (or as it stands, on a replay).
	Sender Balance
	// Applied is false when IdemKey was already used: nothing moved.
	Applied bool
}

// ErrInsufficientFunds: the sender's coins did not cover the gift.
var ErrInsufficientFunds = errors.New("insufficient funds")

// SendGift moves the coins and writes the record in one transaction:
//
//  1. the gift row (unique on idem_key — a retried send is one gift),
//  2. the sender's debit (wallets CHECK coins >= 0 is the overdraft rule; no
//     read-then-write, so two taps racing cannot both spend the same coins),
//  3. the receiver's credit in diamonds (100 % to the receiver for now; a
//     platform cut is a second entry here when policy lands).
//
// Any failure rolls the whole thing back: there is no state where the record
// exists without the money moving, or the money moved without a record.
func (s *Store) SendGift(ctx context.Context, in SendGiftInput) (SendGiftResult, error) {
	total := in.UnitCoins * int64(in.Count)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SendGiftResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// 1. Record. ON CONFLICT DO NOTHING makes a replayed idem_key a no-op.
	var g LiveGift
	err = tx.QueryRow(ctx,
		`INSERT INTO live_gifts (id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, created_at`,
		in.ID, in.RoomID, in.SenderID, in.ReceiverID, in.GiftID, in.GiftTitle, in.UnitCoins, in.Count, total, in.Combo, in.IdemKey,
	).Scan(&g.ID, &g.RoomID, &g.SenderID, &g.ReceiverID, &g.GiftID, &g.GiftTitle, &g.UnitCoins, &g.Count, &g.TotalCoins, &g.Combo, &g.IdemKey, &g.CreatedAt)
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

	// 2. Sender debit. A missing wallet row inserts at -total and fails the
	// CHECK the same way an overdraft does.
	var sender Balance
	if total > 0 {
		err = tx.QueryRow(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, coins, ref)
			     VALUES ($1, $2, $3, $4, $5)
			     RETURNING user_id
			 )
			 INSERT INTO wallets (user_id, coins)
			 SELECT $2, $4 FROM ins
			 ON CONFLICT (user_id) DO UPDATE SET
			     coins = wallets.coins + EXCLUDED.coins,
			     rev = wallets.rev + 1,
			     updated_at = now()
			 RETURNING coins, diamonds, beans, rev`,
			in.EntryIDs[0], in.SenderID, WalletGiftSent, -total, "gift:"+in.IdemKey,
		).Scan(&sender.Coins, &sender.Diamonds, &sender.Beans, &sender.Rev)
		if err != nil {
			if CheckViolation(err) {
				return SendGiftResult{}, ErrInsufficientFunds
			}
			return SendGiftResult{}, err
		}

		// 3. Receiver credit (diamonds).
		if _, err = tx.Exec(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, diamonds, ref)
			     VALUES ($1, $2, $3, $4, $5)
			     RETURNING user_id
			 )
			 INSERT INTO wallets (user_id, diamonds)
			 SELECT $2, $4 FROM ins
			 ON CONFLICT (user_id) DO UPDATE SET
			     diamonds = wallets.diamonds + EXCLUDED.diamonds,
			     rev = wallets.rev + 1,
			     updated_at = now()`,
			in.EntryIDs[1], in.ReceiverID, WalletGiftReceived, total, "giftr:"+in.IdemKey,
		); err != nil {
			return SendGiftResult{}, err
		}
	} else {
		if sender, err = s.balanceTx(ctx, tx, in.SenderID); err != nil {
			return SendGiftResult{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return SendGiftResult{}, err
	}
	return SendGiftResult{Gift: g, Sender: sender, Applied: true}, nil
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

const liveGiftCols = `id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo, idem_key, created_at`

func scanLiveGift(row rowScanner) (LiveGift, error) {
	var g LiveGift
	err := row.Scan(&g.ID, &g.RoomID, &g.SenderID, &g.ReceiverID, &g.GiftID, &g.GiftTitle, &g.UnitCoins, &g.Count, &g.TotalCoins, &g.Combo, &g.IdemKey, &g.CreatedAt)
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
	ReceivedCoins int64
	ReceivedCount int64
	SentCoins     int64
	SentCount     int64
}

// UserGiftTotals is two indexed aggregates.
func (s *Store) UserGiftTotals(ctx context.Context, userID int64) (LiveGiftTotals, error) {
	var t LiveGiftTotals
	err := s.pool.QueryRow(ctx,
		`SELECT
		   (SELECT coalesce(sum(total_coins),0) FROM live_gifts WHERE receiver_id = $1),
		   (SELECT count(*) FROM live_gifts WHERE receiver_id = $1),
		   (SELECT coalesce(sum(total_coins),0) FROM live_gifts WHERE sender_id = $1),
		   (SELECT count(*) FROM live_gifts WHERE sender_id = $1)`, userID,
	).Scan(&t.ReceivedCoins, &t.ReceivedCount, &t.SentCoins, &t.SentCount)
	return t, err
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
