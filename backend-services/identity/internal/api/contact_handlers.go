package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/contacts"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// maxContactsPerUpload caps one batch so the device syncs in slices.
// The numbers are stored exactly as received; no normalization or hashing
// is performed by this handler.
const maxContactsPerUpload = 500

func contactStateJSON(c store.ContactSync) map[string]any {
	out := map[string]any{
		"enabled":         c.Enabled,
		"gallery_allowed": c.GalleryAllowed,
		"contacts_count":  c.ContactsCount,
		"matched_count":   c.MatchedCount,
	}

	if c.LastSyncedAt != nil {
		out["last_synced_at"] = c.LastSyncedAt.UTC()
	}

	return out
}

// contactsSyncGet reports the caller's own find-friends state.
func (h *handlers) contactsSyncGet(
	w http.ResponseWriter,
	r *http.Request,
	p principal,
) {
	if h.contacts == nil {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusServiceUnavailable,
				"unavailable",
				"Find friends is not available.",
			),
		)
		return
	}

	state, err := h.contacts.State(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(
		w,
		http.StatusOK,
		"OK",
		contactStateJSON(state),
	)
}

// contactsSyncSet turns find-friends on or off.
//
// Body:
//   {"enabled": true}
//
// When disabled, all uploaded raw contact numbers belonging to the
// current user are deleted.
func (h *handlers) contactsSyncSet(
	w http.ResponseWriter,
	r *http.Request,
	p principal,
) {
	if h.contacts == nil {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusServiceUnavailable,
				"unavailable",
				"Find friends is not available.",
			),
		)
		return
	}

	var req struct {
		Enabled bool `json:"enabled"`
	}

	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}

	state, err := h.contacts.SetEnabled(
		r.Context(),
		p.UserID,
		req.Enabled,
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	msg := "Find friends is on."

	if !req.Enabled {
		msg = "Find friends is off; your uploaded contacts were deleted."
	}

	httpx.WriteJSON(
		w,
		http.StatusOK,
		msg,
		contactStateJSON(state),
	)
}

// contactsGallery records the device's gallery permission status.
//
// Body:
//   {"allowed": true}
//
// This only records the permission flag.
// The app does not upload gallery media.
func (h *handlers) contactsGallery(
	w http.ResponseWriter,
	r *http.Request,
	p principal,
) {
	if h.contacts == nil {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusServiceUnavailable,
				"unavailable",
				"Find friends is not available.",
			),
		)
		return
	}

	var req struct {
		Allowed bool `json:"allowed"`
	}

	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}

	state, err := h.contacts.SetGallery(
		r.Context(),
		p.UserID,
		req.Allowed,
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(
		w,
		http.StatusOK,
		"OK",
		contactStateJSON(state),
	)
}

// contactsUpload stores one batch of phone numbers.
//
// Body:
//   {"numbers": ["03001234567", "+923001234567", ...]}
//
// IMPORTANT:
// The numbers are passed directly to the contacts service.
//
// This handler does NOT:
//   - normalize numbers
//   - convert numbers to E.164
//   - hash numbers
//   - use SHA-256
//   - use a pepper
//
// The contacts service/store is responsible only for storing the raw
// values received here and matching them against registered user numbers.
func (h *handlers) contactsUpload(
	w http.ResponseWriter,
	r *http.Request,
	p principal,
) {
	if h.contacts == nil {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusServiceUnavailable,
				"unavailable",
				"Find friends is not available.",
			),
		)
		return
	}

	var req struct {
		Numbers []string `json:"numbers"`
	}

	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}

	if len(req.Numbers) > maxContactsPerUpload {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusBadRequest,
				"too_many",
				"Send at most "+strconv.Itoa(maxContactsPerUpload)+" numbers per batch.",
			),
		)
		return
	}

	// Pass the numbers exactly as received.
	//
	// No normalization.
	// No E.164 conversion.
	// No hashing.
	// No pepper.
	added, total, matched, err := h.contacts.Upload(
		r.Context(),
		p.UserID,
		req.Numbers,
	)

	if err != nil {
		if errors.Is(err, contacts.ErrNotEnabled) {
			httpx.WriteError(
				w,
				httpx.E(
					http.StatusConflict,
					"not_enabled",
					"Turn on find friends before syncing contacts.",
				),
			)
			return
		}

		httpx.WriteError(w, err)
		return
	}

	httpx.WriteJSON(
		w,
		http.StatusOK,
		"OK",
		map[string]any{
			"added":          added,
			"contacts_count": total,
			"matched_count":  matched,
		},
	)
}

// contactsMatches returns the registered users found in the caller's
// uploaded contacts.
//
// The matches are shown only to the user who uploaded the contacts.
func (h *handlers) contactsMatches(
	w http.ResponseWriter,
	r *http.Request,
	p principal,
) {
	if h.contacts == nil {
		httpx.WriteError(
			w,
			httpx.E(
				http.StatusServiceUnavailable,
				"unavailable",
				"Find friends is not available.",
			),
		)
		return
	}

	limit, _ := strconv.Atoi(
		r.URL.Query().Get("limit"),
	)

	hits, err := h.contacts.Matches(
		r.Context(),
		p.UserID,
		limit,
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	out := make([]map[string]any, 0, len(hits))

	for _, hit := range hits {
		out = append(out, modHitJSON(hit))
	}

	httpx.WriteList(
		w,
		"OK",
		out,
		"",
	)
}

// contactSyncAdminList is the admin find-friends directory.
//
// It returns identity, status and aggregate counts.
// It does NOT return uploaded contact numbers.
//
// Gate: contacts.view_sync.
func (h *handlers) contactSyncAdminList(
	w http.ResponseWriter,
	r *http.Request,
	_ principal,
) {
	q := strings.TrimSpace(
		r.URL.Query().Get("q"),
	)

	limit, _ := strconv.Atoi(
		r.URL.Query().Get("limit"),
	)

	if limit <= 0 || limit > 100 {
		limit = 40
	}

	var afterID int64

	if raw := strings.TrimSpace(
		r.URL.Query().Get("after_id"),
	); raw != "" {
		id, err := strconv.ParseInt(
			raw,
			10,
			64,
		)
		if err != nil {
			httpx.WriteError(
				w,
				httpx.E(
					http.StatusBadRequest,
					"invalid_cursor",
					"after_id must be an integer.",
				),
			)
			return
		}

		afterID = id
	}

	list, err := h.store.ListContactSyncUsers(
		r.Context(),
		q,
		afterID,
		limit,
	)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	next := ""

	if len(list) >= limit {
		next = strconv.FormatInt(
			list[len(list)-1].ID,
			10,
		)
	}

	httpx.WriteList(
		w,
		"OK",
		list,
		next,
	)
}