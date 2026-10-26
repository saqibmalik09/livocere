package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Scope types. A role or permission grant means something only inside a scope:
// the whole platform, one live room, one agency, or one country.
const (
	ScopeGlobal   int16 = 1
	ScopeLiveRoom int16 = 2
	ScopeAgency   int16 = 3
	ScopeCountry  int16 = 4
)

// DefaultRoleID is the role every new account receives (slug "user"). It is
// the only role that still lives in user_roles; everything else is a
// membership.
const DefaultRoleID int16 = 1

// RoleAdministrator is the platform Administrator role (slug "administrator", id 10).
const RoleAdministrator int16 = 10

// RoleSuperAdmin is the legacy Go name for RoleAdministrator (id only — not a slug).
const RoleSuperAdmin = RoleAdministrator

// IsImmutableRole is true for roles that every platform depends on and that
// must never be suspended or retired: the default "user" role (every account
// gets it at signup) and the Administrator role.
func IsImmutableRole(id int16) bool {
	return id == DefaultRoleID || id == RoleAdministrator
}

// Role definition lifecycle.
const (
	RoleDraft     int16 = 1
	RoleActive    int16 = 2
	RoleSuspended int16 = 3
	RoleRetired   int16 = 4
)

// Reach: how far a permission held through a role extends in the tree.
const (
	ReachSelf        int16 = 1
	ReachDirect      int16 = 2
	ReachDescendants int16 = 3
	ReachPlatform    int16 = 4
)

// Permission is one ability in the catalog.
type Permission struct {
	ID       int16  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Category string `json:"category"`
	IsSystem bool   `json:"is_system"`
}

// RolePolicy is the per-role approval + recruitment configuration. It is data
// edited from the dashboard and validated in Go; the engine never reads raw
// JSON at request time.
type RolePolicy struct {
	Approval struct {
		// Mode: "parent" (upline chain or platform), "platform" (only
		// platform-reach approvers).
		Mode     string `json:"mode"`
		TTLHours int    `json:"ttl_hours"`
		// AutoApprove: an eligible approver may use "approve now" when
		// assigning this role, activating the member in one step. Off (the
		// default, like every policy switch) means every placement opens a
		// pending request — whoever an upline picks as downline, someone
		// still has to approve it.
		AutoApprove bool `json:"auto_approve"`
	} `json:"approval"`
	Recruitment struct {
		SelfApply     bool `json:"self_apply"`
		ReferralApply bool `json:"referral_apply"`
	} `json:"recruitment"`
	// Membership is what a member of this role may do about their own place
	// in the tree, without holding any engine permission. Every switch is off
	// by default: a missing or malformed policy grants nothing.
	Membership struct {
		// LeaveUpline: the member may detach from their upline (the role and
		// their own downline are kept), reason required, upline informed.
		LeaveUpline bool `json:"leave_upline"`
		// RemoveDownline: the member may remove a direct downline from the
		// role, reason required, member informed.
		RemoveDownline bool `json:"remove_downline"`
		// ShiftUpline: the member may ask to move under a new upline (by that
		// upline's referral code); the new upline approves or rejects.
		ShiftUpline bool `json:"shift_upline"`
	} `json:"membership"`
	// Face: applications for this role demand a verified face identity.
	// Enforced server-side at apply AND re-checked at approval; no effect
	// while the global face.enabled switch is off.
	Face struct {
		Required bool `json:"required"`
	} `json:"face"`
}

// Role is a definition: identity (uid/code/slug), display (title), lifecycle,
// the permission set with reach, and the hierarchy/recruitment policy.
type Role struct {
	ID                 int16      `json:"id"`
	UID                string     `json:"uid"`
	Code               string     `json:"code"`
	Slug               string     `json:"slug"`
	Name               string     `json:"name"` // alias of Title kept for older clients
	Title              string     `json:"title"`
	Description        string     `json:"description"`
	Scope              int16      `json:"scope"`
	Status             int16      `json:"status"`
	Version            int        `json:"version"`
	IsSystem           bool       `json:"is_system"`
	ParentRoleID       *int16     `json:"parent_role_id,omitempty"`
	AllowSameRoleChild bool       `json:"allow_same_role_child"`
	Policy             RolePolicy `json:"policy"`
	Form               FormFields `json:"form"` // application form candidates fill in
	UpdatedAt          time.Time  `json:"updated_at"`
	Perms              []int16    `json:"-"`
	PermReach          map[int16]int16 `json:"-"`
	ReferralTargets    []int16    `json:"-"` // roles that may be placed directly under this one
	// UplineRoleIDs are the roles a member of this one may report to: the
	// declared parent plus every role that lists this one as a child. A role
	// can therefore sit under several different uplines (multi-line trees).
	UplineRoleIDs []int16  `json:"-"`
	Aliases       []string `json:"-"`
}

// Grant is one role a user holds, with its scope and (when it is a
// membership) its placement in the tree.
type Grant struct {
	RoleID       int16      `json:"role_id"`
	RoleSlug     string     `json:"role_slug"`
	RoleName     string     `json:"role_name"`
	ScopeType    int16      `json:"scope_type"`
	ScopeID      int64      `json:"scope_id,string"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	MembershipID int64      `json:"membership_id,string,omitempty"`
	ParentID     int64      `json:"parent_membership_id,string,omitempty"`
	RootID       int64      `json:"root_membership_id,string,omitempty"`
	Status       int16      `json:"status,omitempty"`
}

// DirectPermission is a permission granted or denied to one account.
type DirectPermission struct {
	PermissionID int16
	ScopeType    int16
	ScopeID      int64
	Allow        bool
}

// LoadPermissions reads the permission catalog for the in-process cache.
func (s *Store) LoadPermissions(ctx context.Context) ([]Permission, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, slug, name, category, COALESCE(is_system, false)
		 FROM permissions ORDER BY category, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Permission, 0, 64)
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Category, &p.IsSystem); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LoadRoles reads roles with permission ids + reach, child rules and aliases
// (four indexed queries, never N+1).
func (s *Store) LoadRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, uid::text, code, slug, name, title, description, scope, status, version,
		        is_system, parent_role_id, allow_same_role_child, policy, form, updated_at
		 FROM roles ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, 0, 16)
	for rows.Next() {
		var r Role
		var policy, form []byte
		if err := rows.Scan(&r.ID, &r.UID, &r.Code, &r.Slug, &r.Name, &r.Title, &r.Description, &r.Scope,
			&r.Status, &r.Version, &r.IsSystem, &r.ParentRoleID, &r.AllowSameRoleChild, &policy, &form, &r.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		if len(policy) > 0 {
			_ = json.Unmarshal(policy, &r.Policy) // malformed policy → zero value → strictest defaults
		}
		r.Form = FormFields{}
		if len(form) > 0 {
			_ = json.Unmarshal(form, &r.Form) // malformed form → empty form, never a crash
		}
		if r.Title == "" {
			r.Title = r.Name
		}
		r.PermReach = make(map[int16]int16, 8)
		roles = append(roles, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	index := make(map[int16]int, len(roles))
	for i := range roles {
		index[roles[i].ID] = i
	}

	permRows, err := s.pool.Query(ctx,
		`SELECT role_id, permission_id, reach FROM role_permissions ORDER BY role_id, permission_id`)
	if err != nil {
		return nil, err
	}
	for permRows.Next() {
		var roleID, permID, reach int16
		if err := permRows.Scan(&roleID, &permID, &reach); err != nil {
			permRows.Close()
			return nil, err
		}
		if i, ok := index[roleID]; ok {
			roles[i].Perms = append(roles[i].Perms, permID)
			roles[i].PermReach[permID] = reach
		}
	}
	permRows.Close()
	if err := permRows.Err(); err != nil {
		return nil, err
	}

	targetRows, err := s.pool.Query(ctx,
		`SELECT role_id, target_role_id FROM role_referral_targets ORDER BY role_id`)
	if err != nil {
		return nil, err
	}
	for targetRows.Next() {
		var roleID, targetID int16
		if err := targetRows.Scan(&roleID, &targetID); err != nil {
			targetRows.Close()
			return nil, err
		}
		if i, ok := index[roleID]; ok {
			roles[i].ReferralTargets = append(roles[i].ReferralTargets, targetID)
		}
		if j, ok := index[targetID]; ok {
			roles[j].UplineRoleIDs = append(roles[j].UplineRoleIDs, roleID)
		}
	}
	targetRows.Close()
	if err := targetRows.Err(); err != nil {
		return nil, err
	}
	// The declared parent is always an upline, listed first.
	for i := range roles {
		p := roles[i].ParentRoleID
		if p == nil {
			continue
		}
		seen := false
		for _, id := range roles[i].UplineRoleIDs {
			if id == *p {
				seen = true
				break
			}
		}
		if !seen {
			roles[i].UplineRoleIDs = append([]int16{*p}, roles[i].UplineRoleIDs...)
		}
	}

	aliasRows, err := s.pool.Query(ctx, `SELECT role_id, slug FROM role_aliases ORDER BY role_id, created_at`)
	if err != nil {
		return nil, err
	}
	for aliasRows.Next() {
		var roleID int16
		var slug string
		if err := aliasRows.Scan(&roleID, &slug); err != nil {
			aliasRows.Close()
			return nil, err
		}
		if i, ok := index[roleID]; ok {
			roles[i].Aliases = append(roles[i].Aliases, slug)
		}
	}
	aliasRows.Close()
	return roles, aliasRows.Err()
}

// UserGrants returns every live role the account holds: the default role from
// user_roles plus every active membership. Two indexed lookups on user_id.
func (s *Store) UserGrants(ctx context.Context, userID int64) ([]Grant, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.slug, r.title, ur.scope_type, ur.scope_id, ur.expires_at, 0::bigint, 0::bigint, 0::bigint, 2::smallint, r.sort_order
		 FROM user_roles ur
		 JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = $1 AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 UNION ALL
		 SELECT r.id, r.slug, r.title, m.scope_type, m.scope_id, NULL, m.id, COALESCE(m.parent_id, 0), m.root_id, m.status, r.sort_order
		 FROM memberships m
		 JOIN roles r ON r.id = m.role_id
		 WHERE m.user_id = $1 AND m.status = 2 AND r.status = 2
		 ORDER BY 11, 1`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Grant, 0, 4)
	for rows.Next() {
		var g Grant
		var sort int16
		if err := rows.Scan(&g.RoleID, &g.RoleSlug, &g.RoleName, &g.ScopeType, &g.ScopeID, &g.ExpiresAt,
			&g.MembershipID, &g.ParentID, &g.RootID, &g.Status, &sort); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// UserDirectPermissions returns per-account grants and denials.
func (s *Store) UserDirectPermissions(ctx context.Context, userID int64) ([]DirectPermission, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT permission_id, scope_type, scope_id, allow
		 FROM user_permissions
		 WHERE user_id = $1 AND (expires_at IS NULL OR expires_at > now())`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]DirectPermission, 0, 4)
	for rows.Next() {
		var d DirectPermission
		if err := rows.Scan(&d.PermissionID, &d.ScopeType, &d.ScopeID, &d.Allow); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// PermissionOverride is one direct row with its paperwork: who wrote it, when,
// and when it lapses. The engine only needs allow/deny; this is for the
// dashboard, which has to explain an override to the person reading it.
type PermissionOverride struct {
	PermissionID int16
	ScopeType    int16
	ScopeID      int64
	Allow        bool
	GrantedBy    int64
	GrantedAt    time.Time
	ExpiresAt    *time.Time
}

// UserPermissionOverrides lists the account's live direct rows. Expired rows
// are left out so the screen matches what the engine actually enforces.
func (s *Store) UserPermissionOverrides(ctx context.Context, userID int64) ([]PermissionOverride, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT permission_id, scope_type, scope_id, allow, coalesce(granted_by, 0), granted_at, expires_at
		 FROM user_permissions
		 WHERE user_id = $1 AND (expires_at IS NULL OR expires_at > now())
		 ORDER BY permission_id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PermissionOverride, 0, 8)
	for rows.Next() {
		var o PermissionOverride
		if err := rows.Scan(&o.PermissionID, &o.ScopeType, &o.ScopeID, &o.Allow, &o.GrantedBy, &o.GrantedAt, &o.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// AssignDefaultRole grants the default role in user_roles. Idempotent. Every
// other role goes through memberships.
func (s *Store) AssignDefaultRole(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id, scope_type, scope_id)
		 VALUES ($1, $2, $3, 0) ON CONFLICT DO NOTHING`,
		userID, DefaultRoleID, ScopeGlobal,
	)
	return err
}

// SetDirectPermission grants (allow=true) or denies (allow=false) one
// permission for one account without creating a role.
func (s *Store) SetDirectPermission(ctx context.Context, userID int64, permissionID, scopeType int16, scopeID int64, allow bool, grantedBy int64, expires *time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_permissions (user_id, permission_id, scope_type, scope_id, allow, granted_by, expires_at)
		 VALUES ($1, $2, $3, $4, $5, nullif($6::bigint, 0), $7)
		 ON CONFLICT (user_id, permission_id, scope_type, scope_id)
		 DO UPDATE SET allow = EXCLUDED.allow, granted_by = EXCLUDED.granted_by, expires_at = EXCLUDED.expires_at`,
		userID, permissionID, scopeType, scopeID, allow, grantedBy, expires,
	)
	return err
}

// ClearDirectPermission drops a per-account override, falling back to roles.
func (s *Store) ClearDirectPermission(ctx context.Context, userID int64, permissionID, scopeType int16, scopeID int64) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM user_permissions
		 WHERE user_id = $1 AND permission_id = $2 AND scope_type = $3 AND scope_id = $4`,
		userID, permissionID, scopeType, scopeID,
	)
	return err
}

// PermReach pairs a permission with how far it reaches in the tree.
type PermReach struct {
	PermissionID int16
	Reach        int16
}

// CreateRoleInput is the write payload for a new role row.
type CreateRoleInput struct {
	Title              string
	Slug               string
	Description        string
	Scope              int16
	Status             int16
	ParentRoleID       *int16
	AllowSameRoleChild bool
	Policy             RolePolicy
	Permissions        []PermReach
	ChildRoleIDs       []int16
	SortOrder          int16
	ActorID            int64
}

// CreateRole inserts a role (sequence id, permanent code, uuid), its
// permission / child links, its primary alias and version 1.
func (s *Store) CreateRole(ctx context.Context, in CreateRoleInput) (int16, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var id int16
	if err := tx.QueryRow(ctx, `SELECT nextval('roles_id_seq')::smallint`).Scan(&id); err != nil {
		return 0, err
	}
	scope := in.Scope
	if scope == 0 {
		scope = ScopeGlobal
	}
	status := in.Status
	if status == 0 {
		status = RoleDraft
	}
	sortOrder := in.SortOrder
	if sortOrder == 0 {
		sortOrder = id // new roles sort after the seeded ones, in creation order
	}
	policy, err := json.Marshal(in.Policy)
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO roles (id, code, slug, name, title, description, scope, status, is_system, sort_order,
		                    parent_role_id, allow_same_role_child, policy)
		 VALUES ($1, 'ROLE-' || lpad(nextval('role_code_seq')::text, 6, '0'), $2, $3, $3, $4, $5, $6, FALSE, $7, $8, $9, $10)`,
		id, in.Slug, in.Title, in.Description, scope, status, sortOrder, in.ParentRoleID, in.AllowSameRoleChild, policy,
	)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO role_aliases (slug, role_id, is_primary) VALUES ($1, $2, TRUE)`, in.Slug, id); err != nil {
		return 0, err
	}
	if err := replaceRolePermissionsTx(ctx, tx, id, in.Permissions); err != nil {
		return 0, err
	}
	if err := replaceReferralTargetsTx(ctx, tx, id, in.ChildRoleIDs); err != nil {
		return 0, err
	}
	if err := snapshotRoleTx(ctx, tx, id, in.ActorID); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateRoleInput patches an existing role. Nil / false means "leave alone".
type UpdateRoleInput struct {
	ID                 int16
	Title              *string
	Description        *string
	Slug               *string // rename: becomes the primary alias, old slug stays resolvable
	ParentRoleID       *int16
	ClearParent        bool
	AllowSameRoleChild *bool
	Policy             *RolePolicy
	Form               *FormFields // replaces the application form
	Permissions        []PermReach
	SetPermissions     bool
	ChildRoleIDs       []int16
	SetChildren        bool
	// UplineRoleIDs replaces the set of roles this one may report to. The
	// first entry (or the current parent, if still listed) becomes the
	// declared parent; an empty set makes the role top-level.
	UplineRoleIDs []int16
	SetUplines    bool
	Status        *int16
	ActorID       int64
}

// UpdateRole applies a patch, bumps version, and appends a snapshot.
func (s *Store) UpdateRole(ctx context.Context, in UpdateRoleInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var exists bool
	err = tx.QueryRow(ctx, `SELECT TRUE FROM roles WHERE id = $1 FOR UPDATE`, in.ID).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if in.Title != nil {
		if _, err := tx.Exec(ctx, `UPDATE roles SET title = $2, name = $2 WHERE id = $1`, in.ID, *in.Title); err != nil {
			return err
		}
	}
	if in.Description != nil {
		if _, err := tx.Exec(ctx, `UPDATE roles SET description = $2 WHERE id = $1`, in.ID, *in.Description); err != nil {
			return err
		}
	}
	if in.Slug != nil {
		if _, err := tx.Exec(ctx, `UPDATE role_aliases SET is_primary = FALSE WHERE role_id = $1`, in.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_aliases (slug, role_id, is_primary) VALUES ($1, $2, TRUE)
			 ON CONFLICT (slug) DO UPDATE SET is_primary = TRUE WHERE role_aliases.role_id = EXCLUDED.role_id`,
			*in.Slug, in.ID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE roles SET slug = $2 WHERE id = $1`, in.ID, *in.Slug)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	if in.ClearParent {
		if _, err := tx.Exec(ctx, `UPDATE roles SET parent_role_id = NULL WHERE id = $1`, in.ID); err != nil {
			return err
		}
	} else if in.ParentRoleID != nil {
		if *in.ParentRoleID == in.ID {
			return errors.New("role cannot report to itself")
		}
		if _, err := tx.Exec(ctx, `UPDATE roles SET parent_role_id = $2 WHERE id = $1`, in.ID, *in.ParentRoleID); err != nil {
			return err
		}
	}
	if in.AllowSameRoleChild != nil {
		if _, err := tx.Exec(ctx, `UPDATE roles SET allow_same_role_child = $2 WHERE id = $1`, in.ID, *in.AllowSameRoleChild); err != nil {
			return err
		}
	}
	if in.Policy != nil {
		raw, err := json.Marshal(in.Policy)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE roles SET policy = $2 WHERE id = $1`, in.ID, raw); err != nil {
			return err
		}
	}
	if in.Form != nil {
		fields := *in.Form
		if fields == nil {
			fields = FormFields{}
		}
		raw, err := json.Marshal(fields)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE roles SET form = $2 WHERE id = $1`, in.ID, raw); err != nil {
			return err
		}
	}
	if in.Status != nil {
		if _, err := tx.Exec(ctx, `UPDATE roles SET status = $2 WHERE id = $1`, in.ID, *in.Status); err != nil {
			return err
		}
	}
	if in.SetPermissions {
		if err := replaceRolePermissionsTx(ctx, tx, in.ID, in.Permissions); err != nil {
			return err
		}
	}
	if in.SetChildren {
		if err := replaceReferralTargetsTx(ctx, tx, in.ID, in.ChildRoleIDs); err != nil {
			return err
		}
	}
	if in.SetUplines {
		if err := replaceUplinesTx(ctx, tx, in.ID, in.UplineRoleIDs); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE roles SET version = version + 1, updated_at = now() WHERE id = $1`, in.ID); err != nil {
		return err
	}
	if err := snapshotRoleTx(ctx, tx, in.ID, in.ActorID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteDraftRole hard-deletes a Draft role that never had a membership.
// Everything else is retired, never deleted, so its id and code stay taken.
func (s *Store) DeleteDraftRole(ctx context.Context, id int16) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM roles WHERE id = $1 AND is_system = FALSE AND status = $2
		   AND NOT EXISTS (SELECT 1 FROM memberships m WHERE m.role_id = $1)
		   AND NOT EXISTS (SELECT 1 FROM role_requests q WHERE q.role_id = $1)`,
		id, RoleDraft)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RoleVersion is one row of a role's history.
type RoleVersion struct {
	Version   int             `json:"version"`
	Snapshot  json.RawMessage `json:"snapshot"`
	ChangedBy int64           `json:"changed_by,string"`
	CreatedAt time.Time       `json:"created_at"`
}

// ListRoleVersions returns a role's history newest first (bounded).
func (s *Store) ListRoleVersions(ctx context.Context, roleID int16, limit int) ([]RoleVersion, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT version, snapshot, COALESCE(changed_by, 0), created_at
		 FROM role_versions WHERE role_id = $1 ORDER BY version DESC LIMIT $2`, roleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleVersion, 0, limit)
	for rows.Next() {
		var v RoleVersion
		if err := rows.Scan(&v.Version, &v.Snapshot, &v.ChangedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// CountRoleMemberships returns live membership count for a role (retire guard).
func (s *Store) CountRoleMemberships(ctx context.Context, roleID int16) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM memberships WHERE role_id = $1 AND status IN (2, 3)`, roleID).Scan(&n)
	return n, err
}

// RoleMemberUserIDs lists distinct holders of a role's live memberships, capped
// so retirement notifications never walk an unbounded set.
func (s *Store) RoleMemberUserIDs(ctx context.Context, roleID int16, limit int) ([]int64, error) {
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM memberships WHERE role_id = $1 AND status IN (2, 3) LIMIT $2`,
		roleID, limit)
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

// TransferRoleMemberships moves every live membership from one role to another
// in place: tree links, uplines and downlines stay exactly where they are.
// Each affected account is marked reward-dirty in the same statement
// (mirrors MarkRewardDirty) so USER_ROLE campaign messages follow the change.
func (s *Store) TransferRoleMemberships(ctx context.Context, from, to int16) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`WITH moved AS (
		    UPDATE memberships SET role_id = $2, version = version + 1, updated_at = now()
		     WHERE role_id = $1 AND status IN (2, 3)
		     RETURNING user_id
		 ), marked AS (
		    INSERT INTO reward_dirty (user_id, mask, first_dirty_at, next_eval_at)
		    SELECT DISTINCT user_id, $3, now(), now() + $4::interval FROM moved
		    ON CONFLICT (user_id) DO UPDATE SET mask = reward_dirty.mask | EXCLUDED.mask,
		      next_eval_at = LEAST(reward_dirty.next_eval_at, EXCLUDED.next_eval_at), updated_at = now()
		 )
		 SELECT count(*) FROM moved`, from, to, RewardDirtyRole, RewardRoleDebounce).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// RevokeRoleMemberships ends every live membership of a role. Children keep
// their parent links (DispositionKeep semantics: the tree does not collapse).
// Each affected account is marked reward-dirty in the same statement
// (mirrors MarkRewardDirty) so USER_ROLE campaign messages follow the change.
func (s *Store) RevokeRoleMemberships(ctx context.Context, roleID int16, reason string) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`WITH ended AS (
		    UPDATE memberships SET status = $2, version = version + 1, updated_at = now(),
		           ended_at = now(), ended_reason = $3
		     WHERE role_id = $1 AND status IN (2, 3)
		     RETURNING user_id
		 ), marked AS (
		    INSERT INTO reward_dirty (user_id, mask, first_dirty_at, next_eval_at)
		    SELECT DISTINCT user_id, $4, now(), now() + $5::interval FROM ended
		    ON CONFLICT (user_id) DO UPDATE SET mask = reward_dirty.mask | EXCLUDED.mask,
		      next_eval_at = LEAST(reward_dirty.next_eval_at, EXCLUDED.next_eval_at), updated_at = now()
		 )
		 SELECT count(*) FROM ended`, roleID, MembershipRevoked, reason, RewardDirtyRole, RewardRoleDebounce).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// CreatePermission inserts a custom permission.
func (s *Store) CreatePermission(ctx context.Context, slug, name, category string) (Permission, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Permission{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(842018)`); err != nil {
		return Permission{}, err
	}
	var id int16
	if err := tx.QueryRow(ctx, `SELECT GREATEST(COALESCE(MAX(id), 0), 200) + 1 FROM permissions`).Scan(&id); err != nil {
		return Permission{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO permissions (id, slug, name, category, is_system) VALUES ($1, $2, $3, $4, FALSE)`,
		id, slug, name, category,
	)
	if err != nil {
		return Permission{}, err
	}
	// Platform owner always holds every ability at platform reach — same
	// invariant as 00002's seed and 00078's backfill. Without this, a newly
	// created permission cannot be granted by Administrator (escalation).
	if _, err = tx.Exec(ctx,
		`INSERT INTO role_permissions (role_id, permission_id, reach)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (role_id, permission_id) DO UPDATE SET reach = EXCLUDED.reach`,
		RoleAdministrator, id, ReachPlatform,
	); err != nil {
		return Permission{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Permission{}, err
	}
	return Permission{ID: id, Slug: slug, Name: name, Category: category}, nil
}

// UpdatePermission renames a permission (slug stays stable once issued).
func (s *Store) UpdatePermission(ctx context.Context, id int16, name, category string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE permissions SET name = COALESCE(NULLIF($2,''), name),
		                         category = COALESCE(NULLIF($3,''), category)
		 WHERE id = $1`,
		id, name, category,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeletePermission removes a non-system permission.
func (s *Store) DeletePermission(ctx context.Context, id int16) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM permissions WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func replaceRolePermissionsTx(ctx context.Context, tx pgx.Tx, roleID int16, perms []PermReach) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	if len(perms) == 0 {
		return nil
	}
	ids := make([]int16, 0, len(perms))
	reach := make([]int16, 0, len(perms))
	for _, p := range perms {
		r := p.Reach
		if r < ReachSelf || r > ReachPlatform {
			r = ReachSelf
		}
		ids = append(ids, p.PermissionID)
		reach = append(reach, r)
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO role_permissions (role_id, permission_id, reach)
		 SELECT $1, u.pid, u.reach FROM unnest($2::smallint[], $3::smallint[]) AS u(pid, reach)
		 ON CONFLICT (role_id, permission_id) DO UPDATE SET reach = EXCLUDED.reach`,
		roleID, ids, reach)
	return err
}

func replaceReferralTargetsTx(ctx context.Context, tx pgx.Tx, roleID int16, targetIDs []int16) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_referral_targets WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	clean := make([]int16, 0, len(targetIDs))
	for _, tid := range targetIDs {
		if tid != roleID {
			clean = append(clean, tid)
		}
	}
	if len(clean) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO role_referral_targets (role_id, target_role_id)
		 SELECT $1, t FROM unnest($2::smallint[]) AS t ON CONFLICT DO NOTHING`,
		roleID, clean)
	return err
}

// replaceUplinesTx rewrites the reverse edges (upline → this role) so the
// role may be placed under any of uplineIDs, and keeps parent_role_id
// pointing at one of them (the current parent if still allowed, else the
// first). No uplines = top-level role.
func replaceUplinesTx(ctx context.Context, tx pgx.Tx, roleID int16, uplineIDs []int16) error {
	clean := make([]int16, 0, len(uplineIDs))
	for _, id := range uplineIDs {
		if id != roleID {
			clean = append(clean, id)
		}
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM role_referral_targets WHERE target_role_id = $1 AND NOT (role_id = ANY($2::smallint[]))`,
		roleID, clean); err != nil {
		return err
	}
	if len(clean) == 0 {
		_, err := tx.Exec(ctx, `UPDATE roles SET parent_role_id = NULL WHERE id = $1`, roleID)
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO role_referral_targets (role_id, target_role_id)
		 SELECT u, $1 FROM unnest($2::smallint[]) AS u ON CONFLICT DO NOTHING`,
		roleID, clean); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`UPDATE roles
		    SET parent_role_id = CASE WHEN parent_role_id = ANY($2::smallint[]) THEN parent_role_id ELSE $3::smallint END
		  WHERE id = $1`,
		roleID, clean, clean[0])
	return err
}

// snapshotRoleTx appends the role's current row (with permissions and
// children) to role_versions under its current version number.
func snapshotRoleTx(ctx context.Context, tx pgx.Tx, roleID int16, actorID int64) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO role_versions (role_id, version, snapshot, changed_by)
		 SELECT r.id, r.version,
		        jsonb_build_object(
		          'uid', r.uid, 'code', r.code, 'slug', r.slug, 'title', r.title, 'description', r.description,
		          'scope', r.scope, 'status', r.status, 'parent_role_id', r.parent_role_id,
		          'allow_same_role_child', r.allow_same_role_child, 'policy', r.policy, 'form', r.form,
		          'permissions', COALESCE((SELECT jsonb_agg(jsonb_build_object('permission_id', rp.permission_id, 'reach', rp.reach) ORDER BY rp.permission_id)
		                                   FROM role_permissions rp WHERE rp.role_id = r.id), '[]'::jsonb),
		          'children', COALESCE((SELECT jsonb_agg(t.target_role_id ORDER BY t.target_role_id)
		                                FROM role_referral_targets t WHERE t.role_id = r.id), '[]'::jsonb)),
		        NULLIF($2::bigint, 0)
		 FROM roles r WHERE r.id = $1
		 ON CONFLICT (role_id, version) DO UPDATE SET snapshot = EXCLUDED.snapshot, changed_by = EXCLUDED.changed_by, created_at = now()`,
		roleID, actorID)
	if err != nil {
		return fmt.Errorf("snapshot role: %w", err)
	}
	return nil
}
