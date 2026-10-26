package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const (
	maxPushTitle = 80
	maxPushBody  = 240
	maxPushUsers = 2000
	maxPushRoles = 40
)

func (h *handlers) adminPushJobsList(w http.ResponseWriter, r *http.Request, _ principal) {
	after, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after_id")), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	list, err := h.store.ListAdminPushJobs(r.Context(), after, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	payload := map[string]any{"items": list}
	if len(list) >= limit {
		payload["next_cursor"] = strconv.FormatInt(list[len(list)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", payload)
}

func (h *handlers) adminPushJobGet(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.store.GetAdminPushJob(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "No such notification."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", job)
}

func (h *handlers) adminPushRecipients(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	statusName := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	st := store.PushRcptPending
	switch statusName {
	case "", "pending":
		st = store.PushRcptPending
	case "sent":
		st = store.PushRcptSent
	case "failed":
		st = store.PushRcptFailed
	case "skipped":
		st = store.PushRcptSkipped
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "status must be pending, sent, failed, or skipped."))
		return
	}
	after, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after_id")), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.store.ListAdminPushRecipients(r.Context(), id, st, after, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	payload := map[string]any{"items": list}
	if len(list) > 0 {
		payload["next_cursor"] = strconv.FormatInt(list[len(list)-1].ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", payload)
}

type pushAudienceReq struct {
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Audience string   `json:"audience"`
	Delivery string   `json:"delivery"` // push | inbox | both (default push)
	UserIDs  []string `json:"user_ids"`
	RoleIDs  []int16  `json:"role_ids"`
}

func parsePushAudience(w http.ResponseWriter, r *http.Request) (title, body, audience string, channels int16, userIDs []int64, roleIDs []int16, ok bool) {
	var req pushAudienceReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return "", "", "", 0, nil, nil, false
	}
	title = strings.TrimSpace(req.Title)
	body = strings.TrimSpace(req.Body)
	audience = strings.ToLower(strings.TrimSpace(req.Audience))
	if title == "" || len(title) > maxPushTitle {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_title", "Title must be 1–80 characters."))
		return "", "", "", 0, nil, nil, false
	}
	if body == "" || len(body) > maxPushBody {
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_body", "Message must be 1–240 characters."))
		return "", "", "", 0, nil, nil, false
	}
	switch strings.ToLower(strings.TrimSpace(req.Delivery)) {
	case "", "push":
		channels = store.PushChannelPush
	case "inbox":
		channels = store.PushChannelInbox
	case "both":
		channels = store.PushChannelPush | store.PushChannelInbox
	default:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_delivery", "Choose push, inbox, or both."))
		return "", "", "", 0, nil, nil, false
	}
	switch audience {
	case "all", "users", "roles":
	default:
		httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_audience", "Choose all users, selected users, or selected roles."))
		return "", "", "", 0, nil, nil, false
	}
	if audience == "users" {
		if len(req.UserIDs) == 0 || len(req.UserIDs) > maxPushUsers {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_users", "Pick between 1 and 2000 people."))
			return "", "", "", 0, nil, nil, false
		}
		seen := make(map[int64]struct{}, len(req.UserIDs))
		for _, raw := range req.UserIDs {
			id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if err != nil || id < 1 {
				httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_users", "Pick valid accounts."))
				return "", "", "", 0, nil, nil, false
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			userIDs = append(userIDs, id)
		}
	}
	if audience == "roles" {
		if len(req.RoleIDs) == 0 || len(req.RoleIDs) > maxPushRoles {
			httpx.WriteError(w, httpx.E(http.StatusUnprocessableEntity, "invalid_roles", "Pick between 1 and 40 roles."))
			return "", "", "", 0, nil, nil, false
		}
		roleIDs = req.RoleIDs
	}
	return title, body, audience, channels, userIDs, roleIDs, true
}

func (h *handlers) adminPushPreview(w http.ResponseWriter, r *http.Request, _ principal) {
	title, body, audience, _, userIDs, roleIDs, ok := parsePushAudience(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var (
		count int
		list  []store.AdminPushPerson
		err   error
	)
	switch audience {
	case "all":
		count, err = h.store.CountAdminPushPreviewAll(ctx)
		if err == nil {
			list, err = h.store.PreviewAdminPushAll(ctx, 40)
		}
	case "users":
		count, err = h.store.CountAdminPushUsers(ctx, userIDs)
		if err == nil {
			list, err = h.store.PreviewAdminPushUsers(ctx, userIDs, 40)
		}
	case "roles":
		count, err = h.store.CountAdminPushRoles(ctx, roleIDs)
		if err == nil {
			list, err = h.store.PreviewAdminPushRoles(ctx, roleIDs, 40)
		}
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"title": title, "body": body, "audience": audience,
		"count": count, "items": list,
	})
}

func (h *handlers) adminPushCreate(w http.ResponseWriter, r *http.Request, p principal) {
	title, body, audience, channels, userIDs, roleIDs, ok := parsePushAudience(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	busy, err := h.store.HasActiveAdminPushJob(ctx)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if busy {
		httpx.WriteError(w, httpx.E(http.StatusConflict, "push_busy", "A notification is already sending. Wait until it finishes."))
		return
	}
	id := h.ids()
	if err := h.store.CreateAdminPushJob(ctx, id, p.UserID, title, body, audience, channels); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var n int
	switch audience {
	case "all":
		n, err = h.store.InsertAdminPushRecipientsAll(ctx, id)
	case "users":
		n, err = h.store.InsertAdminPushRecipientsUsers(ctx, id, userIDs)
	case "roles":
		n, err = h.store.InsertAdminPushRecipientsRoles(ctx, id, roleIDs)
	}
	if err != nil {
		_ = h.store.FinishAdminPushJob(ctx, id, false)
		httpx.WriteError(w, err)
		return
	}
	_ = h.store.SetAdminPushJobTotal(ctx, id, n)
	if n == 0 {
		_ = h.store.FinishAdminPushJob(ctx, id, true)
	} else if err := h.store.QueueAdminPushJob(ctx, id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	job, err := h.store.GetAdminPushJob(ctx, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Sending.", job)
}
