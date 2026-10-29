package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func (h *handlers) adminAccountsSearch(w http.ResponseWriter, r *http.Request, _ principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		httpx.WriteList(w, "OK", []store.AdminSearchHit{}, "")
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
	httpx.WriteList(w, "OK", hits, "")
}

// adminUserGhost: POST /v1/admin/users/{id}/ghost {"on": bool} — grant or
// revoke ghost mode. The flag is written to the store and the live service's
// in-memory set is updated in-process, so the very next join is already
// invisible (or visible again). Normal accounts are untouched by any of it.
func (h *handlers) adminUserGhost(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.SetUserGhost(r.Context(), id, req.On); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.live != nil {
		h.live.SetGhost(id, req.On)
	}
	msg := "Ghost mode revoked."
	if req.On {
		msg = "Ghost mode granted."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]bool{"ghost": req.On})
}

func (h *handlers) adminUserBan(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason          string `json:"reason"`
		DurationMinutes int    `json:"duration_minutes"` // 0 = permanent
		Permanent       *bool  `json:"permanent"`
		// kind: account (default) | go_live | join_live
		Kind string `json:"kind"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	out, label, err := h.applyUserBan(r.Context(), p.UserID, id, req.Kind, req.Reason, req.DurationMinutes, req.Permanent)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, label+" applied.", out)
}

// applyUserBan is the one write path for restricting an account, shared by the
// dashboard admin routes and the in-app moderation screen: ban row (retrying a
// rare id collision), state flip + session kill for permanent account bans,
// and ending/evicting live presence for live restrictions.
func (h *handlers) applyUserBan(
	ctx context.Context, actorID, userID int64, kind, reason string, minutes int, permanent *bool,
) (map[string]any, string, error) {
	if strings.TrimSpace(reason) == "" {
		reason = "Banned by admin"
	}
	until, err := banUntil(minutes, permanent)
	if err != nil {
		return nil, "", err
	}
	if h.ids == nil {
		return nil, "", httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready.")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "account"
	}
	banType, label, err := banKindType(kind)
	if err != nil {
		return nil, "", err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		banID := h.ids()
		lastErr = h.store.CreateBan(ctx, banID, banType, store.UserBanKey(userID), reason, until, actorID)
		if lastErr == nil {
			break
		}
		// Primary-key collision on ban id (rare under clock skew) — try a fresh id.
		if _, dup := store.UniqueViolation(lastErr); !dup {
			break
		}
	}
	if lastErr != nil {
		slog.Error("user ban", "user_id", userID, "kind", kind, "err", lastErr)
		return nil, "", httpx.E(http.StatusInternalServerError, "ban_failed",
			"Could not apply this restriction: "+lastErr.Error())
	}
	switch banType {
	case store.BanUser:
		if until == nil {
			_ = h.store.SetUserState(ctx, userID, store.UserBanned)
		}
		_ = h.store.RevokeAllSessions(ctx, userID)
		h.kickSession(ctx, userID, "account_banned", reason)
	case store.BanGoLive:
		if h.live != nil {
			h.live.EndByHost(ctx, userID, "live_restricted")
		}
	case store.BanJoinLive:
		if h.live != nil {
			h.live.EvictViewerEverywhere(userID, "live_join_restricted")
		}
	}
	out := map[string]any{
		"banned": true, "kind": kind, "label": label,
		"user_id": strconv.FormatInt(userID, 10), "permanent": until == nil,
	}
	if until != nil {
		out["until"] = until.UTC().Format(time.RFC3339)
	}
	return out, label, nil
}

// liftUserBan removes one restriction kind, restoring account state for
// account bans. Shared by the admin unban route and in-app unblock.
func (h *handlers) liftUserBan(ctx context.Context, userID int64, kind string) (map[string]any, string, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "account"
	}
	banType, label, err := banKindType(kind)
	if err != nil {
		return nil, "", err
	}
	_ = h.store.LiftBan(ctx, banType, store.UserBanKey(userID))
	if banType == store.BanUser {
		if err := h.store.SetUserState(ctx, userID, store.UserActive); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				return nil, "", httpx.E(http.StatusNotFound, "user_not_found", "No such account.")
			}
			return nil, "", err
		}
	}
	return map[string]any{
		"banned": false, "kind": kind, "user_id": strconv.FormatInt(userID, 10),
	}, label, nil
}

func banKindType(kind string) (int16, string, error) {
	switch kind {
	case "account":
		return store.BanUser, "Account ban", nil
	case "go_live":
		return store.BanGoLive, "Go-live restriction", nil
	case "join_live":
		return store.BanJoinLive, "Join-live restriction", nil
	case "post":
		return store.BanPost, "Posting restriction", nil
	default:
		return 0, "", httpx.E(http.StatusBadRequest, "invalid_kind",
			"kind must be account, go_live, join_live, or post.")
	}
}

// kickSession ends one account's session right now on every surface it can
// reach: the live hub for a device connected to the stream this instant, and
// an FCM data push for one that is backgrounded or killed — the hub alone
// never redelivers a ban dropped while nobody was listening.
func (h *handlers) kickSession(ctx context.Context, userID int64, reason, message string) {
	if userID == 0 {
		return
	}
	if h.hub != nil {
		h.hub.Publish(userID, live.Event{
			Kind: live.KindSessionEnd,
			Rev:  time.Now().UnixMilli(),
			Data: map[string]any{"reason": reason, "message": message},
		})
	}
	if h.push != nil {
		h.push.Notify(ctx, []int64{userID}, push.Note{
			Category: push.CatAccount,
			Title:    "You were signed out",
			Body:     message,
			Dest:     "session_end",
			To:       userID,
		})
	}
}

func (h *handlers) adminUserUnban(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Kind string `json:"kind"` // account (default) | go_live | join_live
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	out, label, err := h.liftUserBan(r.Context(), id, req.Kind)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, label+" removed.", out)
}

// adminUserScreenshots is the legacy dashboard toggle. It now writes through
// the permission engine (direct allow / deny on screen.capture) so the app's
// FLAG_SECURE gate and the old profiles.allow_screenshots flag stay in step.
func (h *handlers) adminUserScreenshots(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Allow bool `json:"allow"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	mode := "revoke"
	if req.Allow {
		mode = "allow"
	}
	if err := h.setCaptureOverride(r.Context(), p.UserID, id, mode); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.pushAccessChanged(id)
	httpx.WriteJSON(w, http.StatusOK, "Screenshot setting saved.", map[string]any{
		"user_id": strconv.FormatInt(id, 10), "allow_screenshots": req.Allow,
	})
}

func (h *handlers) adminUserWallet(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Coins    int64  `json:"coins"`
		Diamonds int64  `json:"diamonds"`
		Beans    int64  `json:"beans"`
		Ref      string `json:"ref"`
		Note     string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Coins == 0 && req.Diamonds == 0 && req.Beans == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "empty_adjust", "Enter coins, diamonds, or beans to add."))
		return
	}
	ref := strings.TrimSpace(req.Ref)
	if ref == "" {
		ref = "admin-adj-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + strconv.FormatInt(id, 10)
	}
	if len(ref) > 80 {
		ref = ref[:80]
	}
	note := strings.TrimSpace(req.Note)
	if note == "" {
		note = "Admin adjustment"
	} else {
		note = "Admin: " + note
	}
	balance, err := h.profile.Move(r.Context(), profile.EntryInput{
		UserID: id, Kind: store.WalletAdjust,
		Coins: req.Coins, Diamonds: req.Diamonds, Beans: req.Beans, Ref: ref,
		ActorID: p.UserID, Note: note,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Balance updated.", map[string]any{"balance": balance})
}

func (h *handlers) adminUserDevices(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	list, err := h.store.ListUserDevices(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Never expose full device hash to the client in list payload beyond prefix;
	// ban ops use device_id server-side.
	safe := make([]map[string]any, 0, len(list))
	for _, d := range list {
		safe = append(safe, map[string]any{
			"device_id":      strconv.FormatInt(d.DeviceID, 10),
			"platform":       d.Platform,
			"model":          d.Model,
			"key_hash_prefix": d.KeyHashPref,
			"account_count":  d.AccountCount,
			"banned":         d.Banned,
			"last_seen":      d.LastSeen,
		})
	}
	httpx.WriteList(w, "OK", safe, "")
}

func (h *handlers) adminDeviceUsers(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	list, err := h.store.ListDeviceUsers(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

func (h *handlers) adminDeviceBan(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason          string `json:"reason"`
		DurationMinutes int    `json:"duration_minutes"`
		Permanent       *bool  `json:"permanent"`
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	if strings.TrimSpace(req.Reason) == "" {
		req.Reason = "Device banned by admin"
	}
	until, err := banUntil(req.DurationMinutes, req.Permanent)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	key, err := h.store.GetDeviceKey(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Device not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	if err := h.store.CreateBan(r.Context(), h.ids(), store.BanDevice, key, req.Reason, until, p.UserID); err != nil {
		slog.Error("admin device ban", "device_id", id, "err", err)
		httpx.WriteError(w, httpx.E(http.StatusInternalServerError, "ban_failed",
			"Could not ban this device: "+err.Error()))
		return
	}
	// Kick every account currently signed in on this device.
	if users, err := h.store.ListDeviceUsers(r.Context(), id); err == nil {
		for _, u := range users {
			_ = h.store.RevokeAllSessions(r.Context(), u.ID)
			h.kickSession(r.Context(), u.ID, "device_banned", req.Reason)
		}
	}
	out := map[string]any{"banned": true, "device_id": strconv.FormatInt(id, 10), "permanent": until == nil}
	if until != nil {
		out["until"] = until.UTC().Format(time.RFC3339)
	}
	httpx.WriteJSON(w, http.StatusOK, "Device banned.", out)
}

func (h *handlers) adminDeviceUnban(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	key, err := h.store.GetDeviceKey(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Device not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	_ = h.store.LiftBan(r.Context(), store.BanDevice, key)
	httpx.WriteJSON(w, http.StatusOK, "Device unbanned.", map[string]any{"banned": false, "device_id": strconv.FormatInt(id, 10)})
}

// banUntil turns duration_minutes into an expiry. Permanent when minutes≤0 or
// permanent=true. Caps at one year so a typo cannot lock someone out forever
// under a "temporary" label.
func banUntil(minutes int, permanent *bool) (*time.Time, error) {
	if permanent != nil && *permanent {
		return nil, nil
	}
	if minutes <= 0 {
		return nil, nil
	}
	const maxMin = 365 * 24 * 60
	if minutes > maxMin {
		return nil, httpx.E(http.StatusBadRequest, "duration_too_long", "Temporary bans cannot exceed 365 days.")
	}
	t := time.Now().UTC().Add(time.Duration(minutes) * time.Minute)
	return &t, nil
}

func banRowJSON(r store.AdminBanRow) map[string]any {
	out := map[string]any{
		"id":               strconv.FormatInt(r.ID, 10),
		"subject_type":     r.SubjectType,
		"reason":           r.Reason,
		"permanent":        r.Until == nil,
		"created_at":       r.CreatedAt.UTC().Format(time.RFC3339),
		"created_by":       strconv.FormatInt(r.CreatedBy, 10),
		"creator_username": r.CreatorUsername,
	}
	if r.Until != nil {
		out["until"] = r.Until.UTC().Format(time.RFC3339)
	}
	if r.UserID != 0 {
		out["user_id"] = strconv.FormatInt(r.UserID, 10)
		out["username"] = r.Username
		out["full_name"] = r.FullName
		out["avatar_url"] = r.AvatarURL
	}
	if r.DeviceID != 0 || r.SubjectType == store.BanDevice {
		out["device_id"] = strconv.FormatInt(r.DeviceID, 10)
		out["platform"] = r.Platform
		out["model"] = r.DeviceModel
		out["key_hash_prefix"] = r.KeyHashPref
		out["account_count"] = r.AccountCount
	}
	return out
}

func hostBlockJSON(r store.AdminHostBlockRow) map[string]any {
	return map[string]any{
		"host_id":       strconv.FormatInt(r.HostID, 10),
		"host_username": r.HostUsername,
		"host_name":     r.HostName,
		"user_id":       strconv.FormatInt(r.UserID, 10),
		"username":      r.Username,
		"full_name":     r.FullName,
		"avatar_url":    r.AvatarURL,
		"by_user_id":    strconv.FormatInt(r.ByUserID, 10),
		"by_username":   r.ByUsername,
		"until":         r.UntilAt.UTC().Format(time.RFC3339),
		"created_at":    r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func (h *handlers) adminAccountBansList(w http.ResponseWriter, r *http.Request, _ principal) {
	h.writeTypedBanList(w, r, store.BanUser)
}

func (h *handlers) adminGoLiveBansList(w http.ResponseWriter, r *http.Request, _ principal) {
	h.writeTypedBanList(w, r, store.BanGoLive)
}

func (h *handlers) adminJoinLiveBansList(w http.ResponseWriter, r *http.Request, _ principal) {
	h.writeTypedBanList(w, r, store.BanJoinLive)
}

func (h *handlers) adminPostBansList(w http.ResponseWriter, r *http.Request, _ principal) {
	h.writeTypedBanList(w, r, store.BanPost)
}

func (h *handlers) writeTypedBanList(w http.ResponseWriter, r *http.Request, subjectType int16) {
	items, next, err := h.store.ListActiveTypedBans(r.Context(), subjectType, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, banRowJSON(it))
	}
	httpx.WriteList(w, "OK", out, next)
}

func (h *handlers) adminDeviceBansList(w http.ResponseWriter, r *http.Request, _ principal) {
	items, next, err := h.store.ListActiveDeviceBans(r.Context(), r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, banRowJSON(it))
	}
	httpx.WriteList(w, "OK", out, next)
}

func (h *handlers) adminHostBlocksList(w http.ResponseWriter, r *http.Request, _ principal) {
	hostID, err := h.resolveUserFilter(r.Context(), r.URL.Query().Get("host"), r.URL.Query().Get("host_id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, err := h.resolveUserFilter(r.Context(), r.URL.Query().Get("user"), r.URL.Query().Get("user_id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, next, err := h.store.ListActiveHostBlocks(r.Context(), hostID, userID, r.URL.Query().Get("cursor"), queryLimit(r, 30, 50))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, hostBlockJSON(it))
	}
	httpx.WriteList(w, "OK", out, next)
}

// resolveUserFilter prefers username (?host= / ?user=). Numeric id params stay
// as a fallback for deep links, but the dashboard only sends usernames.
func (h *handlers) resolveUserFilter(ctx context.Context, username, rawID string) (int64, error) {
	username = strings.TrimSpace(username)
	if username != "" {
		id, err := h.store.UserIDByUsername(ctx, username)
		if err != nil {
			return 0, err
		}
		if id == 0 {
			return 0, httpx.E(http.StatusBadRequest, "user_not_found",
				"No account matches @"+strings.TrimPrefix(strings.ToLower(username), "@")+".")
		}
		return id, nil
	}
	rawID = strings.TrimSpace(rawID)
	if rawID == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id < 0 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "That user filter is not valid.")
	}
	return id, nil
}

// adminHostBlockClear lets an admin lift a host/moderator live block.
func (h *handlers) adminHostBlockClear(w http.ResponseWriter, r *http.Request, _ principal) {
	var req struct {
		HostID string `json:"host_id"`
		UserID string `json:"user_id"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	hostID, err1 := strconv.ParseInt(strings.TrimSpace(req.HostID), 10, 64)
	userID, err2 := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	if err1 != nil || err2 != nil || hostID <= 0 || userID <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_ids", "host_id and user_id are required."))
		return
	}
	if err := h.store.ClearLiveBan(r.Context(), hostID, userID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Host block removed.", map[string]any{
		"host_id": req.HostID, "user_id": req.UserID, "blocked": false,
	})
}

// adminUserRestrictions is the per-account panel: active account ban plus
// host blocks involving this user (as target or as host).
// Always answers 200 with best-effort fields so a single missing table/column
// cannot blank the whole moderation UI.
func (h *handlers) adminUserRestrictions(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	out := map[string]any{
		"account_ban":         nil,
		"go_live_ban":         nil,
		"join_live_ban":       nil,
		"post_ban":            nil,
		"blocked_from_lives":  []map[string]any{},
		"host_blocks_by_user": []map[string]any{},
	}

	if ban, hasBan, err := h.store.ActiveUserBan(r.Context(), id); err != nil {
		slog.Error("admin restrictions account_ban", "user_id", id, "err", err)
	} else if hasBan {
		ban.UserID = id
		out["account_ban"] = banRowJSON(ban)
	}

	if reason, until, ok, err := h.store.ActiveBanOfType(r.Context(), store.BanGoLive, id); err != nil {
		slog.Error("admin restrictions go_live", "user_id", id, "err", err)
	} else if ok {
		out["go_live_ban"] = banStatusJSON(reason, until)
	}

	if reason, until, ok, err := h.store.ActiveBanOfType(r.Context(), store.BanJoinLive, id); err != nil {
		slog.Error("admin restrictions join_live", "user_id", id, "err", err)
	} else if ok {
		out["join_live_ban"] = banStatusJSON(reason, until)
	}

	if reason, until, ok, err := h.store.ActiveBanOfType(r.Context(), store.BanPost, id); err != nil {
		slog.Error("admin restrictions post", "user_id", id, "err", err)
	} else if ok {
		out["post_ban"] = banStatusJSON(reason, until)
	}

	if asTarget, _, err := h.store.ListActiveHostBlocks(r.Context(), 0, id, "", 50); err != nil {
		slog.Warn("admin restrictions host blocks as target", "user_id", id, "err", err)
	} else {
		targets := make([]map[string]any, 0, len(asTarget))
		for _, it := range asTarget {
			targets = append(targets, hostBlockJSON(it))
		}
		out["blocked_from_lives"] = targets
	}
	if asHost, _, err := h.store.ListActiveHostBlocks(r.Context(), id, 0, "", 50); err != nil {
		slog.Warn("admin restrictions host blocks as host", "user_id", id, "err", err)
	} else {
		hosted := make([]map[string]any, 0, len(asHost))
		for _, it := range asHost {
			hosted = append(hosted, hostBlockJSON(it))
		}
		out["host_blocks_by_user"] = hosted
	}

	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func banStatusJSON(reason string, until *time.Time) map[string]any {
	m := map[string]any{"reason": reason, "permanent": until == nil}
	if until != nil {
		m["until"] = until.UTC().Format(time.RFC3339)
	}
	return m
}
