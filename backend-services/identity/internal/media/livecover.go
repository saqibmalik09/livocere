package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xani.dev/identity/internal/blob"
	"xani.dev/pkg/httpx"
)

// liveCoverPrefix is the storage namespace for live covers: the picture a
// host picks for their card in the Live listing. Like avatars, a cover is not
// a post — its own prefix, its own lifecycle, never in a feed or a grid.
const liveCoverPrefix = "lc"

// LiveCovers turns an uploaded picture into the one 3:4 card image a live
// room points at. Runs inline: one crop-and-scale is tens of milliseconds and
// the host is looking at the setup screen waiting for their thumbnail.
type LiveCovers struct {
	blob    blob.Store
	tools   Tools
	workDir string
	limit   int64
}

// NewLiveCovers prepares the pipeline; same tooling and limits as avatars.
func NewLiveCovers(cfg AvatarConfig) (*LiveCovers, error) {
	if cfg.Blob == nil {
		return nil, fmt.Errorf("live covers: blob store required")
	}
	if err := cfg.Tools.Available(); err != nil {
		return nil, fmt.Errorf("live covers: %w", err)
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Join(os.TempDir(), "xani-covers")
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("live covers: work dir: %w", err)
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = DefaultAvatarBytes
	}
	return &LiveCovers{blob: cfg.Blob, tools: cfg.Tools, workDir: cfg.WorkDir, limit: cfg.MaxBytes}, nil
}

// MaxBytes is the accepted upload ceiling.
func (c *LiveCovers) MaxBytes() int64 { return c.limit }

// OwnsKey reports whether key is a cover this host uploaded — the only kind of
// cover a room may carry, so a host cannot put someone else's picture (or an
// arbitrary URL) on their card.
func OwnsLiveCover(userID int64, key string) bool {
	return strings.HasPrefix(key, fmt.Sprintf("%s/%d/", liveCoverPrefix, userID)) && blob.ValidKey(key)
}

// Put stores userID's cover and returns its key. Each upload gets a new key
// (time-named folder), so CDN and device caches never show a stale picture;
// the host's previous covers are dropped — a host has one card.
func (c *LiveCovers) Put(ctx context.Context, userID int64, mime string, body io.Reader) (string, error) {
	if _, ok := imageMimes[normalizeMime(mime)]; !ok {
		return "", httpx.E(http.StatusUnsupportedMediaType, "invalid_image",
			"Covers must be a JPEG, PNG, WebP or HEIC image.")
	}
	work, err := os.MkdirTemp(c.workDir, fmt.Sprintf("u%d-", userID))
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	src := filepath.Join(work, "source")
	if err := c.spool(body, src); err != nil {
		return "", err
	}
	probe, err := c.tools.Probe(ctx, src)
	if err != nil || probe.Width <= 0 || probe.Height <= 0 {
		return "", httpx.E(http.StatusUnprocessableEntity, "invalid_image", "That file could not be read as a picture.")
	}
	out, err := c.tools.ProcessLiveCover(ctx, src, work, probe)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", httpx.E(http.StatusUnprocessableEntity, "invalid_image", "That picture could not be processed.")
	}
	f, err := os.Open(out.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	key := fmt.Sprintf("%s/%d/%d/c.jpg", liveCoverPrefix, userID, time.Now().UnixMilli())
	if !blob.ValidKey(key) {
		return "", fmt.Errorf("live covers: built an invalid key %q", key)
	}
	// Older covers first, on a budget of their own: the new one must land
	// even if the cleanup is slow, and a leaked old object is not the host's problem.
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_ = c.blob.DeletePrefix(dctx, fmt.Sprintf("%s/%d", liveCoverPrefix, userID))
	cancel()
	if err := c.blob.Put(ctx, key, f, info.Size(), out.Mime); err != nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Picture storage is unavailable. Try again.")
	}
	return key, nil
}

func (c *LiveCovers) spool(body io.Reader, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(body, c.limit+1))
	if err != nil {
		return err
	}
	if n > c.limit {
		return httpx.E(http.StatusRequestEntityTooLarge, "image_too_large",
			fmt.Sprintf("Covers can be up to %d MB.", c.limit>>20))
	}
	if n == 0 {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_image", "No picture was sent.")
	}
	return f.Sync()
}
