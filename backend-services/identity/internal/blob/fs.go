package blob

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// FS stores objects as files under one root. nginx serves the same root at the
// public media prefix with long cache headers; keys are content-addressed per
// asset so a re-upload is a new key, never an overwrite the CDN would have to
// purge.
type FS struct {
	root string
}

// NewFS creates the root if needed and checks it is writable.
func NewFS(root string) (*FS, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("blob fs: %w", err)
	}
	probe, err := os.CreateTemp(abs, ".probe-*")
	if err != nil {
		return nil, fmt.Errorf("blob fs: root not writable: %w", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return &FS{root: abs}, nil
}

func (f *FS) path(key string) (string, error) {
	if !ValidKey(key) {
		return "", fmt.Errorf("blob: invalid key %q", key)
	}
	return filepath.Join(f.root, filepath.FromSlash(key)), nil
}

// Put writes to a temp file in the target directory and renames, so a reader
// (nginx) never sees a half-written object.
func (f *FS) Put(ctx context.Context, key string, r io.Reader, size int64, _ string) error {
	dst, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".part-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpName) }

	n, err := io.Copy(tmp, &ctxReader{ctx: ctx, r: io.LimitReader(r, size)})
	if err != nil {
		cleanup()
		return err
	}
	if n != size {
		cleanup()
		return fmt.Errorf("blob fs: short write for %s: %d of %d bytes", key, n, size)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// Open returns the file and its size.
func (f *FS) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	p, err := f.path(key)
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Open(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

// Delete removes one object.
func (f *FS) Delete(_ context.Context, key string) error {
	p, err := f.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// DeletePrefix removes a directory subtree. The prefix must be a directory
// path (a staging area), never the root.
func (f *FS) DeletePrefix(_ context.Context, prefix string) error {
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix == "" || !ValidKey(prefix) {
		return fmt.Errorf("blob: refusing to delete prefix %q", prefix)
	}
	return os.RemoveAll(filepath.Join(f.root, filepath.FromSlash(prefix)))
}

// LocalPath is used by the transcoder to hand ffmpeg a file directly instead
// of streaming a copy through the process. Only the FS driver can offer it.
func (f *FS) LocalPath(key string) (string, bool) {
	p, err := f.path(key)
	if err != nil {
		return "", false
	}
	return p, true
}

// ctxReader aborts a long copy when the request is cancelled.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}
