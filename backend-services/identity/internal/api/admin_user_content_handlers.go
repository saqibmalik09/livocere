package api

import (
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

func (h *handlers) adminUserPosts(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Posts are not available."))
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	var kind int16
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("kind"))) {
	case "video":
		kind = store.PostVideo
	case "photo":
		kind = store.PostPhoto
	case "text":
		kind = store.PostText
	}
	// Viewer = author so the console sees every visibility and processing state.
	items, next, err := h.media.UserPosts(r.Context(), id, id, before, queryLimit(r, 24, 50), kind)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}

func pathPostID(r *http.Request) (int64, error) {
	raw := r.PathValue("pid")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_id", "That post id is not valid.")
	}
	return id, nil
}

func (h *handlers) adminUserPostRestrict(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Posts are not available."))
		return
	}
	authorID, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	postID, err := pathPostID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Restricted *bool `json:"restricted"`
	}
	if r.ContentLength > 0 {
		if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	restricted := true
	if req.Restricted != nil {
		restricted = *req.Restricted
	}
	view, err := h.media.AdminSetRestricted(r.Context(), authorID, postID, restricted)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	msg := "Restricted. Only the author can see this."
	if !restricted {
		msg = "Unrestricted. Others can see this again."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, map[string]any{"post": view})
}

func (h *handlers) adminUserPostDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.media == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Posts are not available."))
		return
	}
	authorID, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	postID, err := pathPostID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.media.AdminDelete(r.Context(), authorID, postID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Deleted.", map[string]any{"post_id": strconv.FormatInt(postID, 10)})
}

func (h *handlers) adminUserFollowers(w http.ResponseWriter, r *http.Request, p principal) {
	h.adminUserFollowList(w, r, p, true)
}

func (h *handlers) adminUserFollowing(w http.ResponseWriter, r *http.Request, p principal) {
	h.adminUserFollowList(w, r, p, false)
}

func (h *handlers) adminUserFollowList(w http.ResponseWriter, r *http.Request, p principal, followers bool) {
	if h.profile == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "People are not available."))
		return
	}
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	limit := queryLimit(r, 40, 50)
	cursor := r.URL.Query().Get("cursor")
	var (
		items any
		next  string
	)
	if followers {
		items, next, err = h.profile.Followers(r.Context(), p.UserID, id, cursor, limit)
	} else {
		items, next, err = h.profile.Following(r.Context(), p.UserID, id, cursor, limit)
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", items, next)
}
