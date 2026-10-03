package rewards

import (
	"container/heap"
	"context"
	"sync"
	"time"
)

// scheduler is the in-memory per-user wake heap. It is an accelerator for
// the 5-second realtime target only: every wake it would produce is also
// produced by the durable due-sweeper within its interval, so a crash or
// a dropped hint delays a reward, never loses it.
type scheduler struct {
	mu    sync.Mutex
	items map[int64]*schedItem
	heap  schedHeap
	wake  chan struct{}
}

type schedItem struct {
	user int64
	at   time.Time
	idx  int
}

type schedHeap []*schedItem

func (h schedHeap) Len() int            { return len(h) }
func (h schedHeap) Less(i, j int) bool  { return h[i].at.Before(h[j].at) }
func (h schedHeap) Swap(i, j int)       { h[i], h[j] = h[j], h[i]; h[i].idx = i; h[j].idx = j }
func (h *schedHeap) Push(x any)         { it := x.(*schedItem); it.idx = len(*h); *h = append(*h, it) }
func (h *schedHeap) Pop() any           { old := *h; n := len(old); it := old[n-1]; *h = old[:n-1]; return it }

func newScheduler() *scheduler {
	return &scheduler{items: map[int64]*schedItem{}, wake: make(chan struct{}, 1)}
}

// schedule sets the user's next wake (earliest wins).
func (s *scheduler) schedule(user int64, at time.Time) {
	s.mu.Lock()
	if it, ok := s.items[user]; ok {
		if at.Before(it.at) {
			it.at = at
			heap.Fix(&s.heap, it.idx)
		}
	} else {
		it := &schedItem{user: user, at: at}
		s.items[user] = it
		heap.Push(&s.heap, it)
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *scheduler) cancel(user int64) {
	s.mu.Lock()
	if it, ok := s.items[user]; ok {
		heap.Remove(&s.heap, it.idx)
		delete(s.items, user)
	}
	s.mu.Unlock()
}

// pop returns due users and the wait until the next one.
func (s *scheduler) pop(now time.Time, max int) ([]int64, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var due []int64
	for len(s.heap) > 0 && len(due) < max {
		top := s.heap[0]
		if top.at.After(now) {
			break
		}
		heap.Pop(&s.heap)
		delete(s.items, top.user)
		due = append(due, top.user)
	}
	wait := 2 * time.Second
	if len(s.heap) > 0 {
		if d := s.heap[0].at.Sub(now); d < wait {
			wait = d
		}
		if wait < 50*time.Millisecond {
			wait = 50 * time.Millisecond
		}
	}
	return due, wait
}

func (s *scheduler) size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.heap)
}

// runHints drains the hint channel: each hint is an immediate evaluation
// (bounded concurrency so a burst of room closes cannot starve Postgres).
func (s *Service) runHints(ctx context.Context) {
	sem := make(chan struct{}, 16)
	for {
		select {
		case <-ctx.Done():
			return
		case user := <-s.hints:
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			go func(u int64) {
				defer func() { <-sem }()
				s.evaluate(ctx, u, SrcHint)
			}(user)
		}
	}
}

// runScheduler fires evaluations at projected threshold instants.
func (s *Service) runScheduler(ctx context.Context) {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	for {
		due, wait := s.sched.pop(time.Now(), 200)
		for _, u := range due {
			s.evaluate(ctx, u, SrcScheduler)
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-s.sched.wake:
		}
	}
}
