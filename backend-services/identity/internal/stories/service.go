// Package stories is the 24-hour status: a picture, a clip or a text card a
// person posts for their followers (public), the people they follow back
// (friends), or nobody but themselves (only me). Views are counted once
// per person and tell the poster on their activity lane.
//
// Deliberately small: one table read builds the whole rail (every live
// story the viewer may see, grouped by poster in Go), one primary-key
// insert marks a view, one hourly sweep removes what is a day past expiry.
package stories

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const (
	// KindActivity: one user's stream — a new row on their activity lane.
	KindActivity = "activity"
	// ActivityStoryView: actor viewed your story ref_id.
	ActivityStoryView = "story_view"

	ttl        = 24 * time.Hour
	maxText    = 300
	maxImage   = 4 << 20
	maxVideo   = 40 << 20
	sweepEvery = time.Hour
	prefix     = "stories"
)

// Deps wires the service.
type Deps struct {
	Store *store.Store
	Blob  blob.Store // nil: media uploads answer 503, text stories still work
	Hub   *live.Hub
	IDs   func() int64
}

// Service is the stories feature.
type Service struct {
	st   *store.Store
	blob blob.Store
	hub  *live.Hub
	ids  func() int64
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{st: d.Store, blob: d.Blob, hub: d.Hub, ids: d.IDs}
}

// Run starts the hourly sweep; returns when ctx ends.
func (s *Service) Run(ctx context.Context) {
	go func() {
		t := time.NewTicker(sweepEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.sweep()
			}
		}
	}()
}

func (s *Service) sweep() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	keys, err := s.st.SweepStories(ctx, 200)
	if err != nil {
		slog.Warn("stories: sweep", "err", err)
		return
	}
	if s.blob == nil {
		return
	}
	for _, k := range keys {
		if err := s.blob.Delete(ctx, k); err != nil {
			slog.Warn("stories: delete object", "key", k, "err", err)
		}
	}
}

// ─── views ───────────────────────────────────────────────────────────────────

// Person is the poster / viewer brief every story surface draws.
type Person struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	FrameURL  string `json:"frame_url,omitempty"`
	FrameMime string `json:"frame_mime,omitempty"`
}

// StoryView is one story on the wire.
type StoryView struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Kind      string `json:"kind"` // image | video | text
	MediaURL  string `json:"media_url,omitempty"`
	Text      string `json:"text,omitempty"`
	Bg        string `json:"bg,omitempty"`
	Audience  string `json:"audience"` // public | friends | only_me
	Views     int32  `json:"views"`
	Seen      bool   `json:"seen"`
	CreatedMs int64  `json:"created_ms"`
	ExpiresMs int64  `json:"expires_ms"`
}

// Group is one poster's ring on the rail.
type Group struct {
	User    Person      `json:"user"`
	Stories []StoryView `json:"stories"`
	Unseen  int         `json:"unseen"`
	Mine    bool        `json:"mine,omitempty"`
}

// ViewerRow is one "seen by" line.
type ViewerRow struct {
	User     Person `json:"user"`
	ViewedMs int64  `json:"viewed_ms"`
}

// ActivityView is one row of the activity lane.
type ActivityView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Actor     Person `json:"actor"`
	RefID     string `json:"ref_id,omitempty"`
	CreatedMs int64  `json:"created_ms"`
}

// ─── posting ─────────────────────────────────────────────────────────────────

// Input is one story to post.
type Input struct {
	Kind     string // image | video | text
	MediaKey string // from PutMedia, for image / video
	Text     string
	Bg       string // "#rrggbb" for text cards
	Audience string // public | friends | only_me ("" = public)
}

// Post writes a story.
func (s *Service) Post(ctx context.Context, user int64, in Input) (StoryView, error) {
	kind, ok := parseKind(in.Kind)
	if !ok {
		return StoryView{}, httpx.E(http.StatusBadRequest, "invalid_kind", "A story is a picture, a clip or a text card.")
	}
	aud, ok := parseAudience(in.Audience)
	if !ok {
		return StoryView{}, httpx.E(http.StatusBadRequest, "invalid_audience", "Audience is public, friends or only_me.")
	}
	text := strings.TrimSpace(in.Text)
	if len([]rune(text)) > maxText {
		return StoryView{}, httpx.E(http.StatusBadRequest, "too_long", "That text is too long.")
	}
	key := strings.TrimSpace(in.MediaKey)
	switch kind {
	case store.StoryText:
		if text == "" {
			return StoryView{}, httpx.E(http.StatusBadRequest, "empty", "Write something first.")
		}
		key = ""
	default:
		if !ownsKey(user, key) {
			return StoryView{}, httpx.E(http.StatusBadRequest, "invalid_media", "Upload the picture or clip first.")
		}
	}
	bg := strings.TrimSpace(in.Bg)
	if len(bg) > 9 {
		bg = ""
	}
	now := time.Now()
	st := store.Story{
		ID: s.ids(), UserID: user, Kind: kind, MediaKey: key, Text: text, Bg: bg, Audience: aud,
		CreatedAt: now, ExpiresAt: now.Add(ttl),
	}
	if err := s.st.AddStory(ctx, st); err != nil {
		return StoryView{}, err
	}
	v := view(st)
	// Followers who are on right now learn about it this second instead of
	// at their next rail read. Off the poster's reply; bounded audience;
	// Publish is a map lookup for anyone without an open stream.
	if s.hub != nil && aud != store.StoryOnlyMe {
		go s.announce(user, v, aud == store.StoryFriends)
	}
	return v, nil
}

// KindStoryNew is the follower-stream nudge: {user_id, story_id}. The app
// re-reads its rail on it; the payload is deliberately not the story, because
// the rail's ordering and seen-state come from the same read anyway.
const KindStoryNew = "story_new"

func (s *Service) announce(poster int64, v StoryView, friendsOnly bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ids, err := s.st.StoryAudienceIDs(ctx, poster, friendsOnly, 5000)
	if err != nil {
		slog.Warn("stories: audience", "err", err)
		return
	}
	ev := live.Event{Kind: KindStoryNew, Rev: v.CreatedMs, Data: map[string]any{"user_id": v.UserID, "story_id": v.ID}}
	for _, id := range ids {
		s.hub.Publish(id, ev)
	}
}

// Delete removes the caller's story.
func (s *Service) Delete(ctx context.Context, user, id int64) error {
	ok, err := s.st.DeleteStory(ctx, user, id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.E(http.StatusNotFound, "not_found", "That story is gone.")
	}
	return nil
}

// PutMedia stores a story picture or clip the device already encoded and
// returns its key. No transcode: a story is one screen for one day.
func (s *Service) PutMedia(ctx context.Context, user int64, mime string, size int64, body io.Reader) (string, error) {
	if s.blob == nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Story uploads are unavailable right now.")
	}
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	var ext string
	var limit int64
	switch mime {
	case "image/jpeg":
		ext, limit = "jpg", maxImage
	case "image/png":
		ext, limit = "png", maxImage
	case "image/webp":
		ext, limit = "webp", maxImage
	case "video/mp4":
		ext, limit = "mp4", maxVideo
	default:
		return "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media", "Send a JPEG, PNG, WebP or MP4.")
	}
	if size <= 0 {
		return "", httpx.E(http.StatusLengthRequired, "length_required", "Media length is missing.")
	}
	if size > limit {
		return "", httpx.E(http.StatusRequestEntityTooLarge, "too_large", fmt.Sprintf("Stories can be up to %d MB.", limit>>20))
	}
	key := fmt.Sprintf("%s/%d/%d.%s", prefix, user, time.Now().UnixMilli(), ext)
	if !blob.ValidKey(key) {
		return "", fmt.Errorf("stories: built an invalid key %q", key)
	}
	if err := s.blob.Put(ctx, key, io.LimitReader(body, size), size, mime); err != nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Story storage is unavailable. Try again.")
	}
	return key, nil
}

// ─── reading ─────────────────────────────────────────────────────────────────

// Rail lists every poster with a live story the viewer may see: the viewer
// first, then posters with something unseen (newest first), then the rest.
// userID > 0 narrows to one poster (a profile avatar tap).
func (s *Service) Rail(ctx context.Context, viewer, userID int64) ([]Group, error) {
	rows, err := s.st.LiveStories(ctx, viewer, userID, 0)
	if err != nil {
		return nil, err
	}
	byUser := make(map[int64]*Group, 16)
	order := make([]int64, 0, 16)
	for _, st := range rows {
		g, ok := byUser[st.UserID]
		if !ok {
			g = &Group{Mine: st.UserID == viewer}
			byUser[st.UserID] = g
			order = append(order, st.UserID)
		}
		g.Stories = append(g.Stories, view(st))
		if !st.Seen {
			g.Unseen++
		}
	}
	authors, err := s.st.AuthorsByIDs(ctx, order)
	if err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(order))
	for _, id := range order {
		g := byUser[id]
		g.User = person(id, authors[id])
		out = append(out, *g)
	}
	latest := func(g Group) int64 { return g.Stories[len(g.Stories)-1].CreatedMs }
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Mine != b.Mine {
			return a.Mine
		}
		if (a.Unseen > 0) != (b.Unseen > 0) {
			return a.Unseen > 0
		}
		return latest(a) > latest(b)
	})
	return out, nil
}

// MarkViewed records that viewer saw story id. The first time, the poster
// gets an activity row and a frame on their stream; replays are free.
func (s *Service) MarkViewed(ctx context.Context, viewer, id int64) error {
	st, ok, err := s.st.StoryByID(ctx, viewer, id)
	if err != nil {
		return err
	}
	if !ok {
		return httpx.E(http.StatusNotFound, "not_found", "That story is gone.")
	}
	if st.UserID == viewer {
		return nil
	}
	first, err := s.st.MarkStoryViewed(ctx, id, viewer)
	if err != nil {
		return err
	}
	if !first {
		return nil
	}
	s.notify(ctx, st.UserID, ActivityStoryView, viewer, id)
	return nil
}

// Viewers lists who saw the caller's story, newest first.
func (s *Service) Viewers(ctx context.Context, owner, id int64) ([]ViewerRow, error) {
	st, ok, err := s.st.StoryByID(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	if !ok || st.UserID != owner {
		return nil, httpx.E(http.StatusForbidden, "not_owner", "Only the poster can see who viewed a story.")
	}
	views, err := s.st.StoryViewers(ctx, id, 200)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(views))
	for i, v := range views {
		ids[i] = v.ViewerID
	}
	authors, err := s.st.AuthorsByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]ViewerRow, 0, len(views))
	for _, v := range views {
		out = append(out, ViewerRow{User: person(v.ViewerID, authors[v.ViewerID]), ViewedMs: v.ViewedAt.UnixMilli()})
	}
	return out, nil
}

// ─── activity lane ───────────────────────────────────────────────────────────

// notify writes one activity row and pushes it on the person's stream.
func (s *Service) notify(ctx context.Context, user int64, kind string, actor, ref int64) {
	a := store.Activity{ID: s.ids(), UserID: user, Kind: kind, ActorID: actor, RefID: ref, CreatedAt: time.Now()}
	first, err := s.st.AddActivity(ctx, a)
	if err != nil {
		slog.Warn("stories: activity", "err", err)
		return
	}
	if !first || s.hub == nil {
		return
	}
	authors, err := s.st.AuthorsByIDs(ctx, []int64{actor})
	if err != nil {
		return
	}
	v := ActivityView{ID: id64(a.ID), Kind: kind, Actor: person(actor, authors[actor]), RefID: id64(ref), CreatedMs: a.CreatedAt.UnixMilli()}
	s.hub.Publish(user, live.Event{Kind: KindActivity, Rev: a.CreatedAt.UnixMilli(), Data: v})
}

// Activities pages the caller's lane; cursor is the last id seen (0 = start).
func (s *Service) Activities(ctx context.Context, user, cursor int64, limit int) ([]ActivityView, string, error) {
	rows, err := s.st.Activities(ctx, user, cursor, limit)
	if err != nil {
		return nil, "", err
	}
	ids := make([]int64, 0, len(rows))
	for _, a := range rows {
		ids = append(ids, a.ActorID)
	}
	authors, err := s.st.AuthorsByIDs(ctx, ids)
	if err != nil {
		return nil, "", err
	}
	out := make([]ActivityView, 0, len(rows))
	for _, a := range rows {
		out = append(out, ActivityView{
			ID: id64(a.ID), Kind: a.Kind, Actor: person(a.ActorID, authors[a.ActorID]),
			RefID: id64(a.RefID), CreatedMs: a.CreatedAt.UnixMilli(),
		})
	}
	next := ""
	if len(rows) > 0 && len(rows) >= limit && limit > 0 {
		next = id64(rows[len(rows)-1].ID)
	}
	return out, next, nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func view(st store.Story) StoryView {
	return StoryView{
		ID: id64(st.ID), UserID: id64(st.UserID), Kind: kindName(st.Kind), MediaURL: st.MediaKey,
		Text: st.Text, Bg: st.Bg, Audience: audienceName(st.Audience), Views: st.ViewCount, Seen: st.Seen,
		CreatedMs: st.CreatedAt.UnixMilli(), ExpiresMs: st.ExpiresAt.UnixMilli(),
	}
}

func person(id int64, a store.Author) Person {
	return Person{
		ID: id64(id), Username: a.Username, FullName: a.FullName, AvatarURL: a.AvatarURL,
		FrameURL: a.FrameKey, FrameMime: a.FrameMime,
	}
}

func ownsKey(user int64, key string) bool {
	return key != "" && strings.HasPrefix(key, fmt.Sprintf("%s/%d/", prefix, user)) && blob.ValidKey(key)
}

func parseKind(s string) (int16, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "image":
		return store.StoryImage, true
	case "video":
		return store.StoryVideo, true
	case "text":
		return store.StoryText, true
	}
	return 0, false
}

func kindName(k int16) string {
	switch k {
	case store.StoryVideo:
		return "video"
	case store.StoryText:
		return "text"
	default:
		return "image"
	}
}

func parseAudience(s string) (int16, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "public":
		return store.StoryPublic, true
	case "friends":
		return store.StoryFriends, true
	case "only_me", "private", "me":
		return store.StoryOnlyMe, true
	}
	return 0, false
}

func audienceName(a int16) string {
	switch a {
	case store.StoryFriends:
		return "friends"
	case store.StoryOnlyMe:
		return "only_me"
	default:
		return "public"
	}
}

func id64(v int64) string { return strconv.FormatInt(v, 10) }
