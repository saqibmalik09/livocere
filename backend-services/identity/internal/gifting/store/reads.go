package store

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// MaxRangeDays bounds every time-ranged read; wider asks are clipped.
const MaxRangeDays = 400

// Cursor is a keyset position on (created_at desc, id desc).
type Cursor struct {
	At time.Time
	ID int64
}

// ParseCursor decodes "unixms:id"; empty = start.
func ParseCursor(s string) Cursor {
	s = strings.TrimSpace(s)
	if s == "" {
		return Cursor{}
	}
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return Cursor{}
	}
	ms, err1 := strconv.ParseInt(s[:i], 10, 64)
	id, err2 := strconv.ParseInt(s[i+1:], 10, 64)
	if err1 != nil || err2 != nil || ms <= 0 {
		return Cursor{}
	}
	return Cursor{At: time.UnixMilli(ms).UTC(), ID: id}
}

// String encodes the cursor.
func (c Cursor) String() string {
	if c.At.IsZero() {
		return ""
	}
	return strconv.FormatInt(c.At.UnixMilli(), 10) + ":" + strconv.FormatInt(c.ID, 10)
}

func clampRange(from, to time.Time) (time.Time, time.Time) {
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() || from.After(to) {
		from = to.Add(-24 * time.Hour)
	}
	if to.Sub(from) > MaxRangeDays*24*time.Hour {
		from = to.Add(-MaxRangeDays * 24 * time.Hour)
	}
	return from, to
}

// FactFilter drives fact lists (user statements and admin records). A time
// range is always applied so partition pruning always happens.
type FactFilter struct {
	ReceiverID int64
	SenderID   int64
	RoomID     int64
	GiftID     int64
	Status     int16 // 0 = any
	// Lucky: only gifts whose primary catalog category is lucky.
	Lucky bool
	// Wins: only gifts that paid a random-reward (lucky) win.
	Wins     bool
	From, To time.Time
	Cursor   Cursor
	Limit    int
}

// ListFacts pages facts newest first on the (party, created_at, id) indexes.
func (s *Store) ListFacts(ctx context.Context, f FactFilter) ([]Fact, Cursor, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	from, to := clampRange(f.From, f.To)
	args := []any{from, to, limit + 1}
	where := ` WHERE created_at >= $1 AND created_at < $2`
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + strings.Replace(cond, "?", "$"+itoa(int64(len(args))), 1)
	}
	if f.ReceiverID > 0 {
		add("receiver_id = ?", f.ReceiverID)
	}
	if f.SenderID > 0 {
		add("sender_id = ?", f.SenderID)
	}
	if f.RoomID > 0 {
		add("room_id = ?", f.RoomID)
	}
	if f.GiftID > 0 {
		add("gift_id = ?", f.GiftID)
	}
	if f.Status > 0 {
		add("status = ?", f.Status)
	}
	if f.Wins {
		where += " AND random_win_coins > 0"
	}
	if f.Lucky {
		where += ` AND (
		    EXISTS (
		      SELECT 1 FROM public.gifts g
		      JOIN public.gift_categories c ON c.id = g.category_id
		      WHERE g.id = gifting.gifts.gift_id AND c.lucky)
		    OR EXISTS (
		      SELECT 1 FROM gifting.gift_category_links l
		      JOIN public.gift_categories c ON c.id = l.category_id
		      WHERE l.gift_id = gifting.gifts.gift_id AND c.lucky)
		  )`
	}
	if !f.Cursor.At.IsZero() {
		args = append(args, f.Cursor.At, f.Cursor.ID)
		where += " AND (created_at, id) < ($" + itoa(int64(len(args)-1)) + ", $" + itoa(int64(len(args))) + ")"
	}
	rows, err := s.pool.Query(ctx, `SELECT `+factCols+` FROM gifting.gifts`+where+` ORDER BY created_at DESC, id DESC LIMIT $3`, args...)
	if err != nil {
		return nil, Cursor{}, err
	}
	defer rows.Close()
	out := make([]Fact, 0, limit)
	for rows.Next() {
		x, err := scanFact(rows)
		if err != nil {
			return nil, Cursor{}, err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, Cursor{}, err
	}
	var next Cursor
	if len(out) > limit {
		out = out[:limit]
		last := out[len(out)-1]
		next = Cursor{At: last.CreatedAt, ID: last.ID}
	}
	return out, next, nil
}

// Allocations lists the distribution rows of one gift.
func (s *Store) Allocations(ctx context.Context, giftID int64, at time.Time) ([]Allocation, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, target, relation, depth, beneficiary_id, beneficiary_role_id, bps, fixed, value, diamonds, coins, idem,
		        COALESCE(wallet_entry_id, 0), settle_state, calc
		 FROM gifting.distribution_ledger
		 WHERE gift_id = $1 AND created_at >= $2 AND created_at < $3 ORDER BY id LIMIT 64`,
		giftID, at.Add(-24*time.Hour), at.Add(24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Allocation, 0, 8)
	for rows.Next() {
		var a Allocation
		if err := rows.Scan(&a.ID, &a.Target, &a.Relation, &a.Depth, &a.BeneficiaryID, &a.BeneficiaryRoleID, &a.Bps, &a.Fixed, &a.Value,
			&a.Diamonds, &a.Coins, &a.Idem, &a.WalletEntryID, &a.SettleState, &a.Calc); err != nil {
			return nil, err
		}
		a.Inline = a.SettleState == 1
		a.Skipped = a.SettleState == 5
		out = append(out, a)
	}
	return out, rows.Err()
}

// Participants lists the chain snapshot of one gift.
func (s *Store) Participants(ctx context.Context, giftID int64, at time.Time) ([]Participant, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT side, depth, user_id, role_id, membership_id FROM gifting.gift_participants
		 WHERE gift_id = $1 AND created_at >= $2 AND created_at < $3 ORDER BY side, depth LIMIT 64`,
		giftID, at.Add(-24*time.Hour), at.Add(24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Participant, 0, 8)
	for rows.Next() {
		var p Participant
		if err := rows.Scan(&p.Side, &p.Depth, &p.UserID, &p.RoleID, &p.MembershipID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Totals is a summed projection window.
type Totals struct {
	Coins         int64 `json:"coins"`
	Value         int64 `json:"value"`
	Diamonds      int64 `json:"diamonds"`
	CashbackCoins int64 `json:"cashback_coins"`
	Count         int64 `json:"count"`
}

// UserTotals sums user_daily for one direction over [from, to] business days.
func (s *Store) UserTotals(ctx context.Context, userID int64, direction int16, from, to time.Time) (Totals, error) {
	var t Totals
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(coins),0), COALESCE(sum(value),0), COALESCE(sum(diamonds),0), COALESCE(sum(cashback_coins),0), COALESCE(sum(count),0)
		 FROM gifting.user_daily WHERE user_id = $1 AND direction = $2 AND day >= $3 AND day <= $4`,
		userID, direction, dateOf(from), dateOf(to)).Scan(&t.Coins, &t.Value, &t.Diamonds, &t.CashbackCoins, &t.Count)
	return t, err
}

// DayTotals is one day of a series.
type DayTotals struct {
	Day string `json:"day"`
	Totals
}

// UserSeries reads day rows for charts (bounded by MaxRangeDays).
func (s *Store) UserSeries(ctx context.Context, userID int64, direction int16, from, to time.Time) ([]DayTotals, error) {
	from, to = clampRange(from, to)
	rows, err := s.pool.Query(ctx,
		`SELECT day, coins, value, diamonds, cashback_coins, count FROM gifting.user_daily
		 WHERE user_id = $1 AND direction = $2 AND day >= $3 AND day <= $4 ORDER BY day LIMIT $5`,
		userID, direction, dateOf(from), dateOf(to), MaxRangeDays+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DayTotals, 0, 31)
	for rows.Next() {
		var d DayTotals
		var day time.Time
		if err := rows.Scan(&day, &d.Coins, &d.Value, &d.Diamonds, &d.CashbackCoins, &d.Count); err != nil {
			return nil, err
		}
		d.Day = day.Format("2006-01-02")
		out = append(out, d)
	}
	return out, rows.Err()
}

// PeerTotals is one counterpart aggregated over a window.
type PeerTotals struct {
	PeerID   int64     `json:"peer_id,string"`
	Coins    int64     `json:"coins"`
	Diamonds int64     `json:"diamonds"`
	Count    int64     `json:"count"`
	LastAt   time.Time `json:"last_at"`
	// LastGiftID is the catalog gift of the newest send (for the row icon).
	LastGiftID int64 `json:"last_gift_id,string,omitempty"`
}

// TopPeers ranks counterparts (top senders for a receiver, top receivers for
// a sender) over a business-day window from peer_daily. Sort: top | latest.
func (s *Store) TopPeers(ctx context.Context, userID int64, direction int16, from, to time.Time, sort string, limit int) ([]PeerTotals, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	from, to = clampRange(from, to)
	order := `sum(diamonds) DESC, sum(coins) DESC, max(last_at) DESC`
	if sort == "latest" {
		order = `max(last_at) DESC`
	}
	rows, err := s.pool.Query(ctx,
		`SELECT peer_id, sum(coins), sum(diamonds), sum(count), max(last_at),
		        (array_agg(gift_id ORDER BY last_at DESC))[1]
		 FROM gifting.peer_daily
		 WHERE user_id = $1 AND direction = $2 AND day >= $3 AND day <= $4
		 GROUP BY peer_id ORDER BY `+order+` LIMIT $5`,
		userID, direction, dateOf(from), dateOf(to), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PeerTotals, 0, limit)
	for rows.Next() {
		var p PeerTotals
		if err := rows.Scan(&p.PeerID, &p.Coins, &p.Diamonds, &p.Count, &p.LastAt, &p.LastGiftID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PeerGifts breaks one counterpart down by gift over a window ("who sent
// what"): the drill-down behind a top-sender row.
func (s *Store) PeerGifts(ctx context.Context, userID int64, direction int16, peerID int64, from, to time.Time) ([]PeerTotals, error) {
	from, to = clampRange(from, to)
	rows, err := s.pool.Query(ctx,
		`SELECT gift_id, sum(coins), sum(diamonds), sum(count), max(last_at)
		 FROM gifting.peer_daily
		 WHERE user_id = $1 AND direction = $2 AND peer_id = $3 AND day >= $4 AND day <= $5
		 GROUP BY gift_id ORDER BY sum(coins) DESC LIMIT 100`,
		userID, direction, peerID, dateOf(from), dateOf(to))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PeerTotals, 0, 16)
	for rows.Next() {
		var p PeerTotals
		if err := rows.Scan(&p.LastGiftID, &p.Coins, &p.Diamonds, &p.Count, &p.LastAt); err != nil {
			return nil, err
		}
		p.PeerID = peerID
		out = append(out, p)
	}
	return out, rows.Err()
}

// RoomTop ranks a receiver's contributors inside one live (room_contrib).
func (s *Store) RoomTop(ctx context.Context, roomID, receiverID int64, sort string, limit int) ([]PeerTotals, Totals, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	order := `coins DESC, last_at DESC`
	if sort == "latest" {
		order = `last_at DESC`
	}
	var t Totals
	if err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(coins),0), COALESCE(sum(diamonds),0), COALESCE(sum(count),0)
		 FROM gifting.room_contrib WHERE room_id = $1 AND receiver_id = $2`, roomID, receiverID).Scan(&t.Coins, &t.Diamonds, &t.Count); err != nil {
		return nil, t, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT sender_id, coins, diamonds, count, last_at FROM gifting.room_contrib
		 WHERE room_id = $1 AND receiver_id = $2 ORDER BY `+order+` LIMIT $3`, roomID, receiverID, limit)
	if err != nil {
		return nil, t, err
	}
	defer rows.Close()
	out := make([]PeerTotals, 0, limit)
	for rows.Next() {
		var p PeerTotals
		if err := rows.Scan(&p.PeerID, &p.Coins, &p.Diamonds, &p.Count, &p.LastAt); err != nil {
			return nil, t, err
		}
		out = append(out, p)
	}
	return out, t, rows.Err()
}

// RoomDiamonds sums what every receiver in one room was credited after the
// split — the broadcast service's in-memory 💎 counter seed on reload.
func (s *Store) RoomDiamonds(ctx context.Context, roomID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(diamonds),0) FROM gifting.room_contrib WHERE room_id = $1`, roomID).Scan(&n)
	return n, err
}

// PlatformTotals sums the shard rows over a window.
type PlatformTotals struct {
	Coins            int64 `json:"coins"`
	Value            int64 `json:"value"`
	ReceiverDiamonds int64 `json:"receiver_diamonds"`
	PlatformDiamonds int64 `json:"platform_diamonds"`
	ShareDiamonds    int64 `json:"share_diamonds"`
	CashbackCoins    int64 `json:"cashback_coins"`
	Count            int64 `json:"count"`
}

// PlatformWindow sums platform_daily over [from, to].
func (s *Store) PlatformWindow(ctx context.Context, from, to time.Time) (PlatformTotals, error) {
	from, to = clampRange(from, to)
	var t PlatformTotals
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(coins),0), COALESCE(sum(value),0), COALESCE(sum(receiver_diamonds),0), COALESCE(sum(platform_diamonds),0),
		        COALESCE(sum(share_diamonds),0), COALESCE(sum(cashback_coins),0), COALESCE(sum(count),0)
		 FROM gifting.platform_daily WHERE day >= $1 AND day <= $2`, dateOf(from), dateOf(to)).
		Scan(&t.Coins, &t.Value, &t.ReceiverDiamonds, &t.PlatformDiamonds, &t.ShareDiamonds, &t.CashbackCoins, &t.Count)
	return t, err
}

// PlatformSeries is platform_daily per day.
func (s *Store) PlatformSeries(ctx context.Context, from, to time.Time) ([]struct {
	Day string `json:"day"`
	PlatformTotals
}, error) {
	from, to = clampRange(from, to)
	rows, err := s.pool.Query(ctx,
		`SELECT day, sum(coins), sum(value), sum(receiver_diamonds), sum(platform_diamonds), sum(share_diamonds), sum(cashback_coins), sum(count)
		 FROM gifting.platform_daily WHERE day >= $1 AND day <= $2 GROUP BY day ORDER BY day LIMIT $3`,
		dateOf(from), dateOf(to), MaxRangeDays+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type row = struct {
		Day string `json:"day"`
		PlatformTotals
	}
	out := make([]row, 0, 31)
	for rows.Next() {
		var r row
		var day time.Time
		if err := rows.Scan(&day, &r.Coins, &r.Value, &r.ReceiverDiamonds, &r.PlatformDiamonds, &r.ShareDiamonds, &r.CashbackCoins, &r.Count); err != nil {
			return nil, err
		}
		r.Day = day.Format("2006-01-02")
		out = append(out, r)
	}
	return out, rows.Err()
}

// ShareRow is one settled/pending share for a beneficiary (upline earnings).
type ShareRow struct {
	Allocation
	GiftID    int64     `json:"gift_id,string"`
	CreatedAt time.Time `json:"created_at"`
}

// ListShares lists distribution rows paid to one beneficiary, newest first.
func (s *Store) ListShares(ctx context.Context, beneficiaryID int64, from, to time.Time, cur Cursor, limit int) ([]ShareRow, Cursor, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	from, to = clampRange(from, to)
	args := []any{beneficiaryID, from, to, limit + 1}
	where := ` WHERE beneficiary_id = $1 AND created_at >= $2 AND created_at < $3 AND relation <> 'self'`
	if !cur.At.IsZero() {
		args = append(args, cur.At, cur.ID)
		where += ` AND (created_at, id) < ($5, $6)`
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, created_at, gift_id, target, relation, depth, beneficiary_id, beneficiary_role_id, bps, fixed, value, diamonds, coins, idem,
		        COALESCE(wallet_entry_id, 0), settle_state
		 FROM gifting.distribution_ledger`+where+` ORDER BY created_at DESC, id DESC LIMIT $4`, args...)
	if err != nil {
		return nil, Cursor{}, err
	}
	defer rows.Close()
	out := make([]ShareRow, 0, limit)
	for rows.Next() {
		var r ShareRow
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.GiftID, &r.Target, &r.Relation, &r.Depth, &r.BeneficiaryID, &r.BeneficiaryRoleID, &r.Bps, &r.Fixed,
			&r.Value, &r.Diamonds, &r.Coins, &r.Idem, &r.WalletEntryID, &r.SettleState); err != nil {
			return nil, Cursor{}, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, Cursor{}, err
	}
	var next Cursor
	if len(out) > limit {
		out = out[:limit]
		next = Cursor{At: out[len(out)-1].CreatedAt, ID: out[len(out)-1].ID}
	}
	return out, next, nil
}

// SenderDailyCoins is what one sender has spent on one gift today (for the
// per-gift daily cap): one primary-key probe on peer_daily is wrong (it is
// per peer), so this sums the sender's day row for the gift.
func (s *Store) SenderDailyCoins(ctx context.Context, senderID, giftID int64, day time.Time) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(coins),0) FROM gifting.peer_daily WHERE user_id = $1 AND direction = 2 AND day = $2 AND gift_id = $3`,
		senderID, dateOf(day), giftID).Scan(&n)
	return n, err
}

// TodayPair is both sides' day totals before a send (for SENT_TODAY /
// RECEIVED_TODAY conditions): two primary-key probes.
func (s *Store) TodayPair(ctx context.Context, senderID, receiverID int64, day time.Time) (sentCoins, receivedDiamonds int64, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT
		   COALESCE((SELECT coins FROM gifting.user_daily WHERE user_id = $1 AND day = $3 AND direction = 2), 0),
		   COALESCE((SELECT diamonds FROM gifting.user_daily WHERE user_id = $2 AND day = $3 AND direction = 1), 0)`,
		senderID, receiverID, dateOf(day)).Scan(&sentCoins, &receivedDiamonds)
	return
}

// UserCreated reads account creation times (ACCOUNT_AGE conditions): one
// primary-key probe for both parties.
func (s *Store) UserCreated(ctx context.Context, ids []int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, created_at FROM public.users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

func dateOf(t time.Time) time.Time {
	if t.IsZero() {
		t = time.Now()
	}
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
