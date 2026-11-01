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

// liveBgPrefix is the storage namespace for audio-room photo backdrops the
// host picks from their camera roll. Separate from live covers (`lc`) so a
// new backdrop never deletes the listing card, and a hostile URL can never
// be pointed at the room — only a key this host uploaded.
const liveBgPrefix = "lb"

// LiveBgs turns an uploaded picture into the one backdrop an audio room
// paints for every device in it.
type LiveBgs struct {
	blob    blob.Store
	tools   Tools
	workDir string
	limit   int64
}

// NewLiveBgs prepares the pipeline; same tooling and limits as covers.
func NewLiveBgs(cfg AvatarConfig) (*LiveBgs, error) {
	if cfg.Blob == nil {
		return nil, fmt.Errorf("live backgrounds: blob store required")
	}
	if err := cfg.Tools.Available(); err != nil {
		return nil, fmt.Errorf("live backgrounds: %w", err)
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Join(os.TempDir(), "xani-live-bg")
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("live backgrounds: work dir: %w", err)
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = DefaultAvatarBytes
	}
	return &LiveBgs{blob: cfg.Blob, tools: cfg.Tools, workDir: cfg.WorkDir, limit: cfg.MaxBytes}, nil
}

// MaxBytes is the accepted upload ceiling.
func (c *LiveBgs) MaxBytes() int64 { return c.limit }

// OwnsLiveBg reports whether key is a backdrop this host uploaded.
func OwnsLiveBg(userID int64, key string) bool {
	return strings.HasPrefix(key, fmt.Sprintf("%s/%d/", liveBgPrefix, userID)) && blob.ValidKey(key)
}

// Put stores userID's audio-room backdrop and returns its key. Each upload
// gets a new key so CDN caches never show a stale picture; the host's
// previous backdrops under this prefix are dropped.
func (c *LiveBgs) Put(ctx context.Context, userID int64, mime string, body io.Reader) (string, error) {
	if _, ok := imageMimes[normalizeMime(mime)]; !ok {
		return "", httpx.E(http.StatusUnsupportedMediaType, "invalid_image",
			"Backgrounds must be a JPEG, PNG, WebP or HEIC image.")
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
	out, err := c.tools.ProcessLiveBg(ctx, src, work, probe)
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
	key := fmt.Sprintf("%s/%d/%d/b.jpg", liveBgPrefix, userID, time.Now().UnixMilli())
	if !blob.ValidKey(key) {
		return "", fmt.Errorf("live backgrounds: built an invalid key %q", key)
	}
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	_ = c.blob.DeletePrefix(dctx, fmt.Sprintf("%s/%d", liveBgPrefix, userID))
	cancel()
	if err := c.blob.Put(ctx, key, f, info.Size(), out.Mime); err != nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable", "Picture storage is unavailable. Try again.")
	}
	return key, nil
}

func (c *LiveBgs) spool(body io.Reader, dst string) error {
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
			fmt.Sprintf("Backgrounds can be up to %d MB.", c.limit>>20))
	}
	if n == 0 {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_image", "No picture was sent.")
	}
	return f.Sync()
}
