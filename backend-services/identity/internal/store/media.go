package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Media kinds shared by uploads, assets and jobs.
const (
	MediaVideo int16 = 1
	MediaImage int16 = 2
)

// Upload session states.
const (
	UploadOpen       int16 = 1
	UploadCompleting int16 = 2
	UploadDone       int16 = 3
	UploadAborted    int16 = 4
)

// Asset processing states.
const (
	AssetPending    int16 = 1
	AssetProcessing int16 = 2
	AssetReady      int16 = 3
	AssetFailed     int16 = 4
)

// Post kinds and states.
const (
	PostVideo int16 = 1
	PostPhoto int16 = 2
	PostText  int16 = 3

	PostProcessing int16 = 1
	PostLive       int16 = 2
	PostFailed     int16 = 3
	PostHidden     int16 = 4
	PostRemoved    int16 = 5

	VisibilityPublic  int16 = 1
	VisibilityFriends int16 = 2
	VisibilityPrivate int16 = 3
)

// Job kinds and states.
const (
	JobTranscodeVideo int16 = 1
	JobProcessImage   int16 = 2

	JobQueued  int16 = 1
	JobRunning int16 = 2
	JobDone    int16 = 3
	JobFailed  int16 = 4
)

// ErrUploadClosed is returned when a part arrives for a session that is no
// longer accepting bytes.
var ErrUploadClosed = errors.New("store: upload closed")

// ErrUploadIncomplete is returned by CompleteUpload when parts are missing.
var ErrUploadIncomplete = errors.New("store: upload incomplete")

// ErrCommentsOff is returned when the author disabled comments on a post.
var ErrCommentsOff = errors.New("store: comments disabled")

// Upload is one resumable session.
type Upload struct {
	ID         int64
	UserID     int64
	Idem       string
	Kind       int16
	Mime       string
	Size       int64
	ChunkSize  int32
	Parts      int32
	Received   int32
	State      int16
	AssetID    int64
	Width      int32
	Height     int32
	DurationMs int32
	CapturedAt *time.Time
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

// CreateUpload opens a session, or returns the existing one for the same
// (user, idem): a relaunched app re-attaches instead of starting over.
func (s *Store) CreateUpload(ctx context.Context, u Upload) (Upload, bool, error) {
	var out Upload
	var created bool
	err := s.pool.QueryRow(ctx,
		`WITH ins AS (
		     INSERT INTO media_uploads
		       (id, user_id, idem, kind, mime, size, chunk_size, parts, width, height, duration_ms, captured_at, expires_at)
		     VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		     ON CONFLICT (user_id, idem) DO NOTHING
		     RETURNING *
		 )
		 SELECT id, user_id, idem, kind, mime, size, chunk_size, parts, received, state,
		        coalesce(asset_id,0), width, height, duration_ms, captured_at, created_at, expires_at, true
		 FROM ins
		 UNION ALL
		 SELECT id, user_id, idem, kind, mime, size, chunk_size, parts, received, state,
		        coalesce(asset_id,0), width, height, duration_ms, captured_at, created_at, expires_at, false
		 FROM media_uploads WHERE user_id = $2 AND idem = $3 AND NOT EXISTS (SELECT 1 FROM ins)
		 LIMIT 1`,
		u.ID, u.UserID, u.Idem, u.Kind, u.Mime, u.Size, u.ChunkSize, u.Parts,
		u.Width, u.Height, u.DurationMs, u.CapturedAt, u.ExpiresAt,
	).Scan(&out.ID, &out.UserID, &out.Idem, &out.Kind, &out.Mime, &out.Size, &out.ChunkSize, &out.Parts,
		&out.Received, &out.State, &out.AssetID, &out.Width, &out.Height, &out.DurationMs, &out.CapturedAt,
		&out.CreatedAt, &out.ExpiresAt, &created)
	return out, created, err
}

// GetUpload reads a session owned by the caller.
func (s *Store) GetUpload(ctx context.Context, userID, id int64) (Upload, error) {
	var out Upload
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, idem, kind, mime, size, chunk_size, parts, received, state,
		        coalesce(asset_id,0), width, height, duration_ms, captured_at, created_at, expires_at
		 FROM media_uploads WHERE id = $1 AND user_id = $2`, id, userID,
	).Scan(&out.ID, &out.UserID, &out.Idem, &out.Kind, &out.Mime, &out.Size, &out.ChunkSize, &out.Parts,
		&out.Received, &out.State, &out.AssetID, &out.Width, &out.Height, &out.DurationMs, &out.CapturedAt,
		&out.CreatedAt, &out.ExpiresAt)
	if noRows(err) {
		return Upload{}, ErrNotFound
	}
	return out, err
}

// ReceivedParts lists part numbers already stored, for the resume bitmap.
func (s *Store) ReceivedParts(ctx context.Context, uploadID int64) ([]int32, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT n FROM media_upload_parts WHERE upload_id = $1 ORDER BY n`, uploadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int32
	for rows.Next() {
		var n int32
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// RecordPart marks a chunk stored. Duplicate parts (a retried PUT) change
// nothing and are not an error. Returns the total received so far; a session
// that is no longer open records nothing and reports ErrUploadClosed.
func (s *Store) RecordPart(ctx context.Context, uploadID int64, n int32, size int32, sha []byte) (int32, error) {
	var received int32
	var state int16
	err := s.pool.QueryRow(ctx,
		`WITH ins AS (
		     INSERT INTO media_upload_parts (upload_id, n, size, sha256)
		     SELECT $1, $2, $3, $4 FROM media_uploads WHERE id = $1 AND state = 1
		     ON CONFLICT (upload_id, n) DO NOTHING
		     RETURNING 1
		 )
		 UPDATE media_uploads u
		    SET received = received + (SELECT count(*) FROM ins)
		  WHERE u.id = $1
		 RETURNING received, state`,
		uploadID, n, size, sha,
	).Scan(&received, &state)
	if noRows(err) {
		return 0, ErrNotFound
	}
	if err == nil && state != UploadOpen {
		return received, ErrUploadClosed
	}
	return received, err
}

// Asset is the original plus probe result.
type Asset struct {
	ID          int64
	OwnerID     int64
	Kind        int16
	State       int16
	SourceKey   string
	SourceBytes int64
	Mime        string
	Width       int32
	Height      int32
	DurationMs  int32
	CapturedAt  *time.Time
	Attempts    int32
	Error       string
	CreatedAt   time.Time
	ReadyAt     *time.Time
}

// Post is a published (or publishing) item. Counters ride on the row so a
// feed page never counts anything.
type Post struct {
	ID            int64
	AuthorID      int64
	Kind          int16
	AssetID       int64
	Caption       string
	Visibility    int16
	AllowComments bool
	AllowDuet     bool
	State         int16
	LikeCount     int32
	CommentCount  int32
	SaveCount     int32
	ShareCount    int32
	ViewCount     int64
	CreatedAt     time.Time
	PublishedAt   *time.Time
}

// postCols is the one column list every post read uses, so a new counter is
// added in exactly one place.
const postCols = `id, author_id, kind, coalesce(asset_id,0), caption, visibility, allow_comments, allow_duet, state,
	like_count, comment_count, save_count, share_count, view_count, created_at, published_at`

// postColsP is postCols qualified for reads that join another table carrying
// its own created_at (the liked / saved tabs). Keep the two in step.
const postColsP = `p.id, p.author_id, p.kind, coalesce(p.asset_id,0), p.caption, p.visibility, p.allow_comments, p.allow_duet, p.state,
	p.like_count, p.comment_count, p.save_count, p.share_count, p.view_count, p.created_at, p.published_at`

func scanPost(row rowScanner) (Post, error) {
	var p Post
	err := row.Scan(&p.ID, &p.AuthorID, &p.Kind, &p.AssetID, &p.Caption, &p.Visibility, &p.AllowComments, &p.AllowDuet,
		&p.State, &p.LikeCount, &p.CommentCount, &p.SaveCount, &p.ShareCount, &p.ViewCount, &p.CreatedAt, &p.PublishedAt)
	if noRows(err) {
		return Post{}, ErrNotFound
	}
	return p, err
}

func scanPosts(rows pgx.Rows) ([]Post, error) {
	defer rows.Close()
	var out []Post
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Rendition is one produced file.
type Rendition struct {
	Name    string
	Key     string
	Mime    string
	Width   int32
	Height  int32
	Bytes   int64
	Bitrate int32
}

// CompleteUpload atomically: verifies every part is present, closes the
// session, creates the asset and the post, and enqueues the processing job in
// the same transaction (outbox). Calling it twice returns the first result.
func (s *Store) CompleteUpload(ctx context.Context, userID, uploadID int64, asset Asset, post Post, jobID int64, jobKind int16) (Asset, Post, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Asset{}, Post{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var state int16
	var parts, received int32
	var existingAsset int64
	err = tx.QueryRow(ctx,
		`SELECT state, parts, received, coalesce(asset_id,0) FROM media_uploads
		  WHERE id = $1 AND user_id = $2 FOR UPDATE`, uploadID, userID,
	).Scan(&state, &parts, &received, &existingAsset)
	if noRows(err) {
		return Asset{}, Post{}, ErrNotFound
	}
	if err != nil {
		return Asset{}, Post{}, err
	}
	if state == UploadDone && existingAsset != 0 {
		// Idempotent replay: hand back what the first call created.
		a, err := getAsset(ctx, tx, existingAsset)
		if err != nil {
			return Asset{}, Post{}, err
		}
		p, err := getPostByAsset(ctx, tx, existingAsset)
		if err != nil {
			return Asset{}, Post{}, err
		}
		return a, p, tx.Commit(ctx)
	}
	if state != UploadOpen {
		return Asset{}, Post{}, ErrUploadClosed
	}
	if received != parts {
		return Asset{}, Post{}, fmt.Errorf("%w: %d of %d parts", ErrUploadIncomplete, received, parts)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO media_assets (id, owner_id, kind, state, source_key, source_bytes, mime, width, height, duration_ms, captured_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		asset.ID, asset.OwnerID, asset.Kind, AssetPending, asset.SourceKey, asset.SourceBytes, asset.Mime,
		asset.Width, asset.Height, asset.DurationMs, asset.CapturedAt,
	); err != nil {
		return Asset{}, Post{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO posts (id, author_id, kind, asset_id, caption, visibility, allow_comments, allow_duet, state)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		post.ID, post.AuthorID, post.Kind, asset.ID, post.Caption, post.Visibility, post.AllowComments, post.AllowDuet, PostProcessing,
	); err != nil {
		return Asset{}, Post{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO media_jobs (id, asset_id, post_id, kind) VALUES ($1, $2, $3, $4)`,
		jobID, asset.ID, post.ID, jobKind,
	); err != nil {
		return Asset{}, Post{}, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE media_uploads SET state = $3, asset_id = $2 WHERE id = $1`,
		uploadID, asset.ID, UploadDone,
	); err != nil {
		return Asset{}, Post{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Asset{}, Post{}, err
	}
	asset.State = AssetPending
	post.AssetID = asset.ID
	post.State = PostProcessing
	post.CreatedAt = time.Now()
	return asset, post, nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func getAsset(ctx context.Context, q querier, id int64) (Asset, error) {
	var a Asset
	err := q.QueryRow(ctx,
		`SELECT id, owner_id, kind, state, source_key, source_bytes, mime, width, height, duration_ms,
		        captured_at, attempts, error, created_at, ready_at
		 FROM media_assets WHERE id = $1`, id,
	).Scan(&a.ID, &a.OwnerID, &a.Kind, &a.State, &a.SourceKey, &a.SourceBytes, &a.Mime, &a.Width, &a.Height,
		&a.DurationMs, &a.CapturedAt, &a.Attempts, &a.Error, &a.CreatedAt, &a.ReadyAt)
	if noRows(err) {
		return Asset{}, ErrNotFound
	}
	return a, err
}

func getPostByAsset(ctx context.Context, q querier, assetID int64) (Post, error) {
	return scanPost(q.QueryRow(ctx,
		`SELECT `+postCols+` FROM posts WHERE asset_id = $1 ORDER BY id LIMIT 1`, assetID))
}

// GetAsset reads one asset.
func (s *Store) GetAsset(ctx context.Context, id int64) (Asset, error) {
	return getAsset(ctx, s.pool, id)
}

// GetPostByAsset finds the post created for an asset.
func (s *Store) GetPostByAsset(ctx context.Context, assetID int64) (Post, error) {
	return getPostByAsset(ctx, s.pool, assetID)
}

// AbortUpload closes an open session without creating anything.
func (s *Store) AbortUpload(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE media_uploads SET state = $2 WHERE id = $1 AND state = $3`, id, UploadAborted, UploadOpen)
	return err
}

// GetPost reads one post.
func (s *Store) GetPost(ctx context.Context, id int64) (Post, error) {
	return scanPost(s.pool.QueryRow(ctx, `SELECT `+postCols+` FROM posts WHERE id = $1`, id))
}

// ListRenditions returns every produced file for an asset.
func (s *Store) ListRenditions(ctx context.Context, assetID int64) ([]Rendition, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT name, key, mime, width, height, bytes, bitrate FROM media_renditions WHERE asset_id = $1 ORDER BY name`,
		assetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Rendition
	for rows.Next() {
		var r Rendition
		if err := rows.Scan(&r.Name, &r.Key, &r.Mime, &r.Width, &r.Height, &r.Bytes, &r.Bitrate); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListAuthorPosts is the profile grid: newest first, keyset on id, bounded.
func (s *Store) ListAuthorPosts(ctx context.Context, authorID, beforeID int64, limit int, includeProcessing bool, kind int16) ([]Post, error) {
	if limit <= 0 || limit > 50 {
		limit = 24
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	states := []int16{PostLive}
	visibilities := []int16{VisibilityPublic}
	if includeProcessing {
		states = append(states, PostProcessing, PostFailed, PostHidden)
		visibilities = append(visibilities, VisibilityFriends, VisibilityPrivate)
	}
	args := []any{authorID, beforeID, states, visibilities}
	q := `SELECT ` + postCols + ` FROM posts
	      WHERE author_id = $1 AND id < $2 AND state = ANY($3) AND visibility = ANY($4)`
	if kind == PostVideo || kind == PostPhoto || kind == PostText {
		args = append(args, kind)
		q += ` AND kind = $` + strconv.Itoa(len(args))
	}
	args = append(args, limit)
	q += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return scanPosts(rows)
}

// PostEdit is the set of fields an author may change after publishing. A nil
// field was not sent and is left alone, so the client can save one control
// without echoing the rest of the form back.
type PostEdit struct {
	Caption       *string
	Visibility    *int16
	AllowComments *bool
}

// UpdatePost applies an author's edit and returns the new row. Scoped to the
// author in the WHERE clause, so another account's id simply matches nothing —
// ownership is enforced by the query, not by a check the caller can forget.
// A removed post is not editable.
func (s *Store) UpdatePost(ctx context.Context, postID, authorID int64, e PostEdit) (Post, error) {
	return scanPost(s.pool.QueryRow(ctx,
		`UPDATE posts SET
		     caption        = coalesce($3, caption),
		     visibility     = coalesce($4, visibility),
		     allow_comments = coalesce($5, allow_comments)
		 WHERE id = $1 AND author_id = $2 AND state <> $6
		 RETURNING `+postCols,
		postID, authorID, e.Caption, e.Visibility, e.AllowComments, PostRemoved))
}

// DeletePost retires a post. A soft delete: the row stays so the counters that
// reference it (and any in-flight reads) keep resolving, but every feed and
// profile query filters on state, so it disappears everywhere at once. The
// bytes are reclaimed by the media reaper, not on the request path.
//
// Returns the post as it was, so the caller can tell the author's devices
// which id vanished and whether the feed head needs rebuilding.
func (s *Store) DeletePost(ctx context.Context, postID, authorID int64) (Post, error) {
	return scanPost(s.pool.QueryRow(ctx,
		`UPDATE posts SET state = $3, visibility = $4
		 WHERE id = $1 AND author_id = $2 AND state <> $3
		 RETURNING `+postCols,
		postID, authorID, PostRemoved, VisibilityPrivate))
}

// AdminSetPostRestricted hides a post from everyone except the author
// (state=hidden). Clearing it publishes again as live + public.
func (s *Store) AdminSetPostRestricted(ctx context.Context, postID, authorID int64, restricted bool) (Post, error) {
	if restricted {
		return scanPost(s.pool.QueryRow(ctx,
			`UPDATE posts SET state = $3 WHERE id = $1 AND author_id = $2 AND state <> $4
			 RETURNING `+postCols,
			postID, authorID, PostHidden, PostRemoved))
	}
	return scanPost(s.pool.QueryRow(ctx,
		`UPDATE posts SET state = $3, visibility = $4 WHERE id = $1 AND author_id = $2 AND state <> $5
		 RETURNING `+postCols,
		postID, authorID, PostLive, VisibilityPublic, PostRemoved))
}

// ─── jobs (outbox) ───────────────────────────────────────────────────────────

// Job is one unit of processing work.
type Job struct {
	ID       int64
	AssetID  int64
	PostID   int64
	Kind     int16
	Attempts int32
}

// ClaimJob takes the oldest runnable job for this worker, skipping rows other
// workers hold. Stale running locks (a worker that died mid-job) become
// claimable again after staleAfter.
func (s *Store) ClaimJob(ctx context.Context, worker string, staleAfter time.Duration) (Job, error) {
	var j Job
	err := s.pool.QueryRow(ctx,
		`WITH next AS (
		     SELECT id FROM media_jobs
		      WHERE run_after <= now()
		        AND (state = 1 OR (state = 2 AND locked_at < now() - $2::interval))
		      ORDER BY run_after, id
		      FOR UPDATE SKIP LOCKED
		      LIMIT 1
		 )
		 UPDATE media_jobs j
		    SET state = 2, locked_by = $1, locked_at = now(), attempts = attempts + 1, updated_at = now()
		   FROM next WHERE j.id = next.id
		 RETURNING j.id, j.asset_id, coalesce(j.post_id,0), j.kind, j.attempts`,
		worker, staleAfter.String(),
	).Scan(&j.ID, &j.AssetID, &j.PostID, &j.Kind, &j.Attempts)
	if noRows(err) {
		return Job{}, ErrNotFound
	}
	return j, err
}

// MarkAssetProcessing flips the asset to processing.
func (s *Store) MarkAssetProcessing(ctx context.Context, assetID int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE media_assets SET state = $2, attempts = attempts + 1 WHERE id = $1`, assetID, AssetProcessing)
	return err
}

// FinishJob commits the pipeline output in one transaction: renditions, probed
// dimensions, asset ready, post live, job done.
func (s *Store) FinishJob(ctx context.Context, job Job, sourceKey string, width, height, durationMs int32, sha []byte, rends []Rendition) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, r := range rends {
		if _, err := tx.Exec(ctx,
			`INSERT INTO media_renditions (asset_id, name, key, mime, width, height, bytes, bitrate)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 ON CONFLICT (asset_id, name) DO UPDATE SET
			   key = EXCLUDED.key, mime = EXCLUDED.mime, width = EXCLUDED.width,
			   height = EXCLUDED.height, bytes = EXCLUDED.bytes, bitrate = EXCLUDED.bitrate`,
			job.AssetID, r.Name, r.Key, r.Mime, r.Width, r.Height, r.Bytes, r.Bitrate,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE media_assets SET state = $2, width = $3, height = $4, duration_ms = $5, sha256 = $6,
		        source_key = $7, error = '', ready_at = now() WHERE id = $1`,
		job.AssetID, AssetReady, width, height, durationMs, sha, sourceKey,
	); err != nil {
		return err
	}
	if job.PostID != 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE posts SET state = $2, published_at = now() WHERE id = $1 AND state = $3`,
			job.PostID, PostLive, PostProcessing,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE media_jobs SET state = $2, error = '', updated_at = now() WHERE id = $1`, job.ID, JobDone,
	); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RetryJob releases a job for another attempt after a delay.
func (s *Store) RetryJob(ctx context.Context, job Job, after time.Duration, reason string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE media_jobs SET state = $2, run_after = now() + $3::interval, error = $4, locked_by = '', updated_at = now()
		 WHERE id = $1`, job.ID, JobQueued, after.String(), cutErr(reason))
	return err
}

// FailJob gives up: job failed, asset failed, post failed — the app shows a
// retry strip and the source stays for a manual re-run.
func (s *Store) FailJob(ctx context.Context, job Job, reason string) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	reason = cutErr(reason)
	if _, err := tx.Exec(ctx,
		`UPDATE media_jobs SET state = $2, error = $3, updated_at = now() WHERE id = $1`, job.ID, JobFailed, reason,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE media_assets SET state = $2, error = $3 WHERE id = $1`, job.AssetID, AssetFailed, reason,
	); err != nil {
		return err
	}
	if job.PostID != 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE posts SET state = $2 WHERE id = $1 AND state = $3`, job.PostID, PostFailed, PostProcessing,
		); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ExpireUploads aborts abandoned sessions and returns their ids so the caller
// can delete staging bytes.
func (s *Store) ExpireUploads(ctx context.Context, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE media_uploads SET state = $1
		  WHERE id IN (SELECT id FROM media_uploads WHERE state IN (1,2) AND expires_at < now() ORDER BY expires_at LIMIT $2)
		 RETURNING id`, UploadAborted, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func cutErr(s string) string {
	if len(s) > 500 {
		return s[:500]
	}
	return s
}
