package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Paid chat & calls: admin role-to-role rules or a receiver's own prices
// decide what a sender pays per message / conversation / call / minute.
// Every charge is a row here plus ledger entries written in one transaction.

// PaidChannelRates is the per-channel price card shared by admin rules and
// user-set rates. Units: message|conversation and call|minute. Price 0 = free.
type PaidChannelRates struct {
	MessagePrice int64  `json:"message_price"`
	MessageUnit  string `json:"message_unit"`
	AudioPrice   int64  `json:"audio_price"`
	AudioUnit    string `json:"audio_unit"`
	VideoPrice   int64  `json:"video_price"`
	VideoUnit    string `json:"video_unit"`
}

// PaidRate is one admin rule.
type PaidRate struct {
	ID          int64      `json:"id,string"`
	Label       string     `json:"label"`
	Enabled     bool       `json:"enabled"`
	FromRoleIDs []int16    `json:"from_role_ids"`
	ToRoleIDs   []int16    `json:"to_role_ids"`
	Priority    int        `json:"priority"`
	ArchivedAt  *time.Time `json:"archived_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	PaidChannelRates
}

const paidRateCols = `id, label, enabled, from_role_ids, to_role_ids, message_price, message_unit,
	audio_price, audio_unit, video_price, video_unit, priority, archived_at, created_at, updated_at`

func scanPaidRate(row pgx.Row) (PaidRate, error) {
	var r PaidRate
	err := row.Scan(&r.ID, &r.Label, &r.Enabled, &r.FromRoleIDs, &r.ToRoleIDs, &r.MessagePrice, &r.MessageUnit,
		&r.AudioPrice, &r.AudioUnit, &r.VideoPrice, &r.VideoUnit, &r.Priority, &r.ArchivedAt, &r.CreatedAt, &r.UpdatedAt)
	if noRows(err) {
		return PaidRate{}, ErrNotFound
	}
	return r, err
}

// ListPaidRates returns rules, highest priority first (then oldest).
func (s *Store) ListPaidRates(ctx context.Context, includeArchived bool) ([]PaidRate, error) {
	sql := `SELECT ` + paidRateCols + ` FROM paid_contact_rates`
	if !includeArchived {
		sql += ` WHERE archived_at IS NULL`
	}
	sql += ` ORDER BY priority DESC, id LIMIT 200`
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaidRate, 0, 8)
	for rows.Next() {
		r, err := scanPaidRate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetPaidRate loads one rule.
func (s *Store) GetPaidRate(ctx context.Context, id int64) (PaidRate, error) {
	return scanPaidRate(s.pool.QueryRow(ctx, `SELECT `+paidRateCols+` FROM paid_contact_rates WHERE id = $1`, id))
}

// CreatePaidRate inserts a rule.
func (s *Store) CreatePaidRate(ctx context.Context, r PaidRate) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO paid_contact_rates (id, label, enabled, from_role_ids, to_role_ids, message_price, message_unit,
		   audio_price, audio_unit, video_price, video_unit, priority)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		r.ID, r.Label, r.Enabled, r.FromRoleIDs, r.ToRoleIDs, r.MessagePrice, r.MessageUnit,
		r.AudioPrice, r.AudioUnit, r.VideoPrice, r.VideoUnit, r.Priority)
	return err
}

// UpdatePaidRate rewrites a live rule; charges already written are untouched.
func (s *Store) UpdatePaidRate(ctx context.Context, r PaidRate) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE paid_contact_rates SET label = $2, enabled = $3, from_role_ids = $4, to_role_ids = $5,
		   message_price = $6, message_unit = $7, audio_price = $8, audio_unit = $9,
		   video_price = $10, video_unit = $11, priority = $12, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`,
		r.ID, r.Label, r.Enabled, r.FromRoleIDs, r.ToRoleIDs, r.MessagePrice, r.MessageUnit,
		r.AudioPrice, r.AudioUnit, r.VideoPrice, r.VideoUnit, r.Priority)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ArchivePaidRate soft-deletes a rule.
func (s *Store) ArchivePaidRate(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE paid_contact_rates SET archived_at = now(), enabled = FALSE, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// PaidUserRate is a receiver's own price card.
type PaidUserRate struct {
	UserID    int64     `json:"user_id,string"`
	UpdatedAt time.Time `json:"updated_at"`
	Username  string    `json:"username,omitempty"`
	FullName  string    `json:"full_name,omitempty"`
	PaidChannelRates
}

// GetPaidUserRate loads a user's own rates (ErrNotFound when never set).
func (s *Store) GetPaidUserRate(ctx context.Context, userID int64) (PaidUserRate, error) {
	var r PaidUserRate
	err := s.pool.QueryRow(ctx,
		`SELECT user_id, message_price, message_unit, audio_price, audio_unit, video_price, video_unit, updated_at
		 FROM paid_contact_user_rates WHERE user_id = $1`, userID).Scan(
		&r.UserID, &r.MessagePrice, &r.MessageUnit, &r.AudioPrice, &r.AudioUnit, &r.VideoPrice, &r.VideoUnit, &r.UpdatedAt)
	if noRows(err) {
		return PaidUserRate{}, ErrNotFound
	}
	return r, err
}

// UpsertPaidUserRate saves a user's own rates.
func (s *Store) UpsertPaidUserRate(ctx context.Context, r PaidUserRate) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO paid_contact_user_rates (user_id, message_price, message_unit, audio_price, audio_unit, video_price, video_unit)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (user_id) DO UPDATE SET message_price = EXCLUDED.message_price, message_unit = EXCLUDED.message_unit,
		   audio_price = EXCLUDED.audio_price, audio_unit = EXCLUDED.audio_unit,
		   video_price = EXCLUDED.video_price, video_unit = EXCLUDED.video_unit, updated_at = now()`,
		r.UserID, r.MessagePrice, r.MessageUnit, r.AudioPrice, r.AudioUnit, r.VideoPrice, r.VideoUnit)
	return err
}

// DeletePaidUserRate removes a user's own rates (back to admin rules).
func (s *Store) DeletePaidUserRate(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM paid_contact_user_rates WHERE user_id = $1`, userID)
	return err
}

// ListPaidUserRates pages users who set their own rates (console view).
func (s *Store) ListPaidUserRates(ctx context.Context, beforeUserID int64, limit int) ([]PaidUserRate, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeUserID <= 0 {
		beforeUserID = 1<<62 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT r.user_id, r.message_price, r.message_unit, r.audio_price, r.audio_unit, r.video_price, r.video_unit, r.updated_at,
		        u.username, COALESCE(p.full_name, '')
		 FROM paid_contact_user_rates r
		 JOIN users u ON u.id = r.user_id
		 LEFT JOIN profiles p ON p.user_id = r.user_id
		 WHERE r.user_id < $1 ORDER BY r.user_id DESC LIMIT $2`, beforeUserID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaidUserRate, 0, limit)
	for rows.Next() {
		var r PaidUserRate
		if err := rows.Scan(&r.UserID, &r.MessagePrice, &r.MessageUnit, &r.AudioPrice, &r.AudioUnit, &r.VideoPrice, &r.VideoUnit,
			&r.UpdatedAt, &r.Username, &r.FullName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ─── charges ─────────────────────────────────────────────────────────────────

// PaidCharge is one charged unit.
type PaidCharge struct {
	ID             int64      `json:"id,string"`
	Channel        string     `json:"channel"`
	Unit           string     `json:"unit"`
	ConversationID int64      `json:"conversation_id,string"`
	CallID         int64      `json:"call_id,string"`
	MessageID      int64      `json:"message_id,string"`
	Minute         int        `json:"minute"`
	PayerID        int64      `json:"payer_id,string"`
	EarnerID       int64      `json:"earner_id,string"`
	DebitCurrency  string     `json:"debit_currency"`
	CreditCurrency string     `json:"credit_currency"`
	Amount         int64      `json:"amount"`
	Fee            int64      `json:"fee"`
	Net            int64      `json:"net"`
	Promo          bool       `json:"promo"`
	Status         string     `json:"status"`
	IdemKey        string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	ClaimedAt      *time.Time `json:"claimed_at,omitempty"`
	ClaimRef       string     `json:"claim_ref,omitempty"`
	BalanceBefore  *int64     `json:"balance_before,omitempty"`
	BalanceAfter   *int64     `json:"balance_after,omitempty"`
	// Peer identity (the other side from the viewer), filled by list queries.
	PeerUsername  string `json:"peer_username,omitempty"`
	PeerFullName  string `json:"peer_full_name,omitempty"`
	PeerAvatarURL string `json:"peer_avatar_url,omitempty"`
}

const paidChargeCols = `c.id, c.channel, c.unit, c.conversation_id, c.call_id, c.message_id, c.minute, c.payer_id, c.earner_id,
	c.debit_currency, c.credit_currency, c.amount, c.fee, c.net, c.promo, c.status, c.idem_key, c.created_at,
	c.expires_at, c.claimed_at, COALESCE(c.claim_ref, ''), c.balance_before, c.balance_after`

func scanPaidCharge(row pgx.Row) (PaidCharge, error) {
	var c PaidCharge
	err := row.Scan(&c.ID, &c.Channel, &c.Unit, &c.ConversationID, &c.CallID, &c.MessageID, &c.Minute, &c.PayerID, &c.EarnerID,
		&c.DebitCurrency, &c.CreditCurrency, &c.Amount, &c.Fee, &c.Net, &c.Promo, &c.Status, &c.IdemKey, &c.CreatedAt,
		&c.ExpiresAt, &c.ClaimedAt, &c.ClaimRef, &c.BalanceBefore, &c.BalanceAfter)
	if noRows(err) {
		return PaidCharge{}, ErrNotFound
	}
	return c, err
}

// InsertPaidCharge writes one charge in the caller's transaction. A repeated
// idem_key inserts nothing and reports inserted=false.
func (s *Store) InsertPaidCharge(ctx context.Context, db DB, c PaidCharge) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO paid_contact_charges (id, channel, unit, conversation_id, call_id, message_id, minute, payer_id, earner_id,
		   debit_currency, credit_currency, amount, fee, net, promo, status, idem_key, expires_at, balance_before, balance_after)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
		 ON CONFLICT (idem_key) DO NOTHING`,
		c.ID, c.Channel, c.Unit, c.ConversationID, c.CallID, c.MessageID, c.Minute, c.PayerID, c.EarnerID,
		c.DebitCurrency, c.CreditCurrency, c.Amount, c.Fee, c.Net, c.Promo, c.Status, c.IdemKey, c.ExpiresAt,
		c.BalanceBefore, c.BalanceAfter)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetPaidChargeBalances records the earner's balance around a direct credit.
func (s *Store) SetPaidChargeBalances(ctx context.Context, db DB, id, before, after int64) error {
	_, err := db.Exec(ctx, `UPDATE paid_contact_charges SET balance_before = $2, balance_after = $3 WHERE id = $1`, id, before, after)
	return err
}

// PaidChargeByIdem loads a committed charge by idempotency key (retry answer).
func (s *Store) PaidChargeByIdem(ctx context.Context, idem string) (PaidCharge, error) {
	return scanPaidCharge(s.pool.QueryRow(ctx, `SELECT `+paidChargeCols+` FROM paid_contact_charges c WHERE c.idem_key = $1`, idem))
}

// PaidConversationUnlocked reports whether the payer already paid the
// per-conversation message price in this chat (read under the caller's tx).
func (s *Store) PaidConversationUnlocked(ctx context.Context, db DB, convID, payerID int64) (bool, error) {
	var one int
	err := db.QueryRow(ctx,
		`SELECT 1 FROM paid_contact_charges WHERE conversation_id = $1 AND payer_id = $2 AND unit = 'conversation' LIMIT 1`,
		convID, payerID).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

// AddPaidDaily adds an earner's net to their business-day total.
func (s *Store) AddPaidDaily(ctx context.Context, db DB, userID int64, day string, net int64) error {
	_, err := db.Exec(ctx,
		`INSERT INTO paid_contact_daily (user_id, day, amount) VALUES ($1, $2::date, $3)
		 ON CONFLICT (user_id, day) DO UPDATE SET amount = paid_contact_daily.amount + EXCLUDED.amount`,
		userID, day, net)
	return err
}

// ConsumePromoUnit takes one free message (kind "messages") or minute
// ("minutes") from the payer's allowance for the period, atomically: the
// conditional update returns false once the quota is spent, so two devices
// cannot both use the last free unit.
func (s *Store) ConsumePromoUnit(ctx context.Context, db DB, userID int64, periodKey, kind string, quota int) (bool, error) {
	if quota <= 0 {
		return false, nil
	}
	col := "messages_used"
	if kind == "minutes" {
		col = "minutes_used"
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO paid_contact_promo_usage (user_id, period_key) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		userID, periodKey); err != nil {
		return false, err
	}
	tag, err := db.Exec(ctx,
		`UPDATE paid_contact_promo_usage SET `+col+` = `+col+` + 1
		 WHERE user_id = $1 AND period_key = $2 AND `+col+` < $3`, userID, periodKey, quota)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// PromoUsage reads the payer's consumed free units for the period.
func (s *Store) PromoUsage(ctx context.Context, userID int64, periodKey string) (messages, minutes int, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT messages_used, minutes_used FROM paid_contact_promo_usage WHERE user_id = $1 AND period_key = $2`,
		userID, periodKey).Scan(&messages, &minutes)
	if noRows(err) {
		return 0, 0, nil
	}
	return messages, minutes, err
}

// ClaimablePaidCharges locks a bounded batch of the earner's open claimables
// FOR UPDATE in the caller's transaction. deadline (zero = none) expires
// rows that carry no expires_at of their own.
func (s *Store) ClaimablePaidCharges(ctx context.Context, db DB, userID int64, at, deadline time.Time, limit int) ([]PaidCharge, error) {
	if limit <= 0 || limit > 5000 {
		limit = 2000
	}
	rows, err := db.Query(ctx,
		`SELECT `+paidChargeCols+` FROM paid_contact_charges c
		 WHERE c.earner_id = $1 AND c.status = 'claimable'
		   AND (c.expires_at IS NULL OR c.expires_at > $2)
		   AND ($3::timestamptz IS NULL OR c.expires_at IS NOT NULL OR $3::timestamptz > $2)
		 ORDER BY c.id LIMIT $4 FOR UPDATE`, userID, at, nullTime(deadline), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaidCharge, 0, 64)
	for rows.Next() {
		c, err := scanPaidCharge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// SetPaidChargesClaimed flips locked rows to claimed with the wallet ref
// and the earner's balance around the credit.
func (s *Store) SetPaidChargesClaimed(ctx context.Context, db DB, ids []int64, ref string, at time.Time, before, after int64) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE paid_contact_charges SET status = 'claimed', claim_ref = $2, claimed_at = $3, balance_before = $4, balance_after = $5
		 WHERE id = ANY($1) AND status = 'claimable'`, ids, ref, at, before, after)
	return tag.RowsAffected(), err
}

// ExpirePaidCharges sweeps lapsed claimables: rows past their own
// expires_at, plus rows without one once the console deadline has passed.
func (s *Store) ExpirePaidCharges(ctx context.Context, at, deadline time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE paid_contact_charges SET status = 'expired'
		 WHERE id IN (
		   SELECT id FROM paid_contact_charges
		   WHERE status = 'claimable'
		     AND ((expires_at IS NOT NULL AND expires_at <= $1)
		       OR (expires_at IS NULL AND $2::timestamptz IS NOT NULL AND $2::timestamptz <= $1))
		   LIMIT $3)`, at, nullTime(deadline), limit)
	return tag.RowsAffected(), err
}

// PaidSummary is one user's earnings card.
type PaidSummary struct {
	EarnedToday    int64 `json:"earned_today"`
	EarnedWeek     int64 `json:"earned_week"`
	EarnedMonth    int64 `json:"earned_month"`
	EarnedAll      int64 `json:"earned_all"`
	ClaimableSum   int64 `json:"claimable_sum"`
	ClaimableCount int64 `json:"claimable_count"`
	ClaimedTotal   int64 `json:"claimed_total"`
	PaidTotal      int64 `json:"paid_total"`
	ExpiredTotal   int64 `json:"expired_total"`
	SpentToday     int64 `json:"spent_today"`
	SpentAll       int64 `json:"spent_all"`
	PromoUnitsAll  int64 `json:"promo_units_all"`
}

// PaidSummaryFor computes the card in two indexed passes (earner, payer).
// Window starts are the business-calendar instants supplied by the caller.
func (s *Store) PaidSummaryFor(ctx context.Context, userID int64, dayStart, weekStart, monthStart, at time.Time) (PaidSummary, error) {
	var o PaidSummary
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(net) FILTER (WHERE created_at >= $2), 0),
		        COALESCE(sum(net) FILTER (WHERE created_at >= $3), 0),
		        COALESCE(sum(net) FILTER (WHERE created_at >= $4), 0),
		        COALESCE(sum(net), 0),
		        COALESCE(sum(net) FILTER (WHERE status = 'claimable' AND (expires_at IS NULL OR expires_at > $5)), 0),
		        COALESCE(count(*) FILTER (WHERE status = 'claimable' AND (expires_at IS NULL OR expires_at > $5)), 0),
		        COALESCE(sum(net) FILTER (WHERE status = 'claimed'), 0),
		        COALESCE(sum(net) FILTER (WHERE status = 'paid'), 0),
		        COALESCE(sum(net) FILTER (WHERE status = 'expired'), 0)
		 FROM paid_contact_charges WHERE earner_id = $1 AND NOT promo`,
		userID, dayStart, weekStart, monthStart, at).Scan(
		&o.EarnedToday, &o.EarnedWeek, &o.EarnedMonth, &o.EarnedAll, &o.ClaimableSum, &o.ClaimableCount,
		&o.ClaimedTotal, &o.PaidTotal, &o.ExpiredTotal)
	if err != nil {
		return o, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(amount) FILTER (WHERE created_at >= $2), 0), COALESCE(sum(amount), 0),
		        COALESCE(count(*) FILTER (WHERE promo), 0)
		 FROM paid_contact_charges WHERE payer_id = $1`, userID, dayStart).Scan(&o.SpentToday, &o.SpentAll, &o.PromoUnitsAll)
	return o, err
}

// PaidChargeQuery pages charges for the app and the console.
type PaidChargeQuery struct {
	UserID         int64  // viewer: both sides (console: 0 = any)
	Side           string // earned | paid | "" (both; needs UserID)
	Status         string
	ConversationID int64
	From, To       time.Time // created_at window; zero = open
	BeforeID       int64
	Limit          int
}

// ListPaidCharges pages charges newest first, with the other side's identity
// resolved relative to q.UserID (payer identity when UserID is 0).
func (s *Store) ListPaidCharges(ctx context.Context, q PaidChargeQuery) ([]PaidCharge, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	args := []any{q.UserID}
	sql := `SELECT ` + paidChargeCols + `, u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, '')
	        FROM paid_contact_charges c
	        JOIN users u ON u.id = CASE WHEN c.payer_id = $1 THEN c.earner_id ELSE c.payer_id END
	        LEFT JOIN profiles p ON p.user_id = u.id
	        WHERE TRUE`
	add := func(cond string, v any) {
		args = append(args, v)
		sql += cond + strconv.Itoa(len(args))
	}
	switch {
	case q.UserID > 0 && q.Side == "earned":
		sql += ` AND c.earner_id = $1`
	case q.UserID > 0 && q.Side == "paid":
		sql += ` AND c.payer_id = $1`
	case q.UserID > 0:
		sql += ` AND (c.earner_id = $1 OR c.payer_id = $1)`
	}
	if q.Status != "" {
		add(` AND c.status = $`, q.Status)
	}
	if q.ConversationID > 0 {
		add(` AND c.conversation_id = $`, q.ConversationID)
	}
	if !q.From.IsZero() {
		add(` AND c.created_at >= $`, q.From)
	}
	if !q.To.IsZero() {
		add(` AND c.created_at < $`, q.To)
	}
	if q.BeforeID > 0 {
		add(` AND c.id < $`, q.BeforeID)
	}
	args = append(args, q.Limit)
	sql += ` ORDER BY c.id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaidCharge, 0, q.Limit)
	for rows.Next() {
		var c PaidCharge
		if err := rows.Scan(&c.ID, &c.Channel, &c.Unit, &c.ConversationID, &c.CallID, &c.MessageID, &c.Minute, &c.PayerID, &c.EarnerID,
			&c.DebitCurrency, &c.CreditCurrency, &c.Amount, &c.Fee, &c.Net, &c.Promo, &c.Status, &c.IdemKey, &c.CreatedAt,
			&c.ExpiresAt, &c.ClaimedAt, &c.ClaimRef, &c.BalanceBefore, &c.BalanceAfter,
			&c.PeerUsername, &c.PeerFullName, &c.PeerAvatarURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PaidPeerDay is one "from @peer on <day>" line of the grouped history.
type PaidPeerDay struct {
	Day            string `json:"day"`
	ConversationID int64  `json:"conversation_id,string"`
	PeerID         int64  `json:"peer_id,string"`
	PeerUsername   string `json:"peer_username"`
	PeerFullName   string `json:"peer_full_name"`
	PeerAvatarURL  string `json:"peer_avatar_url,omitempty"`
	Count          int64  `json:"count"`
	Net            int64  `json:"net"`
	Claimable      int64  `json:"claimable"`
	Claimed        int64  `json:"claimed"`
	Paid           int64  `json:"paid"`
	FirstAt        string `json:"first_at"`
	LastAt         string `json:"last_at"`
}

// PaidEarnedByPeerDay groups what the earner received per conversation per
// calendar day (in tz) over [from, to). Bounded by limit, newest day first.
func (s *Store) PaidEarnedByPeerDay(ctx context.Context, userID int64, from, to time.Time, tz string, limit int) ([]PaidPeerDay, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	if tz == "" {
		tz = "UTC"
	}
	rows, err := s.pool.Query(ctx,
		`SELECT to_char(c.created_at AT TIME ZONE $4, 'YYYY-MM-DD') AS d, c.conversation_id, c.payer_id,
		        u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
		        count(*), COALESCE(sum(c.net), 0),
		        COALESCE(sum(c.net) FILTER (WHERE c.status = 'claimable'), 0),
		        COALESCE(sum(c.net) FILTER (WHERE c.status = 'claimed'), 0),
		        COALESCE(sum(c.net) FILTER (WHERE c.status = 'paid'), 0),
		        min(c.created_at), max(c.created_at)
		 FROM paid_contact_charges c
		 JOIN users u ON u.id = c.payer_id
		 LEFT JOIN profiles p ON p.user_id = c.payer_id
		 WHERE c.earner_id = $1 AND c.created_at >= $2 AND c.created_at < $3 AND NOT c.promo
		 GROUP BY d, c.conversation_id, c.payer_id, u.username, p.full_name, p.avatar_url
		 ORDER BY d DESC, sum(c.net) DESC LIMIT $5`, userID, from, to, tz, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaidPeerDay, 0, 32)
	for rows.Next() {
		var r PaidPeerDay
		var first, last time.Time
		if err := rows.Scan(&r.Day, &r.ConversationID, &r.PeerID, &r.PeerUsername, &r.PeerFullName, &r.PeerAvatarURL,
			&r.Count, &r.Net, &r.Claimable, &r.Claimed, &r.Paid, &first, &last); err != nil {
			return nil, err
		}
		r.FirstAt = first.UTC().Format(time.RFC3339)
		r.LastAt = last.UTC().Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}

// PaidCallTotal sums what one call charged so far (for the end-of-call line).
func (s *Store) PaidCallTotal(ctx context.Context, callID int64) (amount, net int64, minutes int, err error) {
	err = s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(amount), 0), COALESCE(sum(net), 0), count(*)
		 FROM paid_contact_charges WHERE call_id = $1`, callID).Scan(&amount, &net, &minutes)
	return
}

// RoleTitles resolves role ids to titles for policy displays.
func (s *Store) RoleTitles(ctx context.Context, ids []int16) (map[int16]string, error) {
	out := make(map[int16]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, title FROM roles WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int16
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		out[id] = title
	}
	return out, rows.Err()
}
