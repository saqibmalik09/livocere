package roles

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{1,62}$`)

// PermissionView is one permission on a role with its reach.
type PermissionView struct {
	ID       int16  `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Reach    int16  `json:"reach"`
}

// RoleView is the full definition the dashboard edits.
type RoleView struct {
	store.Role
	Permissions  []PermissionView `json:"permissions"`
	ChildRoleIDs []int16          `json:"child_role_ids"`
	ChildRoles   []RoleBrief      `json:"child_roles"`
	ParentRole   *RoleBrief       `json:"parent_role,omitempty"`
	// UplineRoles are every role a member may report to (declared parent first).
	UplineRoleIDs []int16     `json:"upline_role_ids"`
	UplineRoles   []RoleBrief `json:"upline_roles"`
	Aliases       []string    `json:"aliases"`
	MemberCount  int64            `json:"member_count"`
	// PermissionSlugs keeps older dashboard code working.
	PermissionSlugs []string `json:"permission_slugs"`
}

func (s *Service) roleView(ctx context.Context, r store.Role, withCount bool) RoleView {
	v := RoleView{Role: r, ChildRoleIDs: append([]int16{}, r.ReferralTargets...), Aliases: append([]string{}, r.Aliases...)}
	v.Permissions = make([]PermissionView, 0, len(r.Perms))
	v.PermissionSlugs = make([]string, 0, len(r.Perms))
	for _, id := range r.Perms {
		slug := s.ref.PermissionSlug(id)
		if slug == "" {
			continue
		}
		p, _ := s.ref.PermissionBySlug(slug)
		reach := r.PermReach[id]
		if reach == 0 {
			reach = store.ReachPlatform
		}
		v.Permissions = append(v.Permissions, PermissionView{ID: id, Slug: slug, Name: p.Name, Category: p.Category, Reach: reach})
		v.PermissionSlugs = append(v.PermissionSlugs, slug)
	}
	v.ChildRoles = make([]RoleBrief, 0, len(r.ReferralTargets))
	for _, id := range r.ReferralTargets {
		v.ChildRoles = append(v.ChildRoles, s.roleBrief(id))
	}
	if r.ParentRoleID != nil {
		b := s.roleBrief(*r.ParentRoleID)
		v.ParentRole = &b
	}
	v.UplineRoleIDs = append([]int16{}, r.UplineRoleIDs...)
	v.UplineRoles = make([]RoleBrief, 0, len(r.UplineRoleIDs))
	for _, id := range r.UplineRoleIDs {
		v.UplineRoles = append(v.UplineRoles, s.roleBrief(id))
	}
	if v.Aliases == nil {
		v.Aliases = []string{}
	}
	if v.Form == nil {
		v.Form = store.FormFields{}
	}
	if withCount {
		if n, err := s.st.CountRoleMemberships(ctx, r.ID); err == nil {
			v.MemberCount = n
		}
	}
	return v
}

// ListRoles returns the catalog. Retired roles are included only on request.
func (s *Service) ListRoles(ctx context.Context, a Actor, includeRetired bool) ([]RoleView, error) {
	if !a.Grants.HasAny("roles.view") && !a.Grants.Platform("admin.manage_roles") && !a.Grants.Platform("admin.view_dashboard") {
		return nil, errForbidden
	}
	all := s.ref.Roles()
	out := make([]RoleView, 0, len(all))
	for _, r := range all {
		if r.Status == store.RoleRetired && !includeRetired {
			continue
		}
		out = append(out, s.roleView(ctx, r, true))
	}
	return out, nil
}

// GetRole resolves a role by id / code / uid / slug (aliases included).
func (s *Service) GetRole(ctx context.Context, a Actor, ref string) (RoleView, error) {
	if !a.Grants.HasAny("roles.view") && !a.Grants.Platform("admin.manage_roles") && !a.Grants.Platform("admin.view_dashboard") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	return s.roleView(ctx, r, true), nil
}

// PermReachInput is one (permission, reach) the dashboard sends.
type PermReachInput struct {
	Slug  string `json:"slug"`
	Reach int16  `json:"reach"`
}

// CreateRoleInput is the dashboard form for a new definition.
type CreateRoleInput struct {
	Title              string           `json:"title"`
	Slug               string           `json:"slug"`
	Description        string           `json:"description"`
	Scope              int16            `json:"scope"`
	ParentRoleRef      string           `json:"parent_role"`  // legacy single upline
	UplineRoleRefs     []string         `json:"upline_roles"` // every role a member may report to
	AllowSameRoleChild bool             `json:"allow_same_role_child"`
	Policy             *store.RolePolicy `json:"policy"`
	Permissions        []PermReachInput `json:"permissions"`
	ChildRoleRefs      []string         `json:"child_roles"`
	Activate           bool             `json:"activate"` // false = Draft
}

// CreateRole adds a role definition (Draft unless Activate) and version 1.
func (s *Service) CreateRole(ctx context.Context, a Actor, in CreateRoleInput) (RoleView, error) {
	if !a.Grants.Platform("roles.create") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	title := strings.TrimSpace(in.Title)
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if title == "" || len(title) > 80 {
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_title", "Give the role a title (max 80 characters).")
	}
	if !slugRe.MatchString(slug) {
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_slug",
			"Slug must start with a letter and use only lowercase letters, numbers, dots, dashes or underscores.")
	}
	if _, exists := s.ref.RoleBySlug(slug); exists {
		return RoleView{}, httpx.E(http.StatusConflict, "slug_taken", "That role slug (or a past alias of another role) is already in use.")
	}
	uplines, err := s.resolveRoleRefs(in.UplineRoleRefs)
	if err != nil {
		return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_parent", "One of the upline roles does not exist.")
	}
	var parentID *int16
	if strings.TrimSpace(in.ParentRoleRef) != "" {
		p, err := s.roleByRef(in.ParentRoleRef)
		if err != nil {
			return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_parent", "The upline role does not exist.")
		}
		parentID = &p.ID
		uplines = appendUnique(uplines, p.ID)
	} else if len(uplines) > 0 {
		parentID = &uplines[0]
	}
	perms, err := s.resolvePerms(in.Permissions)
	if err != nil {
		return RoleView{}, err
	}
	children, err := s.resolveRoleRefs(in.ChildRoleRefs)
	if err != nil {
		return RoleView{}, err
	}
	policy := defaultPolicy(parentID != nil)
	if in.Policy != nil {
		policy = *in.Policy
		if err := validatePolicy(&policy); err != nil {
			return RoleView{}, err
		}
	}
	status := store.RoleDraft
	if in.Activate {
		status = store.RoleActive
	}
	id, err := s.st.CreateRole(ctx, store.CreateRoleInput{
		Title: title, Slug: slug, Description: strings.TrimSpace(in.Description), Scope: in.Scope, Status: status,
		ParentRoleID: parentID, AllowSameRoleChild: in.AllowSameRoleChild, Policy: policy,
		Permissions: perms, ChildRoleIDs: children, ActorID: a.UserID,
	})
	if err != nil {
		if c, ok := store.UniqueViolation(err); ok && (c == "roles_slug_key" || c == "role_aliases_pkey") {
			return RoleView{}, httpx.E(http.StatusConflict, "slug_taken", "That role slug is already in use.")
		}
		return RoleView{}, wrap("create role", err)
	}
	if len(uplines) > 0 {
		// Reverse edges (upline → this role) so members may be placed under any of them.
		if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: id, UplineRoleIDs: uplines, SetUplines: true, ActorID: a.UserID}); err != nil {
			return RoleView{}, wrap("set uplines", err)
		}
	}
	s.reload(ctx)
	r, ok := s.ref.RoleByID(id)
	if !ok {
		return RoleView{}, errNoRole
	}
	_ = s.st.AppendAudit(ctx, store.AuditEvent{
		ID: s.ids(), ActorUserID: a.UserID, Action: "role.create", EntityType: store.AuditRole, EntityID: int64(id),
		After: mustJSON(s.roleView(ctx, r, false)),
	})
	s.grants.InvalidateAll()
	return s.roleView(ctx, r, true), nil
}

func appendUnique(ids []int16, id int16) []int16 {
	for _, x := range ids {
		if x == id {
			return ids
		}
	}
	return append(ids, id)
}

// UpdateRoleInput patches title / slug / description / hierarchy / policy.
type UpdateRoleInput struct {
	Title              *string           `json:"title"`
	Slug               *string           `json:"slug"`
	Description        *string           `json:"description"`
	ParentRoleRef      *string           `json:"parent_role"` // "" clears
	AllowSameRoleChild *bool             `json:"allow_same_role_child"`
	Policy             *store.RolePolicy `json:"policy"`
}

// UpdateRole edits a definition. Renaming the slug keeps the old one as an
// alias; the id, uid and code never change, so memberships are untouched.
func (s *Service) UpdateRole(ctx context.Context, a Actor, ref string, in UpdateRoleInput) (RoleView, error) {
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	canUpdate := a.Grants.Platform("roles.update") || a.Grants.Platform("admin.manage_roles")
	canHierarchy := a.Grants.Platform("roles.manage_hierarchy") || a.Grants.Platform("admin.manage_roles")
	canRecruit := a.Grants.Platform("roles.manage_recruitment") || a.Grants.Platform("admin.manage_roles")
	if !canUpdate && !canHierarchy && !canRecruit {
		return RoleView{}, errForbidden
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role cannot be edited.")
	}
	patch := store.UpdateRoleInput{ID: r.ID, ActorID: a.UserID}
	before := s.roleView(ctx, r, false)
	if in.Title != nil || in.Slug != nil || in.Description != nil {
		if !canUpdate {
			return RoleView{}, errForbidden
		}
	}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || len(t) > 80 {
			return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_title", "Give the role a title (max 80 characters).")
		}
		patch.Title = &t
	}
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		patch.Description = &d
	}
	if in.Slug != nil {
		slug := strings.ToLower(strings.TrimSpace(*in.Slug))
		if !slugRe.MatchString(slug) {
			return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_slug",
				"Slug must start with a letter and use only lowercase letters, numbers, dots, dashes or underscores.")
		}
		if other, exists := s.ref.RoleBySlug(slug); exists && other.ID != r.ID {
			return RoleView{}, httpx.E(http.StatusConflict, "slug_taken", "That slug belongs to another role (or one of its past aliases).")
		}
		if slug != r.Slug {
			patch.Slug = &slug
		}
	}
	if in.ParentRoleRef != nil || in.AllowSameRoleChild != nil {
		if !canHierarchy {
			return RoleView{}, errForbidden
		}
	}
	if in.ParentRoleRef != nil {
		if strings.TrimSpace(*in.ParentRoleRef) == "" {
			patch.ClearParent = true
		} else {
			p, err := s.roleByRef(*in.ParentRoleRef)
			if err != nil {
				return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_parent", "The upline role does not exist.")
			}
			if p.ID == r.ID {
				return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_parent", "A role cannot report to itself.")
			}
			patch.ParentRoleID = &p.ID
		}
	}
	patch.AllowSameRoleChild = in.AllowSameRoleChild
	if in.Policy != nil {
		if !canRecruit {
			return RoleView{}, errForbidden
		}
		pol := *in.Policy
		if err := validatePolicy(&pol); err != nil {
			return RoleView{}, err
		}
		patch.Policy = &pol
	}
	if err := s.st.UpdateRole(ctx, patch); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return RoleView{}, errNoRole
		}
		if c, ok := store.UniqueViolation(err); ok && (c == "roles_slug_key" || c == "role_aliases_pkey") {
			return RoleView{}, httpx.E(http.StatusConflict, "slug_taken", "That slug is already in use.")
		}
		return RoleView{}, wrap("update role", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.update", before)
}

// SetFeaturePermission adds or removes ONE permission on a role, leaving the
// rest of its set untouched. This is what the Feature access screen writes
// when an administrator ticks "Chat" or "See Live" for a role: a narrow switch
// that can be delegated through access.manage_features without handing over
// the whole role editor.
//
// The escalation rule still holds — nobody grants what they do not hold
// platform-wide themselves.
func (s *Service) SetFeaturePermission(ctx context.Context, a Actor, ref, slug string, allow bool) (RoleView, error) {
	manageFeatures := a.Grants.Platform("access.manage_features")
	if !manageFeatures &&
		!a.Grants.Platform("roles.manage_permissions") &&
		!a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	perm, ok := s.ref.PermissionBySlug(strings.TrimSpace(slug))
	if !ok {
		return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_permission", "Unknown permission: "+slug)
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role cannot be edited.")
	}
	// The escalation rule stops an actor granting a permission they do not hold
	// themselves — but access.manage_features IS the authority over these four
	// switches, so its holder may flip any of them back on for any role even
	// after removing it from their own role. Without this, turning a feature off
	// for Administrator would lock the admin out of ever turning it on again.
	if allow && !manageFeatures && !a.Grants.Can(perm.ID, store.ScopeGlobal, 0) {
		return RoleView{}, httpx.E(http.StatusForbidden, "escalation",
			"You cannot grant "+perm.Slug+" because you do not hold it platform-wide yourself.")
	}

	// Rebuild the role's set with this one permission added or dropped, keeping
	// every other permission's reach exactly as it was.
	next := make([]store.PermReach, 0, len(r.Perms)+1)
	present := false
	for _, id := range r.Perms {
		if id == perm.ID {
			present = true
			if !allow {
				continue
			}
		}
		reach := r.PermReach[id]
		if reach < store.ReachSelf || reach > store.ReachPlatform {
			reach = store.ReachPlatform
		}
		next = append(next, store.PermReach{PermissionID: id, Reach: reach})
	}
	if allow && !present {
		next = append(next, store.PermReach{PermissionID: perm.ID, Reach: store.ReachPlatform})
	}
	if allow == present {
		// Already in the wanted state: report it without a version bump.
		return s.roleView(ctx, r, true), nil
	}

	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{
		ID: r.ID, Permissions: next, SetPermissions: true, ActorID: a.UserID,
	}); err != nil {
		return RoleView{}, wrap("set feature permission", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.permissions", before)
}

// SetRolePermissions replaces the permission set with reach per permission.
func (s *Service) SetRolePermissions(ctx context.Context, a Actor, ref string, perms []PermReachInput) (RoleView, error) {
	if !a.Grants.Platform("roles.manage_permissions") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role cannot be edited.")
	}
	resolved, err := s.resolvePerms(perms)
	if err != nil {
		return RoleView{}, err
	}
	// Nobody may hand out more than they hold: every permission being granted
	// must be held by the actor at platform reach (Administrator holds all).
	for _, p := range resolved {
		if !a.Grants.Can(p.PermissionID, store.ScopeGlobal, 0) {
			slug := s.ref.PermissionSlug(p.PermissionID)
			return RoleView{}, httpx.E(http.StatusForbidden, "escalation",
				"You cannot grant "+slug+" because you do not hold it platform-wide yourself.")
		}
	}
	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, Permissions: resolved, SetPermissions: true, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("set permissions", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.permissions", before)
}

// SetRoleChildren replaces the set of roles that may sit directly under this one.
func (s *Service) SetRoleChildren(ctx context.Context, a Actor, ref string, childRefs []string) (RoleView, error) {
	if !a.Grants.Platform("roles.manage_hierarchy") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	children, err := s.resolveRoleRefs(childRefs)
	if err != nil {
		return RoleView{}, err
	}
	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, ChildRoleIDs: children, SetChildren: true, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("set children", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.children", before)
}

// SetRoleUplines replaces the set of roles a member of this one may report
// to ("Reports to" on the dashboard). Several uplines are allowed, so the
// same role can be recruited by, say, both a Country Head and an Admin.
func (s *Service) SetRoleUplines(ctx context.Context, a Actor, ref string, uplineRefs []string) (RoleView, error) {
	if !a.Grants.Platform("roles.manage_hierarchy") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role cannot be edited.")
	}
	uplines, err := s.resolveRoleRefs(uplineRefs)
	if err != nil {
		return RoleView{}, err
	}
	for _, id := range uplines {
		if id == r.ID {
			return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_parent",
				"A role cannot report to itself. Use “members may recruit the same role” for multi-level structures.")
		}
	}
	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, UplineRoleIDs: uplines, SetUplines: true, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("set uplines", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.uplines", before)
}

// SetRoleForm replaces the application form candidates fill in for this
// role. Needs roles.manage_recruitment (or the legacy admin.manage_roles).
func (s *Service) SetRoleForm(ctx context.Context, a Actor, ref string, fields store.FormFields) (RoleView, error) {
	if !a.Grants.Platform("roles.manage_recruitment") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role cannot be edited.")
	}
	clean, err := fields.Normalize()
	if err != nil {
		var fe store.ErrInvalidForm
		if errors.As(err, &fe) {
			return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_form", fe.Msg)
		}
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_form", "The form definition is not valid.")
	}
	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, Form: &clean, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("set form", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.form", before)
}

// ApplicationForm is what a candidate's app renders before applying.
type ApplicationForm struct {
	Role   RoleBrief        `json:"role"`
	Fields store.FormFields `json:"fields"`
	// FaceRequired tells the app to run face verification before submitting.
	// The server enforces it on submit regardless of what the app does.
	FaceRequired bool `json:"face_required"`
}

// ApplicationFormFor returns the form of an active role for any signed-in
// user: the app shows it, the server re-validates every answer on submit.
func (s *Service) ApplicationFormFor(ref string) (ApplicationForm, error) {
	r, err := s.roleByRef(ref)
	if err != nil {
		return ApplicationForm{}, err
	}
	if r.Status != store.RoleActive {
		return ApplicationForm{}, httpx.E(http.StatusConflict, "role_inactive", "That role is not accepting members.")
	}
	fields := r.Form
	if fields == nil {
		fields = store.FormFields{}
	}
	return ApplicationForm{
		Role:         s.roleBrief(r.ID),
		Fields:       fields,
		FaceRequired: r.Policy.Face.Required && s.settings.Bool(settings.KeyFaceEnabled, false),
	}, nil
}

// SetRoleStatus moves a definition through Draft → Active ⇄ Suspended → Retired.
// Suspending a role makes every membership of it inert (authz skips inactive
// roles) without touching the membership rows; reactivating restores them.
func (s *Service) SetRoleStatus(ctx context.Context, a Actor, ref string, status int16) (RoleView, error) {
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	switch status {
	case store.RoleActive, store.RoleSuspended:
		if !a.Grants.Platform("roles.suspend") && !a.Grants.Platform("admin.manage_roles") {
			return RoleView{}, errForbidden
		}
	case store.RoleRetired:
		if !a.Grants.Platform("roles.retire") && !a.Grants.Platform("admin.manage_roles") {
			return RoleView{}, errForbidden
		}
		if store.IsImmutableRole(r.ID) {
			if r.ID == store.DefaultRoleID {
				return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The User role cannot be retired — every account holds it by default.")
			}
			return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The administrator role cannot be retired.")
		}
		n, err := s.st.CountRoleMemberships(ctx, r.ID)
		if err != nil {
			return RoleView{}, wrap("count members", err)
		}
		if n > 0 {
			return RoleView{}, httpx.E(http.StatusConflict, "role_in_use",
				"Revoke or move its members first; a role with live memberships cannot be retired.")
		}
	default:
		return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_status", "Status must be active, suspended or retired.")
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "A retired role stays retired; create a new one instead.")
	}
	if store.IsImmutableRole(r.ID) && status != store.RoleActive {
		if r.ID == store.DefaultRoleID {
			return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The User role cannot be suspended — every account holds it by default.")
		}
		return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The administrator role cannot be suspended.")
	}
	before := s.roleView(ctx, r, false)
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, Status: &status, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("set status", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.status", before)
}

// RetireRoleInput says what happens to a role's live members when it goes.
type RetireRoleInput struct {
	// Members is required when the role has live memberships:
	// "transfer" moves every member to TargetRole in place; "revoke" ends them.
	Members    string `json:"members"`
	TargetRole string `json:"target_role"`
	Reason     string `json:"reason"`
}

// RetireRole retires a role, first dealing with its live members: move them
// all to another role (tree untouched) or revoke them all. One audited
// operation, so the dashboard's "delete role" is never a half-done state.
func (s *Service) RetireRole(ctx context.Context, a Actor, ref string, in RetireRoleInput) (RoleView, error) {
	if !a.Grants.Platform("roles.retire") && !a.Grants.Platform("admin.manage_roles") {
		return RoleView{}, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return RoleView{}, err
	}
	if store.IsImmutableRole(r.ID) {
		if r.ID == store.DefaultRoleID {
			return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The User role cannot be retired — every account holds it by default.")
		}
		return RoleView{}, httpx.E(http.StatusForbidden, "system_role", "The administrator role cannot be retired.")
	}
	if r.Status == store.RoleRetired {
		return RoleView{}, httpx.E(http.StatusConflict, "role_retired", "This role is already retired.")
	}
	count, err := s.st.CountRoleMemberships(ctx, r.ID)
	if err != nil {
		return RoleView{}, wrap("count members", err)
	}
	before := s.roleView(ctx, r, false)
	var movedTo store.Role
	if count > 0 {
		// Who to tell, read before the memberships change under them.
		holders, _ := s.st.RoleMemberUserIDs(ctx, r.ID, 500)
		switch in.Members {
		case "transfer":
			movedTo, err = s.roleByRef(in.TargetRole)
			if err != nil {
				return RoleView{}, httpx.E(http.StatusBadRequest, "unknown_target", "Pick the role members move to.")
			}
			if movedTo.ID == r.ID || movedTo.Status != store.RoleActive {
				return RoleView{}, httpx.E(http.StatusBadRequest, "invalid_target", "Members must move to a different, active role.")
			}
			n, err := s.st.TransferRoleMemberships(ctx, r.ID, movedTo.ID)
			if err != nil {
				return RoleView{}, wrap("move members", err)
			}
			_ = s.st.AppendAudit(ctx, store.AuditEvent{
				ID: s.ids(), ActorUserID: a.UserID, Action: "role.members_transfer", EntityType: store.AuditRole,
				EntityID: int64(r.ID), After: mustJSON(map[string]any{"to_role": movedTo.Slug, "moved": n}),
			})
			for _, uid := range holders {
				s.notify(ctx, uid, NoticeRoleChange, "Your role changed",
					"The "+r.Title+" role was retired. You are now a "+movedTo.Title+"; your team and upline are unchanged.", 0)
			}
		case "revoke":
			reason := strings.TrimSpace(in.Reason)
			if reason == "" {
				reason = "Role retired"
			}
			n, err := s.st.RevokeRoleMemberships(ctx, r.ID, reason)
			if err != nil {
				return RoleView{}, wrap("revoke members", err)
			}
			_ = s.st.AppendAudit(ctx, store.AuditEvent{
				ID: s.ids(), ActorUserID: a.UserID, Action: "role.members_revoke", EntityType: store.AuditRole,
				EntityID: int64(r.ID), After: mustJSON(map[string]any{"revoked": n, "reason": reason}),
			})
			for _, uid := range holders {
				s.notify(ctx, uid, NoticeRoleChange, "Role removed",
					"Your "+r.Title+" membership has ended: the role was retired.", 0)
			}
		default:
			return RoleView{}, httpx.E(http.StatusConflict, "role_in_use",
				"This role has live members. Choose what happens to them: move to another role, or revoke all.").
				WithFields(map[string]any{"member_count": strconv.FormatInt(count, 10)})
		}
	}
	status := store.RoleRetired
	if err := s.st.UpdateRole(ctx, store.UpdateRoleInput{ID: r.ID, Status: &status, ActorID: a.UserID}); err != nil {
		return RoleView{}, wrap("retire", err)
	}
	return s.afterRoleWrite(ctx, a, r.ID, "role.retire", before)
}

// DeleteDraftRole removes a Draft that never had a member or request.
func (s *Service) DeleteDraftRole(ctx context.Context, a Actor, ref string) error {
	if !a.Grants.Platform("roles.retire") && !a.Grants.Platform("admin.manage_roles") {
		return errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return err
	}
	if r.IsSystem {
		return httpx.E(http.StatusForbidden, "system_role", "Built-in roles cannot be deleted.")
	}
	if err := s.st.DeleteDraftRole(ctx, r.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return httpx.E(http.StatusConflict, "not_draft", "Only an unused Draft role can be deleted. Retire it instead.")
		}
		return wrap("delete draft", err)
	}
	s.reload(ctx)
	_ = s.st.AppendAudit(ctx, store.AuditEvent{
		ID: s.ids(), ActorUserID: a.UserID, Action: "role.delete_draft", EntityType: store.AuditRole, EntityID: int64(r.ID),
		Before: mustJSON(r),
	})
	return nil
}

// RoleVersions returns the change history.
func (s *Service) RoleVersions(ctx context.Context, a Actor, ref string) ([]store.RoleVersion, error) {
	if !a.Grants.HasAny("roles.view") && !a.Grants.Platform("admin.manage_roles") {
		return nil, errForbidden
	}
	r, err := s.roleByRef(ref)
	if err != nil {
		return nil, err
	}
	return s.st.ListRoleVersions(ctx, r.ID, 50)
}

// PermissionCatalog is the whole catalog for the role editor.
func (s *Service) PermissionCatalog() []store.Permission { return s.ref.Permissions() }

// ─── helpers ─────────────────────────────────────────────────────────────────

func (s *Service) afterRoleWrite(ctx context.Context, a Actor, id int16, action string, before RoleView) (RoleView, error) {
	s.reload(ctx)
	r, ok := s.ref.RoleByID(id)
	if !ok {
		return RoleView{}, errNoRole
	}
	after := s.roleView(ctx, r, false)
	_ = s.st.AppendAudit(ctx, store.AuditEvent{
		ID: s.ids(), ActorUserID: a.UserID, Action: action, EntityType: store.AuditRole, EntityID: int64(id),
		Before: mustJSON(before), After: mustJSON(after),
	})
	// Every holder's reach may differ now.
	s.grants.InvalidateAll()
	return s.roleView(ctx, r, true), nil
}

func (s *Service) reload(ctx context.Context) {
	if err := s.ref.Reload(ctx); err != nil {
		slog.Warn("roles: refdata reload failed", "err", err)
	}
}

func (s *Service) resolvePerms(in []PermReachInput) ([]store.PermReach, error) {
	out := make([]store.PermReach, 0, len(in))
	seen := make(map[int16]struct{}, len(in))
	for _, p := range in {
		perm, ok := s.ref.PermissionBySlug(strings.TrimSpace(p.Slug))
		if !ok {
			return nil, httpx.E(http.StatusBadRequest, "unknown_permission", "Unknown permission: "+p.Slug)
		}
		if _, dup := seen[perm.ID]; dup {
			continue
		}
		seen[perm.ID] = struct{}{}
		reach := p.Reach
		if reach < store.ReachSelf || reach > store.ReachPlatform {
			reach = store.ReachSelf
		}
		out = append(out, store.PermReach{PermissionID: perm.ID, Reach: reach})
	}
	return out, nil
}

func (s *Service) resolveRoleRefs(refs []string) ([]int16, error) {
	out := make([]int16, 0, len(refs))
	for _, ref := range refs {
		if strings.TrimSpace(ref) == "" {
			continue
		}
		r, err := s.roleByRef(ref)
		if err != nil {
			return nil, httpx.E(http.StatusBadRequest, "unknown_role", "Unknown role: "+ref)
		}
		out = append(out, r.ID)
	}
	return out, nil
}

func defaultPolicy(hasParent bool) store.RolePolicy {
	var p store.RolePolicy
	p.Approval.Mode = "platform"
	if hasParent {
		p.Approval.Mode = "parent"
	}
	p.Approval.TTLHours = 336
	p.Recruitment.ReferralApply = true
	return p
}

func validatePolicy(p *store.RolePolicy) error {
	switch p.Approval.Mode {
	case "", "parent":
		p.Approval.Mode = "parent"
	case "platform":
	default:
		return httpx.E(http.StatusBadRequest, "invalid_policy", "approval.mode must be 'parent' or 'platform'.")
	}
	if p.Approval.TTLHours < 0 || p.Approval.TTLHours > 24*365 {
		return httpx.E(http.StatusBadRequest, "invalid_policy", "approval.ttl_hours must be between 0 and 8760.")
	}
	return nil
}
