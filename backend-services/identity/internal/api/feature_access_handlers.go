package api

// Feature access: which roles — and which single accounts — may see Live, go
// live, use chat, and capture the screen.
//
// Every surface in the app asks the permission engine for one slug, so this
// screen is the whole switch. Role rows write one permission onto a role
// without touching the rest of its set; account rows write the direct
// per-user override, where a DENY outranks any role the person holds. Both
// paths invalidate the grants cache and push an `access` event, so phones
// update without a restart or re-login.
//
// Gate: access.manage_features (admin + administrator by default, and a
// normal permission, so it can be given to any other role).

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// featureDef is one switch on the Feature access screen. The list is the
// server's answer to "what can be gated here", so the dashboard renders it
// instead of hardcoding slugs, and the per-user route can refuse any slug
// outside it — this endpoint must never become a way to grant admin.*.
type featureDef struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Note  string `json:"note"`
}

var featureCatalog = []featureDef{
	{
		Slug:  permHomeView,
		Title: "Home tab",
		Note:  "The Home tab in the bottom bar. Hiding it removes Home entirely.",
	},
	{
		Slug:  permLiveView,
		Title: "See Live",
		Note:  "The Live lane inside Home, and watching any broadcast.",
	},
	{
		Slug:  permGoLive,
		Title: "Go Live",
		Note:  "The Go Live option in Create, and starting a broadcast.",
	},
	{
		Slug:  permCreateUse,
		Title: "Create tab",
		Note:  "The Create (+) tab in the bottom bar.",
	},
	{
		Slug:  permPostCreate,
		Title: "Posts",
		Note:  "The Post lane inside Create (camera and upload).",
	},
	{
		Slug:  permInboxView,
		Title: "Inbox tab",
		Note:  "The Inbox tab in the bottom bar. Hiding it removes Inbox entirely.",
	},
	{
		Slug:  permChatUse,
		Title: "Chat & messages",
		Note:  "The Chats lane inside Inbox: direct messages and sending.",
	},
	{
		Slug:  permCapture,
		Title: "Screenshots & recording",
		Note:  "Screen capture inside the app (otherwise the window is secure).",
	},
}

func isFeatureSlug(slug string) bool {
	for _, f := range featureCatalog {
		if f.Slug == slug {
			return true
		}
	}
	return false
}

// featureAccessList is the roles × features matrix. Roles come from the live
// catalog, so a role created an hour ago is listed with no deploy.
func (h *handlers) featureAccessList(w http.ResponseWriter, r *http.Request, _ principal) {
	ref := h.svc.RefData()
	roles := make([]map[string]any, 0, 16)
	for _, role := range ref.Roles() {
		if role.Status == store.RoleRetired {
			continue
		}
		held := make(map[string]bool, len(featureCatalog))
		for _, f := range featureCatalog {
			held[f.Slug] = false
		}
		for _, id := range role.Perms {
			if slug := ref.PermissionSlug(id); isFeatureSlug(slug) {
				held[slug] = true
			}
		}
		roles = append(roles, map[string]any{
			"id": role.ID, "slug": role.Slug, "title": role.Title,
			"scope": role.Scope, "status": role.Status, "is_system": role.IsSystem,
			"features": held,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"features": featureCatalog,
		"roles":    roles,
	})
}

// featureAccessRole ticks one feature on or off for one role.
// Body: {"role": "<slug|code|id>", "feature": "<slug>", "allow": bool}.
func (h *handlers) featureAccessRole(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		Role    string `json:"role"`
		Feature string `json:"feature"`
		Allow   bool   `json:"allow"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	feature := strings.TrimSpace(req.Feature)
	if !isFeatureSlug(feature) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "unknown_feature",
			"That is not one of the feature switches."))
		return
	}
	role := strings.TrimSpace(req.Role)
	if role == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "role_required", "Say which role."))
		return
	}
	if h.roles == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	if _, err := h.roles.SetFeaturePermission(r.Context(), h.actor(p), role, feature, req.Allow); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// A role's feature moved, which can touch any account that holds it — up to
	// the whole platform for the default User role. Nudge every connected
	// session to re-read /v1/auth/me so its gates flip without a restart; the
	// rest refresh on their next foreground. SetFeaturePermission already
	// reloaded reference data and invalidated the grants cache, so the re-read
	// sees the new state.
	if h.hub != nil {
		h.hub.PublishAllUsers(live.Event{Kind: live.KindAccess, Rev: time.Now().UnixMilli()})
	}
	msg := "Removed from that role."
	if req.Allow {
		msg = "Allowed for that role."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"role": role, "feature": feature, "allow": req.Allow,
	})
}

// featureAccessUser is one account's effective state per feature plus its
// direct override, so the dashboard can say "allowed by role" vs "allowed
// here" vs "revoked here".
func (h *handlers) featureAccessUser(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	hits, err := h.store.LoadAdminSearchHits(r.Context(), []int64{id})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(hits) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
		return
	}
	grants, err := h.svc.Grants().For(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	// One read of the account's direct rows, indexed by slug.
	overrides := make(map[string]string, len(featureCatalog))
	for _, f := range featureCatalog {
		overrides[f.Slug] = "inherit"
	}
	if direct, err := h.store.UserDirectPermissions(r.Context(), id); err == nil {
		ref := h.svc.RefData()
		for _, d := range direct {
			if d.ScopeType != store.ScopeGlobal {
				continue
			}
			slug := ref.PermissionSlug(d.PermissionID)
			if !isFeatureSlug(slug) {
				continue
			}
			if d.Allow {
				overrides[slug] = "allow"
			} else {
				overrides[slug] = "deny"
			}
		}
	}

	effective := make(map[string]bool, len(featureCatalog))
	roleGrants := make(map[string]bool, len(featureCatalog))
	for _, f := range featureCatalog {
		effective[f.Slug] = grants.CanSlug(f.Slug, store.ScopeGlobal, 0)
		// What the roles alone would say: effective, minus the override.
		switch overrides[f.Slug] {
		case "allow":
			roleGrants[f.Slug] = false
		case "deny":
			roleGrants[f.Slug] = false
		default:
			roleGrants[f.Slug] = effective[f.Slug]
		}
	}

	out := modHitJSON(hits[0])
	out["features"] = featureCatalog
	out["effective"] = effective
	out["overrides"] = overrides
	out["from_role"] = roleGrants
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// featureAccessUserSet writes one account's override for one feature.
// Body: {"feature": "<slug>", "mode": "allow"|"revoke"|"inherit"}.
func (h *handlers) featureAccessUserSet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Feature string `json:"feature"`
		Mode    string `json:"mode"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	feature := strings.TrimSpace(req.Feature)
	if !isFeatureSlug(feature) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "unknown_feature",
			"That is not one of the feature switches."))
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if err := h.setFeatureOverride(r.Context(), p.UserID, id, feature, mode); err != nil {
		httpx.WriteError(w, err)
		return
	}
	// "inherit" is not news for the person: their roles decide, and that may
	// leave them exactly where they were. Allow / revoke always is.
	if mode != "inherit" && mode != "clear" && h.media != nil {
		if title, body := featureNotice(feature, mode); title != "" {
			h.media.NotifyModeration(r.Context(), id, "feature_access", title, body)
		}
	}
	h.pushAccessChanged(id)
	msg := "Allowed for this account."
	switch mode {
	case "inherit", "clear":
		msg = "Override removed; the account's roles decide."
	case "revoke", "deny":
		msg = "Revoked for this account."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"user_id": strconv.FormatInt(id, 10), "feature": feature, "mode": mode,
	})
}

// featureNotice is what the person is told. "inherit" says nothing: their
// roles decide, and that may not have changed anything for them.
func featureNotice(feature, mode string) (title, body string) {
	allowed := mode == "allow"
	switch feature {
	case permHomeView:
		if allowed {
			return "Home unlocked", "The Home tab is now available in the app."
		}
		return "Home unavailable", "The Home tab has been turned off for your account."
	case permCreateUse:
		if allowed {
			return "Create unlocked", "You can now use the Create tab."
		}
		return "Create unavailable", "The Create tab has been turned off for your account."
	case permPostCreate:
		if allowed {
			return "Posting unlocked", "You can now create and upload posts."
		}
		return "Posting unavailable", "Creating posts has been turned off for your account."
	case permInboxView:
		if allowed {
			return "Inbox unlocked", "The Inbox tab is now available in the app."
		}
		return "Inbox unavailable", "The Inbox tab has been turned off for your account."
	case permLiveView:
		if allowed {
			return "Live unlocked", "You can now see and watch Live in the app."
		}
		return "Live unavailable", "Watching Live has been turned off for your account."
	case permGoLive:
		if allowed {
			return "Go Live unlocked", "You can now start your own live broadcasts."
		}
		return "Go Live unavailable", "Starting a live broadcast has been turned off for your account."
	case permChatUse:
		if allowed {
			return "Chat unlocked", "You can now use chat and direct messages."
		}
		return "Chat unavailable", "Chat and direct messages have been turned off for your account."
	case permCapture:
		if allowed {
			return "Screen capture enabled", "You can now take screenshots and record your screen in the app."
		}
		return "Screen capture disabled", "Taking screenshots and recording the screen has been turned off for your account."
	}
	return "", ""
}
