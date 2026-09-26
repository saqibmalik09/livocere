package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ─── feed reads ──────────────────────────────────────────────────────────────

// ListFeed is the For You candidate read: live public posts, newest first,
// keyset on id. It hits posts_feed_idx only. Ranking, when it arrives, takes
// these rows as input; nothing about the storage contract changes.
func (s *Store) ListFeed(ctx context.Context, beforeID int64, limit int) ([]Post, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+postCols+` FROM posts
		 WHERE state = $1 AND visibility = $2 AND id < $3
		 ORDER BY id DESC LIMIT $4`, PostLive, VisibilityPublic, beforeID, limit)
	if err != nil {
		return nil, err
	}
	return scanPosts(rows)
}

// ListReactedPosts is the owner's "liked" / "saved" tab: the posts they put a
// row against, newest reaction first, keyset on post_id. It reads
// post_likes_user_idx / post_saves_user_idx and joins each post by primary
// key, so the page costs the same whether they reacted ten times or a million.
//
// A post that has since been deleted or hidden simply drops out of the join;
// the tab never shows a tombstone.
func (s *Store) ListReactedPosts(ctx context.Context, table string, userID, beforeID int64, limit int) ([]Post, error) {
	var rowsTable string
	switch table {
	case "like":
		rowsTable = "post_likes"
	case "save":
		rowsTable = "post_saves"
	default:
		return nil, ErrNotFound
	}
	if limit <= 0 || limit > 50 {
		limit = 24
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+postColsP+` FROM `+rowsTable+` r
		 JOIN posts p ON p.id = r.post_id
		 WHERE r.user_id = $1 AND r.post_id < $2 AND p.state = $3
		   AND (p.visibility = $4 OR p.author_id = $1)
		 ORDER BY r.post_id DESC LIMIT $5`,
		userID, beforeID, PostLive, VisibilityPublic, limit)
	if err != nil {
		return nil, err
	}
	return scanPosts(rows)
}

// AssetsByIDs loads a page's assets in one round trip.
func (s *Store) AssetsByIDs(ctx context.Context, ids []int64) (map[int64]Asset, error) {
	out := make(map[int64]Asset, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, owner_id, kind, state, source_key, source_bytes, mime, width, height, duration_ms,
		        captured_at, attempts, error, created_at, ready_at
		 FROM media_assets WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Asset
		if err := rows.Scan(&a.ID, &a.OwnerID, &a.Kind, &a.State, &a.SourceKey, &a.SourceBytes, &a.Mime, &a.Width, &a.Height,
			&a.DurationMs, &a.CapturedAt, &a.Attempts, &a.Error, &a.CreatedAt, &a.ReadyAt); err != nil {
			return nil, err
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}

// RenditionsByAssets loads every produced file for a page of assets at once.
func (s *Store) RenditionsByAssets(ctx context.Context, assetIDs []int64) (map[int64][]Rendition, error) {
	out := make(map[int64][]Rendition, len(assetIDs))
	if len(assetIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT asset_id, name, key, mime, width, height, bytes, bitrate
		 FROM media_renditions WHERE asset_id = ANY($1) ORDER BY asset_id, name`, assetIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var r Rendition
		if err := rows.Scan(&id, &r.Name, &r.Key, &r.Mime, &r.Width, &r.Height, &r.Bytes, &r.Bitrate); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// Author is the slice of a profile a feed card shows.
type Author struct {
	ID            int64
	Username      string
	FullName      string
	AvatarURL     string
	Verified      bool
	FollowerCount int32
	// Status is the one-line "what's on your mind": it belongs to the person,
	// so it travels with them onto a card, a search hit or a chat header.
	Status string
	// FrameKey/FrameMime: the avatar frame the person is wearing (their one
	// active, unexpired frame-kind user_frames row). Travels with every people
	// list so any avatar anywhere can draw the ring without another read.
	FrameKey  string
	FrameMime string
	// BadgeKey/BadgeMime: the badge worn next to the name, same contract.
	BadgeKey  string
	BadgeMime string
	// SentCoins / ReceivedCoins: lifetime gifting, so the level picture next
	// to a name is a lookup in the cached ladder, never another read.
	SentCoins     int64
	ReceivedCoins int64
}

// authorCols is the Author projection; every people list uses it. The frame
// and badge pairs are correlated probes on the partial (user_id, kind)
// one-active index — one row each, pennies next to the join they ride on.
const authorCols = `u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
	u.email_verified_at IS NOT NULL, u.follower_count, coalesce(p.status,''),
	coalesce((SELECT si.asset_key FROM user_frames uf JOIN store_items si ON si.id = uf.item_id
	          WHERE uf.user_id = u.id AND uf.kind = 'frame' AND uf.active AND (uf.expires_at IS NULL OR uf.expires_at > now()) LIMIT 1), ''),
	coalesce((SELECT si.asset_mime FROM user_frames uf JOIN store_items si ON si.id = uf.item_id
	          WHERE uf.user_id = u.id AND uf.kind = 'frame' AND uf.active AND (uf.expires_at IS NULL OR uf.expires_at > now()) LIMIT 1), ''),
	coalesce((SELECT si.asset_key FROM user_frames uf JOIN store_items si ON si.id = uf.item_id
	          WHERE uf.user_id = u.id AND uf.kind = 'badge' AND uf.active AND (uf.expires_at IS NULL OR uf.expires_at > now()) LIMIT 1), ''),
	coalesce((SELECT si.asset_mime FROM user_frames uf JOIN store_items si ON si.id = uf.item_id
	          WHERE uf.user_id = u.id AND uf.kind = 'badge' AND uf.active AND (uf.expires_at IS NULL OR uf.expires_at > now()) LIMIT 1), ''),
	coalesce((SELECT t.sent_coins FROM user_gift_totals t WHERE t.user_id = u.id), 0),
	coalesce((SELECT t.received_coins FROM user_gift_totals t WHERE t.user_id = u.id), 0)`

func scanAuthor(row rowScanner) (Author, error) {
	var a Author
	err := row.Scan(&a.ID, &a.Username, &a.FullName, &a.AvatarURL, &a.Verified, &a.FollowerCount, &a.Status,
		&a.FrameKey, &a.FrameMime, &a.BadgeKey, &a.BadgeMime, &a.SentCoins, &a.ReceivedCoins)
	return a, err
}

// AuthorsByIDs loads the authors of a page in one read.
func (s *Store) AuthorsByIDs(ctx context.Context, ids []int64) (map[int64]Author, error) {
	out := make(map[int64]Author, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+authorCols+`
		 FROM users u LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAuthor(rows)
		if err != nil {
			return nil, err
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}

// ViewerFlags answers "which of these did I like / save" for a page in two
// primary-key probes.
func (s *Store) ViewerFlags(ctx context.Context, userID int64, postIDs []int64) (liked, saved map[int64]bool, err error) {
	liked = make(map[int64]bool, len(postIDs))
	saved = make(map[int64]bool, len(postIDs))
	if userID == 0 || len(postIDs) == 0 {
		return liked, saved, nil
	}
	if err = s.markFlags(ctx, `SELECT post_id FROM post_likes WHERE user_id = $1 AND post_id = ANY($2)`, userID, postIDs, liked); err != nil {
		return nil, nil, err
	}
	if err = s.markFlags(ctx, `SELECT post_id FROM post_saves WHERE user_id = $1 AND post_id = ANY($2)`, userID, postIDs, saved); err != nil {
		return nil, nil, err
	}
	return liked, saved, nil
}

func (s *Store) markFlags(ctx context.Context, sql string, userID int64, ids []int64, into map[int64]bool) error {
	rows, err := s.pool.Query(ctx, sql, userID, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		into[id] = true
	}
	return rows.Err()
}

// ─── engagement writes ───────────────────────────────────────────────────────

// Counts is every display counter on a post row, read back together.
//
// A reaction returns all of them, not just the one it moved: the realtime event
// it publishes is then enough on its own to repaint a card's whole rail, so a
// viewer who was not the one tapping does not need a follow-up read to learn
// the other numbers.
type Counts struct {
	Likes    int32
	Comments int32
	Saves    int32
	Shares   int32
	Views    int64
}

const countCols = `like_count, comment_count, save_count, share_count, view_count`

func scanCounts(row rowScanner) (Counts, error) {
	var c Counts
	err := row.Scan(&c.Likes, &c.Comments, &c.Saves, &c.Shares, &c.Views)
	return c, err
}

// SetReaction flips a like or save. Idempotent: liking twice is one like. The
// counter moves only when a row actually appears or disappears, in the same
// transaction, so display and truth cannot diverge. Returns every counter.
func (s *Store) SetReaction(ctx context.Context, table string, postID, userID int64, on bool) (Counts, error) {
	var rowsTable, counter string
	switch table {
	case "like":
		rowsTable, counter = "post_likes", "like_count"
	case "save":
		rowsTable, counter = "post_saves", "save_count"
	default:
		return Counts{}, ErrNotFound
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Counts{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Only live posts take reactions; the lock serialises counter updates.
	var state int16
	if err := tx.QueryRow(ctx, `SELECT state FROM posts WHERE id = $1 FOR UPDATE`, postID).Scan(&state); err != nil {
		if noRows(err) {
			return Counts{}, ErrNotFound
		}
		return Counts{}, err
	}
	if state != PostLive {
		return Counts{}, ErrNotFound
	}
	var changed int64
	if on {
		tag, err := tx.Exec(ctx,
			`INSERT INTO `+rowsTable+` (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, postID, userID)
		if err != nil {
			return Counts{}, err
		}
		changed = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `DELETE FROM `+rowsTable+` WHERE post_id = $1 AND user_id = $2`, postID, userID)
		if err != nil {
			return Counts{}, err
		}
		changed = -tag.RowsAffected()
	}
	var counts Counts
	if changed != 0 {
		counts, err = scanCounts(tx.QueryRow(ctx,
			`UPDATE posts SET `+counter+` = GREATEST(0, `+counter+` + $2) WHERE id = $1 RETURNING `+countCols,
			postID, changed))
	} else {
		counts, err = scanCounts(tx.QueryRow(ctx, `SELECT `+countCols+` FROM posts WHERE id = $1`, postID))
	}
	if err != nil {
		return Counts{}, err
	}
	return counts, tx.Commit(ctx)
}

// ErrOwnPost means the author tried to act on their own post where that would
// be meaningless (counting a view of it).
var ErrOwnPost = errors.New("store: own post")

// MarkView records that userID watched enough of postID to count, and returns
// every counter plus the post's author (who needs the new total pushed to
// them, and whose read would otherwise cost a second query).
//
// Idempotent on the primary key: the second call for the same pair inserts
// nothing and moves nothing, so the number is "people who watched it", not
// "times a client sent a request". The author's own watch is refused — a
// creator's view of their own post is not reach.
func (s *Store) MarkView(ctx context.Context, postID, userID int64) (Counts, int64, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Counts{}, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The lock serialises the counter the same way a like does.
	var state int16
	var authorID int64
	if err := tx.QueryRow(ctx,
		`SELECT state, author_id FROM posts WHERE id = $1 FOR UPDATE`, postID,
	).Scan(&state, &authorID); err != nil {
		if noRows(err) {
			return Counts{}, 0, ErrNotFound
		}
		return Counts{}, 0, err
	}
	if state != PostLive {
		return Counts{}, 0, ErrNotFound
	}
	if authorID == userID {
		return Counts{}, authorID, ErrOwnPost
	}
	tag, err := tx.Exec(ctx,
		`INSERT INTO post_views (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, postID, userID)
	if err != nil {
		return Counts{}, 0, err
	}
	var counts Counts
	if tag.RowsAffected() == 1 {
		counts, err = scanCounts(tx.QueryRow(ctx,
			`UPDATE posts SET view_count = view_count + 1 WHERE id = $1 RETURNING `+countCols, postID))
	} else {
		counts, err = scanCounts(tx.QueryRow(ctx, `SELECT `+countCols+` FROM posts WHERE id = $1`, postID))
	}
	if err != nil {
		return Counts{}, 0, err
	}
	return counts, authorID, tx.Commit(ctx)
}

// Comment is one visible comment.
type Comment struct {
	ID        int64
	PostID    int64
	UserID    int64
	ParentID  int64
	Body      string
	LikeCount int32
	CreatedAt time.Time
}

// AddComment inserts a comment and bumps the post counter atomically. Returns
// the stored comment and every counter, so the realtime event it triggers can
// repaint the whole rail.
func (s *Store) AddComment(ctx context.Context, c Comment) (Comment, Counts, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Comment{}, Counts{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var state int16
	var allow bool
	if err := tx.QueryRow(ctx, `SELECT state, allow_comments FROM posts WHERE id = $1 FOR UPDATE`, c.PostID).Scan(&state, &allow); err != nil {
		if noRows(err) {
			return Comment{}, Counts{}, ErrNotFound
		}
		return Comment{}, Counts{}, err
	}
	if state != PostLive {
		return Comment{}, Counts{}, ErrNotFound
	}
	if !allow {
		return Comment{}, Counts{}, ErrCommentsOff
	}
	var parent *int64
	if c.ParentID != 0 {
		parent = &c.ParentID
	}
	if err := tx.QueryRow(ctx,
		`INSERT INTO post_comments (id, post_id, user_id, parent_id, body) VALUES ($1, $2, $3, $4, $5)
		 RETURNING created_at`, c.ID, c.PostID, c.UserID, parent, c.Body,
	).Scan(&c.CreatedAt); err != nil {
		return Comment{}, Counts{}, err
	}
	counts, err := scanCounts(tx.QueryRow(ctx,
		`UPDATE posts SET comment_count = comment_count + 1 WHERE id = $1 RETURNING `+countCols, c.PostID))
	if err != nil {
		return Comment{}, Counts{}, err
	}
	return c, counts, tx.Commit(ctx)
}

// ListComments pages a post's visible comments, keyset paged.
//
// `top` orders by likes then id, which needs a two-part cursor: ordering on a
// non-unique column alone would repeat or skip rows at a page boundary. Both
// orders are still index reads — no OFFSET, no sort of the whole thread.
func (s *Store) ListComments(ctx context.Context, postID, beforeID int64, limit int, top bool, beforeLikes int32) ([]Comment, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	sql := `SELECT id, post_id, user_id, coalesce(parent_id,0), body, like_count, created_at
		 FROM post_comments WHERE post_id = $1 AND state = 1 AND id < $2
		 ORDER BY id DESC LIMIT $3`
	args := []any{postID, beforeID, limit}
	if top {
		sql = `SELECT id, post_id, user_id, coalesce(parent_id,0), body, like_count, created_at
		 FROM post_comments
		 WHERE post_id = $1 AND state = 1 AND (like_count, id) < ($4, $2)
		 ORDER BY like_count DESC, id DESC LIMIT $3`
		args = append(args, beforeLikes)
	}
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Comment
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.PostID, &c.UserID, &c.ParentID, &c.Body, &c.LikeCount, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateTextPost publishes a text-only post; it is live immediately because
// there is nothing to process.
func (s *Store) CreateTextPost(ctx context.Context, p Post) (Post, error) {
	return scanPost(s.pool.QueryRow(ctx,
		`INSERT INTO posts (id, author_id, kind, caption, visibility, allow_comments, allow_duet, state, published_at)
		 VALUES ($1, $2, $3, $4, $5, $6, false, $7, now())
		 RETURNING `+postCols,
		p.ID, p.AuthorID, PostText, p.Caption, p.Visibility, p.AllowComments, PostLive))
}
