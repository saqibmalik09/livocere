package api

// App versions: the released builds and their gate. The dashboard lists every
// version, creates / edits / deletes them, flips each on or off, and marks one
// default. Turning a version off blocks every device reporting that build with
// the version's own message and a WhatsApp contact, instantly over the realtime
// stream and again on next launch.
//
// The gate itself is public (GET /v1/app/version) so a build is checked before
// sign-in and even on an expired session; the write side is gated on
// app.manage_versions (admin + administrator by default).

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// defaultUpdateMessage is shown when a blocked version has no message of its
// own, so a version turned off without one still tells the user what to do.
const defaultUpdateMessage = "A new version is available. Please contact us to update."

// appVersionCheck is the public gate: the app sends its build in X-App-Version
// (or ?version=) and learns whether to block, with the message and WhatsApp to
// show. Unknown builds are not blocked.
func (h *handlers) appVersionCheck(w http.ResponseWriter, r *http.Request) {
	version := strings.TrimSpace(r.Header.Get("X-App-Version"))
	if version == "" {
		version = strings.TrimSpace(r.URL.Query().Get("version"))
	}
	found, blocked, message, whatsapp, err := h.store.AppVersionGate(r.Context(), version)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if blocked && strings.TrimSpace(message) == "" {
		message = defaultUpdateMessage
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"version":  version,
		"known":    found,
		"blocked":  blocked,
		"message":  message,
		"whatsapp": whatsapp,
	})
}

// appVersionsList is the admin table: every released version and its state.
func (h *handlers) appVersionsList(w http.ResponseWriter, r *http.Request, _ principal) {
	list, err := h.store.ListAppVersions(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

type appVersionBody struct {
	Version   string `json:"version"`
	Enabled   bool   `json:"enabled"`
	IsDefault bool   `json:"is_default"`
	Message   string `json:"message"`
	WhatsApp  string `json:"whatsapp"`
}

func (h *handlers) appVersionCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	if h.ids == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Service not ready."))
		return
	}
	var req appVersionBody
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(req.Version) == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "version_required", "Enter a version number."))
		return
	}
	v, err := h.store.CreateAppVersion(r.Context(), h.ids(), req.Version, req.Message, req.WhatsApp, req.Enabled, req.IsDefault)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "version_exists", "That version already exists."))
			return
		}
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_version", err.Error()))
		return
	}
	h.publishVersionChange()
	httpx.WriteJSON(w, http.StatusCreated, "Version created.", v)
}

func (h *handlers) appVersionUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req appVersionBody
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.TrimSpace(req.Version) == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "version_required", "Enter a version number."))
		return
	}
	v, err := h.store.UpdateAppVersion(r.Context(), id, req.Version, req.Message, req.WhatsApp, req.Enabled, req.IsDefault)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Version not found."))
		case errors.Is(err, store.ErrConflict):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "version_exists", "That version already exists."))
		default:
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_version", err.Error()))
		}
		return
	}
	h.publishVersionChange()
	httpx.WriteJSON(w, http.StatusOK, "Version updated.", v)
}

func (h *handlers) appVersionDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathBigID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.DeleteAppVersion(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Version not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.publishVersionChange()
	httpx.WriteJSON(w, http.StatusOK, "Version deleted.", map[string]any{"deleted": true})
}

// publishVersionChange nudges every connected device to re-check its build, so
// a block (or release) lands without a restart. The device decides from its own
// version, so this one broadcast is all it takes however many versions change.
func (h *handlers) publishVersionChange() {
	if h.hub != nil {
		h.hub.PublishAllUsers(live.Event{Kind: live.KindVersion, Rev: time.Now().UnixMilli()})
	}
}
