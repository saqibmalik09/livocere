package store

import (
	"context"
	"encoding/json"
	"time"

	idstore "xani.dev/identity/internal/store"
)

// PendingRow is one unsettled allocation claimed by the settler.
type PendingRow struct {
	ID            int64
	CreatedAt     time.Time
	GiftID        int64
	Target        string
	Relation      string
	BeneficiaryID int64
	Diamonds      int64
	Coins         int64
	Idem          string
	Attempts      int
	SenderID      int64
	GiftTitle     string
	Count         int
}

// SettleBatch settles up to limit pending allocations in one transaction:
// rows are claimed FOR UPDATE SKIP LOCKED so several workers never fight,
// each wallet move runs under a savepoint so one bad row (unknown account)
// marks itself failed without losing the batch. Returns settled, failed.
func (s *Store) SettleBatch(ctx context.Context, ledger WalletLedger, kind int16, limit int, nextID func() int64) (int, int, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Bound the scan to recent partitions: anything older than 7 days that is
	// still pending is a repair case (admin "repair" re-queues it by id).
	since := time.Now().UTC().Add(-7 * 24 * time.Hour)
	rows, err := tx.Query(ctx,
		`SELECT l.id, l.created_at, l.gift_id, l.target, l.relation, l.beneficiary_id, l.diamonds, l.coins, l.idem, l.attempts,
		        g.sender_id, g.gift_title, g.count
		 FROM gifting.distribution_ledger l
		 JOIN gifting.gifts g ON g.id = l.gift_id AND g.created_at = l.created_at
		 WHERE l.settle_state = 2 AND l.created_at >= $1 AND l.attempts < 10
		 ORDER BY l.created_at, l.id LIMIT $2
		 FOR UPDATE OF l SKIP LOCKED`, since, limit)
	if err != nil {
		return 0, 0, err
	}
	batch := make([]PendingRow, 0, limit)
	for rows.Next() {
		var r PendingRow
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.GiftID, &r.Target, &r.Relation, &r.BeneficiaryID, &r.Diamonds, &r.Coins, &r.Idem, &r.Attempts,
			&r.SenderID, &r.GiftTitle, &r.Count); err != nil {
			rows.Close()
			return 0, 0, err
		}
		batch = append(batch, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	settled, failed := 0, 0
	for _, r := range batch {
		if r.Diamonds == 0 && r.Coins == 0 {
			if _, err := tx.Exec(ctx,
				`UPDATE gifting.distribution_ledger SET settle_state = 5, settled_at = now(), attempts = attempts + 1
				 WHERE id = $1 AND created_at = $2`, r.ID, r.CreatedAt); err != nil {
				return settled, failed, err
			}
			continue
		}
		if r.BeneficiaryID <= 0 {
			// Unassigned (no platform account yet): keep pending so the money
			// is paid once an account exists; surfaces on the health card.
			state := int16(2)
			if r.Attempts+1 >= 10 {
				state = 4
			}
			if _, err := tx.Exec(ctx,
				`UPDATE gifting.distribution_ledger SET settle_state = $3, attempts = attempts + 1, last_error = 'no beneficiary account'
				 WHERE id = $1 AND created_at = $2`, r.ID, r.CreatedAt, state); err != nil {
				return settled, failed, err
			}
			failed++
			continue
		}
		sp, err := tx.Begin(ctx) // savepoint
		if err != nil {
			return settled, failed, err
		}
		eid := nextID()
		var moveErr error
		if r.Relation == "platform" {
			// Platform: append-only ledger row, no wallets row (no hot spot).
			_, moveErr = sp.Exec(ctx,
				`INSERT INTO wallet_entries (id, user_id, kind, coins, diamonds, ref, peer_id, note)
				 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (ref) DO NOTHING`,
				eid, r.BeneficiaryID, idstore.WalletPlatformCut, r.Coins, r.Diamonds, r.Idem, r.SenderID, "Platform share")
		} else {
			_, _, moveErr = ledger.ApplyEntryTx(ctx, sp, idstore.WalletEntry{
				ID: eid, UserID: r.BeneficiaryID, Kind: kind, Diamonds: r.Diamonds, Coins: r.Coins,
				Ref: r.Idem, PeerID: r.SenderID, Note: "Gift share · " + giftNote(r.GiftTitle, r.Count),
			})
		}
		if moveErr != nil {
			_ = sp.Rollback(ctx)
			msg := moveErr.Error()
			if len(msg) > 500 {
				msg = msg[:500]
			}
			state := int16(2)
			if r.Attempts+1 >= 10 {
				state = 4
			}
			if _, err := tx.Exec(ctx,
				`UPDATE gifting.distribution_ledger SET settle_state = $3, attempts = attempts + 1, last_error = $4
				 WHERE id = $1 AND created_at = $2`, r.ID, r.CreatedAt, state, msg); err != nil {
				return settled, failed, err
			}
			failed++
			continue
		}
		if _, err := sp.Exec(ctx,
			`UPDATE gifting.distribution_ledger SET settle_state = 3, settled_at = now(), attempts = attempts + 1, wallet_entry_id = $3, last_error = ''
			 WHERE id = $1 AND created_at = $2`, r.ID, r.CreatedAt, eid); err != nil {
			_ = sp.Rollback(ctx)
			return settled, failed, err
		}
		if err := sp.Commit(ctx); err != nil {
			return settled, failed, err
		}
		settled++
	}
	if err := tx.Commit(ctx); err != nil {
		return settled, failed, err
	}
	return settled, failed, nil
}

// RequeueFailed puts failed allocations of one gift back to pending (admin
// repair). Nothing is recomputed: the planned amounts stand.
func (s *Store) RequeueFailed(ctx context.Context, giftID int64, at time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE gifting.distribution_ledger SET settle_state = 2, attempts = 0, last_error = ''
		 WHERE gift_id = $1 AND created_at >= $2 AND created_at < $3 AND settle_state = 4`,
		giftID, at.Add(-24*time.Hour), at.Add(24*time.Hour))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// OutboxRow is one queued notification.
type OutboxRow struct {
	ID       int64
	GiftID   int64
	UserID   int64
	Channel  string
	Payload  json.RawMessage
	Attempts int
}

// ClaimOutbox pulls due rows and pushes their next attempt out so a second
// worker skips them. The caller marks them done or failed.
func (s *Store) ClaimOutbox(ctx context.Context, limit int) ([]OutboxRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx,
		`WITH due AS (
		   SELECT id FROM gifting.outbox WHERE done_at IS NULL AND next_at <= now() AND attempts < 8
		   ORDER BY next_at, id LIMIT $1 FOR UPDATE SKIP LOCKED
		 )
		 UPDATE gifting.outbox o SET attempts = o.attempts + 1, next_at = now() + make_interval(secs => least(300, 5 * power(2, o.attempts)))
		 FROM due WHERE o.id = due.id
		 RETURNING o.id, o.gift_id, o.user_id, o.channel, o.payload, o.attempts`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]OutboxRow, 0, limit)
	for rows.Next() {
		var r OutboxRow
		if err := rows.Scan(&r.ID, &r.GiftID, &r.UserID, &r.Channel, &r.Payload, &r.Attempts); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// OutboxDone marks delivered rows.
func (s *Store) OutboxDone(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `UPDATE gifting.outbox SET done_at = now() WHERE id = ANY($1)`, ids)
	return err
}

// OutboxFailed records the error; next_at was already pushed by the claim.
func (s *Store) OutboxFailed(ctx context.Context, id int64, msg string) error {
	if len(msg) > 500 {
		msg = msg[:500]
	}
	_, err := s.pool.Exec(ctx, `UPDATE gifting.outbox SET last_error = $2 WHERE id = $1`, id, msg)
	return err
}

// PruneOutbox deletes done rows older than keep.
func (s *Store) PruneOutbox(ctx context.Context, keep time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM gifting.outbox WHERE id IN (
		   SELECT id FROM gifting.outbox WHERE done_at IS NOT NULL AND done_at < now() - $1::interval LIMIT 5000)`, keep)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// PruneIdem deletes idempotency rows older than keep (the fact keeps the key).
func (s *Store) PruneIdem(ctx context.Context, keep time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM gifting.gift_idem WHERE idem_key IN (
		   SELECT idem_key FROM gifting.gift_idem WHERE created_at < now() - $1::interval LIMIT 5000)`, keep)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// EnsurePartitions creates the next daysAhead daily partitions (idempotent).
func (s *Store) EnsurePartitions(ctx context.Context, daysAhead int) (int, error) {
	if daysAhead <= 0 {
		daysAhead = 14
	}
	var n int
	err := s.pool.QueryRow(ctx, `SELECT gifting.ensure_partitions($1)`, daysAhead).Scan(&n)
	return n, err
}
