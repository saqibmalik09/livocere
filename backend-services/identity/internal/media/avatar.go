package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"xani.dev/identity/internal/blob"
	"xani.dev/pkg/httpx"
)

// avatarPrefix is the storage namespace for profile pictures.
//
// Avatars are deliberately not assets and not posts: they have their own
// prefix, their own lifecycle (one current object per account, replaced in
// place), and they never enter the post pipeline, the feed, or a user's grid.
// Mixing them into `m/` would put a profile picture one query away from being
// treated as something the account published.
const avatarPrefix = "av"

// DefaultAvatarBytes bounds the upload. The client downscales before sending —
// a 512² square needs nothing more — so this is the ceiling for a phone that
// sends a raw camera still, not the expected size.
const DefaultAvatarBytes = 12 << 20

// Avatars turns an uploaded picture into the single public square object a
// profile row points at.
//
// Unlike posts, this runs inline on the request: one crop-and-scale of a still
// is tens of milliseconds, and the caller is a user watching their own picture
// change. Handing it to the worker would mean showing them a placeholder for
// no reason.
type Avatars struct {
	blob    blob.Store
	tools   Tools
	workDir string
	limit   int64
}

// AvatarConfig wires the pipeline.
type AvatarConfig struct {
	Blob     blob.Store
	Tools    Tools
	WorkDir  string
	MaxBytes int64
}

// NewAvatars prepares the pipeline, failing fast when the tools or the scratch
// directory are missing — a broken avatar path must not look healthy at boot
// and then reject every user.
func NewAvatars(cfg AvatarConfig) (*Avatars, error) {
	if cfg.Blob == nil {
		return nil, fmt.Errorf("avatars: blob store required")
	}
	if err := cfg.Tools.Available(); err != nil {
		return nil, fmt.Errorf("avatars: %w", err)
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Join(os.TempDir(), "xani-avatars")
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("avatars: work dir: %w", err)
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = DefaultAvatarBytes
	}
	return &Avatars{blob: cfg.Blob, tools: cfg.Tools, workDir: cfg.WorkDir, limit: cfg.MaxBytes}, nil
}

// MaxBytes is the accepted upload ceiling, reported in /v1/config so the app
// can downscale to fit instead of discovering the limit after the upload.
func (a *Avatars) MaxBytes() int64 { return a.limit }

// Put stores userID's picture for rev and returns its key.
//
// rev names the folder, so a new picture is a new key: the CDN and every
// device cache are correct with no purge and no cache-busting parameter, and
// two devices uploading at once cannot overwrite each other.
func (a *Avatars) Put(ctx context.Context, userID int64, rev int32, mime string, body io.Reader) (string, error) {
	if _, ok := imageMimes[normalizeMime(mime)]; !ok {
		return "", httpx.E(http.StatusUnsupportedMediaType, "invalid_image",
			"Profile pictures must be a JPEG, PNG, WebP or HEIC image.")
	}

	work, err := os.MkdirTemp(a.workDir, fmt.Sprintf("u%d-", userID))
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	src := filepath.Join(work, "source")
	if err := a.spool(body, src); err != nil {
		return "", err
	}

	// Probe before encode: it is what rejects a renamed video or a file that is
	// not an image at all, with a message the user can act on.
	probe, err := a.tools.Probe(ctx, src)
	if err != nil || probe.Width <= 0 || probe.Height <= 0 {
		return "", httpx.E(http.StatusUnprocessableEntity, "invalid_image",
			"That file could not be read as a picture.")
	}
	out, err := a.tools.ProcessAvatar(ctx, src, work, probe)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", httpx.E(http.StatusUnprocessableEntity, "invalid_image",
			"That picture could not be processed.")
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
	key := fmt.Sprintf("%s/%d/%d/a.jpg", avatarPrefix, userID, rev)
	if !blob.ValidKey(key) {
		return "", fmt.Errorf("avatars: built an invalid key %q", key)
	}
	if err := a.blob.Put(ctx, key, f, info.Size(), out.Mime); err != nil {
		return "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"Picture storage is unavailable. Try again.")
	}
	return key, nil
}

// Drop removes a picture the profile no longer points at. Failure is not the
// caller's problem — the new avatar is already live — so callers log and move
// on rather than failing a save over a leaked object.
func (a *Avatars) Drop(ctx context.Context, key string) error {
	dir := path.Dir(strings.TrimSpace(key))
	if dir == "." || !strings.HasPrefix(dir, avatarPrefix+"/") {
		return nil // a legacy or external avatar_url: not ours to delete
	}
	return a.blob.DeletePrefix(ctx, dir)
}

// spool writes the upload to disk, refusing to read past the limit so a client
// that lies about Content-Length cannot fill the scratch disk.
func (a *Avatars) spool(body io.Reader, dst string) error {
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(body, a.limit+1))
	if err != nil {
		return err
	}
	if n > a.limit {
		return httpx.E(http.StatusRequestEntityTooLarge, "image_too_large",
			fmt.Sprintf("Profile pictures can be up to %d MB.", a.limit>>20))
	}
	if n == 0 {
		return httpx.E(http.StatusUnprocessableEntity, "invalid_image", "No picture was sent.")
	}
	return f.Sync()
}

// normalizeMime drops the parameters a browser or phone may append
// ("image/jpeg; charset=binary") before the mime is matched.
func normalizeMime(mime string) string {
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	return strings.ToLower(strings.TrimSpace(mime))
}
