package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Seller payroll statuses. Same numbering as recharge requests so clients
// can reuse pending/approved/rejected labels.
const (
	SellerPayrollPending  int16 = 1
	SellerPayrollApproved int16 = 2
	SellerPayrollRejected int16 = 3
)

// ErrSellerPayrollPending: this user already has an open withdraw with this seller.
var ErrSellerPayrollPending = errors.New("seller payroll already pending")

// ErrSellerPayrollDecided: approve/reject raced another decision.
var ErrSellerPayrollDecided = errors.New("seller payroll already decided")

// SellerPayrollRequest is a user asking a coin seller to pay them fiat for
// held diamonds.
type SellerPayrollRequest struct {
	ID                   int64      `json:"id,string"`
	SellerID             int64      `json:"seller_id,string"`
	UserID               int64      `json:"user_id,string"`
	Diamonds             int64      `json:"diamonds"`
	Channel              string     `json:"channel"`
	ExtraMethodName      string     `json:"extra_method_name"`
	ExtraAccountNo       string     `json:"extra_account_no"`
	Note                 string     `json:"note"`
	ScreenshotKey        string     `json:"-"`
	PaymentScreenshotKey string     `json:"-"`
	Status               int16      `json:"-"`
	DecisionNote         string     `json:"decision_note,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	DecidedAt            *time.Time `json:"decided_at,omitempty"`
	Username             string     `json:"username"`
	FullName             string     `json:"full_name"`
	AvatarURL            string     `json:"avatar_url,omitempty"`
	SellerUsername       string     `json:"seller_username"`
	SellerName           string     `json:"seller_name"`
	SellerAvatar         string     `json:"seller_avatar,omitempty"`
}

const sellerPayrollCols = `q.id, q.seller_id, q.user_id, q.diamonds, q.channel, q.extra_method_name,
	q.extra_account_no, q.note, q.screenshot_key, q.payment_screenshot_key, q.status, q.decision_note,
	q.created_at, q.decided_at,
	u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
	su.username, coalesce(sp.full_name,''), coalesce(sp.avatar_url,'')`

const sellerPayrollFrom = ` FROM seller_payroll_requests q
	JOIN users u ON u.id = q.user_id
	LEFT JOIN profiles p ON p.user_id = q.user_id
	JOIN users su ON su.id = q.seller_id
	LEFT JOIN profiles sp ON sp.user_id = q.seller_id`

func scanSellerPayroll(row rowScanner) (SellerPayrollRequest, error) {
	var r SellerPayrollRequest
	err := row.Scan(&r.ID, &r.SellerID, &r.UserID, &r.Diamonds, &r.Channel, &r.ExtraMethodName,
		&r.ExtraAccountNo, &r.Note, &r.ScreenshotKey, &r.PaymentScreenshotKey, &r.Status, &r.DecisionNote,
		&r.CreatedAt, &r.DecidedAt,
		&r.Username, &r.FullName, &r.AvatarURL, &r.SellerUsername, &r.SellerName, &r.SellerAvatar)
	if noRows(err) {
		return SellerPayrollRequest{}, ErrNotFound
	}
	return r, err
}

// CreateSellerPayrollInput is one withdraw a user files against a seller.
type CreateSellerPayrollInput struct {
	ID              int64
	HoldEntryID     int64
	SellerID        int64
	UserID          int64
	Diamonds        int64
	Channel         string
	ExtraMethodName string
	ExtraAccountNo  string
	Note            string
	ScreenshotKey   string
	IdemKey         string
}

// CreateSellerPayroll inserts the request and holds diamonds in one
// transaction. A replayed idem_key returns the original row without holding
// twice. One pending request per (user, seller).
func (s *Store) CreateSellerPayroll(ctx context.Context, in CreateSellerPayrollInput) (SellerPayrollRequest, Balance, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerPayrollRequest{}, Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO seller_payroll_requests
		     (id, seller_id, user_id, diamonds, channel, extra_method_name, extra_account_no, note, screenshot_key, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, nullif($10, ''))
		 ON CONFLICT (idem_key) WHERE idem_key IS NOT NULL DO NOTHING
		 RETURNING id`,
		in.ID, in.SellerID, in.UserID, in.Diamonds, in.Channel, in.ExtraMethodName, in.ExtraAccountNo,
		in.Note, in.ScreenshotKey, in.IdemKey,
	).Scan(&id)
	if noRows(err) {
		_ = tx.Rollback(ctx)
		prev, perr := scanSellerPayroll(s.pool.QueryRow(ctx,
			`SELECT `+sellerPayrollCols+sellerPayrollFrom+` WHERE q.idem_key = $1`, in.IdemKey))
		if perr != nil {
			return SellerPayrollRequest{}, Balance{}, false, perr
		}
		b, berr := s.GetBalance(ctx, in.UserID)
		return prev, b, false, berr
	}
	if err != nil {
		if c, ok := UniqueViolation(err); ok && strings.Contains(c, "seller_payroll_one_pending") {
			return SellerPayrollRequest{}, Balance{}, false, ErrSellerPayrollPending
		}
		return SellerPayrollRequest{}, Balance{}, false, err
	}

	holdNote := "Seller payroll (" + in.Channel + ")"
	if in.ExtraMethodName != "" {
		holdNote += " · " + in.ExtraMethodName
	}
	bal, applied, err := s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.HoldEntryID, UserID: in.UserID, Kind: WalletPayout,
		Diamonds: -in.Diamonds, Ref: "sphold:" + strconv.FormatInt(id, 10),
		PeerID: in.SellerID, Note: holdNote,
	})
	if err != nil {
		if CheckViolation(err) {
			return SellerPayrollRequest{}, Balance{}, false, ErrInsufficientFunds
		}
		return SellerPayrollRequest{}, Balance{}, false, err
	}
	if !applied {
		return SellerPayrollRequest{}, Balance{}, false, errors.New("seller payroll hold not applied")
	}
	if err = tx.Commit(ctx); err != nil {
		return SellerPayrollRequest{}, Balance{}, false, err
	}
	req, err := s.GetSellerPayroll(ctx, id)
	return req, bal, true, err
}

// GetSellerPayroll reads one request with both parties joined.
func (s *Store) GetSellerPayroll(ctx context.Context, id int64) (SellerPayrollRequest, error) {
	return scanSellerPayroll(s.pool.QueryRow(ctx,
		`SELECT `+sellerPayrollCols+sellerPayrollFrom+` WHERE q.id = $1`, id))
}

// SellerPayrollFilter narrows a payroll page.
type SellerPayrollFilter struct {
	SellerID int64
	UserID   int64
	Status   int16 // 0 = any
	Q        string
	BeforeID int64
	Limit    int
}

// ListSellerPayroll pages requests newest-first.
func (s *Store) ListSellerPayroll(ctx context.Context, f SellerPayrollFilter) ([]SellerPayrollRequest, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	q := strings.TrimSpace(strings.TrimPrefix(f.Q, "@"))
	rows, err := s.pool.Query(ctx,
		`SELECT `+sellerPayrollCols+sellerPayrollFrom+`
		 WHERE ($1 = 0 OR q.seller_id = $1) AND ($2 = 0 OR q.user_id = $2)
		   AND ($3 = 0 OR q.status = $3) AND ($4 = 0 OR q.id < $4)
		   AND ($5 = '' OR u.username ILIKE $5 || '%' OR su.username ILIKE $5 || '%')
		 ORDER BY q.id DESC LIMIT $6`,
		f.SellerID, f.UserID, f.Status, f.BeforeID, q, f.Limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerPayrollRequest, 0, f.Limit)
	for rows.Next() {
		r, err := scanSellerPayroll(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ApproveSellerPayroll marks a pending request paid and credits the seller
// once. The user's diamonds were already held at create (WalletPayout,
// ref sphold:{id}) and stay held. The seller is the other side of that hold
// and was not credited before. coins/diamonds/beans are the server-priced
// credit (one currency is non-zero). A second approve matches zero rows and
// writes nothing. Ref spcredit:{id} is unique, so a retried decide cannot
// credit twice even if the status check is raced. Reject is unchanged: it
// only runs while the request is still pending, so it never undoes this credit.
func (s *Store) ApproveSellerPayroll(ctx context.Context, id, sellerID, creditEntryID int64, screenshotKey, note string, coins, diamonds, beans int64) (SellerPayrollRequest, Balance, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerPayrollRequest{}, Balance{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var userID int64
	err = tx.QueryRow(ctx,
		`UPDATE seller_payroll_requests
		    SET status = $3, payment_screenshot_key = $4, decision_note = $5, decided_at = now()
		  WHERE id = $1 AND seller_id = $2 AND status = $6
		  RETURNING user_id`,
		id, sellerID, SellerPayrollApproved, screenshotKey, note, SellerPayrollPending,
	).Scan(&userID)
	if noRows(err) {
		if _, gerr := s.GetSellerPayroll(ctx, id); gerr == nil {
			return SellerPayrollRequest{}, Balance{}, ErrSellerPayrollDecided
		}
		return SellerPayrollRequest{}, Balance{}, ErrNotFound
	}
	if err != nil {
		return SellerPayrollRequest{}, Balance{}, err
	}

	var bal Balance
	if coins != 0 || diamonds != 0 || beans != 0 {
		var applied bool
		bal, applied, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
			ID: creditEntryID, UserID: sellerID, Kind: WalletPayout,
			Coins: coins, Diamonds: diamonds, Beans: beans,
			Ref:    "spcredit:" + strconv.FormatInt(id, 10),
			PeerID: userID, ActorID: sellerID, Note: "Seller payroll",
		})
		if err != nil {
			return SellerPayrollRequest{}, Balance{}, err
		}
		if !applied {
			return SellerPayrollRequest{}, Balance{}, errors.New("seller payroll credit not applied")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return SellerPayrollRequest{}, Balance{}, err
	}
	req, err := s.GetSellerPayroll(ctx, id)
	return req, bal, err
}

// RejectSellerPayroll declines a pending request and refunds the held diamonds.
func (s *Store) RejectSellerPayroll(ctx context.Context, id, sellerID, refundEntryID int64, note string) (SellerPayrollRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SellerPayrollRequest{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var userID, diamonds int64
	err = tx.QueryRow(ctx,
		`UPDATE seller_payroll_requests
		    SET status = $3, decision_note = $4, decided_at = now()
		  WHERE id = $1 AND seller_id = $2 AND status = $5
		  RETURNING user_id, diamonds`,
		id, sellerID, SellerPayrollRejected, note, SellerPayrollPending,
	).Scan(&userID, &diamonds)
	if noRows(err) {
		if _, gerr := s.GetSellerPayroll(ctx, id); gerr == nil {
			return SellerPayrollRequest{}, ErrSellerPayrollDecided
		}
		return SellerPayrollRequest{}, ErrNotFound
	}
	if err != nil {
		return SellerPayrollRequest{}, err
	}
	if _, applied, err := s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: refundEntryID, UserID: userID, Kind: WalletPayout,
		Diamonds: diamonds, Ref: "sprefund:" + strconv.FormatInt(id, 10),
		PeerID: sellerID, ActorID: sellerID, Note: "Seller payroll refunded",
	}); err != nil {
		return SellerPayrollRequest{}, err
	} else if !applied {
		return SellerPayrollRequest{}, errors.New("seller payroll refund not applied")
	}
	if err = tx.Commit(ctx); err != nil {
		return SellerPayrollRequest{}, err
	}
	return s.GetSellerPayroll(ctx, id)
}

// SellerPayrollStats is the console header: how much sits in each state.
type SellerPayrollStats struct {
	Pending          int64 `json:"pending"`
	PendingDiamonds  int64 `json:"pending_diamonds"`
	Approved         int64 `json:"approved"`
	ApprovedDiamonds int64 `json:"approved_diamonds"`
	Rejected         int64 `json:"rejected"`
}

// SellerPayrollStats folds the queue by status.
func (s *Store) SellerPayrollStats(ctx context.Context) (SellerPayrollStats, error) {
	var st SellerPayrollStats
	rows, err := s.pool.Query(ctx,
		`SELECT status, count(*), coalesce(sum(diamonds),0) FROM seller_payroll_requests GROUP BY status`)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var status int16
		var n, diamonds int64
		if err := rows.Scan(&status, &n, &diamonds); err != nil {
			return st, err
		}
		switch status {
		case SellerPayrollPending:
			st.Pending, st.PendingDiamonds = n, diamonds
		case SellerPayrollApproved:
			st.Approved, st.ApprovedDiamonds = n, diamonds
		case SellerPayrollRejected:
			st.Rejected = n
		}
	}
	return st, rows.Err()
}

// SellerPayrollMessage is one line of a payroll thread. SenderID 0 is system.
type SellerPayrollMessage struct {
	ID            int64     `json:"id,string"`
	RequestID     int64     `json:"request_id,string"`
	SenderID      int64     `json:"sender_id,string"`
	Sender        string    `json:"sender"`
	Body          string    `json:"body"`
	ScreenshotKey string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

// AddSellerPayrollMessage appends one chat line. SenderID 0 is the system.
func (s *Store) AddSellerPayrollMessage(ctx context.Context, m SellerPayrollMessage) (SellerPayrollMessage, error) {
	err := s.pool.QueryRow(ctx,
		`INSERT INTO seller_payroll_messages (id, request_id, sender_id, body, screenshot_key)
		 VALUES ($1, $2, $3, $4, $5) RETURNING created_at`,
		m.ID, m.RequestID, m.SenderID, m.Body, m.ScreenshotKey,
	).Scan(&m.CreatedAt)
	if err != nil {
		return SellerPayrollMessage{}, err
	}
	if m.SenderID > 0 {
		_ = s.pool.QueryRow(ctx, `SELECT username FROM users WHERE id = $1`, m.SenderID).Scan(&m.Sender)
	}
	return m, nil
}

// ListSellerPayrollMessages reads the thread oldest-first.
func (s *Store) ListSellerPayrollMessages(ctx context.Context, requestID, afterID int64, limit int) ([]SellerPayrollMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.request_id, m.sender_id, coalesce(u.username, ''), m.body, m.screenshot_key, m.created_at
		 FROM seller_payroll_messages m
		 LEFT JOIN users u ON u.id = m.sender_id
		 WHERE m.request_id = $1 AND ($2 = 0 OR m.id > $2)
		 ORDER BY m.id LIMIT $3`, requestID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SellerPayrollMessage, 0, 32)
	for rows.Next() {
		var m SellerPayrollMessage
		if err := rows.Scan(&m.ID, &m.RequestID, &m.SenderID, &m.Sender, &m.Body, &m.ScreenshotKey, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
