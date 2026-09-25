package broadcast

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/live"
	"xani.dev/pkg/httpx"
)

// PK (player-kill) battles link two live video rooms. Neither room closes:
// each host keeps broadcasting to their own audience, and additionally
// publishes into the opponent's SFU so that room's viewers see both sides
// on one connection. Scores are coins gifted to each host during the fight.
// At the timer the result hangs for pkResultHold, then both hosts may rematch.

const (
	KindPk       = "live_pk"        // room stream: snapshot (scores / phase)
	KindPkInvite = "live_pk_invite" // invitee's user stream
	KindPkStart  = "live_pk_start"  // each host: snapshot + cross-publish SFU seat

	pkResultHold = 30 * time.Second
	pkMinSec     = 60
	pkMaxSec     = 60 * 60
	pkInviteTTL  = 60 * time.Second
	pkScoreGap   = 200 * time.Millisecond // coalesce score frames
)

// pkBattle is one fight shared by two rooms.
type pkBattle struct {
	id       int64
	left     int64 // room id (inviter)
	right    int64 // room id (invitee)
	leftHost int64
	rightHost int64
	duration int
	started  time.Time
	endsAt   time.Time

	leftScore  atomic.Int64
	rightScore atomic.Int64

	mu           sync.Mutex
	phase        string // fighting | result | ended
	winner       int64  // 0 = draw
	resultUntil  time.Time
	rematchLeft  bool
	rematchRight bool
	nextDuration int // set when either host asks rematch with a duration

	scoreDue  atomic.Bool
	lastScore atomic.Int64
	timerOnce sync.Once
}

// pendingPk is an unanswered invite.
type pendingPk struct {
	id       int64
	fromRoom int64
	fromHost int64
	toHost   int64
	toRoom   int64
	duration int
	at       time.Time
}

// PkSide is one half of the battle as clients draw it.
type PkSide struct {
	RoomID string    `json:"room_id"`
	Host   HostBrief `json:"host"`
	Score  int64     `json:"score"`
	HLS    string    `json:"hls_url,omitempty"`
}

// PkView is the battle snapshot on RoomView and live_pk.
type PkView struct {
	ID            string `json:"id"`
	Phase         string `json:"phase"` // fighting | result | ended
	DurationSec   int    `json:"duration_sec"`
	EndsAtMs      int64  `json:"ends_at_ms"`
	ResultUntilMs int64  `json:"result_until_ms,omitempty"`
	Left          PkSide `json:"left"`
	Right         PkSide `json:"right"`
	WinnerID      string `json:"winner_id,omitempty"`
	RematchLeft   bool   `json:"rematch_left"`
	RematchRight  bool   `json:"rematch_right"`
}

// PkInviteView is what the invitee sees.
type PkInviteView struct {
	ID          string    `json:"id"`
	FromRoomID  string    `json:"from_room_id"`
	FromHost    HostBrief `json:"from_host"`
	DurationSec int       `json:"duration_sec"`
	AtMs        int64     `json:"at_ms"`
}

// PkHostHit is one live host a PK search can pick.
type PkHostHit struct {
	RoomID string    `json:"room_id"`
	Host   HostBrief `json:"host"`
	Title  string    `json:"title"`
	Kind   string    `json:"kind"`
	Viewers int64    `json:"viewers"`
}

// PkStart is the host-only kickoff: the public snapshot plus a publish seat
// in the opponent's SFU so their viewers see this host on the other half.
type PkStart struct {
	Pk  PkView        `json:"pk"`
	SFU call.RoomJoin `json:"sfu"`
}

var (
	pkMu       sync.Mutex
	pkByID     = map[int64]*pkBattle{}
	pkPending  = map[int64]*pendingPk{} // invite id
	pkByHost   = map[int64]int64{}      // host → invite id waiting on them
)

// ─── search ──────────────────────────────────────────────────────────────────

// SearchPkHosts lists open video rooms whose host matches q (username /
// full name). Bounded, in-memory — the live set is already warm.
func (s *Service) SearchPkHosts(host, roomID int64, q string, limit int) ([]PkHostHit, error) {
	r := s.get(roomID)
	if r == nil || r.host != host {
		return nil, httpx.E(http.StatusForbidden, "not_host", "Only the host can search for PK partners.")
	}
	if r.kind != "video" {
		return nil, httpx.E(http.StatusBadRequest, "video_only", "PK battles are for video lives.")
	}
	q = strings.ToLower(strings.TrimSpace(q))
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, o := range s.open {
		rooms = append(rooms, o)
	}
	s.mu.RUnlock()

	out := make([]PkHostHit, 0, limit)
	for _, o := range rooms {
		if o.id == roomID || o.host == host || o.kind != "video" || o.ended.Load() {
			continue
		}
		if o.pk.Load() != nil {
			continue // already fighting
		}
		h := o.hostBrief()
		if q != "" {
			un := strings.ToLower(h.Username)
			fn := strings.ToLower(h.FullName)
			if !strings.Contains(un, q) && !strings.Contains(fn, q) && !strings.HasPrefix(un, q) {
				continue
			}
		}
		out = append(out, PkHostHit{
			RoomID: id64(o.id), Host: h, Title: o.title, Kind: o.kind, Viewers: o.viewers.Load(),
		})
		if len(out) >= limit {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Viewers > out[j].Viewers })
	return out, nil
}

// ─── invite ──────────────────────────────────────────────────────────────────

// InvitePk asks another live video host to battle for durationSec seconds.
func (s *Service) InvitePk(ctx context.Context, host, roomID, toHost int64, durationSec int) (PkInviteView, error) {
	if durationSec < pkMinSec || durationSec > pkMaxSec {
		return PkInviteView{}, httpx.E(http.StatusBadRequest, "invalid_duration", "Pick a duration between 1 and 60 minutes.")
	}
	r := s.get(roomID)
	if r == nil {
		return PkInviteView{}, errGone()
	}
	if r.host != host {
		return PkInviteView{}, httpx.E(http.StatusForbidden, "not_host", "Only the host can start a PK.")
	}
	if r.kind != "video" {
		return PkInviteView{}, httpx.E(http.StatusBadRequest, "video_only", "PK battles are for video lives.")
	}
	if r.pk.Load() != nil {
		return PkInviteView{}, httpx.E(http.StatusConflict, "in_pk", "You are already in a PK battle.")
	}
	if toHost == 0 || toHost == host {
		return PkInviteView{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick another live host.")
	}
	them := s.roomByHost(toHost)
	if them == nil || them.kind != "video" || them.ended.Load() {
		return PkInviteView{}, httpx.E(http.StatusConflict, "not_live", "That host is not live on video right now.")
	}
	if them.pk.Load() != nil {
		return PkInviteView{}, httpx.E(http.StatusConflict, "busy", "That host is already in a PK battle.")
	}
	blocked, err := s.st.Blocked(ctx, host, toHost)
	if err != nil {
		return PkInviteView{}, mapErr(err)
	}
	if blocked {
		return PkInviteView{}, httpx.E(http.StatusForbidden, "blocked", "You cannot invite this account.")
	}
	if !s.chatTries.Allow(id64(host) + ":pk") {
		return PkInviteView{}, httpx.E(http.StatusTooManyRequests, "slow_down", "Please wait a moment.")
	}

	now := time.Now()
	inv := &pendingPk{
		id: s.ids(), fromRoom: r.id, fromHost: host, toHost: toHost, toRoom: them.id,
		duration: durationSec, at: now,
	}
	pkMu.Lock()
	if prev, ok := pkByHost[toHost]; ok {
		delete(pkPending, prev)
	}
	pkPending[inv.id] = inv
	pkByHost[toHost] = inv.id
	pkMu.Unlock()

	view := PkInviteView{
		ID: id64(inv.id), FromRoomID: id64(r.id), FromHost: r.hostBrief(),
		DurationSec: durationSec, AtMs: now.UnixMilli(),
	}
	s.hub.Publish(toHost, live.Event{Kind: KindPkInvite, Rev: now.UnixMilli(), Data: view})
	go s.expireInvite(inv.id, pkInviteTTL)
	return view, nil
}

func (s *Service) expireInvite(id int64, after time.Duration) {
	time.Sleep(after)
	pkMu.Lock()
	inv, ok := pkPending[id]
	if ok {
		delete(pkPending, id)
		if pkByHost[inv.toHost] == id {
			delete(pkByHost, inv.toHost)
		}
	}
	pkMu.Unlock()
}

// CancelPkInvite withdraws my outstanding invite to someone.
func (s *Service) CancelPkInvite(host, roomID, inviteID int64) {
	pkMu.Lock()
	inv, ok := pkPending[inviteID]
	if ok && inv.fromHost == host && inv.fromRoom == roomID {
		delete(pkPending, inviteID)
		if pkByHost[inv.toHost] == inviteID {
			delete(pkByHost, inv.toHost)
		}
	} else {
		ok = false
	}
	pkMu.Unlock()
	if ok {
		s.hub.Publish(inv.toHost, live.Event{Kind: KindPkInvite, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"id": id64(inviteID), "op": "remove",
		}})
	}
}

// DeclinePk refuses an invite.
func (s *Service) DeclinePk(user, inviteID int64) error {
	pkMu.Lock()
	inv, ok := pkPending[inviteID]
	if !ok || inv.toHost != user {
		pkMu.Unlock()
		return httpx.E(http.StatusNotFound, "invite_gone", "That invite is no longer available.")
	}
	delete(pkPending, inviteID)
	delete(pkByHost, user)
	from := inv.fromHost
	pkMu.Unlock()
	s.hub.Publish(from, live.Event{Kind: KindPkInvite, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"id": id64(inviteID), "op": "declined",
	}})
	return nil
}

// AcceptPk starts the battle. Both rooms stay open; each host gets a publish
// seat in the opponent's SFU so audiences see both sides without leaving.
func (s *Service) AcceptPk(ctx context.Context, user, inviteID int64) (PkStart, error) {
	pkMu.Lock()
	inv, ok := pkPending[inviteID]
	if !ok || inv.toHost != user {
		pkMu.Unlock()
		return PkStart{}, httpx.E(http.StatusNotFound, "invite_gone", "That invite is no longer available.")
	}
	delete(pkPending, inviteID)
	delete(pkByHost, user)
	pkMu.Unlock()

	left := s.get(inv.fromRoom)
	right := s.get(inv.toRoom)
	if left == nil || right == nil || left.ended.Load() || right.ended.Load() {
		return PkStart{}, httpx.E(http.StatusConflict, "not_live", "One of the rooms is no longer live.")
	}
	if left.host != inv.fromHost || right.host != inv.toHost {
		return PkStart{}, httpx.E(http.StatusConflict, "not_live", "One of the hosts changed.")
	}
	if left.pk.Load() != nil || right.pk.Load() != nil {
		return PkStart{}, httpx.E(http.StatusConflict, "busy", "A PK is already running.")
	}

	now := time.Now()
	b := &pkBattle{
		id: s.ids(), left: left.id, right: right.id,
		leftHost: left.host, rightHost: right.host,
		duration: inv.duration, started: now, endsAt: now.Add(time.Duration(inv.duration) * time.Second),
		phase: "fighting",
	}
	left.pk.Store(b)
	right.pk.Store(b)
	pkMu.Lock()
	pkByID[b.id] = b
	pkMu.Unlock()

	// Cross-publish seats: each host publishes into the other's SFU room.
	leftSFU, err := s.pkSeat(right, left.host)
	if err != nil {
		s.abortPk(b, "failed")
		return PkStart{}, err
	}
	rightSFU, err := s.pkSeat(left, right.host)
	if err != nil {
		s.abortPk(b, "failed")
		return PkStart{}, err
	}

	snap := s.pkView(b)
	s.pushPk(b, true)
	s.directory("upsert", s.view(left))
	s.directory("upsert", s.view(right))

	s.hub.Publish(left.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: leftSFU}})
	s.hub.Publish(right.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: rightSFU}})

	b.timerOnce.Do(func() { go s.pkTimer(b) })
	// Accepter's reply carries their cross-publish seat.
	return PkStart{Pk: snap, SFU: rightSFU}, nil
}

func (s *Service) pkSeat(target *room, user int64) (call.RoomJoin, error) {
	if s.rooms == nil {
		return call.RoomJoin{}, errUnavailable()
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: target.name, Identity: id64(user), Name: "pk", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: pk seat", "err", err)
		return call.RoomJoin{}, errUnavailable()
	}
	return call.RoomJoin{URL: url, Token: token, Room: target.name}, nil
}

// ─── during / end / rematch ──────────────────────────────────────────────────

// EndPk lets either host stop early. The result still shows for 30 s.
func (s *Service) EndPk(host, roomID int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	b := r.pk.Load()
	if b == nil {
		return nil
	}
	if host != b.leftHost && host != b.rightHost {
		return httpx.E(http.StatusForbidden, "not_host", "Only a PK host can end the battle.")
	}
	s.finishPk(b, false)
	return nil
}

// RematchPk: a host wants another round. When both agree during the result
// window, scores reset and a new timer starts (duration of the last fight,
// or the one the first voter asked for).
func (s *Service) RematchPk(host, roomID int64, durationSec int) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	b := r.pk.Load()
	if b == nil {
		return httpx.E(http.StatusConflict, "no_pk", "No PK battle to rematch.")
	}
	b.mu.Lock()
	if b.phase != "result" {
		b.mu.Unlock()
		return httpx.E(http.StatusConflict, "not_result", "Rematch is only during the result.")
	}
	if time.Now().After(b.resultUntil) {
		b.mu.Unlock()
		s.clearPk(b)
		return httpx.E(http.StatusConflict, "result_over", "The rematch window closed.")
	}
	if durationSec >= pkMinSec && durationSec <= pkMaxSec {
		b.nextDuration = durationSec
	}
	if host == b.leftHost {
		b.rematchLeft = true
	} else if host == b.rightHost {
		b.rematchRight = true
	} else {
		b.mu.Unlock()
		return httpx.E(http.StatusForbidden, "not_host", "Only a PK host can rematch.")
	}
	both := b.rematchLeft && b.rematchRight
	dur := b.duration
	if b.nextDuration > 0 {
		dur = b.nextDuration
	}
	b.mu.Unlock()
	if !both {
		s.pushPk(b, true)
		return nil
	}
	s.restartPk(b, dur)
	return nil
}

func (s *Service) restartPk(b *pkBattle, duration int) {
	left, right := s.get(b.left), s.get(b.right)
	if left == nil || right == nil || left.ended.Load() || right.ended.Load() {
		s.clearPk(b)
		return
	}
	now := time.Now()
	b.mu.Lock()
	b.phase = "fighting"
	b.winner = 0
	b.rematchLeft, b.rematchRight = false, false
	b.nextDuration = 0
	b.duration = duration
	b.started = now
	b.endsAt = now.Add(time.Duration(duration) * time.Second)
	b.resultUntil = time.Time{}
	b.mu.Unlock()
	b.leftScore.Store(0)
	b.rightScore.Store(0)
	b.timerOnce = sync.Once{}
	b.timerOnce.Do(func() { go s.pkTimer(b) })

	leftSFU, err1 := s.pkSeat(right, left.host)
	rightSFU, err2 := s.pkSeat(left, right.host)
	snap := s.pkView(b)
	s.pushPk(b, true)
	s.directory("upsert", s.view(left))
	s.directory("upsert", s.view(right))
	if err1 == nil {
		s.hub.Publish(left.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: leftSFU}})
	}
	if err2 == nil {
		s.hub.Publish(right.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: rightSFU}})
	}
}

func (s *Service) pkTimer(b *pkBattle) {
	wait := time.Until(b.endsAt)
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-s.stop:
			return
		}
	}
	s.finishPk(b, true)
}

// finishPk locks in the winner and holds the result for pkResultHold.
func (s *Service) finishPk(b *pkBattle, fromTimer bool) {
	b.mu.Lock()
	if b.phase != "fighting" {
		b.mu.Unlock()
		return
	}
	ls, rs := b.leftScore.Load(), b.rightScore.Load()
	var winner int64
	switch {
	case ls > rs:
		winner = b.leftHost
	case rs > ls:
		winner = b.rightHost
	default:
		winner = 0
	}
	b.phase = "result"
	b.winner = winner
	b.resultUntil = time.Now().Add(pkResultHold)
	until := b.resultUntil
	b.mu.Unlock()
	_ = fromTimer
	s.pushPk(b, true)
	go func() {
		time.Sleep(time.Until(until))
		b.mu.Lock()
		still := b.phase == "result" && time.Now().After(b.resultUntil.Add(-time.Second))
		// If rematch already started, phase is fighting — leave it.
		if still && !(b.rematchLeft && b.rematchRight) {
			b.phase = "ended"
		}
		ended := b.phase == "ended"
		b.mu.Unlock()
		if ended {
			s.clearPk(b)
		}
	}()
}

func (s *Service) abortPk(b *pkBattle, _ string) {
	s.clearPk(b)
}

func (s *Service) clearPk(b *pkBattle) {
	if left := s.get(b.left); left != nil {
		left.pk.CompareAndSwap(b, nil)
		s.directory("upsert", s.view(left))
		s.hub.PublishRoom(left.id, live.Event{Kind: KindPk, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"id": id64(b.id), "phase": "ended", "room_id": id64(left.id),
		}})
	}
	if right := s.get(b.right); right != nil {
		right.pk.CompareAndSwap(b, nil)
		s.directory("upsert", s.view(right))
		s.hub.PublishRoom(right.id, live.Event{Kind: KindPk, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"id": id64(b.id), "phase": "ended", "room_id": id64(right.id),
		}})
	}
	pkMu.Lock()
	delete(pkByID, b.id)
	pkMu.Unlock()
}

// closePk ends any fight this room is in when the live ends.
func (s *Service) closePk(r *room) {
	b := r.pk.Load()
	if b == nil {
		return
	}
	s.clearPk(b)
}

// pkCoins credits a gift to the receiver's PK score when they are a side host.
func (s *Service) pkCoins(r *room, receiver, coins int64) {
	b := r.pk.Load()
	if b == nil || coins <= 0 {
		return
	}
	b.mu.Lock()
	fighting := b.phase == "fighting"
	b.mu.Unlock()
	if !fighting {
		return
	}
	switch receiver {
	case b.leftHost:
		b.leftScore.Add(coins)
	case b.rightHost:
		b.rightScore.Add(coins)
	default:
		return
	}
	s.pushPk(b, false)
}

func (s *Service) pushPk(b *pkBattle, force bool) {
	if !force {
		if !b.scoreDue.CompareAndSwap(false, true) {
			return
		}
		go func() {
			wait := pkScoreGap.Milliseconds() - (time.Now().UnixMilli() - b.lastScore.Load())
			if wait > 0 {
				time.Sleep(time.Duration(wait) * time.Millisecond)
			}
			b.scoreDue.Store(false)
			b.lastScore.Store(time.Now().UnixMilli())
			s.emitPk(b)
		}()
		return
	}
	b.lastScore.Store(time.Now().UnixMilli())
	s.emitPk(b)
}

func (s *Service) emitPk(b *pkBattle) {
	v := s.pkView(b)
	ev := live.Event{Kind: KindPk, Rev: time.Now().UnixMilli(), Data: v}
	if left := s.get(b.left); left != nil {
		s.hub.PublishRoom(left.id, ev)
	}
	if right := s.get(b.right); right != nil {
		s.hub.PublishRoom(right.id, ev)
	}
}

func (s *Service) pkView(b *pkBattle) PkView {
	left, right := s.get(b.left), s.get(b.right)
	b.mu.Lock()
	phase, winner, until := b.phase, b.winner, b.resultUntil
	rl, rr := b.rematchLeft, b.rematchRight
	dur := b.duration
	ends := b.endsAt
	b.mu.Unlock()

	side := func(r *room, score int64) PkSide {
		if r == nil {
			return PkSide{Score: score}
		}
		return PkSide{
			RoomID: id64(r.id), Host: r.hostBrief(), Score: score, HLS: s.hls(r),
		}
	}
	v := PkView{
		ID: id64(b.id), Phase: phase, DurationSec: dur, EndsAtMs: ends.UnixMilli(),
		Left: side(left, b.leftScore.Load()),
		Right: side(right, b.rightScore.Load()),
		RematchLeft: rl, RematchRight: rr,
	}
	if !until.IsZero() {
		v.ResultUntilMs = until.UnixMilli()
	}
	if winner != 0 {
		v.WinnerID = id64(winner)
	}
	return v
}

// pkOf builds the RoomView.Pk field for a room (nil when idle).
func (s *Service) pkOf(r *room) *PkView {
	b := r.pk.Load()
	if b == nil {
		return nil
	}
	v := s.pkView(b)
	return &v
}
