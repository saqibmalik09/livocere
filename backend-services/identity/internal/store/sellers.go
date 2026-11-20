package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Coin sellers. A "seller" is an active member of a role the console has
// flagged as a seller role, with seller_profiles carrying the on/off switch,
// contact fields and optional per-seller limit overrides. Every money move is
// a wallet_entries row written through ApplyEntryTx; the tables here are the
// records around those moves (transfers, user requests, disputes).

// Transfer status: the state the console (or a dispute) sets on one send.
const (
	SellerTransferPending   int16 = 1
	SellerTransferCompleted int16 = 2
	SellerTransferDisputed  int16 = 3
	SellerTransferFailed    int16 = 4
)

// Request status: a user asking a seller for a recharge.
const (
	SellerReqPending   int16 = 1
	SellerReqApproved  int16 = 2
	SellerReqRejected  int16 = 3
	SellerReqCancelled int16 = 4
)

// Dispute status.
const (
	SellerDisputeOpen      int16 = 1
	SellerDisputeResolved  int16 = 2
	SellerDisputeDismissed int16 = 3
)

// ErrSellerDailyCap: today's sends to this receiver would exceed the
// per-user daily limit.
var ErrSellerDailyCap = errors.New("seller daily cap reached")

// SellerProfile is the console-managed row for one seller.
type SellerProfile struct {
	UserID            int64     `json:"user_id,string"`
	Whatsapp          string    `json:"whatsapp"`
	AccountNo         string    `json:"account_no"`
	Active            bool      `json:"active"`
	MinSend           int64     `json:"min_send"` // 0 = global setting
	MaxSend           int64     `json:"max_send"` // 0 = global setting
	Note              string    `json:"note"`
	PayrollEnabled    bool      `json:"payroll_enabled"`
	PayrollCountryIDs []int16   `json:"payroll_country_ids"` // empty = nobody; must pick countries when on
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// SellerPayrollForCountry reports whether this profile accepts payroll
// withdraws from a viewer in countryID (0 = unknown → never).
func (p SellerProfile) SellerPayrollForCountry(countryID int16) bool {
	if !p.Active || !p.PayrollEnabled || countryID == 0 || len(p.PayrollCountryIDs) == 0 {
		return false
	}
	for _, id := range p.PayrollCountryIDs {
		if id == countryID {
			return true
		}
	}
	return false
}

// SellerRow is one line of the console's sellers list: who they are, their
// profile and their lifetime numbers.
type SellerRow struct {
	UserID            int64   `json:"user_id,string"`
	Username          string  `json:"username"`
	FullName          string  `json:"full_name"`
	AvatarURL         string  `json:"avatar_url,omitempty"`
	RoleID            int16   `json:"role_id"`
	RoleTitle         string  `json:"role_title"`
	Whatsapp          string  `json:"whatsapp"`
	AccountNo         string  `json:"account_no"`
	Active            bool    `json:"active"`
	MinSend           int64   `json:"min_send"`
	MaxSend           int64   `json:"max_send"`
	Sent              int64   `json:"sent"`
	SentCount         int64   `json:"sent_count"`
	ToppedUp          int64   `json:"topped_up"`
	PayrollEnabled    bool    `json:"payroll_enabled"`
	PayrollCountryIDs []int16 `json:"payroll_country_ids"`
}

// PayrollForCountry is true when this seller accepts payroll from countryID.
func (r SellerRow) PayrollForCountry(countryID int16) bool {
	return SellerProfile{
		Active: r.Active, PayrollEnabled: r.PayrollEnabled, PayrollCountryIDs: r.PayrollCountryIDs,
	}.SellerPayrollForCountry(countryID)
}

// GetSellerProfile reads one profile; a seller the console never touched
// reads as the default (active, global limits).
func (s *Store) GetSellerProfile(ctx context.Context, userID int64) (SellerProfile, error) {
	p := SellerProfile{UserID: userID, Active: true, PayrollCountryIDs: []int16{}}
	err := s.pool.QueryRow(ctx,
		`SELECT whatsapp, account_no, active, min_send, max_send, note, payroll_enabled,
		        coalesce(payroll_country_ids, '{}'), created_at, updated_at
		 FROM seller_profiles WHERE user_id = $1`, userID,
	).Scan(&p.Whatsapp, &p.AccountNo, &p.Active, &p.MinSend, &p.MaxSend, &p.Note, &p.PayrollEnabled,
		&p.PayrollCountryIDs, &p.CreatedAt, &p.UpdatedAt)
	if noRows(err) {
		return p, nil
	}
	if p.PayrollCountryIDs == nil {
		p.PayrollCountryIDs = []int16{}
	}
	return p, err
}

// UpsertSellerProfile writes the console's edits for one seller.
func (s *Store) UpsertSellerProfile(ctx context.Context, p SellerProfile) (SellerProfile, error) {
	if p.PayrollCountryIDs == nil {
		p.PayrollCountryIDs = []int16{}
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO seller_profiles
		     (user_id, whatsapp, account_no, active, min_send, max_send, note, payroll_enabled, payroll_country_ids)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (user_id) DO UPDATE SET
		     whatsapp = $2, account_no = $3, active = $4, min_send = $5, max_send = $6, note = $7,
		     payroll_enabled = $8, payroll_country_ids = $9, updated_at = now()
		 RETURNING created_at, updated_at`,
		p.UserID, p.Whatsapp, p.AccountNo, p.Active, p.MinSend, p.MaxSend, p.Note, p.PayrollEnabled, p.PayrollCountryIDs,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// IsSellerMember reports whether the user holds an active membership in any
// of the configured seller roles.
func (s *Store) IsSellerMember(ctx context.Context, userID int64, roleIDs []int16) (bool, error) {
	if len(roleIDs) == 0 {
		return false, nil
	}
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM memberships
		  WHERE user_id = $1 AND status = 2 AND role_id = ANY($2))`,
		userID, roleIDs,
	).Scan(&ok)
	return ok, err
}

// UserActiveRoleIDs lists the role ids the user actively holds (memberships
// plus the default role every account has).
func (s *Store) UserActiveRoleIDs(ctx context.Context, userID int64) ([]int16, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT role_id FROM memberships WHERE user_id = $1 AND status = 2`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int16{1}
	for rows.Next() {
		var id int16
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ListSellers pages active members of the seller roles with their profile and
// lifetime totals. Sellers are a small, console-curated set, so the lateral
// aggregates stay bounded by the limit.
func (s *Store) ListSellers(ctx context.Context, roleIDs []int16, q string, activeOnly bool, limit int) ([]SellerRow, error) {
	if len(roleIDs) == 0 {
		return []SellerRow{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (m.user_id)
		        m.user_id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		        m.role_id, r.title,
		        coalesce(sp.whatsapp,''), coalesce(sp.account_no,''), coalesce(sp.active, TRUE),
		        coalesce(sp.min_send,0), coalesce(sp.max_send,0),
		        coalesce(t.sent,0), coalesce(t.cnt,0), coalesce(w.topped,0),
		        coalesce(sp.payroll_enabled, FALSE),
		        coalesce(sp.payroll_country_ids, '{}')
		 FROM memberships m
		 JOIN users u ON u.id = m.user_id
		 LEFT JOIN profiles p ON p.user_id = m.user_id
		 JOIN roles r ON r.id = m.role_id
		 LEFT JOIN seller_profiles sp ON sp.user_id = m.user_id
		 LEFT JOIN LATERAL (
		     SELECT sum(st.amount) AS sent, count(*) AS cnt
		     FROM seller_transfers st WHERE st.seller_id = m.user_id AND st.status <> 4
		 ) t ON TRUE
		 LEFT JOIN LATERAL (
		     SELECT sum(we.coins + we.diamonds + we.beans) AS topped
		     FROM wallet_entries we WHERE we.user_id = m.user_id AND we.kind = 12
		 ) w ON TRUE
		 WHERE m.role_id = ANY($1) AND m.status = 2
		   AND ($2 = '' OR u.username ILIKE $2 || '%')
		   AND (NOT $3 OR coalesce(sp.active, TRUE))
		 ORDER BY m.user_id, m.role_id
		 LIMIT $4`,
		roleIDs, strings.ToLower(q), activeOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerRow, 0, 32)
	for rows.Next() {
		var r SellerRow
		if err := rows.Scan(&r.UserID, &r.Username, &r.FullName, &r.AvatarURL,
			&r.RoleID, &r.RoleTitle, &r.Whatsapp, &r.AccountNo, &r.Active,
			&r.MinSend, &r.MaxSend, &r.Sent, &r.SentCount, &r.ToppedUp, &r.PayrollEnabled,
			&r.PayrollCountryIDs); err != nil {
			return nil, err
		}
		if r.PayrollCountryIDs == nil {
			r.PayrollCountryIDs = []int16{}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SellerLookup is the receiver preview the send screen shows before money
// moves: enough detail to be sure it is the right person.
type SellerLookup struct {
	UserID    int64  `json:"user_id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// SellerLookupUser resolves one account by numeric id or exact username.
func (s *Store) SellerLookupUser(ctx context.Context, q string) (SellerLookup, error) {
	q = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(q, "@")))
	if q == "" {
		return SellerLookup{}, ErrNotFound
	}
	var l SellerLookup
	var row rowScanner
	if id, err := strconv.ParseInt(q, 10, 64); err == nil && id > 0 {
		row = s.pool.QueryRow(ctx,
			`SELECT u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')
			 FROM users u LEFT JOIN profiles p ON p.user_id = u.id WHERE u.id = $1`, id)
	} else {
		row = s.pool.QueryRow(ctx,
			`SELECT u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')
			 FROM users u LEFT JOIN profiles p ON p.user_id = u.id WHERE u.username = $1`, q)
	}
	err := row.Scan(&l.UserID, &l.Username, &l.FullName, &l.AvatarURL)
	if noRows(err) {
		return SellerLookup{}, ErrNotFound
	}
	return l, err
}

// ─── transfers ───────────────────────────────────────────────────────────────

// SellerTransfer is one seller → user send with both parties joined for lists.
type SellerTransfer struct {
	ID             int64     `json:"id,string"`
	SellerID       int64     `json:"seller_id,string"`
	ReceiverID     int64     `json:"receiver_id,string"`
	Amount         int64     `json:"amount"`
	DebitCurrency  string    `json:"debit_currency"`
	CreditCurrency string    `json:"credit_currency"`
	FeeAmount      int64     `json:"fee_amount"`
	BonusAmount    int64     `json:"bonus_amount"`
	Note           string    `json:"note"`
	Status         int16     `json:"-"`
	StatusNote     string    `json:"status_note,omitempty"`
	RequestID      int64     `json:"request_id,string,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	// Joined.
	SellerUsername   string `json:"seller_username"`
	SellerName       string `json:"seller_name"`
	SellerAvatar     string `json:"seller_avatar,omitempty"`
	ReceiverUsername string `json:"receiver_username"`
	ReceiverName     string `json:"receiver_name"`
	ReceiverAvatar   string `json:"receiver_avatar,omitempty"`
}

const sellerTransferCols = `t.id, t.seller_id, t.receiver_id, t.amount, t.debit_currency, t.credit_currency,
	t.fee_amount, t.bonus_amount, t.note, t.status, t.status_note, coalesce(t.request_id,0), t.created_at, t.updated_at,
	su.username, coalesce(spr.full_name,''), coalesce(spr.avatar_url,''),
	ru.username, coalesce(rpr.full_name,''), coalesce(rpr.avatar_url,'')`

const sellerTransferFrom = ` FROM seller_transfers t
	JOIN users su ON su.id = t.seller_id
	LEFT JOIN profiles spr ON spr.user_id = t.seller_id
	JOIN users ru ON ru.id = t.receiver_id
	LEFT JOIN profiles rpr ON rpr.user_id = t.receiver_id`

func scanSellerTransfer(row rowScanner) (SellerTransfer, error) {
	var t SellerTransfer
	err := row.Scan(&t.ID, &t.SellerID, &t.ReceiverID, &t.Amount, &t.DebitCurrency, &t.CreditCurrency,
		&t.FeeAmount, &t.BonusAmount, &t.Note, &t.Status, &t.StatusNote, &t.RequestID, &t.CreatedAt, &t.UpdatedAt,
		&t.SellerUsername, &t.SellerName, &t.SellerAvatar,
		&t.ReceiverUsername, &t.ReceiverName, &t.ReceiverAvatar)
	if noRows(err) {
		return SellerTransfer{}, ErrNotFound
	}
	return t, err
}

// SellerSendInput is one send, priced and resolved by the caller. EntryIDs
// are pre-minted snowflakes for the up-to-four ledger rows.
type SellerSendInput struct {
	ID              int64
	EntryIDs        [4]int64
	SellerID        int64
	ReceiverID      int64
	Amount          int64 // debited from the seller
	DebitCurrency   string
	CreditCurrency  string
	FeeAmount       int64 // kept by FeeReceiverID; receiver gets Amount − Fee
	FeeReceiverID   int64
	BonusAmount     int64 // minted to BonusReceiverID (the upline)
	BonusReceiverID int64
	Note            string
	RequestID       int64
	IdemKey         string
	MaxPerUserDay   int64 // 0 = no cap
}

func currencyDelta(cur string, n int64) (coins, diamonds, beans int64) {
	switch cur {
	case "diamonds":
		return 0, n, 0
	case "beans":
		return 0, 0, n
	default:
		return n, 0, 0
	}
}

// SellerSend records the transfer and moves the money in one transaction:
// debit the seller, credit the receiver (amount − fee), credit the fee
// account, mint the upline bonus. A replayed idem_key returns the original
// transfer with applied=false and moves nothing. An overdraft surfaces as
// ErrInsufficientFunds; the daily cap as ErrSellerDailyCap.
func (s *Store) SellerSend(ctx context.Context, in SellerSendInput) (SellerTransfer, Balance, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerTransfer{}, Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if in.MaxPerUserDay > 0 {
		var today int64
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(sum(amount), 0) FROM seller_transfers
			 WHERE seller_id = $1 AND receiver_id = $2 AND status <> 4
			   AND created_at >= date_trunc('day', now())`,
			in.SellerID, in.ReceiverID,
		).Scan(&today); err != nil {
			return SellerTransfer{}, Balance{}, false, err
		}
		if today+in.Amount > in.MaxPerUserDay {
			return SellerTransfer{}, Balance{}, false, ErrSellerDailyCap
		}
	}

	var inserted int64
	err = tx.QueryRow(ctx,
		`INSERT INTO seller_transfers
		     (id, seller_id, receiver_id, amount, debit_currency, credit_currency,
		      fee_amount, fee_receiver_id, bonus_amount, bonus_receiver_id, note, status, request_id, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8::bigint,0), $9, nullif($10::bigint,0), $11, $12, nullif($13::bigint,0), $14)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		in.ID, in.SellerID, in.ReceiverID, in.Amount, in.DebitCurrency, in.CreditCurrency,
		in.FeeAmount, in.FeeReceiverID, in.BonusAmount, in.BonusReceiverID,
		in.Note, SellerTransferCompleted, in.RequestID, in.IdemKey,
	).Scan(&inserted)
	if noRows(err) {
		// Replay: hand back the transfer that already landed.
		_ = tx.Rollback(ctx)
		var prev SellerTransfer
		prev, err = scanSellerTransfer(s.pool.QueryRow(ctx,
			`SELECT `+sellerTransferCols+sellerTransferFrom+` WHERE t.idem_key = $1`, in.IdemKey))
		if err != nil {
			return SellerTransfer{}, Balance{}, false, err
		}
		bal, berr := s.GetBalance(ctx, in.SellerID)
		return prev, bal, false, berr
	}
	if err != nil {
		return SellerTransfer{}, Balance{}, false, err
	}
	_ = inserted

	ref := "ssend:" + strconv.FormatInt(in.ID, 10)
	dc, dd, db := currencyDelta(in.DebitCurrency, -in.Amount)
	bal, _, err := s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[0], UserID: in.SellerID, Kind: WalletSellerSend,
		Coins: dc, Diamonds: dd, Beans: db, Ref: ref,
		PeerID: in.ReceiverID, Note: "Seller send",
	})
	if err != nil {
		if CheckViolation(err) {
			return SellerTransfer{}, Balance{}, false, ErrInsufficientFunds
		}
		return SellerTransfer{}, Balance{}, false, err
	}

	credit := in.Amount - in.FeeAmount
	cc, cd, cb := currencyDelta(in.CreditCurrency, credit)
	if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[1], UserID: in.ReceiverID, Kind: WalletSellerReceive,
		Coins: cc, Diamonds: cd, Beans: cb, Ref: "srecv:" + strconv.FormatInt(in.ID, 10),
		PeerID: in.SellerID, Note: "Seller recharge",
	}); err != nil {
		return SellerTransfer{}, Balance{}, false, err
	}
	// Coins (not diamonds/beans) from a seller count as a purchase for
	// PURCHASED_COINS campaign rules — wake the receiver when they got coins.
	if cc > 0 {
		if err := MarkRewardDirty(ctx, tx, in.ReceiverID, RewardDirtyPurchase, RewardRoleDebounce); err != nil {
			return SellerTransfer{}, Balance{}, false, err
		}
	}

	if in.FeeAmount > 0 && in.FeeReceiverID > 0 {
		fc, fd, fb := currencyDelta(in.CreditCurrency, in.FeeAmount)
		if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
			ID: in.EntryIDs[2], UserID: in.FeeReceiverID, Kind: WalletSellerFee,
			Coins: fc, Diamonds: fd, Beans: fb, Ref: "sfee:" + strconv.FormatInt(in.ID, 10),
			PeerID: in.SellerID, Note: "Seller send fee",
		}); err != nil {
			return SellerTransfer{}, Balance{}, false, err
		}
	}
	if in.BonusAmount > 0 && in.BonusReceiverID > 0 {
		bc, bd, bb := currencyDelta(in.CreditCurrency, in.BonusAmount)
		if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
			ID: in.EntryIDs[3], UserID: in.BonusReceiverID, Kind: WalletSellerBonus,
			Coins: bc, Diamonds: bd, Beans: bb, Ref: "sbonus:" + strconv.FormatInt(in.ID, 10),
			PeerID: in.SellerID, Note: "Downline send bonus",
		}); err != nil {
			return SellerTransfer{}, Balance{}, false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return SellerTransfer{}, Balance{}, false, err
	}
	t, err := scanSellerTransfer(s.pool.QueryRow(ctx,
		`SELECT `+sellerTransferCols+sellerTransferFrom+` WHERE t.id = $1`, in.ID))
	return t, bal, true, err
}

// SellerTransferFilter narrows a transfers page.
type SellerTransferFilter struct {
	SellerID   int64
	ReceiverID int64
	Status     int16 // 0 = any
	From, To   time.Time
	BeforeID   int64
	Limit      int
}

// ListSellerTransfers pages transfers newest-first with both parties joined.
func (s *Store) ListSellerTransfers(ctx context.Context, f SellerTransferFilter) ([]SellerTransfer, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.SellerID > 0 {
		add("t.seller_id = $%d", f.SellerID)
	}
	if f.ReceiverID > 0 {
		add("t.receiver_id = $%d", f.ReceiverID)
	}
	if f.Status > 0 {
		add("t.status = $%d", f.Status)
	}
	if !f.From.IsZero() {
		add("t.created_at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		add("t.created_at < $%d", f.To)
	}
	if f.BeforeID > 0 {
		add("t.id < $%d", f.BeforeID)
	}
	args = append(args, f.Limit)
	rows, err := s.pool.Query(ctx,
		`SELECT `+sellerTransferCols+sellerTransferFrom+`
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY t.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerTransfer, 0, f.Limit)
	for rows.Next() {
		t, err := scanSellerTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetSellerTransfer reads one transfer with parties joined.
func (s *Store) GetSellerTransfer(ctx context.Context, id int64) (SellerTransfer, error) {
	return scanSellerTransfer(s.pool.QueryRow(ctx,
		`SELECT `+sellerTransferCols+sellerTransferFrom+` WHERE t.id = $1`, id))
}

// SetSellerTransferStatus moves one transfer to pending / completed /
// disputed / failed with an optional note.
func (s *Store) SetSellerTransferStatus(ctx context.Context, id int64, status int16, note string) (SellerTransfer, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE seller_transfers SET status = $2, status_note = $3, updated_at = now() WHERE id = $1`,
		id, status, note)
	if err != nil {
		return SellerTransfer{}, err
	}
	if tag.RowsAffected() == 0 {
		return SellerTransfer{}, ErrNotFound
	}
	return s.GetSellerTransfer(ctx, id)
}

// SellerTotals are the numbers the seller (and the console) reads at the top
// of the screen: sent today / this week / this month / ever, how much the
// console has topped up, how much this account itself received from
// sellers, and approved payroll withdrawals (count + diamond sum).
type SellerTotals struct {
	SentToday int64 `json:"sent_today"`
	SentWeek  int64 `json:"sent_week"`
	SentMonth int64 `json:"sent_month"`
	SentTotal int64 `json:"sent_total"`
	SendCount int64 `json:"send_count"`
	ToppedUp  int64 `json:"topped_up"`
	Received  int64 `json:"received"`
	// PayrollCount / PayrollTotal are approved withdraws addressed to this
	// seller. Additive: older clients ignore the keys.
	PayrollCount int64 `json:"payroll_count"`
	PayrollTotal int64 `json:"payroll_total"`
}

// GetSellerTotals aggregates one seller's numbers. Sends and wallet kinds
// stay on their existing scans; payroll is one more read of this seller's
// approved requests.
func (s *Store) GetSellerTotals(ctx context.Context, sellerID int64) (SellerTotals, error) {
	var t SellerTotals
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('day',   now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('week',  now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('month', now())), 0),
		        coalesce(sum(amount), 0), count(*)
		 FROM seller_transfers WHERE seller_id = $1 AND status <> 4`, sellerID,
	).Scan(&t.SentToday, &t.SentWeek, &t.SentMonth, &t.SentTotal, &t.SendCount)
	if err != nil {
		return t, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(coins + diamonds + beans) FILTER (WHERE kind = 12), 0),
		        coalesce(sum(coins + diamonds + beans) FILTER (WHERE kind = 14), 0)
		 FROM wallet_entries WHERE user_id = $1 AND kind IN (12, 14)`, sellerID,
	).Scan(&t.ToppedUp, &t.Received)
	if err != nil {
		return t, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT count(*), coalesce(sum(diamonds), 0)
		 FROM seller_payroll_requests
		 WHERE seller_id = $1 AND status = $2`, sellerID, SellerPayrollApproved,
	).Scan(&t.PayrollCount, &t.PayrollTotal)
	return t, err
}

// SellerTopup is one console credit to a seller's float.
type SellerTopup struct {
	ID        int64     `json:"id,string"`
	Coins     int64     `json:"coins"`
	Diamonds  int64     `json:"diamonds"`
	Beans     int64     `json:"beans"`
	Note      string    `json:"note"`
	ActorID   int64     `json:"actor_id,string"`
	Actor     string    `json:"actor,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ListSellerTopups pages the console's credits to one seller, newest first.
func (s *Store) ListSellerTopups(ctx context.Context, sellerID, beforeID int64, limit int) ([]SellerTopup, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT e.id, e.coins, e.diamonds, e.beans, coalesce(e.note,''), coalesce(e.actor_id,0),
		        coalesce(au.username,''), e.created_at
		 FROM wallet_entries e
		 LEFT JOIN users au ON au.id = e.actor_id
		 WHERE e.user_id = $1 AND e.kind = 12 AND ($2 = 0 OR e.id < $2)
		 ORDER BY e.id DESC LIMIT $3`, sellerID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerTopup, 0, limit)
	for rows.Next() {
		var t SellerTopup
		if err := rows.Scan(&t.ID, &t.Coins, &t.Diamonds, &t.Beans, &t.Note, &t.ActorID, &t.Actor, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ─── team (role downline) ────────────────────────────────────────────────────

// SellerTeamRow is one downline member with their own selling numbers
// (read-only on the seller's Team tab).
type SellerTeamRow struct {
	UserID    int64  `json:"user_id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	RoleTitle string `json:"role_title"`
	Depth     int16  `json:"depth"`
	Sent      int64  `json:"sent"`
	SentCount int64  `json:"sent_count"`
	Received  int64  `json:"received"`
}

// SellerTeam lists the user's role downline (closure table — one range scan)
// with each member's sent/received totals.
func (s *Store) SellerTeam(ctx context.Context, userID int64, limit int) ([]SellerTeamRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`WITH down AS (
		     SELECT DISTINCT ON (m.user_id) m.user_id, m.role_id, p.depth
		     FROM memberships mine
		     JOIN membership_paths p ON p.ancestor_id = mine.id AND p.depth > 0
		     JOIN memberships m ON m.id = p.descendant_id AND m.status = 2
		     WHERE mine.user_id = $1 AND mine.status = 2 AND m.user_id <> $1
		     ORDER BY m.user_id, p.depth
		 )
		 SELECT d.user_id, u.username, coalesce(pr.full_name,''), coalesce(pr.avatar_url,''),
		        r.title, d.depth, coalesce(t.sent,0), coalesce(t.cnt,0), coalesce(rc.recv,0)
		 FROM down d
		 JOIN users u ON u.id = d.user_id
		 LEFT JOIN profiles pr ON pr.user_id = d.user_id
		 JOIN roles r ON r.id = d.role_id
		 LEFT JOIN LATERAL (
		     SELECT sum(amount) AS sent, count(*) AS cnt
		     FROM seller_transfers st WHERE st.seller_id = d.user_id AND st.status <> 4
		 ) t ON TRUE
		 LEFT JOIN LATERAL (
		     SELECT sum(amount) AS recv
		     FROM seller_transfers st WHERE st.receiver_id = d.user_id AND st.status <> 4
		 ) rc ON TRUE
		 ORDER BY d.depth, u.username
		 LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerTeamRow, 0, 32)
	for rows.Next() {
		var r SellerTeamRow
		if err := rows.Scan(&r.UserID, &r.Username, &r.FullName, &r.AvatarURL,
			&r.RoleTitle, &r.Depth, &r.Sent, &r.SentCount, &r.Received); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SellerUplineUser resolves the seller's nearest upline (the parent
// membership's holder) — the account an optional send bonus is minted to.
func (s *Store) SellerUplineUser(ctx context.Context, sellerID int64) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`SELECT am.user_id FROM memberships sm
		 JOIN memberships am ON am.id = sm.parent_id AND am.status = 2
		 WHERE sm.user_id = $1 AND sm.status = 2 AND sm.parent_id IS NOT NULL
		 ORDER BY sm.id LIMIT 1`, sellerID,
	).Scan(&id)
	if noRows(err) {
		return 0, nil
	}
	return id, err
}

// IsSellerUpline reports whether viewer sits anywhere above seller in the
// membership tree (used for upline dispute visibility when enabled).
func (s *Store) IsSellerUpline(ctx context.Context, viewerID, sellerID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (
		     SELECT 1 FROM memberships sm
		     JOIN membership_paths p ON p.descendant_id = sm.id AND p.depth > 0
		     JOIN memberships am ON am.id = p.ancestor_id AND am.status = 2
		     WHERE sm.user_id = $2 AND sm.status = 2 AND am.user_id = $1)`,
		viewerID, sellerID,
	).Scan(&ok)
	return ok, err
}

// ─── requests ────────────────────────────────────────────────────────────────

// SellerRequest is a user asking a seller for a recharge.
type SellerRequest struct {
	ID            int64      `json:"id,string"`
	SellerID      int64      `json:"seller_id,string"`
	UserID        int64      `json:"user_id,string"`
	Amount        int64      `json:"amount"`
	ScreenshotKey string     `json:"-"`
	Note          string     `json:"note"`
	Status        int16      `json:"-"`
	DecisionNote  string     `json:"decision_note,omitempty"`
	TransferID    int64      `json:"transfer_id,string,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	// Joined.
	Username       string `json:"username"`
	FullName       string `json:"full_name"`
	AvatarURL      string `json:"avatar_url,omitempty"`
	SellerUsername string `json:"seller_username"`
	SellerName     string `json:"seller_name"`
}

const sellerRequestCols = `q.id, q.seller_id, q.user_id, q.amount, q.screenshot_key, q.note, q.status,
	q.decision_note, coalesce(q.transfer_id,0), q.created_at, q.decided_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
	su.username, coalesce(sp.full_name,'')`

const sellerRequestFrom = ` FROM seller_requests q
	JOIN users u ON u.id = q.user_id
	LEFT JOIN profiles p ON p.user_id = q.user_id
	JOIN users su ON su.id = q.seller_id
	LEFT JOIN profiles sp ON sp.user_id = q.seller_id`

func scanSellerRequest(row rowScanner) (SellerRequest, error) {
	var r SellerRequest
	err := row.Scan(&r.ID, &r.SellerID, &r.UserID, &r.Amount, &r.ScreenshotKey, &r.Note, &r.Status,
		&r.DecisionNote, &r.TransferID, &r.CreatedAt, &r.DecidedAt,
		&r.Username, &r.FullName, &r.AvatarURL, &r.SellerUsername, &r.SellerName)
	if noRows(err) {
		return SellerRequest{}, ErrNotFound
	}
	return r, err
}

// CreateSellerRequest files one request; a replayed idem_key returns the
// original row.
func (s *Store) CreateSellerRequest(ctx context.Context, r SellerRequest, idemKey string) (SellerRequest, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO seller_requests (id, seller_id, user_id, amount, screenshot_key, note, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, nullif($7, ''))
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		r.ID, r.SellerID, r.UserID, r.Amount, r.ScreenshotKey, r.Note, idemKey,
	).Scan(&id)
	if noRows(err) {
		return scanSellerRequest(s.pool.QueryRow(ctx,
			`SELECT `+sellerRequestCols+sellerRequestFrom+` WHERE q.idem_key = $1`, idemKey))
	}
	if err != nil {
		return SellerRequest{}, err
	}
	return s.GetSellerRequest(ctx, id)
}

// GetSellerRequest reads one request with both parties joined.
func (s *Store) GetSellerRequest(ctx context.Context, id int64) (SellerRequest, error) {
	return scanSellerRequest(s.pool.QueryRow(ctx,
		`SELECT `+sellerRequestCols+sellerRequestFrom+` WHERE q.id = $1`, id))
}

// SellerRequestFilter narrows a requests page.
type SellerRequestFilter struct {
	SellerID int64
	UserID   int64
	Status   int16 // 0 = any
	BeforeID int64
	Limit    int
}

// ListSellerRequests pages requests newest-first.
func (s *Store) ListSellerRequests(ctx context.Context, f SellerRequestFilter) ([]SellerRequest, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+sellerRequestCols+sellerRequestFrom+`
		 WHERE ($1 = 0 OR q.seller_id = $1) AND ($2 = 0 OR q.user_id = $2)
		   AND ($3 = 0 OR q.status = $3) AND ($4 = 0 OR q.id < $4)
		 ORDER BY q.id DESC LIMIT $5`,
		f.SellerID, f.UserID, f.Status, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerRequest, 0, f.Limit)
	for rows.Next() {
		r, err := scanSellerRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ErrSellerRequestDecided: the request already left pending.
var ErrSellerRequestDecided = errors.New("seller request already decided")

// DecideSellerRequest moves one pending request to approved / rejected /
// cancelled. The guard on (id, seller, pending) makes a double decide a
// conflict, not a second credit.
func (s *Store) DecideSellerRequest(ctx context.Context, id, sellerID int64, status int16, note string, transferID int64) (SellerRequest, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE seller_requests SET status = $3, decision_note = $4,
		        transfer_id = nullif($5::bigint, 0), decided_at = now()
		 WHERE id = $1 AND ($2 = 0 OR seller_id = $2) AND status = 1`,
		id, sellerID, status, note, transferID)
	if err != nil {
		return SellerRequest{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, gerr := s.GetSellerRequest(ctx, id); gerr == nil {
			return SellerRequest{}, ErrSellerRequestDecided
		}
		return SellerRequest{}, ErrNotFound
	}
	return s.GetSellerRequest(ctx, id)
}

// ─── disputes ────────────────────────────────────────────────────────────────

// SellerDispute is one user's complaint against a seller.
type SellerDispute struct {
	ID         int64      `json:"id,string"`
	TransferID int64      `json:"transfer_id,string,omitempty"`
	SellerID   int64      `json:"seller_id,string"`
	UserID     int64      `json:"user_id,string"`
	Reason     string     `json:"reason"`
	Status     int16      `json:"-"`
	Resolution string     `json:"resolution,omitempty"`
	ResolvedBy int64      `json:"resolved_by,string,omitempty"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	// Joined.
	Username       string `json:"username"`
	FullName       string `json:"full_name"`
	AvatarURL      string `json:"avatar_url,omitempty"`
	SellerUsername string `json:"seller_username"`
	SellerName     string `json:"seller_name"`
}

const sellerDisputeCols = `d.id, coalesce(d.transfer_id,0), d.seller_id, d.user_id, d.reason, d.status,
	d.resolution, coalesce(d.resolved_by,0), d.resolved_at, d.created_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
	su.username, coalesce(sp.full_name,'')`

const sellerDisputeFrom = ` FROM seller_disputes d
	JOIN users u ON u.id = d.user_id
	LEFT JOIN profiles p ON p.user_id = d.user_id
	JOIN users su ON su.id = d.seller_id
	LEFT JOIN profiles sp ON sp.user_id = d.seller_id`

func scanSellerDispute(row rowScanner) (SellerDispute, error) {
	var d SellerDispute
	err := row.Scan(&d.ID, &d.TransferID, &d.SellerID, &d.UserID, &d.Reason, &d.Status,
		&d.Resolution, &d.ResolvedBy, &d.ResolvedAt, &d.CreatedAt,
		&d.Username, &d.FullName, &d.AvatarURL, &d.SellerUsername, &d.SellerName)
	if noRows(err) {
		return SellerDispute{}, ErrNotFound
	}
	return d, err
}

// CreateSellerDispute files a dispute and, when it points at a transfer,
// flips that transfer to disputed in the same transaction.
func (s *Store) CreateSellerDispute(ctx context.Context, d SellerDispute) (SellerDispute, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerDispute{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO seller_disputes (id, transfer_id, seller_id, user_id, reason)
		 VALUES ($1, nullif($2::bigint,0), $3, $4, $5)`,
		d.ID, d.TransferID, d.SellerID, d.UserID, d.Reason); err != nil {
		return SellerDispute{}, err
	}
	if d.TransferID > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE seller_transfers SET status = $2, updated_at = now() WHERE id = $1`,
			d.TransferID, SellerTransferDisputed); err != nil {
			return SellerDispute{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return SellerDispute{}, err
	}
	return s.GetSellerDispute(ctx, d.ID)
}

// GetSellerDispute reads one dispute with both parties joined.
func (s *Store) GetSellerDispute(ctx context.Context, id int64) (SellerDispute, error) {
	return scanSellerDispute(s.pool.QueryRow(ctx,
		`SELECT `+sellerDisputeCols+sellerDisputeFrom+` WHERE d.id = $1`, id))
}

// SellerDisputeFilter narrows a disputes page. PartyID matches either side —
// the screen a user and a seller share ("disputes I'm part of").
type SellerDisputeFilter struct {
	SellerID int64
	UserID   int64
	PartyID  int64
	Status   int16
	BeforeID int64
	Limit    int
}

// ListSellerDisputes pages disputes newest-first.
func (s *Store) ListSellerDisputes(ctx context.Context, f SellerDisputeFilter) ([]SellerDispute, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+sellerDisputeCols+sellerDisputeFrom+`
		 WHERE ($1 = 0 OR d.seller_id = $1) AND ($2 = 0 OR d.user_id = $2)
		   AND ($3 = 0 OR d.seller_id = $3 OR d.user_id = $3)
		   AND ($4 = 0 OR d.status = $4) AND ($5 = 0 OR d.id < $5)
		 ORDER BY d.id DESC LIMIT $6`,
		f.SellerID, f.UserID, f.PartyID, f.Status, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerDispute, 0, f.Limit)
	for rows.Next() {
		d, err := scanSellerDispute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolveSellerDispute closes a dispute and moves the disputed transfer to
// its final status (completed or failed) in one transaction.
func (s *Store) ResolveSellerDispute(ctx context.Context, id int64, status int16, resolution string, by int64, transferStatus int16) (SellerDispute, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerDispute{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var transferID int64
	err = tx.QueryRow(ctx,
		`UPDATE seller_disputes SET status = $2, resolution = $3, resolved_by = $4, resolved_at = now()
		 WHERE id = $1 AND status = 1
		 RETURNING coalesce(transfer_id, 0)`,
		id, status, resolution, by,
	).Scan(&transferID)
	if noRows(err) {
		return SellerDispute{}, ErrNotFound
	}
	if err != nil {
		return SellerDispute{}, err
	}
	if transferID > 0 && transferStatus > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE seller_transfers SET status = $2, status_note = $3, updated_at = now() WHERE id = $1`,
			transferID, transferStatus, resolution); err != nil {
			return SellerDispute{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return SellerDispute{}, err
	}
	return s.GetSellerDispute(ctx, id)
}

// SellerDisputeMessage is one line of a dispute's conversation. SenderID 0
// is the system (resolution notes, status changes).
type SellerDisputeMessage struct {
	ID        int64     `json:"id,string"`
	DisputeID int64     `json:"dispute_id,string"`
	SenderID  int64     `json:"sender_id,string"`
	Sender    string    `json:"sender,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// AddSellerDisputeMessage appends one message to an open dispute's thread.
func (s *Store) AddSellerDisputeMessage(ctx context.Context, m SellerDisputeMessage) (SellerDisputeMessage, error) {
	err := s.pool.QueryRow(ctx,
		`INSERT INTO seller_dispute_messages (id, dispute_id, sender_id, body)
		 VALUES ($1, $2, $3, $4) RETURNING created_at`,
		m.ID, m.DisputeID, m.SenderID, m.Body,
	).Scan(&m.CreatedAt)
	return m, err
}

// ListSellerDisputeMessages reads the thread oldest-first (a chat screen).
func (s *Store) ListSellerDisputeMessages(ctx context.Context, disputeID, afterID int64, limit int) ([]SellerDisputeMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.dispute_id, m.sender_id, coalesce(u.username, ''), m.body, m.created_at
		 FROM seller_dispute_messages m
		 LEFT JOIN users u ON u.id = m.sender_id
		 WHERE m.dispute_id = $1 AND ($2 = 0 OR m.id > $2)
		 ORDER BY m.id LIMIT $3`, disputeID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerDisputeMessage, 0, 32)
	for rows.Next() {
		var m SellerDisputeMessage
		if err := rows.Scan(&m.ID, &m.DisputeID, &m.SenderID, &m.Sender, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
