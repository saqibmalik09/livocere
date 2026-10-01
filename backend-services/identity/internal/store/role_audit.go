package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Audit entity types.
const (
	AuditRole       int16 = 1
	AuditMembership int16 = 2
	AuditRequest    int16 = 3
	AuditDelegation int16 = 4
)

// AuditEvent is one append-only row of the role trail.
type AuditEvent struct {
	ID            int64           `json:"id,string"`
	ActorUserID   int64           `json:"actor_user_id,string,omitempty"`
	SubjectUserID int64           `json:"subject_user_id,string,omitempty"`
	Action        string          `json:"action"`
	EntityType    int16           `json:"entity_type"`
	EntityID      int64           `json:"entity_id,string"`
	RequestID     int64           `json:"request_id,string,omitempty"`
	Before        json.RawMessage `json:"before,omitempty"`
	After         json.RawMessage `json:"after,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

// AppendAuditTx writes an event in the caller's transaction so a change and
// its trail commit or roll back together.
func (s *Store) AppendAuditTx(ctx context.Context, tx pgx.Tx, e AuditEvent) error {
	nz := func(v int64) *int64 {
		if v == 0 {
			return nil
		}
		return &v
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO role_audit_events (id, actor_user_id, subject_user_id, action, entity_type, entity_id, request_id, before, after)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ID, nz(e.ActorUserID), nz(e.SubjectUserID), e.Action, e.EntityType, e.EntityID, nz(e.RequestID),
		nullJSON(e.Before), nullJSON(e.After))
	return err
}

// AppendAudit is the standalone form for reads-only-then-log paths.
func (s *Store) AppendAudit(ctx context.Context, e AuditEvent) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := s.AppendAuditTx(ctx, tx, e); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return []byte(b)
}

// AuditQuery pages the trail by entity, subject or actor.
type AuditQuery struct {
	EntityType int16
	EntityID   int64
	SubjectID  int64
	ActorID    int64
	BeforeID   int64
	Limit      int
}

// ListAudit pages audit rows newest first on the matching partial index.
func (s *Store) ListAudit(ctx context.Context, q AuditQuery) ([]AuditEvent, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	args := []any{}
	sql := `SELECT id, COALESCE(actor_user_id, 0), COALESCE(subject_user_id, 0), action, entity_type, entity_id,
	               COALESCE(request_id, 0), before, after, created_at
	        FROM role_audit_events WHERE TRUE`
	switch {
	case q.EntityID > 0:
		args = append(args, q.EntityType, q.EntityID)
		sql += ` AND entity_type = $1 AND entity_id = $2`
	case q.SubjectID > 0:
		args = append(args, q.SubjectID)
		sql += ` AND subject_user_id = $1`
	case q.ActorID > 0:
		args = append(args, q.ActorID)
		sql += ` AND actor_user_id = $1`
	}
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		sql += ` AND id < $` + strconv.Itoa(len(args))
	}
	args = append(args, q.Limit)
	sql += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditEvent, 0, q.Limit)
	for rows.Next() {
		var e AuditEvent
		if err := rows.Scan(&e.ID, &e.ActorUserID, &e.SubjectUserID, &e.Action, &e.EntityType, &e.EntityID,
			&e.RequestID, &e.Before, &e.After, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Delegation lends a bounded subset of one membership's permissions to a
// downline membership. One hop only: delegated permissions never include
// memberships.delegate, so they cannot be re-delegated.
type Delegation struct {
	ID               int64      `json:"id,string"`
	FromMembershipID int64      `json:"from_membership_id,string"`
	ToMembershipID   int64      `json:"to_membership_id,string"`
	PermissionIDs    []int16    `json:"permission_ids"`
	Reach            int16      `json:"reach"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	CreatedBy        int64      `json:"created_by,string"`
	CreatedAt        time.Time  `json:"created_at"`
}

const delegationCols = `id, from_membership_id, to_membership_id, permission_ids, reach, expires_at, revoked_at, created_by, created_at`

func scanDelegation(row pgx.Row) (Delegation, error) {
	var d Delegation
	err := row.Scan(&d.ID, &d.FromMembershipID, &d.ToMembershipID, &d.PermissionIDs, &d.Reach, &d.ExpiresAt, &d.RevokedAt, &d.CreatedBy, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Delegation{}, ErrNotFound
	}
	return d, err
}

// CreateDelegationTx inserts a delegation.
func (s *Store) CreateDelegationTx(ctx context.Context, tx pgx.Tx, d Delegation) (Delegation, error) {
	return scanDelegation(tx.QueryRow(ctx,
		`INSERT INTO delegations (id, from_membership_id, to_membership_id, permission_ids, reach, expires_at, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+delegationCols,
		d.ID, d.FromMembershipID, d.ToMembershipID, d.PermissionIDs, d.Reach, d.ExpiresAt, d.CreatedBy))
}

// RevokeDelegationTx ends a delegation; ErrNotFound when already ended.
func (s *Store) RevokeDelegationTx(ctx context.Context, tx pgx.Tx, id int64) (Delegation, error) {
	return scanDelegation(tx.QueryRow(ctx,
		`UPDATE delegations SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL RETURNING `+delegationCols, id))
}

// GetDelegation loads one delegation.
func (s *Store) GetDelegation(ctx context.Context, id int64) (Delegation, error) {
	return scanDelegation(s.pool.QueryRow(ctx, `SELECT `+delegationCols+` FROM delegations WHERE id = $1`, id))
}

// ActiveDelegationsTo returns live delegations received by these memberships
// (authz resolve; one indexed query).
func (s *Store) ActiveDelegationsTo(ctx context.Context, membershipIDs []int64) ([]Delegation, error) {
	if len(membershipIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+delegationCols+` FROM delegations
		 WHERE to_membership_id = ANY($1) AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())`,
		membershipIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Delegation, 0, 4)
	for rows.Next() {
		d, err := scanDelegation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ListDelegationsFrom pages delegations issued by a membership.
func (s *Store) ListDelegationsFrom(ctx context.Context, fromID, beforeID int64, limit int) ([]Delegation, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+delegationCols+` FROM delegations
		 WHERE from_membership_id = $1 AND ($2::bigint = 0 OR id < $2::bigint) ORDER BY id DESC LIMIT $3`, fromID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Delegation, 0, limit)
	for rows.Next() {
		d, err := scanDelegation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Begin opens a transaction for multi-step engine operations.
func (s *Store) Begin(ctx context.Context) (pgx.Tx, error) { return s.pool.Begin(ctx) }
