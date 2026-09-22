package chat

import (
	"context"
	"sync"
	"time"

	"xani.dev/identity/internal/live"
)

// presence derives "online" from open streams.
//
// The stream rotates every ten minutes and phones drop and reconnect on every
// tunnel; a person must not flicker offline/online each time. So the last
// device leaving starts a short grace timer, and only if nothing reconnects
// before it fires does the person go offline, with last_seen written once.
//
// Fan-out is bounded to the people they chat with most recently: presence is
// a courtesy for the thread header, not a broadcast.
type presence struct {
	svc    *Service
	mu     sync.Mutex
	conns  map[int64]int
	timers map[int64]*time.Timer
}

const (
	// Long enough to cover a stream rotation and a Wi-Fi/LTE handover, short
	// enough that "online" is not a lie the other side stares at. Coming
	// online is never delayed — only leaving is. Kept under a few seconds so
	// a closed app reads as offline without a long stare at a green dot.
	offlineGrace  = 3 * time.Second
	presenceFan   = 64
	presenceWrite = 10 * time.Second
)

func newPresence(s *Service) *presence {
	return &presence{svc: s, conns: make(map[int64]int), timers: make(map[int64]*time.Timer)}
}

// online reports whether any device of userID holds a stream.
func (p *presence) online(userID int64) bool {
	if userID == 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.conns[userID] > 0
}

func (p *presence) connected(userID int64) {
	p.mu.Lock()
	p.conns[userID]++
	first := p.conns[userID] == 1
	if t, ok := p.timers[userID]; ok {
		t.Stop()
		delete(p.timers, userID)
		// Reconnected inside the grace window: nobody was told they left.
		first = false
	}
	p.mu.Unlock()
	if first {
		go p.announce(userID, true)
	}
}

func (p *presence) disconnected(userID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := p.conns[userID] - 1
	if n <= 0 {
		delete(p.conns, userID)
		if t, ok := p.timers[userID]; ok {
			t.Stop()
		}
		p.timers[userID] = time.AfterFunc(offlineGrace, func() { p.offline(userID) })
		return
	}
	p.conns[userID] = n
}

func (p *presence) offline(userID int64) {
	p.mu.Lock()
	delete(p.timers, userID)
	if p.conns[userID] > 0 {
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	p.announce(userID, false)
}

// announce writes last_seen (offline only) and tells recent peers.
func (p *presence) announce(userID int64, online bool) {
	ctx, cancel := context.WithTimeout(context.Background(), presenceWrite)
	defer cancel()
	ev := PresenceEvent{UserID: id64(userID), Online: online}
	if !online {
		now := time.Now()
		_ = p.svc.st.TouchLastSeen(ctx, userID)
		ev.LastSeenAt = stamp(now)
	}
	peers, err := p.svc.st.RecentPeers(ctx, userID, presenceFan)
	if err != nil {
		return
	}
	e := live.Event{Kind: KindPresence, Rev: time.Now().UnixMilli(), Data: ev}
	for _, id := range peers {
		// Only people with a stream open can see it anyway; Publish is a no-op
		// for a topic with no subscribers, so this costs nothing for the rest.
		p.svc.hub.Publish(id, e)
	}
}
