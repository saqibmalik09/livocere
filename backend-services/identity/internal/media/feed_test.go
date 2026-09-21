package media

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"xani.dev/identity/internal/store"
)

// A cold head with 50 concurrent readers runs the loader once.
func TestHeadCacheSingleflight(t *testing.T) {
	c := newHeadCache(time.Minute)
	var loads atomic.Int32
	load := func(ctx context.Context) ([]store.Post, error) {
		loads.Add(1)
		time.Sleep(20 * time.Millisecond)
		return []store.Post{{ID: 1}}, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := c.get(context.Background(), load)
			if err != nil || len(p) != 1 {
				t.Errorf("get: %v %v", p, err)
			}
		}()
	}
	wg.Wait()
	if n := loads.Load(); n != 1 {
		t.Fatalf("loader ran %d times, want 1", n)
	}
}

// A failing refresh serves the last good page instead of an error.
func TestHeadCacheServesStaleOnError(t *testing.T) {
	c := newHeadCache(time.Millisecond)
	ok := func(ctx context.Context) ([]store.Post, error) { return []store.Post{{ID: 7}}, nil }
	if _, err := c.get(context.Background(), ok); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Millisecond)
	bad := func(ctx context.Context) ([]store.Post, error) { return nil, errors.New("db down") }
	p, err := c.get(context.Background(), bad)
	if err != nil || len(p) != 1 || p[0].ID != 7 {
		t.Fatalf("stale serve: %v %v", p, err)
	}
}

// invalidate forces the next read to reload.
func TestHeadCacheInvalidate(t *testing.T) {
	c := newHeadCache(time.Minute)
	var loads atomic.Int32
	load := func(ctx context.Context) ([]store.Post, error) { loads.Add(1); return nil, nil }
	_, _ = c.get(context.Background(), load)
	_, _ = c.get(context.Background(), load)
	c.invalidate()
	_, _ = c.get(context.Background(), load)
	if n := loads.Load(); n != 2 {
		t.Fatalf("loads = %d, want 2", n)
	}
}
