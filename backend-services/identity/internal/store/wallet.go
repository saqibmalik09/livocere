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
	// WalletFramePurchase is a store purchase (avatar frame, VIP, …): coins
	// leave the buyer here and land on the platform account as a
	// WalletPlatformCut ledger row, same shape as the gift cut.
	WalletFramePurchase int16 = 9
	// WalletReward is a live reward credited by the reward service
	// (ref "reward:{ledger_id}" or "claim:{claim_id}").
	WalletReward int16 = 10
	// WalletRewardReversal takes a previously issued reward back
	// (ref "reward_rev:{ledger_id}"); the original entry is never touched.
	WalletRewardReversal int16 = 11
	// WalletSellerTopup is the console crediting a coin seller's float
	// (ref "stopup:{entry_id}"); actor_id is the admin who gave it.
	WalletSellerTopup int16 = 12
	// WalletSellerSend / WalletSellerReceive are the two sides of a seller
	// sending float to a user (refs "ssend:{transfer_id}" / "srecv:{...}").
	WalletSellerSend    int16 = 13
	WalletSellerReceive int16 = 14
	// WalletSellerFee is the cut a seller send leaves with the fee account;
	// WalletSellerBonus the optional upline bonus a send mints.
	WalletSellerFee   int16 = 15
	WalletSellerBonus int16 = 16
	// WalletCommission is a role-commission payout (platform-funded extra on
	// a downline's gift earnings; refs "comm:{period_id}" for direct credit
	// and auto-claim, "commclaim:{claim_id}" for user claims).
	WalletCommission int16 = 17
	// Paid chat & calls. WalletPaidContactPay is the sender's debit for a
	// message / conversation / call / minute (ref "pcpay:{charge_id}");
	// WalletPaidContactEarn the receiver's credit ("pcearn:{charge_id}" when
	// credited at once, "pcclaim:{user}:{idem}" when claimed); and
	// WalletPaidContactFee the platform's cut of each charge ("pcfee:{charge_id}").
	WalletPaidContactPay  int16 = 18
	WalletPaidContactEarn int16 = 19
	WalletPaidContactFee  int16 = 20
	// WalletTransferSend / WalletTransferReceive are the two sides of a
	// user → user transfer (refs "tsend:{id}" / "trecv:{id}");
	// WalletTransferFee is the platform's cut ("tfee:{id}").
	WalletTransferSend    int16 = 21
	WalletTransferReceive int16 = 22
	WalletTransferFee     int16 = 23
	// WalletExchangeOut / WalletExchangeIn are the debit and credit of a
	// user ↔ system currency exchange (refs "exout:{id}" / "exin:{id}");
	// WalletExchangeFee is the platform's cut ("exfee:{id}").
	WalletExchangeOut int16 = 24
	WalletExchangeIn  int16 = 25
	WalletExchangeFee int16 = 26
	// WalletCreatorBonus is a creator-rewards milestone bonus (reaching X
	// views / likes / comments / gift value on posts). Ref "cbonus:{reward_id}".
	WalletCreatorBonus int16 = 27
	// WalletGameRankReward is a game-winning-ranking reward: reaching a level
	// on cumulative game winnings, or a console grant. Refs
	// "grank:{user}:{level}" / "grankadm:{admin}:{client_id}" for a credit
	// that needs no claim, "grclaim:{user}:{idem}" when the player claims.
	WalletGameRankReward int16 = 28
	// WalletSalary is a target-salary payout (fixed diamonds when a downline
	// of admin-picked roles hits the program's bar). Refs "sal:{period_id}"
	// for direct credit and auto-claim, "salclaim:{user}:{idem}" for claims.
	WalletSalary int16 = 29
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
	// Audit trail (all optional). PeerID: the account on the other side of
	// the move. ActorID: who caused it when not the owner (an admin). Note:
	// a short human label shown in statements.
	PeerID  int64
	ActorID int64
	Note    string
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

// PurchasedCoinsLifetime is the lifetime sum of coins this account bought:
// system recharges (WalletTopup) plus seller recharges received
// (WalletSellerReceive). Used by the live-rewards PURCHASED_COINS
// condition — no time window, just "has this host ever paid for coins".
func (s *Store) PurchasedCoinsLifetime(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(coins), 0)
		 FROM wallet_entries
		 WHERE user_id = $1 AND kind IN ($2, $3) AND coins > 0`,
		userID, WalletTopup, WalletSellerReceive,
	).Scan(&n)
	return n, err
}

// ApplyEntry appends a ledger entry and moves the balance in one statement.
//
// Idempotency is the unique index on `ref`: a duplicate inserts nothing, the
// balance CTE selects from the empty insert and therefore does not run, and the
// caller gets applied=false with the balance as it already stands. Overdrafts
// fail on the wallets CHECK constraint rather than in application code, so no
// concurrent path can spend the same coins twice.
//
// The move is an UPDATE, never an upsert: Postgres evaluates CHECK constraints
// on the proposed insert tuple before ON CONFLICT arbitration, so upserting a
// negative delta (a game bet) would always trip CHECK (coins >= 0) no matter
// the balance. The row is seeded separately (idempotent, harmless if the move
// then fails); the CHECK on the updated row remains the overdraft rule.
func (s *Store) ApplyEntry(ctx context.Context, e WalletEntry) (Balance, bool, error) {
	return s.ApplyEntryTx(ctx, s.pool, e)
}

// ApplyEntryTx is ApplyEntry inside the caller's transaction, so a domain
// record (a reward ledger row, a claim) and the balance move commit or roll
// back together. The returned balance is the post-move row read under the
// same row lock, so "balance after" recorded by the caller is exact.
func (s *Store) ApplyEntryTx(ctx context.Context, db DB, e WalletEntry) (Balance, bool, error) {
	if _, err := db.Exec(ctx,
		`INSERT INTO wallets (user_id) SELECT id FROM users WHERE id = $1
		 ON CONFLICT (user_id) DO NOTHING`, e.UserID,
	); err != nil {
		return Balance{}, false, err
	}
	q := applyEntrySQL
	if e.Kind == WalletGameWin {
		// Same insert as every other kind, plus the Top Gamers daily row and
		// the ranking-ladder lifetime total, in one statement so a retried
		// Wave credit cannot double-count either projection.
		q = applyGameWinSQL
	}
	var b Balance
	var applied bool
	err := db.QueryRow(ctx, q,
		e.ID, e.UserID, e.Kind, e.Coins, e.Diamonds, e.Beans, e.Ref, e.PeerID, e.ActorID, e.Note,
	).Scan(&b.Coins, &b.Diamonds, &b.Beans, &b.Rev, &applied)
	if noRows(err) {
		return Balance{}, false, ErrNotFound
	}
	return b, applied, err
}

const applyEntrySQL = `WITH ins AS (
		     INSERT INTO wallet_entries (id, user_id, kind, coins, diamonds, beans, ref, peer_id, actor_id, note)
		     VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8::bigint, 0), nullif($9::bigint, 0), $10)
		     ON CONFLICT (ref) DO NOTHING
		     RETURNING user_id
		 ), moved AS (
		     UPDATE wallets w SET
		         coins      = w.coins + $4,
		         diamonds   = w.diamonds + $5,
		         beans      = w.beans + $6,
		         rev        = w.rev + 1,
		         updated_at = now()
		     FROM ins
		     WHERE w.user_id = ins.user_id
		     RETURNING w.coins, w.diamonds, w.beans, w.rev
		 )
		 SELECT coins, diamonds, beans, rev, true FROM moved
		 UNION ALL
		 SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0),
		        coalesce(w.rev,0), false
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id
		 WHERE u.id = $2 AND NOT EXISTS (SELECT 1 FROM ins)
		 LIMIT 1`

// applyGameWinSQL is applyEntrySQL plus upserts of game_user_daily (the Top
// Gamers board) and game_rank_progress (the winning-ranking ladder's lifetime
// total) from the same INSERT … RETURNING set: an empty ins (duplicate ref)
// writes nothing to either projection. Other wallet kinds never touch those
// tables, and neither upsert adds a round trip to the credit.
const applyGameWinSQL = `WITH ins AS (
		     INSERT INTO wallet_entries (id, user_id, kind, coins, diamonds, beans, ref, peer_id, actor_id, note)
		     VALUES ($1, $2, $3, $4, $5, $6, $7, nullif($8::bigint, 0), nullif($9::bigint, 0), $10)
		     ON CONFLICT (ref) DO NOTHING
		     RETURNING user_id, coins
		 ), moved AS (
		     UPDATE wallets w SET
		         coins      = w.coins + $4,
		         diamonds   = w.diamonds + $5,
		         beans      = w.beans + $6,
		         rev        = w.rev + 1,
		         updated_at = now()
		     FROM ins
		     WHERE w.user_id = ins.user_id
		     RETURNING w.coins, w.diamonds, w.beans, w.rev
		 ), proj AS (
		     INSERT INTO game_user_daily (user_id, day, coins, wins)
		     SELECT user_id, (timezone('UTC', now()))::date, coins, 1
		     FROM ins
		     WHERE coins > 0
		     ON CONFLICT (user_id, day) DO UPDATE SET
		         coins = game_user_daily.coins + EXCLUDED.coins,
		         wins = game_user_daily.wins + EXCLUDED.wins,
		         updated_at = now()
		     RETURNING user_id
		 ), prog AS (
		     INSERT INTO game_rank_progress (user_id, winnings, wins)
		     SELECT user_id, coins, 1
		     FROM ins
		     WHERE coins > 0
		     ON CONFLICT (user_id) DO UPDATE SET
		         winnings = game_rank_progress.winnings + EXCLUDED.winnings,
		         wins = game_rank_progress.wins + EXCLUDED.wins,
		         updated_at = now()
		     RETURNING user_id
		 )
		 SELECT m.coins, m.diamonds, m.beans, m.rev, true
		 FROM moved m, (SELECT count(*) FROM proj) _p, (SELECT count(*) FROM prog) _g
		 UNION ALL
		 SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0),
		        coalesce(w.rev,0), false
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id
		 WHERE u.id = $2 AND NOT EXISTS (SELECT 1 FROM ins)
		 LIMIT 1`
