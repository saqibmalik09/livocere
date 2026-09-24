package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/profile"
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

func (h *handlers) adminUserBan(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	if strings.TrimSpace(req.Reason) == "" {
		req.Reason = "Banned by admin"
	}
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	if err := h.store.CreateBan(r.Context(), h.ids(), store.BanUser, store.UserBanKey(id), req.Reason, nil, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	_ = h.store.SetUserState(r.Context(), id, store.UserBanned)
	_ = h.store.RevokeAllSessions(r.Context(), id)
	httpx.WriteJSON(w, http.StatusOK, "User banned.", map[string]any{"banned": true, "user_id": strconv.FormatInt(id, 10)})
}

func (h *handlers) adminUserUnban(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	_ = h.store.LiftBan(r.Context(), store.BanUser, store.UserBanKey(id))
	if err := h.store.SetUserState(r.Context(), id, store.UserActive); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "User unbanned.", map[string]any{"banned": false, "user_id": strconv.FormatInt(id, 10)})
}

func (h *handlers) adminUserScreenshots(w http.ResponseWriter, r *http.Request, _ principal) {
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
	if err := h.store.SetAllowScreenshots(r.Context(), id, req.Allow); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "user_not_found", "No such account."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Screenshot setting saved.", map[string]any{
		"user_id": strconv.FormatInt(id, 10), "allow_screenshots": req.Allow,
	})
}

func (h *handlers) adminUserWallet(w http.ResponseWriter, r *http.Request, _ principal) {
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
	balance, err := h.profile.Move(r.Context(), profile.EntryInput{
		UserID: id, Kind: store.WalletAdjust,
		Coins: req.Coins, Diamonds: req.Diamonds, Beans: req.Beans, Ref: ref,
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
		Reason string `json:"reason"`
	}
	_ = httpx.ReadJSON(w, r, &req, maxBody)
	if strings.TrimSpace(req.Reason) == "" {
		req.Reason = "Device banned by admin"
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
	if err := h.store.CreateBan(r.Context(), h.ids(), store.BanDevice, key, req.Reason, nil, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Device banned.", map[string]any{"banned": true, "device_id": strconv.FormatInt(id, 10)})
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
