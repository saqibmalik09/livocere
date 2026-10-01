// Package refdata caches the small, slow-changing catalogs — countries, roles,
// permissions — in process memory.
//
// These tables are read on nearly every request (country display, permission
// gating) and change a few times a year, so querying Postgres for them would
// be pure waste. Boot loads a snapshot, a background ticker refreshes it, and
// a failed refresh keeps the previous snapshot rather than failing requests.
package refdata

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/store"
)

const refreshEvery = 5 * time.Minute

type snapshot struct {
	countries     []store.Country
	byID          map[int16]store.Country
	byISO2        map[string]store.Country
	byPhone       map[int16][]store.Country
	permissions   []store.Permission
	permByID      map[int16]store.Permission
	permBySlug    map[string]store.Permission
	roles         []store.Role
	roleByID      map[int16]store.Role
	roleBySlug    map[string]store.Role
	roleByCode    map[string]store.Role
	roleByUID     map[string]store.Role
	rolePermsByID map[int16][]int16
}

// Cache holds the current snapshot behind a read-mostly lock.
type Cache struct {
	store   *store.Store
	mu      sync.RWMutex
	snap    *snapshot
	stop    chan struct{}
	stopped chan struct{}
}

// New loads the first snapshot and starts the refresher.
func New(ctx context.Context, s *store.Store) (*Cache, error) {
	c := &Cache{store: s, stop: make(chan struct{}), stopped: make(chan struct{})}
	snap, err := c.load(ctx)
	if err != nil {
		return nil, err
	}
	c.snap = snap
	go c.refresh()
	return c, nil
}

// Close stops the refresher.
func (c *Cache) Close() {
	close(c.stop)
	<-c.stopped
}

// Reload refreshes immediately (called after a dashboard write).
func (c *Cache) Reload(ctx context.Context) error {
	snap, err := c.load(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.snap = snap
	c.mu.Unlock()
	return nil
}

func (c *Cache) refresh() {
	defer close(c.stopped)
	ticker := time.NewTicker(refreshEvery)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			snap, err := c.load(ctx)
			cancel()
			if err != nil {
				slog.Warn("refdata refresh failed; keeping previous snapshot", "err", err)
				continue
			}
			c.mu.Lock()
			c.snap = snap
			c.mu.Unlock()
		}
	}
}

func (c *Cache) load(ctx context.Context) (*snapshot, error) {
	countries, err := c.store.LoadCountries(ctx)
	if err != nil {
		return nil, err
	}
	perms, err := c.store.LoadPermissions(ctx)
	if err != nil {
		return nil, err
	}
	roles, err := c.store.LoadRoles(ctx)
	if err != nil {
		return nil, err
	}
	return build(countries, perms, roles), nil
}

// NewStatic builds a cache from in-memory reference data with no store and no
// refresher — for tests and offline tooling.
func NewStatic(perms []store.Permission, roles []store.Role) *Cache {
	return &Cache{snap: build(nil, perms, roles), stop: make(chan struct{}), stopped: make(chan struct{})}
}

func build(countries []store.Country, perms []store.Permission, roles []store.Role) *snapshot {
	s := &snapshot{
		countries:     countries,
		byID:          make(map[int16]store.Country, len(countries)),
		byISO2:        make(map[string]store.Country, len(countries)),
		byPhone:       make(map[int16][]store.Country, len(countries)),
		permissions:   perms,
		permByID:      make(map[int16]store.Permission, len(perms)),
		permBySlug:    make(map[string]store.Permission, len(perms)),
		roles:         roles,
		roleByID:      make(map[int16]store.Role, len(roles)),
		roleBySlug:    make(map[string]store.Role, len(roles)*2),
		roleByCode:    make(map[string]store.Role, len(roles)),
		roleByUID:     make(map[string]store.Role, len(roles)),
		rolePermsByID: make(map[int16][]int16, len(roles)),
	}
	for _, country := range countries {
		s.byID[country.ID] = country
		s.byISO2[country.ISO2] = country
		s.byPhone[country.PhoneCode] = append(s.byPhone[country.PhoneCode], country)
	}
	for _, p := range perms {
		s.permByID[p.ID] = p
		s.permBySlug[p.Slug] = p
	}
	for _, r := range roles {
		s.roleByID[r.ID] = r
		s.rolePermsByID[r.ID] = r.Perms
		s.roleByCode[r.Code] = r
		s.roleByUID[r.UID] = r
		// Old slugs keep resolving after a rename; the primary slug wins any
		// clash so a re-used alias can never shadow the role that owns it now.
		for _, alias := range r.Aliases {
			if _, taken := s.roleBySlug[alias]; !taken {
				s.roleBySlug[alias] = r
			}
		}
	}
	for _, r := range roles {
		s.roleBySlug[r.Slug] = r
	}
	return s
}

func (c *Cache) read() *snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// ─── countries ───────────────────────────────────────────────────────────────

// Countries returns every country, ordered by name.
func (c *Cache) Countries() []store.Country { return c.read().countries }

// CountryByID looks a country up by ISO numeric id.
func (c *Cache) CountryByID(id int16) (store.Country, bool) {
	v, ok := c.read().byID[id]
	return v, ok
}

// CountryByISO2 looks a country up by alpha-2 code ("PK").
func (c *Cache) CountryByISO2(iso2 string) (store.Country, bool) {
	v, ok := c.read().byISO2[strings.ToUpper(strings.TrimSpace(iso2))]
	return v, ok
}

// CountriesByPhoneCode returns every country sharing a calling code (+1 is
// shared by the US, Canada and much of the Caribbean).
func (c *Cache) CountriesByPhoneCode(code int16) []store.Country {
	return c.read().byPhone[code]
}

// Resolve accepts whatever the client has — "PK", "pak", "92", "586",
// "Pakistan" — and returns the country. This is what makes "detect country by
// phone code, or phone code by country" a single call.
func (c *Cache) Resolve(input string) (store.Country, bool) {
	v := strings.TrimSpace(input)
	if v == "" {
		return store.Country{}, false
	}
	snap := c.read()

	if len(v) == 2 {
		if country, ok := snap.byISO2[strings.ToUpper(v)]; ok {
			return country, true
		}
	}
	if len(v) == 3 {
		upper := strings.ToUpper(v)
		for _, country := range snap.countries {
			if country.ISO3 == upper {
				return country, true
			}
		}
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(v, "+")); err == nil && n > 0 && n < 1000 {
		// Numeric input is ambiguous: try ISO id first (586 = Pakistan), then
		// calling code (92 = Pakistan). ISO ids and calling codes overlap, so
		// order matters and is documented here rather than guessed by callers.
		if country, ok := snap.byID[int16(n)]; ok {
			return country, true
		}
		if list := snap.byPhone[int16(n)]; len(list) > 0 {
			return list[0], true
		}
	}
	lower := strings.ToLower(v)
	for _, country := range snap.countries {
		if strings.ToLower(country.Name) == lower {
			return country, true
		}
	}
	return store.Country{}, false
}

// CountryFromPhone derives the country from an E.164 number by longest
// matching calling code (+1..+999), so "+923001234567" resolves to Pakistan.
func (c *Cache) CountryFromPhone(phone string) (store.Country, bool) {
	digits := strings.TrimPrefix(strings.TrimSpace(phone), "+")
	if digits == "" {
		return store.Country{}, false
	}
	snap := c.read()
	for size := 3; size >= 1; size-- {
		if len(digits) < size {
			continue
		}
		n, err := strconv.Atoi(digits[:size])
		if err != nil {
			continue
		}
		if list := snap.byPhone[int16(n)]; len(list) > 0 {
			return list[0], true
		}
	}
	return store.Country{}, false
}

// ─── roles and permissions ───────────────────────────────────────────────────

// Permissions returns the whole catalog.
func (c *Cache) Permissions() []store.Permission { return c.read().permissions }

// PermissionBySlug resolves a slug to its catalog entry.
func (c *Cache) PermissionBySlug(slug string) (store.Permission, bool) {
	v, ok := c.read().permBySlug[slug]
	return v, ok
}

// PermissionSlug maps an id back to its slug.
func (c *Cache) PermissionSlug(id int16) string {
	if p, ok := c.read().permByID[id]; ok {
		return p.Slug
	}
	return ""
}

// Roles returns every role.
func (c *Cache) Roles() []store.Role { return c.read().roles }

// RoleBySlug resolves a role slug.
func (c *Cache) RoleBySlug(slug string) (store.Role, bool) {
	v, ok := c.read().roleBySlug[slug]
	return v, ok
}

// RoleByID resolves a role id.
func (c *Cache) RoleByID(id int16) (store.Role, bool) {
	v, ok := c.read().roleByID[id]
	return v, ok
}

// RoleByCode resolves the permanent human-readable code ("ROLE-000104").
func (c *Cache) RoleByCode(code string) (store.Role, bool) {
	v, ok := c.read().roleByCode[strings.ToUpper(strings.TrimSpace(code))]
	return v, ok
}

// RoleByUID resolves the immutable uuid.
func (c *Cache) RoleByUID(uid string) (store.Role, bool) {
	v, ok := c.read().roleByUID[strings.ToLower(strings.TrimSpace(uid))]
	return v, ok
}

// RoleByRef accepts an id, a code, a uid or a slug (in that order of
// precedence) so every API path can address a role however the client has it.
func (c *Cache) RoleByRef(ref string) (store.Role, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return store.Role{}, false
	}
	if n, err := strconv.Atoi(ref); err == nil && n > 0 && n < 32768 {
		if r, ok := c.RoleByID(int16(n)); ok {
			return r, true
		}
	}
	if r, ok := c.RoleByCode(ref); ok {
		return r, true
	}
	if r, ok := c.RoleByUID(ref); ok {
		return r, true
	}
	return c.RoleBySlug(strings.ToLower(ref))
}

// RolePermissions returns the permission ids a role carries.
func (c *Cache) RolePermissions(roleID int16) []int16 {
	return c.read().rolePermsByID[roleID]
}
