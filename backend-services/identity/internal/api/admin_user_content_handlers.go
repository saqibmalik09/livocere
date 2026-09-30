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
