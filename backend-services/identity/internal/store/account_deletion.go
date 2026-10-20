package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// AccountDeletion is one pending (or already purged) self-service deletion.
// The account stays usable until PurgeAt: signing in before then cancels it.
type AccountDeletion struct {
	UserID      int64      `json:"user_id,string"`
	RequestedAt time.Time  `json:"requested_at"`
	PurgeAt     time.Time  `json:"purge_at"`
	PurgedAt    *time.Time `json:"purged_at,omitempty"`
}

const accountDeletionCols = `user_id, requested_at, purge_at, purged_at`

func scanAccountDeletion(row pgx.Row) (AccountDeletion, error) {
	var d AccountDeletion
	err := row.Scan(&d.UserID, &d.RequestedAt, &d.PurgeAt, &d.PurgedAt)
	if noRows(err) {
		return AccountDeletion{}, ErrNotFound
	}
	return d, err
}

// RequestAccountDeletion parks the account for deletion at purgeAt and answers
// with the stored row. Asking twice is not an error: the existing window is
// kept so a second tap cannot quietly extend (or shorten) the grace period.
func (s *Store) RequestAccountDeletion(ctx context.Context, userID int64, purgeAt time.Time, ip string) (AccountDeletion, error) {
	return scanAccountDeletion(s.pool.QueryRow(ctx,
		`INSERT INTO deleted_accounts (user_id, purge_at, requested_ip)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE
		   SET purge_at     = CASE WHEN deleted_accounts.purged_at IS NULL
		                           THEN deleted_accounts.purge_at ELSE EXCLUDED.purge_at END,
		       requested_at = CASE WHEN deleted_accounts.purged_at IS NULL
		                           THEN deleted_accounts.requested_at ELSE now() END,
		       requested_ip = EXCLUDED.requested_ip,
		       purged_at    = NULL
		 RETURNING `+accountDeletionCols, userID, purgeAt, ip))
}

// CancelAccountDeletion drops an open deletion and reports whether one was
// there. One primary-key delete — this runs on the login path, so it must not
// cost a lookup first.
func (s *Store) CancelAccountDeletion(ctx context.Context, userID int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM deleted_accounts WHERE user_id = $1 AND purged_at IS NULL`, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// DueAccountDeletions lists accounts whose grace window has closed, oldest
// first and bounded, so one sweep can never read an unbounded set.
func (s *Store) DueAccountDeletions(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id FROM deleted_accounts
		 WHERE purged_at IS NULL AND purge_at <= $1
		 ORDER BY purge_at
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// PurgeAccount closes out one due deletion: the user row goes to state
// deleted, every session is revoked, and the request is stamped purged. Soft
// only — no user data is removed, and the row stays as the audit trail.
//
// One transaction, so a crash mid-way cannot leave an account marked purged
// while it can still sign in.
func (s *Store) PurgeAccount(ctx context.Context, userID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`UPDATE users SET state = $2 WHERE id = $1`, userID, UserDeleted); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now()
		 WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE deleted_accounts SET purged_at = now()
		 WHERE user_id = $1 AND purged_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
