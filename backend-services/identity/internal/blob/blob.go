// Package blob is the object store behind every media byte.
//
// Keys are relative ("m/2026/09/123/720p.mp4"); no host, no bucket, no scheme.
// Rows in Postgres hold keys, config holds the public prefix, and a CDN or bucket
// move is a config change. The API process never serves media bytes to viewers:
// it writes here, and nginx / the object store / the CDN serve reads.
//
// Two drivers ship: [FS] for a single droplet (nginx serves the directory) and
// [S3] for any S3-compatible service (MinIO, DigitalOcean Spaces, Cloudflare R2,
// AWS). Both are selected by env; nothing above this package knows which.
package blob

import (
	"context"
	"errors"
	"io"
	"regexp"
)

// ErrNotFound is returned by Open/Stat for a missing key.
var ErrNotFound = errors.New("blob: not found")

// Store is the minimum surface the pipeline needs. Every call is bounded by the
// caller's context.
type Store interface {
	// Put writes size bytes from r under key, replacing any existing object.
	// Implementations must not read past size.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Open streams an object. Callers close the reader.
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	// Delete removes an object; deleting a missing key is not an error.
	Delete(ctx context.Context, key string) error
	// DeletePrefix removes every object under prefix (staging cleanup).
	DeletePrefix(ctx context.Context, prefix string) error
}

var keyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/-]{0,255}$`)

// ValidKey reports whether a key is safe to hand to any driver: relative,
// lowercase, no traversal, no empty segments.
func ValidKey(key string) bool {
	if !keyRe.MatchString(key) {
		return false
	}
	for _, seg := range splitSegments(key) {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func splitSegments(key string) []string {
	var out []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			out = append(out, key[start:i])
			start = i + 1
		}
	}
	return append(out, key[start:])
}
