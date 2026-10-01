package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

var publicUsernameRe = regexp.MustCompile(`^[a-zA-Z0-9._]{3,30}$`)

// publicProfile: GET /v1/public/profile/{username} — enough to render a share
// landing and for the app to resolve a username deep link to a user id.
func (h *handlers) publicProfile(w http.ResponseWriter, r *http.Request) {
	username := strings.TrimPrefix(strings.TrimSpace(r.PathValue("username")), "@")
	username = strings.ToLower(username)
	if !publicUsernameRe.MatchString(username) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_username", "That username is not valid."))
		return
	}
	u, err := h.store.GetUserByIdentifier(r.Context(), store.ByUsername, username)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "No profile with that username."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if u.State != store.UserActive {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "No profile with that username."))
		return
	}
	acct, err := h.store.GetAccount(r.Context(), u.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"id":         u.ID,
		"username":   u.Username,
		"full_name":  acct.FullName,
		"avatar_url": acct.AvatarURL,
	})
}
