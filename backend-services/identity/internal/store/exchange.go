package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Currency exchange with the system: a user converts their own balance into
// another currency at a configured rate minus a configured fee, credited
// instantly. No second user, no statuses, no disputes — the row is the
// record. Entirely separate from transfers (transfers.go).

// ErrExchangeCap: the rolling-window limit for this pair would be exceeded.
var ErrExchangeCap = errors.New("exchange window cap exceeded")

// ExchangeRecord is one completed conversion. Amount is in the from-currency;
// converted / fee / received are in the to-currency. Rate and fee basis
// points are frozen per record so history stays truthful after rule changes.
type ExchangeRecord struct {
	ID            int64     `json:"id,string"`
	UserID        int64     `json:"user_id,string"`
	FromCurrency  string    `json:"from_currency"`
	ToCurrency    string    `json:"to_currency"`
	Amount        int64     `json:"amount"`
	Converted     int64     `json:"converted"`
	FeeAmount     int64     `json:"fee_amount"`
	Received      int64     `json:"received"`
	RateBps       int64     `json:"rate_bps"`
	FeeBps        int64     `json:"fee_bps"`
	FeeReceiverID int64     `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	// Joined.
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

const exchangeCols = `x.id, x.user_id, x.from_currency, x.to_currency, x.amount, x.converted,
	x.fee_amount, x.received, x.rate_bps, x.fee_bps, coalesce(x.fee_receiver_id,0), x.created_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')`

const exchangeFrom = ` FROM exchange_records x
	JOIN users u ON u.id = x.user_id
	LEFT JOIN profiles p ON p.user_id = x.user_id`

func scanExchange(row rowScanner) (ExchangeRecord, error) {
	var x ExchangeRecord
	err := row.Scan(&x.ID, &x.UserID, &x.FromCurrency, &x.ToCurrency, &x.Amount, &x.Converted,
		&x.FeeAmount, &x.Received, &x.RateBps, &x.FeeBps, &x.FeeReceiverID, &x.CreatedAt,
		&x.Username, &x.FullName, &x.AvatarURL)
	if noRows(err) {
		return ExchangeRecord{}, ErrNotFound
	}
	return x, err
}

// ExchangeWindowUsed sums what the user already exchanged on one pair inside
// the rolling window — one indexed range scan.
func (s *Store) ExchangeWindowUsed(ctx context.Context, userID int64, from, to string, days int) (int64, error) {
	if days < 1 {
		days = 1
	}
	var used int64
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(amount), 0) FROM exchange_records
		 WHERE user_id = $1 AND from_currency = $2 AND to_currency = $3
		   AND created_at > now() - make_interval(days => $4)`,
		userID, from, to, days,
	).Scan(&used)
	return used, err
}

// ExchangeConvertInput is one conversion, priced by the caller. EntryIDs are
// pre-minted snowflakes for the up-to-three ledger rows.
type ExchangeConvertInput struct {
	ID            int64
	EntryIDs      [3]int64
	UserID        int64
	FromCurrency  string
	ToCurrency    string
	Amount        int64 // debited, in FromCurrency
	Converted     int64 // Amount × rate, in ToCurrency
	FeeAmount     int64 // kept by FeeReceiverID, in ToCurrency
	Received      int64 // Converted − FeeAmount
	RateBps       int64
	FeeBps        int64
	FeeReceiverID int64
	IdemKey       string
	// Rolling-window cap for this pair. 0 = no cap.
	WindowMax  int64
	WindowDays int
}

// ExchangeConvert records the conversion and moves the money in one
// transaction: window check, the record (unique on idem_key — a replay
// returns the original with applied=false), debit the from-currency, credit
// the to-currency, credit the fee account. An overdraft surfaces as
// ErrInsufficientFunds; the window cap as ErrExchangeCap.
func (s *Store) ExchangeConvert(ctx context.Context, in ExchangeConvertInput) (ExchangeRecord, Balance, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ExchangeRecord{}, Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if in.WindowMax > 0 {
		var used int64
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(sum(amount), 0) FROM exchange_records
			 WHERE user_id = $1 AND from_currency = $2 AND to_currency = $3
			   AND created_at > now() - make_interval(days => $4)`,
			in.UserID, in.FromCurrency, in.ToCurrency, in.WindowDays,
		).Scan(&used); err != nil {
			return ExchangeRecord{}, Balance{}, false, err
		}
		if used+in.Amount > in.WindowMax {
			return ExchangeRecord{}, Balance{}, false, ErrExchangeCap
		}
	}

	var inserted int64
	err = tx.QueryRow(ctx,
		`INSERT INTO exchange_records
		     (id, user_id, from_currency, to_currency, amount, converted,
		      fee_amount, received, rate_bps, fee_bps, fee_receiver_id, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, nullif($11::bigint,0), $12)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		in.ID, in.UserID, in.FromCurrency, in.ToCurrency, in.Amount, in.Converted,
		in.FeeAmount, in.Received, in.RateBps, in.FeeBps, in.FeeReceiverID, in.IdemKey,
	).Scan(&inserted)
	if noRows(err) {
		// Replay: hand back the conversion that already landed.
		_ = tx.Rollback(ctx)
		var prev ExchangeRecord
		prev, err = scanExchange(s.pool.QueryRow(ctx,
			`SELECT `+exchangeCols+exchangeFrom+` WHERE x.idem_key = $1`, in.IdemKey))
		if err != nil {
			return ExchangeRecord{}, Balance{}, false, err
		}
		bal, berr := s.GetBalance(ctx, in.UserID)
		return prev, bal, false, berr
	}
	if err != nil {
		return ExchangeRecord{}, Balance{}, false, err
	}
	_ = inserted

	ref := strconv.FormatInt(in.ID, 10)
	dc, dd, db := currencyDelta(in.FromCurrency, -in.Amount)
	if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[0], UserID: in.UserID, Kind: WalletExchangeOut,
		Coins: dc, Diamonds: dd, Beans: db, Ref: "exout:" + ref,
		Note: "Exchange " + in.FromCurrency + " → " + in.ToCurrency,
	}); err != nil {
		if CheckViolation(err) {
			return ExchangeRecord{}, Balance{}, false, ErrInsufficientFunds
		}
		return ExchangeRecord{}, Balance{}, false, err
	}

	cc, cd, cb := currencyDelta(in.ToCurrency, in.Received)
	bal, _, err := s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[1], UserID: in.UserID, Kind: WalletExchangeIn,
		Coins: cc, Diamonds: cd, Beans: cb, Ref: "exin:" + ref,
		Note: "Exchange credit",
	})
	if err != nil {
		return ExchangeRecord{}, Balance{}, false, err
	}

	if in.FeeAmount > 0 && in.FeeReceiverID > 0 {
		fc, fd, fb := currencyDelta(in.ToCurrency, in.FeeAmount)
		if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
			ID: in.EntryIDs[2], UserID: in.FeeReceiverID, Kind: WalletExchangeFee,
			Coins: fc, Diamonds: fd, Beans: fb, Ref: "exfee:" + ref,
			PeerID: in.UserID, Note: "Exchange fee",
		}); err != nil {
			return ExchangeRecord{}, Balance{}, false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return ExchangeRecord{}, Balance{}, false, err
	}
	x, err := scanExchange(s.pool.QueryRow(ctx,
		`SELECT `+exchangeCols+exchangeFrom+` WHERE x.id = $1`, in.ID))
	return x, bal, true, err
}

// ExchangeFilter narrows an exchanges page.
type ExchangeFilter struct {
	UserID   int64
	From, To time.Time
	BeforeID int64
	Limit    int
}

// ListExchanges pages conversions newest-first with the user joined.
func (s *Store) ListExchanges(ctx context.Context, f ExchangeFilter) ([]ExchangeRecord, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.UserID > 0 {
		add("x.user_id = $%d", f.UserID)
	}
	if !f.From.IsZero() {
		add("x.created_at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		add("x.created_at < $%d", f.To)
	}
	if f.BeforeID > 0 {
		add("x.id < $%d", f.BeforeID)
	}
	args = append(args, f.Limit)
	rows, err := s.pool.Query(ctx,
		`SELECT `+exchangeCols+exchangeFrom+`
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY x.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ExchangeRecord, 0, f.Limit)
	for rows.Next() {
		x, err := scanExchange(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ExchangeTotals is one user's numbers: amount exchanged (from-currency side)
// today / this week / this month / ever, plus the count and fees paid.
type ExchangeTotals struct {
	Today int64 `json:"today"`
	Week  int64 `json:"week"`
	Month int64 `json:"month"`
	Total int64 `json:"total"`
	Count int64 `json:"count"`
	Fees  int64 `json:"fees"`
}

// GetExchangeTotals aggregates one user's numbers in one indexed scan.
func (s *Store) GetExchangeTotals(ctx context.Context, userID int64) (ExchangeTotals, error) {
	var t ExchangeTotals
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('day',   now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('week',  now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('month', now())), 0),
		        coalesce(sum(amount), 0), count(*), coalesce(sum(fee_amount), 0)
		 FROM exchange_records WHERE user_id = $1`, userID,
	).Scan(&t.Today, &t.Week, &t.Month, &t.Total, &t.Count, &t.Fees)
	return t, err
}
