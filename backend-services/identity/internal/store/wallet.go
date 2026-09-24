package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// Ledger entry kinds. The ledger is the truth; `wallets` is its projection.
const (
	WalletTopup        int16 = 1
	WalletGiftSent     int16 = 2
	WalletGiftReceived int16 = 3
	WalletPayout       int16 = 4
	WalletAdjust       int16 = 5
	WalletGameBet      int16 = 6 // Wave submitFlow type=1 (debit coins)
	WalletGameWin      int16 = 7 // Wave submitFlow type=2 (credit coins)
	// WalletPlatformCut is the platform's share of a gift, appended to the
	// platform account's ledger only (its wallets row is never updated: see
	// PlatformLedgerTotals).
	WalletPlatformCut int16 = 8
)

// Balance is the wallet row clients render.
type Balance struct {
	Coins    int64
	Diamonds int64
	Beans    int64
	Rev      int64
}

// WalletEntry is one signed movement. Ref is the caller's idempotency key: a
// retried top-up or a re-delivered gift must move the balance exactly once.
type WalletEntry struct {
	ID       int64
	UserID   int64
	Kind     int16
	Coins    int64
	Diamonds int64
	Beans    int64
	Ref      string
}

// CheckViolation reports whether a write was rejected by a CHECK constraint.
// For the wallet that means an overdraft: the balance rule is enforced by the
// database, not by a read-then-write in application code.
func CheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}

// GetBalance reads the projection. Missing row reads as zeros.
func (s *Store) GetBalance(ctx context.Context, userID int64) (Balance, error) {
	var b Balance
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0), coalesce(w.rev,0)
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id
		 WHERE u.id = $1`, userID,
	).Scan(&b.Coins, &b.Diamonds, &b.Beans, &b.Rev)
	if noRows(err) {
		return Balance{}, ErrNotFound
	}
	return b, err
}

// ApplyEntry appends a ledger entry and moves the balance in one statement.
//
// Idempotency is the unique index on `ref`: a duplicate inserts nothing, the
// balance CTE selects from the empty insert and therefore does not run, and the
// caller gets applied=false with the balance as it already stands. Overdrafts
// fail on the wallets CHECK constraint rather than in application code, so no
// concurrent path can spend the same coins twice.
func (s *Store) ApplyEntry(ctx context.Context, e WalletEntry) (Balance, bool, error) {
	var b Balance
	var applied bool
	err := s.pool.QueryRow(ctx,
		`WITH ins AS (
		     INSERT INTO wallet_entries (id, user_id, kind, coins, diamonds, beans, ref)
		     VALUES ($1, $2, $3, $4, $5, $6, $7)
		     ON CONFLICT (ref) DO NOTHING
		     RETURNING user_id
		 ), moved AS (
		     INSERT INTO wallets (user_id, coins, diamonds, beans)
		     SELECT $2, $4, $5, $6 FROM ins
		     ON CONFLICT (user_id) DO UPDATE SET
		         coins      = wallets.coins + EXCLUDED.coins,
		         diamonds   = wallets.diamonds + EXCLUDED.diamonds,
		         beans      = wallets.beans + EXCLUDED.beans,
		         rev        = wallets.rev + 1,
		         updated_at = now()
		     RETURNING coins, diamonds, beans, rev
		 )
		 SELECT coins, diamonds, beans, rev, true FROM moved
		 UNION ALL
		 SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0),
		        coalesce(w.rev,0), false
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id
		 WHERE u.id = $2 AND NOT EXISTS (SELECT 1 FROM ins)
		 LIMIT 1`,
		e.ID, e.UserID, e.Kind, e.Coins, e.Diamonds, e.Beans, e.Ref,
	).Scan(&b.Coins, &b.Diamonds, &b.Beans, &b.Rev, &applied)
	if noRows(err) {
		return Balance{}, false, ErrNotFound
	}
	return b, applied, err
}
