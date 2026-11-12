package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Coin recharge: the user picks a package (fiat price → coins), pays the
// platform's receiving account for a method, uploads the proof and waits.
// Approval credits the coins through the ledger (kind top-up, ref
// "recharge:<id>") so a retried approve credits once, and the statement shows
// exactly which request every top-up came from.

// Recharge request statuses (same values as withdrawals).
const (
	RechargePending  int16 = 0
	RechargeApproved int16 = 1
	RechargeRejected int16 = 2
)

// ErrRechargeDecided: the request was already approved or rejected.
var ErrRechargeDecided = errors.New("recharge already decided")

// ─── packages ────────────────────────────────────────────────────────────────

// RechargePackage is one thing a user can buy.
type RechargePackage struct {
	ID         int64     `json:"id,string"`
	Title      string    `json:"title"`
	CountryID  int16     `json:"country_id"` // 0 = everywhere
	Currency   string    `json:"currency"`
	PriceMinor int64     `json:"price_minor"`
	Coins      int64     `json:"coins"`
	BonusCoins int64     `json:"bonus_coins"`
	Status     int16     `json:"status"`
	SortOrder  int       `json:"sort_order"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

const rechargePackageCols = `id, title, coalesce(country_id,0), currency, price_minor, coins, bonus_coins,
	status, sort_order, created_at, updated_at`

func scanRechargePackage(row rowScanner) (RechargePackage, error) {
	var p RechargePackage
	err := row.Scan(&p.ID, &p.Title, &p.CountryID, &p.Currency, &p.PriceMinor, &p.Coins, &p.BonusCoins,
		&p.Status, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt)
	if noRows(err) {
		return RechargePackage{}, ErrNotFound
	}
	return p, err
}

// ListRechargePackages returns every package (console) or, with activeOnly,
// the ones a user from countryID may buy: theirs plus the global ones.
func (s *Store) ListRechargePackages(ctx context.Context, activeOnly bool, countryID int16) ([]RechargePackage, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rechargePackageCols+` FROM recharge_packages
		 WHERE ($1::bool = FALSE OR (status = 1 AND (country_id IS NULL OR country_id = $2)))
		 ORDER BY sort_order, price_minor, id`, activeOnly, countryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RechargePackage, 0, 16)
	for rows.Next() {
		p, err := scanRechargePackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetRechargePackage reads one package.
func (s *Store) GetRechargePackage(ctx context.Context, id int64) (RechargePackage, error) {
	return scanRechargePackage(s.pool.QueryRow(ctx,
		`SELECT `+rechargePackageCols+` FROM recharge_packages WHERE id = $1`, id))
}

// UpsertRechargePackage inserts (new ID) or rewrites (existing ID) a package.
func (s *Store) UpsertRechargePackage(ctx context.Context, p RechargePackage) (RechargePackage, error) {
	var country *int16
	if p.CountryID > 0 {
		c := p.CountryID
		country = &c
	}
	return scanRechargePackage(s.pool.QueryRow(ctx,
		`INSERT INTO recharge_packages (id, title, country_id, currency, price_minor, coins, bonus_coins, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (id) DO UPDATE SET
		   title = EXCLUDED.title, country_id = EXCLUDED.country_id, currency = EXCLUDED.currency,
		   price_minor = EXCLUDED.price_minor, coins = EXCLUDED.coins, bonus_coins = EXCLUDED.bonus_coins,
		   status = EXCLUDED.status, sort_order = EXCLUDED.sort_order, updated_at = now()
		 RETURNING `+rechargePackageCols,
		p.ID, p.Title, country, p.Currency, p.PriceMinor, p.Coins, p.BonusCoins, p.Status, p.SortOrder))
}

// DeleteRechargePackage removes a package nobody has bought through; one
// with history is switched off instead so old requests keep their reference.
func (s *Store) DeleteRechargePackage(ctx context.Context, id int64) (deleted bool, err error) {
	var used bool
	if err = s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM recharge_requests WHERE package_id = $1)`, id).Scan(&used); err != nil {
		return false, err
	}
	if used {
		_, err = s.pool.Exec(ctx, `UPDATE recharge_packages SET status = 0, updated_at = now() WHERE id = $1`, id)
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM recharge_packages WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, ErrNotFound
	}
	return true, nil
}

// ─── methods ─────────────────────────────────────────────────────────────────

// RechargeMethod is one receiving account the user can pay into.
type RechargeMethod struct {
	ID           int64     `json:"id,string"`
	Name         string    `json:"name"`
	Title        string    `json:"title"`
	AccountTitle string    `json:"account_title"`
	AccountNo    string    `json:"account_no"`
	Instructions string    `json:"instructions"`
	CountryID    int16     `json:"country_id"` // 0 = everywhere
	Status       int16     `json:"status"`
	SortOrder    int       `json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

const rechargeMethodCols = `id, name, title, account_title, account_no, instructions, coalesce(country_id,0),
	status, sort_order, created_at, updated_at`

func scanRechargeMethod(row rowScanner) (RechargeMethod, error) {
	var m RechargeMethod
	err := row.Scan(&m.ID, &m.Name, &m.Title, &m.AccountTitle, &m.AccountNo, &m.Instructions, &m.CountryID,
		&m.Status, &m.SortOrder, &m.CreatedAt, &m.UpdatedAt)
	if noRows(err) {
		return RechargeMethod{}, ErrNotFound
	}
	return m, err
}

// ListRechargeMethods returns every method (console) or, with activeOnly,
// the ones a user from countryID may pay through.
func (s *Store) ListRechargeMethods(ctx context.Context, activeOnly bool, countryID int16) ([]RechargeMethod, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rechargeMethodCols+` FROM recharge_methods
		 WHERE ($1::bool = FALSE OR (status = 1 AND (country_id IS NULL OR country_id = $2)))
		 ORDER BY sort_order, id`, activeOnly, countryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RechargeMethod, 0, 8)
	for rows.Next() {
		m, err := scanRechargeMethod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetRechargeMethod reads one method.
func (s *Store) GetRechargeMethod(ctx context.Context, id int64) (RechargeMethod, error) {
	return scanRechargeMethod(s.pool.QueryRow(ctx,
		`SELECT `+rechargeMethodCols+` FROM recharge_methods WHERE id = $1`, id))
}

// UpsertRechargeMethod inserts (new ID) or rewrites (existing ID) a method.
func (s *Store) UpsertRechargeMethod(ctx context.Context, m RechargeMethod) (RechargeMethod, error) {
	var country *int16
	if m.CountryID > 0 {
		c := m.CountryID
		country = &c
	}
	return scanRechargeMethod(s.pool.QueryRow(ctx,
		`INSERT INTO recharge_methods (id, name, title, account_title, account_no, instructions, country_id, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (id) DO UPDATE SET
		   name = EXCLUDED.name, title = EXCLUDED.title, account_title = EXCLUDED.account_title,
		   account_no = EXCLUDED.account_no, instructions = EXCLUDED.instructions, country_id = EXCLUDED.country_id,
		   status = EXCLUDED.status, sort_order = EXCLUDED.sort_order, updated_at = now()
		 RETURNING `+rechargeMethodCols,
		m.ID, m.Name, m.Title, m.AccountTitle, m.AccountNo, m.Instructions, country, m.Status, m.SortOrder))
}

// DeleteRechargeMethod removes a method nobody has paid through; one with
// history is switched off instead.
func (s *Store) DeleteRechargeMethod(ctx context.Context, id int64) (deleted bool, err error) {
	var used bool
	if err = s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM recharge_requests WHERE method_id = $1)`, id).Scan(&used); err != nil {
		return false, err
	}
	if used {
		_, err = s.pool.Exec(ctx, `UPDATE recharge_methods SET status = 0, updated_at = now() WHERE id = $1`, id)
		return false, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM recharge_methods WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, ErrNotFound
	}
	return true, nil
}

// ─── requests ────────────────────────────────────────────────────────────────

// RechargeRequest is one payment claim, with the payer joined for the console.
type RechargeRequest struct {
	ID            int64      `json:"id,string"`
	UserID        int64      `json:"user_id,string"`
	PackageID     int64      `json:"package_id,string"`
	PackageTitle  string     `json:"package_title"`
	Currency      string     `json:"currency"`
	PriceMinor    int64      `json:"price_minor"`
	Coins         int64      `json:"coins"`
	MethodID      int64      `json:"method_id,string"`
	MethodName    string     `json:"method_name"`
	AccountTitle  string     `json:"account_title"`
	AccountNo     string     `json:"account_no"`
	CountryID     int16      `json:"country_id"`
	ScreenshotKey string     `json:"screenshot_key"`
	UserNote      string     `json:"user_note"`
	Status        int16      `json:"status"`
	Note          string     `json:"note"`
	CreditedCoins int64      `json:"credited_coins"`
	DecidedBy     int64      `json:"decided_by,string"`
	DecidedAt     *time.Time `json:"decided_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	// Payer (joined).
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

const rechargeCols = `q.id, q.user_id, q.package_id, q.package_title, q.currency, q.price_minor, q.coins,
	q.method_id, q.method_name, q.account_title, q.account_no, coalesce(q.country_id,0),
	q.screenshot_key, q.user_note, q.status, q.note, q.credited_coins, coalesce(q.decided_by,0), q.decided_at, q.created_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')`

const rechargeFrom = ` FROM recharge_requests q
	JOIN users u ON u.id = q.user_id
	LEFT JOIN profiles p ON p.user_id = q.user_id`

func scanRecharge(row rowScanner) (RechargeRequest, error) {
	var r RechargeRequest
	err := row.Scan(&r.ID, &r.UserID, &r.PackageID, &r.PackageTitle, &r.Currency, &r.PriceMinor, &r.Coins,
		&r.MethodID, &r.MethodName, &r.AccountTitle, &r.AccountNo, &r.CountryID,
		&r.ScreenshotKey, &r.UserNote, &r.Status, &r.Note, &r.CreditedCoins, &r.DecidedBy, &r.DecidedAt, &r.CreatedAt,
		&r.Username, &r.FullName, &r.AvatarURL)
	if noRows(err) {
		return RechargeRequest{}, ErrNotFound
	}
	return r, err
}

func collectRecharges(rows pgx.Rows, limit int) ([]RechargeRequest, error) {
	out := make([]RechargeRequest, 0, limit)
	for rows.Next() {
		r, err := scanRecharge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CreateRechargeInput is a validated claim about to be queued.
type CreateRechargeInput struct {
	ID            int64
	UserID        int64
	Package       RechargePackage
	Method        RechargeMethod
	CountryID     int16
	ScreenshotKey string
	UserNote      string
	IdemKey       string
}

// CreateRecharge queues the claim. Nothing moves until a reviewer approves.
// A replayed IdemKey returns the existing row with applied=false.
func (s *Store) CreateRecharge(ctx context.Context, in CreateRechargeInput) (RechargeRequest, bool, error) {
	var country *int16
	if in.CountryID > 0 {
		c := in.CountryID
		country = &c
	}
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO recharge_requests (id, user_id, package_id, package_title, currency, price_minor, coins,
		                                method_id, method_name, account_title, account_no, country_id,
		                                screenshot_key, user_note, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		in.ID, in.UserID, in.Package.ID, in.Package.Title, in.Package.Currency, in.Package.PriceMinor,
		in.Package.Coins+in.Package.BonusCoins,
		in.Method.ID, in.Method.Name, in.Method.AccountTitle, in.Method.AccountNo, country,
		in.ScreenshotKey, in.UserNote, in.IdemKey,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		prev, perr := scanRecharge(s.pool.QueryRow(ctx, `SELECT `+rechargeCols+rechargeFrom+` WHERE q.idem_key = $1`, in.IdemKey))
		return prev, false, perr
	}
	if err != nil {
		return RechargeRequest{}, false, err
	}
	req, err := scanRecharge(s.pool.QueryRow(ctx, `SELECT `+rechargeCols+rechargeFrom+` WHERE q.id = $1`, id))
	return req, true, err
}

// GetRecharge reads one request.
func (s *Store) GetRecharge(ctx context.Context, id int64) (RechargeRequest, error) {
	return scanRecharge(s.pool.QueryRow(ctx, `SELECT `+rechargeCols+rechargeFrom+` WHERE q.id = $1`, id))
}

// UserRecharges pages one account's requests, newest first.
func (s *Store) UserRecharges(ctx context.Context, userID, beforeID int64, limit int) ([]RechargeRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+rechargeCols+rechargeFrom+`
		 WHERE q.user_id = $1 AND q.id < $2 ORDER BY q.id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRecharges(rows, limit)
}

// PendingRecharges counts what the user has submitted and not yet heard on.
func (s *Store) PendingRecharges(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM recharge_requests WHERE user_id = $1 AND status = 0`, userID).Scan(&n)
	return n, err
}

// RechargeTotals is one account's approved recharge picture.
type RechargeTotals struct {
	Count        int64 `json:"count"`
	Coins        int64 `json:"coins"`
	PendingCount int64 `json:"pending_count"`
}

// UserRechargeTotals sums approved recharges (what was actually credited).
func (s *Store) UserRechargeTotals(ctx context.Context, userID int64) (RechargeTotals, error) {
	var t RechargeTotals
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status = 1), coalesce(sum(credited_coins) FILTER (WHERE status = 1),0),
		        count(*) FILTER (WHERE status = 0)
		 FROM recharge_requests WHERE user_id = $1`, userID).Scan(&t.Count, &t.Coins, &t.PendingCount)
	return t, err
}

// ListRecharges pages the console queue: one status (or all when < 0),
// optionally one user, newest first.
func (s *Store) ListRecharges(ctx context.Context, status int16, userID, beforeID int64, limit int) ([]RechargeRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+rechargeCols+rechargeFrom+`
		 WHERE ($1::smallint < 0 OR q.status = $1)
		   AND ($2::bigint = 0 OR q.user_id = $2)
		   AND q.id < $3
		 ORDER BY q.id DESC LIMIT $4`, status, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRecharges(rows, limit)
}

// RechargeStats is the console header.
type RechargeStats struct {
	Pending       int64 `json:"pending"`
	PendingCoins  int64 `json:"pending_coins"`
	Approved      int64 `json:"approved"`
	ApprovedCoins int64 `json:"approved_coins"`
	Rejected      int64 `json:"rejected"`
}

// RechargeStatsAll counts the whole table by status.
func (s *Store) RechargeStatsAll(ctx context.Context) (RechargeStats, error) {
	var st RechargeStats
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status = 0), coalesce(sum(coins) FILTER (WHERE status = 0),0),
		        count(*) FILTER (WHERE status = 1), coalesce(sum(credited_coins) FILTER (WHERE status = 1),0),
		        count(*) FILTER (WHERE status = 2)
		 FROM recharge_requests`).Scan(&st.Pending, &st.PendingCoins, &st.Approved, &st.ApprovedCoins, &st.Rejected)
	return st, err
}

// DecideRechargeInput is one reviewer decision.
type DecideRechargeInput struct {
	ID      int64
	Approve bool
	AdminID int64
	Note    string
	// Coins overrides the credited amount on approve (0 = the request's).
	Coins   int64
	EntryID int64
}

// DecideRecharge approves (credits the coins) or rejects a pending request
// in one transaction. The UPDATE is guarded on status = 0 so two reviewers
// deciding at once yield one winner; the ledger ref "recharge:<id>" makes a
// retried credit a no-op. Returns the request and, on approve, the balance.
func (s *Store) DecideRecharge(ctx context.Context, in DecideRechargeInput) (RechargeRequest, Balance, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RechargeRequest{}, Balance{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	status := RechargeRejected
	if in.Approve {
		status = RechargeApproved
	}
	var userID, coins int64
	var methodName, pkgTitle string
	err = tx.QueryRow(ctx,
		`UPDATE recharge_requests
		 SET status = $2, note = $3, decided_by = $4, decided_at = now(),
		     credited_coins = CASE WHEN $2 = 1 THEN CASE WHEN $5::bigint > 0 THEN $5 ELSE coins END ELSE 0 END
		 WHERE id = $1 AND status = 0
		 RETURNING user_id, credited_coins, method_name, package_title`,
		in.ID, status, in.Note, in.AdminID, in.Coins,
	).Scan(&userID, &coins, &methodName, &pkgTitle)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if e := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM recharge_requests WHERE id = $1)`, in.ID).Scan(&exists); e != nil {
			return RechargeRequest{}, Balance{}, e
		}
		if !exists {
			return RechargeRequest{}, Balance{}, ErrNotFound
		}
		return RechargeRequest{}, Balance{}, ErrRechargeDecided
	}
	if err != nil {
		return RechargeRequest{}, Balance{}, err
	}

	var bal Balance
	if in.Approve && coins > 0 {
		if _, err = tx.Exec(ctx,
			`INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
			return RechargeRequest{}, Balance{}, err
		}
		note := "Recharge via " + methodName
		if pkgTitle != "" {
			note = "Recharge: " + pkgTitle + " via " + methodName
		}
		err = tx.QueryRow(ctx,
			`WITH ins AS (
			     INSERT INTO wallet_entries (id, user_id, kind, coins, ref, actor_id, note)
			     VALUES ($1, $2, $3, $4, $5, nullif($6::bigint, 0), $7)
			     ON CONFLICT (ref) DO NOTHING
			     RETURNING user_id
			 ), moved AS (
			     UPDATE wallets w SET coins = w.coins + $4, rev = w.rev + 1, updated_at = now()
			     FROM ins WHERE w.user_id = ins.user_id
			     RETURNING w.coins, w.diamonds, w.beans, w.rev
			 )
			 SELECT coins, diamonds, beans, rev FROM moved
			 UNION ALL
			 SELECT w.coins, w.diamonds, w.beans, w.rev FROM wallets w
			 WHERE w.user_id = $2 AND NOT EXISTS (SELECT 1 FROM ins)
			 LIMIT 1`,
			in.EntryID, userID, WalletTopup, coins, "recharge:"+strconv.FormatInt(in.ID, 10), in.AdminID, note,
		).Scan(&bal.Coins, &bal.Diamonds, &bal.Beans, &bal.Rev)
		if err != nil {
			return RechargeRequest{}, Balance{}, err
		}
		// Wake PURCHASED_COINS campaign rules for this buyer.
		if err := MarkRewardDirty(ctx, tx, userID, RewardDirtyPurchase, RewardRoleDebounce); err != nil {
			return RechargeRequest{}, Balance{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return RechargeRequest{}, Balance{}, err
	}
	req, err := scanRecharge(s.pool.QueryRow(ctx, `SELECT `+rechargeCols+rechargeFrom+` WHERE q.id = $1`, in.ID))
	return req, bal, err
}
