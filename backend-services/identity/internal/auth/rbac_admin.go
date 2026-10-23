package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Role definitions, memberships, approvals, referral codes and the downline
// live in internal/roles. This file keeps the permission catalog and the
// referral-code-length setting, which are plain reference data.

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{1,62}$`)

func (s *Service) reloadRef(ctx context.Context) {
	if err := s.ref.Reload(ctx); err != nil {
		slog.Warn("refdata reload after rbac write failed", "err", err)
	}
}

// CreatePermissionInput is the admin form for a new ability.
type CreatePermissionInput struct {
	Slug     string
	Name     string
	Category string
	ActorID  int64
}

// CreatePermission adds a catalog ability and reloads cache.
func (s *Service) CreatePermission(ctx context.Context, in CreatePermissionInput) (store.Permission, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	name := strings.TrimSpace(in.Name)
	category := strings.ToLower(strings.TrimSpace(in.Category))
	if !slugRe.MatchString(slug) {
		return store.Permission{}, httpx.E(http.StatusBadRequest, "invalid_slug",
			"Permission slug must start with a letter and use lowercase letters, numbers, dots, dashes or underscores.")
	}
	if name == "" {
		return store.Permission{}, httpx.E(http.StatusBadRequest, "invalid_name", "Give the permission a short label.")
	}
	if category == "" {
		category = "custom"
	}
	if _, exists := s.ref.PermissionBySlug(slug); exists {
		return store.Permission{}, httpx.E(http.StatusConflict, "slug_taken", "That permission slug already exists.")
	}
	p, err := s.store.CreatePermission(ctx, slug, name, category)
	if err != nil {
		return store.Permission{}, fmt.Errorf("create permission: %w", err)
	}
	s.reloadRef(ctx)
	// Administrator's role set grew — every member's cached grants are stale.
	if s.grants != nil {
		s.grants.InvalidateAll()
	}
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.ActorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("created permission %s", slug),
	})
	return p, nil
}

// UpdatePermission renames / recategorizes an ability.
func (s *Service) UpdatePermission(ctx context.Context, id int16, name, category string, actorID int64) (store.Permission, error) {
	if err := s.store.UpdatePermission(ctx, id, strings.TrimSpace(name), strings.ToLower(strings.TrimSpace(category))); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.Permission{}, httpx.E(http.StatusNotFound, "unknown_permission", "That permission does not exist.")
		}
		return store.Permission{}, fmt.Errorf("update permission: %w", err)
	}
	s.reloadRef(ctx)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: actorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("updated permission %d", id),
	})
	for _, p := range s.ref.Permissions() {
		if p.ID == id {
			return p, nil
		}
	}
	return store.Permission{}, httpx.E(http.StatusNotFound, "unknown_permission", "That permission does not exist.")
}

// DeletePermission removes a custom ability.
func (s *Service) DeletePermission(ctx context.Context, id int16, actorID int64) error {
	for _, p := range s.ref.Permissions() {
		if p.ID == id && p.IsSystem {
			return httpx.E(http.StatusForbidden, "system_permission", "Built-in permissions cannot be deleted.")
		}
	}
	if err := s.store.DeletePermission(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.E(http.StatusNotFound, "unknown_permission", "That permission does not exist.")
		}
		return fmt.Errorf("delete permission: %w", err)
	}
	s.reloadRef(ctx)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: actorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("deleted permission %d", id),
	})
	return nil
}

// ReferralSettingsView is the dashboard settings block.
type ReferralSettingsView struct {
	CodeLength int `json:"code_length"`
}

// ReferralSettings returns the configured code length.
func (s *Service) ReferralSettings() ReferralSettingsView {
	return ReferralSettingsView{CodeLength: s.settings.ReferralCodeLength()}
}

// SetReferralCodeLength updates app_settings and the in-process cache.
func (s *Service) SetReferralCodeLength(ctx context.Context, length int, actorID int64) (ReferralSettingsView, error) {
	if length < 4 || length > 12 {
		return ReferralSettingsView{}, httpx.E(http.StatusBadRequest, "invalid_length",
			"Referral codes must be between 4 and 12 digits.")
	}
	raw := []byte(fmt.Sprintf("%d", length))
	if err := s.store.UpsertSetting(ctx, settings.KeyReferralCodeLength, raw); err != nil {
		return ReferralSettingsView{}, fmt.Errorf("save referral length: %w", err)
	}
	s.settings.Put(settings.KeyReferralCodeLength, raw)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: actorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("set referral.code_length=%d", length),
	})
	return ReferralSettingsView{CodeLength: length}, nil
}
