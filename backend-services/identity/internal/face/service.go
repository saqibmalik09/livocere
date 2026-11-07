package face

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Defaults; every one is dashboard-overridable via app_settings (face.*).
const (
	defMatchThreshold  = 0.52
	defReviewThreshold = 0.40
	defMinQuality      = 0.35
	defMaxPerHour      = 6
	defMaxPerDay       = 20
	defChallengeTTL    = 120 * time.Second
	// submitWait is how long a submission waits for its own verdict before the
	// client is told to poll: normal load answers in one round trip, a burst
	// degrades to polling instead of held sockets.
	submitWait = 2500 * time.Millisecond
	// queueSize bounds in-flight work. Full queue = "busy, retry", never an
	// unbounded pile-up behind a slow sidecar.
	queueSize = 512
	topK      = 5
)

var (
	errDisabled = httpx.E(http.StatusServiceUnavailable, "face_disabled", "Face verification is not available right now.")
	errBusy     = httpx.E(http.StatusServiceUnavailable, "face_busy", "Verification is busy. Please try again in a moment.")
	errTooMany  = httpx.E(http.StatusTooManyRequests, "face_rate_limited", "Too many attempts. Please try again later.")
	errNoChal   = httpx.E(http.StatusUnprocessableEntity, "challenge_invalid", "The capture session expired. Please try again.")
)

// Deps wires the engine.
type Deps struct {
	Store    *store.Store
	Blob     blob.Store
	Settings *settings.Cache
	IDs      func() int64
	// SidecarURL is the local xani-face base URL (FACE_SVC_URL).
	SidecarURL string
	Workers    int
	// OnVerified runs after an identity becomes verified (engine or
	// operator). Optional; the live-rewards engine uses it to re-judge a
	// FACE_VERIFIED rule without waiting for its sweep.
	OnVerified func(ctx context.Context, userID int64)
}

// Service is the face-verification engine.
type Service struct {
	st         *store.Store
	blob       blob.Store
	settings   *settings.Cache
	ids        func() int64
	sidecar    *sidecarClient
	queue      chan job
	workers    int
	onVerified func(ctx context.Context, userID int64)

	mu      sync.Mutex
	waiters map[int64]chan store.FaceAttempt // attempt id → verdict
}

type job struct {
	attemptID int64
	userID    int64
	deviceID  int64
	final     []byte
	frames    [][]byte
	sequence  []string
}

// New builds the engine; call Run to start the workers.
func New(d Deps) *Service {
	workers := d.Workers
	if workers <= 0 {
		workers = 3
	}
	url := strings.TrimRight(d.SidecarURL, "/")
	if url == "" {
		url = "http://127.0.0.1:7810"
	}
	return &Service{
		st: d.Store, blob: d.Blob, settings: d.Settings, ids: d.IDs,
		sidecar: newSidecar(url, 20*time.Second),
		queue:   make(chan job, queueSize),
		workers: workers,
		waiters: make(map[int64]chan store.FaceAttempt),
		onVerified: d.OnVerified,
	}
}

// verified fans the "now verified" fact out to the optional listener.
func (s *Service) verified(ctx context.Context, userID int64) {
	if s.onVerified != nil {
		s.onVerified(ctx, userID)
	}
}

// Run starts the worker pool; it returns when ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	for i := 0; i < s.workers; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-s.queue:
					s.work(j)
				}
			}
		}()
	}
}

// Enabled is the global switch (off until the sidecar is deployed).
func (s *Service) Enabled() bool { return s.settings.Bool(settings.KeyFaceEnabled, false) }

func (s *Service) matchThreshold() float32 {
	return float32(s.settings.Float(settings.KeyFaceMatchThreshold, defMatchThreshold))
}

func (s *Service) reviewThreshold() float32 {
	return float32(s.settings.Float(settings.KeyFaceReviewThreshold, defReviewThreshold))
}

func (s *Service) maxAccountsPerFace() int {
	n := s.settings.Int(settings.KeyFaceMaxAccountsPerFace, 1)
	if n < 1 {
		n = 1
	}
	return n
}

// ─── challenge ───────────────────────────────────────────────────────────────

var challengePool = []string{"turn_left", "turn_right"}

// Challenge issues a single-use liveness challenge. The client shows the
// moves; the sidecar later validates the geometry server-side.
func (s *Service) Challenge(ctx context.Context, userID int64) (store.FaceChallenge, error) {
	if !s.Enabled() {
		return store.FaceChallenge{}, errDisabled
	}
	ttl := time.Duration(s.settings.Int(settings.KeyFaceChallengeTTLSecs, int(defChallengeTTL.Seconds()))) * time.Second
	c := store.FaceChallenge{
		ID:        s.ids(),
		UserID:    userID,
		Sequence:  []string{challengePool[rand.Intn(len(challengePool))]},
		ExpiresAt: time.Now().Add(ttl),
	}
	if err := s.st.CreateFaceChallenge(ctx, c); err != nil {
		return store.FaceChallenge{}, err
	}
	return c, nil
}

// ─── submission ──────────────────────────────────────────────────────────────

// SubmitResult is what the capture screen renders.
type SubmitResult struct {
	AttemptID int64  `json:"attempt_id,string"`
	Done      bool   `json:"done"`
	Outcome   string `json:"outcome"` // "" while processing
	Status    string `json:"status"`  // identity status label
}

// Submit validates the challenge, opens the attempt row and queues the work.
// It waits briefly for the verdict so a healthy system answers in one round
// trip; under load the client polls GET /v1/face/attempts/{id}.
func (s *Service) Submit(ctx context.Context, userID, deviceID, challengeID int64, idem string, final []byte, frames [][]byte) (SubmitResult, error) {
	if !s.Enabled() {
		return SubmitResult{}, errDisabled
	}
	if len(final) == 0 {
		return SubmitResult{}, httpx.E(http.StatusBadRequest, "no_image", "No capture received.")
	}
	// Rate limits: per hour and per day, before any expensive work.
	now := time.Now()
	if n, err := s.st.CountFaceAttemptsSince(ctx, userID, now.Add(-time.Hour)); err != nil {
		return SubmitResult{}, err
	} else if n >= s.settings.Int(settings.KeyFaceMaxPerHour, defMaxPerHour) {
		return SubmitResult{}, errTooMany
	}
	if n, err := s.st.CountFaceAttemptsSince(ctx, userID, now.Add(-24*time.Hour)); err != nil {
		return SubmitResult{}, err
	} else if n >= s.settings.Int(settings.KeyFaceMaxPerDay, defMaxPerDay) {
		return SubmitResult{}, errTooMany
	}
	// Single-use challenge: a replayed or expired id is a failed liveness
	// check, whatever the client claims.
	sequence, err := s.st.ConsumeFaceChallenge(ctx, challengeID, userID)
	if errors.Is(err, store.ErrNotFound) {
		return SubmitResult{}, errNoChal
	}
	if err != nil {
		return SubmitResult{}, err
	}

	attemptID := s.ids()
	attempt, err := s.st.InsertFaceAttempt(ctx, store.FaceAttempt{
		ID: attemptID, UserID: userID, DeviceID: deviceID,
	}, idem)
	if err != nil {
		return SubmitResult{}, err
	}
	if attempt.ID != attemptID {
		// Idempotency replay: report the existing attempt's state.
		existing, err := s.st.FaceAttemptByID(ctx, attempt.ID, userID)
		if err != nil {
			return SubmitResult{}, err
		}
		return s.result(ctx, userID, existing), nil
	}

	done := make(chan store.FaceAttempt, 1)
	s.mu.Lock()
	s.waiters[attemptID] = done
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.waiters, attemptID)
		s.mu.Unlock()
	}()

	select {
	case s.queue <- job{attemptID: attemptID, userID: userID, deviceID: deviceID, final: final, frames: frames, sequence: sequence}:
	default:
		// Queue full: mark the attempt and tell the client to retry. Honest
		// backpressure beats a held socket at 100K concurrent submissions.
		_ = s.st.UpdateFaceAttemptResult(context.WithoutCancel(ctx), store.FaceAttempt{
			ID: attemptID, Outcome: "error", Reason: "queue full",
		})
		return SubmitResult{}, errBusy
	}

	select {
	case a := <-done:
		return s.result(ctx, userID, a), nil
	case <-time.After(submitWait):
		return SubmitResult{AttemptID: attemptID, Done: false, Status: s.statusLabel(ctx, userID)}, nil
	case <-ctx.Done():
		return SubmitResult{AttemptID: attemptID, Done: false}, nil
	}
}

// Attempt is the poll endpoint behind Submit's 202 path.
func (s *Service) Attempt(ctx context.Context, userID, attemptID int64) (SubmitResult, error) {
	a, err := s.st.FaceAttemptByID(ctx, attemptID, userID)
	if errors.Is(err, store.ErrNotFound) {
		return SubmitResult{}, httpx.E(http.StatusNotFound, "unknown_attempt", "No such attempt.")
	}
	if err != nil {
		return SubmitResult{}, err
	}
	return s.result(ctx, userID, a), nil
}

func (s *Service) result(ctx context.Context, userID int64, a store.FaceAttempt) SubmitResult {
	return SubmitResult{
		AttemptID: a.ID,
		Done:      a.Outcome != "",
		Outcome:   a.Outcome,
		Status:    s.statusLabel(ctx, userID),
	}
}

// StatusView is GET /v1/face/status.
type StatusView struct {
	Enabled      bool   `json:"enabled"`
	Status       string `json:"status"` // none|pending|verified|review|duplicate|rejected
	FaceVerified bool   `json:"face_verified"`
	// The numbers behind a "duplicate" verdict, filled only in that state
	// (AccountsLimit > 0 marks them present): the per-face account cap, how
	// many accounts already use this face, and how many slots remain. The
	// client renders "limit X, used Y, remaining Z" and offers a re-check
	// only when a slot is actually free — e.g. after an admin raised the cap.
	AccountsLimit     int `json:"accounts_limit,omitempty"`
	AccountsUsed      int `json:"accounts_used,omitempty"`
	AccountsRemaining int `json:"accounts_remaining,omitempty"`
}

// Status answers the client's "where do I stand" read.
func (s *Service) Status(ctx context.Context, userID int64) (StatusView, error) {
	v := StatusView{Enabled: s.Enabled(), Status: "none"}
	st, err := s.st.FaceStatus(ctx, userID)
	if err != nil {
		return v, err
	}
	v.Status = statusLabel(st)
	v.FaceVerified = st == store.FaceVerifiedS
	if st == store.FaceDuplicate {
		// One extra pgvector search, only for accounts stuck on duplicate —
		// the verdict is a snapshot of the cap at submission time, so the
		// live count is what tells the user whether retrying can work.
		limit := s.maxAccountsPerFace()
		if neighbors, err := s.st.SearchFaceNeighborsOf(ctx, userID, topK); err == nil {
			used := 0
			for _, m := range neighbors {
				if m.Score >= s.matchThreshold() {
					used++
				}
			}
			remaining := limit - used
			if remaining < 0 {
				remaining = 0
			}
			v.AccountsLimit, v.AccountsUsed, v.AccountsRemaining = limit, used, remaining
		}
	}
	return v, nil
}

func (s *Service) statusLabel(ctx context.Context, userID int64) string {
	st, err := s.st.FaceStatus(ctx, userID)
	if err != nil {
		return "none"
	}
	return statusLabel(st)
}

func statusLabel(st int16) string {
	switch st {
	case store.FacePending:
		return "pending"
	case store.FaceVerifiedS:
		return "verified"
	case store.FaceReview:
		return "review"
	case store.FaceDuplicate:
		return "duplicate"
	case store.FaceRejected:
		return "rejected"
	default:
		return "none"
	}
}

// ─── worker ──────────────────────────────────────────────────────────────────

// work processes one capture end to end. Every failure path lands on an
// explicit outcome with the identity unchanged or pending — never verified.
func (s *Service) work(j job) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	a := store.FaceAttempt{ID: j.attemptID, UserID: j.userID, DeviceID: j.deviceID}
	finish := func() {
		if err := s.st.UpdateFaceAttemptResult(ctx, a); err != nil {
			slog.Error("face: attempt update failed", "attempt", j.attemptID, "err", err)
		}
		s.mu.Lock()
		if ch, ok := s.waiters[j.attemptID]; ok {
			ch <- a
		}
		s.mu.Unlock()
	}

	minQ := s.settings.Float(settings.KeyFaceMinQuality, defMinQuality)
	res, err := s.sidecar.process(ctx, j.final, j.frames, j.sequence, minQ)
	if err != nil {
		slog.Warn("face: sidecar unavailable", "err", err)
		a.Outcome, a.Reason = "error", "verification service unavailable"
		finish()
		return
	}
	a.ModelVersion = res.ModelVersion
	if !res.OK {
		a.Outcome, a.Reason = res.Code, res.Reason
		if a.Outcome == "" {
			a.Outcome = "error"
		}
		finish()
		return
	}

	// Store the capture privately (o/ prefix = no public ACL, no CDN).
	imageKey := fmt.Sprintf("o/faces/%d/%d.jpg", j.userID, j.attemptID)
	if err := s.blob.Put(ctx, imageKey, bytes.NewReader(j.final), int64(len(j.final)), "image/jpeg"); err != nil {
		slog.Error("face: image store failed", "err", err)
		a.Outcome, a.Reason = "error", "storage unavailable"
		finish()
		return
	}
	a.ImageKey = imageKey
	if t := res.thumb(); len(t) > 0 {
		thumbKey := fmt.Sprintf("o/faces/%d/%d_t.jpg", j.userID, j.attemptID)
		if err := s.blob.Put(ctx, thumbKey, bytes.NewReader(t), int64(len(t)), "image/jpeg"); err == nil {
			a.ThumbKey = thumbKey
		}
	}

	existing, err := s.st.GetFaceIdentity(ctx, j.userID)
	switch {
	case err == nil && existing.Status == store.FaceVerifiedS:
		// 1:1 re-verification against the account's own enrolled face.
		score, err := s.st.CompareFaceToOwn(ctx, j.userID, res.Embedding)
		if err != nil {
			a.Outcome, a.Reason = "error", "compare failed"
			finish()
			return
		}
		a.Score = score
		if score >= s.matchThreshold() {
			a.Outcome = "ok"
		} else {
			// A different face on a verified account: hold for a human.
			a.Outcome, a.Reason = "mismatch", "capture does not match the enrolled face"
			if err := s.st.SetFaceStatus(ctx, j.userID, store.FaceReview, 0, nil); err != nil {
				slog.Error("face: status update failed", "err", err)
			}
		}
		finish()
		return
	case err != nil && !errors.Is(err, store.ErrNotFound):
		a.Outcome, a.Reason = "error", "identity read failed"
		finish()
		return
	}

	// Registration (1:N). Insert BEFORE searching so two simultaneous
	// registrations of the same face always see each other.
	identity := store.FaceIdentity{
		ID: s.ids(), UserID: j.userID, ModelVersion: res.ModelVersion,
		ImageKey: imageKey, ThumbKey: a.ThumbKey, Status: store.FacePending,
		Quality: res.Quality, DeviceID: j.deviceID,
	}
	if err := s.st.UpsertFaceIdentity(ctx, identity, res.Embedding); err != nil {
		slog.Error("face: identity upsert failed", "err", err)
		a.Outcome, a.Reason = "error", "identity write failed"
		finish()
		return
	}
	neighbors, err := s.st.SearchFaceNeighbors(ctx, res.Embedding, j.userID, topK)
	if err != nil {
		// Fail closed: a broken search is never "no duplicate found".
		slog.Error("face: neighbor search failed", "err", err)
		a.Outcome, a.Reason = "pending", "duplicate check deferred"
		finish()
		return
	}

	matchThr, reviewThr := s.matchThreshold(), s.reviewThreshold()
	strong := 0
	best := float32(0)
	for _, m := range neighbors {
		if m.Score > best {
			best = m.Score
		}
		if m.Score >= matchThr {
			strong++
		}
	}
	a.Score = best
	a.Matches = topMatchesJSON(neighbors, 3)

	autoApprove := s.settings.Bool(settings.KeyFaceAutoApprove, true)
	var status int16
	switch {
	case strong >= s.maxAccountsPerFace():
		// Anomaly: this face already backs the allowed number of accounts.
		status, a.Outcome = store.FaceDuplicate, "duplicate"
		a.Reason = fmt.Sprintf("face already used by %d account(s)", strong)
	case best >= reviewThr && best < matchThr:
		// Ambiguous: close enough to worry, not close enough to call. A human
		// decides — this is the only band that ever needs manual review.
		status, a.Outcome = store.FaceReview, "review"
	case autoApprove:
		status, a.Outcome = store.FaceVerifiedS, "ok"
	default:
		status, a.Outcome = store.FacePending, "pending"
	}
	if err := s.st.SetFaceStatus(ctx, j.userID, status, 0, a.Matches); err != nil {
		slog.Error("face: status set failed", "err", err)
		a.Outcome, a.Reason = "error", "status write failed"
	} else if status == store.FaceVerifiedS {
		s.verified(ctx, j.userID)
	}
	finish()
}

func topMatchesJSON(ms []store.FaceMatch, n int) json.RawMessage {
	if len(ms) > n {
		ms = ms[:n]
	}
	b, err := json.Marshal(ms)
	if err != nil {
		return json.RawMessage("[]")
	}
	return b
}

// ─── admin ───────────────────────────────────────────────────────────────────

// Approve marks the identity verified after re-running the duplicate search
// (the world may have moved since submission). Over-cap matches block unless
// force — the reviewer has seen the matches and decided anyway.
func (s *Service) Approve(ctx context.Context, adminID, userID int64, force bool) (store.FaceIdentity, error) {
	id, err := s.st.GetFaceIdentity(ctx, userID)
	if errors.Is(err, store.ErrNotFound) {
		return store.FaceIdentity{}, httpx.E(http.StatusNotFound, "no_face", "This account has no face record.")
	}
	if err != nil {
		return store.FaceIdentity{}, err
	}
	matches := id.Matches
	// Decision-time recheck: search again with the stored embedding.
	neighbors, err := s.st.SearchFaceNeighborsOf(ctx, userID, topK)
	if err == nil {
		strong := 0
		for _, m := range neighbors {
			if m.Score >= s.matchThreshold() {
				strong++
			}
		}
		matches = topMatchesJSON(neighbors, 3)
		if strong >= s.maxAccountsPerFace() && !force {
			return store.FaceIdentity{}, httpx.E(http.StatusConflict, "face_duplicate",
				fmt.Sprintf("This face now matches %d other account(s). Approve with force to override.", strong))
		}
	}
	if err := s.st.SetFaceStatus(ctx, userID, store.FaceVerifiedS, adminID, matches); err != nil {
		return store.FaceIdentity{}, err
	}
	s.verified(ctx, userID)
	return s.st.GetFaceIdentity(ctx, userID)
}

// ManualVerify flips a user's face identity to verified without any
// capture. Administrator-only — gated at the HTTP layer on
// `faces.verify_manual`, which only role 10 (administrator) holds. Used
// when the normal face flow is unavailable to the user (KYC on paper,
// verified offline, etc.). Idempotent: re-running on a verified account
// just refreshes verified_by to the latest administrator. Fires
// OnVerified so the live-rewards engine re-judges any FACE_VERIFIED
// condition immediately, matching the Approve path.
func (s *Service) ManualVerify(ctx context.Context, adminID, userID int64) (store.FaceIdentity, error) {
	if adminID == 0 || userID == 0 {
		return store.FaceIdentity{}, httpx.E(http.StatusBadRequest, "bad_request", "A user id is required.")
	}
	if err := s.st.SetFaceVerifiedManual(ctx, s.ids(), userID, adminID); err != nil {
		return store.FaceIdentity{}, err
	}
	s.verified(ctx, userID)
	return s.st.GetFaceIdentity(ctx, userID)
}

// OpenImage streams a stored face image for the dashboard. Only keys under
// the private face prefix are ever served, whatever the caller asks for.
func (s *Service) OpenImage(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if !strings.HasPrefix(key, "o/faces/") {
		return nil, 0, blob.ErrNotFound
	}
	return s.blob.Open(ctx, key)
}

// Reject marks the identity rejected; its face no longer blocks anyone.
func (s *Service) Reject(ctx context.Context, adminID, userID int64) (store.FaceIdentity, error) {
	if err := s.st.SetFaceStatus(ctx, userID, store.FaceRejected, adminID, nil); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.FaceIdentity{}, httpx.E(http.StatusNotFound, "no_face", "This account has no face record.")
		}
		return store.FaceIdentity{}, err
	}
	return s.st.GetFaceIdentity(ctx, userID)
}
