package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ─── stories ─────────────────────────────────────────────────────────────────

// Story kinds and audiences, as stored.
const (
	StoryImage int16 = 1
	StoryVideo int16 = 2
	StoryText  int16 = 3

	StoryPublic  int16 = 1
	StoryFriends int16 = 2
	StoryOnlyMe  int16 = 3
)

// Story is one row plus whether the reading viewer has seen it.
type Story struct {
	ID        int64
	UserID    int64
	Kind      int16
	MediaKey  string
	Text      string
	Bg        string
	Audience  int16
	ViewCount int32
	CreatedAt time.Time
	ExpiresAt time.Time
	Seen      bool
}

const storyCols = `s.id, s.user_id, s.kind, s.media_key, s.text, s.bg, s.audience, s.view_count, s.created_at, s.expires_at`

// AddStory writes one story.
func (s *Store) AddStory(ctx context.Context, st Story) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO stories (id, user_id, kind, media_key, text, bg, audience, created_at, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		st.ID, st.UserID, st.Kind, st.MediaKey, st.Text, st.Bg, st.Audience, st.CreatedAt, st.ExpiresAt)
	return err
}

// StoryAudienceIDs lists who may see a new story by poster: their followers,
// narrowed to mutuals when friendsOnly. Bounded — this feeds a realtime nudge
// to phones that are on right now, not a delivery guarantee; the rail read
// is the source of truth for anyone past the cap.
func (s *Store) StoryAudienceIDs(ctx context.Context, poster int64, friendsOnly bool, limit int) ([]int64, error) {
	if limit <= 0 {
		limit = 5000
	}
	rows, err := s.pool.Query(ctx,
		`SELECT f.follower_id FROM follows f
		 WHERE f.followee_id = $1
		   AND ($2 = false OR EXISTS (SELECT 1 FROM follows f2 WHERE f2.follower_id = $1 AND f2.followee_id = f.follower_id))
		 ORDER BY f.created_at DESC
		 LIMIT $3`, poster, friendsOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, 64)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// DeleteStory soft-deletes the owner's story; false when it is not theirs.
func (s *Store) DeleteStory(ctx context.Context, owner, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`UPDATE stories SET deleted_at = now() WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`, id, owner)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// storyVisible is the audience rule as SQL, for viewer $1: the poster's own
// stories always; otherwise only posters the viewer follows, and of those
// public ones or friends-only ones where the poster follows the viewer back.
const storyVisible = `(s.user_id = $1 OR (
	EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = $1 AND f.followee_id = s.user_id)
	AND (s.audience = 1 OR (s.audience = 2 AND
		EXISTS (SELECT 1 FROM follows f2 WHERE f2.follower_id = s.user_id AND f2.followee_id = $1)))))`

// LiveStories lists every unexpired story the viewer may see, oldest first
// within each poster. userID > 0 narrows to one poster (their profile ring).
func (s *Store) LiveStories(ctx context.Context, viewer, userID int64, limit int) ([]Story, error) {
	if limit <= 0 || limit > 1000 {
		limit = 600
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+storyCols+`,
		        EXISTS (SELECT 1 FROM story_views v WHERE v.story_id = s.id AND v.viewer_id = $1) AS seen
		 FROM stories s
		 WHERE s.deleted_at IS NULL AND s.expires_at > now()
		   AND ($2 = 0 OR s.user_id = $2)
		   AND `+storyVisible+`
		 ORDER BY s.user_id, s.id
		 LIMIT $3`, viewer, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Story, 0, 32)
	for rows.Next() {
		var st Story
		if err := rows.Scan(&st.ID, &st.UserID, &st.Kind, &st.MediaKey, &st.Text, &st.Bg, &st.Audience,
			&st.ViewCount, &st.CreatedAt, &st.ExpiresAt, &st.Seen); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// StoryByID reads one story the viewer may see (owner sees their own even
// after expiry, for the viewer list). ok=false when hidden or gone.
func (s *Store) StoryByID(ctx context.Context, viewer, id int64) (Story, bool, error) {
	var st Story
	err := s.pool.QueryRow(ctx,
		`SELECT `+storyCols+`,
		        EXISTS (SELECT 1 FROM story_views v WHERE v.story_id = s.id AND v.viewer_id = $1) AS seen
		 FROM stories s
		 WHERE s.id = $2 AND s.deleted_at IS NULL
		   AND (s.user_id = $1 OR s.expires_at > now())
		   AND `+storyVisible, viewer, id).
		Scan(&st.ID, &st.UserID, &st.Kind, &st.MediaKey, &st.Text, &st.Bg, &st.Audience,
			&st.ViewCount, &st.CreatedAt, &st.ExpiresAt, &st.Seen)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Story{}, false, nil
		}
		return Story{}, false, err
	}
	return st, true, nil
}

// MarkStoryViewed records one view; true the first time this viewer sees it
// (the count moves and the poster is told), false on a replay.
func (s *Store) MarkStoryViewed(ctx context.Context, id, viewer int64) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO story_views (story_id, viewer_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, viewer)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	_, err = s.pool.Exec(ctx, `UPDATE stories SET view_count = view_count + 1 WHERE id = $1`, id)
	return true, err
}

// StoryView is one "seen by" row.
type StoryView struct {
	ViewerID int64
	ViewedAt time.Time
}

// StoryViewers lists who saw a story, newest first.
func (s *Store) StoryViewers(ctx context.Context, id int64, limit int) ([]StoryView, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT viewer_id, viewed_at FROM story_views WHERE story_id = $1 ORDER BY viewed_at DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StoryView, 0, 16)
	for rows.Next() {
		var v StoryView
		if err := rows.Scan(&v.ViewerID, &v.ViewedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// SweepStories removes stories a day past expiry, a bounded batch at a
// time, and returns the media keys so the objects can go too.
func (s *Store) SweepStories(ctx context.Context, limit int) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`DELETE FROM stories WHERE id IN (
		     SELECT id FROM stories WHERE expires_at < now() - interval '1 day' ORDER BY expires_at LIMIT $1)
		 RETURNING media_key`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := make([]string, 0, limit)
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		if k != "" {
			keys = append(keys, k)
		}
	}
	return keys, rows.Err()
}

// ─── activity lane ───────────────────────────────────────────────────────────

// Activity is one thing that happened to a person.
type Activity struct {
	ID        int64
	UserID    int64
	Kind      string
	ActorID   int64
	RefID     int64
	CreatedAt time.Time
}

// AddActivity writes one row; false when the same actor already did this
// same thing to this same ref (a story replay is not a second notice).
func (s *Store) AddActivity(ctx context.Context, a Activity) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO activities (id, user_id, kind, actor_id, ref_id) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, kind, actor_id, ref_id) DO NOTHING`,
		a.ID, a.UserID, a.Kind, a.ActorID, a.RefID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// Activities pages a person's lane newest first; cursor is the last id of
// the previous page (0 = start).
func (s *Store) Activities(ctx context.Context, user, cursor int64, limit int) ([]Activity, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, kind, actor_id, ref_id, created_at FROM activities
		 WHERE user_id = $1 AND ($2 = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, user, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Activity, 0, limit)
	for rows.Next() {
		var a Activity
		if err := rows.Scan(&a.ID, &a.UserID, &a.Kind, &a.ActorID, &a.RefID, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
