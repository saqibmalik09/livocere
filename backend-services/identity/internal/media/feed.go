package media

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// feedHeadTTL bounds how stale the shared first page may be. Every open of the
// app reads the head; with N users that is N identical queries per second
// unless one process-wide copy answers them. Publishing a post invalidates it,
// so the TTL only matters for counter freshness, which the app corrects
// per-post as the user interacts.
const feedHeadTTL = 3 * time.Second

// feedPageSize is what one scroll of prefetch needs: enough that the pager has
// the next page before the user reaches it, small enough to arrive in one RTT.
const feedPageSize = 12

// headCache is the singleflight + TTL cache for the un-personalised head of the
// feed (posts only; viewer flags are stitched per caller). One goroutine
// refreshes, everyone else waits on it — a cold start never stampedes Postgres.
type headCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	posts   []store.Post
	expires time.Time
	loading chan struct{}
}

func newHeadCache(ttl time.Duration) *headCache { return &headCache{ttl: ttl} }

func (c *headCache) invalidate() {
	c.mu.Lock()
	c.expires = time.Time{}
	c.mu.Unlock()
}

// get returns the head page, loading it once when stale.
func (c *headCache) get(ctx context.Context, load func(context.Context) ([]store.Post, error)) ([]store.Post, error) {
	for {
		c.mu.Lock()
		if time.Now().Before(c.expires) {
			p := c.posts
			c.mu.Unlock()
			return p, nil
		}
		if c.loading != nil {
			wait := c.loading
			c.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		done := make(chan struct{})
		c.loading = done
		c.mu.Unlock()

		// Loader runs on a detached, bounded context: the waiter that triggered
		// it cancelling must not fail everyone queued behind it.
		lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		posts, err := load(lctx)
		cancel()

		c.mu.Lock()
		if err == nil {
			c.posts = posts
			c.expires = time.Now().Add(c.ttl)
		}
		c.loading = nil
		close(done)
		stale := c.posts
		c.mu.Unlock()
		if err != nil {
			// Ranking/DB down: serve the last good page rather than an error wall.
			if stale != nil {
				return stale, nil
			}
			return nil, err
		}
		return posts, nil
	}
}

// Feed is the For You page. cursor "" is the head (cached, shared); any other
// cursor is a keyset read below it. Viewer flags are always fresh per caller.
func (s *Service) Feed(ctx context.Context, viewerID int64, cursor string, limit int) ([]PostView, string, error) {
	if limit <= 0 || limit > 30 {
		limit = feedPageSize
	}
	var posts []store.Post
	var err error
	if cursor == "" {
		posts, err = s.feed.get(ctx, func(ctx context.Context) ([]store.Post, error) {
			return s.st.ListFeed(ctx, 0, feedPageSize)
		})
		if len(posts) > limit {
			posts = posts[:limit]
		}
	} else {
		before, perr := strconv.ParseInt(cursor, 10, 64)
		if perr != nil || before <= 0 {
			return nil, "", httpx.E(http.StatusBadRequest, "invalid_cursor", "That cursor is not valid.")
		}
		posts, err = s.st.ListFeed(ctx, before, limit)
	}
	if err != nil {
		return nil, "", err
	}
	out, err := s.loadMany(ctx, viewerID, posts)
	if err != nil {
		return nil, "", err
	}
	// The head page is `feedPageSize` long; a shorter one means the table ended.
	next := ""
	if len(posts) > 0 && (cursor != "" && len(posts) == limit || cursor == "" && len(posts) == feedPageSize) {
		next = strconv.FormatInt(posts[len(posts)-1].ID, 10)
	}
	return out, next, nil
}

// ReactionView is the ack for a like/save: the authoritative count so the
// optimistic number on the device snaps to truth.
type ReactionView struct {
	PostID string `json:"post_id"`
	On     bool   `json:"on"`
	Count  int32  `json:"count"`
}

// React sets or clears a like ("like") or save ("save"). Idempotent.
func (s *Service) React(ctx context.Context, userID, postID int64, kind string, on bool) (ReactionView, error) {
	count, err := s.st.SetReaction(ctx, kind, postID, userID, on)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ReactionView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return ReactionView{}, err
	}
	view := ReactionView{PostID: strconv.FormatInt(postID, 10), On: on, Count: count}
	// Everyone with this post open sees the counter move.
	s.hub.Publish(live.PostTopic(postID), live.Event{Kind: live.KindCounts, Rev: 0,
		Data: map[string]any{"post_id": view.PostID, kind: count}})
	return view, nil
}

// SubscribePost opens a stream for one post's comment sheet.
func (s *Service) SubscribePost(postID int64) *live.Sub { return s.hub.Subscribe(live.PostTopic(postID)) }

// CommentView is one comment with its author.
type CommentView struct {
	ID        string      `json:"id"`
	PostID    string      `json:"post_id"`
	ParentID  string      `json:"parent_id,omitempty"`
	Author    *AuthorView `json:"author,omitempty"`
	Body      string      `json:"body"`
	Likes     int32       `json:"likes"`
	CreatedAt string      `json:"created_at"`
}

// maxCommentRunes matches the CHECK on post_comments.body.
const maxCommentRunes = 1000

// Comment adds a comment; returns it and the post's new comment count.
func (s *Service) Comment(ctx context.Context, userID, postID, parentID int64, body string) (CommentView, int32, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return CommentView{}, 0, httpx.E(http.StatusUnprocessableEntity, "empty_comment", "Write something first.")
	}
	if utf8.RuneCountInString(body) > maxCommentRunes {
		return CommentView{}, 0, httpx.E(http.StatusUnprocessableEntity, "comment_too_long",
			fmt.Sprintf("Comments can be up to %d characters.", maxCommentRunes))
	}
	c, count, err := s.st.AddComment(ctx, store.Comment{ID: s.ids(), PostID: postID, UserID: userID, ParentID: parentID, Body: body})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			return CommentView{}, 0, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		case errors.Is(err, store.ErrCommentsOff):
			return CommentView{}, 0, httpx.E(http.StatusForbidden, "comments_off", "Comments are turned off on this post.")
		}
		return CommentView{}, 0, err
	}
	views, err := s.commentViews(ctx, []store.Comment{c})
	if err != nil {
		return CommentView{}, 0, err
	}
	// Realtime: every sheet open on this post gets the comment and the new count.
	s.hub.Publish(live.PostTopic(postID), live.Event{Kind: live.KindComment, Rev: c.ID,
		Data: map[string]any{"comment": views[0], "count": count}})
	return views[0], count, nil
}

// Comments pages a post's comments, newest first.
func (s *Service) Comments(ctx context.Context, postID int64, cursor string, limit int) ([]CommentView, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	before, _ := strconv.ParseInt(cursor, 10, 64)
	list, err := s.st.ListComments(ctx, postID, before, limit)
	if err != nil {
		return nil, "", err
	}
	views, err := s.commentViews(ctx, list)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(list) == limit && len(list) > 0 {
		next = strconv.FormatInt(list[len(list)-1].ID, 10)
	}
	return views, next, nil
}

func (s *Service) commentViews(ctx context.Context, list []store.Comment) ([]CommentView, error) {
	ids := make([]int64, 0, len(list))
	seen := map[int64]bool{}
	for _, c := range list {
		if !seen[c.UserID] {
			seen[c.UserID] = true
			ids = append(ids, c.UserID)
		}
	}
	authors, err := s.st.AuthorsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]CommentView, 0, len(list))
	for _, c := range list {
		v := CommentView{
			ID: strconv.FormatInt(c.ID, 10), PostID: strconv.FormatInt(c.PostID, 10),
			Body: c.Body, Likes: c.LikeCount, CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		}
		if c.ParentID != 0 {
			v.ParentID = strconv.FormatInt(c.ParentID, 10)
		}
		if a, ok := authors[c.UserID]; ok {
			v.Author = &AuthorView{
				ID: strconv.FormatInt(a.ID, 10), Username: a.Username, FullName: a.FullName,
				AvatarURL: a.AvatarURL, Verified: a.Verified,
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// CreateText publishes a text post. Live at once — nothing to process.
func (s *Service) CreateText(ctx context.Context, userID int64, in CompleteInput) (PostView, error) {
	caption := strings.TrimSpace(in.Caption)
	if caption == "" {
		return PostView{}, httpx.E(http.StatusUnprocessableEntity, "empty_post", "Write something first.")
	}
	if utf8.RuneCountInString(caption) > s.limits.MaxCaption {
		return PostView{}, httpx.E(http.StatusUnprocessableEntity, "caption_too_long",
			fmt.Sprintf("Posts can be up to %d characters.", s.limits.MaxCaption))
	}
	vis, err := parseVisibility(in.Visibility)
	if err != nil {
		return PostView{}, err
	}
	p, err := s.st.CreateTextPost(ctx, store.Post{
		ID: s.ids(), AuthorID: userID, Caption: caption, Visibility: vis,
		AllowComments: in.AllowComments == nil || *in.AllowComments,
	})
	if err != nil {
		return PostView{}, err
	}
	if vis == store.VisibilityPublic {
		s.feed.invalidate()
	}
	view, err := s.load(ctx, userID, p)
	if err != nil {
		return PostView{}, err
	}
	s.hub.Publish(userID, live.Event{Kind: live.KindPost, Rev: p.ID, Data: view})
	return view, nil
}

func parseVisibility(v string) (int16, error) {
	switch v {
	case "", "public":
		return store.VisibilityPublic, nil
	case "friends":
		return store.VisibilityFriends, nil
	case "private":
		return store.VisibilityPrivate, nil
	}
	return 0, httpx.E(http.StatusUnprocessableEntity, "invalid_visibility", "Visibility is not valid.")
}
