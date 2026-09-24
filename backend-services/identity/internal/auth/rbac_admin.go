package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

var (
	slugRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{1,62}$`)
	// Crockford-ish alphabet: no 0/O/1/I/L to keep codes readable aloud.
	codeAlphabet = []byte("23456789ABCDEFGHJKMNPQRSTUVWXYZ")
)

// RoleView is the dashboard JSON for one role.
type RoleView struct {
	ID                    int16    `json:"id"`
	Slug                  string   `json:"slug"`
	Name                  string   `json:"name"`
	Scope                 int16    `json:"scope"`
	IsSystem              bool     `json:"is_system"`
	ParentRoleID          *int16   `json:"parent_role_id,omitempty"`
	Permissions           []string `json:"permissions"`
	ReferralTargetRoleIDs []int16  `json:"referral_target_role_ids"`
	ReferralTargetSlugs   []string `json:"referral_target_slugs"`
}

func (s *Service) roleView(r store.Role) RoleView {
	slugs := make([]string, 0, len(r.Perms))
	for _, id := range r.Perms {
		if slug := s.ref.PermissionSlug(id); slug != "" {
			slugs = append(slugs, slug)
		}
	}
	targets := make([]string, 0, len(r.ReferralTargets))
	for _, id := range r.ReferralTargets {
		if role, ok := s.ref.RoleByID(id); ok {
			targets = append(targets, role.Slug)
		}
	}
	return RoleView{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Scope: r.Scope, IsSystem: r.IsSystem,
		ParentRoleID: r.ParentRoleID, Permissions: slugs,
		ReferralTargetRoleIDs: append([]int16(nil), r.ReferralTargets...),
		ReferralTargetSlugs:   targets,
	}
}

func (s *Service) reloadRef(ctx context.Context) {
	if err := s.ref.Reload(ctx); err != nil {
		slog.Warn("refdata reload after rbac write failed", "err", err)
	}
}

// CreateRoleInput is the admin form for a new role.
type CreateRoleInput struct {
	Name                    string
	Slug                    string
	Scope                   int16
	ParentRoleID            *int16
	PermissionSlugs         []string
	ReferralTargetRoleSlugs []string
	ActorID                 int64
}

// CreateRole adds a role, assigns permissions and referral targets, reloads cache.
func (s *Service) CreateRole(ctx context.Context, in CreateRoleInput) (RoleView, error) {
	name := strings.TrimSpace(in.Name)
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if name == "" {
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_name", "Give the role a title.")
	}
	if !slugRe.MatchString(slug) {
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_slug",
			"Slug must start with a letter and use only lowercase letters, numbers, dots, dashes or underscores.")
	}
	if _, exists := s.ref.RoleBySlug(slug); exists {
		return RoleView{}, httpx.E(http.StatusConflict, "slug_taken", "That role slug is already in use.")
	}
	if in.ParentRoleID != nil {
		if _, ok := s.ref.RoleByID(*in.ParentRoleID); !ok {
			return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_parent", "The upline role does not exist.")
		}
	}
	permIDs, err := s.resolvePermIDs(in.PermissionSlugs)
	if err != nil {
		return RoleView{}, err
	}
	targetIDs, err := s.resolveRoleIDs(in.ReferralTargetRoleSlugs)
	if err != nil {
		return RoleView{}, err
	}
	role, err := s.store.CreateRole(ctx, store.CreateRoleInput{
		Name: name, Slug: slug, Scope: in.Scope, ParentRoleID: in.ParentRoleID,
		PermissionIDs: permIDs, ReferralTargetIDs: targetIDs,
	})
	if err != nil {
		return RoleView{}, fmt.Errorf("create role: %w", err)
	}
	s.reloadRef(ctx)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.ActorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("created role %s", slug),
	})
	if refreshed, ok := s.ref.RoleByID(role.ID); ok {
		return s.roleView(refreshed), nil
	}
	return s.roleView(role), nil
}

// UpdateRoleInput patches an existing role.
type UpdateRoleInput struct {
	RoleID                  int16
	Name                    string
	ParentRoleID            *int16
	ClearParent             bool
	PermissionSlugs         []string
	SetPermissions          bool
	ReferralTargetRoleSlugs []string
	SetReferralTargets      bool
	ActorID                 int64
}

// UpdateRole changes title, upline, permissions, and who can use its codes.
func (s *Service) UpdateRole(ctx context.Context, in UpdateRoleInput) (RoleView, error) {
	role, ok := s.ref.RoleByID(in.RoleID)
	if !ok {
		return RoleView{}, httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
	}
	name := strings.TrimSpace(in.Name)
	var permIDs, targetIDs []int16
	var err error
	if in.SetPermissions {
		permIDs, err = s.resolvePermIDs(in.PermissionSlugs)
		if err != nil {
			return RoleView{}, err
		}
	}
	if in.SetReferralTargets {
		targetIDs, err = s.resolveRoleIDs(in.ReferralTargetRoleSlugs)
		if err != nil {
			return RoleView{}, err
		}
	}
	if in.ParentRoleID != nil {
		if *in.ParentRoleID == in.RoleID {
			return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_parent", "A role cannot report to itself.")
		}
		if _, ok := s.ref.RoleByID(*in.ParentRoleID); !ok {
			return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_parent", "The upline role does not exist.")
		}
	}
	if err := s.store.UpdateRole(ctx, store.UpdateRoleInput{
		ID: in.RoleID, Name: name, ParentRoleID: in.ParentRoleID, ClearParent: in.ClearParent,
		PermissionIDs: permIDs, SetPermissions: in.SetPermissions,
		ReferralTargetIDs: targetIDs, SetReferralTargets: in.SetReferralTargets,
	}); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return RoleView{}, httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
		}
		return RoleView{}, fmt.Errorf("update role: %w", err)
	}
	s.reloadRef(ctx)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.ActorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("updated role %s", role.Slug),
	})
	if refreshed, ok := s.ref.RoleByID(in.RoleID); ok {
		return s.roleView(refreshed), nil
	}
	return RoleView{}, httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
}

// DeleteRole removes a custom (non-system) role.
func (s *Service) DeleteRole(ctx context.Context, roleID int16, actorID int64) error {
	role, ok := s.ref.RoleByID(roleID)
	if !ok {
		return httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
	}
	if role.IsSystem {
		return httpx.E(http.StatusForbidden, "system_role", "System roles cannot be deleted.")
	}
	if err := s.store.DeleteRole(ctx, roleID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
		}
		return fmt.Errorf("delete role: %w", err)
	}
	s.reloadRef(ctx)
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: actorID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("deleted role %s", role.Slug),
	})
	return nil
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
	if length < 3 || length > 12 {
		return ReferralSettingsView{}, httpx.E(http.StatusBadRequest, "invalid_length",
			"Referral code length must be between 3 and 12.")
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

// EnsureReferralCode creates a code for (user, role) if missing.
func (s *Service) EnsureReferralCode(ctx context.Context, userID int64, roleID int16) (store.ReferralCode, error) {
	existing, err := s.store.GetReferralCode(ctx, userID, roleID)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return store.ReferralCode{}, err
	}
	length := s.settings.ReferralCodeLength()
	var code string
	for attempt := 0; attempt < 12; attempt++ {
		code, err = randomCode(length)
		if err != nil {
			return store.ReferralCode{}, err
		}
		exists, err := s.store.ReferralCodeExists(ctx, code)
		if err != nil {
			return store.ReferralCode{}, err
		}
		if !exists {
			break
		}
		code = ""
	}
	if code == "" {
		return store.ReferralCode{}, fmt.Errorf("could not allocate unique referral code")
	}
	return s.store.UpsertReferralCode(ctx, s.ids.Next(), userID, roleID, code)
}

// MyReferralCodes lists codes for the signed-in user (ensuring one per role held).
func (s *Service) MyReferralCodes(ctx context.Context, userID int64) ([]store.ReferralCode, error) {
	grants, err := s.store.UserGrants(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, g := range grants {
		role, ok := s.ref.RoleByID(g.RoleID)
		if !ok || len(role.ReferralTargets) == 0 {
			continue
		}
		if _, err := s.EnsureReferralCode(ctx, userID, g.RoleID); err != nil {
			return nil, err
		}
	}
	return s.store.ListReferralCodesForUser(ctx, userID)
}

// ListDownline returns people who joined under this account.
func (s *Service) ListDownline(ctx context.Context, uplineID int64, afterAt *time.Time, afterID int64, limit int) ([]store.DownlineMember, error) {
	return s.store.ListDownline(ctx, uplineID, afterAt, afterID, limit)
}

// ListRoleMembers returns holders of a role for the role panel.
func (s *Service) ListRoleMembers(ctx context.Context, roleID int16, limit int) ([]store.RoleMember, error) {
	if _, ok := s.ref.RoleByID(roleID); !ok {
		return nil, httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
	}
	return s.store.ListRoleMembers(ctx, roleID, limit)
}

// SearchRoleMembers lists / filters holders of a role (for upline pickers).
func (s *Service) SearchRoleMembers(ctx context.Context, roleID int16, q string, limit int) ([]store.RoleMember, error) {
	if _, ok := s.ref.RoleByID(roleID); !ok {
		return nil, httpx.E(http.StatusNotFound, "unknown_role", "That role does not exist.")
	}
	return s.store.SearchRoleMembers(ctx, roleID, q, limit)
}

// RoleApplicationInput assigns a role and optionally places the user under an upline.
type RoleApplicationInput struct {
	UserID      int64
	RoleSlug    string
	UplineID    int64 // required when the role has a parent_role_id
	ActorID     int64
}

// ApplyRoleApplication grants the role and links the referral upline when required.
func (s *Service) ApplyRoleApplication(ctx context.Context, in RoleApplicationInput) error {
	role, ok := s.ref.RoleBySlug(strings.TrimSpace(in.RoleSlug))
	if !ok {
		return httpx.E(http.StatusBadRequest, "unknown_role", "That role does not exist.")
	}
	if _, err := s.store.GetUserByID(ctx, in.UserID); errors.Is(err, store.ErrNotFound) {
		return httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
	} else if err != nil {
		return fmt.Errorf("user lookup: %w", err)
	}

	var uplineCode string
	if role.ParentRoleID != nil {
		parent, ok := s.ref.RoleByID(*role.ParentRoleID)
		if !ok {
			return httpx.E(http.StatusBadRequest, "invalid_parent", "This role’s upline role is missing.")
		}
		if in.UplineID < 1 {
			return httpx.E(http.StatusUnprocessableEntity, "upline_required",
				fmt.Sprintf("Select who this %s works under (%s).", role.Name, parent.Name))
		}
		if in.UplineID == in.UserID {
			return httpx.E(http.StatusBadRequest, "invalid_upline", "A person cannot report to themselves.")
		}
		holds, err := s.store.UserHoldsRole(ctx, in.UplineID, parent.ID)
		if err != nil {
			return fmt.Errorf("upline role check: %w", err)
		}
		if !holds {
			return httpx.E(http.StatusUnprocessableEntity, "upline_wrong_role",
				fmt.Sprintf("That upline must already hold the %s role.", parent.Name))
		}
		code, err := s.EnsureReferralCode(ctx, in.UplineID, parent.ID)
		if err != nil {
			return fmt.Errorf("upline referral code: %w", err)
		}
		uplineCode = code.Code
	}

	if err := s.AssignRole(ctx, RoleGrantInput{
		UserID: in.UserID, RoleSlug: role.Slug, ActorID: in.ActorID,
	}); err != nil {
		return err
	}

	if role.ParentRoleID != nil && in.UplineID > 0 {
		if err := s.store.UpsertReferral(ctx, in.UserID, in.UplineID, role.ID, uplineCode); err != nil {
			return fmt.Errorf("link upline: %w", err)
		}
	}
	return nil
}

// ShiftDownlinePreview is shown before confirming a bulk downline move.
type ShiftDownlinePreview struct {
	From          store.UserBrief      `json:"from"`
	To            store.UserBrief      `json:"to"`
	FromRoleSlug  string               `json:"from_role_slug"`
	FromRoleName  string               `json:"from_role_name"`
	ToRoleSlug    string               `json:"to_role_slug"`
	ToRoleName    string               `json:"to_role_name"`
	Mode          string               `json:"mode"` // same_role | other_role
	DownlineCount int                  `json:"downline_count"`
	Downlines     []store.DownlineMember `json:"downlines"`
}

// ShiftDownlineInput moves every direct downline from one upline to another.
type ShiftDownlineInput struct {
	FromUserID int64
	ToUserID   int64
	ToRoleSlug string // role the destination holds / issues codes for
	Mode       string // same_role | other_role
	ActorID    int64
}

// PreviewShiftDownlines loads from/to + downline list for the confirmation UI.
func (s *Service) PreviewShiftDownlines(ctx context.Context, in ShiftDownlineInput) (ShiftDownlinePreview, error) {
	prev, err := s.buildShiftPreview(ctx, in)
	return prev, err
}

// ShiftDownlines re-homes all direct downlines under to_user with a fresh referral code.
func (s *Service) ShiftDownlines(ctx context.Context, in ShiftDownlineInput) (ShiftDownlinePreview, error) {
	prev, err := s.buildShiftPreview(ctx, in)
	if err != nil {
		return ShiftDownlinePreview{}, err
	}
	toRole, ok := s.ref.RoleBySlug(in.ToRoleSlug)
	if !ok {
		return ShiftDownlinePreview{}, httpx.E(http.StatusBadRequest, "unknown_role", "Destination role does not exist.")
	}
	code, err := s.EnsureReferralCode(ctx, in.ToUserID, toRole.ID)
	if err != nil {
		return ShiftDownlinePreview{}, fmt.Errorf("destination referral code: %w", err)
	}
	n, err := s.store.TransferAllDownlines(ctx, in.FromUserID, in.ToUserID, code.Code)
	if err != nil {
		return ShiftDownlinePreview{}, fmt.Errorf("transfer downlines: %w", err)
	}
	s.attempts.Log(store.Attempt{
		Kind: store.KindRoleChange, UserID: in.FromUserID, Outcome: store.OutcomeOK,
		Message: fmt.Sprintf("shifted %d downlines to %d (role %s) by %d", n, in.ToUserID, toRole.Slug, in.ActorID),
	})
	prev.DownlineCount = int(n)
	// Refresh list under the new upline is empty for "from"; keep preview of what moved.
	return prev, nil
}

func (s *Service) buildShiftPreview(ctx context.Context, in ShiftDownlineInput) (ShiftDownlinePreview, error) {
	if in.FromUserID < 1 || in.ToUserID < 1 {
		return ShiftDownlinePreview{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick both the current and destination accounts.")
	}
	if in.FromUserID == in.ToUserID {
		return ShiftDownlinePreview{}, httpx.E(http.StatusBadRequest, "invalid_destination", "Destination must be a different account.")
	}
	mode := strings.TrimSpace(in.Mode)
	if mode != "same_role" && mode != "other_role" {
		mode = "same_role"
	}
	toRole, ok := s.ref.RoleBySlug(strings.TrimSpace(in.ToRoleSlug))
	if !ok {
		return ShiftDownlinePreview{}, httpx.E(http.StatusBadRequest, "unknown_role", "Destination role does not exist.")
	}
	holds, err := s.store.UserHoldsRole(ctx, in.ToUserID, toRole.ID)
	if err != nil {
		return ShiftDownlinePreview{}, err
	}
	if !holds {
		return ShiftDownlinePreview{}, httpx.E(http.StatusUnprocessableEntity, "destination_wrong_role",
			fmt.Sprintf("Destination must hold the %s role.", toRole.Name))
	}

	from, err := s.store.GetUserBrief(ctx, in.FromUserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ShiftDownlinePreview{}, httpx.E(http.StatusNotFound, "user_not_found", "Current account not found.")
		}
		return ShiftDownlinePreview{}, err
	}
	to, err := s.store.GetUserBrief(ctx, in.ToUserID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ShiftDownlinePreview{}, httpx.E(http.StatusNotFound, "user_not_found", "Destination account not found.")
		}
		return ShiftDownlinePreview{}, err
	}

	codes, err := s.store.ListReferralCodesForUser(ctx, in.FromUserID)
	if err != nil {
		return ShiftDownlinePreview{}, err
	}
	fromRoleSlug, fromRoleName := "", ""
	if len(codes) > 0 {
		if r, ok := s.ref.RoleByID(codes[0].RoleID); ok {
			fromRoleSlug, fromRoleName = r.Slug, r.Name
		}
	}
	if fromRoleSlug == "" {
		// Fall back: any role they hold that can refer.
		grants, gerr := s.store.UserGrants(ctx, in.FromUserID)
		if gerr == nil {
			for _, g := range grants {
				if r, ok := s.ref.RoleByID(g.RoleID); ok && len(r.ReferralTargets) > 0 {
					fromRoleSlug, fromRoleName = r.Slug, r.Name
					break
				}
			}
		}
	}
	if mode == "same_role" && fromRoleSlug != "" && fromRoleSlug != toRole.Slug {
		return ShiftDownlinePreview{}, httpx.E(http.StatusUnprocessableEntity, "role_mismatch",
			"Continue with current role requires a destination with the same role.")
	}

	downlines, err := s.store.ListDownline(ctx, in.FromUserID, nil, 0, 200)
	if err != nil {
		return ShiftDownlinePreview{}, err
	}
	count, err := s.store.CountDownline(ctx, in.FromUserID)
	if err != nil {
		return ShiftDownlinePreview{}, err
	}
	if count == 0 {
		return ShiftDownlinePreview{}, httpx.E(http.StatusUnprocessableEntity, "no_downline",
			"This account has no downline to shift.")
	}

	return ShiftDownlinePreview{
		From: from, To: to,
		FromRoleSlug: fromRoleSlug, FromRoleName: fromRoleName,
		ToRoleSlug: toRole.Slug, ToRoleName: toRole.Name,
		Mode: mode, DownlineCount: count, Downlines: downlines,
	}, nil
}

// ShiftSourceView is loaded when opening the Shift flow for one account.
type ShiftSourceView struct {
	User          store.UserBrief        `json:"user"`
	RoleSlug      string                 `json:"role_slug"`
	RoleName      string                 `json:"role_name"`
	RoleID        int16                  `json:"role_id"`
	DownlineCount int                    `json:"downline_count"`
	Downlines     []store.DownlineMember `json:"downlines"`
}

// ShiftSource loads the account + downlines for the Shift UI.
func (s *Service) ShiftSource(ctx context.Context, userID int64) (ShiftSourceView, error) {
	u, err := s.store.GetUserBrief(ctx, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ShiftSourceView{}, httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
		}
		return ShiftSourceView{}, err
	}
	codes, err := s.store.ListReferralCodesForUser(ctx, userID)
	if err != nil {
		return ShiftSourceView{}, err
	}
	view := ShiftSourceView{User: u}
	if len(codes) > 0 {
		if r, ok := s.ref.RoleByID(codes[0].RoleID); ok {
			view.RoleSlug, view.RoleName, view.RoleID = r.Slug, r.Name, r.ID
		}
	}
	if view.RoleSlug == "" {
		grants, gerr := s.store.UserGrants(ctx, userID)
		if gerr == nil {
			for _, g := range grants {
				if r, ok := s.ref.RoleByID(g.RoleID); ok && len(r.ReferralTargets) > 0 {
					view.RoleSlug, view.RoleName, view.RoleID = r.Slug, r.Name, r.ID
					break
				}
			}
		}
	}
	view.Downlines, err = s.store.ListDownline(ctx, userID, nil, 0, 200)
	if err != nil {
		return ShiftSourceView{}, err
	}
	view.DownlineCount, err = s.store.CountDownline(ctx, userID)
	if err != nil {
		return ShiftSourceView{}, err
	}
	return view, nil
}

func (s *Service) resolvePermIDs(slugs []string) ([]int16, error) {
	ids := make([]int16, 0, len(slugs))
	seen := make(map[int16]struct{}, len(slugs))
	for _, raw := range slugs {
		slug := strings.TrimSpace(raw)
		if slug == "" {
			continue
		}
		p, ok := s.ref.PermissionBySlug(slug)
		if !ok {
			return nil, httpx.E(http.StatusBadRequest, "unknown_permission",
				fmt.Sprintf("Unknown permission: %s", slug))
		}
		if _, dup := seen[p.ID]; dup {
			continue
		}
		seen[p.ID] = struct{}{}
		ids = append(ids, p.ID)
	}
	return ids, nil
}

func (s *Service) resolveRoleIDs(slugs []string) ([]int16, error) {
	ids := make([]int16, 0, len(slugs))
	seen := make(map[int16]struct{}, len(slugs))
	for _, raw := range slugs {
		slug := strings.TrimSpace(raw)
		if slug == "" {
			continue
		}
		r, ok := s.ref.RoleBySlug(slug)
		if !ok {
			return nil, httpx.E(http.StatusBadRequest, "unknown_role",
				fmt.Sprintf("Unknown role: %s", slug))
		}
		if _, dup := seen[r.ID]; dup {
			continue
		}
		seen[r.ID] = struct{}{}
		ids = append(ids, r.ID)
	}
	return ids, nil
}

func randomCode(n int) (string, error) {
	if n < 1 {
		n = 5
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i := range buf {
		out[i] = codeAlphabet[int(buf[i])%len(codeAlphabet)]
	}
	return string(out), nil
}
