package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveGiftTypeWebPAndSVGA(t *testing.T) {
	cases := []struct {
		mime, hint, ext, out string
	}{
		{"image/webp", "webp", "webp", "image/webp"},
		{"image/svg+xml", "svg", "svg", "image/svg+xml"},
		{"application/x-svga", "svga", "svga", "application/x-svga"},
		{"application/octet-stream", "svga", "svga", "application/x-svga"},
		{"", "webp", "webp", "image/webp"},
		{"image/png", "svga", "svga", "application/x-svga"},
		{"image/jpeg", "jpg", "jpg", "image/jpeg"},
	}
	for _, c := range cases {
		ext, mime, err := resolveGiftType(c.mime, c.hint)
		if err != nil {
			t.Fatalf("resolveGiftType(%q, %q): %v", c.mime, c.hint, err)
		}
		if ext != c.ext || mime != c.out {
			t.Fatalf("resolveGiftType(%q, %q) = %s %s, want %s %s", c.mime, c.hint, ext, mime, c.ext, c.out)
		}
	}
}

func TestVisualCatalog(t *testing.T) {
	if !VisualCatalog("image/svg+xml") || !VisualCatalog("image/webp") || !VisualCatalog("application/x-svga") {
		t.Fatal("SVG, WebP and SVGA must be shop/list pictures")
	}
	if VisualCatalog("video/mp4") || VisualCatalog("audio/mpeg") || VisualCatalog("application/json") {
		t.Fatal("video, audio and Lottie stay off the list-image slot")
	}
}

func TestSniffMagic(t *testing.T) {
	webp := []byte("RIFF....WEBP........")
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	if sniffMagic(webp) != "webp" {
		t.Fatalf("webp magic: %q", sniffMagic(webp))
	}
	svg := []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"></svg>`)
	if sniffMagic(svg) != "svg" {
		t.Fatalf("svg magic: %q", sniffMagic(svg))
	}
	pk := []byte{'P', 'K', 3, 4, 0, 0, 0, 0}
	if sniffMagic(pk) != "svga" {
		t.Fatalf("svga zip magic: %q", sniffMagic(pk))
	}
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	if sniffMagic(png) != "png" {
		t.Fatalf("png magic: %q", sniffMagic(png))
	}
}

func TestConfirmGiftBytesRemapsLyingType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bin")
	webp := make([]byte, 16)
	copy(webp[0:4], "RIFF")
	copy(webp[8:12], "WEBP")
	if err := os.WriteFile(path, webp, 0o644); err != nil {
		t.Fatal(err)
	}
	ext, mime, err := confirmGiftBytes(path, "png", "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if ext != "webp" || mime != "image/webp" {
		t.Fatalf("got %s %s", ext, mime)
	}
}
