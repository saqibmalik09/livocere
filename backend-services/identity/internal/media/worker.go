package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"xani.dev/identity/internal/blob"
	"xani.dev/identity/internal/store"
)

// Worker drains the media_jobs outbox with a bounded number of concurrent
// pipelines. It is its own bulkhead: an encode that pins the CPU cannot take a
// request goroutine with it, and a panic in one job is logged and retried,
// never allowed to take the process down.
//
// Multiple identity instances can run workers against the same table; claims
// use FOR UPDATE SKIP LOCKED and stale locks are reclaimed after StaleAfter.
type Worker struct {
	svc         *Service
	st          *store.Store
	blob        blob.Store
	tools       Tools
	workDir     string
	name        string
	concurrency int
	kick        chan struct{}
	wg          sync.WaitGroup
	cancel      context.CancelFunc
}

// WorkerConfig tunes the pool.
type WorkerConfig struct {
	Tools       Tools
	WorkDir     string
	Concurrency int
	Name        string
}

const (
	// pollEvery is the fallback when no kick arrives (another instance completed
	// the upload). Kicks make the local case instant.
	pollEvery = 5 * time.Second
	// staleAfter reclaims a job whose worker died mid-encode.
	staleAfter = 45 * time.Minute
	// jobTimeout bounds one pipeline end to end.
	jobTimeout = 60 * time.Minute
	// maxAttempts before an asset is marked failed.
	maxAttempts = 3
)

// NewWorker prepares the pool; Start runs it.
func NewWorker(svc *Service, st *store.Store, b blob.Store, cfg WorkerConfig) (*Worker, error) {
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 1
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = filepath.Join(os.TempDir(), "xani-media")
	}
	if err := os.MkdirAll(cfg.WorkDir, 0o755); err != nil {
		return nil, fmt.Errorf("media work dir: %w", err)
	}
	if cfg.Name == "" {
		host, _ := os.Hostname()
		cfg.Name = host + "/" + strconv.Itoa(os.Getpid())
	}
	return &Worker{
		svc: svc, st: st, blob: b, tools: cfg.Tools, workDir: cfg.WorkDir,
		name: cfg.Name, concurrency: cfg.Concurrency, kick: make(chan struct{}, 1),
	}, nil
}

// Kick wakes the pool; safe from any goroutine, never blocks.
func (w *Worker) Kick() {
	select {
	case w.kick <- struct{}{}:
	default:
	}
}

// Start launches the pool and the sweeper.
func (w *Worker) Start(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	for i := 0; i < w.concurrency; i++ {
		w.wg.Add(1)
		go w.loop(ctx)
	}
	w.wg.Add(1)
	go w.sweep(ctx)
}

// Stop waits for in-flight jobs to finish or the context to end.
func (w *Worker) Stop() {
	if w.cancel != nil {
		w.cancel()
	}
	w.wg.Wait()
}

func (w *Worker) loop(ctx context.Context) {
	defer w.wg.Done()
	for {
		ran := w.runOne(ctx)
		if ctx.Err() != nil {
			return
		}
		if ran {
			continue // more may be waiting
		}
		select {
		case <-ctx.Done():
			return
		case <-w.kick:
		case <-time.After(pollEvery):
		}
	}
}

// runOne claims and executes one job. Returns false when the queue is empty.
func (w *Worker) runOne(ctx context.Context) (ran bool) {
	claimCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	job, err := w.st.ClaimJob(claimCtx, w.name, staleAfter)
	cancel()
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			slog.Warn("media: claim failed", "err", err)
			time.Sleep(time.Second)
		}
		return false
	}

	defer func() {
		if r := recover(); r != nil {
			slog.Error("media: job panicked", "job", job.ID, "asset", job.AssetID, "panic", r, "stack", string(debug.Stack()))
			w.settle(ctx, job, fmt.Errorf("panic: %v", r))
		}
	}()

	jobCtx, cancelJob := context.WithTimeout(ctx, jobTimeout)
	defer cancelJob()
	start := time.Now()
	err = w.process(jobCtx, job)
	if err != nil {
		slog.Warn("media: job failed", "job", job.ID, "asset", job.AssetID, "attempt", job.Attempts, "err", err)
		w.settle(ctx, job, err)
		return true
	}
	slog.Info("media: job done", "job", job.ID, "asset", job.AssetID, "ms", time.Since(start).Milliseconds())
	w.svc.publishPost(context.WithoutCancel(ctx), job.PostID)
	return true
}

// settle decides retry vs fail after an error.
func (w *Worker) settle(ctx context.Context, job store.Job, cause error) {
	ctx = context.WithoutCancel(ctx)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var perm *permanentError
	if errors.As(cause, &perm) || job.Attempts >= maxAttempts {
		if err := w.st.FailJob(ctx, job, cause.Error()); err != nil {
			slog.Error("media: fail write", "job", job.ID, "err", err)
		}
		w.svc.publishPost(ctx, job.PostID)
		return
	}
	// Exponential-ish: 1m, 4m.
	delay := time.Duration(job.Attempts*job.Attempts) * time.Minute
	if err := w.st.RetryJob(ctx, job, delay, cause.Error()); err != nil {
		slog.Error("media: retry write", "job", job.ID, "err", err)
	}
}

// permanentError marks failures a retry will not fix (bad file, over limit).
type permanentError struct{ msg string }

func (e *permanentError) Error() string { return e.msg }

func permanent(format string, a ...any) error {
	return &permanentError{msg: fmt.Sprintf(format, a...)}
}

// process is the pipeline for one asset.
func (w *Worker) process(ctx context.Context, job store.Job) error {
	asset, err := w.st.GetAsset(ctx, job.AssetID)
	if err != nil {
		return err
	}
	if asset.State == store.AssetReady {
		return nil // a duplicate claim after a finished run: nothing to do
	}
	if err := w.st.MarkAssetProcessing(ctx, asset.ID); err != nil {
		return err
	}

	work, err := os.MkdirTemp(w.workDir, fmt.Sprintf("a%d-", asset.ID))
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	ext := videoMimes[asset.Mime]
	if asset.Kind == store.MediaImage {
		ext = imageMimes[asset.Mime]
	}
	if ext == "" {
		ext = "bin"
	}
	src := filepath.Join(work, "source."+ext)
	sha, err := w.assemble(ctx, asset, src)
	if err != nil {
		return err
	}

	probe, err := w.tools.Probe(ctx, src)
	if err != nil {
		return permanent("this file could not be read as %s: %v", kindName(asset.Kind), err)
	}
	limits := w.svc.Limits()
	if asset.Kind == store.MediaVideo && probe.DurationMs > limits.MaxVideoSeconds*1000+500 {
		return permanent("video is longer than %d minutes", limits.MaxVideoSeconds/60)
	}
	if probe.Width < 64 || probe.Height < 64 {
		return permanent("picture is too small (%dx%d)", probe.Width, probe.Height)
	}
	if ratio := float64(probe.Width) / float64(probe.Height); ratio < 1.0/2.6 || ratio > 2.6 {
		return permanent("aspect ratio %dx%d is not supported", probe.Width, probe.Height)
	}

	var outs []Output
	if asset.Kind == store.MediaVideo {
		outs, err = w.tools.TranscodeVideo(ctx, src, probe, work)
	} else {
		outs, err = w.tools.ProcessImage(ctx, src, probe, work)
	}
	if err != nil {
		if ctx.Err() != nil {
			return err // timeout / shutdown: retry later
		}
		return permanent("processing failed: %v", err)
	}

	// Keys are content-addressed per asset: a new upload is a new key, so CDN
	// caches never need purging.
	base := fmt.Sprintf("m/%s/%d", asset.CreatedAt.UTC().Format("2006/01"), asset.ID)
	rends := make([]store.Rendition, 0, len(outs))
	for _, o := range outs {
		key := base + "/" + o.Name + filepath.Ext(o.Path)
		if err := w.putFile(ctx, key, o.Path, o.Mime); err != nil {
			return fmt.Errorf("store %s: %w", o.Name, err)
		}
		rends = append(rends, store.Rendition{
			Name: o.Name, Key: key, Mime: o.Mime, Width: o.Width, Height: o.Height,
			Bytes: fileSize(o.Path), Bitrate: o.Bitrate,
		})
	}
	// Keep the original (privately named) for a future re-encode with a better
	// codec; the staging parts go.
	sourceKey := fmt.Sprintf("o/%s/%d/source.%s", asset.CreatedAt.UTC().Format("2006/01"), asset.ID, ext)
	if err := w.putFile(ctx, sourceKey, src, asset.Mime); err != nil {
		return fmt.Errorf("store original: %w", err)
	}

	if err := w.st.FinishJob(ctx, job, sourceKey, probe.Width, probe.Height, probe.DurationMs, sha, rends); err != nil {
		return err
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	if err := w.blob.DeletePrefix(cleanup, asset.SourceKey); err != nil {
		slog.Warn("media: staging cleanup", "asset", asset.ID, "err", err)
	}
	return nil
}

// assemble streams the parts in order into one local file and returns the
// whole-file SHA-256. It reads the part list from the session the asset came
// from (source_key is the staging prefix until the job finishes).
func (w *Worker) assemble(ctx context.Context, asset store.Asset, dst string) ([]byte, error) {
	var uploadID int64
	if _, err := fmt.Sscanf(asset.SourceKey, "up/%d", &uploadID); err != nil {
		return nil, permanent("asset has no staging parts")
	}
	parts, err := w.st.ReceivedParts(ctx, uploadID)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return nil, permanent("no parts on record")
	}
	f, err := os.Create(dst)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	var total int64
	for i, n := range parts {
		if int32(i) != n {
			return nil, permanent("missing part %d", i)
		}
		rc, _, err := w.blob.Open(ctx, partKey(uploadID, n))
		if err != nil {
			if errors.Is(err, blob.ErrNotFound) {
				return nil, permanent("part %d is missing from storage", n)
			}
			return nil, err
		}
		written, err := io.Copy(io.MultiWriter(f, h), rc)
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		total += written
	}
	if total != asset.SourceBytes {
		return nil, permanent("assembled %d bytes, expected %d", total, asset.SourceBytes)
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func (w *Worker) putFile(ctx context.Context, key, path, mime string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	return w.blob.Put(ctx, key, f, info.Size(), mime)
}

// sweep aborts expired sessions and drops their staging bytes, hourly.
func (w *Worker) sweep(ctx context.Context) {
	defer w.wg.Done()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		sctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		ids, err := w.st.ExpireUploads(sctx, 200)
		if err != nil {
			slog.Warn("media: expire uploads", "err", err)
		}
		for _, id := range ids {
			if err := w.blob.DeletePrefix(sctx, stagingPrefix(id)); err != nil {
				slog.Warn("media: expired cleanup", "upload", id, "err", err)
			}
		}
		cancel()
	}
}
