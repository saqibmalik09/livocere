package profile

import (
	"sync"
	"time"
)

// cache is the hot read in front of Postgres: the profile screen and every
// post-write echo are served from memory, so opening Profile costs no query.
//
// It is sharded to keep 500M-MAU-shaped concurrency off one mutex, bounded so
// key cardinality cannot grow the process, and invalidated by writes rather
// than by time alone — a save is visible on the next read, always.
//
// The shared cache plane (Redis) slots in behind these four methods; nothing
// above this file knows where the bytes live.
type cache struct {
	shards [shardCount]shard
	ttl    time.Duration
	max    int // per shard
}

const shardCount = 32

type shard struct {
	mu    sync.RWMutex
	items map[int64]entry
}

type entry struct {
	view    View
	expires time.Time
}

func newCache(ttl time.Duration, max int) *cache {
	c := &cache{ttl: ttl, max: max / shardCount}
	if c.max < 64 {
		c.max = 64
	}
	for i := range c.shards {
		c.shards[i].items = make(map[int64]entry)
	}
	return c
}

func (c *cache) shard(id int64) *shard {
	// User ids are snowflakes: the low bits vary per id, the high bits are time.
	return &c.shards[uint64(id)&(shardCount-1)]
}

func (c *cache) get(id int64) (View, bool) {
	s := c.shard(id)
	s.mu.RLock()
	e, ok := s.items[id]
	s.mu.RUnlock()
	if !ok || time.Now().After(e.expires) {
		return View{}, false
	}
	return e.view, true
}

func (c *cache) put(id int64, v View) {
	s := c.shard(id)
	now := time.Now()
	s.mu.Lock()
	if len(s.items) >= c.max {
		c.evict(s, now)
	}
	s.items[id] = entry{view: v, expires: now.Add(c.ttl)}
	s.mu.Unlock()
}

func (c *cache) drop(id int64) {
	s := c.shard(id)
	s.mu.Lock()
	delete(s.items, id)
	s.mu.Unlock()
}

// evict runs under the shard lock: expired entries first, then whatever the map
// hands back until the shard is under its ceiling. Sampled eviction rather than
// strict LRU because the list bookkeeping would cost more than the occasional
// re-read it saves.
func (c *cache) evict(s *shard, now time.Time) {
	for id, e := range s.items {
		if now.After(e.expires) {
			delete(s.items, id)
		}
	}
	target := c.max * 9 / 10
	for id := range s.items {
		if len(s.items) <= target {
			return
		}
		delete(s.items, id)
	}
}
