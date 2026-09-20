package snowflake

import (
	"sync"
	"testing"
	"time"
)

func TestUniqueAndSorted(t *testing.T) {
	g, err := New(3, 7)
	if err != nil {
		t.Fatal(err)
	}
	const n = 50_000
	ids := make([]int64, n)
	for i := range ids {
		ids[i] = g.Next()
	}
	seen := make(map[int64]bool, n)
	for i, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate id at %d", i)
		}
		seen[id] = true
		if i > 0 && id <= ids[i-1] {
			t.Fatalf("ids not strictly increasing at %d", i)
		}
		if Cell(id) != 3 {
			t.Fatalf("cell mismatch: %d", Cell(id))
		}
	}
}

func TestConcurrentUnique(t *testing.T) {
	g, _ := New(0, 0)
	var mu sync.Mutex
	seen := make(map[int64]bool)
	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]int64, 5000)
			for i := range local {
				local[i] = g.Next()
			}
			mu.Lock()
			defer mu.Unlock()
			for _, id := range local {
				if seen[id] {
					t.Error("duplicate id under concurrency")
					return
				}
				seen[id] = true
			}
		}()
	}
	wg.Wait()
}

func TestTimeExtraction(t *testing.T) {
	g, _ := New(0, 0)
	before := time.Now().Add(-time.Second)
	id := g.Next()
	after := time.Now().Add(time.Second)
	ts := Time(id)
	if ts.Before(before) || ts.After(after) {
		t.Fatalf("embedded time %v outside [%v, %v]", ts, before, after)
	}
}

func TestRangeValidation(t *testing.T) {
	if _, err := New(256, 0); err == nil {
		t.Fatal("cell 256 should be rejected")
	}
	if _, err := New(0, 32); err == nil {
		t.Fatal("worker 32 should be rejected")
	}
}
