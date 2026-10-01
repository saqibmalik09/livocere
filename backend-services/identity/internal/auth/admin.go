package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Role grants moved to internal/roles (memberships + approvals). What stays
// here is the per-account permission override and the read-only access view.

// PermissionGrantInput grants, denies, or clears one permission for one
// account. Allow=false is an explicit deny that outranks every role.
type PermissionGrantInput struct {
	UserID         int64
	PermissionSlug string
	ScopeType      int16
	ScopeID        int64
	Allow          bool
	Clear          bool
	ExpiresAt      *time.Time
	ActorID        int64
}

// SetUserPermission applies a per-account override.
func (s *Service) SetUserPermission(ctx context.Context, in PermissionGrantInput) error {
	perm, ok := s.ref.PermissionBySlug(in.PermissionSlug)
	if !ok {
		return httpx.E(http.StatusBadRequest, "unknown_permission", "That permission does not exist.")
	}
	scopeType := in.ScopeType
	if scopeType == 0 {
		scopeType = store.ScopeGlobal
	}
	scopeID := in.ScopeID
	if scopeType == store.ScopeGlobal {
		scopeID = 0
	}

	if in.Clear {
		if err := s.store.ClearDirectPermission(ctx, in.UserID, perm.ID, scopeType, scopeID); err != nil {
			return fmt.Errorf("clear permission: %w", err)
		}
	} else if err := s.store.SetDirectPermission(ctx, in.UserID, perm.ID, scopeType, scopeID, in.Allow, in.ActorID, in.ExpiresAt); err != nil {
		return fmt.Errorf("set permission: %w", err)
	}

	s.grants.Invalidate(in.UserID)
	verb := "granted"
	switch {
	case in.Clear:
		verb = "cleared"
	case !in.Allow:
		verb = "denied"
	}
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.UserID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("%s permission %s in scope %d/%d by %d", verb, perm.Slug, scopeType, scopeID, in.ActorID),
	})
	return nil
}

// UserAccess is the admin view of one account's authority.
type UserAccess struct {
	UserID            int64                     `json:"user_id,string"`
	Username          string                    `json:"username"`
	Roles             []store.Grant             `json:"roles"`
	Permissions       []string                  `json:"permissions"`
	ScopedPermissions []authz.ScopePermissions  `json:"scoped_permissions"`
	Memberships       []authz.MembershipContext `json:"memberships"`
}

// UserAccess resolves everything an account can do, for the dashboard.
func (s *Service) UserAccess(ctx context.Context, userID int64) (UserAccess, error) {
	user, err := s.store.GetUserByID(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return UserAccess{}, httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
	}
	if err != nil {
		return UserAccess{}, fmt.Errorf("user lookup: %w", err)
	}
	grants, err := s.grants.For(ctx, userID)
	if err != nil {
		return UserAccess{}, fmt.Errorf("resolve grants: %w", err)
	}
	return UserAccess{
		UserID:            user.ID,
		Username:          user.Username,
		Roles:             grants.Roles,
		Permissions:       grants.GlobalPermissions(),
		ScopedPermissions: grants.ScopedPermissions(),
		Memberships:       grants.Contexts(),
	}, nil
}
