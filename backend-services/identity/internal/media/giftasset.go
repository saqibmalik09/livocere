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

// giftMimes maps an upload Content-Type to the stored extension. Browsers
// send no type (or application/octet-stream) for SVGA and several audio
// formats, so those resolve through the extension hint below.
var giftMimes = map[string]string{
	"image/jpeg":               "jpg",
	"image/jpg":                "jpg",
	"image/png":                "png",
	"image/apng":               "png",
	"image/webp":               "webp",
	"image/gif":                "gif",
	"image/svg+xml":            "svg",
	"image/x-icon":             "ico",
	"image/vnd.microsoft.icon": "ico",
	"video/mp4":                "mp4",
	"video/webm":               "webm",
	// Animations
	"application/x-svga":     "svga",
	"image/svga":             "svga",
	"application/svga":       "svga",
	"application/json":       "json", // Lottie
	"application/zip":        "",     // SVGA 1.x is a zip; resolved by extension
	"application/x-zip-compressed": "",
	// Sounds
	"audio/mpeg":  "mp3",
	"audio/mp3":   "mp3",
	"audio/aac":   "aac",
	"audio/x-aac": "aac",
	"audio/mp4":   "m4a",
	"audio/x-m4a": "m4a",
	"audio/m4a":   "m4a",
	"audio/ogg":   "ogg",
	"audio/wav":   "wav",
	"audio/x-wav": "wav",
	"audio/wave":  "wav",
	"audio/webm":  "weba",
	"audio/flac":  "flac",
	"audio/x-flac": "flac",
	// Unknown: resolved by extension hint
	"application/octet-stream": "",
	"":                         "",
}

// giftExts maps an extension hint to (ext, mime) when the browser sent none.
var giftExts = map[string][2]string{
	"jpg": {"jpg", "image/jpeg"}, "jpeg": {"jpg", "image/jpeg"},
	"png": {"png", "image/png"}, "apng": {"png", "image/apng"},
	"webp": {"webp", "image/webp"}, "gif": {"gif", "image/gif"},
	"svg": {"svg", "image/svg+xml"}, "ico": {"ico", "image/x-icon"},
	"mp4": {"mp4", "video/mp4"}, "webm": {"webm", "video/webm"},
	"svga": {"svga", "application/x-svga"}, "json": {"json", "application/json"},
	"mp3": {"mp3", "audio/mpeg"}, "aac": {"aac", "audio/aac"},
	"m4a": {"m4a", "audio/mp4"}, "ogg": {"ogg", "audio/ogg"}, "oga": {"ogg", "audio/ogg"},
	"wav": {"wav", "audio/wav"}, "weba": {"weba", "audio/webm"}, "flac": {"flac", "audio/flac"},
}

const giftMediaHelp = "Use JPEG, PNG, WebP, GIF, SVG, SVGA, Lottie JSON, MP4, WebM, or MP3/AAC/M4A/OGG/WAV audio."

// resolveGiftType turns (Content-Type, extension hint) into the stored
// extension and canonical mime. The hint wins whenever the type is generic.
func resolveGiftType(mime, extHint string) (ext, outMime string, err error) {
	mime = normalizeMime(mime)
	hint := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(extHint, ".")))
	ext, known := giftMimes[mime]
	if !known {
		// A type we do not list but an extension we do (e.g. audio/x-mpeg-3 .mp3).
		if h, ok := giftExts[hint]; ok {
			return h[0], h[1], nil
		}
		return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media", giftMediaHelp)
	}
	if ext == "" {
		h, ok := giftExts[hint]
		if !ok {
			return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
				"Could not detect the file type. "+giftMediaHelp)
		}
		return h[0], h[1], nil
	}
	// A generic image/png Content-Type on a .svga file: the extension is the truth.
	if h, ok := giftExts[hint]; ok && h[0] != ext && (hint == "svga" || hint == "json") {
		return h[0], h[1], nil
	}
	return ext, mime, nil
}

// Put stores a gift asset and returns its relative key + normalized mime.
// kind is "listing", "anim" or "sound".
func (g *GiftAssets) Put(ctx context.Context, assetID int64, kind, mime, extHint string, body io.Reader) (key string, outMime string, err error) {
	ext, mime, err := resolveGiftType(mime, extHint)
	if err != nil {
		return "", "", err
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case "listing", "anim", "sound", "banner":
	default:
		kind = "listing"
	}
	if kind == "sound" && !strings.HasPrefix(mime, "audio/") {
		return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"Gift sounds must be an audio file (MP3, AAC, M4A, OGG, WAV).")
	}
	if (kind == "listing" || kind == "banner") && !strings.HasPrefix(mime, "image/") {
		return "", "", httpx.E(http.StatusUnsupportedMediaType, "invalid_media",
			"The list image must be JPEG, PNG, WebP, GIF or SVG.")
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
	ext, mime, err := resolveGiftType(mime, extHint)
	if err != nil {
		return "", "", err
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
