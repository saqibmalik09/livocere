// Package media is the upload → process → publish pipeline.
//
// The client's job is to move bytes fast: it opens a session, PUTs fixed-size
// parts in parallel with a checksum each, and calls complete with the caption.
// Everything slow — probing, the encode ladder, stills — runs here afterwards
// in a bounded worker, and the app learns the result over the live stream.
//
// Nothing in this package hands out absolute URLs. Rows and events carry
// relative storage keys; the app prefixes them with `media_base_url` from
// /v1/config, so moving media to a CDN is a config change.
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Limits are product rules enforced on every path (session, probe, complete).
type Limits struct {
	MaxVideoBytes   int64
	MaxVideoSeconds int32
	MaxImageBytes   int64
	MaxCaption      int
	SessionTTL      time.Duration
}

// DefaultLimits match the product spec: ten-minute videos, generous originals
// (the client uploads camera output as-is; compression happens here).
var DefaultLimits = Limits{
	MaxVideoBytes:   2 << 30, // 2 GiB
	MaxVideoSeconds: 600,
	MaxImageBytes:   25 << 20,
	MaxCaption:      2200,
	SessionTTL:      48 * time.Hour,
}

// Deps wires the service.
type Deps struct {
	Store  *store.Store
	Blob   blob.Store
	Hub    *live.Hub
	IDs    func() int64
	Limits Limits
	// Kick wakes the worker after a complete; nil when no worker runs here.
	Kick func()
	// Push delivers visible device notifications (FCM). Nil when unset.
	Push *push.Dispatcher
}

// Service owns upload sessions, post reads and the feed.
type Service struct {
	st     *store.Store
	blob   blob.Store
	hub    *live.Hub
	ids    func() int64
	limits Limits
	kick   func()
	feed   *headCache
	push   *push.Dispatcher
}

// New builds the service.
func New(d Deps) *Service {
	if d.Limits.MaxVideoBytes == 0 {
		d.Limits = DefaultLimits
	}
	if d.Kick == nil {
		d.Kick = func() {}
	}
	return &Service{st: d.Store, blob: d.Blob, hub: d.Hub, ids: d.IDs, limits: d.Limits, kick: d.Kick, feed: newHeadCache(feedHeadTTL), push: d.Push}
}

// Limits exposes the active rules (reported in /v1/config so the app can
// reject a 12-minute clip before uploading a byte of it).
func (s *Service) Limits() Limits { return s.limits }

var videoMimes = map[string]string{
	"video/mp4":        "mp4",
	"video/quicktime":  "mov",
	"video/webm":       "webm",
	"video/3gpp":       "3gp",
	"video/x-matroska": "mkv",
}

var imageMimes = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/heic": "heic",
	"image/heif": "heif",
}

// SessionInput is what the app knows before sending bytes.
type SessionInput struct {
	Idem       string
	Kind       string // "video" | "image"
	Mime       string
	Size       int64
	Width      int32
	Height     int32
	DurationMs int32
	CapturedAt *time.Time
}

// SessionView is the resume contract.
type SessionView struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	ChunkSize int32   `json:"chunk_size"`
	Parts     int32   `json:"parts"`
	Received  []int32 `json:"received"`
	State     string  `json:"state"`
	PostID    string  `json:"post_id,omitempty"`
	ExpiresAt string  `json:"expires_at"`
}

// Open validates the declared file and creates (or re-attaches to) a session.
func (s *Service) Open(ctx context.Context, userID int64, in SessionInput) (SessionView, error) {
	in.Idem = strings.TrimSpace(in.Idem)
	if len(in.Idem) < 8 || len(in.Idem) > 64 {
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_request", "Upload id is missing.")
	}
	mime := strings.ToLower(strings.TrimSpace(in.Mime))
	var kind int16
	switch in.Kind {
	case "video":
		kind = store.MediaVideo
		if _, ok := videoMimes[mime]; !ok {
			return SessionView{}, httpx.E(http.StatusUnsupportedMediaType, "unsupported_video",
				"That video format is not supported. Use MP4, MOV or WebM.")
		}
		if in.Size <= 0 || in.Size > s.limits.MaxVideoBytes {
			return SessionView{}, httpx.E(http.StatusRequestEntityTooLarge, "video_too_large",
				fmt.Sprintf("Videos can be up to %d MB.", s.limits.MaxVideoBytes>>20))
		}
		if in.DurationMs > s.limits.MaxVideoSeconds*1000 {
			return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "video_too_long",
				fmt.Sprintf("Videos can be up to %d minutes.", s.limits.MaxVideoSeconds/60))
		}
	case "image":
		kind = store.MediaImage
		if _, ok := imageMimes[mime]; !ok {
			return SessionView{}, httpx.E(http.StatusUnsupportedMediaType, "unsupported_image",
				"That image format is not supported. Use JPEG, PNG, WebP or HEIC.")
		}
		if in.Size <= 0 || in.Size > s.limits.MaxImageBytes {
			return SessionView{}, httpx.E(http.StatusRequestEntityTooLarge, "image_too_large",
				fmt.Sprintf("Photos can be up to %d MB.", s.limits.MaxImageBytes>>20))
		}
	default:
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_request", "Kind must be video or image.")
	}
	if in.Width < 0 || in.Height < 0 || in.Width > 8192 || in.Height > 8192 {
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_dimensions", "Those dimensions are not valid.")
	}

	chunk := chunkFor(in.Size)
	parts := int32((in.Size + int64(chunk) - 1) / int64(chunk))
	now := time.Now()
	u, _, err := s.st.CreateUpload(ctx, store.Upload{
		ID: s.ids(), UserID: userID, Idem: in.Idem, Kind: kind, Mime: mime, Size: in.Size,
		ChunkSize: chunk, Parts: parts, Width: in.Width, Height: in.Height, DurationMs: in.DurationMs,
		CapturedAt: in.CapturedAt, ExpiresAt: now.Add(s.limits.SessionTTL),
	})
	if err != nil {
		return SessionView{}, err
	}
	return s.view(ctx, u)
}

// chunkFor picks the part size: small files finish in one or two requests,
// big files use parts large enough that per-request overhead disappears but
// small enough that a dropped connection costs seconds, not minutes.
func chunkFor(size int64) int32 {
	switch {
	case size <= 8<<20:
		return 1 << 20
	case size <= 256<<20:
		return 4 << 20
	default:
		return 8 << 20
	}
}

// Status returns the resume bitmap for a session.
func (s *Service) Status(ctx context.Context, userID, id int64) (SessionView, error) {
	u, err := s.st.GetUpload(ctx, userID, id)
	if err != nil {
		return SessionView{}, mapErr(err)
	}
	return s.view(ctx, u)
}

func (s *Service) view(ctx context.Context, u store.Upload) (SessionView, error) {
	received, err := s.st.ReceivedParts(ctx, u.ID)
	if err != nil {
		return SessionView{}, err
	}
	if received == nil {
		received = []int32{}
	}
	v := SessionView{
		ID:        strconv.FormatInt(u.ID, 10),
		Kind:      kindName(u.Kind),
		ChunkSize: u.ChunkSize,
		Parts:     u.Parts,
		Received:  received,
		State:     uploadState(u.State),
		ExpiresAt: u.ExpiresAt.UTC().Format(time.RFC3339),
	}
	if u.State == store.UploadDone && u.AssetID != 0 {
		if p, err := s.st.GetPostByAsset(ctx, u.AssetID); err == nil {
			v.PostID = strconv.FormatInt(p.ID, 10)
		}
	}
	return v, nil
}

// PutPart stores one chunk. The body is streamed to the blob store while the
// checksum is computed, so a 8 MiB part costs no buffering in this process.
// A checksum mismatch deletes the object and rejects the part; the client
// retries that part alone.
func (s *Service) PutPart(ctx context.Context, userID, id int64, n int32, declaredLen int64, shaHex string, body io.Reader) (SessionView, error) {
	u, err := s.st.GetUpload(ctx, userID, id)
	if err != nil {
		return SessionView{}, mapErr(err)
	}
	if u.State != store.UploadOpen {
		return SessionView{}, httpx.E(http.StatusConflict, "upload_closed", "This upload is already finished.")
	}
	if time.Now().After(u.ExpiresAt) {
		return SessionView{}, httpx.E(http.StatusGone, "upload_expired", "This upload expired. Start it again.")
	}
	if n < 0 || n >= u.Parts {
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_part", "Part number is out of range.")
	}
	want := int64(u.ChunkSize)
	if n == u.Parts-1 {
		want = u.Size - int64(u.ChunkSize)*int64(u.Parts-1)
	}
	if declaredLen != want {
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_part_size",
			fmt.Sprintf("Part %d must be %d bytes.", n, want))
	}
	wantSha, err := hex.DecodeString(strings.ToLower(strings.TrimSpace(shaHex)))
	if err != nil || len(wantSha) != sha256.Size {
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "invalid_checksum", "Part checksum is missing.")
	}

	key := partKey(u.ID, n)
	h := sha256.New()
	if err := s.blob.Put(ctx, key, io.TeeReader(io.LimitReader(body, want), h), want, "application/octet-stream"); err != nil {
		if ctx.Err() != nil {
			return SessionView{}, httpx.E(http.StatusRequestTimeout, "upload_interrupted", "The connection dropped. Retrying.")
		}
		// Surface as a typed API error so the app shows a real message instead of
		// treating a 500/HTML/empty body as "something unexpected".
		return SessionView{}, httpx.E(http.StatusBadGateway, "storage_unavailable",
			"Upload storage is temporarily unavailable. Try again.").WithFields(map[string]any{
			"detail": err.Error(),
		})
	}
	got := h.Sum(nil)
	if !equalBytes(got, wantSha) {
		_ = s.blob.Delete(ctx, key)
		return SessionView{}, httpx.E(http.StatusUnprocessableEntity, "checksum_mismatch",
			"Part arrived damaged. Retrying.")
	}
	if _, err := s.st.RecordPart(ctx, u.ID, n, int32(want), got); err != nil {
		if errors.Is(err, store.ErrUploadClosed) {
			return SessionView{}, httpx.E(http.StatusConflict, "upload_closed", "This upload is already finished.")
		}
		return SessionView{}, mapErr(err)
	}
	u, err = s.st.GetUpload(ctx, userID, id)
	if err != nil {
		return SessionView{}, mapErr(err)
	}
	return s.view(ctx, u)
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

func partKey(uploadID int64, n int32) string {
	return fmt.Sprintf("up/%d/%d", uploadID, n)
}

func stagingPrefix(uploadID int64) string {
	return fmt.Sprintf("up/%d", uploadID)
}

// CompleteInput is the post form.
type CompleteInput struct {
	Caption       string
	Visibility    string // public | friends | private
	AllowComments *bool
	AllowDuet     *bool
}

// Complete closes the session and creates the post in `processing`. It is
// idempotent: a retried call returns the same post.
func (s *Service) Complete(ctx context.Context, userID, id int64, in CompleteInput) (PostView, error) {
	if err := s.checkPostAllowed(ctx, userID); err != nil {
		return PostView{}, err
	}
	u, err := s.st.GetUpload(ctx, userID, id)
	if err != nil {
		return PostView{}, mapErr(err)
	}
	caption := strings.TrimSpace(in.Caption)
	if utf8.RuneCountInString(caption) > s.limits.MaxCaption {
		return PostView{}, httpx.E(http.StatusUnprocessableEntity, "caption_too_long",
			fmt.Sprintf("Captions can be up to %d characters.", s.limits.MaxCaption))
	}
	vis, err := parseVisibility(in.Visibility)
	if err != nil {
		return PostView{}, err
	}
	allowComments := in.AllowComments == nil || *in.AllowComments
	allowDuet := in.AllowDuet == nil || *in.AllowDuet

	postKind := store.PostVideo
	jobKind := store.JobTranscodeVideo
	if u.Kind == store.MediaImage {
		postKind = store.PostPhoto
		jobKind = store.JobProcessImage
	}
	asset := store.Asset{
		ID: s.ids(), OwnerID: userID, Kind: u.Kind, SourceKey: stagingPrefix(u.ID), SourceBytes: u.Size,
		Mime: u.Mime, Width: u.Width, Height: u.Height, DurationMs: u.DurationMs, CapturedAt: u.CapturedAt,
	}
	post := store.Post{
		ID: s.ids(), AuthorID: userID, Kind: postKind, Caption: caption, Visibility: vis,
		AllowComments: allowComments, AllowDuet: allowDuet,
	}
	asset, post, err = s.st.CompleteUpload(ctx, userID, u.ID, asset, post, s.ids(), jobKind)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrUploadIncomplete):
			return PostView{}, httpx.E(http.StatusConflict, "upload_incomplete", "Some parts have not arrived yet.")
		case errors.Is(err, store.ErrUploadClosed):
			return PostView{}, httpx.E(http.StatusConflict, "upload_closed", "This upload was cancelled.")
		}
		return PostView{}, mapErr(err)
	}
	s.kick()
	// Hydrated like every other read so the author rides along: the client
	// paints this exact object in its grid and posting strip.
	view, err := s.load(ctx, userID, post)
	if err != nil {
		view = s.postView(post, asset, nil)
	}
	s.hub.Publish(userID, live.Event{Kind: live.KindPost, Rev: post.ID, Data: view})
	return view, nil
}

// Abort cancels a session and drops its staging bytes.
func (s *Service) Abort(ctx context.Context, userID, id int64) error {
	u, err := s.st.GetUpload(ctx, userID, id)
	if err != nil {
		return mapErr(err)
	}
	if u.State != store.UploadOpen {
		return httpx.E(http.StatusConflict, "upload_closed", "This upload is already finished.")
	}
	if err := s.st.AbortUpload(ctx, u.ID); err != nil {
		return err
	}
	// Best effort: the sweeper catches anything left behind.
	_ = s.blob.DeletePrefix(ctx, stagingPrefix(u.ID))
	return nil
}

// ─── posts ───────────────────────────────────────────────────────────────────

// RenditionView is one file; Key is relative to media_base_url.
type RenditionView struct {
	Key     string `json:"key"`
	Mime    string `json:"mime"`
	Width   int32  `json:"w,omitempty"`
	Height  int32  `json:"h,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
	Bitrate int32  `json:"kbps,omitempty"`
}

// MediaView is the asset as the app needs it.
type MediaView struct {
	Kind       string                   `json:"kind"`
	State      string                   `json:"state"`
	Width      int32                    `json:"w"`
	Height     int32                    `json:"h"`
	DurationMs int32                    `json:"duration_ms"`
	Renditions map[string]RenditionView `json:"renditions"`
	Error      string                   `json:"error,omitempty"`
}

// AuthorView is the author slice a feed card renders.
type AuthorView struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Verified  bool   `json:"verified"`
}

func (a *AuthorView) displayName() string {
	switch {
	case a == nil:
		return "Someone"
	case a.FullName != "":
		return a.FullName
	case a.Username != "":
		return "@" + a.Username
	}
	return "Someone"
}

// CountsView are the display counters; they come off the post row.
type CountsView struct {
	Likes    int32 `json:"likes"`
	Comments int32 `json:"comments"`
	Saves    int32 `json:"saves"`
	Shares   int32 `json:"shares"`
	Views    int64 `json:"views"`
}

// ViewerView is what the caller did to this post.
type ViewerView struct {
	Liked bool `json:"liked"`
	Saved bool `json:"saved"`
	// Following is "the viewer follows this post's author", so the card's
	// follow button is right on first paint.
	Following bool `json:"following"`
}

// PostView is the wire shape of a post.
type PostView struct {
	ID            string      `json:"id"`
	AuthorID      string      `json:"author_id"`
	Author        *AuthorView `json:"author,omitempty"`
	Kind          string      `json:"kind"`
	State         string      `json:"state"`
	Caption       string      `json:"caption"`
	Visibility    string      `json:"visibility"`
	AllowComments bool        `json:"allow_comments"`
	AllowDuet     bool        `json:"allow_duet"`
	Counts        CountsView  `json:"counts"`
	Viewer        ViewerView  `json:"viewer"`
	CreatedAt     string      `json:"created_at"`
	PublishedAt   string      `json:"published_at,omitempty"`
	Media         *MediaView  `json:"media,omitempty"`
}

// Post reads one post. Owners see every state; others only live public posts.
func (s *Service) Post(ctx context.Context, viewerID, postID int64) (PostView, error) {
	p, err := s.st.GetPost(ctx, postID)
	if err != nil {
		return PostView{}, mapErr(err)
	}
	if p.AuthorID != viewerID && (p.State != store.PostLive || p.Visibility != store.VisibilityPublic) {
		return PostView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
	}
	return s.load(ctx, viewerID, p)
}

// Mine lists the caller's posts, newest first, including ones still processing.
func (s *Service) Mine(ctx context.Context, userID, beforeID int64, limit int) ([]PostView, string, error) {
	return s.UserPosts(ctx, userID, userID, beforeID, limit, 0)
}

// UserPosts is a profile grid. The owner sees every state and audience;
// anyone else sees live public posts only. kind 0 = every post kind.
func (s *Service) UserPosts(ctx context.Context, viewerID, authorID, beforeID int64, limit int, kind int16) ([]PostView, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 24
	}
	posts, err := s.st.ListAuthorPosts(ctx, authorID, beforeID, limit, viewerID == authorID, kind)
	if err != nil {
		return nil, "", err
	}
	out, err := s.loadMany(ctx, viewerID, posts)
	if err != nil {
		return nil, "", err
	}
	return out, nextCursor(posts, limit), nil
}

// AdminSetRestricted hides a live post from everyone except the author
// (state=restricted). The owner's profile still lists it. Clearing the flag
// publishes it again as public. The author is told in-app and on the device.
func (s *Service) AdminSetRestricted(ctx context.Context, authorID, postID int64, restricted bool) (PostView, error) {
	p, err := s.st.GetPost(ctx, postID)
	if err != nil {
		return PostView{}, mapErr(err)
	}
	if p.AuthorID != authorID {
		return PostView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
	}
	already := p.State == store.PostHidden || p.Visibility == store.VisibilityPrivate
	p, err = s.st.AdminSetPostRestricted(ctx, postID, authorID, restricted)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return PostView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
		}
		return PostView{}, err
	}
	s.feed.invalidate()
	view, err := s.load(ctx, authorID, p)
	if err != nil {
		return PostView{}, err
	}
	s.hub.Publish(authorID, live.Event{Kind: live.KindPost, Rev: p.ID, Data: view})
	s.hub.Publish(live.PostTopic(p.ID), live.Event{Kind: live.KindPost, Rev: p.ID, Data: view})
	if restricted && !already {
		s.notifyPostRestricted(ctx, authorID, postID)
	}
	return view, nil
}

// AdminDelete retires a post the same way the author would, so feed and
// profile caches drop it together.
func (s *Service) AdminDelete(ctx context.Context, authorID, postID int64) error {
	p, err := s.st.GetPost(ctx, postID)
	if err != nil {
		return mapErr(err)
	}
	if p.AuthorID != authorID {
		return httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
	}
	return s.Delete(ctx, authorID, postID)
}

// Reacted is the caller's "liked" or "saved" tab: [table] is "like" or
// "save". Same hydration as any other grid, so a cell opens with no re-read.
func (s *Service) Reacted(ctx context.Context, table string, viewerID, beforeID int64, limit int) ([]PostView, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 24
	}
	posts, err := s.st.ListReactedPosts(ctx, table, viewerID, beforeID, limit)
	if err != nil {
		return nil, "", err
	}
	out, err := s.loadMany(ctx, viewerID, posts)
	if err != nil {
		return nil, "", err
	}
	return out, nextCursor(posts, limit), nil
}

func nextCursor(posts []store.Post, limit int) string {
	if len(posts) == limit && len(posts) > 0 {
		return strconv.FormatInt(posts[len(posts)-1].ID, 10)
	}
	return ""
}

func (s *Service) load(ctx context.Context, viewerID int64, p store.Post) (PostView, error) {
	views, err := s.loadMany(ctx, viewerID, []store.Post{p})
	if err != nil {
		return PostView{}, err
	}
	if len(views) == 0 {
		return PostView{}, httpx.E(http.StatusNotFound, "not_found", "That post is not available.")
	}
	return views[0], nil
}

// loadMany hydrates a page of posts in five round trips regardless of page
// size: assets, renditions, authors, likes, saves. No per-row reads.
func (s *Service) loadMany(ctx context.Context, viewerID int64, posts []store.Post) ([]PostView, error) {
	if len(posts) == 0 {
		return []PostView{}, nil
	}
	assetIDs := make([]int64, 0, len(posts))
	authorIDs := make([]int64, 0, len(posts))
	postIDs := make([]int64, 0, len(posts))
	seenAuthor := map[int64]bool{}
	for _, p := range posts {
		postIDs = append(postIDs, p.ID)
		if p.AssetID != 0 {
			assetIDs = append(assetIDs, p.AssetID)
		}
		if !seenAuthor[p.AuthorID] {
			seenAuthor[p.AuthorID] = true
			authorIDs = append(authorIDs, p.AuthorID)
		}
	}
	assets, err := s.st.AssetsByIDs(ctx, assetIDs)
	if err != nil {
		return nil, err
	}
	readyIDs := make([]int64, 0, len(assets))
	for id, a := range assets {
		if a.State == store.AssetReady {
			readyIDs = append(readyIDs, id)
		}
	}
	rends, err := s.st.RenditionsByAssets(ctx, readyIDs)
	if err != nil {
		return nil, err
	}
	authors, err := s.st.AuthorsByIDs(ctx, authorIDs)
	if err != nil {
		return nil, err
	}
	liked, saved, err := s.st.ViewerFlags(ctx, viewerID, postIDs)
	if err != nil {
		return nil, err
	}
	following, err := s.st.FollowingFlags(ctx, viewerID, authorIDs)
	if err != nil {
		return nil, err
	}
	out := make([]PostView, 0, len(posts))
	for _, p := range posts {
		v := s.postView(p, assets[p.AssetID], rends[p.AssetID])
		if a, ok := authors[p.AuthorID]; ok {
			v.Author = &AuthorView{
				ID: strconv.FormatInt(a.ID, 10), Username: a.Username, FullName: a.FullName,
				AvatarURL: a.AvatarURL, Verified: a.Verified,
			}
		}
		v.Viewer = ViewerView{Liked: liked[p.ID], Saved: saved[p.ID], Following: following[p.AuthorID]}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) postView(p store.Post, a store.Asset, rends []store.Rendition) PostView {
	v := PostView{
		ID:            strconv.FormatInt(p.ID, 10),
		AuthorID:      strconv.FormatInt(p.AuthorID, 10),
		Kind:          postKindName(p.Kind),
		State:         postState(p.State),
		Caption:       p.Caption,
		Visibility:    visibilityName(p.Visibility),
		AllowComments: p.AllowComments,
		AllowDuet:     p.AllowDuet,
		Counts: CountsView{
			Likes: p.LikeCount, Comments: p.CommentCount, Saves: p.SaveCount, Shares: p.ShareCount, Views: p.ViewCount,
		},
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
	}
	if p.PublishedAt != nil {
		v.PublishedAt = p.PublishedAt.UTC().Format(time.RFC3339)
	}
	if a.ID != 0 {
		m := &MediaView{
			Kind:       kindName(a.Kind),
			State:      assetState(a.State),
			Width:      a.Width,
			Height:     a.Height,
			DurationMs: a.DurationMs,
			Renditions: map[string]RenditionView{},
		}
		if a.State == store.AssetFailed {
			m.Error = a.Error
		}
		for _, r := range rends {
			m.Renditions[r.Name] = RenditionView{Key: r.Key, Mime: r.Mime, Width: r.Width, Height: r.Height, Bytes: r.Bytes, Bitrate: r.Bitrate}
		}
		v.Media = m
	}
	return v
}

// publishPost sends the post's current state to the author's devices.
func (s *Service) publishPost(ctx context.Context, postID int64) {
	p, err := s.st.GetPost(ctx, postID)
	if err != nil {
		return
	}
	v, err := s.load(ctx, p.AuthorID, p)
	if err != nil {
		return
	}
	if p.State == store.PostLive && p.Visibility == store.VisibilityPublic {
		s.feed.invalidate()
	}
	s.hub.Publish(p.AuthorID, live.Event{Kind: live.KindPost, Rev: p.ID, Data: v})
}

// ─── names ───────────────────────────────────────────────────────────────────

func kindName(k int16) string {
	if k == store.MediaImage {
		return "image"
	}
	return "video"
}

func postKindName(k int16) string {
	switch k {
	case store.PostPhoto:
		return "photo"
	case store.PostText:
		return "text"
	}
	return "video"
}

func postState(s int16) string {
	switch s {
	case store.PostLive:
		return "live"
	case store.PostFailed:
		return "failed"
	case store.PostHidden:
		return "restricted"
	case store.PostRemoved:
		return "removed"
	}
	return "processing"
}

func assetState(s int16) string {
	switch s {
	case store.AssetProcessing:
		return "processing"
	case store.AssetReady:
		return "ready"
	case store.AssetFailed:
		return "failed"
	}
	return "pending"
}

func uploadState(s int16) string {
	switch s {
	case store.UploadCompleting:
		return "completing"
	case store.UploadDone:
		return "done"
	case store.UploadAborted:
		return "aborted"
	}
	return "open"
}

func visibilityName(v int16) string {
	switch v {
	case store.VisibilityFriends:
		return "friends"
	case store.VisibilityPrivate:
		return "private"
	}
	return "public"
}

func mapErr(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return httpx.E(http.StatusNotFound, "not_found", "That upload does not exist.")
	}
	return err
}
