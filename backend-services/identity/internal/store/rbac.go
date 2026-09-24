package store

import (
	"context"
	"time"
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
}

// Role is a label that bundles permissions.
type Role struct {
	ID       int16   `json:"id"`
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Scope    int16   `json:"scope"`
	IsSystem bool    `json:"is_system"`
	Perms    []int16 `json:"-"`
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
		`SELECT id, slug, name, category FROM permissions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Permission, 0, 64)
	for rows.Next() {
		var p Permission
		if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.Category); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LoadRoles reads roles with their permission ids in two queries (never N+1).
func (s *Store) LoadRoles(ctx context.Context) ([]Role, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, slug, name, scope, is_system FROM roles ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, 0, 16)
	for rows.Next() {
		var r Role
		if err := rows.Scan(&r.ID, &r.Slug, &r.Name, &r.Scope, &r.IsSystem); err != nil {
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
	defer permRows.Close()

	byRole := make(map[int16][]int16, len(roles))
	for permRows.Next() {
		var roleID, permID int16
		if err := permRows.Scan(&roleID, &permID); err != nil {
			return nil, err
		}
		byRole[roleID] = append(byRole[roleID], permID)
	}
	if err := permRows.Err(); err != nil {
		return nil, err
	}
	for i := range roles {
		roles[i].Perms = byRole[roles[i].ID]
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
