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
	// KindNotice is a system row for the inbox notifications tab.
	KindNotice = "notice"
	// KindSessionEnd: credentials revoked (account/device ban). Client must sign out.
	KindSessionEnd = "session_end"
	// KindAccess: this account's permissions changed (capture granted/revoked,
	// mic disabled). Client re-reads /v1/auth/me so gates update immediately.
	KindAccess = "access"
	// KindProfileViews is "somebody opened your profile": the new visit count on
	// the owner's topic, so the header moves while they are looking at it.
	KindProfileViews = "profile_views"
	// KindWear: what this account is wearing right now (frame / badge / entrance).
	// Sent when the dashboard grants, expires or revokes a bag item, and when
	// the owner activates or parks one — so a removed frame leaves every device
	// at once instead of sticking until the next cold start.
	KindWear = "wear"
	// KindVersion: a released app version was turned on or off. Broadcast to
	// every connected device; each re-checks its own build against /v1/app/version
	// so an old build is blocked (or released) without a restart.
	KindVersion = "version"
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
	// roomQueue is per room subscriber. A gift burst (a lucky combo is many
	// frames a second) must reach every viewer; the client drains fast, this
	// is the slack for a slow socket write.
	roomQueue = 64
	// perTopic caps devices streaming one account, so a hostile client cannot
	// hold thousands of connections against one user id.
	perTopic = 8
	// perRoom caps devices streaming one live room. A stadium room is a CDN
	// problem for video; for gifts it is this many channel sends per publish.
	perRoom = 200_000
	// total caps the whole process, the backstop against connection floods.
	total = 50_000
	// roomTotal caps room streams process-wide, separately from user streams,
	// so a packed room cannot starve every profile stream of its slot.
	roomTotal = 400_000
)

// Sub is one stream: read [Sub.Events] until [Sub.Done] fires, then [Sub.Close].
//
// The event channel is deliberately never closed. Closing it would race every
// concurrent publisher, and a hub that can panic a request thread is not a hub.
// Eviction closes `done` instead.
type Sub struct {
	hub     *Hub
	topic   int64
	room    bool // lives in the room map, not the user/post map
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

// Hub routes events to subscribers by topic (the user id), and to live rooms
// by room id in a separate space so the two can never collide.
type Hub struct {
	mu     sync.RWMutex
	topics map[int64][]*Sub
	count  atomic.Int64

	rmu       sync.RWMutex
	rooms     map[int64][]*Sub
	roomCount atomic.Int64
}

// NewHub builds an empty hub.
func NewHub() *Hub { return &Hub{topics: make(map[int64][]*Sub), rooms: make(map[int64][]*Sub)} }

// SubscribeRoom returns a stream for one live room, or nil at the cap. Room
// frames (gifts) are one publish per event however many people are inside.
func (h *Hub) SubscribeRoom(roomID int64) *Sub {
	if h.roomCount.Load() >= roomTotal {
		return nil
	}
	sub := &Sub{
		hub:   h,
		topic: roomID,
		room:  true,
		ch:    make(chan Event, roomQueue),
		done:  make(chan struct{}),
	}
	h.rmu.Lock()
	subs := h.rooms[roomID]
	if len(subs) >= perRoom {
		h.rmu.Unlock()
		return nil
	}
	h.rooms[roomID] = append(subs, sub)
	h.rmu.Unlock()
	h.roomCount.Add(1)
	return sub
}

// PublishRoom delivers to every stream of one room. Never blocks; a full
// queue sheds its oldest frame. Delivery runs under the read lock — every
// send is a non-blocking select, so holding it costs nothing and saves a
// copy of a hundred-thousand-pointer slice per gift.
func (h *Hub) PublishRoom(roomID int64, ev Event) {
	h.rmu.RLock()
	subs := h.rooms[roomID]
	for _, s := range subs {
		select {
		case s.ch <- ev:
		default:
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
	h.rmu.RUnlock()
}

// RoomSubscribers reports open streams for a room (metrics, tests).
func (h *Hub) RoomSubscribers(roomID int64) int {
	h.rmu.RLock()
	defer h.rmu.RUnlock()
	return len(h.rooms[roomID])
}

// CloseRoom evicts every stream of a room (the room ended).
func (h *Hub) CloseRoom(roomID int64) {
	h.rmu.Lock()
	subs := h.rooms[roomID]
	delete(h.rooms, roomID)
	h.rmu.Unlock()
	for _, s := range subs {
		h.finishRoom(s)
	}
}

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

// PublishAllUsers delivers one event to every connected user stream. Post
// topics are negative and skipped; room streams live in a separate map and are
// untouched. It is the honest fan-out for a change whose target set is "every
// account at once" — a role's feature permissions moving — where naming the
// affected users would mean the default role, i.e. everyone.
//
// Only sessions currently holding a stream get the nudge; the rest pick the
// change up on their next /v1/auth/me (app foreground or restart). Delivery is
// the same non-blocking shed-oldest as [Publish], so a stalled device cannot
// hold up an admin's toggle, and the whole fan-out is bounded by `total`.
func (h *Hub) PublishAllUsers(ev Event) {
	h.mu.RLock()
	targets := make([]*Sub, 0, int(h.count.Load()))
	for topic, subs := range h.topics {
		if topic <= 0 {
			continue
		}
		targets = append(targets, subs...)
	}
	h.mu.RUnlock()

	for _, s := range targets {
		select {
		case s.ch <- ev:
		default:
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
	if s.room {
		h.removeRoom(s)
		return
	}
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

func (h *Hub) removeRoom(s *Sub) {
	h.rmu.Lock()
	subs := h.rooms[s.topic]
	for i, cur := range subs {
		if cur != s {
			continue
		}
		// Order inside a room does not matter: swap-remove keeps leave O(1)
		// on the slice once the pointer is found.
		subs[i] = subs[len(subs)-1]
		subs = subs[:len(subs)-1]
		if len(subs) == 0 {
			delete(h.rooms, s.topic)
		} else {
			h.rooms[s.topic] = subs
		}
		break
	}
	h.rmu.Unlock()
	h.finishRoom(s)
}

func (h *Hub) finishRoom(s *Sub) {
	if s == nil || s.closed.Swap(true) {
		return
	}
	close(s.done)
	h.roomCount.Add(-1)
}
