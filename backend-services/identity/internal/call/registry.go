package call

import (
	"sync"
	"sync/atomic"
	"time"
)

// Kind is what the call carries.
type Kind string

// Mode is how media travels.
type Mode string

// State is the call's lifecycle position.
type State string

// Wire values. Strings, not iota, because they are the protocol.
const (
	KindAudio Kind = "audio"
	KindVideo Kind = "video"

	// ModeP2P: two phones, SRTP between them, TURN only when NAT forces it.
	ModeP2P Mode = "p2p"
	// ModeSFU: three or more, everyone publishes to and subscribes from a room.
	ModeSFU Mode = "sfu"

	StateRinging State = "ringing"
	StateActive  State = "active"
	StateEnded   State = "ended"
)

// Participant states.
const (
	PartInvited  = "invited"  // told, not yet ringing on any device
	PartRinging  = "ringing"  // a device acknowledged the invite
	PartJoined   = "joined"   // accepted; in the media session
	PartLeft     = "left"     // was joined, hung up
	PartRejected = "rejected" // declined or busy
	PartMissed   = "missed"   // never answered before the ring timed out
)

// End reasons; the client maps them to copy.
const (
	EndHangup    = "hangup"
	EndDeclined  = "declined"
	EndBusy      = "busy"
	EndNoAnswer  = "no_answer"
	EndCancelled = "cancelled"
	EndLost      = "lost"       // reconnect grace exhausted
	EndFailed    = "failed"     // media never connected
	EndMaxLength = "max_length" // server duration guard
	EndShutdown  = "shutdown"
	// EndNoFunds: a paid call stopped because the caller's balance could not
	// cover the next unit.
	EndNoFunds = "no_funds"
)

// Participant is one account in a call.
type Participant struct {
	UserID   int64
	DeviceID int64 // the device that joined; 0 until accept
	State    string
	// Invited/Joined/Left are monotonic timestamps for the history row.
	InvitedAt time.Time
	JoinedAt  time.Time
	LeftAt    time.Time
	// LastSeen is the last heartbeat or signalling message; the sweeper ends
	// a call whose joined members have all gone silent past the grace window.
	LastSeen time.Time
}

// Call is one session. All fields are guarded by mu except ID, which is
// immutable once registered.
type Call struct {
	mu sync.Mutex

	ID           int64
	ConvID       int64
	Kind         Kind
	Mode         Mode
	State        State
	CallerID     int64
	CallerDevice int64
	Room         string // SFU room name when Mode == ModeSFU
	Parts        map[int64]*Participant

	CreatedAt  time.Time
	AnsweredAt time.Time
	EndedAt    time.Time
	EndReason  string

	ring *time.Timer
	seq  atomic.Int64

	// bill is the paid-contact price for a direct call (nil = free).
	bill *callBill
}

// nextSeq is the Rev on every event about this call: clients drop anything
// older than what they already applied.
func (c *Call) nextSeq() int64 { return c.seq.Add(1) }

// joinedLocked counts members in the media session. Caller holds c.mu.
func (c *Call) joinedLocked() int {
	n := 0
	for _, p := range c.Parts {
		if p.State == PartJoined {
			n++
		}
	}
	return n
}

// pendingLocked counts members still being asked. Caller holds c.mu.
func (c *Call) pendingLocked() int {
	n := 0
	for _, p := range c.Parts {
		if p.State == PartInvited || p.State == PartRinging {
			n++
		}
	}
	return n
}

// registry is the in-process call table, sharded so 10k calls per second of
// setup do not serialize on one mutex. State is intentionally in memory: a
// call outlives no process restart, and the client owns reconnect through
// GET /v1/calls/{id} plus its own media session. When identity runs in more
// than one instance the shard map is replaced by the shared cache with the
// same three methods.
type registry struct {
	shards [shardCount]struct {
		mu    sync.RWMutex
		calls map[int64]*Call
	}
	count atomic.Int64
	// byUser answers "is this person already in a call" without a scan.
	userMu sync.Mutex
	byUser map[int64]int64 // userID -> callID
}

const (
	shardCount = 64
	// maxCalls caps one process. Past it, new invites answer 503 and the
	// client says "busy, try again" rather than the process running out of RAM.
	maxCalls = 200_000
)

func newRegistry() *registry {
	r := &registry{byUser: make(map[int64]int64)}
	for i := range r.shards {
		r.shards[i].calls = make(map[int64]*Call)
	}
	return r
}

func (r *registry) shard(id int64) *struct {
	mu    sync.RWMutex
	calls map[int64]*Call
} {
	return &r.shards[uint64(id)%shardCount]
}

// put registers a call. False when the process is at capacity.
func (r *registry) put(c *Call) bool {
	if r.count.Load() >= maxCalls {
		return false
	}
	s := r.shard(c.ID)
	s.mu.Lock()
	s.calls[c.ID] = c
	s.mu.Unlock()
	r.count.Add(1)
	return true
}

func (r *registry) get(id int64) *Call {
	s := r.shard(id)
	s.mu.RLock()
	c := s.calls[id]
	s.mu.RUnlock()
	return c
}

func (r *registry) remove(id int64) {
	s := r.shard(id)
	s.mu.Lock()
	_, ok := s.calls[id]
	delete(s.calls, id)
	s.mu.Unlock()
	if ok {
		r.count.Add(-1)
	}
}

// claim marks users as busy with callID. Returns the first user already in
// another call, or 0 when everyone was free and is now claimed.
func (r *registry) claim(callID int64, users ...int64) int64 {
	r.userMu.Lock()
	defer r.userMu.Unlock()
	for _, u := range users {
		if cur, ok := r.byUser[u]; ok && cur != callID {
			return u
		}
	}
	for _, u := range users {
		r.byUser[u] = callID
	}
	return 0
}

// forUser answers which call (if any) this person is bound to right now.
func (r *registry) forUser(user int64) int64 {
	r.userMu.Lock()
	id := r.byUser[user]
	r.userMu.Unlock()
	return id
}

// release frees users, but only if they are still bound to callID.
func (r *registry) release(callID int64, users ...int64) {
	r.userMu.Lock()
	for _, u := range users {
		if r.byUser[u] == callID {
			delete(r.byUser, u)
		}
	}
	r.userMu.Unlock()
}

// each visits every call. Used by the sweeper only; not on a request path.
func (r *registry) each(fn func(*Call)) {
	for i := range r.shards {
		s := &r.shards[i]
		s.mu.RLock()
		batch := make([]*Call, 0, len(s.calls))
		for _, c := range s.calls {
			batch = append(batch, c)
		}
		s.mu.RUnlock()
		for _, c := range batch {
			fn(c)
		}
	}
}
