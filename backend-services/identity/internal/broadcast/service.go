// Package broadcast is the control plane for live rooms: one host, any number
// of viewers, a few invited guests.
//
// Media is not here. The host publishes to the SFU; the first viewers
// subscribe to the SFU directly (sub-second, they can be pulled on stage);
// past that threshold viewers get the CDN ladder (LL-HLS) the SFU egress
// writes, so a room of a hundred thousand is a CDN problem, not ours. This
// package hands out the right door to each person and keeps the audience
// number moving on the host's screen.
package broadcast

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Event kinds on the user stream.
const (
	KindViewers = "live_viewers" // host: audience count moved
	KindGuest   = "live_guest"   // viewer: you may publish (token)
	KindEnded   = "live_ended"   // guests + host devices: room closed
)

// Config is operator policy.
type Config struct {
	// HLSBase is where the SFU egress publishes: <HLSBase>/<room>/index.m3u8.
	HLSBase string
	// SFUViewers is how many viewers join the SFU directly before the rest
	// are sent to HLS. Interactive seats are expensive; the CDN is not.
	SFUViewers int
	MaxGuests  int
	TokenTTL   time.Duration
}

// Deps wires the service.
type Deps struct {
	Store  *store.Store
	Hub    *live.Hub
	IDs    func() int64
	Rooms  call.RoomTokens // nil: live answers 503
	Config Config
}

// Service is the live use-case layer.
type Service struct {
	st    *store.Store
	hub   *live.Hub
	ids   func() int64
	rooms call.RoomTokens
	cfg   Config

	mu    sync.RWMutex
	open  map[int64]*room
	byHost map[int64]int64
}

type room struct {
	id      int64
	host    int64
	kind    string
	title   string
	name    string // SFU room
	started time.Time

	viewers   atomic.Int64
	peak      atomic.Int64
	sfuSeats  atomic.Int64
	lastPush  atomic.Int64 // unix ms of the last viewer-count event
	guestMu   sync.Mutex
	guests    map[int64]struct{}
	ended     atomic.Bool
}

// New builds the service.
func New(d Deps) *Service {
	if d.Config.SFUViewers <= 0 {
		d.Config.SFUViewers = 500
	}
	if d.Config.MaxGuests <= 0 {
		d.Config.MaxGuests = 4
	}
	if d.Config.TokenTTL <= 0 {
		d.Config.TokenTTL = 6 * time.Hour
	}
	d.Config.HLSBase = strings.TrimRight(d.Config.HLSBase, "/")
	return &Service{
		st: d.Store, hub: d.Hub, ids: d.IDs, rooms: d.Rooms, cfg: d.Config,
		open: make(map[int64]*room), byHost: make(map[int64]int64),
	}
}

// ─── views ───────────────────────────────────────────────────────────────────

// RoomView is a live room as clients list and join it.
type RoomView struct {
	ID        string `json:"id"`
	HostID    string `json:"host_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	StartedAt string `json:"started_at"`
	Viewers   int64  `json:"viewers"`
	Live      bool   `json:"live"`
}

// StartResult is the host's publish door.
type StartResult struct {
	Room RoomView      `json:"room"`
	SFU  call.RoomJoin `json:"sfu"`
	HLS  string        `json:"hls_url,omitempty"`
}

// JoinResult is one viewer's door: an SFU seat or the CDN manifest.
type JoinResult struct {
	Room RoomView       `json:"room"`
	Mode string         `json:"mode"` // sfu | hls
	SFU  *call.RoomJoin `json:"sfu,omitempty"`
	HLS  string         `json:"hls_url,omitempty"`
	// ReconnectGraceSeconds keeps viewers' "Reconnecting…" in step with the host.
	ReconnectGraceSeconds int `json:"reconnect_grace_seconds"`
}

// ─── host ────────────────────────────────────────────────────────────────────

// Start opens a room for host. One open room per host.
func (s *Service) Start(ctx context.Context, host int64, kind, title string) (StartResult, error) {
	if s.rooms == nil {
		return StartResult{}, errUnavailable()
	}
	if kind != "audio" && kind != "video" {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_kind", "Live kind must be audio or video.")
	}
	title = strings.TrimSpace(title)
	if len(title) > 120 {
		title = title[:120]
	}
	s.mu.Lock()
	if id, ok := s.byHost[host]; ok {
		s.mu.Unlock()
		return StartResult{}, httpx.E(http.StatusConflict, "already_live", "You are already live.").
			WithFields(map[string]any{"room_id": strconv.FormatInt(id, 10)})
	}
	r := &room{id: s.ids(), host: host, kind: kind, title: title, started: time.Now(), guests: map[int64]struct{}{}}
	r.name = "live-" + strconv.FormatInt(r.id, 10)
	s.open[r.id] = r
	s.byHost[host] = r.id
	s.mu.Unlock()

	if err := s.st.InsertLiveRoom(ctx, store.LiveRoom{ID: r.id, HostID: host, Kind: kind, Title: title, StartedAt: r.started}); err != nil {
		s.forget(r)
		return StartResult{}, mapErr(err)
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(host), Name: "host", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: host token", "err", err)
		s.forget(r)
		return StartResult{}, errUnavailable()
	}
	return StartResult{Room: s.view(r), SFU: call.RoomJoin{URL: url, Token: token, Room: r.name}, HLS: s.hls(r)}, nil
}

// End closes the host's room. Idempotent.
func (s *Service) End(ctx context.Context, host, roomID int64, reason string) error {
	r := s.get(roomID)
	if r == nil {
		return nil
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can end this live.")
	}
	s.close(ctx, r, firstNonEmpty(reason, "host_ended"))
	return nil
}

// Guest lets host pull a viewer on stage: they receive a publish token on
// their stream and join the SFU as a publisher.
func (s *Service) Guest(ctx context.Context, host, roomID, user int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can invite guests.")
	}
	blocked, err := s.st.Blocked(ctx, host, user)
	if err != nil {
		return mapErr(err)
	}
	if blocked {
		return httpx.E(http.StatusForbidden, "blocked", "You cannot invite this account.")
	}
	r.guestMu.Lock()
	if _, ok := r.guests[user]; !ok && len(r.guests) >= s.cfg.MaxGuests {
		r.guestMu.Unlock()
		return httpx.E(http.StatusConflict, "guests_full", "The stage is full.")
	}
	r.guests[user] = struct{}{}
	r.guestMu.Unlock()

	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(user), Name: "guest", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: guest token", "err", err)
		return errUnavailable()
	}
	s.hub.Publish(user, live.Event{Kind: KindGuest, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "sfu": call.RoomJoin{URL: url, Token: token, Room: r.name},
	}})
	return nil
}

// ─── viewer ──────────────────────────────────────────────────────────────────

// Join hands viewer a door. SFU while seats last, HLS after.
func (s *Service) Join(ctx context.Context, viewer, roomID int64, reconnectGrace time.Duration) (JoinResult, error) {
	r := s.get(roomID)
	if r == nil {
		return JoinResult{}, errGone()
	}
	if viewer != r.host {
		blocked, err := s.st.Blocked(ctx, r.host, viewer)
		if err != nil {
			return JoinResult{}, mapErr(err)
		}
		if blocked {
			return JoinResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot watch this live.")
		}
	}
	n := r.viewers.Add(1)
	for {
		p := r.peak.Load()
		if n <= p || r.peak.CompareAndSwap(p, n) {
			break
		}
	}
	s.pushViewers(r, false)

	res := JoinResult{Room: s.view(r), ReconnectGraceSeconds: int(reconnectGrace / time.Second)}
	if s.rooms != nil && r.sfuSeats.Load() < int64(s.cfg.SFUViewers) {
		token, url, err := s.rooms.Token(call.RoomGrant{
			Room: r.name, Identity: id64(viewer), Name: "viewer", Publish: false, Subscribe: true,
		}, s.cfg.TokenTTL)
		if err == nil {
			r.sfuSeats.Add(1)
			res.Mode = "sfu"
			res.SFU = &call.RoomJoin{URL: url, Token: token, Room: r.name}
			return res, nil
		}
		slog.Error("live: viewer token", "err", err)
	}
	if hls := s.hls(r); hls != "" {
		res.Mode = "hls"
		res.HLS = hls
		return res, nil
	}
	r.viewers.Add(-1)
	return JoinResult{}, errUnavailable()
}

// Leave decrements the audience. mode is what Join returned.
func (s *Service) Leave(roomID int64, mode string) {
	r := s.get(roomID)
	if r == nil {
		return
	}
	if r.viewers.Add(-1) < 0 {
		r.viewers.Store(0)
	}
	if mode == "sfu" && r.sfuSeats.Add(-1) < 0 {
		r.sfuSeats.Store(0)
	}
	s.pushViewers(r, false)
}

// Get is the resume read for a viewer whose player stalled.
func (s *Service) Get(roomID int64) (RoomView, error) {
	r := s.get(roomID)
	if r == nil {
		return RoomView{ID: id64(roomID), Live: false}, nil
	}
	return s.view(r), nil
}

// Open lists rooms live now, newest first, bounded.
func (s *Service) Open(limit int) []RoomView {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()
	// Newest first; a partial insertion sort is fine for the open-room count.
	for i := 1; i < len(rooms); i++ {
		for j := i; j > 0 && rooms[j].started.After(rooms[j-1].started); j-- {
			rooms[j], rooms[j-1] = rooms[j-1], rooms[j]
		}
	}
	if len(rooms) > limit {
		rooms = rooms[:limit]
	}
	out := make([]RoomView, 0, len(rooms))
	for _, r := range rooms {
		out = append(out, s.view(r))
	}
	return out
}

// Shutdown closes every room: the process is going away and viewers must be
// told rather than left staring at a frozen frame.
func (s *Service) Shutdown(ctx context.Context) {
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()
	for _, r := range rooms {
		s.close(ctx, r, "shutdown")
	}
}

// ─── internals ───────────────────────────────────────────────────────────────

func (s *Service) get(id int64) *room {
	s.mu.RLock()
	r := s.open[id]
	s.mu.RUnlock()
	return r
}

func (s *Service) forget(r *room) {
	s.mu.Lock()
	delete(s.open, r.id)
	if s.byHost[r.host] == r.id {
		delete(s.byHost, r.host)
	}
	s.mu.Unlock()
}

func (s *Service) close(ctx context.Context, r *room, reason string) {
	if r.ended.Swap(true) {
		return
	}
	s.forget(r)
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s.st.EndLiveRoom(wctx, r.id, time.Now(), int(r.peak.Load()), reason); err != nil {
		slog.Error("live: end write", "err", err)
	}
	cancel()
	frame := live.Event{Kind: KindEnded, Rev: time.Now().UnixMilli(), Data: map[string]string{
		"room_id": id64(r.id), "reason": reason,
	}}
	s.hub.Publish(r.host, frame)
	r.guestMu.Lock()
	for g := range r.guests {
		s.hub.Publish(g, frame)
	}
	r.guestMu.Unlock()
}

// pushViewers tells the host the count, at most every two seconds: a room
// gaining a thousand viewers a second must not send a thousand frames.
func (s *Service) pushViewers(r *room, force bool) {
	now := time.Now().UnixMilli()
	last := r.lastPush.Load()
	if !force && now-last < 2000 {
		return
	}
	if !r.lastPush.CompareAndSwap(last, now) {
		return
	}
	s.hub.Publish(r.host, live.Event{Kind: KindViewers, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "viewers": r.viewers.Load(),
	}})
}

func (s *Service) hls(r *room) string {
	if s.cfg.HLSBase == "" {
		return ""
	}
	return s.cfg.HLSBase + "/" + r.name + "/index.m3u8"
}

func (s *Service) view(r *room) RoomView {
	return RoomView{
		ID: id64(r.id), HostID: id64(r.host), Kind: r.kind, Title: r.title,
		StartedAt: r.started.UTC().Format(time.RFC3339Nano), Viewers: r.viewers.Load(), Live: !r.ended.Load(),
	}
}

func id64(v int64) string { return strconv.FormatInt(v, 10) }

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func errGone() error {
	return httpx.E(http.StatusGone, "live_ended", "This live has ended.")
}

func errUnavailable() error {
	return httpx.E(http.StatusServiceUnavailable, "live_unavailable", "Live is not available right now.")
}

func mapErr(err error) error {
	var apiErr *httpx.Error
	switch {
	case errors.As(err, &apiErr):
		return err
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return httpx.E(http.StatusServiceUnavailable, "timeout", "That took too long. Please try again.")
	default:
		return err
	}
}
