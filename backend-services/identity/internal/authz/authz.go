// Package authz resolves what an account may actually do.
//
// The model, in order of authority:
//
//  1. A ROLE is a definition with a permission set attached (data, never a Go
//     enum) — "host", "agency", "country_head". Roles are editable from the
//     dashboard and new ones can be created without a deploy.
//  2. A role is held through a MEMBERSHIP: one row per person × role ×
//     placement in the organisation tree. The default role ("user") is the
//     one exception — it is implicit for every account.
//  3. Every permission a role carries has a REACH: self, direct downlines,
//     all descendants, or platform. Platform reach behaves like the classic
//     global grant; anything narrower is only true for targets inside the
//     membership's subtree, which the roles service checks against the
//     closure table.
//  4. A DELEGATION lends a bounded subset of one membership's permissions to
//     a downline membership for a while. One hop, never re-delegable.
//  5. A DIRECT grant gives one permission to one account with no role at all.
//  6. A DIRECT DENY always wins, even against a global admin role.
//
// Resolution is cached per account for a few seconds and invalidated on write,
// because permission checks happen on nearly every authenticated request and
// must never become a database round trip per call.
package authz

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/store"
)

const (
	cacheTTL     = 15 * time.Second
	cacheMaxKeys = 50_000
)

type scopeKey struct {
	Type int16
	ID   int64
}

// MembershipGrant is one membership with the reach of every permission it
// carries (role permissions plus live delegations received).
type MembershipGrant struct {
	ID       int64
	ParentID int64
	RootID   int64
	RoleID   int16
	RoleSlug string
	reach    map[int16]int16
}

// Reach returns how far this membership's permission extends (0 = not held).
func (m *MembershipGrant) Reach(permID int16) int16 { return m.reach[permID] }

// Grants is one account's resolved access.
type Grants struct {
	UserID      int64
	Roles       []store.Grant
	Memberships []MembershipGrant

	// Session cutoff (carried here so the auth edge checks it without an extra
	// per-request query). An access token whose issued-at is before
	// SessionsValidAfter is rejected, unless it comes from
	// SessionsValidExceptDevice. A zero SessionsValidAfter means no cutoff.
	SessionsValidAfter        time.Time
	SessionsValidExceptDevice int64

	globalAllow map[int16]struct{}
	globalDeny  map[int16]struct{}
	scopeAllow  map[scopeKey]map[int16]struct{}
	scopeDeny   map[scopeKey]map[int16]struct{}

	ref *refdata.Cache
}

// Can reports whether the account holds a permission inside a scope.
// Pass scopeType 0 to ask only about platform-wide authority.
func (g *Grants) Can(permID int16, scopeType int16, scopeID int64) bool {
	if g == nil {
		return false
	}
	key := scopeKey{Type: scopeType, ID: scopeID}

	// Deny always wins: a global deny kills it everywhere, a scoped deny kills
	// it here even if a global role would have allowed it.
	if _, denied := g.globalDeny[permID]; denied {
		return false
	}
	if scopeType != 0 {
		if set, ok := g.scopeDeny[key]; ok {
			if _, denied := set[permID]; denied {
				return false
			}
		}
	}
	if _, ok := g.globalAllow[permID]; ok {
		return true
	}
	if scopeType == 0 {
		return false
	}
	if set, ok := g.scopeAllow[key]; ok {
		if _, allowed := set[permID]; allowed {
			return true
		}
	}
	return false
}

// CanSlug is Can by permission slug. An unknown slug is always false, so a
// typo fails closed instead of granting access.
func (g *Grants) CanSlug(slug string, scopeType int16, scopeID int64) bool {
	if g == nil || g.ref == nil {
		return false
	}
	perm, ok := g.ref.PermissionBySlug(slug)
	if !ok {
		return false
	}
	return g.Can(perm.ID, scopeType, scopeID)
}

// IsAdministrator reports that the account holds the platform Administrator
// role (id RoleAdministrator / slug "administrator"). Checks both the
// memberships engine and legacy user_roles rows: resolve() only puts
// MembershipID != 0 grants into Memberships, so an owner assigned via
// user_roles would otherwise fail every escalation check.
func (g *Grants) IsAdministrator() bool {
	if g == nil {
		return false
	}
	for i := range g.Memberships {
		if g.Memberships[i].RoleID == store.RoleAdministrator ||
			g.Memberships[i].RoleSlug == "administrator" {
			return true
		}
	}
	for _, r := range g.Roles {
		if r.RoleID == store.RoleAdministrator || r.RoleSlug == "administrator" {
			return true
		}
	}
	return false
}

// Platform reports platform-wide authority for a slug (classic global check).
func (g *Grants) Platform(slug string) bool { return g.CanSlug(slug, store.ScopeGlobal, 0) }

// Denied reports an explicit global deny — reach can never override it.
func (g *Grants) Denied(permID int16) bool {
	if g == nil {
		return true
	}
	_, denied := g.globalDeny[permID]
	return denied
}

// PermID resolves a slug; false for unknown slugs.
func (g *Grants) PermID(slug string) (int16, bool) {
	if g == nil || g.ref == nil {
		return 0, false
	}
	p, ok := g.ref.PermissionBySlug(slug)
	return p.ID, ok
}

// HasAny reports whether the account holds the permission at any reach —
// platform, or through at least one membership. Handlers use it as the coarse
// gate; the fine target check happens in the roles service against the tree.
func (g *Grants) HasAny(slug string) bool {
	if g == nil {
		return false
	}
	id, ok := g.PermID(slug)
	if !ok || g.Denied(id) {
		return false
	}
	if _, ok := g.globalAllow[id]; ok {
		return true
	}
	for i := range g.Memberships {
		if g.Memberships[i].reach[id] >= store.ReachSelf {
			return true
		}
	}
	return false
}

// ReachSet is the memberships through which a permission is held, grouped by
// reach, for building scoped list queries.
type ReachSet struct {
	Platform    bool
	Self        []int64 // membership ids where reach == self
	Direct      []int64 // reach == direct downlines
	Descendants []int64 // reach == whole subtree
}

// Empty reports whether the permission is held nowhere.
func (r ReachSet) Empty() bool {
	return !r.Platform && len(r.Self) == 0 && len(r.Direct) == 0 && len(r.Descendants) == 0
}

// TreeRoots returns every membership id that bounds a subtree query (direct
// and descendants), which is what "show me what I may see" needs.
func (r ReachSet) TreeRoots() []int64 {
	out := make([]int64, 0, len(r.Direct)+len(r.Descendants))
	out = append(out, r.Descendants...)
	out = append(out, r.Direct...)
	return out
}

// ReachFor groups the account's memberships by how far a permission reaches.
func (g *Grants) ReachFor(slug string) ReachSet {
	var out ReachSet
	if g == nil {
		return out
	}
	id, ok := g.PermID(slug)
	if !ok || g.Denied(id) {
		return out
	}
	if _, ok := g.globalAllow[id]; ok {
		out.Platform = true
	}
	for i := range g.Memberships {
		m := &g.Memberships[i]
		switch m.reach[id] {
		case store.ReachSelf:
			out.Self = append(out.Self, m.ID)
		case store.ReachDirect:
			out.Direct = append(out.Direct, m.ID)
		case store.ReachDescendants:
			out.Descendants = append(out.Descendants, m.ID)
		case store.ReachPlatform:
			out.Platform = true
		}
	}
	return out
}

// MembershipIDs lists the account's active membership ids.
func (g *Grants) MembershipIDs() []int64 {
	if g == nil {
		return nil
	}
	out := make([]int64, 0, len(g.Memberships))
	for i := range g.Memberships {
		out = append(out, g.Memberships[i].ID)
	}
	return out
}

// Membership finds one of the account's memberships by id.
func (g *Grants) Membership(id int64) (*MembershipGrant, bool) {
	if g == nil {
		return nil, false
	}
	for i := range g.Memberships {
		if g.Memberships[i].ID == id {
			return &g.Memberships[i], true
		}
	}
	return nil, false
}

// GlobalPermissions lists the platform-wide permission slugs, sorted. This is
// what the client caches to gate UI without asking the server per tap.
func (g *Grants) GlobalPermissions() []string {
	if g == nil {
		return []string{}
	}
	out := make([]string, 0, len(g.globalAllow))
	for id := range g.globalAllow {
		if _, denied := g.globalDeny[id]; denied {
			continue
		}
		if slug := g.ref.PermissionSlug(id); slug != "" {
			out = append(out, slug)
		}
	}
	sort.Strings(out)
	return out
}

// ScopePermissions is the per-scope block of the API response.
type ScopePermissions struct {
	ScopeType   int16    `json:"scope_type"`
	ScopeID     int64    `json:"scope_id,string"`
	Permissions []string `json:"permissions"`
}

// ScopedPermissions lists permissions that apply only inside a scope.
func (g *Grants) ScopedPermissions() []ScopePermissions {
	if g == nil {
		return []ScopePermissions{}
	}
	out := make([]ScopePermissions, 0, len(g.scopeAllow))
	for key, set := range g.scopeAllow {
		slugs := make([]string, 0, len(set))
		for id := range set {
			if _, denied := g.globalDeny[id]; denied {
				continue
			}
			if denySet, ok := g.scopeDeny[key]; ok {
				if _, denied := denySet[id]; denied {
					continue
				}
			}
			if slug := g.ref.PermissionSlug(id); slug != "" {
				slugs = append(slugs, slug)
			}
		}
		if len(slugs) == 0 {
			continue
		}
		sort.Strings(slugs)
		out = append(out, ScopePermissions{ScopeType: key.Type, ScopeID: key.ID, Permissions: slugs})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ScopeType != out[j].ScopeType {
			return out[i].ScopeType < out[j].ScopeType
		}
		return out[i].ScopeID < out[j].ScopeID
	})
	return out
}

// EffectivePermission is one (slug, reach) pair inside a membership context.
type EffectivePermission struct {
	Slug  string `json:"slug"`
	Reach int16  `json:"reach"`
}

// MembershipContext is what a client renders for one selectable context:
// the membership, its role, and exactly what it may do from there.
type MembershipContext struct {
	MembershipID int64                 `json:"membership_id,string"`
	ParentID     int64                 `json:"parent_id,string,omitempty"`
	RootID       int64                 `json:"root_id,string"`
	RoleID       int16                 `json:"role_id"`
	RoleSlug     string                `json:"role_slug"`
	RoleTitle    string                `json:"role_title"`
	RoleCode     string                `json:"role_code"`
	Permissions  []EffectivePermission `json:"permissions"`
}

// Contexts lists every membership with its effective permissions (denies
// applied), sorted by role order then id.
func (g *Grants) Contexts() []MembershipContext {
	if g == nil {
		return []MembershipContext{}
	}
	out := make([]MembershipContext, 0, len(g.Memberships))
	for i := range g.Memberships {
		m := &g.Memberships[i]
		perms := make([]EffectivePermission, 0, len(m.reach))
		for id, reach := range m.reach {
			if _, denied := g.globalDeny[id]; denied {
				continue
			}
			if slug := g.ref.PermissionSlug(id); slug != "" {
				perms = append(perms, EffectivePermission{Slug: slug, Reach: reach})
			}
		}
		sort.Slice(perms, func(a, b int) bool { return perms[a].Slug < perms[b].Slug })
		ctx := MembershipContext{
			MembershipID: m.ID, ParentID: m.ParentID, RootID: m.RootID,
			RoleID: m.RoleID, RoleSlug: m.RoleSlug, Permissions: perms,
		}
		if role, ok := g.ref.RoleByID(m.RoleID); ok {
			ctx.RoleTitle, ctx.RoleCode = role.Title, role.Code
		}
		out = append(out, ctx)
	}
	return out
}

// RoleSlugs lists the role labels the account holds.
func (g *Grants) RoleSlugs() []string {
	if g == nil {
		return []string{}
	}
	seen := make(map[string]struct{}, len(g.Roles))
	out := make([]string, 0, len(g.Roles))
	for _, r := range g.Roles {
		if _, dup := seen[r.RoleSlug]; dup {
			continue
		}
		seen[r.RoleSlug] = struct{}{}
		out = append(out, r.RoleSlug)
	}
	return out
}

type entry struct {
	grants  *Grants
	expires time.Time
}

// Engine resolves and caches grants.
type Engine struct {
	store *store.Store
	ref   *refdata.Cache

	mu    sync.Mutex
	cache map[int64]entry
	swept time.Time
}

// NewEngine builds the resolver.
func NewEngine(s *store.Store, ref *refdata.Cache) *Engine {
	return &Engine{store: s, ref: ref, cache: make(map[int64]entry), swept: time.Now()}
}

// For returns the resolved grants for an account, from cache when warm.
func (e *Engine) For(ctx context.Context, userID int64) (*Grants, error) {
	now := time.Now()
	e.mu.Lock()
	if hit, ok := e.cache[userID]; ok && now.Before(hit.expires) {
		e.mu.Unlock()
		return hit.grants, nil
	}
	e.mu.Unlock()

	grants, err := e.resolve(ctx, userID)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if now.Sub(e.swept) > time.Minute || len(e.cache) > cacheMaxKeys {
		for k, v := range e.cache {
			if now.After(v.expires) {
				delete(e.cache, k)
			}
		}
		e.swept = now
	}
	if len(e.cache) < cacheMaxKeys {
		e.cache[userID] = entry{grants: grants, expires: now.Add(cacheTTL)}
	}
	e.mu.Unlock()

	return grants, nil
}

// Invalidate drops an account's cached grants after a role/permission write,
// so an admin change takes effect on the next request rather than in 15s.
func (e *Engine) Invalidate(userID int64) {
	e.mu.Lock()
	delete(e.cache, userID)
	e.mu.Unlock()
}

// InvalidateMany drops several accounts (bulk transfers, role edits).
func (e *Engine) InvalidateMany(userIDs []int64) {
	e.mu.Lock()
	for _, id := range userIDs {
		delete(e.cache, id)
	}
	e.mu.Unlock()
}

// InvalidateAll empties the cache after a role definition changed: every
// holder's reach may differ now.
func (e *Engine) InvalidateAll() {
	e.mu.Lock()
	e.cache = make(map[int64]entry)
	e.mu.Unlock()
}

func (e *Engine) resolve(ctx context.Context, userID int64) (*Grants, error) {
	roleGrants, err := e.store.UserGrants(ctx, userID)
	if err != nil {
		return nil, err
	}
	direct, err := e.store.UserDirectPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Session cutoff after a password change/reset. Missing row (ErrNotFound)
	// means no cutoff; any other error is fatal to the resolve.
	validAfter, exceptDevice, err := e.store.SessionCutoff(ctx, userID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	g := &Grants{
		UserID:                    userID,
		Roles:                     roleGrants,
		Memberships:               make([]MembershipGrant, 0, 2),
		SessionsValidAfter:        validAfter,
		SessionsValidExceptDevice: exceptDevice,
		globalAllow: make(map[int16]struct{}, 32),
		globalDeny:  make(map[int16]struct{}),
		scopeAllow:  make(map[scopeKey]map[int16]struct{}),
		scopeDeny:   make(map[scopeKey]map[int16]struct{}),
		ref:         e.ref,
	}

	addScoped := func(scopeType int16, scopeID int64, id int16) {
		key := scopeKey{Type: scopeType, ID: scopeID}
		set, ok := g.scopeAllow[key]
		if !ok {
			set = make(map[int16]struct{}, 8)
			g.scopeAllow[key] = set
		}
		set[id] = struct{}{}
	}

	for _, rg := range roleGrants {
		role, ok := e.ref.RoleByID(rg.RoleID)
		if !ok {
			continue
		}
		global := rg.ScopeType == store.ScopeGlobal && rg.ScopeID == 0

		if rg.MembershipID == 0 {
			// Default role via user_roles: classic behaviour.
			for _, id := range role.Perms {
				if global {
					g.globalAllow[id] = struct{}{}
				} else {
					addScoped(rg.ScopeType, rg.ScopeID, id)
				}
			}
			continue
		}

		m := MembershipGrant{
			ID: rg.MembershipID, ParentID: rg.ParentID, RootID: rg.RootID,
			RoleID: rg.RoleID, RoleSlug: rg.RoleSlug,
			reach: make(map[int16]int16, len(role.Perms)),
		}
		for _, id := range role.Perms {
			reach := role.PermReach[id]
			if reach == 0 {
				reach = store.ReachPlatform // legacy rows without reach behave globally
			}
			m.reach[id] = reach
			if reach == store.ReachPlatform {
				if global {
					g.globalAllow[id] = struct{}{}
				} else {
					addScoped(rg.ScopeType, rg.ScopeID, id)
				}
			}
		}
		g.Memberships = append(g.Memberships, m)
	}

	// Delegations received: bounded to the delegated reach, never global.
	if len(g.Memberships) > 0 {
		dels, err := e.store.ActiveDelegationsTo(ctx, g.MembershipIDs())
		if err != nil {
			return nil, err
		}
		for _, d := range dels {
			m, ok := g.Membership(d.ToMembershipID)
			if !ok {
				continue
			}
			reach := d.Reach
			if reach >= store.ReachPlatform {
				reach = store.ReachDescendants
			}
			for _, id := range d.PermissionIDs {
				if cur := m.reach[id]; cur < reach {
					m.reach[id] = reach
				}
			}
		}
	}

	for _, d := range direct {
		global := d.ScopeType == store.ScopeGlobal && d.ScopeID == 0
		switch {
		case d.Allow && global:
			g.globalAllow[d.PermissionID] = struct{}{}
		case !d.Allow && global:
			g.globalDeny[d.PermissionID] = struct{}{}
		default:
			key := scopeKey{Type: d.ScopeType, ID: d.ScopeID}
			target := g.scopeAllow
			if !d.Allow {
				target = g.scopeDeny
			}
			set, ok := target[key]
			if !ok {
				set = make(map[int16]struct{}, 4)
				target[key] = set
			}
			set[d.PermissionID] = struct{}{}
		}
	}

	expandPlatformAdministrator(g, roleGrants)

	return g, nil
}

// expandPlatformAdministrator gives the platform owner every permission in the
// catalog at platform reach.
//
// Administrator is the role the whole escalation rule assumes holds
// everything ("nobody grants what they do not hold platform-wide"). Migrations
// that add a permission attach it to the roles that need it and sometimes miss
// role 10 — the owner then cannot grant the new slug to anyone, and there is
// no account left that can. Deriving it here means a permission added in a
// future migration is owned by Administrator the moment it exists, without
// another backfill.
//
// An explicit per-account deny is still honoured: Can() checks globalDeny
// first, so a direct deny on the owner keeps working.
func expandPlatformAdministrator(g *Grants, roleGrants []store.Grant) {
	if g == nil || g.ref == nil {
		return
	}
	owner := false
	for _, rg := range roleGrants {
		if rg.RoleID == store.RoleAdministrator && rg.ScopeType == store.ScopeGlobal && rg.ScopeID == 0 {
			owner = true
			break
		}
	}
	if !owner {
		return
	}
	perms := g.ref.Permissions()
	for i := range perms {
		g.globalAllow[perms[i].ID] = struct{}{}
	}
	// Keep the membership view in step so reach-based listing queries treat the
	// owner as platform-wide for the same set.
	for i := range g.Memberships {
		m := &g.Memberships[i]
		if m.RoleID != store.RoleAdministrator {
			continue
		}
		if m.reach == nil {
			m.reach = make(map[int16]int16, len(perms))
		}
		for j := range perms {
			m.reach[perms[j].ID] = store.ReachPlatform
		}
	}
}
