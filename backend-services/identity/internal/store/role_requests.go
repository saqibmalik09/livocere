package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Request kinds.
const (
	RequestAssign     int16 = 1 // someone with memberships.create places a user
	RequestApply      int16 = 2 // the user applies (self or via referral code)
	RequestTransfer   int16 = 3 // move a membership (or its children) to a new upline
	RequestRevoke     int16 = 4 // end a membership
	RequestReactivate int16 = 5 // suspended → active
)

// Request states.
const (
	RequestDraft     int16 = 1
	RequestPending   int16 = 2
	RequestApproved  int16 = 3
	RequestRejected  int16 = 4
	RequestCancelled int16 = 5
	RequestExpired   int16 = 6
)

// Revoke dispositions for the removed member's children.
const (
	DispositionKeep     int16 = 1 // children stay attached under the ended node
	DispositionReparent int16 = 2 // children move up to the grandparent
	DispositionSuspend  int16 = 3 // children stay and are suspended
)

// RoleRequest is one pending-by-default role change.
type RoleRequest struct {
	ID             int64      `json:"id,string"`
	Code           string     `json:"code"`
	Kind           int16      `json:"kind"`
	Status         int16      `json:"status"`
	SubjectUserID  int64      `json:"subject_user_id,string"`
	RoleID         int16      `json:"role_id"`
	MembershipID   int64      `json:"membership_id,string,omitempty"`
	ParentID       int64      `json:"parent_id,string,omitempty"`
	ChildrenOnly   bool       `json:"children_only"`
	Disposition    int16      `json:"disposition"`
	ScopeType      int16      `json:"scope_type"`
	ScopeID        int64      `json:"scope_id,string"`
	ReferralCodeID int64      `json:"referral_code_id,string,omitempty"`
	Note           string     `json:"note"`
	Reason         string     `json:"reason"`
	RequestedBy    int64      `json:"requested_by,string"`
	DecidedBy      int64      `json:"decided_by,string,omitempty"`
	DecidedAt      *time.Time `json:"decided_at,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
	IdempotencyKey string     `json:"-"`
	// FormData holds the candidate's answers to the role's application form.
	FormData  json.RawMessage `json:"form_data,omitempty"`
	Version   int             `json:"version"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

const requestCols = `q.id, q.code, q.kind, q.status, q.subject_user_id, q.role_id, COALESCE(q.membership_id, 0),
	COALESCE(q.parent_id, 0), q.children_only, q.disposition, q.scope_type, q.scope_id, COALESCE(q.referral_code_id, 0),
	q.note, q.reason, q.requested_by, COALESCE(q.decided_by, 0), q.decided_at, q.expires_at, COALESCE(q.idempotency_key, ''),
	q.form_data, q.version, q.created_at, q.updated_at`

func scanRequest(row pgx.Row) (RoleRequest, error) {
	var r RoleRequest
	var form []byte
	err := row.Scan(&r.ID, &r.Code, &r.Kind, &r.Status, &r.SubjectUserID, &r.RoleID, &r.MembershipID,
		&r.ParentID, &r.ChildrenOnly, &r.Disposition, &r.ScopeType, &r.ScopeID, &r.ReferralCodeID,
		&r.Note, &r.Reason, &r.RequestedBy, &r.DecidedBy, &r.DecidedAt, &r.ExpiresAt, &r.IdempotencyKey,
		&form, &r.Version, &r.CreatedAt, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return RoleRequest{}, ErrNotFound
	}
	if len(form) > 0 {
		r.FormData = json.RawMessage(form)
	}
	return r, err
}

// ErrDuplicateRequest is returned when an open assign/apply already exists
// for the same person and role.
var ErrDuplicateRequest = errors.New("store: an open request already exists")

// CreateRequestTx inserts a Pending request. Idempotent on idempotency_key:
// a replay returns the original row.
func (s *Store) CreateRequestTx(ctx context.Context, tx pgx.Tx, r RoleRequest) (RoleRequest, error) {
	if r.IdempotencyKey != "" {
		existing, err := scanRequest(tx.QueryRow(ctx,
			`SELECT `+requestCols+` FROM role_requests q WHERE q.idempotency_key = $1`, r.IdempotencyKey))
		if err == nil {
			return existing, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return RoleRequest{}, err
		}
	}
	nz := func(v int64) *int64 {
		if v == 0 {
			return nil
		}
		return &v
	}
	var idem *string
	if r.IdempotencyKey != "" {
		idem = &r.IdempotencyKey
	}
	if r.ScopeType == 0 {
		r.ScopeType = ScopeGlobal
	}
	if r.Disposition == 0 {
		r.Disposition = DispositionKeep
	}
	out, err := scanRequest(tx.QueryRow(ctx,
		`INSERT INTO role_requests (id, code, kind, status, subject_user_id, role_id, membership_id, parent_id,
		    children_only, disposition, scope_type, scope_id, referral_code_id, note, reason, requested_by, expires_at, idempotency_key, form_data)
		 VALUES ($1, 'REQ-' || lpad(nextval('role_request_code_seq')::text, 7, '0'), $2, $3, $4, $5, $6, $7,
		    $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		 RETURNING `+requestColsBare,
		r.ID, r.Kind, RequestPending, r.SubjectUserID, r.RoleID, nz(r.MembershipID), nz(r.ParentID),
		r.ChildrenOnly, r.Disposition, r.ScopeType, r.ScopeID, nz(r.ReferralCodeID), r.Note, r.Reason,
		r.RequestedBy, r.ExpiresAt, idem, nullJSON(r.FormData)))
	if err != nil {
		if c, ok := UniqueViolation(err); ok && c == "role_requests_open_key" {
			return RoleRequest{}, ErrDuplicateRequest
		}
		return RoleRequest{}, err
	}
	return out, nil
}

// requestColsBare is requestCols without the table alias, for RETURNING.
const requestColsBare = `id, code, kind, status, subject_user_id, role_id, COALESCE(membership_id, 0),
	COALESCE(parent_id, 0), children_only, disposition, scope_type, scope_id, COALESCE(referral_code_id, 0),
	note, reason, requested_by, COALESCE(decided_by, 0), decided_at, expires_at, COALESCE(idempotency_key, ''),
	form_data, version, created_at, updated_at`

// GetRequest loads a request by id.
func (s *Store) GetRequest(ctx context.Context, id int64) (RoleRequest, error) {
	return scanRequest(s.pool.QueryRow(ctx, `SELECT `+requestCols+` FROM role_requests q WHERE q.id = $1`, id))
}

// LockRequestTx loads a request FOR UPDATE inside a decision transaction.
func (s *Store) LockRequestTx(ctx context.Context, tx pgx.Tx, id int64) (RoleRequest, error) {
	return scanRequest(tx.QueryRow(ctx, `SELECT `+requestCols+` FROM role_requests q WHERE q.id = $1 FOR UPDATE`, id))
}

// DecideRequestTx moves a Pending request to a terminal state. Returns
// ErrNotFound when the row is no longer pending at the expected version — the
// caller then re-reads and reports the existing decision (idempotent approve).
func (s *Store) DecideRequestTx(ctx context.Context, tx pgx.Tx, id int64, version int, to int16, decidedBy int64, reason string) (RoleRequest, error) {
	return scanRequest(tx.QueryRow(ctx,
		`UPDATE role_requests SET status = $3, decided_by = NULLIF($4::bigint, 0), decided_at = now(),
		        reason = CASE WHEN $5 <> '' THEN $5 ELSE reason END,
		        version = version + 1, updated_at = now()
		 WHERE id = $1 AND status = $6 AND version = $2
		 RETURNING `+requestColsBare,
		id, version, to, decidedBy, reason, RequestPending))
}

// ExpireRequests marks stale pending requests expired, bounded per sweep.
func (s *Store) ExpireRequests(ctx context.Context, limit int) ([]RoleRequest, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE role_requests q SET status = $1, decided_at = now(), version = version + 1, updated_at = now()
		 WHERE q.id IN (SELECT id FROM role_requests WHERE status = $2 AND expires_at IS NOT NULL AND expires_at < now()
		                ORDER BY expires_at LIMIT $3)
		 RETURNING `+requestCols, RequestExpired, RequestPending, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleRequest, 0, 16)
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RequestQuery pages requests for an inbox or a history view.
type RequestQuery struct {
	Status      int16 // 0 = any
	Kind        int16 // 0 = any
	RoleID      int16
	SubjectID   int64         // "my requests" / a user's history
	RequestedBy int64         // requests I raised
	Scope       *RequestScope // approver scope; nil = no scope filter
	BeforeID    int64
	Limit       int
}

// RequestScope bounds an approver's request queries by how far each of their
// memberships reaches, mirroring the roles engine's covers() node for node:
// Self covers requests at the node itself, Direct one hop below it,
// Descendants the whole subtree. Keeping the listing and the per-request
// authorisation identical means a row shown in an inbox always opens.
type RequestScope struct {
	Platform      bool
	SelfIDs       []int64
	DirectIDs     []int64
	DescendantIDs []int64
}

// Empty reports a scope that may see nothing.
func (sc RequestScope) Empty() bool {
	return !sc.Platform && len(sc.SelfIDs) == 0 && len(sc.DirectIDs) == 0 && len(sc.DescendantIDs) == 0
}

// scopeClause renders a RequestScope as a WHERE fragment over role_requests q.
// Platform reach adds nothing (sees all); an empty scope fails closed.
func scopeClause(sc *RequestScope, args []any) (string, []any) {
	if sc == nil || sc.Platform {
		return "", args
	}
	var ors []string
	if len(sc.SelfIDs) > 0 {
		args = append(args, sc.SelfIDs)
		n := strconv.Itoa(len(args))
		ors = append(ors, `q.parent_id = ANY($`+n+`)`)
	}
	if len(sc.DirectIDs) > 0 {
		args = append(args, sc.DirectIDs)
		n := strconv.Itoa(len(args))
		ors = append(ors,
			`EXISTS (SELECT 1 FROM membership_paths tp WHERE tp.descendant_id = q.parent_id AND tp.ancestor_id = ANY($`+n+`) AND tp.depth <= 1)`,
			`EXISTS (SELECT 1 FROM membership_paths tp WHERE tp.descendant_id = q.membership_id AND tp.ancestor_id = ANY($`+n+`) AND tp.depth = 1)`)
	}
	if len(sc.DescendantIDs) > 0 {
		args = append(args, sc.DescendantIDs)
		n := strconv.Itoa(len(args))
		ors = append(ors,
			`EXISTS (SELECT 1 FROM membership_paths tp WHERE tp.descendant_id = q.parent_id AND tp.ancestor_id = ANY($`+n+`))`,
			`EXISTS (SELECT 1 FROM membership_paths tp WHERE tp.descendant_id = q.membership_id AND tp.ancestor_id = ANY($`+n+`) AND tp.depth > 0)`)
	}
	if len(ors) == 0 {
		return ` AND FALSE`, args
	}
	return ` AND (` + strings.Join(ors, " OR ") + `)`, args
}

// ListRequests pages requests newest first with the approver's scope applied
// server-side. Never trusts a client-supplied filter for visibility.
func (s *Store) ListRequests(ctx context.Context, q RequestQuery) ([]RoleRequest, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	args := []any{}
	sql := `SELECT ` + requestCols + ` FROM role_requests q WHERE TRUE`
	if q.Status > 0 {
		args = append(args, q.Status)
		sql += ` AND q.status = $` + strconv.Itoa(len(args))
	}
	if q.Kind > 0 {
		args = append(args, q.Kind)
		sql += ` AND q.kind = $` + strconv.Itoa(len(args))
	}
	if q.RoleID > 0 {
		args = append(args, q.RoleID)
		sql += ` AND q.role_id = $` + strconv.Itoa(len(args))
	}
	if q.SubjectID > 0 {
		args = append(args, q.SubjectID)
		sql += ` AND q.subject_user_id = $` + strconv.Itoa(len(args))
	}
	if q.RequestedBy > 0 {
		args = append(args, q.RequestedBy)
		sql += ` AND q.requested_by = $` + strconv.Itoa(len(args))
	}
	if q.Scope != nil {
		// A request is visible when its upline (or the membership it acts on)
		// sits inside the approver's reach — bounded exactly like covers().
		var clause string
		clause, args = scopeClause(q.Scope, args)
		sql += clause
	}
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		sql += ` AND q.id < $` + strconv.Itoa(len(args))
	}
	args = append(args, q.Limit)
	sql += ` ORDER BY q.id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleRequest, 0, q.Limit)
	for rows.Next() {
		r, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountPendingRequests is the inbox badge for an approver's scope.
func (s *Store) CountPendingRequests(ctx context.Context, sc RequestScope) (int64, error) {
	if sc.Empty() {
		return 0, nil
	}
	args := []any{RequestPending}
	sql := `SELECT count(*) FROM role_requests q WHERE q.status = $1`
	var clause string
	clause, args = scopeClause(&sc, args)
	sql += clause
	var n int64
	err := s.pool.QueryRow(ctx, sql, args...).Scan(&n)
	return n, err
}

// OpenTransferExists reports a pending transfer request already raised for a
// membership, so a member cannot stack shift-upline requests. Reads through
// the subject index (one person's requests stay a short range).
func (s *Store) OpenTransferExists(ctx context.Context, subjectID, membershipID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM role_requests
			WHERE subject_user_id = $1 AND membership_id = $2 AND kind = $3 AND status = $4
		)`, subjectID, membershipID, RequestTransfer, RequestPending).Scan(&ok)
	return ok, err
}
