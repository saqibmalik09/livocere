// Package authz resolves what an account may actually do.
//
// The model, in order of authority:
//
//  1. A ROLE is only a label with a permission set attached (data, never a Go
//     enum) — "host", "agency_admin", "country_head". Roles are editable from
//     the dashboard and new ones can be created without a deploy.
//  2. A role is held inside a SCOPE: platform-wide, one live room, one agency,
//     or one country. So the same account can be a plain user globally and an
//     agency_admin inside agency 42, and a moderator inside live room 77.
//  3. A permission held at global scope applies everywhere. A permission held
//     at a specific scope applies only there.
//  4. A DIRECT grant gives one permission to one account with no role at all.
//  5. A DIRECT DENY always wins, even against a global admin role. Deny is how
//     you strip one ability from one account without rebuilding roles.
//
// Resolution is cached per account for a few seconds and invalidated on write,
// because permission checks happen on nearly every authenticated request and
// must never become a database round trip per call.
package authz

import (
	"context"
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

// Grants is one account's resolved access.
type Grants struct {
	UserID int64
	Roles  []store.Grant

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

func (e *Engine) resolve(ctx context.Context, userID int64) (*Grants, error) {
	roleGrants, err := e.store.UserGrants(ctx, userID)
	if err != nil {
		return nil, err
	}
	direct, err := e.store.UserDirectPermissions(ctx, userID)
	if err != nil {
		return nil, err
	}

	g := &Grants{
		UserID:      userID,
		Roles:       roleGrants,
		globalAllow: make(map[int16]struct{}, 32),
		globalDeny:  make(map[int16]struct{}),
		scopeAllow:  make(map[scopeKey]map[int16]struct{}),
		scopeDeny:   make(map[scopeKey]map[int16]struct{}),
		ref:         e.ref,
	}

	for _, rg := range roleGrants {
		perms := e.ref.RolePermissions(rg.RoleID)
		if rg.ScopeType == store.ScopeGlobal && rg.ScopeID == 0 {
			for _, id := range perms {
				g.globalAllow[id] = struct{}{}
			}
			continue
		}
		key := scopeKey{Type: rg.ScopeType, ID: rg.ScopeID}
		set, ok := g.scopeAllow[key]
		if !ok {
			set = make(map[int16]struct{}, len(perms))
			g.scopeAllow[key] = set
		}
		for _, id := range perms {
			set[id] = struct{}{}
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

	return g, nil
}
