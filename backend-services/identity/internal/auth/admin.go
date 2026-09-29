package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"xani.dev/identity/internal/authz"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// RoleGrantInput assigns a role to an account inside a scope.
//
// This is the whole "a host can also be an agency admin" story: the same
// account gets a second role whose scope points at one agency, and from then
// on it carries agency permissions there and nowhere else.
type RoleGrantInput struct {
	UserID    int64
	RoleSlug  string
	ScopeType int16
	ScopeID   int64
	ExpiresAt *time.Time
	ActorID   int64
}

// AssignRole grants a role. It validates the scope against the role's declared
// scope, so a live-room role cannot be handed out platform-wide by mistake.
func (s *Service) AssignRole(ctx context.Context, in RoleGrantInput) error {
	role, ok := s.ref.RoleBySlug(in.RoleSlug)
	if !ok {
		return httpx.E(http.StatusBadRequest, "unknown_role", "That role does not exist.")
	}
	scopeType, scopeID, err := normalizeScope(role, in.ScopeType, in.ScopeID)
	if err != nil {
		return err
	}
	if _, err := s.store.GetUserByID(ctx, in.UserID); errors.Is(err, store.ErrNotFound) {
		return httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
	} else if err != nil {
		return fmt.Errorf("user lookup: %w", err)
	}

	if err := s.store.AssignRole(ctx, in.UserID, role.ID, scopeType, scopeID, in.ActorID, in.ExpiresAt); err != nil {
		return fmt.Errorf("assign role: %w", err)
	}
	s.applyRewards(ctx, in.UserID, "role", role.ID)
	// Drop the cached grants so the change is visible on the next request
	// rather than up to 15 seconds later.
	s.grants.Invalidate(in.UserID)
	if len(role.ReferralTargets) > 0 {
		if _, err := s.EnsureReferralCode(ctx, in.UserID, role.ID); err != nil {
			slog.Warn("referral code ensure after role assign failed", "user_id", in.UserID, "role_id", role.ID, "err", err)
		}
	}
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.UserID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("granted role %s in scope %d/%d by %d", role.Slug, scopeType, scopeID, in.ActorID),
	})
	return nil
}

// RevokeRole removes a role grant.
func (s *Service) RevokeRole(ctx context.Context, in RoleGrantInput) error {
	role, ok := s.ref.RoleBySlug(in.RoleSlug)
	if !ok {
		return httpx.E(http.StatusBadRequest, "unknown_role", "That role does not exist.")
	}
	scopeType, scopeID, err := normalizeScope(role, in.ScopeType, in.ScopeID)
	if err != nil {
		return err
	}
	if err := s.store.RevokeRole(ctx, in.UserID, role.ID, scopeType, scopeID); err != nil {
		return fmt.Errorf("revoke role: %w", err)
	}
	s.grants.Invalidate(in.UserID)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.UserID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("revoked role %s in scope %d/%d by %d", role.Slug, scopeType, scopeID, in.ActorID),
	})
	return nil
}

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
	UserID            int64                    `json:"user_id,string"`
	Username          string                   `json:"username"`
	Roles             []store.Grant            `json:"roles"`
	Permissions       []string                 `json:"permissions"`
	ScopedPermissions []authz.ScopePermissions `json:"scoped_permissions"`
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
	}, nil
}

// normalizeScope keeps grants honest: a role declared for one agency cannot be
// granted platform-wide, and a global role ignores any scope id sent with it.
func normalizeScope(role store.Role, scopeType int16, scopeID int64) (int16, int64, error) {
	if scopeType == 0 {
		scopeType = role.Scope
	}
	if role.Scope == store.ScopeGlobal {
		return store.ScopeGlobal, 0, nil
	}
	if scopeType != role.Scope {
		return 0, 0, httpx.E(http.StatusBadRequest, "scope_mismatch",
			"That role can only be granted inside its own scope.")
	}
	if scopeID == 0 {
		return 0, 0, httpx.E(http.StatusBadRequest, "scope_required",
			"This role needs a target — the live room, agency or country it applies to.")
	}
	return scopeType, scopeID, nil
}
