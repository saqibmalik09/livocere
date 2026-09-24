package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// countries serves the picker list from the in-process cache — no query, no
// pagination, and a long cache header because this list changes yearly.
func (h *handlers) countries(w http.ResponseWriter, r *http.Request) {
	list := h.svc.RefData().Countries()
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		if !c.Allowed {
			continue
		}
		out = append(out, map[string]any{
			"id": c.ID, "iso2": c.ISO2, "iso3": c.ISO3,
			"name": c.Name, "phone_code": c.PhoneCode,
		})
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	httpx.WriteList(w, "OK", out, "")
}

// resolveCountry answers both directions of the country question with one
// route: ?q=PK, ?q=586, ?q=92, ?q=Pakistan, or ?phone=+923001234567.
func (h *handlers) resolveCountry(w http.ResponseWriter, r *http.Request) {
	ref := h.svc.RefData()
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	phone := strings.TrimSpace(r.URL.Query().Get("phone"))

	var (
		country store.Country
		found   bool
	)
	switch {
	case phone != "":
		country, found = ref.CountryFromPhone(phone)
	case query != "":
		country, found = ref.Resolve(query)
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_request",
			"Pass ?q= a country code, id or name, or ?phone= a full number."))
		return
	}
	if !found {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "country_not_found", "No country matches that."))
		return
	}

	// When a calling code is shared (+1), return every candidate so the client
	// can disambiguate instead of silently picking the wrong flag.
	siblings := ref.CountriesByPhoneCode(country.PhoneCode)
	alternatives := make([]map[string]any, 0, len(siblings))
	for _, s := range siblings {
		if s.ID == country.ID {
			continue
		}
		alternatives = append(alternatives, map[string]any{"id": s.ID, "iso2": s.ISO2, "name": s.Name})
	}

	w.Header().Set("Cache-Control", "public, max-age=86400")
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"country": map[string]any{
			"id": country.ID, "iso2": country.ISO2, "iso3": country.ISO3,
			"name": country.Name, "phone_code": country.PhoneCode,
		},
		"shares_phone_code_with": alternatives,
	})
}

// rbacCatalog is what the dashboard needs to render a role editor: every role,
// every permission, and the scope vocabulary. Roles are data, so this list is
// not a mirror of any Go enum.
func (h *handlers) rbacCatalog(w http.ResponseWriter, r *http.Request, _ principal) {
	ref := h.svc.RefData()

	roles := make([]map[string]any, 0, 16)
	for _, role := range ref.Roles() {
		slugs := make([]string, 0, len(role.Perms))
		for _, id := range role.Perms {
			if slug := ref.PermissionSlug(id); slug != "" {
				slugs = append(slugs, slug)
			}
		}
		targetSlugs := make([]string, 0, len(role.ReferralTargets))
		for _, id := range role.ReferralTargets {
			if t, ok := ref.RoleByID(id); ok {
				targetSlugs = append(targetSlugs, t.Slug)
			}
		}
		roles = append(roles, map[string]any{
			"id": role.ID, "slug": role.Slug, "name": role.Name,
			"scope": role.Scope, "is_system": role.IsSystem,
			"parent_role_id":            role.ParentRoleID,
			"permissions":               slugs,
			"referral_target_role_ids":  role.ReferralTargets,
			"referral_target_slugs":     targetSlugs,
		})
	}

	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"roles":       roles,
		"permissions": ref.Permissions(),
		"scopes": []map[string]any{
			{"id": store.ScopeGlobal, "slug": "global", "name": "Platform"},
			{"id": store.ScopeLiveRoom, "slug": "live_room", "name": "Live room"},
			{"id": store.ScopeAgency, "slug": "agency", "name": "Agency"},
			{"id": store.ScopeCountry, "slug": "country", "name": "Country"},
		},
		"referral": h.svc.ReferralSettings(),
	})
}

func (h *handlers) userAccess(w http.ResponseWriter, r *http.Request, _ principal) {
	userID, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	access, err := h.svc.UserAccess(r.Context(), userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", access)
}

type roleGrantRequest struct {
	Role      string `json:"role"`       // role slug
	ScopeType int16  `json:"scope_type"` // omit for the role's own scope
	ScopeID   string `json:"scope_id"`   // string: scope ids are snowflakes
	ExpiresAt string `json:"expires_at"` // RFC 3339, omit for permanent
}

func (h *handlers) assignRole(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := parseRoleGrant(w, r, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.AssignRole(r.Context(), in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role granted.", map[string]bool{"granted": true})
}

func (h *handlers) revokeRole(w http.ResponseWriter, r *http.Request, p principal) {
	in, err := parseRoleGrant(w, r, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.RevokeRole(r.Context(), in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Role revoked.", map[string]bool{"revoked": true})
}

func (h *handlers) setUserPermission(w http.ResponseWriter, r *http.Request, p principal) {
	userID, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Permission string `json:"permission"`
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
	err = h.svc.SetUserPermission(r.Context(), auth.PermissionGrantInput{
		UserID: userID, PermissionSlug: req.Permission,
		ScopeType: req.ScopeType, ScopeID: scopeID,
		Allow: req.Allow, Clear: req.Clear, ExpiresAt: expires, ActorID: p.UserID,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	message := "Permission granted."
	switch {
	case req.Clear:
		message = "Override removed; the account falls back to its roles."
	case !req.Allow:
		message = "Permission denied for this account."
	}
	httpx.WriteJSON(w, http.StatusOK, message, map[string]bool{"applied": true})
}

func parseRoleGrant(w http.ResponseWriter, r *http.Request, p principal) (auth.RoleGrantInput, error) {
	userID, err := pathID(r)
	if err != nil {
		return auth.RoleGrantInput{}, err
	}
	var req roleGrantRequest
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		return auth.RoleGrantInput{}, err
	}
	scopeID, err := parseOptionalID(req.ScopeID)
	if err != nil {
		return auth.RoleGrantInput{}, err
	}
	expires, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		return auth.RoleGrantInput{}, err
	}
	return auth.RoleGrantInput{
		UserID: userID, RoleSlug: req.Role,
		ScopeType: req.ScopeType, ScopeID: scopeID,
		ExpiresAt: expires, ActorID: p.UserID,
	}, nil
}

// pathID reads a snowflake id from the URL. Ids travel as strings because they
// exceed the precision of a JavaScript number.
func pathID(r *http.Request) (int64, error) {
	raw := r.PathValue("id")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "That account id is not valid.")
	}
	return id, nil
}

func parseOptionalID(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_scope_id", "That scope id is not valid.")
	}
	return id, nil
}

func parseOptionalTime(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, httpx.E(http.StatusBadRequest, "invalid_expires_at", "Send expires_at as an RFC 3339 timestamp.")
	}
	return &t, nil
}
