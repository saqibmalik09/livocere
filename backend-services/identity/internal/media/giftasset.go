package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"xani.dev/identity/internal/blob"
	"xani.dev/pkg/httpx"
)

const giftPrefix = "gf"

// DefaultGiftAssetBytes caps listing/animation uploads (video animations need headroom).
const DefaultGiftAssetBytes = 40 << 20

// GiftAssets stores catalog listing images and animations as public objects.
// Files are stored as-uploaded (no encode ladder) so SVG and MP4 work.
type GiftAssets struct {
	blob    blob.Store
	workDir string
	limit   int64
}

// NewGiftAssets prepares the catalog asset store.
func NewGiftAssets(store blob.Store, workDir string, maxBytes int64) (*GiftAssets, error) {
	if store == nil {
		return nil, fmt.Errorf("gift assets: blob store required")
	}
	if workDir == "" {
		workDir = filepath.Join(os.TempDir(), "xani-gifts")
	}
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return nil, err
	}
	if maxBytes <= 0 {
		maxBytes = DefaultGiftAssetBytes
	}
	return &GiftAssets{blob: store, workDir: workDir, limit: maxBytes}, nil
}

// MaxBytes is the upload ceiling.
func (g *GiftAssets) MaxBytes() int64 { return g.limit }

var giftMimes = map[string]string{
	"image/jpeg":               "jpg",
	"image/jpg":                "jpg",
	"image/png":                "png",
	"image/webp":               "webp",
	"image/gif":                "gif",
	"image/svg+xml":            "svg",
	"image/x-icon":             "ico",
	"image/vnd.microsoft.icon": "ico",
	"video/mp4":                "mp4",
	"video/webm":               "webm",
	"application/octet-stream": "", // resolved by extension hint
}

// Put stores a gift asset and returns its relative key + normalized mime.
// kind is "listing" or "anim".
func (g *GiftAssets) Put(ctx context.Context, assetID int64, kind, mime, extHint string, body io.Reader) (key string, outMime string, err error) {
	mime = normalizeMime(mime)
	ext, ok := giftMimes[mime]
	if !ok {
		return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"Use JPEG, PNG, WebP, GIF, SVG, MP4 or WebM.")
	}
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(extHint, "."))
		switch ext {
		case "jpg", "jpeg":
			ext, mime = "jpg", "image/jpeg"
		case "png":
			ext, mime = "png", "image/png"
		case "webp":
			ext, mime = "webp", "image/webp"
		case "gif":
			ext, mime = "gif", "image/gif"
		case "svg":
			ext, mime = "svg", "image/svg+xml"
		case "mp4":
			ext, mime = "mp4", "video/mp4"
		case "webm":
			ext, mime = "webm", "video/webm"
		default:
			return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
				"Could not detect a supported file type.")
		}
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "listing" && kind != "anim" {
		kind = "listing"
	}

	work, err := os.MkdirTemp(g.workDir, "gf-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "bin")
	f, err := os.Create(src)
	if err != nil {
		return "", "", err
	}
	n, err := io.Copy(f, io.LimitReader(body, g.limit+1))
	_ = f.Close()
	if err != nil {
		return "", "", err
	}
	if n == 0 {
		return "", "", httpx.E(http.StatusUnprocessableEntity, "empty_file", "No file was sent.")
	}
	if n > g.limit {
		return "", "", httpx.E(http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("Gift files can be up to %d MB.", g.limit>>20))
	}

	return g.putFile(ctx, giftPrefix, assetID, kind, ext, mime, src, n)
}

// PutPrefixed stores a catalog asset under an alternate prefix (e.g. "st", "br").
func (g *GiftAssets) PutPrefixed(ctx context.Context, prefix string, assetID int64, kind, mime, extHint string, body io.Reader) (key string, outMime string, err error) {
	prefix = strings.Trim(strings.ToLower(strings.TrimSpace(prefix)), "/")
	if prefix == "" {
		prefix = giftPrefix
	}
	mime = normalizeMime(mime)
	ext, ok := giftMimes[mime]
	if !ok {
		return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"Use JPEG, PNG, WebP, GIF, SVG, MP4 or WebM.")
	}
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(extHint, "."))
		switch ext {
		case "jpg", "jpeg":
			ext, mime = "jpg", "image/jpeg"
		case "png":
			ext, mime = "png", "image/png"
		case "webp":
			ext, mime = "webp", "image/webp"
		case "gif":
			ext, mime = "gif", "image/gif"
		case "svg":
			ext, mime = "svg", "image/svg+xml"
		case "mp4":
			ext, mime = "mp4", "video/mp4"
		case "webm":
			ext, mime = "webm", "video/webm"
		case "ico":
			ext, mime = "ico", "image/x-icon"
		default:
			return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
				"Could not detect a supported file type.")
		}
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "asset"
	}
	work, err := os.MkdirTemp(g.workDir, prefix+"-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "bin")
	f, err := os.Create(src)
	if err != nil {
		return "", "", err
	}
	n, err := io.Copy(f, io.LimitReader(body, g.limit+1))
	_ = f.Close()
	if err != nil {
		return "", "", err
	}
	if n == 0 {
		return "", "", httpx.E(http.StatusUnprocessableEntity, "empty_file", "No file was sent.")
	}
	if n > g.limit {
		return "", "", httpx.E(http.StatusRequestEntityTooLarge, "file_too_large",
			fmt.Sprintf("Files can be up to %d MB.", g.limit>>20))
	}
	return g.putFile(ctx, prefix, assetID, kind, ext, mime, src, n)
}

func (g *GiftAssets) putFile(ctx context.Context, prefix string, assetID int64, kind, ext, mime, src string, n int64) (string, string, error) {
	key := fmt.Sprintf("%s/%d/%s.%s", prefix, assetID, kind, ext)
	if !blob.ValidKey(key) {
		return "", "", fmt.Errorf("catalog assets: invalid key %q", key)
	}
	rf, err := os.Open(src)
	if err != nil {
		return "", "", err
	}
	defer rf.Close()
	if err := g.blob.Put(ctx, key, rf, n, mime); err != nil {
		return "", "", httpx.E(http.StatusServiceUnavailable, "storage_unavailable",
			"File storage is unavailable. Try again.")
	}
	return key, mime, nil
}

// Drop removes a gift object when the catalog no longer points at it.
func (g *GiftAssets) Drop(ctx context.Context, key string) error {
	return g.DropPrefixed(ctx, giftPrefix, key)
}

// DropPrefixed removes an object when it matches the given catalog prefix.
func (g *GiftAssets) DropPrefixed(ctx context.Context, prefix, key string) error {
	key = strings.TrimSpace(key)
	prefix = strings.Trim(strings.ToLower(strings.TrimSpace(prefix)), "/")
	if key == "" || prefix == "" || !strings.HasPrefix(key, prefix+"/") {
		return nil
	}
	return g.blob.Delete(ctx, key)
}
