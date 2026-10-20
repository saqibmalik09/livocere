// Package call is the signalling plane for one-to-one and group calls.
//
// Media never touches this process. Two phones exchange SDP and ICE through
// it and then talk SRTP to each other (or through a TURN relay we run); three
// or more get a room on the SFU and a token to join it. What lives here is the
// call's lifecycle — invite, ring, accept, reject, end — the fan-out of those
// facts to every device that should know, and the policy that decides them:
// who may call whom, how long a ring lasts, when a call nobody is in is over.
//
// Events ride the per-user realtime stream as `call_*` kinds, the same socket
// chat uses, so a phone with the app open needs no second connection.
package call

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/paidcontact"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Event kinds on the user stream.
const (
	KindInvite      = "call_invite"      // you are being called (CallView)
	KindRinging     = "call_ringing"     // a callee device is ringing
	KindAccept      = "call_accept"      // a callee joined; caller sends the offer
	KindReject      = "call_reject"      // a callee declined / was busy
	KindTaken       = "call_taken"       // another of your devices answered: stop ringing
	KindEnd         = "call_end"         // the call is over (reason)
	KindSignal      = "call_signal"      // SDP / ICE relay, opaque to the server
	KindParticipant = "call_participant" // group roster change
	KindRoom        = "call_room"        // your SFU token for this call
)

// Presence answers "does this person have a stream open" — the difference
// between "Ringing" and "Calling…" on the caller's screen.
type Presence interface {
	Online(userID int64) bool
}

// Pusher wakes a closed/backgrounded phone for an incoming call. Optional:
// nil means SSE-only (online devices still ring).
type Pusher interface {
	PushCallInvite(ctx context.Context, userID int64, view CallView)
}

// ChatLog writes WhatsApp-style call rows into the conversation. Optional.
type ChatLog interface {
	UpsertCallMessage(ctx context.Context, convID, callerID, callID int64, video bool, status string, durationSec int32)
}

// Config is the operator policy, env-sourced.
type Config struct {
	StunURLs []string
	TurnHost string
	// TurnSecret is coturn's static-auth-secret. Empty disables TURN (STUN
	// only: calls work on open networks, fail behind symmetric NAT).
	TurnSecret  string
	TurnTLSPort int
	TurnTTL     time.Duration

	SFUURL    string
	SFUKey    string
	SFUSecret string

	RingTimeout    time.Duration
	ReconnectGrace time.Duration
	MaxDuration    time.Duration
	MaxParticipant int
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	Hub      *live.Hub
	IDs      func() int64
	Presence Presence
	Push     Pusher  // optional
	Chat     ChatLog // optional: call history bubbles in the chat
	Config   Config
	// Paid, when set, prices direct calls (paid chat & calls). nil = free.
	Paid *paidcontact.Service
}

// Service is the call use-case layer.
type Service struct {
	st       *store.Store
	hub      *live.Hub
	ids      func() int64
	presence Presence
	push     Pusher
	chat     ChatLog
	paid     *paidcontact.Service
	reg      *registry
	rooms    RoomTokens // nil when no SFU is configured

	stun           []string
	turn           turnConfig
	ringTimeout    time.Duration
	reconnectGrace time.Duration
	maxDuration    time.Duration
	maxParts       int

	invites *httpx.RateLimiter
	idem    *idempotency
	history chan historyRow
	dropped atomic.Int64
}

// New builds the service. It never fails: a missing TURN or SFU is degraded
// service (logged once), not a dead process.
func New(d Deps) *Service {
	c := d.Config
	if c.RingTimeout <= 0 {
		c.RingTimeout = 60 * time.Second
	}
	if c.ReconnectGrace <= 0 {
		c.ReconnectGrace = 150 * time.Second
	}
	if c.MaxDuration <= 0 {
		c.MaxDuration = 12 * time.Hour
	}
	if c.MaxParticipant <= 0 {
		c.MaxParticipant = 8
	}
	if c.TurnTTL <= 0 {
		c.TurnTTL = 6 * time.Hour
	}
	s := &Service{
		st: d.Store, hub: d.Hub, ids: d.IDs, presence: d.Presence, push: d.Push, chat: d.Chat, paid: d.Paid,
		reg:  newRegistry(),
		stun: c.StunURLs,
		turn: turnConfig{Host: c.TurnHost, Secret: c.TurnSecret, TTL: c.TurnTTL, TLSPort: c.TurnTLSPort},
		ringTimeout: c.RingTimeout, reconnectGrace: c.ReconnectGrace,
		maxDuration: c.MaxDuration, maxParts: c.MaxParticipant,
		// Twenty invites a minute per account is a person; more is a script.
		invites: httpx.NewRateLimiter(20, 5, 200_000),
		idem:    newIdempotency(2 * time.Minute),
		history: make(chan historyRow, 1024),
	}
	s.rooms = newLiveKit(c.SFUURL, c.SFUKey, c.SFUSecret)
	if s.turn.Host == "" || s.turn.Secret == "" {
		slog.Warn("call: TURN not configured; calls behind symmetric NAT will not connect (set RTC_TURN_HOST / RTC_TURN_SECRET)")
	}
	if s.rooms == nil {
		slog.Warn("call: SFU not configured; group calls and live answer 503 (set RTC_SFU_URL / RTC_SFU_KEY / RTC_SFU_SECRET)")
	}
	return s
}

// Run drives the history writer and the sweeper until ctx ends.
func (s *Service) Run(ctx context.Context) {
	go s.writeHistory(ctx)
	go s.sweep(ctx)
}

// Rooms exposes the SFU token minter to the live package.
func (s *Service) Rooms() RoomTokens { return s.rooms }

// ─── views ───────────────────────────────────────────────────────────────────

// PartView is one member as the roster shows them.
type PartView struct {
	UserID   string `json:"user_id"`
	State    string `json:"state"`
	JoinedAt string `json:"joined_at,omitempty"`
}

// CallView is the call as the client sees it. Tokens never ride on it; they
// come back only on the request that earned them.
type CallView struct {
	ID             string     `json:"id"`
	ConversationID string     `json:"conversation_id"`
	Kind           Kind       `json:"kind"`
	Mode           Mode       `json:"mode"`
	State          State      `json:"state"`
	CallerID       string     `json:"caller_id"`
	Caller         PeerBrief  `json:"caller"`
	Participants   []PartView `json:"participants"`
	CreatedAt      string     `json:"created_at"`
	AnsweredAt     string     `json:"answered_at,omitempty"`
	EndedAt        string     `json:"ended_at,omitempty"`
	EndReason      string     `json:"end_reason,omitempty"`
	Seq            int64      `json:"seq"`
}

// PeerBrief is who is calling, for the incoming screen, resolved once at
// invite time so the phone can ring before it has any inbox row.
type PeerBrief struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
}

// StartResult is the caller's answer to an invite.
type StartResult struct {
	Call CallView  `json:"call"`
	Ice  IceConfig `json:"ice"`
	// CalleeOnline is false when nobody we are calling holds a stream: the
	// phone shows "Calling…" instead of "Ringing" and OS push (when wired)
	// carries the invite.
	CalleeOnline bool `json:"callee_online"`
	// Room is set for group calls: join it right away, others arrive as they accept.
	Room *RoomJoin `json:"room,omitempty"`
	// Bill is the paid-contact price of this call, when it has one.
	Bill *BillView `json:"bill,omitempty"`
}

// RoomJoin is an SFU token for one person in one call.
type RoomJoin struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Room  string `json:"room"`
}

// AcceptResult is what the answering device needs to connect.
type AcceptResult struct {
	Call CallView  `json:"call"`
	Ice  IceConfig `json:"ice"`
	Room *RoomJoin `json:"room,omitempty"`
	Bill *BillView `json:"bill,omitempty"`
}

// SignalInput is one relayed message. Payload is opaque here and is never
// logged: SDP carries addresses, and addresses are PII.
type SignalInput struct {
	ToUser   int64
	ToDevice int64
	Type     string // offer | answer | ice | ice_restart | mute | camera | quality
	Payload  json.RawMessage
}

// signalFrame is what the target receives.
type signalFrame struct {
	CallID     string          `json:"call_id"`
	FromUser   string          `json:"from_user"`
	FromDevice string          `json:"from_device"`
	ToDevice   string          `json:"to_device,omitempty"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload"`
}

const (
	maxSignalBytes = 64 << 10
	roomTokenTTL   = 2 * time.Hour
)

// ─── invite ──────────────────────────────────────────────────────────────────

// Start places a call from caller (on device) to everyone else in the
// conversation. clientID makes a retried tap a no-op.
func (s *Service) Start(ctx context.Context, caller, device, convID int64, kind Kind, clientID string, relayOnly bool) (StartResult, error) {
	if kind != KindAudio && kind != KindVideo {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_kind", "Call kind must be audio or video.")
	}
	if convID <= 0 {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_conversation", "That chat does not exist.")
	}
	if !s.invites.Allow(strconv.FormatInt(caller, 10)) {
		return StartResult{}, httpx.E(http.StatusTooManyRequests, "rate_limited", "Too many calls. Please wait a moment.")
	}
	if id, ok := s.idem.get(caller, clientID); ok {
		if c := s.reg.get(id); c != nil {
			return StartResult{Call: s.view(c), Ice: s.iceFor(caller, relayOnly), CalleeOnline: s.anyOnline(c, caller)}, nil
		}
	}

	members, err := s.st.MemberIDs(ctx, convID)
	if err != nil {
		return StartResult{}, mapErr(err)
	}
	callees := make([]int64, 0, len(members))
	isMember := false
	for _, m := range members {
		if m == caller {
			isMember = true
			continue
		}
		callees = append(callees, m)
	}
	if !isMember {
		return StartResult{}, httpx.E(http.StatusForbidden, "not_member", "You are not in that chat.")
	}
	if len(callees) == 0 {
		return StartResult{}, httpx.E(http.StatusBadRequest, "nobody_to_call", "There is nobody else in this chat.")
	}
	if len(callees)+1 > s.maxParts {
		return StartResult{}, httpx.E(http.StatusBadRequest, "too_many", "Group calls are limited to "+strconv.Itoa(s.maxParts)+" people.")
	}
	// Block is checked in both directions and fails closed: a person who closed
	// the door must not hear a ring through it.
	if len(callees) == 1 {
		blocked, err := s.st.Blocked(ctx, caller, callees[0])
		if err != nil {
			return StartResult{}, mapErr(err)
		}
		if blocked {
			return StartResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot call this account.")
		}
	} else {
		blocks, err := s.st.BlocksBy(ctx, caller, callees)
		if err != nil {
			return StartResult{}, mapErr(err)
		}
		kept := callees[:0]
		for _, id := range callees {
			if !blocks[id] {
				kept = append(kept, id)
			}
		}
		callees = kept
		if len(callees) == 0 {
			return StartResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot call anyone in this chat.")
		}
	}

	mode := ModeP2P
	if len(callees) > 1 {
		if s.rooms == nil {
			return StartResult{}, httpx.E(http.StatusServiceUnavailable, "sfu_unavailable", "Group calls are not available right now.")
		}
		mode = ModeSFU
	}
	// Paid direct calls: price it and make sure the caller can pay the first
	// unit before anyone's phone rings. Group calls are never charged.
	var bill *callBill
	if mode == ModeP2P {
		bill, err = s.priceCall(ctx, caller, callees[0], kind)
		if err != nil {
			return StartResult{}, err
		}
		if bill != nil {
			if err := s.precheck(ctx, bill); err != nil {
				return StartResult{}, err
			}
		}
	}

	brief, err := s.brief(ctx, caller)
	if err != nil {
		return StartResult{}, mapErr(err)
	}

	now := time.Now()
	c := &Call{
		ID: s.ids(), ConvID: convID, Kind: kind, Mode: mode, State: StateRinging,
		CallerID: caller, CallerDevice: device, CreatedAt: now,
		Parts: make(map[int64]*Participant, len(callees)+1),
		bill:  bill,
	}
	if mode == ModeSFU {
		c.Room = "call-" + strconv.FormatInt(c.ID, 10)
	}
	c.Parts[caller] = &Participant{UserID: caller, DeviceID: device, State: PartJoined, InvitedAt: now, JoinedAt: now, LastSeen: now}
	for _, id := range callees {
		c.Parts[id] = &Participant{UserID: id, State: PartInvited, InvitedAt: now, LastSeen: now}
	}

	// One call per person at a time. For a direct call the callee being busy is
	// the caller's answer; for a group, the busy person is simply not asked.
	if busy := s.reg.claim(c.ID, caller); busy != 0 {
		return StartResult{}, httpx.E(http.StatusConflict, "busy", "You are already in a call.")
	}
	for _, id := range callees {
		if busy := s.reg.claim(c.ID, id); busy != 0 {
			if mode == ModeP2P {
				s.reg.release(c.ID, caller)
				return StartResult{}, httpx.E(http.StatusConflict, "peer_busy", "They are on another call.")
			}
			c.Parts[id].State = PartRejected
		}
	}
	if !s.reg.put(c) {
		s.releaseAll(c)
		return StartResult{}, httpx.E(http.StatusServiceUnavailable, "calls_busy", "Calling is busy right now. Please try again.")
	}
	s.idem.put(caller, clientID, c.ID)

	view := s.viewWith(c, brief)
	for _, id := range callees {
		if c.Parts[id].State == PartInvited {
			s.publish(id, KindInvite, view)
			// Closed-app ring: SSE only reaches online sockets; FCM covers the rest.
			if s.push != nil {
				s.push.PushCallInvite(ctx, id, view)
			}
		}
	}
	s.postCallChat(c, "ongoing", 0)
	c.mu.Lock()
	c.ring = time.AfterFunc(s.ringTimeout, func() { s.ringTimedOut(c.ID) })
	c.mu.Unlock()

	res := StartResult{Call: view, Ice: s.iceFor(caller, relayOnly), CalleeOnline: s.anyOnline(c, caller), Bill: s.billView(c)}
	if mode == ModeSFU {
		join, err := s.roomJoin(c, caller, brief.FullName)
		if err != nil {
			s.end(c, EndFailed, caller)
			return StartResult{}, err
		}
		res.Room = join
	}
	return res, nil
}

// Ring is a callee device saying "I am showing the incoming screen".
func (s *Service) Ring(ctx context.Context, user, device, callID int64) error {
	c := s.reg.get(callID)
	if c == nil {
		return errGone()
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if !ok || c.State == StateEnded {
		c.mu.Unlock()
		return errGone()
	}
	first := p.State == PartInvited
	if first {
		p.State = PartRinging
	}
	p.LastSeen = time.Now()
	callerID := c.CallerID
	c.mu.Unlock()
	if first {
		s.publish(callerID, KindRinging, map[string]string{
			"call_id": id64(callID), "user_id": id64(user), "seq": id64(c.nextSeq()),
		})
	}
	return nil
}

// Accept joins the call on device. The first accept moves the call to
// active; other devices of the same person are told to stop ringing.
func (s *Service) Accept(ctx context.Context, user, device, callID int64, relayOnly bool) (AcceptResult, error) {
	c := s.reg.get(callID)
	if c == nil {
		return AcceptResult{}, errGone()
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if !ok || c.State == StateEnded || p.State == PartRejected || p.State == PartMissed {
		c.mu.Unlock()
		return AcceptResult{}, errGone()
	}
	if p.State == PartJoined && p.DeviceID != device {
		c.mu.Unlock()
		return AcceptResult{}, httpx.E(http.StatusConflict, "taken", "This call was answered on another device.")
	}
	now := time.Now()
	p.State = PartJoined
	p.DeviceID = device
	p.JoinedAt = now
	p.LastSeen = now
	if c.State == StateRinging {
		c.State = StateActive
		c.AnsweredAt = now
		if c.ring != nil {
			c.ring.Stop()
			c.ring = nil
		}
	}
	mode, room := c.Mode, c.Room
	joined := s.joinedIDsLocked(c)
	c.mu.Unlock()

	// Paid call: the first unit is charged now, before anyone connects. A
	// wallet that cannot cover it ends the call for both with no_funds.
	if !s.billOnAccept(ctx, c) {
		s.end(c, EndNoFunds, 0)
		return AcceptResult{}, httpx.E(http.StatusConflict, "no_funds", "This call ended because the caller's balance could not cover it.")
	}

	seq := c.nextSeq()
	accept := map[string]string{
		"call_id": id64(callID), "user_id": id64(user), "device_id": id64(device), "seq": id64(seq),
	}
	for _, id := range joined {
		if id != user {
			s.publish(id, KindAccept, accept)
		}
	}
	// Same person's other devices: stop ringing. The answering device sees its
	// own device id and ignores the frame.
	s.publish(user, KindTaken, accept)

	res := AcceptResult{Call: s.view(c), Ice: s.iceFor(user, relayOnly), Bill: s.billView(c)}
	if mode == ModeSFU {
		brief, _ := s.brief(ctx, user)
		join, err := s.roomJoin(c, user, brief.FullName)
		if err != nil {
			return AcceptResult{}, err
		}
		join.Room = room
		res.Room = join
	}
	return res, nil
}

// Reject declines. reason is "declined" or "busy".
func (s *Service) Reject(ctx context.Context, user, device, callID int64, reason string) error {
	if reason != EndBusy {
		reason = EndDeclined
	}
	c := s.reg.get(callID)
	if c == nil {
		return errGone()
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if !ok || c.State == StateEnded || p.State == PartJoined {
		c.mu.Unlock()
		return errGone()
	}
	p.State = PartRejected
	p.LeftAt = time.Now()
	direct := c.Mode == ModeP2P
	over := !direct && c.pendingLocked() == 0 && c.joinedLocked() < 2
	callerID := c.CallerID
	c.mu.Unlock()
	s.reg.release(callID, user)

	if direct || over {
		s.end(c, reason, user)
		return nil
	}
	s.publish(callerID, KindReject, map[string]string{
		"call_id": id64(callID), "user_id": id64(user), "reason": reason, "seq": id64(c.nextSeq()),
	})
	s.roster(c, user, PartRejected)
	return nil
}

// End hangs up. A caller ending a ringing call cancels it; a member leaving
// a group call leaves it; the last one out (or either side of a direct
// call) ends it for everyone.
func (s *Service) End(ctx context.Context, user, device, callID int64, reason string) error {
	c := s.reg.get(callID)
	if c == nil {
		return nil // already gone: idempotent
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if !ok {
		c.mu.Unlock()
		return httpx.E(http.StatusForbidden, "not_in_call", "You are not in this call.")
	}
	if c.State == StateEnded {
		c.mu.Unlock()
		return nil
	}
	switch reason {
	case EndLost, EndFailed:
	default:
		reason = EndHangup
	}
	if c.State == StateRinging && user == c.CallerID {
		reason = EndCancelled
	}
	wasJoined := p.State == PartJoined
	p.State = PartLeft
	p.LeftAt = time.Now()
	direct := c.Mode == ModeP2P
	over := direct || (c.joinedLocked() < 2 && c.pendingLocked() == 0) || c.State == StateRinging && user == c.CallerID
	c.mu.Unlock()
	s.reg.release(callID, user)

	if over {
		s.end(c, reason, user)
		return nil
	}
	if wasJoined {
		s.roster(c, user, PartLeft)
	}
	return nil
}

// Signal relays one SDP/ICE message to a member's device. The server does not
// parse it; it checks both ends are in the call and that the frame is small.
func (s *Service) Signal(ctx context.Context, user, device, callID int64, in SignalInput) error {
	if len(in.Payload) == 0 || len(in.Payload) > maxSignalBytes {
		return httpx.E(http.StatusBadRequest, "invalid_signal", "Signal payload is empty or too large.")
	}
	switch in.Type {
	case "offer", "answer", "ice", "ice_restart", "mute", "camera", "quality":
	default:
		return httpx.E(http.StatusBadRequest, "invalid_signal", "Unknown signal type.")
	}
	c := s.reg.get(callID)
	if c == nil {
		return errGone()
	}
	c.mu.Lock()
	from, ok := c.Parts[user]
	to, ok2 := c.Parts[in.ToUser]
	if !ok || !ok2 || c.State == StateEnded {
		c.mu.Unlock()
		return errGone()
	}
	from.LastSeen = time.Now()
	c.mu.Unlock()

	s.publish(in.ToUser, KindSignal, signalFrame{
		CallID: id64(callID), FromUser: id64(user), FromDevice: id64(device),
		ToDevice: id64(in.ToDevice), Type: in.Type, Payload: in.Payload,
	})
	_ = to
	return nil
}

// Add brings another person into an active call. A direct call becomes a
// room: everyone already in it gets a token and migrates.
func (s *Service) Add(ctx context.Context, user, device, callID, newUser int64) (*RoomJoin, error) {
	if s.rooms == nil {
		return nil, httpx.E(http.StatusServiceUnavailable, "sfu_unavailable", "Group calls are not available right now.")
	}
	if newUser <= 0 || newUser == user {
		return nil, httpx.E(http.StatusBadRequest, "invalid_user", "Choose someone to add.")
	}
	c := s.reg.get(callID)
	if c == nil {
		return nil, errGone()
	}
	blocked, err := s.st.Blocked(ctx, user, newUser)
	if err != nil {
		return nil, mapErr(err)
	}
	if blocked {
		return nil, httpx.E(http.StatusForbidden, "blocked", "You cannot add this account.")
	}
	brief, err := s.brief(ctx, c.CallerID)
	if err != nil {
		return nil, mapErr(err)
	}

	c.mu.Lock()
	me, ok := c.Parts[user]
	if !ok || me.State != PartJoined || c.State != StateActive {
		c.mu.Unlock()
		return nil, httpx.E(http.StatusConflict, "not_active", "Join the call before adding people.")
	}
	if _, exists := c.Parts[newUser]; exists {
		c.mu.Unlock()
		return nil, httpx.E(http.StatusConflict, "already_in_call", "They are already in this call.")
	}
	if len(c.Parts)+1 > s.maxParts {
		c.mu.Unlock()
		return nil, httpx.E(http.StatusBadRequest, "too_many", "Group calls are limited to "+strconv.Itoa(s.maxParts)+" people.")
	}
	if busy := s.reg.claim(c.ID, newUser); busy != 0 {
		c.mu.Unlock()
		return nil, httpx.E(http.StatusConflict, "peer_busy", "They are on another call.")
	}
	now := time.Now()
	migrate := c.Mode == ModeP2P
	if migrate {
		c.Mode = ModeSFU
		c.Room = "call-" + strconv.FormatInt(c.ID, 10)
	}
	c.Parts[newUser] = &Participant{UserID: newUser, State: PartInvited, InvitedAt: now, LastSeen: now}
	joined := s.joinedIDsLocked(c)
	c.mu.Unlock()

	var mine *RoomJoin
	if migrate {
		// Everyone currently connected peer-to-peer gets a room token and moves.
		// The phone keeps the P2P audio running until the room is up, then swaps.
		for _, id := range joined {
			b, _ := s.brief(ctx, id)
			join, err := s.roomJoin(c, id, b.FullName)
			if err != nil {
				return nil, err
			}
			if id == user {
				mine = join
			} else {
				s.publish(id, KindRoom, join)
			}
		}
	}
	view := s.viewWith(c, brief)
	s.publish(newUser, KindInvite, view)
	if s.push != nil {
		s.push.PushCallInvite(ctx, newUser, view)
	}
	s.roster(c, newUser, PartInvited)

	// A fresh ring window for the newcomer only: the call itself stays active.
	time.AfterFunc(s.ringTimeout, func() { s.inviteTimedOut(c.ID, newUser) })
	return mine, nil
}

// Get is the resume read: a device coming back from a network hole learns
// whether the call still exists and who is in it.
func (s *Service) Get(ctx context.Context, user, callID int64) (CallView, error) {
	c := s.reg.get(callID)
	if c == nil {
		return CallView{}, errGone()
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if ok {
		p.LastSeen = time.Now()
	}
	c.mu.Unlock()
	if !ok {
		return CallView{}, httpx.E(http.StatusForbidden, "not_in_call", "You are not in this call.")
	}
	return s.view(c), nil
}

// Incoming is the "did I miss a ring?" read. A device that opens the app (or
// reconnects its stream) while somebody is calling never saw the invite frame;
// this hands it the ringing call so it can ring now. Nil when nothing is
// ringing for this person.
func (s *Service) Incoming(user int64) *CallView {
	id := s.reg.forUser(user)
	if id == 0 {
		return nil
	}
	c := s.reg.get(id)
	if c == nil {
		return nil
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	ringing := ok && c.State == StateRinging && (p.State == PartInvited || p.State == PartRinging)
	c.mu.Unlock()
	if !ringing {
		return nil
	}
	v := s.view(c)
	return &v
}

// Ice is a credential refresh for a long call.
func (s *Service) Ice(user int64, relayOnly bool) IceConfig { return s.iceFor(user, relayOnly) }

// ─── internals ───────────────────────────────────────────────────────────────

func (s *Service) roomJoin(c *Call, user int64, name string) (*RoomJoin, error) {
	if s.rooms == nil {
		return nil, httpx.E(http.StatusServiceUnavailable, "sfu_unavailable", "Group calls are not available right now.")
	}
	c.mu.Lock()
	room := c.Room
	c.mu.Unlock()
	token, url, err := s.rooms.Token(RoomGrant{
		Room: room, Identity: id64(user), Name: name, Publish: true, Subscribe: true,
	}, roomTokenTTL)
	if err != nil {
		slog.Error("call: room token", "err", err)
		return nil, httpx.E(http.StatusServiceUnavailable, "sfu_unavailable", "Group calls are not available right now.")
	}
	return &RoomJoin{URL: url, Token: token, Room: room}, nil
}

func (s *Service) ringTimedOut(callID int64) {
	c := s.reg.get(callID)
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.State != StateRinging {
		c.mu.Unlock()
		return
	}
	for _, p := range c.Parts {
		if p.State == PartInvited || p.State == PartRinging {
			p.State = PartMissed
		}
	}
	c.mu.Unlock()
	s.end(c, EndNoAnswer, 0)
}

func (s *Service) inviteTimedOut(callID, user int64) {
	c := s.reg.get(callID)
	if c == nil {
		return
	}
	c.mu.Lock()
	p, ok := c.Parts[user]
	if !ok || (p.State != PartInvited && p.State != PartRinging) {
		c.mu.Unlock()
		return
	}
	p.State = PartMissed
	c.mu.Unlock()
	s.reg.release(callID, user)
	s.publish(user, KindEnd, map[string]string{"call_id": id64(callID), "reason": EndNoAnswer})
	s.roster(c, user, PartMissed)
}

// end closes the call for everyone and schedules the history row.
func (s *Service) end(c *Call, reason string, by int64) {
	c.mu.Lock()
	if c.State == StateEnded {
		c.mu.Unlock()
		return
	}
	c.State = StateEnded
	c.EndedAt = time.Now()
	c.EndReason = reason
	if c.ring != nil {
		c.ring.Stop()
		c.ring = nil
	}
	users := make([]int64, 0, len(c.Parts))
	for id, p := range c.Parts {
		users = append(users, id)
		if p.State == PartJoined {
			p.State = PartLeft
			p.LeftAt = c.EndedAt
		}
	}
	answered := !c.AnsweredAt.IsZero()
	var dur int32
	if answered {
		sec := int32(c.EndedAt.Sub(c.AnsweredAt).Seconds())
		if sec > 0 {
			dur = sec
		}
	}
	c.mu.Unlock()

	s.reg.release(c.ID, users...)
	s.reg.remove(c.ID)

	frame := map[string]string{
		"call_id": id64(c.ID), "reason": reason, "by": id64(by), "seq": id64(c.nextSeq()),
	}
	for _, id := range users {
		s.publish(id, KindEnd, frame)
	}
	s.recordHistory(c)
	s.postCallChat(c, callChatStatus(reason, answered), dur)
	s.billEnded(c)
}

func (s *Service) postCallChat(c *Call, status string, durationSec int32) {
	if s.chat == nil || c == nil {
		return
	}
	convID, callerID, callID := c.ConvID, c.CallerID, c.ID
	video := c.Kind == KindVideo
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.chat.UpsertCallMessage(ctx, convID, callerID, callID, video, status, durationSec)
	}()
}

func callChatStatus(reason string, answered bool) string {
	switch reason {
	case EndDeclined:
		return "declined"
	case EndBusy:
		return "busy"
	case EndNoAnswer:
		return "missed"
	case EndCancelled:
		return "cancelled"
	default:
		if answered {
			return "ended"
		}
		return "cancelled"
	}
}

func (s *Service) roster(c *Call, user int64, state string) {
	c.mu.Lock()
	targets := s.joinedIDsLocked(c)
	c.mu.Unlock()
	frame := map[string]string{
		"call_id": id64(c.ID), "user_id": id64(user), "state": state, "seq": id64(c.nextSeq()),
	}
	for _, id := range targets {
		s.publish(id, KindParticipant, frame)
	}
}

// sweep is the backstop for state the request path cannot observe: a call
// whose members all vanished without an End, and the duration guard.
func (s *Service) sweep(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.reg.each(func(c *Call) { s.end(c, EndShutdown, 0) })
			return
		case <-t.C:
		}
		now := time.Now()
		s.reg.each(func(c *Call) {
			c.mu.Lock()
			if c.State == StateEnded {
				c.mu.Unlock()
				return
			}
			tooLong := now.Sub(c.CreatedAt) > s.maxDuration
			silent := c.State == StateActive
			for _, p := range c.Parts {
				if p.State == PartJoined && now.Sub(p.LastSeen) < s.reconnectGrace+30*time.Second {
					silent = false
					break
				}
			}
			c.mu.Unlock()
			switch {
			case tooLong:
				s.end(c, EndMaxLength, 0)
			case silent:
				s.end(c, EndLost, 0)
			default:
				if s.paid != nil {
					// Per-minute billing rides the same tick: bounded
					// concurrency so one slow transaction never delays the
					// sweep of every other call.
					billSem <- struct{}{}
					go func(c *Call) {
						defer func() { <-billSem }()
						bctx, cancel := context.WithTimeout(ctx, 10*time.Second)
						defer cancel()
						s.billTick(bctx, c, now)
					}(c)
				}
			}
		})
	}
}

// billSem caps concurrent per-minute charges from the sweeper.
var billSem = make(chan struct{}, 32)

func (s *Service) publish(user int64, kind string, data any) {
	s.hub.Publish(user, live.Event{Kind: kind, Rev: time.Now().UnixMilli(), Data: data})
}

func (s *Service) anyOnline(c *Call, except int64) bool {
	if s.presence == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.Parts {
		if id != except && s.presence.Online(id) {
			return true
		}
	}
	return false
}

func (s *Service) joinedIDsLocked(c *Call) []int64 {
	out := make([]int64, 0, len(c.Parts))
	for id, p := range c.Parts {
		if p.State == PartJoined {
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) releaseAll(c *Call) {
	users := make([]int64, 0, len(c.Parts))
	for id := range c.Parts {
		users = append(users, id)
	}
	s.reg.release(c.ID, users...)
}

func (s *Service) brief(ctx context.Context, user int64) (PeerBrief, error) {
	authors, err := s.st.AuthorsByIDs(ctx, []int64{user})
	if err != nil {
		return PeerBrief{}, err
	}
	a := authors[user]
	return PeerBrief{ID: id64(user), Username: a.Username, FullName: a.FullName, AvatarURL: a.AvatarURL}, nil
}

func (s *Service) view(c *Call) CallView {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	brief, err := s.brief(ctx, c.CallerID)
	if err != nil {
		brief = PeerBrief{ID: id64(c.CallerID)}
	}
	return s.viewWith(c, brief)
}

func (s *Service) viewWith(c *Call, brief PeerBrief) CallView {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := CallView{
		ID: id64(c.ID), ConversationID: id64(c.ConvID), Kind: c.Kind, Mode: c.Mode, State: c.State,
		CallerID: id64(c.CallerID), Caller: brief, CreatedAt: stamp(c.CreatedAt),
		EndReason: c.EndReason, Seq: c.seq.Load(),
		Participants: make([]PartView, 0, len(c.Parts)),
	}
	if !c.AnsweredAt.IsZero() {
		v.AnsweredAt = stamp(c.AnsweredAt)
	}
	if !c.EndedAt.IsZero() {
		v.EndedAt = stamp(c.EndedAt)
	}
	for _, p := range c.Parts {
		pv := PartView{UserID: id64(p.UserID), State: p.State}
		if !p.JoinedAt.IsZero() {
			pv.JoinedAt = stamp(p.JoinedAt)
		}
		v.Participants = append(v.Participants, pv)
	}
	return v
}

// ─── history ─────────────────────────────────────────────────────────────────

type historyRow struct {
	c     store.CallLog
	parts []store.CallLogPart
}

func (s *Service) recordHistory(c *Call) {
	c.mu.Lock()
	row := historyRow{c: store.CallLog{
		ID: c.ID, ConversationID: c.ConvID, CallerID: c.CallerID, Kind: string(c.Kind), Mode: string(c.Mode),
		EndReason: c.EndReason, CreatedAt: c.CreatedAt, EndedAt: c.EndedAt,
	}}
	if !c.AnsweredAt.IsZero() {
		t := c.AnsweredAt
		row.c.AnsweredAt = &t
	}
	for _, p := range c.Parts {
		lp := store.CallLogPart{CallID: c.ID, UserID: p.UserID, State: p.State}
		if !p.JoinedAt.IsZero() {
			t := p.JoinedAt
			lp.JoinedAt = &t
		}
		if !p.LeftAt.IsZero() {
			t := p.LeftAt
			lp.LeftAt = &t
		}
		row.parts = append(row.parts, lp)
	}
	c.mu.Unlock()
	select {
	case s.history <- row:
	default:
		// History is not the hot path. A full queue drops the row and counts
		// it; it never blocks the End that produced it.
		if s.dropped.Add(1)%100 == 1 {
			slog.Warn("call: history queue full, rows dropped", "dropped", s.dropped.Load())
		}
	}
}

func (s *Service) writeHistory(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case row := <-s.history:
			wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := s.st.InsertCallLog(wctx, row.c, row.parts); err != nil {
				slog.Error("call: history write", "err", err)
			}
			cancel()
		}
	}
}

// ─── idempotency ─────────────────────────────────────────────────────────────

// idempotency remembers (caller, client id) → call id for a short window so a
// retried Start does not place a second call. Bounded by sweep on insert.
type idempotency struct {
	mu      chan struct{}
	ttl     time.Duration
	entries map[string]idemEntry
}

type idemEntry struct {
	id  int64
	exp time.Time
}

func newIdempotency(ttl time.Duration) *idempotency {
	i := &idempotency{mu: make(chan struct{}, 1), ttl: ttl, entries: make(map[string]idemEntry)}
	return i
}

func (i *idempotency) lock()   { i.mu <- struct{}{} }
func (i *idempotency) unlock() { <-i.mu }

func (i *idempotency) get(user int64, clientID string) (int64, bool) {
	if clientID == "" {
		return 0, false
	}
	i.lock()
	defer i.unlock()
	e, ok := i.entries[id64(user)+"|"+clientID]
	if !ok || time.Now().After(e.exp) {
		return 0, false
	}
	return e.id, true
}

func (i *idempotency) put(user int64, clientID string, id int64) {
	if clientID == "" {
		return
	}
	i.lock()
	defer i.unlock()
	now := time.Now()
	if len(i.entries) > 100_000 {
		for k, e := range i.entries {
			if now.After(e.exp) {
				delete(i.entries, k)
			}
		}
	}
	i.entries[id64(user)+"|"+clientID] = idemEntry{id: id, exp: now.Add(i.ttl)}
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func id64(v int64) string { return strconv.FormatInt(v, 10) }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func errGone() error {
	return httpx.E(http.StatusGone, "call_gone", "This call has ended.")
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
