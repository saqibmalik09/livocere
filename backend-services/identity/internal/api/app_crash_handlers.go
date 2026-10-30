package api

// Client crash reports. The app records the reason for its last death to a
// file on the device (core/isolate/CrashLog.kt) and posts it here on the next
// launch, so a crash that only reproduces on a user's phone arrives as a
// stack trace instead of a support ticket saying "it closes".
//
// The write side is public on purpose: the crash we most need to see is the
// one during startup, before a session exists. It is cheap and bounded —
// server-computed fingerprint, one upsert per report, hard caps on every
// field — so being public costs one row per distinct bug, not per report.

import (
	"errors"
	"net/http"
	"strings"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Field caps. A real trace from CrashLog is ~1-2KB (24 app frames); anything
// past these is either a different kind of payload or someone probing.
const (
	maxCrashException = 200
	maxCrashMessage   = 500
	maxCrashFrame     = 300
	maxCrashTrace     = 4_000
	// DeviceIdentity.model is "Manufacturer Model (Android 14)" capped at 120
	// on the client, so this matches it rather than truncating every report.
	maxCrashMeta = 120
)

type crashReportBody struct {
	Exception string `json:"exception"`
	Message   string `json:"message"`
	Frame     string `json:"frame"`
	Trace     string `json:"trace"`
	Android   string `json:"android"`
	Device    string `json:"device"`
}

// clip trims to a rune budget, so a multi-byte message cannot be cut mid
// character and cannot exceed the column either.
func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// appCrashReport takes one report. Always answers 200: a client that cannot
// file its crash must not retry in a loop, and there is nothing it could do
// with a failure anyway.
func (h *handlers) appCrashReport(w http.ResponseWriter, r *http.Request) {
	var req crashReportBody
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	exception := clip(req.Exception, maxCrashException)
	if exception == "" {
		// Nothing to group on. Accepted and dropped rather than refused, so
		// an old or broken build never sits in a retry loop over it.
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"recorded": false})
		return
	}
	in := store.CrashReport{
		Exception:  exception,
		Message:    clip(req.Message, maxCrashMessage),
		Frame:      clip(req.Frame, maxCrashFrame),
		Trace:      clip(req.Trace, maxCrashTrace),
		AppVersion: clip(r.Header.Get("X-App-Version"), maxCrashMeta),
		Android:    clip(req.Android, maxCrashMeta),
		Device:     clip(req.Device, maxCrashMeta),
	}
	if err := h.store.RecordAppCrash(r.Context(), in); err != nil {
		// Logged by the store layer; the device is told nothing it can act
		// on, and must not retry.
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"recorded": false})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"recorded": true})
}

// appCrashesList is the admin table: distinct crashes, unresolved first.
func (h *handlers) appCrashesList(w http.ResponseWriter, r *http.Request, _ principal) {
	includeResolved := r.URL.Query().Get("resolved") == "1"
	// 0 (absent or unparseable) is clamped to the store's default of 100.
	list, err := h.store.ListAppCrashes(r.Context(), includeResolved, queryInt(r, "limit"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, "OK", list, "")
}

// appCrashResolve ticks a crash off once a fix ships. A later report from a
// device clears it again.
func (h *handlers) appCrashResolve(w http.ResponseWriter, r *http.Request, _ principal) {
	fingerprint := strings.TrimSpace(r.PathValue("fingerprint"))
	if fingerprint == "" {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "fingerprint_required", "Which crash?"))
		return
	}
	var req struct {
		Resolved bool `json:"resolved"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.ResolveAppCrash(r.Context(), fingerprint, req.Resolved); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Crash not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Updated.", map[string]any{"resolved": req.Resolved})
}
