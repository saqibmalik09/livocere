package api

// In-app moderation: a person whose role carries mod.app_users (or
// screen.capture.manage) searches an account from the app or dashboard and
// acts on it — allow / revoke screen capture, disable the mic, send a warning,
// block / unblock. Only administrator roles hold these permissions by default;
// they are data, so any role can be given them from the Roles screen, and a
// single account can be delegated with a direct grant.
//
// Capture and mic ride the permission engine itself: a direct ALLOW opens
// screen capture for one account even when its role does not, a direct DENY
// revokes it even when the role allows, and clearing the override falls back
// to the role. voice.mic sits on the default User role, so a direct deny is
// what "mic disabled" means. Every change invalidates the grants cache, tells
// the person via inbox notice + push, and publishes a KindAccess event so
// their app re-reads /v1/auth/me and flips FLAG_SECURE / mic gates live.

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/auth"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const (
	permCapture       = "screen.capture"
	permCaptureManage = "screen.capture.manage"
	permModApp        = "mod.app_users"
	permMic           = "voice.mic"
	permLiveView      = "live.view"
	permGoLive        = "live.go_live"
	permChatUse       = "chat.use"
	permManageFeature = "access.manage_features"
	permHomeView      = "home.view"
	permCreateUse     = "create.use"
	permPostCreate    = "post.create"
	permInboxView     = "inbox.view"
)

// liveReach gates reads and joins on a specific room: watching Live, or owning
// a broadcast. A role granted only Go Live can still operate its own room.
var liveReach = []string{permLiveView, permGoLive}

// pushAccessChanged tells every open session of this account that its grants
// moved, so gates (FLAG_SECURE, mic buttons) update without an app restart.
func (h *handlers) pushAccessChanged(userID int64) {
	if h.hub == nil || userID == 0 {
		return
	}
	h.hub.Publish(userID, live.Event{Kind: live.KindAccess, Rev: time.Now().UnixMilli()})
}

// modHitJSON is the app-safe slice of an admin search hit: no wallet balances,
// no ban reasons beyond the flag — moderation needs identity, not finance.
func modHitJSON(hit store.AdminSearchHit) map[string]any {
	return map[string]any{
		"id":         strconv.FormatInt(hit.ID, 10),
		"username":   hit.Username,
		"full_name":  hit.FullName,
		"avatar_url": hit.AvatarURL,
		"state":      hit.State,
		"banned":     hit.Banned,
	}
}

// modUserSearch finds accounts by id, username or name for the moderation
// screen. Gate: mod.app_users or screen.capture.manage.
func (h *handlers) modUserSearch(w http.ResponseWriter, r *http.Request, _ principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		httpx.WriteList(w, "OK", []map[string]any{}, "")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ids, err := h.store.SearchAdminAccounts(r.Context(), q, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	hits, err := h.store.LoadAdminSearchHits(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		out = append(out, modHitJSON(hit))
	}
	httpx.WriteList(w, "OK", out, "")
}

// modUserGet is one account's moderation card: identity, effective capture /
// mic state, the direct capture override if any, and the active account ban.
func (h *handlers) modUserGet(w http.ResponseWriter, r *http.Request, _ principal) {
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
	out := modHitJSON(hits[0])

	grants, err := h.svc.Grants().For(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out["can_capture"] = grants.CanSlug(permCapture, store.ScopeGlobal, 0)
	out["mic_disabled"] = !grants.CanSlug(permMic, store.ScopeGlobal, 0)

	// The direct override, so the UI can say "allowed by override" vs "role".
	out["capture_override"] = "inherit"
	if direct, err := h.store.UserDirectPermissions(r.Context(), id); err == nil {
		ref := h.svc.RefData()
		for _, d := range direct {
			if ref.PermissionSlug(d.PermissionID) != permCapture || d.ScopeType != store.ScopeGlobal {
				continue
			}
			if d.Allow {
				out["capture_override"] = "allow"
			} else {
				out["capture_override"] = "deny"
			}
		}
	}

	if ban, hasBan, err := h.store.ActiveUserBan(r.Context(), id); err == nil && hasBan {
		ban.UserID = id
		out["account_ban"] = banRowJSON(ban)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// setFeatureOverride writes one direct permission row for one account: allow
// opens the feature even when the role does not, revoke (a deny) closes it
// even when the role allows, inherit drops the override so the role decides.
// Shared by the capture route, the legacy dashboard PATCH and the Feature
// access screen.
func (h *handlers) setFeatureOverride(ctx context.Context, actorID, userID int64, slug, mode string) error {
	in := auth.PermissionGrantInput{
		UserID: userID, PermissionSlug: slug,
		ScopeType: store.ScopeGlobal, ActorID: actorID,
	}
	switch mode {
	case "allow":
		in.Allow = true
	case "revoke", "deny":
		in.Allow = false
	case "inherit", "clear":
		in.Clear = true
	default:
		return httpx.E(http.StatusBadRequest, "invalid_mode", "mode must be allow, revoke, or inherit.")
	}
	if err := h.svc.SetUserPermission(ctx, in); err != nil {
		return err
	}
	// Keep the legacy profile flag roughly in step for the old Accounts list;
	// inherit leaves it alone (the role decides, the flag cannot say that).
	if slug == permCapture && (mode == "allow" || mode == "revoke" || mode == "deny") {
		_ = h.store.SetAllowScreenshots(ctx, userID, mode == "allow")
	}
	return nil
}

func (h *handlers) setCaptureOverride(ctx context.Context, actorID, userID int64, mode string) error {
	return h.setFeatureOverride(ctx, actorID, userID, permCapture, mode)
}

// modUserCapture: POST {"mode": "allow"|"revoke"|"inherit"}.
// Gate: screen.capture.manage.
func (h *handlers) modUserCapture(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Mode string `json:"mode"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if err := h.setCaptureOverride(r.Context(), p.UserID, id, mode); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var msg, title, body string
	switch mode {
	case "allow":
		msg = "Screen capture allowed."
		title, body = "Screen capture enabled", "You can now take screenshots and record your screen in the app."
	case "inherit", "clear":
		msg = "Override removed; the account's role decides."
	default:
		msg = "Screen capture revoked."
		title, body = "Screen capture disabled", "Taking screenshots and recording the screen has been turned off for your account."
	}
	if title != "" && h.media != nil {
		h.media.NotifyModeration(r.Context(), id, "moderation_capture", title, body)
	}
	h.pushAccessChanged(id)
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"user_id": strconv.FormatInt(id, 10), "mode": mode,
	})
}

// modUserMic: POST {"disabled": bool, "reason": "..."}. Disabling writes a
// direct deny on voice.mic — the role grant stays, the deny outranks it — so
// the person cannot open a mic in lives or calls until it is lifted.
// Gate: mod.app_users.
func (h *handlers) modUserMic(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if id == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "self_target", "You cannot moderate your own account."))
		return
	}
	var req struct {
		Disabled bool   `json:"disabled"`
		Reason   string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	in := auth.PermissionGrantInput{
		UserID: id, PermissionSlug: permMic,
		ScopeType: store.ScopeGlobal, ActorID: p.UserID,
	}
	if req.Disabled {
		in.Allow = false
	} else {
		in.Clear = true // fall back to the role grant everyone has
	}
	if err := h.svc.SetUserPermission(r.Context(), in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.media != nil {
		if req.Disabled {
			body := "A moderator has disabled your microphone. You cannot speak in lives or calls."
			if reason := strings.TrimSpace(req.Reason); reason != "" {
				body += " Reason: " + reason
			}
			h.media.NotifyModeration(r.Context(), id, "moderation_mic", "Microphone disabled", body)
		} else {
			h.media.NotifyModeration(r.Context(), id, "moderation_mic", "Microphone enabled",
				"Your microphone has been re-enabled. You can speak in lives and calls again.")
		}
	}
	h.pushAccessChanged(id)
	msg := "Microphone enabled."
	if req.Disabled {
		msg = "Microphone disabled."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{
		"user_id": strconv.FormatInt(id, 10), "mic_disabled": req.Disabled,
	})
}

// modUserWarn: POST {"reason": "..."} — an inbox notice + push with the
// reason. Gate: mod.app_users.
func (h *handlers) modUserWarn(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "reason_required", "Say why this person is being warned."))
		return
	}
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Notices are not available right now."))
		return
	}
	h.media.NotifyModeration(r.Context(), id, "moderation_warning", "Warning from moderators", reason)
	slog.Info("mod warning", "user_id", id, "by", p.UserID, "reason", reason)
	httpx.WriteJSON(w, http.StatusOK, "Warning sent.", map[string]any{
		"user_id": strconv.FormatInt(id, 10), "warned": true,
	})
}

// modUserBlock: POST {"reason", "duration_minutes", "permanent"} — the same
// account ban the dashboard applies, from the app. Gate: mod.app_users.
func (h *handlers) modUserBlock(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if id == p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "self_target", "You cannot block your own account."))
		return
	}
	var req struct {
		Reason          string `json:"reason"`
		DurationMinutes int    `json:"duration_minutes"`
		Permanent       *bool  `json:"permanent"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, label, err := h.applyUserBan(r.Context(), p.UserID, id, "account", req.Reason, req.DurationMinutes, req.Permanent)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, label+" applied.", out)
}

// modUserUnblock lifts the account ban. Gate: mod.app_users.
func (h *handlers) modUserUnblock(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, label, err := h.liftUserBan(r.Context(), id, "account")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, label+" removed.", out)
}

// micAllowed is checked wherever a microphone opens: starting or accepting a
// call, going live, taking an audio seat, unmuting on stage, joining as guest.
// voice.mic sits on the default role, so this is only false after a direct
// moderator deny.
func micAllowed(p principal) bool {
	return p.Grants.CanSlug(permMic, store.ScopeGlobal, 0)
}

func micDisabledError() *httpx.Error {
	return httpx.E(http.StatusForbidden, "mic_disabled",
		"Your microphone has been disabled by moderators.")
}
