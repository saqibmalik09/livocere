package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Policy is one named rule-set at one scope. Its behaviour lives in
// immutable versions; the policy row only points at the current one.
type Policy struct {
	ID               int64     `json:"id,string"`
	Kind             string    `json:"kind"`
	ScopeKind        string    `json:"scope_kind"`
	ScopeID          int64     `json:"scope_id,string,omitempty"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Status           string    `json:"status"`
	Priority         int       `json:"priority"`
	CurrentVersionID int64     `json:"current_version_id,string,omitempty"`
	CreatedBy        int64     `json:"created_by,string,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
	// Current is the current version, when loaded.
	Current *PolicyVersion `json:"current,omitempty"`
	// VersionCount is for lists.
	VersionCount int `json:"version_count,omitempty"`
}

// PolicyVersion is one immutable body.
type PolicyVersion struct {
	ID          int64           `json:"id,string"`
	PolicyID    int64           `json:"policy_id,string"`
	VersionNo   int             `json:"version_no"`
	Status      string          `json:"status"`
	Body        json.RawMessage `json:"body"`
	Summary     string          `json:"summary"`
	Activation  string          `json:"activation"`
	ActivatedBy int64           `json:"activated_by,string,omitempty"`
	ActivatedAt *time.Time      `json:"activated_at,omitempty"`
	RetiredAt   *time.Time      `json:"retired_at,omitempty"`
	CreatedBy   int64           `json:"created_by,string,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

const policyCols = `p.id, p.kind, p.scope_kind, p.scope_id, p.name, p.description, p.status, p.priority,
	COALESCE(p.current_version_id, 0), p.created_by, p.created_at, p.updated_at`

const versionCols = `v.id, v.policy_id, v.version_no, v.status, v.body, v.summary, v.activation,
	COALESCE(v.activated_by, 0), v.activated_at, v.retired_at, v.created_by, v.created_at`

func scanPolicy(row pgx.Row) (Policy, error) {
	var p Policy
	err := row.Scan(&p.ID, &p.Kind, &p.ScopeKind, &p.ScopeID, &p.Name, &p.Description, &p.Status, &p.Priority,
		&p.CurrentVersionID, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if noRows(err) {
		return Policy{}, ErrNotFound
	}
	return p, err
}

func scanVersion(row pgx.Row) (PolicyVersion, error) {
	var v PolicyVersion
	err := row.Scan(&v.ID, &v.PolicyID, &v.VersionNo, &v.Status, &v.Body, &v.Summary, &v.Activation,
		&v.ActivatedBy, &v.ActivatedAt, &v.RetiredAt, &v.CreatedBy, &v.CreatedAt)
	if noRows(err) {
		return PolicyVersion{}, ErrNotFound
	}
	return v, err
}

// PolicyFilter drives the admin list.
type PolicyFilter struct {
	Kind      string
	ScopeKind string
	ScopeID   int64
	Status    string
	Q         string
	Limit     int
}

// ListPolicies lists policies with their current version (bounded, newest
// first). Small table: policies are operator-authored, not per-user.
func (s *Store) ListPolicies(ctx context.Context, f PolicyFilter) ([]Policy, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	args := []any{limit}
	where := " WHERE TRUE"
	add := func(cond string, v any) {
		args = append(args, v)
		where += " AND " + strings.Replace(cond, "?", "$"+itoa(int64(len(args))), 1)
	}
	if f.Kind != "" {
		add("p.kind = ?", f.Kind)
	}
	if f.ScopeKind != "" {
		add("p.scope_kind = ?", f.ScopeKind)
	}
	if f.ScopeID > 0 {
		add("p.scope_id = ?", f.ScopeID)
	}
	if f.Status != "" {
		add("p.status = ?", f.Status)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add("p.name ILIKE '%' || ? || '%'", q) // operator-sized table (hundreds), not a user search
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+policyCols+`, (SELECT count(*) FROM gifting.policy_versions x WHERE x.policy_id = p.id),
		        `+versionCols+`
		 FROM gifting.policies p
		 LEFT JOIN gifting.policy_versions v ON v.id = p.current_version_id`+where+`
		 ORDER BY p.kind, p.scope_kind, p.priority DESC, p.id DESC LIMIT $1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Policy, 0, 32)
	for rows.Next() {
		var p Policy
		var vid, vpid *int64
		var vno *int
		var vstatus, vsummary, vactivation *string
		var vbody []byte
		var vactBy *int64
		var vactAt, vretAt, vcreatedAt *time.Time
		var vcreatedBy *int64
		if err := rows.Scan(&p.ID, &p.Kind, &p.ScopeKind, &p.ScopeID, &p.Name, &p.Description, &p.Status, &p.Priority,
			&p.CurrentVersionID, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt, &p.VersionCount,
			&vid, &vpid, &vno, &vstatus, &vbody, &vsummary, &vactivation, &vactBy, &vactAt, &vretAt, &vcreatedBy, &vcreatedAt); err != nil {
			return nil, err
		}
		if vid != nil {
			v := PolicyVersion{ID: *vid, PolicyID: *vpid, VersionNo: *vno, Status: *vstatus, Body: json.RawMessage(vbody),
				Summary: *vsummary, Activation: *vactivation, ActivatedAt: vactAt, RetiredAt: vretAt, CreatedAt: *vcreatedAt}
			if vactBy != nil {
				v.ActivatedBy = *vactBy
			}
			if vcreatedBy != nil {
				v.CreatedBy = *vcreatedBy
			}
			p.Current = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetPolicy reads one policy + its current version.
func (s *Store) GetPolicy(ctx context.Context, id int64) (Policy, error) {
	p, err := scanPolicy(s.pool.QueryRow(ctx, `SELECT `+policyCols+` FROM gifting.policies p WHERE p.id = $1`, id))
	if err != nil {
		return Policy{}, err
	}
	if p.CurrentVersionID > 0 {
		v, err := s.GetVersion(ctx, p.CurrentVersionID)
		if err == nil {
			p.Current = &v
		} else if err != ErrNotFound {
			return Policy{}, err
		}
	}
	return p, nil
}

// GetVersion reads one version.
func (s *Store) GetVersion(ctx context.Context, id int64) (PolicyVersion, error) {
	return scanVersion(s.pool.QueryRow(ctx, `SELECT `+versionCols+` FROM gifting.policy_versions v WHERE v.id = $1`, id))
}

// ListVersions lists a policy's versions, newest first (bounded).
func (s *Store) ListVersions(ctx context.Context, policyID int64) ([]PolicyVersion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+versionCols+` FROM gifting.policy_versions v WHERE v.policy_id = $1 ORDER BY v.version_no DESC LIMIT 200`, policyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PolicyVersion, 0, 8)
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CreatePolicyInput is the builder's first save: a policy + its draft v1.
type CreatePolicyInput struct {
	ID          int64
	VersionID   int64
	Kind        string
	ScopeKind   string
	ScopeID     int64
	Name        string
	Description string
	Priority    int
	Body        json.RawMessage
	Summary     string
	Activation  string
	Actor       int64
}

// CreatePolicy inserts the policy and its first draft version.
func (s *Store) CreatePolicy(ctx context.Context, in CreatePolicyInput) (Policy, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Policy{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	p, err := scanPolicy(tx.QueryRow(ctx,
		`INSERT INTO gifting.policies AS p (id, kind, scope_kind, scope_id, name, description, status, priority, current_version_id, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, 'draft', $7, $8, $9)
		 RETURNING `+policyCols,
		in.ID, in.Kind, in.ScopeKind, in.ScopeID, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), in.Priority, in.VersionID, in.Actor))
	if err != nil {
		if UniqueViolation(err) {
			return Policy{}, ErrConflict
		}
		return Policy{}, err
	}
	v, err := scanVersion(tx.QueryRow(ctx,
		`INSERT INTO gifting.policy_versions AS v (id, policy_id, version_no, status, body, summary, activation, created_by)
		 VALUES ($1, $2, 1, 'draft', $3, $4, $5, $6)
		 RETURNING `+versionCols,
		in.VersionID, in.ID, in.Body, in.Summary, in.Activation, in.Actor))
	if err != nil {
		return Policy{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Policy{}, err
	}
	p.Current = &v
	return p, nil
}

// UpdatePolicyMeta patches name/description/priority (never the body).
func (s *Store) UpdatePolicyMeta(ctx context.Context, id int64, name, description string, priority int) (Policy, error) {
	p, err := scanPolicy(s.pool.QueryRow(ctx,
		`UPDATE gifting.policies AS p SET name = $2, description = $3, priority = $4, updated_at = now()
		 WHERE p.id = $1 RETURNING `+policyCols,
		id, strings.TrimSpace(name), strings.TrimSpace(description), priority))
	if err != nil {
		return Policy{}, err
	}
	return s.GetPolicy(ctx, p.ID)
}

// NewVersion appends a draft version to an existing policy. The current
// active version keeps serving until Activate.
func (s *Store) NewVersion(ctx context.Context, versionID, policyID int64, body json.RawMessage, summary, activation string, actor int64) (PolicyVersion, error) {
	v, err := scanVersion(s.pool.QueryRow(ctx,
		`INSERT INTO gifting.policy_versions AS v (id, policy_id, version_no, status, body, summary, activation, created_by)
		 VALUES ($1, $2, (SELECT COALESCE(max(version_no), 0) + 1 FROM gifting.policy_versions WHERE policy_id = $2), 'draft', $3, $4, $5, $6)
		 RETURNING `+versionCols,
		versionID, policyID, body, summary, activation, actor))
	if err != nil {
		if UniqueViolation(err) {
			return PolicyVersion{}, ErrConflict
		}
		return PolicyVersion{}, err
	}
	return v, nil
}

// UpdateDraft replaces a draft or active version's body in place so an
// operator can edit and save without creating a new policy or version.
// Retired versions stay immutable (copy-as-new still creates a draft).
func (s *Store) UpdateDraft(ctx context.Context, versionID int64, body json.RawMessage, summary, activation string) (PolicyVersion, error) {
	v, err := scanVersion(s.pool.QueryRow(ctx,
		`UPDATE gifting.policy_versions AS v SET body = $2, summary = $3, activation = $4
		 WHERE v.id = $1 AND v.status IN ('draft', 'active') RETURNING `+versionCols,
		versionID, body, summary, activation))
	if noRows(err) {
		return PolicyVersion{}, ErrConflict
	}
	return v, err
}

// Activate makes a version current: the previous active version of the same
// policy is retired, the policy becomes active. One transaction.
func (s *Store) Activate(ctx context.Context, versionID, actor int64) (Policy, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Policy{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var policyID int64
	if err := tx.QueryRow(ctx,
		`SELECT policy_id FROM gifting.policy_versions WHERE id = $1 AND status IN ('draft', 'active') FOR UPDATE`, versionID).Scan(&policyID); err != nil {
		if noRows(err) {
			return Policy{}, ErrNotFound
		}
		return Policy{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE gifting.policy_versions SET status = 'retired', retired_at = now()
		 WHERE policy_id = $1 AND status = 'active' AND id <> $2`, policyID, versionID); err != nil {
		return Policy{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE gifting.policy_versions SET status = 'active', activated_by = $2, activated_at = COALESCE(activated_at, now())
		 WHERE id = $1`, versionID, actor); err != nil {
		return Policy{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE gifting.policies SET status = 'active', current_version_id = $2, updated_at = now() WHERE id = $1`,
		policyID, versionID); err != nil {
		return Policy{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Policy{}, err
	}
	return s.GetPolicy(ctx, policyID)
}

// SetPolicyStatus suspends / resumes / retires a policy. Retiring also
// retires the active version; nothing is deleted.
func (s *Store) SetPolicyStatus(ctx context.Context, id int64, status string) (Policy, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Policy{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx,
		`UPDATE gifting.policies SET status = $2, updated_at = now() WHERE id = $1 AND status <> 'retired'`, id, status)
	if err != nil {
		return Policy{}, err
	}
	if tag.RowsAffected() == 0 {
		return Policy{}, ErrConflict
	}
	if status == "retired" {
		if _, err := tx.Exec(ctx,
			`UPDATE gifting.policy_versions SET status = 'retired', retired_at = now() WHERE policy_id = $1 AND status = 'active'`, id); err != nil {
			return Policy{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Policy{}, err
	}
	return s.GetPolicy(ctx, id)
}

// ActiveRule is one active policy version as the engine loads it.
type ActiveRule struct {
	PolicyID   int64
	VersionID  int64
	Kind       string
	ScopeKind  string
	ScopeID    int64
	Priority   int
	Body       json.RawMessage
	Activation string
	// ActivatedAt supports new_periods / new_sessions activation.
	ActivatedAt time.Time
}

// LoadActiveRules reads every active policy's current active version. Small
// (operator-authored); cached by the engine and refreshed on a timer.
func (s *Store) LoadActiveRules(ctx context.Context) ([]ActiveRule, time.Time, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT p.id, v.id, p.kind, p.scope_kind, p.scope_id, p.priority, v.body, v.activation, COALESCE(v.activated_at, v.created_at)
		 FROM gifting.policies p
		 JOIN gifting.policy_versions v ON v.id = p.current_version_id AND v.status = 'active'
		 WHERE p.status = 'active'
		 ORDER BY p.kind, p.scope_kind, p.priority DESC, p.id LIMIT 5000`)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	out := make([]ActiveRule, 0, 32)
	var newest time.Time
	for rows.Next() {
		var r ActiveRule
		if err := rows.Scan(&r.PolicyID, &r.VersionID, &r.Kind, &r.ScopeKind, &r.ScopeID, &r.Priority, &r.Body, &r.Activation, &r.ActivatedAt); err != nil {
			return nil, time.Time{}, err
		}
		if r.ActivatedAt.After(newest) {
			newest = r.ActivatedAt
		}
		out = append(out, r)
	}
	return out, newest, rows.Err()
}

// RulesRev is a cheap change detector: max(updated_at) over policies. The
// engine polls this (one index-only read) instead of reloading bodies.
func (s *Store) RulesRev(ctx context.Context) (time.Time, error) {
	var t *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT max(updated_at) FROM gifting.policies`).Scan(&t); err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, nil
	}
	return *t, nil
}

// Audit appends one admin action.
func (s *Store) Audit(ctx context.Context, id, actor int64, action, entity string, entityID int64, detail any) error {
	var raw []byte
	if detail != nil {
		b, err := json.Marshal(detail)
		if err != nil {
			return err
		}
		raw = b
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO gifting.audit (id, actor_id, action, entity, entity_id, detail) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, actor, action, entity, entityID, raw)
	return err
}

// AuditRow is one audit entry.
type AuditRow struct {
	ID        int64           `json:"id,string"`
	ActorID   int64           `json:"actor_id,string"`
	Action    string          `json:"action"`
	Entity    string          `json:"entity"`
	EntityID  int64           `json:"entity_id,string"`
	Detail    json.RawMessage `json:"detail,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

// ListAudit lists audit rows for an entity (or everything), newest first.
func (s *Store) ListAudit(ctx context.Context, entity string, entityID int64, beforeID int64, limit int) ([]AuditRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if beforeID <= 0 {
		beforeID = 1<<62 - 1
	}
	q := `SELECT id, actor_id, action, entity, entity_id, detail, created_at FROM gifting.audit WHERE id < $1`
	args := []any{beforeID, limit}
	if entity != "" {
		args = append(args, entity)
		q += ` AND entity = $3`
		if entityID > 0 {
			args = append(args, entityID)
			q += ` AND entity_id = $4`
		}
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditRow, 0, limit)
	for rows.Next() {
		var a AuditRow
		if err := rows.Scan(&a.ID, &a.ActorID, &a.Action, &a.Entity, &a.EntityID, &a.Detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
