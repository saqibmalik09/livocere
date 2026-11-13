package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// maxFaceBody bounds a verification upload: one ~200KB final frame plus three
// small keyframes, with multipart overhead.
const maxFaceBody = 2 << 20 // 2 MiB

// ─── user routes ──────────────────────────────────────────────────────────────

// facesChallenge issues a single-use liveness challenge.
// POST /v1/face/challenge
func (h *handlers) facesChallenge(w http.ResponseWriter, r *http.Request, p principal) {
	c, err := h.faces.Challenge(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"challenge_id": strconv.FormatInt(c.ID, 10),
		"sequence":     c.Sequence,
		"expires_at":   c.ExpiresAt,
	})
}

// facesVerify accepts one capture: multipart with fields challenge_id and
// idem, file "final" (JPEG) and files frame0..frame2 (challenge keyframes).
// POST /v1/face/verify
func (h *handlers) facesVerify(w http.ResponseWriter, r *http.Request, p principal) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFaceBody)
	if err := r.ParseMultipartForm(maxFaceBody); err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "bad_upload", "Could not read the capture."))
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	challengeID, _ := strconv.ParseInt(r.FormValue("challenge_id"), 10, 64)
	idem := strings.TrimSpace(r.FormValue("idem"))
	final := formFileBytes(r, "final")
	if len(final) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "no_image", "No capture received."))
		return
	}
	var frames [][]byte
	for _, name := range []string{"frame0", "frame1", "frame2"} {
		if b := formFileBytes(r, name); len(b) > 0 {
			frames = append(frames, b)
		}
	}
	res, err := h.faces.Submit(r.Context(), p.UserID, p.DeviceID, challengeID, idem, final, frames)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	code := http.StatusOK
	if !res.Done {
		code = http.StatusAccepted
	}
	httpx.WriteJSON(w, code, "OK", res)
}

func formFileBytes(r *http.Request, name string) []byte {
	f, _, err := r.FormFile(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFaceBody))
	if err != nil {
		return nil
	}
	return b
}

// facesAttempt is the poll endpoint while a burst is processing.
// GET /v1/face/attempts/{id}
func (h *handlers) facesAttempt(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	res, err := h.faces.Attempt(r.Context(), p.UserID, id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// facesStatus answers "where do I stand".
// GET /v1/face/status
func (h *handlers) facesStatus(w http.ResponseWriter, r *http.Request, p principal) {
	v, err := h.faces.Status(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", v)
}

// ─── admin routes (faces.review) ─────────────────────────────────────────────

// requireFacesReview gates face admin routes. Platform reach on a membership
// (admin / administrator) is enough; ScopeGlobal-only CanSlug misses that.
// requests.approve is accepted too so Organization reviewers keep access when
// faces.review was never backfilled (see migration 00101).
func (h *handlers) requireFacesReview(next authedHandler) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		ok := p.Grants.HasAny("faces.review") || p.Grants.Platform("faces.review") ||
			p.Grants.HasAny("requests.approve") || p.Grants.Platform("requests.approve")
		if !ok {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden",
				"You do not have permission to review faces."))
			return
		}
		next(w, r, p)
	}
}

// requireFacesManualVerify gates the administrator-only override that marks
// a face verified without any capture. The permission `faces.verify_manual`
// has no explicit role grant — authz.expandPlatformAdministrator (see
// migration 00089) is what makes role 10 the only holder, so this check
// stays data-driven instead of a hardcoded role id.
func (h *handlers) requireFacesManualVerify(next authedHandler) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, p principal) {
		if !p.Grants.HasAny("faces.verify_manual") && !p.Grants.Platform("faces.verify_manual") {
			httpx.WriteError(w, httpx.E(http.StatusForbidden, "forbidden",
				"Only an administrator can mark a face verified manually."))
			return
		}
		next(w, r, p)
	}
}

// faceListErr maps list/query failures to an actionable admin message.
// face.* routes are administrator-only, so surfacing SQLSTATE here is safe and
// beats a opaque "internal" when the schema drifted.
func faceListErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "face_identities") && strings.Contains(msg, "does not exist") {
		return httpx.E(http.StatusServiceUnavailable, "face_schema_missing",
			"Face tables are not installed yet. Re-run update-server.sh after postgresql-16-pgvector is installed.")
	}
	if strings.Contains(msg, "type \"vector\" does not exist") || strings.Contains(msg, "extension \"vector\"") {
		return httpx.E(http.StatusServiceUnavailable, "face_pgvector_missing",
			"pgvector is not enabled. sudo apt-get install -y postgresql-16-pgvector && sudo -u postgres psql -d xani -c 'CREATE EXTENSION IF NOT EXISTS vector;'")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		slog.Error("face list query failed", "code", pgErr.Code, "message", pgErr.Message, "detail", pgErr.Detail)
		return httpx.E(http.StatusInternalServerError, "face_list_failed",
			fmt.Sprintf("Face list failed (%s): %s", pgErr.Code, pgErr.Message))
	}
	slog.Error("face list failed", "err", err)
	return httpx.E(http.StatusInternalServerError, "face_list_failed", msg)
}

// adminFacesList pages face identities with status filter + username search.
// GET /v1/admin/faces?status=&q=&before_id=&limit=
func (h *handlers) adminFacesList(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status, _ := strconv.ParseInt(q.Get("status"), 10, 16)
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := h.store.ListFaceIdentities(r.Context(), store.FaceListFilter{
		Status: int16(status), Q: q.Get("q"), BeforeID: before, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, faceListErr(err))
		return
	}
	next := ""
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

// adminFacesDetail is one account's identity + recent attempts.
// GET /v1/admin/faces/{userId}
func (h *handlers) adminFacesDetail(w http.ResponseWriter, r *http.Request, p principal) {
	userID, _ := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	identity, err := h.store.GetFaceIdentity(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "no_face", "This account has no face record."))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	attempts, err := h.store.ListFaceAttempts(r.Context(), userID, 0, 20)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"identity": identity,
		"attempts": attempts,
	})
}

// adminFacesAttempts pages the global or per-user attempt log.
// GET /v1/admin/faces/attempts?user_id=&before_id=&limit=
func (h *handlers) adminFacesAttempts(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	before, _ := strconv.ParseInt(q.Get("before_id"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	items, err := h.store.ListFaceAttempts(r.Context(), userID, before, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	next := ""
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if len(items) == limit {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", items, next)
}

// adminFacesApprove verifies an identity after the decision-time recheck.
// POST /v1/admin/faces/{userId}/approve  body: {"force": bool}
func (h *handlers) adminFacesApprove(w http.ResponseWriter, r *http.Request, p principal) {
	userID, _ := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	var body struct {
		Force bool `json:"force"`
	}
	_ = httpx.ReadJSON(w, r, &body, maxBody)
	identity, err := h.faces.Approve(r.Context(), p.UserID, userID, body.Force)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Approved.", identity)
}

// adminFacesVerifyManual marks a user's face verified without any capture,
// for the administrator-only path when the normal flow is not available to
// the user (verified offline, KYC on paper, etc.). Idempotent: re-running
// on a verified account refreshes verified_by to the latest administrator.
// POST /v1/admin/faces/{userId}/verify-manual
func (h *handlers) adminFacesVerifyManual(w http.ResponseWriter, r *http.Request, p principal) {
	userID, _ := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	identity, err := h.faces.ManualVerify(r.Context(), p.UserID, userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Verified manually.", identity)
}

// adminFacesReject rejects an identity.
// POST /v1/admin/faces/{userId}/reject
func (h *handlers) adminFacesReject(w http.ResponseWriter, r *http.Request, p principal) {
	userID, _ := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	identity, err := h.faces.Reject(r.Context(), p.UserID, userID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Rejected.", identity)
}

// adminFacesImage streams a stored face image (private bucket prefix — never
// on the CDN). The dashboard fetches with the bearer and shows an object URL.
// GET /v1/admin/faces/{userId}/image?kind=thumb|full
func (h *handlers) adminFacesImage(w http.ResponseWriter, r *http.Request, p principal) {
	userID, _ := strconv.ParseInt(r.PathValue("userId"), 10, 64)
	identity, err := h.store.GetFaceIdentity(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	key := identity.ImageKey
	if r.URL.Query().Get("kind") == "thumb" && identity.ThumbKey != "" {
		key = identity.ThumbKey
	}
	rc, size, err := h.faces.OpenImage(r.Context(), key)
	if errors.Is(err, blob.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=300")
	if size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = io.Copy(w, rc)
}

// ─── admin settings (admin.manage_settings) ──────────────────────────────────

type faceSettingsView struct {
	Enabled            bool    `json:"enabled"`
	AutoApprove        bool    `json:"auto_approve"`
	MatchThreshold     float64 `json:"match_threshold"`
	ReviewThreshold    float64 `json:"review_threshold"`
	MaxAccountsPerFace int     `json:"max_accounts_per_face"`
	MinQuality         float64 `json:"min_quality"`
	MaxPerHour         int     `json:"max_attempts_per_hour"`
	MaxPerDay          int     `json:"max_attempts_per_day"`
	ChallengeTTLSecs   int     `json:"challenge_ttl_secs"`
}

// GET /v1/admin/faces/settings
func (h *handlers) adminFaceSettingsGet(w http.ResponseWriter, r *http.Request, p principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", faceSettingsView{
		Enabled:            h.settings.Bool(settings.KeyFaceEnabled, false),
		AutoApprove:        h.settings.Bool(settings.KeyFaceAutoApprove, true),
		MatchThreshold:     h.settings.Float(settings.KeyFaceMatchThreshold, 0.52),
		ReviewThreshold:    h.settings.Float(settings.KeyFaceReviewThreshold, 0.40),
		MaxAccountsPerFace: h.settings.Int(settings.KeyFaceMaxAccountsPerFace, 1),
		MinQuality:         h.settings.Float(settings.KeyFaceMinQuality, 0.35),
		MaxPerHour:         h.settings.Int(settings.KeyFaceMaxPerHour, 6),
		MaxPerDay:          h.settings.Int(settings.KeyFaceMaxPerDay, 20),
		ChallengeTTLSecs:   h.settings.Int(settings.KeyFaceChallengeTTLSecs, 120),
	})
}

// PUT /v1/admin/faces/settings — partial write; absent fields stay unchanged.
func (h *handlers) adminFaceSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var body struct {
		Enabled            *bool    `json:"enabled"`
		AutoApprove        *bool    `json:"auto_approve"`
		MatchThreshold     *float64 `json:"match_threshold"`
		ReviewThreshold    *float64 `json:"review_threshold"`
		MaxAccountsPerFace *int     `json:"max_accounts_per_face"`
		MinQuality         *float64 `json:"min_quality"`
		MaxPerHour         *int     `json:"max_attempts_per_hour"`
		MaxPerDay          *int     `json:"max_attempts_per_day"`
		ChallengeTTLSecs   *int     `json:"challenge_ttl_secs"`
	}
	if err := httpx.ReadJSON(w, r, &body, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if body.MatchThreshold != nil && (*body.MatchThreshold <= 0 || *body.MatchThreshold >= 1) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_threshold", "match_threshold must be between 0 and 1."))
		return
	}
	if body.ReviewThreshold != nil && (*body.ReviewThreshold <= 0 || *body.ReviewThreshold >= 1) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_threshold", "review_threshold must be between 0 and 1."))
		return
	}
	if body.MaxAccountsPerFace != nil && (*body.MaxAccountsPerFace < 1 || *body.MaxAccountsPerFace > 100) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_cap", "max_accounts_per_face must be between 1 and 100."))
		return
	}
	save := func(key string, v any) bool {
		raw, err := json.Marshal(v)
		if err != nil {
			return false
		}
		if err := h.store.UpsertSetting(r.Context(), key, raw); err != nil {
			httpx.WriteError(w, err)
			return false
		}
		h.settings.Put(key, raw)
		return true
	}
	ok := true
	if body.Enabled != nil {
		ok = ok && save(settings.KeyFaceEnabled, *body.Enabled)
	}
	if ok && body.AutoApprove != nil {
		ok = save(settings.KeyFaceAutoApprove, *body.AutoApprove)
	}
	if ok && body.MatchThreshold != nil {
		ok = save(settings.KeyFaceMatchThreshold, *body.MatchThreshold)
	}
	if ok && body.ReviewThreshold != nil {
		ok = save(settings.KeyFaceReviewThreshold, *body.ReviewThreshold)
	}
	if ok && body.MaxAccountsPerFace != nil {
		ok = save(settings.KeyFaceMaxAccountsPerFace, *body.MaxAccountsPerFace)
	}
	if ok && body.MinQuality != nil {
		ok = save(settings.KeyFaceMinQuality, *body.MinQuality)
	}
	if ok && body.MaxPerHour != nil {
		ok = save(settings.KeyFaceMaxPerHour, *body.MaxPerHour)
	}
	if ok && body.MaxPerDay != nil {
		ok = save(settings.KeyFaceMaxPerDay, *body.MaxPerDay)
	}
	if ok && body.ChallengeTTLSecs != nil {
		ok = save(settings.KeyFaceChallengeTTLSecs, *body.ChallengeTTLSecs)
	}
	if !ok {
		return
	}
	h.adminFaceSettingsGet(w, r, p)
}
