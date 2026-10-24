package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// User → user transfers. Which role may send what is config (the transfer.rules
// setting, read by the API layer); this file owns the records, the per-user
// limit overrides, the rolling-window sums, the disputes and the money moves.
// Entirely separate from coin sellers and from the exchange feature.

// Transfer record statuses.
const (
	TransferPending   int16 = 1
	TransferCompleted int16 = 2
	TransferDisputed  int16 = 3
	TransferFailed    int16 = 4
)

// Transfer dispute statuses.
const (
	TransferDisputeOpen      int16 = 1
	TransferDisputeResolved  int16 = 2
	TransferDisputeDismissed int16 = 3
)

// ErrTransferSendCap / ErrTransferRecvCap: a rolling-window limit would be
// exceeded (the sender's own cap, or the receiver's receive cap).
var (
	ErrTransferSendCap = errors.New("transfer send cap exceeded")
	ErrTransferRecvCap = errors.New("transfer receive cap exceeded")
)

// TransferRecord is one user → user transfer with both parties joined.
type TransferRecord struct {
	ID             int64     `json:"id,string"`
	SenderID       int64     `json:"sender_id,string"`
	ReceiverID     int64     `json:"receiver_id,string"`
	Amount         int64     `json:"amount"`
	DebitCurrency  string    `json:"debit_currency"`
	CreditCurrency string    `json:"credit_currency"`
	FeeAmount      int64     `json:"fee_amount"`
	Note           string    `json:"note"`
	Status         int16     `json:"-"`
	StatusNote     string    `json:"status_note,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	// Joined.
	SenderUsername   string `json:"sender_username"`
	SenderName       string `json:"sender_name"`
	SenderAvatar     string `json:"sender_avatar,omitempty"`
	ReceiverUsername string `json:"receiver_username"`
	ReceiverName     string `json:"receiver_name"`
	ReceiverAvatar   string `json:"receiver_avatar,omitempty"`
}

const transferCols = `t.id, t.sender_id, t.receiver_id, t.amount, t.debit_currency, t.credit_currency,
	t.fee_amount, t.note, t.status, t.status_note, t.created_at, t.updated_at,
	su.username, coalesce(spr.full_name,''), coalesce(spr.avatar_url,''),
	ru.username, coalesce(rpr.full_name,''), coalesce(rpr.avatar_url,'')`

const transferFrom = ` FROM transfer_records t
	JOIN users su ON su.id = t.sender_id
	LEFT JOIN profiles spr ON spr.user_id = t.sender_id
	JOIN users ru ON ru.id = t.receiver_id
	LEFT JOIN profiles rpr ON rpr.user_id = t.receiver_id`

func scanTransfer(row rowScanner) (TransferRecord, error) {
	var t TransferRecord
	err := row.Scan(&t.ID, &t.SenderID, &t.ReceiverID, &t.Amount, &t.DebitCurrency, &t.CreditCurrency,
		&t.FeeAmount, &t.Note, &t.Status, &t.StatusNote, &t.CreatedAt, &t.UpdatedAt,
		&t.SenderUsername, &t.SenderName, &t.SenderAvatar,
		&t.ReceiverUsername, &t.ReceiverName, &t.ReceiverAvatar)
	if noRows(err) {
		return TransferRecord{}, ErrNotFound
	}
	return t, err
}

// ─── per-user limit overrides ─────────────────────────────────────────────────

// TransferLimits is one user's overrides; zero caps mean "no override".
type TransferLimits struct {
	UserID         int64  `json:"user_id,string"`
	SendMax        int64  `json:"send_max"`
	SendWindowDays int    `json:"send_window_days"`
	RecvMax        int64  `json:"recv_max"`
	RecvWindowDays int    `json:"recv_window_days"`
	Note           string `json:"note"`
}

// GetTransferLimits reads one user's overrides; a user the console never
// touched reads as no overrides (window days 1 so later math stays sane).
func (s *Store) GetTransferLimits(ctx context.Context, userID int64) (TransferLimits, error) {
	l := TransferLimits{UserID: userID, SendWindowDays: 1, RecvWindowDays: 1}
	err := s.pool.QueryRow(ctx,
		`SELECT send_max, send_window_days, recv_max, recv_window_days, note
		 FROM transfer_limits WHERE user_id = $1`, userID,
	).Scan(&l.SendMax, &l.SendWindowDays, &l.RecvMax, &l.RecvWindowDays, &l.Note)
	if noRows(err) {
		return l, nil
	}
	return l, err
}

// UpsertTransferLimits writes one user's overrides.
func (s *Store) UpsertTransferLimits(ctx context.Context, l TransferLimits) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO transfer_limits (user_id, send_max, send_window_days, recv_max, recv_window_days, note, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now())
		 ON CONFLICT (user_id) DO UPDATE
		 SET send_max = EXCLUDED.send_max, send_window_days = EXCLUDED.send_window_days,
		     recv_max = EXCLUDED.recv_max, recv_window_days = EXCLUDED.recv_window_days,
		     note = EXCLUDED.note, updated_at = now()`,
		l.UserID, l.SendMax, l.SendWindowDays, l.RecvMax, l.RecvWindowDays, l.Note)
	return err
}

// TransferWindowUsage sums what the user moved inside their rolling windows:
// sent = full amounts debited, received = net amounts credited. Failed
// transfers do not count. One indexed range scan each.
func (s *Store) TransferWindowUsage(ctx context.Context, userID int64, sendDays, recvDays int) (sent, received int64, err error) {
	if sendDays < 1 {
		sendDays = 1
	}
	if recvDays < 1 {
		recvDays = 1
	}
	err = s.pool.QueryRow(ctx,
		`SELECT
		   (SELECT coalesce(sum(amount), 0) FROM transfer_records
		     WHERE sender_id = $1 AND status <> 4
		       AND created_at > now() - make_interval(days => $2)),
		   (SELECT coalesce(sum(amount - fee_amount), 0) FROM transfer_records
		     WHERE receiver_id = $1 AND status <> 4
		       AND created_at > now() - make_interval(days => $3))`,
		userID, sendDays, recvDays,
	).Scan(&sent, &received)
	return sent, received, err
}

// ─── the send itself ──────────────────────────────────────────────────────────

// TransferSendInput is one send, priced and resolved by the caller. EntryIDs
// are pre-minted snowflakes for the up-to-three ledger rows.
type TransferSendInput struct {
	ID             int64
	EntryIDs       [3]int64
	SenderID       int64
	ReceiverID     int64
	Amount         int64 // debited from the sender
	DebitCurrency  string
	CreditCurrency string
	FeeAmount      int64 // kept by FeeReceiverID; receiver gets Amount − Fee
	FeeReceiverID  int64
	Note           string
	IdemKey        string
	// Rolling-window caps, already resolved to the stricter of the role rule
	// and the per-user override. 0 = no cap.
	SendWindowMax  int64
	SendWindowDays int
	RecvWindowMax  int64
	RecvWindowDays int
}

// TransferSend records the transfer and moves the money in one transaction:
// window checks, the record (unique on idem_key — a replay returns the
// original with applied=false), debit the sender, credit the receiver
// (amount − fee), credit the fee account. An overdraft surfaces as
// ErrInsufficientFunds; a window cap as ErrTransferSendCap / ErrTransferRecvCap.
func (s *Store) TransferSend(ctx context.Context, in TransferSendInput) (TransferRecord, Balance, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TransferRecord{}, Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// The window sums run inside the money transaction so two racing sends
	// cannot both squeeze under the same cap.
	if in.SendWindowMax > 0 {
		var used int64
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(sum(amount), 0) FROM transfer_records
			 WHERE sender_id = $1 AND status <> 4
			   AND created_at > now() - make_interval(days => $2)`,
			in.SenderID, in.SendWindowDays,
		).Scan(&used); err != nil {
			return TransferRecord{}, Balance{}, false, err
		}
		if used+in.Amount > in.SendWindowMax {
			return TransferRecord{}, Balance{}, false, ErrTransferSendCap
		}
	}
	if in.RecvWindowMax > 0 {
		var used int64
		if err := tx.QueryRow(ctx,
			`SELECT coalesce(sum(amount - fee_amount), 0) FROM transfer_records
			 WHERE receiver_id = $1 AND status <> 4
			   AND created_at > now() - make_interval(days => $2)`,
			in.ReceiverID, in.RecvWindowDays,
		).Scan(&used); err != nil {
			return TransferRecord{}, Balance{}, false, err
		}
		if used+(in.Amount-in.FeeAmount) > in.RecvWindowMax {
			return TransferRecord{}, Balance{}, false, ErrTransferRecvCap
		}
	}

	var inserted int64
	err = tx.QueryRow(ctx,
		`INSERT INTO transfer_records
		     (id, sender_id, receiver_id, amount, debit_currency, credit_currency,
		      fee_amount, fee_receiver_id, note, status, idem_key)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8::bigint,0), $9, $10, $11)
		 ON CONFLICT (idem_key) DO NOTHING
		 RETURNING id`,
		in.ID, in.SenderID, in.ReceiverID, in.Amount, in.DebitCurrency, in.CreditCurrency,
		in.FeeAmount, in.FeeReceiverID, in.Note, TransferCompleted, in.IdemKey,
	).Scan(&inserted)
	if noRows(err) {
		// Replay: hand back the transfer that already landed.
		_ = tx.Rollback(ctx)
		var prev TransferRecord
		prev, err = scanTransfer(s.pool.QueryRow(ctx,
			`SELECT `+transferCols+transferFrom+` WHERE t.idem_key = $1`, in.IdemKey))
		if err != nil {
			return TransferRecord{}, Balance{}, false, err
		}
		bal, berr := s.GetBalance(ctx, in.SenderID)
		return prev, bal, false, berr
	}
	if err != nil {
		return TransferRecord{}, Balance{}, false, err
	}
	_ = inserted

	ref := strconv.FormatInt(in.ID, 10)
	dc, dd, db := currencyDelta(in.DebitCurrency, -in.Amount)
	bal, _, err := s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[0], UserID: in.SenderID, Kind: WalletTransferSend,
		Coins: dc, Diamonds: dd, Beans: db, Ref: "tsend:" + ref,
		PeerID: in.ReceiverID, Note: "Transfer sent",
	})
	if err != nil {
		if CheckViolation(err) {
			return TransferRecord{}, Balance{}, false, ErrInsufficientFunds
		}
		return TransferRecord{}, Balance{}, false, err
	}

	credit := in.Amount - in.FeeAmount
	cc, cd, cb := currencyDelta(in.CreditCurrency, credit)
	if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
		ID: in.EntryIDs[1], UserID: in.ReceiverID, Kind: WalletTransferReceive,
		Coins: cc, Diamonds: cd, Beans: cb, Ref: "trecv:" + ref,
		PeerID: in.SenderID, Note: "Transfer received",
	}); err != nil {
		return TransferRecord{}, Balance{}, false, err
	}

	if in.FeeAmount > 0 && in.FeeReceiverID > 0 {
		fc, fd, fb := currencyDelta(in.CreditCurrency, in.FeeAmount)
		if _, _, err = s.ApplyEntryTx(ctx, tx, WalletEntry{
			ID: in.EntryIDs[2], UserID: in.FeeReceiverID, Kind: WalletTransferFee,
			Coins: fc, Diamonds: fd, Beans: fb, Ref: "tfee:" + ref,
			PeerID: in.SenderID, Note: "Transfer fee",
		}); err != nil {
			return TransferRecord{}, Balance{}, false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return TransferRecord{}, Balance{}, false, err
	}
	t, err := scanTransfer(s.pool.QueryRow(ctx,
		`SELECT `+transferCols+transferFrom+` WHERE t.id = $1`, in.ID))
	return t, bal, true, err
}

// ─── history ──────────────────────────────────────────────────────────────────

// TransferFilter narrows a transfers page. PartyID matches either side.
type TransferFilter struct {
	SenderID   int64
	ReceiverID int64
	PartyID    int64
	Status     int16 // 0 = any
	From, To   time.Time
	BeforeID   int64
	Limit      int
}

// ListTransfers pages transfers newest-first with both parties joined.
func (s *Store) ListTransfers(ctx context.Context, f TransferFilter) ([]TransferRecord, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"TRUE"}
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.SenderID > 0 {
		add("t.sender_id = $%d", f.SenderID)
	}
	if f.ReceiverID > 0 {
		add("t.receiver_id = $%d", f.ReceiverID)
	}
	if f.PartyID > 0 {
		args = append(args, f.PartyID)
		where = append(where, fmt.Sprintf("(t.sender_id = $%d OR t.receiver_id = $%d)", len(args), len(args)))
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
		`SELECT `+transferCols+transferFrom+`
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY t.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TransferRecord, 0, f.Limit)
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTransfer reads one transfer with both parties joined.
func (s *Store) GetTransfer(ctx context.Context, id int64) (TransferRecord, error) {
	return scanTransfer(s.pool.QueryRow(ctx,
		`SELECT `+transferCols+transferFrom+` WHERE t.id = $1`, id))
}

// SetTransferStatus moves one transfer between pending / completed / disputed
// / failed with an optional console note. The ledger is never rewritten —
// money corrections are their own entries.
func (s *Store) SetTransferStatus(ctx context.Context, id int64, status int16, note string) (TransferRecord, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE transfer_records SET status = $2, status_note = $3, updated_at = now() WHERE id = $1`,
		id, status, note)
	if err != nil {
		return TransferRecord{}, err
	}
	if tag.RowsAffected() == 0 {
		return TransferRecord{}, ErrNotFound
	}
	return s.GetTransfer(ctx, id)
}

// TransferTotals is one user's numbers for the history header: sent and
// received today / this week / this month / ever.
type TransferTotals struct {
	SentToday     int64 `json:"sent_today"`
	SentWeek      int64 `json:"sent_week"`
	SentMonth     int64 `json:"sent_month"`
	SentTotal     int64 `json:"sent_total"`
	SendCount     int64 `json:"send_count"`
	ReceivedToday int64 `json:"received_today"`
	ReceivedWeek  int64 `json:"received_week"`
	ReceivedMonth int64 `json:"received_month"`
	ReceivedTotal int64 `json:"received_total"`
	ReceiveCount  int64 `json:"receive_count"`
}

// GetTransferTotals aggregates one user's numbers in two indexed scans
// (failed transfers excluded; received is net of the fee).
func (s *Store) GetTransferTotals(ctx context.Context, userID int64) (TransferTotals, error) {
	var t TransferTotals
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('day',   now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('week',  now())), 0),
		        coalesce(sum(amount) FILTER (WHERE created_at >= date_trunc('month', now())), 0),
		        coalesce(sum(amount), 0), count(*)
		 FROM transfer_records WHERE sender_id = $1 AND status <> 4`, userID,
	).Scan(&t.SentToday, &t.SentWeek, &t.SentMonth, &t.SentTotal, &t.SendCount)
	if err != nil {
		return t, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(amount - fee_amount) FILTER (WHERE created_at >= date_trunc('day',   now())), 0),
		        coalesce(sum(amount - fee_amount) FILTER (WHERE created_at >= date_trunc('week',  now())), 0),
		        coalesce(sum(amount - fee_amount) FILTER (WHERE created_at >= date_trunc('month', now())), 0),
		        coalesce(sum(amount - fee_amount), 0), count(*)
		 FROM transfer_records WHERE receiver_id = $1 AND status <> 4`, userID,
	).Scan(&t.ReceivedToday, &t.ReceivedWeek, &t.ReceivedMonth, &t.ReceivedTotal, &t.ReceiveCount)
	return t, err
}

// ─── disputes ─────────────────────────────────────────────────────────────────

// TransferDispute is one complaint over one transfer, both parties joined.
type TransferDispute struct {
	ID         int64      `json:"id,string"`
	TransferID int64      `json:"transfer_id,string"`
	OpenerID   int64      `json:"opener_id,string"`
	AgainstID  int64      `json:"against_id,string"`
	Reason     string     `json:"reason"`
	Status     int16      `json:"-"`
	Resolution string     `json:"resolution,omitempty"`
	ResolvedBy int64      `json:"resolved_by,string,omitempty"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	// Joined.
	OpenerUsername  string `json:"opener_username"`
	OpenerName      string `json:"opener_name"`
	OpenerAvatar    string `json:"opener_avatar,omitempty"`
	AgainstUsername string `json:"against_username"`
	AgainstName     string `json:"against_name"`
}

const transferDisputeCols = `d.id, d.transfer_id, d.opener_id, d.against_id, d.reason, d.status,
	d.resolution, coalesce(d.resolved_by,0), d.resolved_at, d.created_at,
	ou.username, coalesce(opr.full_name,''), coalesce(opr.avatar_url,''),
	au.username, coalesce(apr.full_name,'')`

const transferDisputeFrom = ` FROM transfer_disputes d
	JOIN users ou ON ou.id = d.opener_id
	LEFT JOIN profiles opr ON opr.user_id = d.opener_id
	JOIN users au ON au.id = d.against_id
	LEFT JOIN profiles apr ON apr.user_id = d.against_id`

func scanTransferDispute(row rowScanner) (TransferDispute, error) {
	var d TransferDispute
	err := row.Scan(&d.ID, &d.TransferID, &d.OpenerID, &d.AgainstID, &d.Reason, &d.Status,
		&d.Resolution, &d.ResolvedBy, &d.ResolvedAt, &d.CreatedAt,
		&d.OpenerUsername, &d.OpenerName, &d.OpenerAvatar,
		&d.AgainstUsername, &d.AgainstName)
	if noRows(err) {
		return TransferDispute{}, ErrNotFound
	}
	return d, err
}

// CreateTransferDispute files the complaint and flips the disputed transfer's
// status in one transaction, so the console list and the record agree.
func (s *Store) CreateTransferDispute(ctx context.Context, d TransferDispute) (TransferDispute, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TransferDispute{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err = tx.Exec(ctx,
		`INSERT INTO transfer_disputes (id, transfer_id, opener_id, against_id, reason, status)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		d.ID, d.TransferID, d.OpenerID, d.AgainstID, d.Reason, TransferDisputeOpen,
	); err != nil {
		return TransferDispute{}, err
	}
	if _, err = tx.Exec(ctx,
		`UPDATE transfer_records SET status = $2, updated_at = now() WHERE id = $1`,
		d.TransferID, TransferDisputed,
	); err != nil {
		return TransferDispute{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return TransferDispute{}, err
	}
	return s.GetTransferDispute(ctx, d.ID)
}

// GetTransferDispute reads one dispute with both parties joined.
func (s *Store) GetTransferDispute(ctx context.Context, id int64) (TransferDispute, error) {
	return scanTransferDispute(s.pool.QueryRow(ctx,
		`SELECT `+transferDisputeCols+transferDisputeFrom+` WHERE d.id = $1`, id))
}

// TransferDisputeFilter narrows a disputes page. PartyID matches either side.
type TransferDisputeFilter struct {
	PartyID  int64
	Status   int16 // 0 = any
	BeforeID int64
	Limit    int
}

// ListTransferDisputes pages disputes newest-first.
func (s *Store) ListTransferDisputes(ctx context.Context, f TransferDisputeFilter) ([]TransferDispute, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"TRUE"}
	args := []any{}
	if f.PartyID > 0 {
		args = append(args, f.PartyID)
		where = append(where, fmt.Sprintf("(d.opener_id = $%d OR d.against_id = $%d)", len(args), len(args)))
	}
	if f.Status > 0 {
		args = append(args, f.Status)
		where = append(where, fmt.Sprintf("d.status = $%d", len(args)))
	}
	if f.BeforeID > 0 {
		args = append(args, f.BeforeID)
		where = append(where, fmt.Sprintf("d.id < $%d", len(args)))
	}
	args = append(args, f.Limit)
	rows, err := s.pool.Query(ctx,
		`SELECT `+transferDisputeCols+transferDisputeFrom+`
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY d.id DESC LIMIT $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TransferDispute, 0, f.Limit)
	for rows.Next() {
		d, err := scanTransferDispute(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolveTransferDispute closes the dispute and, when recordStatus > 0, also
// moves the disputed transfer to its final status — one transaction.
func (s *Store) ResolveTransferDispute(ctx context.Context, id int64, status int16, resolution string, by int64, recordStatus int16) (TransferDispute, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return TransferDispute{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var transferID int64
	err = tx.QueryRow(ctx,
		`UPDATE transfer_disputes
		 SET status = $2, resolution = $3, resolved_by = $4, resolved_at = now()
		 WHERE id = $1 AND status = $5
		 RETURNING transfer_id`,
		id, status, resolution, by, TransferDisputeOpen,
	).Scan(&transferID)
	if noRows(err) {
		return TransferDispute{}, ErrNotFound
	}
	if err != nil {
		return TransferDispute{}, err
	}
	if recordStatus > 0 {
		if _, err = tx.Exec(ctx,
			`UPDATE transfer_records SET status = $2, updated_at = now() WHERE id = $1`,
			transferID, recordStatus,
		); err != nil {
			return TransferDispute{}, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return TransferDispute{}, err
	}
	return s.GetTransferDispute(ctx, id)
}

// TransferDisputeMessage is one line of a dispute's chat; SenderID 0 = system.
type TransferDisputeMessage struct {
	ID        int64     `json:"id,string"`
	DisputeID int64     `json:"dispute_id,string"`
	SenderID  int64     `json:"sender_id,string"`
	Sender    string    `json:"sender,omitempty"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// AddTransferDisputeMessage appends one line to the thread.
func (s *Store) AddTransferDisputeMessage(ctx context.Context, m TransferDisputeMessage) (TransferDisputeMessage, error) {
	err := s.pool.QueryRow(ctx,
		`INSERT INTO transfer_dispute_messages (id, dispute_id, sender_id, body)
		 VALUES ($1, $2, $3, $4) RETURNING created_at`,
		m.ID, m.DisputeID, m.SenderID, m.Body,
	).Scan(&m.CreatedAt)
	return m, err
}

// ListTransferDisputeMessages reads the thread oldest-first; after pages
// forward for cheap refresh polls.
func (s *Store) ListTransferDisputeMessages(ctx context.Context, disputeID, afterID int64, limit int) ([]TransferDisputeMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.id, m.dispute_id, m.sender_id, coalesce(u.username,''), m.body, m.created_at
		 FROM transfer_dispute_messages m
		 LEFT JOIN users u ON u.id = m.sender_id
		 WHERE m.dispute_id = $1 AND m.id > $2
		 ORDER BY m.id LIMIT $3`,
		disputeID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TransferDisputeMessage, 0, 16)
	for rows.Next() {
		var m TransferDisputeMessage
		if err := rows.Scan(&m.ID, &m.DisputeID, &m.SenderID, &m.Sender, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
