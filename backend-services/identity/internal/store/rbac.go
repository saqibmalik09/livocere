package store

import (
	"context"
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

// DefaultRoleID is the role every new account receives (slug "user").
const DefaultRoleID int16 = 1

// RoleSuperAdmin is the platform superadmin (slug "superadmin").
const RoleSuperAdmin int16 = 10

// Permission is one ability in the catalog.
type Permission struct {
	ID       int16  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Category string `json:"category"`
	IsSystem bool   `json:"is_system"`
}

// Role is a label that bundles permissions.
type Role struct {
	ID              int16   `json:"id"`
	Slug            string  `json:"slug"`
	Name            string  `json:"name"`
	Scope           int16   `json:"scope"`
	IsSystem        bool    `json:"is_system"`
	ParentRoleID    *int16  `json:"parent_role_id,omitempty"`
	Perms           []int16 `json:"-"`
	ReferralTargets []int16 `json:"-"`
}

// Grant is one role a user holds, with its scope.
type Grant struct {
	RoleID    int16      `json:"role_id"`
	RoleSlug  string     `json:"role_slug"`
	RoleName  string     `json:"role_name"`
	ScopeType int16      `json:"scope_type"`
	ScopeID   int64      `json:"scope_id,string"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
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

// LoadRoles reads roles with permission ids and referral targets (never N+1).
func (s *Store) LoadRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, slug, name, scope, is_system, parent_role_id
		 FROM roles ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, 0, 16)
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name, &r.Scope, &r.IsSystem, &r.ParentRoleID); err != nil {
			rows.Close()
			return nil, err
		}
		roles = append(roles, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	permRows, err := s.pool.Query(ctx,
		`SELECT role_id, permission_id FROM role_permissions ORDER BY role_id`)
	if err != nil {
		return nil, err
	}
	byRole := make(map[int16][]int16, len(roles))
	for permRows.Next() {
		var roleID, permID int16
		if err := permRows.Scan(&roleID, &permID); err != nil {
			permRows.Close()
			return nil, err
		}
		byRole[roleID] = append(byRole[roleID], permID)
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
	targets := make(map[int16][]int16, len(roles))
	for targetRows.Next() {
		var roleID, targetID int16
		if err := targetRows.Scan(&roleID, &targetID); err != nil {
			targetRows.Close()
			return nil, err
		}
		targets[roleID] = append(targets[roleID], targetID)
	}
	targetRows.Close()
	if err := targetRows.Err(); err != nil {
		return nil, err
	}

	for i := range roles {
		roles[i].Perms = byRole[roles[i].ID]
		roles[i].ReferralTargets = targets[roles[i].ID]
	}
	return roles, nil
}

// UserGrants returns every live (unexpired) role the account holds, joined to
// role metadata. One indexed query on the user_roles primary key.
func (s *Store) UserGrants(ctx context.Context, userID int64) ([]Grant, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.slug, r.name, ur.scope_type, ur.scope_id, ur.expires_at
		 FROM user_roles ur
		 JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = $1 AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 ORDER BY r.sort_order, r.id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Grant, 0, 4)
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.RoleID, &g.RoleSlug, &g.RoleName, &g.ScopeType, &g.ScopeID, &g.ExpiresAt); err != nil {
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

// AssignRole grants a role in a scope. Idempotent.
func (s *Store) AssignRole(ctx context.Context, userID int64, roleID, scopeType int16, scopeID int64, grantedBy int64, expires *time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_roles (user_id, role_id, scope_type, scope_id, granted_by, expires_at)
		 VALUES ($1, $2, $3, $4, nullif($5,0), $6)
		 ON CONFLICT (user_id, role_id, scope_type, scope_id)
		 DO UPDATE SET expires_at = EXCLUDED.expires_at, granted_by = EXCLUDED.granted_by`,
		userID, roleID, scopeType, scopeID, grantedBy, expires,
	)
	return err
}

// RevokeRole removes a role grant in a scope.
func (s *Store) RevokeRole(ctx context.Context, userID int64, roleID, scopeType int16, scopeID int64) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM user_roles
		 WHERE user_id = $1 AND role_id = $2 AND scope_type = $3 AND scope_id = $4`,
		userID, roleID, scopeType, scopeID,
	)
	return err
}

// SetDirectPermission grants (allow=true) or denies (allow=false) one
// permission for one account without creating a role.
func (s *Store) SetDirectPermission(ctx context.Context, userID int64, permissionID, scopeType int16, scopeID int64, allow bool, grantedBy int64, expires *time.Time) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_permissions (user_id, permission_id, scope_type, scope_id, allow, granted_by, expires_at)
		 VALUES ($1, $2, $3, $4, $5, nullif($6,0), $7)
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

// CreateRoleInput is the write payload for a new role row.
type CreateRoleInput struct {
	Name              string
	Slug              string
	Scope             int16
	ParentRoleID      *int16
	PermissionIDs     []int16
	ReferralTargetIDs []int16
	SortOrder         int16
}

// UpdateRoleInput patches an existing role.
type UpdateRoleInput struct {
	ID                 int16
	Name               string
	ParentRoleID       *int16
	ClearParent        bool
	PermissionIDs      []int16
	ReferralTargetIDs  []int16
	SetPermissions     bool
	SetReferralTargets bool
}

// CreateRole inserts a role and its permission / referral-target links.
func (s *Store) CreateRole(ctx context.Context, in CreateRoleInput) (Role, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Role{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(842017)`); err != nil {
		return Role{}, err
	}
	var id int16
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM roles`).Scan(&id); err != nil {
		return Role{}, err
	}
	if id < 1 {
		return Role{}, fmt.Errorf("role id overflow")
	}
	scope := in.Scope
	if scope == 0 {
		scope = ScopeGlobal
	}
	sortOrder := in.SortOrder
	if sortOrder == 0 {
		sortOrder = id * 10
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO roles (id, slug, name, scope, is_system, sort_order, parent_role_id)
		 VALUES ($1, $2, $3, $4, FALSE, $5, $6)`,
		id, in.Slug, in.Name, scope, sortOrder, in.ParentRoleID,
	)
	if err != nil {
		return Role{}, err
	}
	if err := replaceRolePermissionsTx(ctx, tx, id, in.PermissionIDs); err != nil {
		return Role{}, err
	}
	if err := replaceReferralTargetsTx(ctx, tx, id, in.ReferralTargetIDs); err != nil {
		return Role{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Role{}, err
	}
	return Role{
		ID: id, Slug: in.Slug, Name: in.Name, Scope: scope,
		ParentRoleID: in.ParentRoleID, Perms: append([]int16(nil), in.PermissionIDs...),
		ReferralTargets: append([]int16(nil), in.ReferralTargetIDs...),
	}, nil
}

// UpdateRole patches name, parent, permissions, and referral targets.
func (s *Store) UpdateRole(ctx context.Context, in UpdateRoleInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var isSystem bool
	err = tx.QueryRow(ctx, `SELECT is_system FROM roles WHERE id = $1 FOR UPDATE`, in.ID).Scan(&isSystem)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	_ = isSystem
	if in.Name != "" {
		if _, err := tx.Exec(ctx, `UPDATE roles SET name = $2 WHERE id = $1`, in.ID, in.Name); err != nil {
			return err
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
	if in.SetPermissions {
		if err := replaceRolePermissionsTx(ctx, tx, in.ID, in.PermissionIDs); err != nil {
			return err
		}
	}
	if in.SetReferralTargets {
		if err := replaceReferralTargetsTx(ctx, tx, in.ID, in.ReferralTargetIDs); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteRole removes a non-system role.
func (s *Store) DeleteRole(ctx context.Context, id int16) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM roles WHERE id = $1 AND is_system = FALSE`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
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
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM permissions`).Scan(&id); err != nil {
		return Permission{}, err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO permissions (id, slug, name, category, is_system) VALUES ($1, $2, $3, $4, FALSE)`,
		id, slug, name, category,
	)
	if err != nil {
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

func replaceRolePermissionsTx(ctx context.Context, tx pgx.Tx, roleID int16, permIDs []int16) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	for _, pid := range permIDs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			roleID, pid,
		); err != nil {
			return err
		}
	}
	return nil
}

func replaceReferralTargetsTx(ctx context.Context, tx pgx.Tx, roleID int16, targetIDs []int16) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_referral_targets WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	for _, tid := range targetIDs {
		if tid == roleID {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO role_referral_targets (role_id, target_role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			roleID, tid,
		); err != nil {
			return err
		}
	}
	return nil
}
