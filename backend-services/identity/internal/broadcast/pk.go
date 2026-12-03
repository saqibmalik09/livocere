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
// each host keeps broadcasting to their own audience, and every phone in a
// room takes a subscribe-only seat in the opponent's SFU (PkWatchSeat) to
// draw the other half. The publish seat in PkStart is kept for clients that
// can share one capture across two rooms (web); Android does not use it.
// Scores are coins gifted to each host during the fight.
// At the timer the result hangs for pkResultHold, then both hosts may rematch.
//
// Concurrency model: a battle is shared by two rooms through an atomic
// pointer on each room. Scores are atomics (a gift never takes the battle
// lock); the phase machine (fighting → result → ended) is behind b.mu and
// stamped with a round number, so a stale timer from a finished round can
// never end the next one.

const (
	KindPk       = "live_pk"        // room stream: snapshot (scores / phase)
	KindPkInvite = "live_pk_invite" // both hosts' user streams: invite lifecycle
	KindPkStart  = "live_pk_start"  // each host: snapshot + cross-publish SFU seat

	pkResultHold = 30 * time.Second
	pkMinSec     = 60
	pkMaxSec     = 60 * 60
	pkInviteTTL  = 60 * time.Second
	pkScoreGap   = 200 * time.Millisecond // coalesce score frames
	pkSearchCap  = 200                    // matches considered before ranking
)

const (
	pkFighting = "fighting"
	pkResult   = "result"
	pkEnded    = "ended"
)

// Why a battle ended, carried on the ended frame. Empty means the fight ran
// its course; pkLeft means one host closed their own live and the other is
// still broadcasting.
const pkLeft = "host_left"

// pkBattle is one fight shared by two rooms.
type pkBattle struct {
	id        int64
	left      int64 // room id (inviter)
	right     int64 // room id (invitee)
	leftHost  int64
	rightHost int64

	// random = true for a server-paired PK (PairRandomPk); false for a host
	// → host invite. Only random rounds feed the PK winning ranking.
	random bool

	// Received counters are the PK scoreboard: coins landing on each side.
	// *Diamonds are what the host keeps after the gift split; the pk-rank
	// engine uses them as the "net receive" signal. *SentCoins is the total
	// coin value sent from each side's own audience (both inside and PK
	// across), used as an optional secondary eligibility gate.
	leftScore              atomic.Int64 // = leftReceivedCoins (kept for API compat)
	rightScore             atomic.Int64 // = rightReceivedCoins
	leftReceivedDiamonds   atomic.Int64
	rightReceivedDiamonds  atomic.Int64
	leftSentCoins          atomic.Int64
	rightSentCoins         atomic.Int64

	mu           sync.Mutex
	round        int64 // bumps on every (re)start; timers carry the round they belong to
	phase        string
	duration     int
	started      time.Time
	endsAt       time.Time
	winner       int64 // 0 = draw
	resultUntil  time.Time
	rematchLeft  bool
	rematchRight bool
	nextDuration int // set when either host asks rematch with a duration

	scoreDue  atomic.Bool
	lastScore atomic.Int64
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
	// random: the invite came from PairRandomPk. On accept the resulting
	// pkBattle inherits this flag so the pk-rank engine knows to score it.
	random bool
	// pair: present for a random invite so PairRandomPk's caller is told
	// whether a candidate accepted or the pool drained.
	pair chan pkPairResult
}

// pkPairResult is handed back to the random caller when a candidate replies.
type pkPairResult struct {
	accepted bool
	start    PkStart
	err      error
}

// pkState is the service-wide PK registry: open battles and pending invites.
type pkState struct {
	mu      sync.Mutex
	byID    map[int64]*pkBattle
	pending map[int64]*pendingPk // invite id
	byHost  map[int64]int64      // invitee host → invite id waiting on them
}

func newPkState() *pkState {
	return &pkState{
		byID:    make(map[int64]*pkBattle),
		pending: make(map[int64]*pendingPk),
		byHost:  make(map[int64]int64),
	}
}

// take removes an invite when it is still pending and the predicate agrees.
func (p *pkState) take(id int64, ok func(*pendingPk) bool) (*pendingPk, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	inv, found := p.pending[id]
	if !found || (ok != nil && !ok(inv)) {
		return nil, false
	}
	delete(p.pending, id)
	if p.byHost[inv.toHost] == id {
		delete(p.byHost, inv.toHost)
	}
	return inv, true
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
	Round         int64  `json:"round"`
	DurationSec   int    `json:"duration_sec"`
	StartedAtMs   int64  `json:"started_at_ms"`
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
	ExpiresAtMs int64     `json:"expires_at_ms"`
}

// PkHostHit is one live host a PK search can pick.
type PkHostHit struct {
	RoomID  string    `json:"room_id"`
	Host    HostBrief `json:"host"`
	Title   string    `json:"title"`
	Kind    string    `json:"kind"`
	Viewers int64     `json:"viewers"`
}

// PkStart is the host-only kickoff: the public snapshot plus a publish seat
// in the opponent's SFU so their viewers see this host on the other half.
type PkStart struct {
	Pk  PkView        `json:"pk"`
	SFU call.RoomJoin `json:"sfu"`
}

// ─── search ──────────────────────────────────────────────────────────────────

// SearchPkHosts lists open video rooms whose host matches q (username /
// full name), busiest first. In-memory over the warm live set; the scan is
// capped so a huge live set never turns one keystroke into a long walk.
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
		if o.id == roomID || o.host == host || o.kind != "video" || o.ended.Load() || o.hidden.Load() {
			continue
		}
		if o.audience != AudiencePublic || o.pk.Load() != nil {
			continue // private / friends rooms and hosts already fighting stay out
		}
		h := o.hostBrief()
		if q != "" &&
			!strings.Contains(strings.ToLower(h.Username), q) &&
			!strings.Contains(strings.ToLower(h.FullName), q) {
			continue
		}
		out = append(out, PkHostHit{
			RoomID: id64(o.id), Host: h, Title: o.title, Kind: o.kind, Viewers: o.viewers.Load(),
		})
		if len(out) >= pkSearchCap {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Viewers > out[j].Viewers })
	if len(out) > limit {
		out = out[:limit]
	}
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
	// One open invite per invitee: a newer one replaces the older, and the
	// older inviter learns theirs lapsed.
	var replaced *pendingPk
	s.pk.mu.Lock()
	if prevID, ok := s.pk.byHost[toHost]; ok {
		replaced = s.pk.pending[prevID]
		delete(s.pk.pending, prevID)
	}
	s.pk.pending[inv.id] = inv
	s.pk.byHost[toHost] = inv.id
	s.pk.mu.Unlock()
	if replaced != nil && replaced.fromHost != host {
		s.pkInviteOp(replaced.fromHost, replaced.id, "expired")
	}

	view := PkInviteView{
		ID: id64(inv.id), FromRoomID: id64(r.id), FromHost: r.hostBrief(),
		DurationSec: durationSec, AtMs: now.UnixMilli(), ExpiresAtMs: now.Add(pkInviteTTL).UnixMilli(),
	}
	s.hub.Publish(toHost, live.Event{Kind: KindPkInvite, Rev: now.UnixMilli(), Data: view})
	time.AfterFunc(pkInviteTTL, func() { s.expireInvite(inv.id) })
	return view, nil
}

// expireInvite drops an unanswered invite and tells both sides.
func (s *Service) expireInvite(id int64) {
	inv, ok := s.pk.take(id, nil)
	if !ok {
		return
	}
	s.pkInviteOp(inv.toHost, id, "remove")
	s.pkInviteOp(inv.fromHost, id, "expired")
}

// pkInviteOp is one lifecycle frame on a host's user stream
// (remove | declined | expired).
func (s *Service) pkInviteOp(user, inviteID int64, op string) {
	s.hub.Publish(user, live.Event{Kind: KindPkInvite, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"id": id64(inviteID), "op": op,
	}})
}

// CancelPkInvite withdraws my outstanding invite to someone.
func (s *Service) CancelPkInvite(host, roomID, inviteID int64) {
	inv, ok := s.pk.take(inviteID, func(p *pendingPk) bool {
		return p.fromHost == host && p.fromRoom == roomID
	})
	if ok {
		s.pkInviteOp(inv.toHost, inviteID, "remove")
	}
}

// ─── random pairing ──────────────────────────────────────────────────────────

// PkRandomDeps are the knobs PairRandomPk reads from the pk-rank service.
// Passed in so broadcast stays free of a pkrank import (circular dep).
type PkRandomDeps struct {
	DurationSec      int           // exact duration (300 by default)
	PoolSize         int           // candidates to consider per call
	CandidateTTLSec  int           // seconds to wait on each candidate before moving on
	PairTimeout      time.Duration // overall deadline for the caller
}

// PairRandomPk opens a fresh Random PK for the caller. It samples eligible
// public video hosts (SearchPkHosts, minus busies), fans invites one-by-one,
// and returns the first accepter's PkStart. Decline/timeout moves to the
// next candidate; pool drain or deadline returns 409 no_match.
//
// This is a server-paired, 5-minute fight. The resulting pkBattle is marked
// random = true so the pk-rank engine scores it. Friend PK (InvitePk) is
// untouched.
func (s *Service) PairRandomPk(ctx context.Context, host, roomID int64, deps PkRandomDeps) (PkStart, error) {
	if deps.DurationSec <= 0 {
		deps.DurationSec = 300
	}
	if deps.PoolSize <= 0 {
		deps.PoolSize = 20
	}
	if deps.CandidateTTLSec <= 0 {
		deps.CandidateTTLSec = 3
	}
	if deps.PairTimeout <= 0 {
		deps.PairTimeout = 60 * time.Second
	}

	r := s.get(roomID)
	if r == nil {
		return PkStart{}, errGone()
	}
	if r.host != host {
		return PkStart{}, httpx.E(http.StatusForbidden, "not_host", "Only the host can start a PK.")
	}
	if r.kind != "video" {
		return PkStart{}, httpx.E(http.StatusBadRequest, "video_only", "PK battles are for video lives.")
	}
	if r.pk.Load() != nil {
		return PkStart{}, httpx.E(http.StatusConflict, "in_pk", "You are already in a PK battle.")
	}
	if !s.chatTries.Allow(id64(host) + ":pkr") {
		return PkStart{}, httpx.E(http.StatusTooManyRequests, "slow_down", "Please wait a moment.")
	}

	hits, err := s.SearchPkHosts(host, roomID, "", deps.PoolSize)
	if err != nil {
		return PkStart{}, err
	}
	if len(hits) == 0 {
		return PkStart{}, httpx.E(http.StatusConflict, "no_match", "No opponents available right now. Try again in a moment.")
	}
	// Shuffle: viewers-first ordering from SearchPkHosts is good for a pool
	// but we want fairness across the pool over many calls.
	for i := len(hits) - 1; i > 0; i-- {
		j := int(time.Now().UnixNano() % int64(i+1))
		hits[i], hits[j] = hits[j], hits[i]
	}

	deadline, cancel := context.WithTimeout(ctx, deps.PairTimeout)
	defer cancel()

	for _, hit := range hits {
		toHost := hit.Host.id64OrZero()
		if toHost == 0 || toHost == host {
			continue
		}
		them := s.roomByHost(toHost)
		if them == nil || them.kind != "video" || them.ended.Load() {
			continue
		}
		if them.pk.Load() != nil {
			continue
		}
		blocked, err := s.st.Blocked(deadline, host, toHost)
		if err != nil || blocked {
			continue
		}

		now := time.Now()
		pair := make(chan pkPairResult, 1)
		inv := &pendingPk{
			id: s.ids(), fromRoom: r.id, fromHost: host,
			toHost: toHost, toRoom: them.id,
			duration: deps.DurationSec, at: now,
			random: true, pair: pair,
		}
		var replaced *pendingPk
		s.pk.mu.Lock()
		if prevID, ok := s.pk.byHost[toHost]; ok {
			replaced = s.pk.pending[prevID]
			delete(s.pk.pending, prevID)
		}
		s.pk.pending[inv.id] = inv
		s.pk.byHost[toHost] = inv.id
		s.pk.mu.Unlock()
		if replaced != nil && replaced.fromHost != host {
			s.pkInviteOp(replaced.fromHost, replaced.id, "expired")
		}

		view := PkInviteView{
			ID: id64(inv.id), FromRoomID: id64(r.id), FromHost: r.hostBrief(),
			DurationSec: deps.DurationSec, AtMs: now.UnixMilli(),
			ExpiresAtMs: now.Add(time.Duration(deps.CandidateTTLSec) * time.Second).UnixMilli(),
		}
		s.hub.Publish(toHost, live.Event{Kind: KindPkInvite, Rev: now.UnixMilli(), Data: view})

		candCtx, candCancel := context.WithTimeout(deadline, time.Duration(deps.CandidateTTLSec)*time.Second)
		select {
		case res := <-pair:
			candCancel()
			if res.accepted {
				return res.start, nil
			}
		case <-candCtx.Done():
			candCancel()
			// Candidate did not reply in time: withdraw the invite and move on.
			s.expireInvite(inv.id)
		case <-deadline.Done():
			candCancel()
			s.expireInvite(inv.id)
			return PkStart{}, httpx.E(http.StatusConflict, "no_match", "No opponent accepted in time. Try again.")
		}
		// Loop to the next candidate.
	}
	return PkStart{}, httpx.E(http.StatusConflict, "no_match", "No opponents accepted. Try again.")
}

// CancelRandomPk cancels an in-flight PairRandomPk request this host owns
// (best-effort: closes the oldest pending random invite the host owns, which
// also wakes the waiting pair channel via expireInvite).
func (s *Service) CancelRandomPk(host int64) {
	s.pk.mu.Lock()
	var ids []int64
	for id, p := range s.pk.pending {
		if p.fromHost == host && p.random {
			ids = append(ids, id)
		}
	}
	s.pk.mu.Unlock()
	for _, id := range ids {
		s.expireInvite(id)
	}
}

// id64OrZero parses HostBrief.ID (always the decimal string of the user id)
// without allocating. Zero on parse failure.
func (h HostBrief) id64OrZero() int64 {
	if h.ID == "" {
		return 0
	}
	var n int64
	for i := 0; i < len(h.ID); i++ {
		c := h.ID[i]
		if c < '0' || c > '9' {
			return 0
		}
		n = n*10 + int64(c-'0')
	}
	return n
}

// DeclinePk refuses an invite.
func (s *Service) DeclinePk(user, inviteID int64) error {
	inv, ok := s.pk.take(inviteID, func(p *pendingPk) bool { return p.toHost == user })
	if !ok {
		return httpx.E(http.StatusNotFound, "invite_gone", "That invite is no longer available.")
	}
	s.pkInviteOp(inv.fromHost, inviteID, "declined")
	return nil
}

// AcceptPk starts the battle. Both rooms stay open; each host gets a publish
// seat in the opponent's SFU so audiences see both sides without leaving.
func (s *Service) AcceptPk(ctx context.Context, user, inviteID int64) (PkStart, error) {
	inv, ok := s.pk.take(inviteID, func(p *pendingPk) bool { return p.toHost == user })
	if !ok {
		return PkStart{}, httpx.E(http.StatusNotFound, "invite_gone", "That invite is no longer available.")
	}

	left := s.get(inv.fromRoom)
	right := s.get(inv.toRoom)
	if left == nil || right == nil || left.ended.Load() || right.ended.Load() {
		return PkStart{}, httpx.E(http.StatusConflict, "not_live", "One of the rooms is no longer live.")
	}
	if left.host != inv.fromHost || right.host != inv.toHost {
		return PkStart{}, httpx.E(http.StatusConflict, "not_live", "One of the hosts changed.")
	}

	now := time.Now()
	b := &pkBattle{
		id: s.ids(), left: left.id, right: right.id,
		leftHost: left.host, rightHost: right.host,
		random:   inv.random,
		round:    1,
		phase:    pkFighting,
		duration: inv.duration,
		started:  now,
		endsAt:   now.Add(time.Duration(inv.duration) * time.Second),
	}
	// Attach atomically: two accepts racing for the same room cannot both win.
	if !left.pk.CompareAndSwap(nil, b) {
		return PkStart{}, httpx.E(http.StatusConflict, "busy", "That host is already in a PK battle.")
	}
	if !right.pk.CompareAndSwap(nil, b) {
		left.pk.CompareAndSwap(b, nil)
		return PkStart{}, httpx.E(http.StatusConflict, "busy", "You are already in a PK battle.")
	}
	s.pk.mu.Lock()
	s.pk.byID[b.id] = b
	s.pk.mu.Unlock()

	// Cross-publish seats: each host publishes into the other's SFU room.
	leftSFU, err := s.pkSeat(right, left.host)
	if err != nil {
		s.clearPk(b, "")
		return PkStart{}, err
	}
	rightSFU, err := s.pkSeat(left, right.host)
	if err != nil {
		s.clearPk(b, "")
		return PkStart{}, err
	}

	snap := s.kickoffPk(b, left, right, leftSFU, rightSFU, now)
	accepterStart := PkStart{Pk: snap, SFU: rightSFU}
	// Random pairing: the caller is waiting for a result. Hand them the
	// inviter's PkStart (left side, which is the caller) so they can wire
	// their own cross-publish seat.
	if inv.pair != nil {
		select {
		case inv.pair <- pkPairResult{accepted: true, start: PkStart{Pk: snap, SFU: leftSFU}}:
		default: // caller gave up (timeout / cancel): nothing to do
		}
	}
	// Accepter's reply carries their cross-publish seat.
	return accepterStart, nil
}

// kickoffPk publishes the opening frame of a round to both rooms, the
// directory, and each host's private start frame; then arms the round timer.
func (s *Service) kickoffPk(b *pkBattle, left, right *room, leftSFU, rightSFU call.RoomJoin, now time.Time) PkView {
	snap := s.pkView(b)
	s.pushPk(b, true)
	s.directory("upsert", s.view(left))
	s.directory("upsert", s.view(right))
	s.hub.Publish(left.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: leftSFU}})
	s.hub.Publish(right.host, live.Event{Kind: KindPkStart, Rev: now.UnixMilli(), Data: PkStart{Pk: snap, SFU: rightSFU}})
	go s.pkTimer(b, snap.Round, time.Until(b.roundEnds()))
	return snap
}

func (b *pkBattle) roundEnds() time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.endsAt
}

// PkWatchSeat is a subscribe-only seat in the opponent's SFU room for
// someone inside roomID (host, guest or viewer) while a battle is on.
//
// This is how the other half of a PK reaches a phone. Publishing a second
// copy of the host's camera into the opponent's room would need a second
// capture of the same camera on the same phone, which Android hands to the
// newest opener and takes from the older one: the host's own room goes
// black, or the two sessions evict each other and both audiences stutter.
// Watching the opponent's room directly costs one more subscription per
// phone and no extra capture, and the SFU already has the track.
func (s *Service) PkWatchSeat(user, roomID int64) (call.RoomJoin, error) {
	r := s.get(roomID)
	if r == nil {
		return call.RoomJoin{}, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return call.RoomJoin{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	b := r.pk.Load()
	if b == nil {
		return call.RoomJoin{}, httpx.E(http.StatusConflict, "no_pk", "There is no PK battle in this live.")
	}
	otherID := b.left
	if roomID == b.left {
		otherID = b.right
	}
	if otherID == roomID {
		return call.RoomJoin{}, httpx.E(http.StatusConflict, "no_pk", "There is no other live to watch.")
	}
	other := s.get(otherID)
	if other == nil || other.ended.Load() {
		return call.RoomJoin{}, httpx.E(http.StatusConflict, "not_live", "The other live has ended.")
	}
	if s.rooms == nil {
		return call.RoomJoin{}, errUnavailable()
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: other.name, Identity: id64(user), Name: "pk-watch", Publish: false, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: pk watch seat", "err", err)
		return call.RoomJoin{}, errUnavailable()
	}
	return call.RoomJoin{URL: url, Token: token, Room: other.name}, nil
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
	b.mu.Lock()
	round := b.round
	b.mu.Unlock()
	s.finishPk(b, round)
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
	if host != b.leftHost && host != b.rightHost {
		return httpx.E(http.StatusForbidden, "not_host", "Only a PK host can rematch.")
	}
	b.mu.Lock()
	if b.phase != pkResult {
		b.mu.Unlock()
		return httpx.E(http.StatusConflict, "not_result", "Rematch is only during the result.")
	}
	if time.Now().After(b.resultUntil) {
		b.mu.Unlock()
		return httpx.E(http.StatusConflict, "result_over", "The rematch window closed.")
	}
	if durationSec >= pkMinSec && durationSec <= pkMaxSec {
		b.nextDuration = durationSec
	}
	if host == b.leftHost {
		b.rematchLeft = true
	} else {
		b.rematchRight = true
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
		// Rematch asked for by one host after the other closed their live.
		s.clearPk(b, pkLeft)
		return
	}
	now := time.Now()
	b.mu.Lock()
	if b.phase != pkResult {
		b.mu.Unlock() // someone else already restarted or ended it
		return
	}
	b.round++
	b.phase = pkFighting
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
	b.leftReceivedDiamonds.Store(0)
	b.rightReceivedDiamonds.Store(0)
	b.leftSentCoins.Store(0)
	b.rightSentCoins.Store(0)

	// Fresh seats: the hosts' first tokens may be near expiry after a long
	// fight, and a host who dropped the cross-publish rejoins on this frame.
	leftSFU, err1 := s.pkSeat(right, left.host)
	rightSFU, err2 := s.pkSeat(left, right.host)
	if err1 != nil || err2 != nil {
		s.clearPk(b, "")
		return
	}
	s.kickoffPk(b, left, right, leftSFU, rightSFU, now)
}

// pkTimer ends round `round` when its clock runs out. A rematch bumps the
// round, so this timer becomes a no-op rather than ending the new fight.
func (s *Service) pkTimer(b *pkBattle, round int64, wait time.Duration) {
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-s.stop:
			return
		}
	}
	s.finishPk(b, round)
}

// finishPk locks in the winner of `round` and holds the result for
// pkResultHold, after which the battle ends unless both hosts rematched.
func (s *Service) finishPk(b *pkBattle, round int64) {
	b.mu.Lock()
	if b.phase != pkFighting || b.round != round {
		b.mu.Unlock()
		return
	}
	ls, rs := b.leftScore.Load(), b.rightScore.Load()
	switch {
	case ls > rs:
		b.winner = b.leftHost
	case rs > ls:
		b.winner = b.rightHost
	default:
		b.winner = 0
	}
	// Snapshot the fields the PK sink needs BEFORE releasing b.mu so a
	// concurrent restartPk cannot zero them underneath us.
	started, dur := b.started, b.duration
	winnerSide := 0
	switch b.winner {
	case b.leftHost:
		winnerSide = 1
	case b.rightHost:
		winnerSide = 2
	}
	outcome := PkOutcome{
		PkID:        b.id,
		Round:       int(round),
		Random:      b.random,
		StartedAt:   started,
		EndedAt:     time.Now(),
		DurationSec: dur,
		LeftRoomID:  b.left,
		RightRoomID: b.right,
		LeftHost:    b.leftHost,
		RightHost:   b.rightHost,
		LeftReceivedCoins:     ls,
		RightReceivedCoins:    rs,
		LeftReceivedDiamonds:  b.leftReceivedDiamonds.Load(),
		RightReceivedDiamonds: b.rightReceivedDiamonds.Load(),
		LeftSentCoins:         b.leftSentCoins.Load(),
		RightSentCoins:        b.rightSentCoins.Load(),
		Winner:                winnerSide,
	}
	b.phase = pkResult
	b.resultUntil = time.Now().Add(pkResultHold)
	b.mu.Unlock()
	s.pushPk(b, true)
	// Hand off to the pk-rank engine (nil-safe; never blocks the timer).
	if s.pkSink != nil {
		s.pkSink.PkFinished(context.Background(), outcome)
	}
	time.AfterFunc(pkResultHold, func() { s.expireResult(b, round) })
}

// PkSink receives a PkOutcome when a PK round finishes. Installed by the
// pk-rank engine via SetPkSink. Nil means no reward engine wired in.
type PkSink interface {
	PkFinished(ctx context.Context, outcome PkOutcome)
}

// PkOutcome is the snapshot finishPk sends to the sink. The pk-rank engine
// decides what to record from it.
type PkOutcome struct {
	PkID        int64
	Round       int
	Random      bool
	StartedAt   time.Time
	EndedAt     time.Time
	DurationSec int

	LeftRoomID  int64
	RightRoomID int64
	LeftHost    int64
	RightHost   int64

	LeftReceivedCoins     int64
	RightReceivedCoins    int64
	LeftReceivedDiamonds  int64
	RightReceivedDiamonds int64
	LeftSentCoins         int64
	RightSentCoins        int64

	// Winner: 1 = left, 2 = right, 0 = draw.
	Winner int
}

// SetPkSink installs a sink for PK finish events (thread-safe; hot path uses
// a plain field read because the sink is set once at boot before any PK runs).
func (s *Service) SetPkSink(sink PkSink) { s.pkSink = sink }

// expireResult closes the battle when the result window of `round` passes
// without a rematch (a rematch moved the round on, so this does nothing).
func (s *Service) expireResult(b *pkBattle, round int64) {
	b.mu.Lock()
	ended := b.phase == pkResult && b.round == round
	if ended {
		b.phase = pkEnded
	}
	b.mu.Unlock()
	if ended {
		s.clearPk(b, "")
	}
}

// clearPk detaches the battle from both rooms and tells each room it ended.
//
// [reason] travels with the frame so a room that is still on air can say why
// the arena went away. pkLeft means the *other* live closed: this one carries
// on, and its audience is told the opponent left rather than watching the
// split picture vanish with no explanation.
func (s *Service) clearPk(b *pkBattle, reason string) {
	b.mu.Lock()
	b.phase = pkEnded
	b.mu.Unlock()
	now := time.Now().UnixMilli()
	for _, id := range [2]int64{b.left, b.right} {
		r := s.get(id)
		if r == nil || !r.pk.CompareAndSwap(b, nil) {
			continue
		}
		s.directory("upsert", s.view(r))
		data := map[string]any{"id": id64(b.id), "phase": pkEnded, "room_id": id64(r.id)}
		if reason != "" {
			data["reason"] = reason
		}
		s.hub.PublishRoom(r.id, live.Event{Kind: KindPk, Rev: now, Data: data})
	}
	s.pk.mu.Lock()
	delete(s.pk.byID, b.id)
	s.pk.mu.Unlock()
}

// closePk ends any fight this room is in when the live ends. Only this room is
// closing; the opponent stays live, so their side hears pkLeft.
func (s *Service) closePk(r *room) {
	if b := r.pk.Load(); b != nil {
		s.clearPk(b, pkLeft)
	}
}

// pkHostOf reports whether user is a side host of the battle r is in. The
// opponent host is a legal gift receiver in this room even though they never
// joined it: their coins count on their half.
func pkHostOf(r *room, user int64) bool {
	b := r.pk.Load()
	return b != nil && (user == b.leftHost || user == b.rightHost)
}

// pkCoins credits a gift to the receiver's PK score when they are a side
// host. `coins` is the gross coin value spent (pkBattle.*Score == what the
// scoreboard shows), `diamonds` is what the receiver actually keeps after
// the gift split (the pk-rank engine's "net receive" signal). Callers pass
// 0 for diamonds when the gift split is not computed (legacy SendGift path).
func (s *Service) pkCoins(r *room, receiver, coins, diamonds int64) {
	b := r.pk.Load()
	if b == nil || coins <= 0 {
		return
	}
	b.mu.Lock()
	fighting := b.phase == pkFighting
	b.mu.Unlock()
	if !fighting {
		return
	}
	switch receiver {
	case b.leftHost:
		b.leftScore.Add(coins)
		if diamonds > 0 {
			b.leftReceivedDiamonds.Add(diamonds)
		}
	case b.rightHost:
		b.rightScore.Add(coins)
		if diamonds > 0 {
			b.rightReceivedDiamonds.Add(diamonds)
		}
	default:
		return
	}
	s.pushPk(b, false)
}

// pkSent accumulates the gross coin value spent by a sender who is inside a
// PK room, per side. Used by pk-rank as an optional "total sent" gate; does
// not touch the scoreboard. Non-blocking.
func (s *Service) pkSent(r *room, sender, coins int64) {
	if sender == 0 || coins <= 0 {
		return
	}
	b := r.pk.Load()
	if b == nil {
		return
	}
	b.mu.Lock()
	fighting := b.phase == pkFighting
	b.mu.Unlock()
	if !fighting {
		return
	}
	switch r.id {
	case b.left:
		b.leftSentCoins.Add(coins)
	case b.right:
		b.rightSentCoins.Add(coins)
	}
}

// pushPk publishes the snapshot to both rooms. Forced frames (phase changes)
// go now; score frames coalesce so a gift combo is one frame per pkScoreGap,
// not one per gift.
func (s *Service) pushPk(b *pkBattle, force bool) {
	if force {
		b.lastScore.Store(time.Now().UnixMilli())
		s.emitPk(b)
		return
	}
	if !b.scoreDue.CompareAndSwap(false, true) {
		return // a frame is already scheduled; it will carry this score
	}
	wait := pkScoreGap - time.Duration(time.Now().UnixMilli()-b.lastScore.Load())*time.Millisecond
	if wait < 0 {
		wait = 0
	}
	time.AfterFunc(wait, func() {
		b.scoreDue.Store(false)
		b.lastScore.Store(time.Now().UnixMilli())
		s.emitPk(b)
	})
}

func (s *Service) emitPk(b *pkBattle) {
	v := s.pkView(b)
	if v.Phase == pkEnded {
		return // clearPk already sent the terminal frame
	}
	ev := live.Event{Kind: KindPk, Rev: time.Now().UnixMilli(), Data: v}
	for _, id := range [2]int64{b.left, b.right} {
		if r := s.get(id); r != nil && r.pk.Load() == b {
			s.hub.PublishRoom(r.id, ev)
		}
	}
}

func (s *Service) pkView(b *pkBattle) PkView {
	left, right := s.get(b.left), s.get(b.right)
	b.mu.Lock()
	phase, winner, until := b.phase, b.winner, b.resultUntil
	rl, rr := b.rematchLeft, b.rematchRight
	round, dur := b.round, b.duration
	started, ends := b.started, b.endsAt
	b.mu.Unlock()

	side := func(r *room, host int64, score int64) PkSide {
		if r == nil {
			return PkSide{Host: HostBrief{ID: id64(host)}, Score: score}
		}
		return PkSide{RoomID: id64(r.id), Host: r.hostBrief(), Score: score, HLS: s.hls(r)}
	}
	v := PkView{
		ID: id64(b.id), Phase: phase, Round: round, DurationSec: dur,
		StartedAtMs: started.UnixMilli(), EndsAtMs: ends.UnixMilli(),
		Left:        side(left, b.leftHost, b.leftScore.Load()),
		Right:       side(right, b.rightHost, b.rightScore.Load()),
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
