package api

// Per-account permission overrides: the exception path for the whole
// catalog, not just the app feature switches.
//
// A role is the normal way to give someone authority. Sometimes one account
// needs more than its role carries (a stand-in for a week) or less than its
// role carries (a payouts clerk who must not touch recharges). Both are one
// row in user_permissions, and the engine resolves deny > allow > role, so a
// revoke here outranks every role the person holds.
//
// Gate: admin.manage_permissions. Two rules the route enforces on top of the
// gate, because this endpoint is the shortest path to privilege escalation:
// nobody edits their own overrides, and nobody can hand out (or revoke) a
// permission they do not themselves hold.

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const permManagePermissions = "admin.manage_permissions"

// permissionOverrideRow is one catalog entry seen through one account.
type permissionOverrideRow struct {
	ID        int16    `json:"id"`
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	Category  string   `json:"category"`
	IsSystem  bool     `json:"is_system"`
	Effective bool     `json:"effective"`
	FromRole  bool     `json:"from_role"`
	Roles     []string `json:"roles"`
	Override  string   `json:"override"` // inherit | allow | deny
	GrantedBy string   `json:"granted_by,omitempty"`
	GrantedAt int64    `json:"granted_at_ms,omitempty"`
	ExpiresAt int64    `json:"expires_at_ms,omitempty"`
	Editable  bool     `json:"editable"`
}

// adminUserPermissions: GET /v1/rbac/users/{id}/permissions — the whole
// catalog measured against one account, so the dashboard can say "allowed by
// Host role", "allowed here", or "revoked here" for every slug, and show
// which ones the caller is allowed to change.
func (h *handlers) adminUserPermissions(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	hits, err := h.store.LoadAdminSearchHits(ctx, []int64{id})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(hits) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
		return
	}
	grants, err := h.svc.Grants().For(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// What the caller may delegate: you cannot give away authority you do not
	// have. Resolved once, not per row.
	actorGrants, err := h.svc.Grants().For(ctx, p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	overrides, err := h.store.UserPermissionOverrides(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	ref := h.svc.RefData()

	// Which roles put which permission on this account, for the "from their
	// Host role" line. Scoped role grants count: the person really does hold
	// the permission somewhere.
	byRole := make(map[int16][]string, 32)
	roleNames := make([]string, 0, len(grants.Roles))
	seenRole := make(map[int16]bool, len(grants.Roles))
	for _, rg := range grants.Roles {
		role, ok := ref.RoleByID(rg.RoleID)
		if !ok {
			continue
		}
		if !seenRole[rg.RoleID] {
			seenRole[rg.RoleID] = true
			roleNames = append(roleNames, role.Title)
			for _, pid := range role.Perms {
				byRole[pid] = append(byRole[pid], role.Title)
			}
		}
	}

	type overrideInfo struct {
		allow     bool
		grantedBy int64
		grantedAt time.Time
		expires   *time.Time
	}
	direct := make(map[int16]overrideInfo, len(overrides))
	actorIDs := make([]int64, 0, len(overrides))
	for _, o := range overrides {
		if o.ScopeType != store.ScopeGlobal {
			continue // the console edits platform scope; scoped rows stay put
		}
		direct[o.PermissionID] = overrideInfo{o.Allow, o.GrantedBy, o.GrantedAt, o.ExpiresAt}
		if o.GrantedBy != 0 {
			actorIDs = append(actorIDs, o.GrantedBy)
		}
	}
	actorNames := make(map[int64]string, len(actorIDs))
	if len(actorIDs) > 0 {
		if rows, err := h.store.LoadAdminSearchHits(ctx, actorIDs); err == nil {
			for _, a := range rows {
				name := a.FullName
				if name == "" {
					name = "@" + a.Username
				}
				actorNames[a.ID] = name
			}
		}
	}

	self := p.UserID == id
	items := make([]permissionOverrideRow, 0, 180)
	for _, perm := range ref.Permissions() {
		row := permissionOverrideRow{
			ID: perm.ID, Slug: perm.Slug, Name: perm.Name, Category: perm.Category,
			IsSystem:  perm.IsSystem,
			Effective: grants.CanSlug(perm.Slug, store.ScopeGlobal, 0),
			Roles:     byRole[perm.ID],
			Override:  "inherit",
			Editable:  !self && actorGrants.CanSlug(perm.Slug, store.ScopeGlobal, 0),
		}
		row.FromRole = len(row.Roles) > 0
		if row.Roles == nil {
			row.Roles = []string{}
		}
		if d, ok := direct[perm.ID]; ok {
			row.Override = "deny"
			if d.allow {
				row.Override = "allow"
			}
			row.GrantedBy = actorNames[d.grantedBy]
			row.GrantedAt = d.grantedAt.UnixMilli()
			if d.expires != nil {
				row.ExpiresAt = d.expires.UnixMilli()
			}
		}
		items = append(items, row)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		return items[i].Slug < items[j].Slug
	})

	out := modHitJSON(hits[0])
	out["roles"] = roleNames
	out["items"] = items
	out["self"] = self
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// adminUserPermissionSet: POST /v1/rbac/users/{id}/permissions
// Body: {"permission": "<slug>", "mode": "allow"|"revoke"|"inherit", "expires_at": "<RFC3339>"}.
//
// The legacy {"allow": bool, "clear": bool} body still works, so older callers
// keep running; mode wins when both are sent.
func (h *handlers) adminUserPermissionSet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Permission string `json:"permission"`
		Mode       string `json:"mode"`
		ScopeType  int16  `json:"scope_type"`
		ScopeID    string `json:"scope_id"`
		Allow      bool   `json:"allow"`
		Clear      bool   `json:"clear"`
		ExpiresAt  string `json:"expires_at"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	slug := strings.TrimSpace(req.Permission)
	perm, ok := h.svc.RefData().PermissionBySlug(slug)
	if !ok {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "unknown_permission", "That permission does not exist."))
		return
	}

	allow, clear := req.Allow, req.Clear
	switch strings.ToLower(strings.TrimSpace(req.Mode)) {
	case "allow":
		allow, clear = true, false
	case "revoke", "deny":
		allow, clear = false, false
	case "inherit", "clear":
		clear = true
	case "":
		// legacy body
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_mode", "mode must be allow, revoke or inherit."))
		return
	}

	// Rule one: your own access is a role question, so the console cannot be
	// used to grant yourself more or to lock yourself out of it.
	if p.UserID == id {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "self_edit",
			"You cannot change your own permissions here. Ask another administrator, or change the role."))
		return
	}
	// Rule two: delegation never creates authority. Holding
	// admin.manage_permissions lets you move what you already hold, nothing
	// more — otherwise it would be a one-click path to full admin. Platform
	// Administrator is the exception (owner may grant any permission).
	actorGrants, err := h.svc.Grants().For(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !actorGrants.IsAdministrator() && !actorGrants.CanSlug(perm.Slug, store.ScopeGlobal, 0) {
		httpx.WriteError(w, httpx.E(http.StatusForbidden, "not_yours_to_give",
			"You do not hold “"+perm.Name+"” yourself, so you cannot grant or revoke it."))
		return
	}

	scopeID, err := parseOptionalID(req.ScopeID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	expires, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if expires != nil && !expires.After(time.Now()) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "expired_already", "The expiry has to be in the future."))
		return
	}

	if err := h.setPermissionOverride(r.Context(), permissionOverrideInput{
		ActorID: p.UserID, UserID: id, Perm: perm,
		ScopeType: req.ScopeType, ScopeID: scopeID,
		Allow: allow, Clear: clear, ExpiresAt: expires,
	}); err != nil {
		httpx.WriteError(w, err)
		return
	}

	msg := "Granted for this account; it outranks nothing but adds to their roles."
	switch {
	case clear:
		msg = "Override removed; their roles decide again."
	case !allow:
		msg = "Revoked for this account; this beats every role they hold."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"user_id": strconv.FormatInt(id, 10), "permission": perm.Slug,
		"override": overrideName(allow, clear),
	})
}

type permissionOverrideInput struct {
	ActorID   int64
	UserID    int64
	Perm      store.Permission
	ScopeType int16
	ScopeID   int64
	Allow     bool
	Clear     bool
	ExpiresAt *time.Time
}

// setPermissionOverride writes the row, then tells the account: the grants
// cache is dropped by the service, and the access event makes the phone and
// any open console re-read /v1/auth/me instead of waiting for a sign-out.
func (h *handlers) setPermissionOverride(ctx context.Context, in permissionOverrideInput) error {
	if err := h.svc.SetUserPermission(ctx, auth.PermissionGrantInput{
		UserID: in.UserID, PermissionSlug: in.Perm.Slug,
		ScopeType: in.ScopeType, ScopeID: in.ScopeID,
		Allow: in.Allow, Clear: in.Clear, ExpiresAt: in.ExpiresAt, ActorID: in.ActorID,
	}); err != nil {
		return err
	}
	// The old Accounts list still reads the profile flag; keep it in step.
	// "inherit" cannot be expressed there, so it leaves the flag alone.
	if in.Perm.Slug == permCapture && !in.Clear {
		_ = h.store.SetAllowScreenshots(ctx, in.UserID, in.Allow)
	}
	h.pushAccessChanged(in.UserID)
	return nil
}

func overrideName(allow, clear bool) string {
	switch {
	case clear:
		return "inherit"
	case allow:
		return "allow"
	default:
		return "deny"
	}
}
