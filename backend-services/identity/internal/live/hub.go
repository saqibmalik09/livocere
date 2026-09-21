// Package live is the fan-out that makes one write show up on every surface.
//
// A profile edit or a wallet movement publishes here, and every device stream
// subscribed to that user receives it without polling. Buffers are bounded and
// a wedged subscriber is dropped, never waited on: realtime must not be able to
// stall the request that produced the event.
//
// This hub is in-process. When identity runs on more than one instance, the
// broker (Redis / NATS) fans the same [Event] into [Hub.Publish] on each one —
// publishers and subscribers do not change.
package live

import (
	"sync"
	"sync/atomic"
)

// Event is one realtime message. Kind tells the client which cache to patch;
// Rev lets it drop anything older than what it already shows.
type Event struct {
	Kind string `json:"kind"` // "profile" | "wallet"
	Rev  int64  `json:"rev"`
	Data any    `json:"data"`
}

// Event kinds.
const (
	KindProfile = "profile"
	KindWallet  = "wallet"
	// KindPost carries a post's current state: sent when an upload completes
	// (processing) and again when the pipeline finishes (live / failed).
	KindPost = "post"
	// KindComment is a new comment on a post, sent on the post's topic to every
	// device with that post's comment sheet open.
	KindComment = "comment"
	// KindCounts is a post's counters after a like/save/comment, on the post's topic.
	KindCounts = "counts"
	// KindPostGone is an author retiring a post, on the author's topic: every
	// surface holding that id drops it (grid cell, feed card, open viewer).
	KindPostGone = "post_gone"
	// KindProfileViews is "somebody opened your profile": the new visit count on
	// the owner's topic, so the header moves while they are looking at it.
	KindProfileViews = "profile_views"
)

// PostTopic maps a post id into the topic space. User topics are positive ids;
// post topics are their negation, so the two can never collide in one hub.
func PostTopic(postID int64) int64 { return -postID }

// perPostTopic caps devices watching one post's comments. A viral post can have
// far more than eight people in its comments at once; the process-wide `total`
// remains the backstop.
const perPostTopic = 4096

const (
	// queue is per subscriber. A phone that cannot drain 16 profile events is
	// not going to be rescued by a 17th slot.
	queue = 16
	// perTopic caps devices streaming one account, so a hostile client cannot
	// hold thousands of connections against one user id.
	perTopic = 8
	// total caps the whole process, the backstop against connection floods.
	total = 50_000
)

// Sub is one stream: read [Sub.Events] until [Sub.Done] fires, then [Sub.Close].
//
// The event channel is deliberately never closed. Closing it would race every
// concurrent publisher, and a hub that can panic a request thread is not a hub.
// Eviction closes `done` instead.
type Sub struct {
	hub     *Hub
	topic   int64
	ch      chan Event
	done    chan struct{}
	dropped atomic.Int64
	closed  atomic.Bool
}

// Events is the receive side.
func (s *Sub) Events() <-chan Event { return s.ch }

// Done fires when the hub evicted this subscriber (device cap, shutdown).
func (s *Sub) Done() <-chan struct{} { return s.done }

// Dropped counts events shed because this subscriber was not keeping up. A
// non-zero count tells the client its view may be stale, so it re-reads.
func (s *Sub) Dropped() int64 { return s.dropped.Load() }

// Close unsubscribes. Safe to call twice.
func (s *Sub) Close() {
	if s == nil || s.hub == nil {
		return
	}
	s.hub.remove(s)
}

// Hub routes events to subscribers by topic (the user id).
type Hub struct {
	mu     sync.RWMutex
	topics map[int64][]*Sub
	count  atomic.Int64
}

// NewHub builds an empty hub.
func NewHub() *Hub { return &Hub{topics: make(map[int64][]*Sub)} }

// Subscribe returns a stream for one user, or nil when the process is already at
// its connection cap — the caller answers "try again later" rather than growing
// memory without bound.
func (h *Hub) Subscribe(topic int64) *Sub {
	if h.count.Load() >= total {
		return nil
	}
	sub := &Sub{
		hub:   h,
		topic: topic,
		ch:    make(chan Event, queue),
		done:  make(chan struct{}),
	}

	capacity := perTopic
	if topic < 0 {
		capacity = perPostTopic
	}
	var evicted *Sub
	h.mu.Lock()
	subs := h.topics[topic]
	if len(subs) >= capacity {
		// The oldest device loses the stream and reconnects with a fresh read.
		// Refusing the newest would strand the phone in the user's hand in favour
		// of one they closed the app on.
		evicted, subs = subs[0], subs[1:]
	}
	h.topics[topic] = append(subs, sub)
	h.mu.Unlock()

	h.count.Add(1)
	// Evicted after it left the routing table, so no publisher can still see it.
	h.finish(evicted)
	return sub
}

// Publish delivers to every subscriber of one topic. It never blocks: a full
// queue sheds its oldest event, and the subscriber is told it lost one.
func (h *Hub) Publish(topic int64, ev Event) {
	h.mu.RLock()
	subs := h.topics[topic]
	if len(subs) == 0 {
		h.mu.RUnlock()
		return
	}
	// Copy under the read lock so delivery happens outside it.
	targets := make([]*Sub, len(subs))
	copy(targets, subs)
	h.mu.RUnlock()

	for _, s := range targets {
		select {
		case s.ch <- ev:
		default:
			// Drop the oldest to keep the newest state; a stale profile is worse
			// than a missing intermediate edit.
			select {
			case <-s.ch:
			default:
			}
			select {
			case s.ch <- ev:
			default:
			}
			s.dropped.Add(1)
		}
	}
}

// Subscribers reports the live stream count for a topic (metrics, tests).
func (h *Hub) Subscribers(topic int64) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.topics[topic])
}

func (h *Hub) remove(s *Sub) {
	h.mu.Lock()
	subs := h.topics[s.topic]
	for i, cur := range subs {
		if cur != s {
			continue
		}
		subs = append(subs[:i], subs[i+1:]...)
		if len(subs) == 0 {
			delete(h.topics, s.topic)
		} else {
			h.topics[s.topic] = subs
		}
		break
	}
	h.mu.Unlock()
	h.finish(s)
}

func (h *Hub) finish(s *Sub) {
	if s == nil || s.closed.Swap(true) {
		return
	}
	close(s.done)
	h.count.Add(-1)
}
