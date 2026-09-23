package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// CallLog is one finished call's history row.
type CallLog struct {
	ID             int64
	ConversationID int64
	CallerID       int64
	Kind           string
	Mode           string
	EndReason      string
	CreatedAt      time.Time
	AnsweredAt     *time.Time
	EndedAt        time.Time
}

// CallLogPart is one member's outcome in that call.
type CallLogPart struct {
	CallID   int64
	UserID   int64
	State    string
	JoinedAt *time.Time
	LeftAt   *time.Time
}

// InsertCallLog writes the call and its members in one transaction. Idempotent
// on the call id, so a retried write after a timeout is a no-op.
func (s *Store) InsertCallLog(ctx context.Context, c CallLog, parts []CallLogPart) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`INSERT INTO calls (id, conversation_id, caller_id, kind, mode, end_reason, created_at, answered_at, ended_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 ON CONFLICT (id) DO NOTHING`,
		c.ID, c.ConversationID, c.CallerID, c.Kind, c.Mode, c.EndReason, c.CreatedAt, c.AnsweredAt, c.EndedAt); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, p := range parts {
		batch.Queue(
			`INSERT INTO call_participants (call_id, user_id, state, joined_at, left_at)
			 VALUES ($1, $2, $3, $4, $5)
			 ON CONFLICT (call_id, user_id) DO NOTHING`,
			p.CallID, p.UserID, p.State, p.JoinedAt, p.LeftAt)
	}
	if batch.Len() > 0 {
		br := tx.SendBatch(ctx, batch)
		for range parts {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
