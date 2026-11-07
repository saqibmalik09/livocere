package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Face identity status. One row per account; the status is account-level and
// independent of any single role application.
const (
	FacePending   int16 = 1 // processing or awaiting a decision
	FaceVerifiedS int16 = 2
	FaceReview    int16 = 3 // ambiguous match — a human decides
	FaceDuplicate int16 = 4 // over the per-face account cap (anomaly)
	FaceRejected  int16 = 5
)

// FaceIdentity is the canonical face record for one account.
type FaceIdentity struct {
	ID           int64           `json:"id,string"`
	UserID       int64           `json:"user_id,string"`
	ModelVersion string          `json:"model_version"`
	ImageKey     string          `json:"image_key"`
	ThumbKey     string          `json:"thumb_key"`
	Status       int16           `json:"status"`
	Quality      float32         `json:"quality"`
	Matches      json.RawMessage `json:"matches"`
	DeviceID     int64           `json:"device_id,string"`
	VerifiedBy   int64           `json:"verified_by,string"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	// Joined for admin lists.
	Username string `json:"username,omitempty"`
	FullName string `json:"full_name,omitempty"`
}

// FaceMatch is one nearest neighbour with its cosine similarity.
type FaceMatch struct {
	UserID int64   `json:"user_id,string"`
	Score  float32 `json:"score"`
	Status int16   `json:"status"`
}

// FaceAttempt is one append-only capture record.
type FaceAttempt struct {
	ID           int64           `json:"id,string"`
	UserID       int64           `json:"user_id,string"`
	Outcome      string          `json:"outcome"`
	Score        float32         `json:"score"`
	Matches      json.RawMessage `json:"matches"`
	ModelVersion string          `json:"model_version"`
	ImageKey     string          `json:"image_key"`
	ThumbKey     string          `json:"thumb_key"`
	Reason       string          `json:"reason"`
	DeviceID     int64           `json:"device_id,string"`
	CreatedAt    time.Time       `json:"created_at"`
	Username     string          `json:"username,omitempty"`
}

// FaceChallenge is a server-issued, single-use liveness challenge.
type FaceChallenge struct {
	ID        int64     `json:"id,string"`
	UserID    int64     `json:"user_id,string"`
	Sequence  []string  `json:"sequence"`
	ExpiresAt time.Time `json:"expires_at"`
}

// vecLiteral renders an embedding as a pgvector text literal ("[1,2,...]").
// Text form avoids a driver dependency; the cast to ::vector is in each query.
func vecLiteral(v []float32) string {
	var b strings.Builder
	b.Grow(len(v)*10 + 2)
	b.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// GetFaceIdentity returns the account's face record (ErrNotFound when none).
// A row may be a manual administrator override (embedding/model_version/
// image_key NULL) — the COALESCEs render those as empty strings so the Go
// FaceIdentity fields stay plain string, not sql.NullString.
func (s *Store) GetFaceIdentity(ctx context.Context, userID int64) (FaceIdentity, error) {
	var f FaceIdentity
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, COALESCE(model_version, ''), COALESCE(image_key, ''),
		        thumb_key, status, quality, matches, device_id, verified_by,
		        created_at, updated_at
		 FROM face_identities WHERE user_id = $1`, userID).
		Scan(&f.ID, &f.UserID, &f.ModelVersion, &f.ImageKey, &f.ThumbKey, &f.Status,
			&f.Quality, &f.Matches, &f.DeviceID, &f.VerifiedBy, &f.CreatedAt, &f.UpdatedAt)
	if noRows(err) {
		return FaceIdentity{}, ErrNotFound
	}
	return f, err
}

// FaceStatus returns the account's face status (0 = never verified anything).
func (s *Store) FaceStatus(ctx context.Context, userID int64) (int16, error) {
	var st int16
	err := s.pool.QueryRow(ctx,
		`SELECT status FROM face_identities WHERE user_id = $1`, userID).Scan(&st)
	if noRows(err) {
		return 0, nil
	}
	return st, err
}

// UpsertFaceIdentity writes the account's face row with the given status
// BEFORE any duplicate search runs (insert-before-search: two simultaneous
// registrations of the same face each see the other). A verified row is never
// silently replaced — callers 1:1-compare against it instead.
func (s *Store) UpsertFaceIdentity(ctx context.Context, f FaceIdentity, embedding []float32) error {
	if len(f.Matches) == 0 {
		f.Matches = json.RawMessage("[]")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO face_identities
		   (id, user_id, embedding, model_version, image_key, thumb_key, status,
		    quality, matches, device_id, verified_by)
		 VALUES ($1,$2,$3::vector,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT (user_id) DO UPDATE SET
		   embedding = EXCLUDED.embedding, model_version = EXCLUDED.model_version,
		   image_key = EXCLUDED.image_key, thumb_key = EXCLUDED.thumb_key,
		   status = EXCLUDED.status, quality = EXCLUDED.quality,
		   matches = EXCLUDED.matches, device_id = EXCLUDED.device_id,
		   verified_by = EXCLUDED.verified_by, updated_at = now()
		 WHERE face_identities.status <> $12`,
		f.ID, f.UserID, vecLiteral(embedding), f.ModelVersion, f.ImageKey, f.ThumbKey,
		f.Status, f.Quality, f.Matches, f.DeviceID, f.VerifiedBy, FaceVerifiedS)
	return err
}

// CompareFaceToOwn is the 1:1 path for an already-enrolled account: cosine
// similarity between the stored embedding and the new capture. A manual
// administrator override has no embedding — reported as ErrNotFound so the
// caller falls back to the first-enrolment (1:N) path with the new capture.
func (s *Store) CompareFaceToOwn(ctx context.Context, userID int64, embedding []float32) (float32, error) {
	var score float32
	err := s.pool.QueryRow(ctx,
		`SELECT 1 - (embedding <=> $2::vector) FROM face_identities
		 WHERE user_id = $1 AND embedding IS NOT NULL`,
		userID, vecLiteral(embedding)).Scan(&score)
	if noRows(err) {
		return 0, ErrNotFound
	}
	return score, err
}

// SearchFaceNeighbors is the 1:N duplicate search: the k nearest other
// accounts by cosine similarity, best first. Rejected identities do not count.
func (s *Store) SearchFaceNeighbors(ctx context.Context, embedding []float32, excludeUser int64, k int) ([]FaceMatch, error) {
	if k <= 0 || k > 20 {
		k = 5
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, status, 1 - (embedding <=> $1::vector) AS score
		 FROM face_identities
		 WHERE user_id <> $2 AND status <> $3 AND embedding IS NOT NULL
		 ORDER BY embedding <=> $1::vector
		 LIMIT $4`,
		vecLiteral(embedding), excludeUser, FaceRejected, k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FaceMatch, 0, k)
	for rows.Next() {
		var m FaceMatch
		if err := rows.Scan(&m.UserID, &m.Status, &m.Score); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SearchFaceNeighborsOf re-runs the 1:N search using the embedding already
// stored for userID — the decision-time recheck before any approval.
func (s *Store) SearchFaceNeighborsOf(ctx context.Context, userID int64, k int) ([]FaceMatch, error) {
	if k <= 0 || k > 20 {
		k = 5
	}
	rows, err := s.pool.Query(ctx,
		`SELECT o.user_id, o.status, 1 - (o.embedding <=> me.embedding) AS score
		 FROM face_identities me
		 JOIN LATERAL (
		   SELECT user_id, status, embedding FROM face_identities
		   WHERE user_id <> me.user_id AND status <> $2 AND embedding IS NOT NULL
		   ORDER BY embedding <=> me.embedding
		   LIMIT $3
		 ) o ON TRUE
		 WHERE me.user_id = $1 AND me.embedding IS NOT NULL`, userID, FaceRejected, k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FaceMatch, 0, k)
	for rows.Next() {
		var m FaceMatch
		if err := rows.Scan(&m.UserID, &m.Status, &m.Score); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetFaceVerifiedManual flips a user's face to verified without any
// capture. Used by the administrator-only override when the normal face
// flow is unavailable to the user; adminID lands in verified_by (0 =
// automatic, which is what the engine path writes).
//
// Insert path (no prior row): writes a sentinel row with NULL embedding,
// model_version = 'manual' and empty image_key — the neighbour-search
// queries filter embedding IS NOT NULL so a manual row never participates
// in duplicate detection.
//
// Update path (prior row exists): flip status to verified and set
// verified_by = adminID; preserve any existing embedding/image so a user
// who had a real submission under review is still correctly enrolled.
func (s *Store) SetFaceVerifiedManual(ctx context.Context, id, userID, adminID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO face_identities
		   (id, user_id, embedding, model_version, image_key, thumb_key,
		    status, quality, matches, device_id, verified_by)
		 VALUES ($1, $2, NULL, 'manual', '', '', $3, 0, '[]'::jsonb, 0, $4)
		 ON CONFLICT (user_id) DO UPDATE SET
		   status      = EXCLUDED.status,
		   verified_by = EXCLUDED.verified_by,
		   updated_at  = now()`,
		id, userID, FaceVerifiedS, adminID)
	return err
}

// SetFaceStatus moves an identity to a new status (admin decision or the
// engine's own outcome). verifiedBy 0 = automatic.
func (s *Store) SetFaceStatus(ctx context.Context, userID int64, status int16, verifiedBy int64, matches json.RawMessage) error {
	if len(matches) == 0 {
		matches = json.RawMessage("[]")
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE face_identities
		 SET status = $2, verified_by = $3, matches = $4, updated_at = now()
		 WHERE user_id = $1`, userID, status, verifiedBy, matches)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// InsertFaceAttempt appends one capture record. On an idempotency replay the
// existing row is returned unchanged.
func (s *Store) InsertFaceAttempt(ctx context.Context, a FaceAttempt, idem string) (FaceAttempt, error) {
	if len(a.Matches) == 0 {
		a.Matches = json.RawMessage("[]")
	}
	var idemPtr *string
	if idem != "" {
		idemPtr = &idem
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO face_attempts
		   (id, user_id, outcome, score, matches, model_version, image_key,
		    thumb_key, reason, device_id, idempotency_key)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT (user_id, idempotency_key) WHERE idempotency_key IS NOT NULL
		 DO UPDATE SET user_id = face_attempts.user_id
		 RETURNING id, created_at`,
		a.ID, a.UserID, a.Outcome, a.Score, a.Matches, a.ModelVersion,
		a.ImageKey, a.ThumbKey, a.Reason, a.DeviceID, idemPtr).
		Scan(&a.ID, &a.CreatedAt)
	return a, err
}

// UpdateFaceAttemptResult writes the worker's verdict onto the attempt row
// that Submit opened (outcome "" = still processing).
func (s *Store) UpdateFaceAttemptResult(ctx context.Context, a FaceAttempt) error {
	if len(a.Matches) == 0 {
		a.Matches = json.RawMessage("[]")
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE face_attempts
		 SET outcome = $2, score = $3, matches = $4, model_version = $5,
		     image_key = $6, thumb_key = $7, reason = $8
		 WHERE id = $1`,
		a.ID, a.Outcome, a.Score, a.Matches, a.ModelVersion, a.ImageKey, a.ThumbKey, a.Reason)
	return err
}

// FaceAttemptByID loads one attempt (used by the result-poll endpoint).
func (s *Store) FaceAttemptByID(ctx context.Context, id, userID int64) (FaceAttempt, error) {
	var a FaceAttempt
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, outcome, score, matches, model_version, image_key,
		        thumb_key, reason, device_id, created_at
		 FROM face_attempts WHERE id = $1 AND user_id = $2`, id, userID).
		Scan(&a.ID, &a.UserID, &a.Outcome, &a.Score, &a.Matches, &a.ModelVersion,
			&a.ImageKey, &a.ThumbKey, &a.Reason, &a.DeviceID, &a.CreatedAt)
	if noRows(err) {
		return FaceAttempt{}, ErrNotFound
	}
	return a, err
}

// CountFaceAttemptsSince is the rate-limit read (per user, sliding window).
func (s *Store) CountFaceAttemptsSince(ctx context.Context, userID int64, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM face_attempts WHERE user_id = $1 AND created_at > $2`,
		userID, since).Scan(&n)
	return n, err
}

// FaceListFilter narrows the admin faces list.
type FaceListFilter struct {
	Status   int16  // 0 = all
	Q        string // username prefix
	BeforeID int64  // keyset cursor
	Limit    int
}

// ListFaceIdentities pages the admin faces list, newest first, with the
// subject's username/full name joined for display.
func (s *Store) ListFaceIdentities(ctx context.Context, f FaceListFilter) ([]FaceIdentity, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	where := []string{"TRUE"}
	args := []any{}
	n := 0
	add := func(cond string, v any) {
		n++
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, n))
	}
	if f.Status != 0 {
		add("fi.status = $%d", int32(f.Status))
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		add("u.username::text ILIKE $%d", q+"%")
	}
	if f.BeforeID > 0 {
		add("fi.id < $%d", f.BeforeID)
	}
	n++
	args = append(args, f.Limit)
	rows, err := s.pool.Query(ctx,
		`SELECT fi.id, fi.user_id,
		        COALESCE(fi.model_version, ''), COALESCE(fi.image_key, ''),
		        fi.thumb_key, fi.status, fi.quality,
		        COALESCE(fi.matches, '[]'::jsonb)::text,
		        fi.device_id, fi.verified_by, fi.created_at, fi.updated_at,
		        COALESCE(u.username::text, ''), COALESCE(p.full_name, '')
		 FROM face_identities fi
		 LEFT JOIN users u ON u.id = fi.user_id
		 LEFT JOIN profiles p ON p.user_id = fi.user_id
		 WHERE `+strings.Join(where, " AND ")+`
		 ORDER BY fi.id DESC
		 LIMIT $`+strconv.Itoa(n), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FaceIdentity, 0, f.Limit)
	for rows.Next() {
		var fi FaceIdentity
		var matchesText string
		if err := rows.Scan(&fi.ID, &fi.UserID, &fi.ModelVersion, &fi.ImageKey,
			&fi.ThumbKey, &fi.Status, &fi.Quality, &matchesText, &fi.DeviceID,
			&fi.VerifiedBy, &fi.CreatedAt, &fi.UpdatedAt, &fi.Username, &fi.FullName); err != nil {
			return nil, err
		}
		if matchesText == "" {
			matchesText = "[]"
		}
		fi.Matches = json.RawMessage(matchesText)
		out = append(out, fi)
	}
	return out, rows.Err()
}

// ListFaceAttempts pages the attempt log, newest first; userID 0 = everyone.
func (s *Store) ListFaceAttempts(ctx context.Context, userID, beforeID int64, limit int) ([]FaceAttempt, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT a.id, a.user_id, a.outcome, a.score, a.matches, a.model_version,
		        a.image_key, a.thumb_key, a.reason, a.device_id, a.created_at,
		        u.username
		 FROM face_attempts a
		 JOIN users u ON u.id = a.user_id
		 WHERE ($1 = 0 OR a.user_id = $1) AND ($2 = 0 OR a.id < $2)
		 ORDER BY a.id DESC
		 LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FaceAttempt, 0, limit)
	for rows.Next() {
		var a FaceAttempt
		if err := rows.Scan(&a.ID, &a.UserID, &a.Outcome, &a.Score, &a.Matches,
			&a.ModelVersion, &a.ImageKey, &a.ThumbKey, &a.Reason, &a.DeviceID,
			&a.CreatedAt, &a.Username); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateFaceChallenge issues a short-lived, single-use liveness challenge.
func (s *Store) CreateFaceChallenge(ctx context.Context, c FaceChallenge) error {
	seq, err := json.Marshal(c.Sequence)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO face_challenges (id, user_id, sequence, expires_at)
		 VALUES ($1,$2,$3,$4)`, c.ID, c.UserID, seq, c.ExpiresAt)
	return err
}

// ConsumeFaceChallenge atomically marks a challenge used and returns its
// sequence. A replayed, expired, foreign or unknown id is ErrNotFound —
// the caller treats all of those as a failed liveness check.
func (s *Store) ConsumeFaceChallenge(ctx context.Context, id, userID int64) ([]string, error) {
	var raw json.RawMessage
	err := s.pool.QueryRow(ctx,
		`UPDATE face_challenges SET consumed_at = now()
		 WHERE id = $1 AND user_id = $2 AND consumed_at IS NULL AND expires_at > now()
		 RETURNING sequence`, id, userID).Scan(&raw)
	if noRows(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var seq []string
	if err := json.Unmarshal(raw, &seq); err != nil {
		return nil, err
	}
	return seq, nil
}
