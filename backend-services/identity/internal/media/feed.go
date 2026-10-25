package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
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

// ReactionView is the ack for a like/save: the authoritative counters so the
// optimistic number on the device snaps to truth. `Count` is the counter the
// caller just moved; `Counts` is the whole rail, which is what a viewer who did
// not tap needs.
type ReactionView struct {
	PostID string     `json:"post_id"`
	On     bool       `json:"on"`
	Count  int32      `json:"count"`
	Counts CountsView `json:"counts"`
}

// countsEvent is the realtime payload for a counter move. It carries every
// number, so one frame repaints a card's whole rail with no follow-up read.
func countsEvent(postID int64, c CountsView) live.Event {
	id := strconv.FormatInt(postID, 10)
	return live.Event{Kind: live.KindCounts, Rev: 0, Data: map[string]any{
		"post_id": id,
		// Per-kind keys the older clients read, plus the full set.
		"like":   c.Likes,
		"save":   c.Saves,
		"counts": c,
	}}
}

func countsView(c store.Counts) CountsView {
	return CountsView{Likes: c.Likes, Comments: c.Comments, Saves: c.Saves, Shares: c.Shares, Views: c.Views}
}

// React sets or clears a like ("like") or save ("save"). Idempotent.
func (s *Service) React(ctx context.Context, userID, postID int64, kind string, on bool) (ReactionView, error) {
	counts, author, changed, err := s.st.SetReaction(ctx, kind, postID, userID, on)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ReactionView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return ReactionView{}, err
	}
	cv := countsView(counts)
	own := cv.Likes
	if kind == "save" {
		own = cv.Saves
	}
	view := ReactionView{PostID: strconv.FormatInt(postID, 10), On: on, Count: own, Counts: cv}
	// Everyone with this post on screen sees the counter move, not just the
	// device that tapped.
	s.hub.Publish(live.PostTopic(postID), countsEvent(postID, cv))
	// The author's grid is not on the post topic while a stranger reacts:
	// their own stream carries the number too, and the lane row that says
	// who. Only a first like/save is news; un-liking and re-liking is not
	// (the lane's (user, kind, actor, ref) uniqueness would drop it anyway).
	if changed {
		s.hub.Publish(author, countsEvent(postID, cv))
		if on {
			what := ActivityPostLike
			if kind == "save" {
				what = ActivityPostSave
			}
			s.notify(ctx, author, what, userID, postID)
		}
	}
	return view, nil
}

// ViewThresholdPct is how much of a clip has to be watched before it counts.
//
// It lives here, and is reported in /v1/config, so "a view" means the same
// thing on every platform and can be re-tuned without shipping an app.
const ViewThresholdPct = 20

// ViewView is the ack for a counted watch.
type ViewView struct {
	PostID string     `json:"post_id"`
	Counts CountsView `json:"counts"`
}

// View records that the viewer watched enough of a post to count, and pushes
// the new total to everyone holding it on screen.
//
// The threshold (how much of a clip is "watched") is a client decision because
// only the client knows playback position; the server's job is to make the
// count honest, which it does by storing one row per (post, viewer): a client
// that sends this every loop still moves the number once.
//
// Two outcomes are success with nothing to publish: the viewer already
// counted, and the author watching their own post. Neither is an error the app
// should surface, so both return the current counters.
func (s *Service) View(ctx context.Context, userID, postID int64) (ViewView, error) {
	counts, authorID, err := s.st.MarkView(ctx, postID, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return ViewView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
	case errors.Is(err, store.ErrOwnPost):
		// Nothing was counted and nothing changed, so there is nothing to push.
		return ViewView{PostID: strconv.FormatInt(postID, 10)}, nil
	case err != nil:
		return ViewView{}, err
	}
	cv := countsView(counts)
	s.hub.Publish(live.PostTopic(postID), countsEvent(postID, cv))
	// The author's grid shows this number and they are not subscribed to the
	// post topic while a stranger watches, so push it to them as well.
	s.hub.Publish(authorID, countsEvent(postID, cv))
	return ViewView{PostID: strconv.FormatInt(postID, 10), Counts: cv}, nil
}

// Share counts a share (to chat, story, or an outside app — the client calls
// this once whichever lane it used) and pushes the new rail everywhere, same
// as View. Idempotent per (post, sharer).
func (s *Service) Share(ctx context.Context, userID, postID int64) (ViewView, error) {
	counts, authorID, err := s.st.SharePost(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ViewView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return ViewView{}, err
	}
	cv := countsView(counts)
	s.hub.Publish(live.PostTopic(postID), countsEvent(postID, cv))
	s.hub.Publish(authorID, countsEvent(postID, cv))
	return ViewView{PostID: strconv.FormatInt(postID, 10), Counts: cv}, nil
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
	ImageKey  string      `json:"image_key,omitempty"`
	Likes     int32       `json:"likes"`
	Liked     bool        `json:"liked,omitempty"`
	CreatedAt string      `json:"created_at"`
}

// maxCommentRunes matches the CHECK on post_comments.body.
const maxCommentRunes = 1000

// Activity kinds the comments feature writes onto people's lanes. Same wire
// contract as the stories lane: kind "activity" on the person's own stream.
const (
	ActivityPostComment = "post_comment"    // actor commented on your post ref_id
	ActivityReply       = "comment_reply"   // actor replied to your comment on post ref_id
	ActivityCommentLike = "comment_like"    // actor liked your comment on post ref_id
	ActivityPostLike    = "post_like"       // actor liked your post ref_id
	ActivityPostSave    = "post_save"       // actor saved your post ref_id
	ActivityMention     = "comment_mention" // actor mentioned you in a comment on post ref_id
)

// maxMentions bounds how many people one comment can @-mention; anything past
// it is plain text. Keeps a spam comment from fanning out to a thousand lanes.
const maxMentions = 5

// commentImagePrefix roots comment picture keys: comments/{userID}/{ms}.{ext}.
const commentImagePrefix = "comments"

// maxCommentImage bounds one comment picture; the app downscales to fit.
const maxCommentImage = 4 << 20

// Comment adds a comment; returns it and the post's new comment count. An
// image comment may have an empty body; imageKey must come from
// PutCommentImage under the caller's own prefix.
func (s *Service) Comment(ctx context.Context, userID, postID, parentID int64, body, imageKey string) (CommentView, int32, error) {
	body = strings.TrimSpace(body)
	if imageKey != "" && !ownsCommentImage(userID, imageKey) {
		return CommentView{}, 0, httpx.E(http.StatusForbidden, "invalid_image", "That picture is not yours to attach.")
	}
	if body == "" && imageKey == "" {
		return CommentView{}, 0, httpx.E(http.StatusUnprocessableEntity, "empty_comment", "Write something first.")
	}
	if utf8.RuneCountInString(body) > maxCommentRunes {
		return CommentView{}, 0, httpx.E(http.StatusUnprocessableEntity, "comment_too_long",
			fmt.Sprintf("Comments can be up to %d characters.", maxCommentRunes))
	}
	c, counts, refs, err := s.st.AddComment(ctx,
		store.Comment{ID: s.ids(), PostID: postID, UserID: userID, ParentID: parentID, Body: body, ImageKey: imageKey})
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
	cv := countsView(counts)
	// Realtime: every sheet open on this post gets the comment and the new count,
	// and every card on screen gets the whole rail.
	s.hub.Publish(live.PostTopic(postID), live.Event{Kind: live.KindComment, Rev: c.ID,
		Data: map[string]any{"comment": views[0], "count": cv.Comments, "counts": cv}})
	// Activity lane: the post's owner hears about the comment; a reply also
	// tells the parent comment's writer. When they are the same person the
	// reply notice alone carries it — one lane row per thing that happened.
	pc := commentPush{actor: views[0].Author.displayName(), postID: postID, commentID: c.ID, body: body}
	if c.ParentID != 0 && refs.ParentAuthor != 0 && refs.ParentAuthor != userID {
		s.notify(ctx, refs.ParentAuthor, ActivityReply, userID, postID)
		pc.send(ctx, s.push, refs.ParentAuthor, push.CatReplies)
	}
	if refs.PostAuthor != userID && !(c.ParentID != 0 && refs.ParentAuthor == refs.PostAuthor) {
		s.notify(ctx, refs.PostAuthor, ActivityPostComment, userID, postID)
		pc.send(ctx, s.push, refs.PostAuthor, push.CatComments)
	}
	// @handles in the body: each named person hears about it once, unless
	// the comment already reached them as the post's or parent's author.
	if names := mentions(body, maxMentions); len(names) > 0 {
		ids, err := s.st.IDsByUsernames(ctx, names)
		if err != nil {
			slog.Warn("media: mentions", "err", err)
		}
		for _, id := range ids {
			if id == userID || id == refs.PostAuthor || (c.ParentID != 0 && id == refs.ParentAuthor) {
				continue
			}
			s.notify(ctx, id, ActivityMention, userID, postID)
			pc.send(ctx, s.push, id, push.CatMentions)
		}
	}
	return views[0], cv.Comments, nil
}

// commentPush is the push side of a comment's activity rows.
type commentPush struct {
	actor     string
	postID    int64
	commentID int64
	body      string
}

func (p commentPush) send(ctx context.Context, d *push.Dispatcher, to int64, cat push.Category) {
	var body string
	switch cat {
	case push.CatReplies:
		body = p.actor + " replied to your comment"
	case push.CatMentions:
		body = p.actor + " mentioned you in a comment"
	default:
		body = p.actor + " commented on your video"
	}
	if p.body != "" {
		body += ": " + push.Clip(p.body, 100)
	}
	d.Notify(ctx, []int64{to}, push.Note{
		Category: cat, Title: p.actor, Body: body, Dest: "post",
		Params: map[string]string{
			"post_id":    strconv.FormatInt(p.postID, 10),
			"comment_id": strconv.FormatInt(p.commentID, 10),
		},
		Tag: "post" + strconv.FormatInt(p.postID, 10),
	})
}

// mentions pulls up to max distinct lowercase @handles out of text. A handle
// is letters, digits, "_" or "." (what signup allows), 2–30 runes, and must
// start a word: "a@b.c" is an address, not a mention.
func mentions(text string, max int) []string {
	out := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	rs := []rune(text)
	for i := 0; i < len(rs) && len(out) < max; i++ {
		if rs[i] != '@' || (i > 0 && isHandleRune(rs[i-1])) {
			continue
		}
		j := i + 1
		for j < len(rs) && isHandleRune(rs[j]) {
			j++
		}
		n := j - (i + 1)
		if n < 2 || n > 30 {
			i = j - 1
			continue
		}
		h := strings.ToLower(strings.TrimRight(string(rs[i+1:j]), "."))
		if _, dup := seen[h]; !dup && len(h) >= 2 {
			seen[h] = struct{}{}
			out = append(out, h)
		}
		i = j - 1
	}
	return out
}

func isHandleRune(r rune) bool {
	return r == '_' || r == '.' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// CommentLike turns the caller's like of one comment on or off and returns the
// new count. Everyone with the sheet open sees the number move; the comment's
// writer gets a lane row the first time someone likes it.
func (s *Service) CommentLike(ctx context.Context, userID, postID, commentID int64, on bool) (int32, error) {
	likes, author, changed, err := s.st.SetCommentLike(ctx, userID, postID, commentID, on)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, httpx.E(http.StatusNotFound, "not_found", "That comment is not available.")
		}
		return 0, err
	}
	if !changed {
		return likes, nil
	}
	s.hub.Publish(live.PostTopic(postID), live.Event{Kind: "comment_like", Rev: time.Now().UnixMilli(),
		Data: map[string]any{"comment_id": strconv.FormatInt(commentID, 10), "likes": likes}})
	if on && author != userID {
		s.notify(ctx, author, ActivityCommentLike, userID, postID)
	}
	return likes, nil
}

// PutCommentImage stores one comment picture and returns its key. Small and
// synchronous: the app already downscaled to a phone-screen JPEG.
func (s *Service) PutCommentImage(ctx context.Context, userID int64, mime string, size int64, body io.Reader) (string, error) {
	if s.blob == nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Image storage is unavailable. Try again.")
	}
	ext, ok := imageMimes[normalizeMime(mime)]
	if !ok {
		return "", httpx.E(http.StatusUnsupportedMediaType, "invalid_image", "Send a JPEG, PNG or WebP.")
	}
	if size <= 0 {
		return "", httpx.E(http.StatusLengthRequired, "length_required", "Image length is missing.")
	}
	if size > maxCommentImage {
		return "", httpx.E(http.StatusRequestEntityTooLarge, "too_large",
			fmt.Sprintf("Comment pictures can be up to %d MB.", maxCommentImage>>20))
	}
	key := fmt.Sprintf("%s/%d/%d.%s", commentImagePrefix, userID, time.Now().UnixMilli(), ext)
	if err := s.blob.Put(ctx, key, io.LimitReader(body, size), size, mime); err != nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Image storage is unavailable. Try again.")
	}
	return key, nil
}

func ownsCommentImage(userID int64, key string) bool {
	return strings.HasPrefix(key, fmt.Sprintf("%s/%d/", commentImagePrefix, userID)) && blob.ValidKey(key)
}

// notify writes one activity row and pushes it on the person's stream — the
// same wire shape the stories lane uses, so the app's one lane draws both.
func (s *Service) notify(ctx context.Context, user int64, kind string, actor, ref int64) {
	if user == 0 || user == actor {
		return
	}
	a := store.Activity{ID: s.ids(), UserID: user, Kind: kind, ActorID: actor, RefID: ref, CreatedAt: time.Now()}
	first, err := s.st.AddActivity(ctx, a)
	if err != nil {
		slog.Warn("media: activity", "kind", kind, "err", err)
		return
	}
	if !first || s.hub == nil {
		return
	}
	authors, err := s.st.AuthorsByIDs(ctx, []int64{actor})
	if err != nil {
		return
	}
	who := authors[actor]
	s.hub.Publish(user, live.Event{Kind: "activity", Rev: a.CreatedAt.UnixMilli(), Data: map[string]any{
		"id":   strconv.FormatInt(a.ID, 10),
		"kind": kind,
		"actor": map[string]any{
			"id": strconv.FormatInt(actor, 10), "username": who.Username, "full_name": who.FullName,
			"avatar_url": who.AvatarURL, "frame_url": who.FrameKey, "frame_mime": who.FrameMime,
		},
		"ref_id":     strconv.FormatInt(ref, 10),
		"created_ms": a.CreatedAt.UnixMilli(),
	}})
}

// Comments pages a post's comments. sort "top" is most-liked first, anything
// else is newest first.
//
// The cursor is opaque to the client and encodes whatever the chosen order
// needs: an id for newest, "likes:id" for top (ordering on a non-unique column
// alone would repeat or skip rows across a page boundary).
func (s *Service) Comments(ctx context.Context, viewer, postID int64, cursor, sort string, limit int) ([]CommentView, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	top := sort == "top"
	before, beforeLikes := parseCommentCursor(cursor, top)
	list, err := s.st.ListComments(ctx, postID, before, limit, top, beforeLikes)
	if err != nil {
		return nil, "", err
	}
	views, err := s.commentViews(ctx, list)
	if err != nil {
		return nil, "", err
	}
	// The viewer's own hearts, one indexed read for the page.
	if len(list) > 0 {
		ids := make([]int64, len(list))
		for i, c := range list {
			ids[i] = c.ID
		}
		liked, err := s.st.CommentLikedSet(ctx, viewer, ids)
		if err != nil {
			return nil, "", err
		}
		for i, c := range list {
			views[i].Liked = liked[c.ID]
		}
	}
	next := ""
	if len(list) == limit && len(list) > 0 {
		last := list[len(list)-1]
		next = strconv.FormatInt(last.ID, 10)
		if top {
			next = strconv.FormatInt(int64(last.LikeCount), 10) + ":" + next
		}
	}
	return views, next, nil
}

// parseCommentCursor reads a cursor for the requested order. A cursor from the
// other order (the user flipped the filter mid-thread) is simply treated as the
// start of the list rather than an error — the sheet reloads from the top,
// which is what flipping a sort is asking for anyway.
func parseCommentCursor(cursor string, top bool) (beforeID int64, beforeLikes int32) {
	beforeLikes = 1<<31 - 1
	if cursor == "" {
		return 0, beforeLikes
	}
	likes, id, split := strings.Cut(cursor, ":")
	if !split {
		if top {
			return 0, beforeLikes
		}
		v, _ := strconv.ParseInt(cursor, 10, 64)
		return v, beforeLikes
	}
	if !top {
		return 0, beforeLikes
	}
	l, err := strconv.ParseInt(likes, 10, 32)
	if err != nil {
		return 0, beforeLikes
	}
	v, _ := strconv.ParseInt(id, 10, 64)
	return v, int32(l)
}

// ─── author edits ────────────────────────────────────────────────────────────

// EditInput is a partial post edit. A nil field was not sent.
type EditInput struct {
	Caption       *string `json:"caption"`
	Visibility    *string `json:"visibility"`
	AllowComments *bool   `json:"allow_comments"`
}

// Update applies an author's edit and returns the post as everyone will now see
// it. The caption is validated exactly as it was at publish time.
//
// The edit reaches other people's screens the same way a like does: on the
// post's topic, so a card already on someone's display swaps its caption in
// place instead of waiting for their next feed read.
func (s *Service) Update(ctx context.Context, userID, postID int64, in EditInput) (PostView, error) {
	edit := store.PostEdit{AllowComments: in.AllowComments}
	if in.Caption != nil {
		caption := strings.TrimSpace(*in.Caption)
		if utf8.RuneCountInString(caption) > s.limits.MaxCaption {
			return PostView{}, httpx.E(http.StatusUnprocessableEntity, "caption_too_long",
				fmt.Sprintf("Posts can be up to %d characters.", s.limits.MaxCaption))
		}
		edit.Caption = &caption
	}
	if in.Visibility != nil {
		vis, err := parseVisibility(*in.Visibility)
		if err != nil {
			return PostView{}, err
		}
		edit.Visibility = &vis
	}
	p, err := s.st.UpdatePost(ctx, postID, userID, edit)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return PostView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return PostView{}, err
	}
	// Audience or caption changed: the shared head may now be wrong either way
	// (a post left public, or a caption everyone is reading).
	s.feed.invalidate()
	view, err := s.load(ctx, userID, p)
	if err != nil {
		return PostView{}, err
	}
	s.hub.Publish(userID, live.Event{Kind: live.KindPost, Rev: p.ID, Data: view})
	s.hub.Publish(live.PostTopic(p.ID), live.Event{Kind: live.KindPost, Rev: p.ID, Data: view})
	return view, nil
}

// Delete retires the author's post. Idempotent: deleting twice answers the same
// way, because the second call finds nothing to change and the post is gone
// either way.
func (s *Service) Delete(ctx context.Context, userID, postID int64) error {
	p, err := s.st.DeletePost(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Already gone, or never theirs. Both are "it is not there", and
			// saying which would leak whether the id exists.
			return httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return err
	}
	s.feed.invalidate()
	gone := map[string]any{"post_id": strconv.FormatInt(p.ID, 10)}
	// The author's other devices drop the grid cell; anyone with the post open
	// gets it pulled out from under them rather than playing a dead card.
	s.hub.Publish(userID, live.Event{Kind: live.KindPostGone, Rev: p.ID, Data: gone})
	s.hub.Publish(live.PostTopic(p.ID), live.Event{Kind: live.KindPostGone, Rev: p.ID, Data: gone})
	return nil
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
			Body: c.Body, ImageKey: c.ImageKey, Likes: c.LikeCount, CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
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
	if err := s.checkPostAllowed(ctx, userID); err != nil {
		return PostView{}, err
	}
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

func (s *Service) checkPostAllowed(ctx context.Context, userID int64) error {
	reason, until, banned, err := s.st.ActiveBanOfType(ctx, store.BanPost, userID)
	if err != nil {
		return err
	}
	if banned {
		return httpx.E(http.StatusForbidden, "post_restricted",
			store.RestrictionMessage("posting", reason, until))
	}
	return nil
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
