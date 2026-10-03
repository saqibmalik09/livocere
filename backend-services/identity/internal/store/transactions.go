package store

import (
	"context"
	"time"
)

// Statement reads for one account over a [from, to) window. Every query is
// bounded by the user's own index prefix plus the time range; nothing here
// scans another account's rows or pages by OFFSET.

// KindTotal is one ledger category summed over the window.
type KindTotal struct {
	Kind     int16
	Count    int64
	Coins    int64 // signed sum of coin deltas
	Diamonds int64 // signed sum of diamond deltas
	Beans    int64
}

// DayTotal is one UTC day of the window: what left as coins and what landed
// as diamonds.
type DayTotal struct {
	Day              string // YYYY-MM-DD
	Count            int64
	SpentCoins       int64 // magnitude of negative coin deltas
	EarnedCoins      int64 // positive coin deltas (top-ups, wins, adjustments)
	EarnedDiamonds   int64 // positive diamond deltas
	WithdrawDiamonds int64 // magnitude of negative diamond deltas
}

// LedgerTotals sums wallet_entries by kind for the window.
func (s *Store) LedgerTotals(ctx context.Context, userID int64, from, to time.Time) ([]KindTotal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT kind, count(*), coalesce(sum(coins),0), coalesce(sum(diamonds),0), coalesce(sum(beans),0)
		 FROM wallet_entries
		 WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
		 GROUP BY kind ORDER BY kind`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KindTotal, 0, 8)
	for rows.Next() {
		var t KindTotal
		if err := rows.Scan(&t.Kind, &t.Count, &t.Coins, &t.Diamonds, &t.Beans); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// LedgerDays sums the window per UTC day, newest first. Capped by the caller's
// range validation (≤ 1 year), so at most 366 rows.
func (s *Store) LedgerDays(ctx context.Context, userID int64, from, to time.Time) ([]DayTotal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT to_char(date_trunc('day', created_at AT TIME ZONE 'UTC'), 'YYYY-MM-DD') AS day,
		        count(*),
		        coalesce(sum(CASE WHEN coins < 0 THEN -coins ELSE 0 END),0),
		        coalesce(sum(CASE WHEN coins > 0 THEN coins ELSE 0 END),0),
		        coalesce(sum(CASE WHEN diamonds > 0 THEN diamonds ELSE 0 END),0),
		        coalesce(sum(CASE WHEN diamonds < 0 THEN -diamonds ELSE 0 END),0)
		 FROM wallet_entries
		 WHERE user_id = $1 AND created_at >= $2 AND created_at < $3
		 GROUP BY 1 ORDER BY 1 DESC`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DayTotal, 0, 31)
	for rows.Next() {
		var d DayTotal
		if err := rows.Scan(&d.Day, &d.Count, &d.SpentCoins, &d.EarnedCoins, &d.EarnedDiamonds, &d.WithdrawDiamonds); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// LedgerEntryRow is one ledger line for the statement's detail lists.
type LedgerEntryRow struct {
	ID        int64
	Kind      int16
	Coins     int64
	Diamonds  int64
	Beans     int64
	Ref       string
	PeerID    int64 // 0 = none
	ActorID   int64 // 0 = the owner
	Note      string
	CreatedAt time.Time
}

// LedgerEntries pages one account's ledger, newest first, optionally one
// kind only. Keyset on id.
func (s *Store) LedgerEntries(ctx context.Context, userID int64, kinds []int16, from, to time.Time, beforeID int64, limit int) ([]LedgerEntryRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, kind, coins, diamonds, beans, ref, coalesce(peer_id,0), coalesce(actor_id,0), note, created_at
		 FROM wallet_entries
		 WHERE user_id = $1 AND created_at >= $2 AND created_at < $3 AND id < $4
		   AND (cardinality($5::smallint[]) = 0 OR kind = ANY($5::smallint[]))
		 ORDER BY id DESC LIMIT $6`, userID, from, to, beforeID, kinds, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LedgerEntryRow, 0, limit)
	for rows.Next() {
		var e LedgerEntryRow
		if err := rows.Scan(&e.ID, &e.Kind, &e.Coins, &e.Diamonds, &e.Beans, &e.Ref, &e.PeerID, &e.ActorID, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LedgerLifetime sums the whole ledger by kind — the all-time picture an
// auditor opens first. Bounded by the user's index prefix.
func (s *Store) LedgerLifetime(ctx context.Context, userID int64) ([]KindTotal, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT kind, count(*), coalesce(sum(coins),0), coalesce(sum(diamonds),0), coalesce(sum(beans),0)
		 FROM wallet_entries WHERE user_id = $1
		 GROUP BY kind ORDER BY kind`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KindTotal, 0, 8)
	for rows.Next() {
		var t KindTotal
		if err := rows.Scan(&t.Kind, &t.Count, &t.Coins, &t.Diamonds, &t.Beans); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GiftCounterpart is everyone the user gifted (or was gifted by) in the
// window, with the sum.
type GiftCounterpart struct {
	UserID   int64
	Count    int64
	Coins    int64 // sender side: coins paid
	Diamonds int64 // receiver side: diamonds credited
	LastID   int64
	LastAt   time.Time
}

// GiftCounterparts groups the window's gifts by the other person, biggest
// total first. Bounded by limit: a statement lists the top people, and each
// opens to its own paged detail.
func (s *Store) GiftCounterparts(ctx context.Context, userID int64, sent bool, from, to time.Time, limit int) ([]GiftCounterpart, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	me, them := "sender_id", "receiver_id"
	if !sent {
		me, them = "receiver_id", "sender_id"
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+them+`, count(*), coalesce(sum(total_coins),0), coalesce(sum(receiver_diamonds),0), max(id), max(created_at)
		 FROM live_gifts
		 WHERE `+me+` = $1 AND created_at >= $2 AND created_at < $3
		 GROUP BY 1 ORDER BY 3 DESC, 5 DESC LIMIT $4`, userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GiftCounterpart, 0, limit)
	for rows.Next() {
		var c GiftCounterpart
		if err := rows.Scan(&c.UserID, &c.Count, &c.Coins, &c.Diamonds, &c.LastID, &c.LastAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GiftsBetween pages the gifts from me to them (sent) or them to me, newest
// first within the window.
func (s *Store) GiftsBetween(ctx context.Context, userID, other int64, sent bool, from, to time.Time, beforeID int64, limit int) ([]LiveGift, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	me, them := "sender_id", "receiver_id"
	if !sent {
		me, them = "receiver_id", "sender_id"
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo,
		        receiver_diamonds, platform_diamonds, created_at
		 FROM live_gifts
		 WHERE `+me+` = $1 AND `+them+` = $2 AND created_at >= $3 AND created_at < $4 AND id < $5
		 ORDER BY id DESC LIMIT $6`, userID, other, from, to, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LiveGift, 0, limit)
	for rows.Next() {
		var g LiveGift
		if err := rows.Scan(&g.ID, &g.RoomID, &g.SenderID, &g.ReceiverID, &g.GiftID, &g.GiftTitle, &g.UnitCoins, &g.Count,
			&g.TotalCoins, &g.Combo, &g.ReceiverDiamonds, &g.PlatformDiamonds, &g.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// StorePurchases pages the user's paid store items in the window.
func (s *Store) StorePurchases(ctx context.Context, userID int64, from, to time.Time, beforeID int64, limit int) ([]UserFrame, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+userFrameCols+`
		 FROM user_frames f JOIN store_items i ON i.id = f.item_id
		 WHERE f.user_id = $1 AND f.source = 'purchase' AND f.created_at >= $2 AND f.created_at < $3 AND f.id < $4
		 ORDER BY f.id DESC LIMIT $5`, userID, from, to, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserFrame, 0, limit)
	for rows.Next() {
		f, err := scanUserFrame(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
