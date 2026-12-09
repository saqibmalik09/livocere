package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Withdrawal statuses.
const (
	WithdrawPending  int16 = 0
	WithdrawApproved int16 = 1
	WithdrawRejected int16 = 2
)

// PaymentMethod is one way a creator can be paid.
type PaymentMethod struct {
	ID           int64     `json:"id,string"`
	Name         string    `json:"name"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Message      string    `json:"message"`
	AccountLabel string    `json:"account_label"`
	CountryID    int16     `json:"country_id"` // 0 = everywhere
	MinDiamonds  int64     `json:"min_diamonds"`
	MaxDiamonds  int64     `json:"max_diamonds"`
	Status       int16     `json:"status"`  // 1 open (can withdraw) · 0 closed
	Visible      bool      `json:"visible"` // listed in the app even when closed
	ListingKey   string    `json:"listing_key"`
	SortOrder    int       `json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const paymentMethodCols = `id, name, title, description, message, account_label, coalesce(country_id,0),
	min_diamonds, max_diamonds, status, visible, listing_key, sort_order, created_at, updated_at`

func scanPaymentMethod(row rowScanner) (PaymentMethod, error) {
	var m PaymentMethod
	err := row.Scan(&m.ID, &m.Name, &m.Title, &m.Description, &m.Message, &m.AccountLabel, &m.CountryID,
		&m.MinDiamonds, &m.MaxDiamonds, &m.Status, &m.Visible, &m.ListingKey, &m.SortOrder, &m.CreatedAt, &m.UpdatedAt)
	if noRows(err) {
		return PaymentMethod{}, ErrNotFound
	}
	return m, err
}

// ListPaymentMethods returns every method (console) or, with forUser, the
// ones a user from countryID may see: theirs plus the global ones. Closed
// methods still list when visible; the app marks them disabled.
func (s *Store) ListPaymentMethods(ctx context.Context, forUser bool, countryID int16) ([]PaymentMethod, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+paymentMethodCols+` FROM payment_methods
		 WHERE ($1::bool = FALSE OR (visible = TRUE AND (country_id IS NULL OR country_id = $2)))
		 ORDER BY sort_order, id`, forUser, countryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PaymentMethod, 0, 16)
	for rows.Next() {
		m, err := scanPaymentMethod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetPaymentMethod reads one method.
func (s *Store) GetPaymentMethod(ctx context.Context, id int64) (PaymentMethod, error) {
	return scanPaymentMethod(s.pool.QueryRow(ctx,
		`SELECT `+paymentMethodCols+` FROM payment_methods WHERE id = $1`, id))
}

// UpsertPaymentMethod inserts (ID new) or rewrites (ID existing) a method.
func (s *Store) UpsertPaymentMethod(ctx context.Context, m PaymentMethod) (PaymentMethod, error) {
	var country *int16
	if m.CountryID > 0 {
		c := m.CountryID
		country = &c
	}
	return scanPaymentMethod(s.pool.QueryRow(ctx,
		`INSERT INTO payment_methods (id, name, title, description, message, account_label, country_id,
		                              min_diamonds, max_diamonds, status, visible, listing_key, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		 ON CONFLICT (id) DO UPDATE SET
		   name = EXCLUDED.name, title = EXCLUDED.title, description = EXCLUDED.description,
		   message = EXCLUDED.message, account_label = EXCLUDED.account_label, country_id = EXCLUDED.country_id,
		   min_diamonds = EXCLUDED.min_diamonds, max_diamonds = EXCLUDED.max_diamonds,
		   status = EXCLUDED.status, visible = EXCLUDED.visible, listing_key = EXCLUDED.listing_key,
		   sort_order = EXCLUDED.sort_order, updated_at = now()
		 RETURNING `+paymentMethodCols,
		m.ID, m.Name, m.Title, m.Description, m.Message, m.AccountLabel, country,
		m.MinDiamonds, m.MaxDiamonds, m.Status, m.Visible, m.ListingKey, m.SortOrder))
}

// DeletePaymentMethod removes a method nobody has asked through; one with
// history is switched off instead so old requests keep their reference.
func (s *Store) DeletePaymentMethod(ctx context.Context, id int64) (deleted bool, err error) {
	var used bool
	if err = s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM withdraw_requests WHERE method_id = $1)`, id).Scan(&used); err != nil {
		return false, err
	}
	if used {
		_, err = s.pool.Exec(ctx, `UPDATE payment_methods SET status = 0, visible = FALSE, updated_at = now() WHERE id = $1`, id)
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM payment_methods WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, ErrNotFound
	}
	return true, nil
}

// UserCountry is the country an account belongs to (0 = unknown).
func (s *Store) UserCountry(ctx context.Context, userID int64) (int16, error) {
	var id *int16
	err := s.pool.QueryRow(ctx, `SELECT country_id FROM users WHERE id = $1`, userID).Scan(&id)
	if noRows(err) {
		return 0, ErrNotFound
	}
	if err != nil || id == nil {
		return 0, err
	}
	return *id, nil
}

// WithdrawRequest is one ask, with the requester joined for the console.
type WithdrawRequest struct {
	ID           int64      `json:"id,string"`
	UserID       int64      `json:"user_id,string"`
	MethodID     int64      `json:"method_id,string"`
	MethodName   string     `json:"method_name"`
	CountryID    int16      `json:"country_id"`
	AccountTitle string     `json:"account_title"`
	AccountNo    string     `json:"account_no"`
	Diamonds     int64      `json:"diamonds"`
	Status       int16      `json:"status"`
	Note         string     `json:"note"`
	DecidedBy    int64      `json:"decided_by,string"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	// Requester (joined).
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

const withdrawCols = `w.id, w.user_id, w.method_id, w.method_name, coalesce(w.country_id,0), w.account_title, w.account_no,
	w.diamonds, w.status, w.note, coalesce(w.decided_by,0), w.decided_at, w.created_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')`

const withdrawFrom = ` FROM withdraw_requests w
	JOIN users u ON u.id = w.user_id
	LEFT JOIN profiles p ON p.user_id = w.user_id`

func scanWithdraw(row rowScanner) (WithdrawRequest, error) {
	var r WithdrawRequest
	err := row.Scan(&r.ID, &r.UserID, &r.MethodID, &r.MethodName, &r.CountryID, &r.AccountTitle, &r.AccountNo,
		&r.Diamonds, &r.Status, &r.Note, &r.DecidedBy, &r.DecidedAt, &r.CreatedAt,
		&r.Username, &r.FullName, &r.AvatarURL)
	if noRows(err) {
		return WithdrawRequest{}, ErrNotFound
	}
	return r, err
}

// CreateWithdrawInput is a validated ask about to hold the diamonds.
type CreateWithdrawInput struct {
	ID           int64
	EntryID      int64
	UserID       int64
	Method       PaymentMethod
	CountryID    int16
	AccountTitle string
	AccountNo    string
	Diamonds     int64
	IdemKey      string
}

// CreateWithdraw writes the request and debits the diamonds in one
// transaction. wallets CHECK (diamonds >= 0) is the balance rule: two asks
// racing for the same diamonds cannot both pass. A replayed IdemKey returns
// the existing row with Applied=false and moves nothing.
func (s *Store) CreateWithdraw(ctx context.Context, in CreateWithdrawInput) (req WithdrawRequest, bal Balance, applied bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return req, bal, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var country *int16
	if in.CountryID > 0 {
		c := in.CountryID
		country = &c
	}
	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO withdraw_requests (id, user_id, method_id, method_name, country_id, account_title, account_no, diamonds, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		in.ID, in.UserID, in.Method.ID, in.Method.Name, country, in.AccountTitle, in.AccountNo, in.Diamonds, in.IdemKey,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = tx.Rollback(ctx)
		prev, perr := scanWithdraw(s.pool.QueryRow(ctx, `SELECT `+withdrawCols+withdrawFrom+` WHERE w.idem_key = $1`, in.IdemKey))
		if perr != nil {
			return req, bal, false, perr
		}
		b, berr := s.GetBalance(ctx, in.UserID)
		return prev, b, false, berr
	}
	if err != nil {
		return req, bal, false, err
	}

	if _, err = tx.Exec(ctx,
		`INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, in.UserID); err != nil {
		return req, bal, false, err
	}
	err = tx.QueryRow(ctx,
		`WITH ins AS (
		     INSERT INTO wallet_entries (id, user_id, kind, diamonds, ref, note)
		     VALUES ($1, $2, $3, $4, $5, $6)
		     RETURNING user_id
		 )
		 UPDATE wallets w SET diamonds = w.diamonds + $4, rev = w.rev + 1, updated_at = now()
		 FROM ins WHERE w.user_id = ins.user_id
		 RETURNING w.coins, w.diamonds, w.beans, w.rev`,
		in.EntryID, in.UserID, WalletPayout, -in.Diamonds, "wd:"+in.IdemKey, "Withdrawal via "+in.Method.Name,
	).Scan(&bal.Coins, &bal.Diamonds, &bal.Beans, &bal.Rev)
	if err != nil {
		if CheckViolation(err) {
			return req, bal, false, ErrInsufficientFunds
		}
		return req, bal, false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return req, bal, false, err
	}
	req, err = scanWithdraw(s.pool.QueryRow(ctx, `SELECT `+withdrawCols+withdrawFrom+` WHERE w.id = $1`, id))
	return req, bal, true, err
}

// UserWithdraws pages one account's requests, newest first.
func (s *Store) UserWithdraws(ctx context.Context, userID, beforeID int64, limit int) ([]WithdrawRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+withdrawCols+withdrawFrom+`
		 WHERE w.user_id = $1 AND w.id < $2 ORDER BY w.id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectWithdraws(rows, limit)
}

// PendingWithdrawDiamonds is what the user has asked for and not yet heard
// back on (already held out of the balance).
func (s *Store) PendingWithdrawDiamonds(ctx context.Context, userID int64) (int64, int, error) {
	var sum int64
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(diamonds),0), count(*) FROM withdraw_requests WHERE user_id = $1 AND status = 0`, userID,
	).Scan(&sum, &n)
	return sum, n, err
}

// WithdrawCountryCount is the queue folded by the requesters' country.
type WithdrawCountryCount struct {
	CountryID int16 `json:"country_id"`
	Count     int64 `json:"count"`
	Diamonds  int64 `json:"diamonds"`
}

// WithdrawsByCountry counts requests per country for one status (or all
// when status < 0), biggest queue first.
func (s *Store) WithdrawsByCountry(ctx context.Context, status int16) ([]WithdrawCountryCount, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT coalesce(country_id,0), count(*), coalesce(sum(diamonds),0)
		 FROM withdraw_requests
		 WHERE ($1::smallint < 0 OR status = $1)
		 GROUP BY 1 ORDER BY 2 DESC, 1`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]WithdrawCountryCount, 0, 32)
	for rows.Next() {
		var c WithdrawCountryCount
		if err := rows.Scan(&c.CountryID, &c.Count, &c.Diamonds); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListWithdraws pages the console queue: one status (or all when < 0), one
// country (or all when < 0), newest first.
func (s *Store) ListWithdraws(ctx context.Context, status int16, countryID int, beforeID int64, limit int) ([]WithdrawRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+withdrawCols+withdrawFrom+`
		 WHERE ($1::smallint < 0 OR w.status = $1)
		   AND ($2::int < 0 OR coalesce(w.country_id,0) = $2)
		   AND w.id < $3
		 ORDER BY w.id DESC LIMIT $4`, status, countryID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectWithdraws(rows, limit)
}

func collectWithdraws(rows pgx.Rows, limit int) ([]WithdrawRequest, error) {
	out := make([]WithdrawRequest, 0, limit)
	for rows.Next() {
		r, err := scanWithdraw(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ErrWithdrawDecided: the request was already approved or rejected.
var ErrWithdrawDecided = errors.New("withdraw already decided")

// DecideWithdraw approves or rejects a pending request. A rejection credits
// the held diamonds back in the same transaction (ledger kind payout, ref
// "wdr:<id>", so a retried decision cannot refund twice). The UPDATE is
// guarded on status = 0: two moderators deciding at once yield one winner.
func (s *Store) DecideWithdraw(ctx context.Context, id int64, approve bool, adminID int64, note string, refundEntryID int64) (WithdrawRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return WithdrawRequest{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	status := WithdrawRejected
	if approve {
		status = WithdrawApproved
	}
	var userID, diamonds int64
	var methodName string
	err = tx.QueryRow(ctx,
		`UPDATE withdraw_requests SET status = $2, note = $3, decided_by = $4, decided_at = now()
		 WHERE id = $1 AND status = 0
		 RETURNING user_id, diamonds, method_name`, id, status, note, adminID,
	).Scan(&userID, &diamonds, &methodName)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if e := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM withdraw_requests WHERE id = $1)`, id).Scan(&exists); e != nil {
			return WithdrawRequest{}, e
		}
		if !exists {
			return WithdrawRequest{}, ErrNotFound
		}
		return WithdrawRequest{}, ErrWithdrawDecided
	}
	if err != nil {
		return WithdrawRequest{}, err
	}
	if !approve {
		if _, err = tx.Exec(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, diamonds, ref, actor_id, note)
			     VALUES ($1, $2, $3, $4, $5, nullif($6::bigint, 0), $7)
			     ON CONFLICT (ref) DO NOTHING
			     RETURNING user_id
			 )
			 UPDATE wallets w SET diamonds = w.diamonds + $4, rev = w.rev + 1, updated_at = now()
			 FROM ins WHERE w.user_id = ins.user_id`,
			refundEntryID, userID, WalletPayout, diamonds, "wdr:"+strconv.FormatInt(id, 10), adminID,
			"Withdrawal refunded ("+methodName+")",
		); err != nil {
			return WithdrawRequest{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return WithdrawRequest{}, err
	}
	return scanWithdraw(s.pool.QueryRow(ctx, `SELECT `+withdrawCols+withdrawFrom+` WHERE w.id = $1`, id))
}

// WithdrawStats is the console header: how much sits in each state.
type WithdrawStats struct {
	Pending         int64 `json:"pending"`
	PendingDiamonds int64 `json:"pending_diamonds"`
	Approved        int64 `json:"approved"`
	Rejected        int64 `json:"rejected"`
}

// WithdrawStatsAll counts the whole table by status.
func (s *Store) WithdrawStatsAll(ctx context.Context) (WithdrawStats, error) {
	var st WithdrawStats
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status = 0), coalesce(sum(diamonds) FILTER (WHERE status = 0),0),
		        count(*) FILTER (WHERE status = 1), count(*) FILTER (WHERE status = 2)
		 FROM withdraw_requests`).Scan(&st.Pending, &st.PendingDiamonds, &st.Approved, &st.Rejected)
	return st, err
}
