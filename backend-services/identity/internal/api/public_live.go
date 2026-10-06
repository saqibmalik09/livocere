package api

import (
	"net/http"
	"strconv"

	"xani.dev/pkg/httpx"
)

// publicLive: GET /v1/public/live/{id} — enough to paint a share landing and
// decide whether to open the app into the room or say the live has ended.
// No join token, no password, no friends filter: the door still checks those
// when the app joins. A missing room answers live=false, never 404 — the
// link itself is valid, the broadcast is just over.
func (h *handlers) publicLive(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "That live link is not valid."))
		return
	}
	if h.live == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "live_unavailable", "Live is unavailable right now."))
		return
	}
	view, err := h.live.Get(id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"id":    view.ID,
		"live":  view.Live,
		"kind":  view.Kind,
		"title": view.Title,
		"host": map[string]any{
			"username":   view.Host.Username,
			"full_name":  view.Host.FullName,
			"avatar_url": view.Host.AvatarURL,
		},
	})
}
