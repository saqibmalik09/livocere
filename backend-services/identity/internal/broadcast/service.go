// Package broadcast is the control plane for live rooms: one host, any number
// of viewers, a few invited guests.
//
// Media is not here. The host publishes to the SFU; the first viewers
// subscribe to the SFU directly (sub-second, they can be pulled on stage);
// past that threshold viewers get the CDN ladder (LL-HLS) the SFU egress
// writes, so a room of a hundred thousand is a CDN problem, not ours. This
// package hands out the right door to each person and keeps the audience
// number honest.
//
// Truth model
//   - A room is open from Start until End / host_lost / max_length / camera_off. Open rooms
//     are persisted at start and reloaded at boot, so a deploy never ends a
//     broadcast and never loses a host's listing slot.
//   - Presence is a keepalive: hosts and viewers heartbeat; a viewer whose
//     app died stops counting after viewerTTL, a host who vanished ends the
//     room after hostGrace. Nobody's count depends on a Leave that may never
//     arrive.
//   - Accounting (peak, joins, unique) is flushed every flushEvery and
//     finalised at end, in the server's clock.
//   - The directory (Live tab) is pushed, not polled: clients that listed
//     rooms are watchers for watcherTTL and receive live_directory frames on
//     start / end / audience change (throttled per room).
package broadcast

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/gifting"
	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/media"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Event kinds on the user stream.
const (
	KindViewers   = "live_viewers"   // room: audience count moved
	KindGuest     = "live_guest"     // viewer: you may publish (token)
	KindEnded     = "live_ended"     // host devices, guests, viewers: room closed
	KindDirectory = "live_directory" // Live-tab watchers: room upsert / remove
	KindHost      = "live_host"      // room: the host went quiet / came back
	KindChat      = "live_chat"      // room: one chat line
	KindStyle     = "live_style"     // room: the host repainted the banner tint
)

const (
	viewerTTL = 75 * time.Second  // no heartbeat → not counted
	hostGrace = 180 * time.Second // no host heartbeat → host_lost
	// hostQuiet: one missed host beat (they beat every 15 s). The picture has
	// already frozen for everyone watching, so this is when the room is told
	// it is the host's link that went, not theirs.
	hostQuiet = 25 * time.Second
	// hostAway: three missed host beats. The room stays open for the host to
	// come back, but a card nobody can watch leaves the listing now — a
	// killed app must not sit "live" on the front page for three minutes.
	hostAway = 45 * time.Second
	// camOffMax: video host camera off this long ends the room for everyone.
	// Audio mute does not; keep-open parked hosts are already off the seat.
	camOffMax     = 2 * time.Minute
	watcherTTL    = 90 * time.Second // directory subscription per list read
	sweepEvery    = 10 * time.Second
	flushEvery    = 20 * time.Second
	pushMinGap    = 2 * time.Second // per-room audience frames to the room
	dirMinGap     = 3 * time.Second // per-room audience frames to watchers
	maxUnique     = 200_000         // bounded distinct-viewer set per room
	maxWatchers   = 50_000          // directory fanout ceiling per process
	maxOpenRooms  = 20_000
	maxLiveLength = 12 * time.Hour

	// Who may watch. Friends = people the host follows: the host's own circle,
	// chosen by the host, checked against the follows table at the door.
	AudiencePublic  = "public"
	AudienceFriends = "friends"
	AudiencePrivate = "private"

	maxPasswordLen = 32
	// A new private room's password is exactly this many characters (runes).
	// Join keeps the looser maxPasswordLen so rooms opened before this rule still open.
	roomPasswordLen = 5
	// bcrypt cost 10 ≈ 60 ms per check; with the per-user attempt limiter
	// below, guessing a room password from a phone is not a strategy.
	passwordCost = 10

	maxChatRunes = 200
	// A chat line goes to the host, the stage, and this many viewers. Every
	// room we can hold on the SFU path is far below the cap; past it the map
	// order samples the audience, which is what a stadium-sized room needs —
	// one message must never be a hundred thousand sends on a request path.
	maxChatFanout = 5_000
	// Name/avatar of people who chat, per room, so a line is not a read.
	maxChatBriefs = 5_000
	maxPeoplePage = 100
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
	// Wallets pushes balances after a gift (nil: streams learn on next read).
	Wallets Wallets
	// Policy is the gift split (nil: 90 % to the receiver, first superadmin).
	Policy Policy
	// MediaBase prefixes relative catalog keys into URLs the app can load.
	MediaBase string
	// Levels places lifetime gifting on the sender / receiver ladders (nil:
	// nobody wears a level picture).
	Levels *levels.Resolver
	// Push tells followers a host went live (nil: no push).
	Push *push.Dispatcher
	// Time is the verified live-time ledger. Every room and seat write
	// shares a transaction with it; a live cannot exist without its time row.
	Time *livetime.Service
	// Rewards hears "something about this user's live changed" (nil: none).
	// Hints are fire-and-forget; the reward engine's own sweeper covers a
	// missed one. Nothing here is on the live-time write path.
	Rewards Rewards
	// Gifting is the gifting engine (eligibility, distribution, record).
	// nil: the legacy fixed split in SendGift stays in force.
	Gifting *gifting.Service
}

// Rewards is the narrow surface the room layer needs from the reward
// engine: a non-blocking hint and the gift-condition inputs for the gift
// transaction.
type Rewards interface {
	Hint(userID int64)
	// GiftTx returns the business day and dirty settings for a gift at
	// `now`; day.IsZero() means the engine is off.
	GiftTx(now time.Time) (day time.Time, mask int, debounce time.Duration)
}

// Service is the live use-case layer.
type Service struct {
	st    *store.Store
	hub   *live.Hub
	ids   func() int64
	rooms call.RoomTokens
	cfg   Config
	lt    *livetime.Service

	mu     sync.RWMutex
	open   map[int64]*room
	byHost map[int64]int64
	// hostLocks serialises Start / End per host so two taps cannot race
	// between the open-room lookup and the insert.
	hostLocks [64]sync.Mutex

	// closeRetry: room closes whose ledger transaction failed (DB blip).
	// Retried every sweep; the registry keeps their proofs meanwhile.
	cmu        sync.Mutex
	closeRetry map[int64]*pendingClose

	wmu      sync.RWMutex
	watchers map[int64]int64 // user → expiry unix ms

	// ghosts: console-granted accounts that watch without being counted,
	// listed or announced, and walk through friends/password doors. Loaded
	// once at boot, updated in-process by the console toggle — every check
	// is a map read, never a query. Tiny by nature (staff accounts).
	gmu    sync.RWMutex
	ghosts map[int64]struct{}

	// passTries bounds password attempts per viewer: a person mistypes a
	// few times a minute; a script does not get to try more.
	passTries *httpx.RateLimiter
	// chatTries is per person across rooms: fast enough to hold a
	// conversation, slow enough that one account cannot flood a broadcast.
	chatTries *httpx.RateLimiter
	// likeTries: hearts arrive batched (one call per ~second of tapping).
	likeTries *httpx.RateLimiter

	// gifts: cached catalog + per-sender limiter (see gifts.go).
	gifts *giftState
	// stickers: cached tray for chat stickers (see stickers.go).
	stickers  *stickerState
	wallets   Wallets
	policy    Policy
	mediaBase string
	levels    *levels.Resolver
	push      *push.Dispatcher
	rewards   Rewards
	gifting   *gifting.Service
	// pk: open battles and pending invites (see pk.go).
	pk *pkState
	// pkSink: optional reward engine hook — called when a PK round ends.
	// Set once at boot via SetPkSink; nil means the broadcast layer runs
	// standalone (no ranking / rewards).
	pkSink PkSink

	stop    chan struct{}
	stopped chan struct{}
	once    sync.Once
}

type presence struct {
	seen   int64 // unix ms
	joined int64 // unix ms, first join — orders the room's people list
	mode   string
	// ghost: here, but invisible — not counted, not in the roster, never
	// announced. What they DO (chat, gifts) shows like anyone else's.
	ghost bool
}

// rewardHint tells the reward engine to look at a user now. Non-blocking;
// nil-safe; never on the ledger transaction.
func (s *Service) rewardHint(users ...int64) {
	if s.rewards == nil {
		return
	}
	for _, u := range users {
		if u != 0 {
			s.rewards.Hint(u)
		}
	}
}

// pendingClose is a room end whose database half has not landed yet.
type pendingClose struct {
	room   *room
	reason string
	ended  time.Time
	stats  store.LiveRoomStats
	tries  int
}

type room struct {
	id       int64
	host     int64
	kind     string
	title    string
	name     string // SFU room
	started  time.Time
	clientID string // the host's go-live idempotency key
	coverURL string
	tint     string
	bgURL    string // audio-room photo backdrop; empty = wash. Under pmu.
	audience string // AudiencePublic | AudienceFriends | AudiencePrivate
	passHash string // bcrypt; set only for a private room
	hostInfo HostBrief
	// hostLevels moves when the host is gifted mid-broadcast; hostInfo itself
	// is read lock-free everywhere, so the moving part lives behind a pointer.
	hostLevels atomic.Pointer[levelPair]

	viewers  atomic.Int64 // len(present), mirrored for lock-free reads
	peak     atomic.Int64
	joins    atomic.Int64
	sfuSeats atomic.Int64
	hostSeen atomic.Int64 // unix ms
	// Gifts into the room so far: shown on every card, flushed with the counters.
	giftCoins atomic.Int64
	giftCount atomic.Int64
	// giftDiamonds: what receivers in this room were actually credited after
	// the split — the host's 💎 counter. In memory only (re-seeded from the
	// gift projections on reload); the persisted row keeps coins and count.
	giftDiamonds atomic.Int64
	quiet        atomic.Bool  // host missed a beat: the room is told the picture froze
	hidden       atomic.Bool  // host away: out of the listing until the next beat
	keepOpen     atomic.Bool  // host toggle: leave must not close this room
	pinned       atomic.Bool  // admin toggle: surface first in directory + console
	hostParked   atomic.Bool  // host has left with keepOpen; others may still join
	hostParkedAt atomic.Int64 // unix ms when parked; 0 = not parked
	parkNudgeAt  atomic.Int64 // unix ms of last "return to seat" nudge while parked
	keepRoles    atomic.Value // []int16 host roles cached for leave-limit; not on the hot path
	lastPush     atomic.Int64 // unix ms, host frame
	lastDir      atomic.Int64 // unix ms, directory frame
	dirty        atomic.Bool
	ended        atomic.Bool

	pmu     sync.Mutex
	present map[int64]*presence
	// ghostN: how many of present are ghosts, so the visible count is one
	// subtraction, never a scan (guarded by pmu like present itself).
	ghostN int
	unique map[int64]struct{}
	// guests: everyone on stage besides the host, by seat (see stage.go).
	guests map[int64]*seat
	// seats: audio-room seat count, host included. stageReq: viewers may ask
	// to co-host (video). pending: who asked, by the moment they did.
	seats    int
	stageReq bool
	// lockedSeats: bitmask of audio seats nobody may sit on (seat n = bit n).
	// Host or moderator sets it; sitting members are never ejected by a lock —
	// it holds the seat once they stand. Guarded by pmu.
	lockedSeats int64
	// guestCam: video co-hosts may publish their camera. Off by default and
	// after a restart (fail closed): the host turns it on per room.
	guestCam  bool
	hostMuted bool
	// hostCamOff: video host turned their own camera off. Audio ignores it.
	// Guarded by pmu like hostMuted.
	hostCamOff bool
	// hostCamOffAt: unix ms when the host camera went off; 0 = on. Used to
	// end the room after camOffMax. Independent of livetime freeze stamps.
	hostCamOffAt atomic.Int64
	// hostMediaOff: verified time is frozen (audio mute / video camera off).
	// Atomic so Heartbeat can read it without pmu.
	hostMediaOff   atomic.Bool
	hostMediaOffAt atomic.Int64 // unix ms when media went off; 0 = not off
	frozenVerified atomic.Int64 // HUD verified_ms while media is off
	frozenPaused   atomic.Int64 // HUD paused_ms at the freeze (mute gap added live)
	// likeLines: when each user last put a "sent a like" line in chat, so a
	// burst of hearts is one line per likeLineGap, not a flood. Bounded.
	likeLines map[int64]int64
	pending   map[int64]int64
	// hostCoins: coins gifted to the host in this room (their seat box).
	hostCoins atomic.Int64
	// hostDiamonds: diamonds the gift split actually credited to the host
	// here — what their seat box displays.
	hostDiamonds atomic.Int64
	// stageDue/lastStage: the coalescing stage frame (stage.go).
	stageDue  atomic.Bool
	lastStage atomic.Int64
	// pk: active battle shared with the opponent room (nil when idle).
	pk atomic.Pointer[pkBattle]

	// Name and avatar of everyone who has chatted here, so a line costs no
	// read. Bounded: past maxChatBriefs the next chatter pays one lookup.
	bmu    sync.Mutex
	briefs map[int64]Person

	// likes: hearts tapped in this room so far (every device shows the total).
	likes atomic.Int64
	// Moderation (moderation.go). mods is the host's moderator set, loaded
	// from the store on first need (unix ms expiry); muted is per room and
	// in memory only — a mute is minutes, a room is hours.
	mmu        sync.Mutex
	mods       map[int64]int64
	modsLoaded bool
	muted      map[int64]int64
	// banned: everyone shown the door in THIS broadcast — a block holds for
	// the rest of the session (until 0), a kick for two minutes. In memory
	// only, so it dies with the room and the host's next live starts clean;
	// the settings blocklist is the separate, deliberate standing door.
	banned map[int64]*sessionBan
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
	if d.Time == nil {
		panic("broadcast: Deps.Time is required")
	}
	return &Service{
		st: d.Store, hub: d.Hub, ids: d.IDs, rooms: d.Rooms, cfg: d.Config, lt: d.Time,
		open: make(map[int64]*room), byHost: make(map[int64]int64),
		closeRetry: map[int64]*pendingClose{},
		watchers:   make(map[int64]int64),
		ghosts:     make(map[int64]struct{}),
		passTries:  httpx.NewRateLimiter(10, 5, 200_000),
		chatTries:  httpx.NewRateLimiter(30, 6, 200_000),
		likeTries:  httpx.NewRateLimiter(120, 20, 200_000),
		gifts:      newGiftState(),
		stickers:   &stickerState{},
		wallets:    d.Wallets,
		policy:     d.Policy,
		mediaBase:  strings.TrimRight(d.MediaBase, "/"),
		levels:     d.Levels,
		push:       d.Push,
		rewards:    d.Rewards,
		gifting:    d.Gifting,
		pk:         newPkState(),
		stop:       make(chan struct{}), stopped: make(chan struct{}),
	}
}

// Run reloads open rooms from the store and starts the sweeper / flusher.
// Call once after New; Shutdown stops them.
func (s *Service) Run(ctx context.Context) {
	s.reload(ctx)
	s.loadGhosts(ctx)
	go s.loop()
}

// loadGhosts fills the in-memory ghost set at boot. On a failed read the set
// stays empty: ghosts simply behave as normal viewers until the next boot or
// console toggle — fail closed, no special access by accident.
func (s *Service) loadGhosts(ctx context.Context) {
	ids, err := s.st.GhostUserIDs(ctx)
	if err != nil {
		slog.Warn("live: ghost set load", "err", err)
		return
	}
	set := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	s.gmu.Lock()
	s.ghosts = set
	s.gmu.Unlock()
}

// SetGhost keeps the in-memory set in step when the console grants or
// revokes ghost mode. In-process, so it takes effect on the very next join.
func (s *Service) SetGhost(user int64, on bool) {
	s.gmu.Lock()
	if on {
		s.ghosts[user] = struct{}{}
	} else {
		delete(s.ghosts, user)
	}
	s.gmu.Unlock()
}

func (s *Service) isGhost(user int64) bool {
	s.gmu.RLock()
	_, ok := s.ghosts[user]
	s.gmu.RUnlock()
	return ok
}

// Time is the verified live-time ledger the rooms write to.
func (s *Service) Time() *livetime.Service { return s.lt }

// ─── views ───────────────────────────────────────────────────────────────────

// HostBrief is what a listing card and the viewer header need about the host.
type HostBrief struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Country   string `json:"country,omitempty"` // ISO-2
	Gender    string `json:"gender,omitempty"`  // "" | male | female | prefer_not
	// FrameURL/FrameMime: the avatar frame the host is wearing (key or
	// absolute; the client resolves keys like it does avatar_url).
	FrameURL  string `json:"frame_url,omitempty"`
	FrameMime string `json:"frame_mime,omitempty"`
	// BadgeURL/BadgeMime: the badge worn next to the name.
	BadgeURL  string `json:"badge_url,omitempty"`
	BadgeMime string `json:"badge_mime,omitempty"`
	// SenderLevel / ReceiverLevel: the gifting rungs reached (nil: none yet).
	SenderLevel   *levels.View `json:"sender_level,omitempty"`
	ReceiverLevel *levels.View `json:"receiver_level,omitempty"`
}

// levelPair is a host's current rungs, swapped atomically after a gift.
type levelPair struct {
	sender, receiver *levels.View
}

// hostBrief is the host as the room shows them right now: the stable brief
// plus whatever levels the latest gift moved.
func (r *room) hostBrief() HostBrief {
	h := r.hostInfo
	if lp := r.hostLevels.Load(); lp != nil {
		h.SenderLevel, h.ReceiverLevel = lp.sender, lp.receiver
	}
	return h
}

// RoomView is a live room as clients list and join it.
type RoomView struct {
	ID       string    `json:"id"`
	HostID   string    `json:"host_id"`
	Host     HostBrief `json:"host"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	CoverURL string    `json:"cover_url,omitempty"`
	Tint     string    `json:"tint,omitempty"`
	// BgURL: audio-room photo backdrop; empty means the tinted wash.
	BgURL           string `json:"bg_url,omitempty"`
	StartedAt       string `json:"started_at"`
	StartedAtMs     int64  `json:"started_at_ms"`
	DurationSeconds int64  `json:"duration_seconds"`
	Viewers         int64  `json:"viewers"`
	PeakViewers     int64  `json:"peak_viewers"`
	Guests          int    `json:"guests"`
	Live            bool   `json:"live"`
	// Audience: public | friends | private. Friends rooms are listed only to
	// the people the host follows; the door checks the same thing.
	Audience string `json:"audience"`
	// Locked: joining needs the host's password (the card shows a lock; the
	// tap opens a prompt). The password itself never leaves the server.
	Locked bool `json:"locked"`
	// HostAway: the host has missed a heartbeat, so the picture everyone is
	// watching is frozen on their side. Carried on the view as well as the
	// live_host event, so someone who joins mid-gap is told the same thing.
	HostAway bool `json:"host_away"`
	// GiftCoins: coins gifted into this room so far.
	GiftCoins int64 `json:"gift_coins"`
	// GiftDiamonds: what receivers here were credited after the split — the
	// 💎 pill. Never the coin total: a 70% policy must read 70, not 100.
	GiftDiamonds int64 `json:"gift_diamonds"`
	// Seats: audio seat count, host included (0 on video). Requests: viewers
	// may ask to co-host. The stage itself rides live_stage and Stage().
	Seats    int  `json:"seats"`
	Requests bool `json:"requests"`
	// Pk: active battle (nil when this room is not fighting). Listing cards
	// use it for the PK category; the room stream carries live_pk updates.
	Pk *PkView `json:"pk,omitempty"`
	// KeepOpen: the host (allowed role) asked the room to stay live if they leave.
	KeepOpen bool `json:"keep_open,omitempty"`
	// HostParked: the host has left with KeepOpen; the room is still joinable.
	HostParked bool `json:"host_parked,omitempty"`
	// Pinned: an admin surfaced this broadcast — it sorts first in the live
	// directory (app discovery) and the console listing. Additive field; older
	// clients ignore it. Clears when the broadcast ends.
	Pinned bool `json:"pinned,omitempty"`
}

// Person is somebody in the room: the host, a guest on stage, or a viewer.
type Person struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	// FrameURL/FrameMime: the avatar frame this person is wearing, so every
	// surface a person appears on (roster, chat, gift banner) draws the ring.
	FrameURL  string `json:"frame_url,omitempty"`
	FrameMime string `json:"frame_mime,omitempty"`
	// BadgeURL/BadgeMime: the badge worn next to the name, same contract.
	BadgeURL  string `json:"badge_url,omitempty"`
	BadgeMime string `json:"badge_mime,omitempty"`
	// SenderLevel / ReceiverLevel: the gifting rungs reached (nil: none yet).
	// The picture sits next to the name on every surface the person appears.
	SenderLevel   *levels.View `json:"sender_level,omitempty"`
	ReceiverLevel *levels.View `json:"receiver_level,omitempty"`
	// Country: the person's ISO-3166 alpha-2, so a card can draw a flag next
	// to the name (users.country, the same source the host brief reads).
	// Additive and optional: older clients ignore it, an empty value is simply
	// no flag — never a placeholder.
	Country string `json:"country,omitempty"`
	// Gender: "" | male | female | prefer_not. Empty / prefer_not draw nothing
	// on the live user sheet next to the flag.
	Gender string `json:"gender,omitempty"`
	// Role: host | guest | viewer.
	Role       string `json:"role"`
	JoinedAtMs int64  `json:"joined_at_ms,omitempty"`
	// Mod: one of the host's moderators (moderation.go); drawn as a badge.
	Mod bool `json:"mod,omitempty"`
}

// People is the room's roster page: who is here, and how many in total.
type People struct {
	Items   []Person `json:"items"`
	Viewers int64    `json:"viewers"`
}

// ChatLine is one line of room chat. Chat is ephemeral: it is fanned out to
// the people in the room and never stored, so a broadcast costs no writes.
type ChatLine struct {
	ID     string `json:"id"`
	RoomID string `json:"room_id"`
	// ClientID echoes the sender's own id so their optimistic bubble settles
	// instead of showing twice.
	ClientID string `json:"client_id,omitempty"`
	User     Person `json:"user"`
	Text     string `json:"text"`
	// Sticker: the line is a picture from the tray (Text may be empty).
	Sticker *StickerView `json:"sticker,omitempty"`
	// To: who the line is aimed at ("@name" above the sticker); nil = the room.
	To *Person `json:"to,omitempty"`
	// Event marks a system line the device words itself ("like": the user
	// sent hearts). Empty for a typed line.
	Event string `json:"event,omitempty"`
	// WelcomeBanner is the absolute URL of the admin join-toast frame when
	// Event is "enter" and the dashboard banner is active. Empty = plain
	// strip. Older apps ignore the field.
	WelcomeBanner string `json:"welcome_banner,omitempty"`
	AtMs          int64  `json:"at_ms"`
}

// ChatInput is one line as the app posts it: text, a sticker, or both,
// optionally aimed at one person in the room.
type ChatInput struct {
	Text      string
	ClientID  string
	StickerID int64 // 0 = plain text
	ToUserID  int64 // 0 = the room
}

// Summary is the host's end card and the row's final numbers.
type Summary struct {
	RoomID          string `json:"room_id"`
	DurationSeconds int    `json:"duration_seconds"`
	PeakViewers     int    `json:"peak_viewers"`
	TotalJoins      int    `json:"total_joins"`
	UniqueViewers   int    `json:"unique_viewers"`
	GiftCoins       int64  `json:"gift_coins"`
	GiftDiamonds    int64  `json:"gift_diamonds"`
	GiftCount       int    `json:"gift_count"`
	Reason          string `json:"reason"`
	// VerifiedMs is the ledger's number for this room: what the host is
	// credited. PausedMs is silence inside the room that was not counted.
	// DurationSeconds above is wall time (start → end) and may be larger.
	VerifiedMs int64 `json:"verified_ms"`
	PausedMs   int64 `json:"paused_ms"`
	// TodayMs is the host's accounting-day total after this room.
	TodayMs int64 `json:"today_ms"`
}

// TimeView is the verified-time HUD contract carried on start / heartbeat.
type TimeView struct {
	VerifiedMs int64 `json:"verified_ms"`
	Counting   bool  `json:"counting"`
	PausedMs   int64 `json:"paused_ms"`
	SegmentNo  int   `json:"segment_no"`
	// ServerNowMs lets the device render smoothly between acks without ever
	// trusting its own clock for the number.
	ServerNowMs      int64 `json:"server_now_ms"`
	AllowanceSeconds int   `json:"allowance_seconds"`
	// PauseReason: why counting is false — "mic" (audio muted), "camera"
	// (video camera off). Empty when counting, reconnecting, or parked.
	PauseReason string `json:"pause_reason,omitempty"`
}

// StartResult is the host's publish door.
type StartResult struct {
	Room StartRoom     `json:"room"`
	SFU  call.RoomJoin `json:"sfu"`
	HLS  string        `json:"hls_url,omitempty"`
	// ReconnectGraceSeconds is how long the host may be dark before the room
	// is ended as host_lost; the client keeps rejoining inside it.
	ReconnectGraceSeconds int `json:"reconnect_grace_seconds"`
	HeartbeatSeconds      int `json:"heartbeat_seconds"`
	// Stage: the seats as they open (the host alone on seat 0).
	Stage StageView `json:"stage"`
	// Time: the HUD starts from the ledger's zero, not the device clock.
	Time TimeView `json:"time"`
	// Resumed: the same go-live was already open (same client_id) and the
	// existing room is returned instead of a new one.
	Resumed bool `json:"resumed,omitempty"`
	// KeepOpenAllowed: this host's roles include a dashboard keep-open role.
	KeepOpenAllowed bool `json:"keep_open_allowed,omitempty"`
	// KeepOpenRoleIDs: the dashboard list, so the three-dot toggle can settle
	// without a second round-trip when memberships are already on the session.
	KeepOpenRoleIDs []int16 `json:"keep_open_role_ids,omitempty"`
}

// StartRoom is RoomView plus the previous room this start replaced, if any.
type StartRoom struct {
	RoomView
	Replaced string `json:"replaced_room_id,omitempty"`
}

// JoinResult is one viewer's door: an SFU seat or the CDN manifest.
type JoinResult struct {
	Room RoomView       `json:"room"`
	Mode string         `json:"mode"` // sfu | hls
	SFU  *call.RoomJoin `json:"sfu,omitempty"`
	HLS  string         `json:"hls_url,omitempty"`
	// ReconnectGraceSeconds keeps viewers' "Reconnecting…" in step with the host.
	ReconnectGraceSeconds int `json:"reconnect_grace_seconds"`
	HeartbeatSeconds      int `json:"heartbeat_seconds"`
	// Stage: who is up right now, so the seats draw with the first frame.
	Stage StageView `json:"stage"`
	// Mod: the joiner is one of the host's moderators — their tools show at once.
	Mod bool `json:"mod,omitempty"`
	// Likes: hearts tapped in this room so far.
	Likes int64 `json:"likes"`
}

// Heartbeat is the keepalive answer: the room as it is now.
type Heartbeat struct {
	Room RoomView `json:"room"`
	Live bool     `json:"live"`
	// Time: for the host and co-hosts, the ledger's running figure (nil for
	// viewers). The device HUD shows this and only this.
	Time *TimeView `json:"time,omitempty"`
	// KeepOpenRoleIDs rides on the host's heartbeat so a dashboard role-list
	// change shows or hides the three-dot toggle without a client restart.
	KeepOpenRoleIDs []int16 `json:"keep_open_role_ids,omitempty"`
	// Reason: why Live is false when this beat closed the room (camera_off).
	// Empty when the room is live, or when it was already gone.
	Reason string `json:"reason,omitempty"`
}

// StartInput is the host's go-live form.
type StartInput struct {
	Kind     string
	Title    string
	CoverURL string
	Tint     string
	// ClientID is the device's idempotency key for this go-live: a retry of
	// the same tap returns the same room instead of restarting.
	ClientID string
	// Audience: public (default) | friends | private.
	Audience string
	// Password is required for a private room; viewers must present it to join.
	Password string
	// Seats: audio room seat count, host included (2..45; 0 = default).
	Seats int
	// Requests: video room — may viewers ask to co-host? nil = yes.
	Requests *bool
}

// ─── host ────────────────────────────────────────────────────────────────────

// Start opens a room for host. A host who is already live (a previous room
// whose End never arrived) gets a fresh room and the stale one is closed, so
// "I went live but I am not in the list" cannot happen.
func (s *Service) Start(ctx context.Context, host int64, in StartInput) (StartResult, error) {
	if s.rooms == nil {
		// Operator problem, not a network one: say so, or every host is told
		// to "check your connection" for a server that has no SFU configured.
		return StartResult{}, httpx.E(http.StatusServiceUnavailable, "live_unavailable",
			"Live streaming is not enabled on this server yet.")
	}
	if reason, until, banned, err := s.st.ActiveBanOfType(ctx, store.BanGoLive, host); err != nil {
		return StartResult{}, mapErr(err)
	} else if banned {
		return StartResult{}, httpx.E(http.StatusForbidden, "live_go_restricted",
			store.RestrictionMessage("going live", reason, until))
	}
	if in.Kind != "audio" && in.Kind != "video" {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_kind", "Live kind must be audio or video.")
	}
	title := strings.TrimSpace(in.Title)
	if len(title) > 120 {
		title = title[:120]
	}
	tint := sanitizeTint(in.Tint)
	// Only a cover this host uploaded (PUT /v1/live/cover) may sit on the card.
	cover := strings.TrimSpace(in.CoverURL)
	if cover != "" && !media.OwnsLiveCover(host, cover) {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_cover", "Pick the cover again.")
	}
	audience := strings.ToLower(strings.TrimSpace(in.Audience))
	if audience == "" {
		audience = AudiencePublic
	}
	if audience != AudiencePublic && audience != AudienceFriends && audience != AudiencePrivate {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_audience", "Audience must be public, friends or private.")
	}
	password := strings.TrimSpace(in.Password)
	if audience != AudiencePrivate {
		password = "" // a password only means something on a private room
	}
	if len(password) > maxPasswordLen {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_password", "Password must be 32 characters or fewer.")
	}
	if audience == AudiencePrivate && password == "" {
		return StartResult{}, httpx.E(http.StatusBadRequest, "password_required", "Set a password for a private live.")
	}
	if audience == AudiencePrivate && utf8.RuneCountInString(password) != roomPasswordLen {
		return StartResult{}, httpx.E(http.StatusBadRequest, "invalid_password", "Password must be exactly 5 characters.")
	}
	var passHash string
	if password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
		if err != nil {
			return StartResult{}, errUnavailable()
		}
		passHash = string(h)
	}

	clientID := strings.TrimSpace(in.ClientID)
	if len(clientID) > 64 {
		clientID = clientID[:64]
	}

	// One start at a time per host: the open-room check and the insert
	// below are one critical section, so two taps cannot both open a room.
	lock := &s.hostLocks[uint64(host)%uint64(len(s.hostLocks))]
	lock.Lock()
	defer lock.Unlock()

	var replaced string
	if prev := s.roomByHost(host); prev != nil {
		if !prev.ended.Load() && ((clientID != "" && prev.clientID == clientID) || prev.keepOpen.Load()) {
			// Same go-live retried, or the host coming back to a room they
			// left open: reclaim it. Closing a parked room would kick every
			// viewer still inside.
			return s.resumeStart(ctx, prev)
		}
		replaced = id64(prev.id)
		s.close(prev, "host_restarted")
	}
	// Always clear a DB-open room for this host before opening a new one.
	// close() may have forgotten an in-memory room whose end write failed;
	// without this the unique one-open-room index (or a stuck live_time_open
	// row) makes every later Start return live_unavailable / already_live.
	if openID, _, _, err := s.st.OpenLiveRoomOfHost(ctx, host); err != nil {
		return StartResult{}, mapErr(err)
	} else if openID != 0 {
		if replaced == "" {
			replaced = id64(openID)
		}
		if err := s.clearHostOpenRoom(ctx, host, openID); err != nil {
			slog.Error("live: clear open room before start", "host", host, "room", openID, "err", err)
			return StartResult{}, errUnavailable()
		}
	}
	s.mu.RLock()
	n := len(s.open)
	s.mu.RUnlock()
	if n >= maxOpenRooms {
		return StartResult{}, errUnavailable()
	}

	brief, err := s.hostBrief(ctx, host)
	if err != nil {
		return StartResult{}, mapErr(err)
	}
	now := time.Now()
	r := newRoom(s.ids(), host, in.Kind, title, now, cover, tint, brief)
	r.audience = audience
	r.passHash = passHash
	r.clientID = clientID
	r.hostSeen.Store(now.UnixMilli())
	if in.Kind == "audio" {
		if in.Seats >= 2 && in.Seats <= maxAudioSeats {
			r.seats = in.Seats
		}
	} else {
		r.seats = 0
	}
	if in.Requests != nil {
		r.stageReq = *in.Requests
	}

	// The room row and the host's time row commit together. The ledger owns
	// the transaction; the unique one-open-room index is the last arbiter.
	opened, err := s.lt.Open(ctx, livetime.OpenInput{
		UserID: host, RoomID: r.id, Role: livetime.RoleHost, Kind: in.Kind, RoomStart: now, Now: now,
		RequestID: clientID,
	}, func(ctx context.Context, db store.DB) error {
		return s.st.InsertLiveRoomTx(ctx, db, store.LiveRoom{
			ID: r.id, HostID: host, Kind: in.Kind, Title: title, StartedAt: now, CoverURL: cover, Tint: tint,
			Audience: audience, PasswordHash: passHash, Seats: r.seats, StageRequests: r.stageReq,
		}, clientID)
	})
	if err != nil {
		if livetime.IsUniqueOpenRoom(err) {
			return StartResult{}, httpx.E(http.StatusConflict, "already_live", "You already have a live open. End it first.")
		}
		if livetime.IsConflict(err) {
			return StartResult{}, err
		}
		slog.Error("live: open room", "err", err)
		return StartResult{}, mapErr(err)
	}
	if opened.Replayed {
		// The ledger says this host already holds this very segment: only
		// possible if the registry and the DB disagree. Fail closed.
		slog.Error("live: start replayed an open segment", "host", host, "room", r.id)
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(host), Name: "host", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: host token", "err", err)
		r.ended.Store(true)
		s.endRow(r, "failed")
		return StartResult{}, errUnavailable()
	}

	s.mu.Lock()
	s.open[r.id] = r
	s.byHost[host] = r.id
	s.mu.Unlock()
	s.rewardHint(host)

	// A host wearing an entrance effect opens the room with it: the same
	// frame a viewer's arrival produces, so the host sees their own entrance
	// and so does anyone already inside a replaced room's first seconds. Off
	// the start path — opening never waits on the sparkle.
	go s.announceEntrance(r, host)

	view := s.view(r)
	s.directory("upsert", view)
	keepRoles := s.keepOpenRoleIDs()
	if replaced == "" && audience == AudiencePublic {
		name := brief.FullName
		if name == "" {
			name = "@" + brief.Username
		}
		body := "Tap to watch now"
		if title != "" {
			body = title
		}
		s.push.NotifyFollowersLive(host, push.Note{
			Title: name + " is live", Body: body, Dest: "live",
			Params: map[string]string{"room_id": id64(r.id), "host_id": id64(host)},
			Tag:    "live" + id64(host),
		})
	}
	return StartResult{
		Room:                  StartRoom{RoomView: view, Replaced: replaced},
		SFU:                   call.RoomJoin{URL: url, Token: token, Room: r.name},
		HLS:                   s.hls(r),
		ReconnectGraceSeconds: int(hostGrace / time.Second),
		HeartbeatSeconds:      15,
		Stage:                 s.stageView(ctx, r),
		Time:                  s.timeView(host, r.id, now),
		KeepOpenAllowed:       roleOverlap(s.rememberKeepRoles(ctx, r), keepRoles),
		KeepOpenRoleIDs:       keepRoles,
	}, nil
}

// resumeStart answers a retried go-live with the room already open.
func (s *Service) resumeStart(ctx context.Context, r *room) (StartResult, error) {
	if err := s.resumeParkedHost(ctx, r); err != nil {
		return StartResult{}, err
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(r.host), Name: "host", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		return StartResult{}, errUnavailable()
	}
	now := time.Now()
	return StartResult{
		Room:                  StartRoom{RoomView: s.view(r)},
		SFU:                   call.RoomJoin{URL: url, Token: token, Room: r.name},
		HLS:                   s.hls(r),
		ReconnectGraceSeconds: int(hostGrace / time.Second),
		HeartbeatSeconds:      15,
		Stage:                 s.stageView(ctx, r),
		Time:                  s.timeView(r.host, r.id, now),
		Resumed:               true,
		KeepOpenAllowed:       s.HostMayKeepOpen(ctx, r.host),
		KeepOpenRoleIDs:       s.keepOpenRoleIDs(),
	}, nil
}

// timeView is the HUD figure for one participant in one room.
func (s *Service) timeView(user, roomID int64, now time.Time) TimeView {
	r := s.get(roomID)
	role := livetime.RoleHost
	if r != nil && r.host != user {
		role = livetime.RoleCohost
	}
	allow := int(s.lt.Allowance(role) / time.Second)
	if r != nil && user == r.host && r.hostMediaOff.Load() {
		extra := int64(0)
		if offAt := r.hostMediaOffAt.Load(); offAt > 0 {
			extra = now.UnixMilli() - offAt
			if extra < 0 {
				extra = 0
			}
		}
		reason := "mic"
		if r.kind == "video" {
			reason = "camera"
		}
		return TimeView{
			VerifiedMs: r.frozenVerified.Load(), Counting: false, PausedMs: r.frozenPaused.Load() + extra,
			ServerNowMs: now.UnixMilli(), AllowanceSeconds: allow, PauseReason: reason,
		}
	}
	run := s.lt.Running(user, roomID, now)
	return TimeView{
		VerifiedMs: run.VerifiedMs, Counting: run.Counting, PausedMs: run.PausedMs, SegmentNo: run.SegmentNo,
		ServerNowMs: now.UnixMilli(), AllowanceSeconds: allow,
	}
}

// End closes the host's room and returns the summary. Idempotent: a second
// End answers with the stored numbers.
func (s *Service) End(ctx context.Context, host, roomID int64, reason string) (Summary, error) {
	lock := &s.hostLocks[uint64(host)%uint64(len(s.hostLocks))]
	lock.Lock()
	defer lock.Unlock()
	r := s.get(roomID)
	if r == nil {
		d, err := s.st.LiveRoomDuration(ctx, roomID)
		if err != nil {
			d = 0
		}
		sum := Summary{RoomID: id64(roomID), DurationSeconds: d, Reason: "ended"}
		if ms, paused, _, err := s.st.LiveTimeClosedInRoom(ctx, roomID, host, time.Time{}); err == nil {
			sum.VerifiedMs, sum.PausedMs = ms, paused
		}
		if un, err := s.lt.UserNow(ctx, host, time.Now()); err == nil {
			sum.TodayMs = un.TodayMs
		}
		return sum, nil
	}
	if r.host != host {
		return Summary{}, httpx.E(http.StatusForbidden, "not_host", "Only the host can end this live.")
	}
	reason = firstNonEmpty(reason, "host_ended")
	sum := s.close(r, reason)
	if un, err := s.lt.UserNow(ctx, host, time.Now()); err == nil {
		sum.TodayMs = un.TodayMs
	}
	return sum, nil
}

// EndByHost closes whatever room this host is currently running (admin restrict).
func (s *Service) EndByHost(_ context.Context, host int64, reason string) {
	r := s.roomByHost(host)
	if r == nil {
		return
	}
	s.close(r, firstNonEmpty(reason, "live_restricted"))
}

// EvictViewerEverywhere kicks a viewer out of every open room (join restriction).
func (s *Service) EvictViewerEverywhere(user int64, reason string) {
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()
	for _, r := range rooms {
		if r.host == user {
			continue
		}
		s.evict(r, user, reason, 0)
	}
}

// Heartbeat is the host's or a viewer's keepalive. It answers with the live
// room state, so the viewer count and "still live?" ride on a request the
// client must make anyway — no separate polling.
func (s *Service) Heartbeat(user, roomID int64, mode string, muted, cameraOff *bool) Heartbeat {
	r := s.get(roomID)
	if r == nil {
		return Heartbeat{Room: RoomView{ID: id64(roomID), Live: false}, Live: false}
	}
	at := time.Now()
	now := at.UnixMilli()
	var tv *TimeView
	hosting := user == r.host && !r.hostParked.Load()
	if hosting {
		r.hostSeen.Store(now)
		r.dirty.Store(true)
		if muted != nil || cameraOff != nil {
			r.pmu.Lock()
			if muted != nil {
				r.hostMuted = *muted
			}
			if cameraOff != nil && r.kind == "video" {
				r.applyHostCam(*cameraOff, now)
			}
			r.pmu.Unlock()
			s.syncHostMediaTime(r)
		}
		if s.endIfCameraOffTooLong(r, now) {
			return Heartbeat{Room: s.view(r), Live: false, Reason: livetime.ReasonCameraOff}
		}
		if !r.hostMediaOff.Load() {
			run := s.lt.Beat(user, r.id, at)
			if !run.Known {
				s.ensureHostTimeOpen(r, at)
				s.lt.Beat(user, r.id, at)
			}
		}
		view := s.timeView(user, r.id, at)
		tv = &view
		// Back from a gap: tell the room the picture is coming back before
		// anything else, then relist if the gap was long enough to delist.
		if r.quiet.CompareAndSwap(true, false) && !r.ended.Load() {
			s.hostState(r, false)
		}
		if r.hidden.CompareAndSwap(true, false) && !r.ended.Load() {
			s.directory("upsert", s.view(r))
		}
	} else {
		r.pmu.Lock()
		if p, ok := r.present[user]; ok {
			p.seen = now
			if mode != "" {
				p.mode = mode
			}
		} else {
			// Presence expired (long background) and the player is still up:
			// count them again without a second join.
			r.present[user] = &presence{seen: now, joined: now, mode: mode}
			r.viewers.Store(int64(len(r.present)))
		}
		_, onStage := r.guests[user]
		r.pmu.Unlock()
		// A parked host sitting as a guest must not Beat the host ledger —
		// that would credit host time while they are in as other.
		if onStage && user != r.host {
			run := s.lt.Beat(user, r.id, at)
			tv = &TimeView{
				VerifiedMs: run.VerifiedMs, Counting: run.Counting, PausedMs: run.PausedMs, SegmentNo: run.SegmentNo,
				ServerNowMs: now, AllowanceSeconds: int(s.lt.Allowance(livetime.RoleCohost) / time.Second),
			}
		}
	}
	hb := Heartbeat{Room: s.view(r), Live: !r.ended.Load(), Time: tv}
	if user == r.host {
		hb.KeepOpenRoleIDs = s.keepOpenRoleIDs()
	}
	return hb
}

// Guest lets host pull a viewer on stage: they receive a publish token on
// their stream and join the SFU as a publisher. An invite is an accept
// without a request (stage.go).
func (s *Service) Guest(ctx context.Context, host, roomID, user int64) error {
	return s.AcceptStage(ctx, host, roomID, user)
}

// ─── viewer ──────────────────────────────────────────────────────────────────

// Join hands viewer a door. SFU while seats last, HLS after. Rejoining is
// idempotent for presence (one person is one viewer however many times their
// player restarts) but counts as a join for the total.
func (s *Service) Join(ctx context.Context, viewer, roomID int64, password string, reconnectGrace time.Duration) (JoinResult, error) {
	r := s.get(roomID)
	if r == nil {
		return JoinResult{}, errGone()
	}
	// A ghost (console-granted) walks through the friends and password doors
	// and is never counted, listed or announced. Blocks and bans still hold:
	// moderation outranks invisibility. Normal viewers take the same path as
	// always — ghost is one map read, not a query.
	ghost := viewer != r.host && s.isGhost(viewer)
	if viewer != r.host {
		blocked, err := s.st.Blocked(ctx, r.host, viewer)
		if err != nil {
			return JoinResult{}, mapErr(err)
		}
		if blocked {
			return JoinResult{}, httpx.E(http.StatusForbidden, "blocked", "You cannot watch this live.")
		}
		if reason, until, banned, err := s.st.ActiveBanOfType(ctx, store.BanJoinLive, viewer); err != nil {
			return JoinResult{}, mapErr(err)
		} else if banned {
			return JoinResult{}, httpx.E(http.StatusForbidden, "live_join_restricted",
				store.RestrictionMessage("joining lives", reason, until))
		}
		// Bans written by older builds or lifted from the settings list may
		// still sit in the store; they lapse by their own clock.
		if until, err := s.st.LiveBanUntil(ctx, r.host, viewer); err != nil {
			return JoinResult{}, mapErr(err)
		} else if !until.IsZero() {
			return JoinResult{}, httpx.E(http.StatusForbidden, "live_banned", banMessage(until))
		}
		// Shown the door in THIS broadcast: a block holds for the rest of
		// the session, a kick for its two minutes. The room's own memory —
		// the moment this live ends, the door opens by itself.
		if until, out := r.bannedNow(viewer); out {
			if until > 0 {
				return JoinResult{}, httpx.E(http.StatusForbidden, "live_banned", banMessage(time.UnixMilli(until)))
			}
			return JoinResult{}, httpx.E(http.StatusForbidden, "live_banned",
				"You were removed from this live. You can join again when the host starts a new one.")
		}
		// Friends room: only people the host follows. Guests the host pulled
		// on stage, viewers already inside (a player restart) and ghosts
		// walk through.
		if r.audience == AudienceFriends && !ghost && !r.isInside(viewer) {
			ok, err := s.st.FollowingFlags(ctx, r.host, []int64{viewer})
			if err != nil {
				return JoinResult{}, mapErr(err)
			}
			if !ok[viewer] {
				return JoinResult{}, httpx.E(http.StatusForbidden, "friends_only", "This live is for the host's friends only.")
			}
		}
		// Private room: the door needs the password — unless a ghost knocks.
		if r.passHash != "" && !ghost && !r.isInside(viewer) {
			if password == "" {
				return JoinResult{}, httpx.E(http.StatusForbidden, "password_required", "This live is private. Enter the password to join.")
			}
			if !s.passTries.Allow(id64(viewer)) {
				return JoinResult{}, httpx.E(http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Please wait a moment.")
			}
			if len(password) > maxPasswordLen || bcrypt.CompareHashAndPassword([]byte(r.passHash), []byte(password)) != nil {
				return JoinResult{}, httpx.E(http.StatusForbidden, "wrong_password", "That password is not correct.")
			}
		}
	}

	res := JoinResult{ReconnectGraceSeconds: int(reconnectGrace / time.Second), HeartbeatSeconds: 20}
	now := time.Now().UnixMilli()

	// Door first, so a failed token never leaves a phantom in the count.
	if s.rooms != nil && r.sfuSeats.Load() < int64(s.cfg.SFUViewers) {
		token, url, err := s.rooms.Token(call.RoomGrant{
			Room: r.name, Identity: id64(viewer), Name: "viewer", Publish: false, Subscribe: true,
		}, s.cfg.TokenTTL)
		if err == nil {
			res.Mode = "sfu"
			res.SFU = &call.RoomJoin{URL: url, Token: token, Room: r.name}
		} else {
			slog.Error("live: viewer token", "err", err)
		}
	}
	if res.Mode == "" {
		if hls := s.hls(r); hls != "" {
			res.Mode = "hls"
			res.HLS = hls
		} else {
			return JoinResult{}, errUnavailable()
		}
	}

	asViewer := viewer != r.host || r.hostParked.Load()
	if asViewer {
		r.pmu.Lock()
		prev, was := r.present[viewer]
		if was && prev.mode == "sfu" {
			r.sfuSeats.Add(-1) // seat re-issued below
		}
		// The ghost ledger: a re-join carries the flag's current state, so a
		// grant or revoke mid-watch settles on the next join.
		if was && prev.ghost {
			r.ghostN--
		}
		if ghost {
			r.ghostN++
		}
		joined := now
		if was && prev.joined > 0 {
			joined = prev.joined // a player restart is not a new arrival
		}
		r.present[viewer] = &presence{seen: now, joined: joined, mode: res.Mode, ghost: ghost}
		if res.Mode == "sfu" {
			r.sfuSeats.Add(1)
		}
		if !ghost && len(r.unique) < maxUnique {
			r.unique[viewer] = struct{}{}
		}
		n := int64(len(r.present) - r.ghostN)
		r.pmu.Unlock()
		r.viewers.Store(n)
		// A ghost moves nothing visible: no join tick, no peak, no count
		// frame, no entrance, no chat line. Everyone else: as always.
		if !ghost && viewer != r.host {
			r.joins.Add(1)
			r.dirty.Store(true)
			for {
				p := r.peak.Load()
				if n <= p || r.peak.CompareAndSwap(p, n) {
					break
				}
			}
			s.pushViewers(r, false)
			// A first arrival wearing an entrance effect walks in with it: one
			// bounded event to the room, played by every device for a few seconds.
			// A player restart is not an entrance. Off the join path — the door
			// never waits on the effect, and a failed read costs only the sparkle.
			if !was {
				go s.announceEntrance(r, viewer)
				// Every first arrival also writes a chat line — their name and
				// badges like any typed line; the device words "has entered".
				go s.eventLine(r, viewer, "enter")
			}
		} else if viewer == r.host {
			s.pushViewers(r, false)
		}
	}
	res.Room = s.view(r)
	res.Stage = s.stageView(ctx, r)
	res.Likes = r.likes.Load()
	if viewer != r.host {
		res.Mod = s.isMod(ctx, r, viewer)
	}
	return res, nil
}

// KindEnter is one person walking into the room with an entrance effect.
const KindEnter = "live_enter"

// entranceDefaultMs is how long an entrance holds the room when the store
// item does not set its own duration.
const entranceDefaultMs = 5_000

// announceEntrance tells the room that someone with an active entrance effect
// just walked in (or, for the host, just opened the room). Quiet joins (no
// effect) send nothing. The frame carries everything the overlay needs: the
// asset, how long to hold it (the item's own duration, five seconds when
// unset) and the item's sound, played to everyone while it shows.
func (s *Service) announceEntrance(r *room, viewer int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	worn, err := s.st.ActiveItems(ctx, []int64{viewer})
	if err != nil {
		return
	}
	e, ok := worn[viewer]["entrance"]
	if !ok || e.AssetKey == "" {
		return
	}
	person, err := s.personOf(ctx, r, viewer)
	if err != nil {
		return
	}
	hold := e.DurationMs
	if hold <= 0 {
		hold = entranceDefaultMs
	}
	now := time.Now().UnixMilli()
	s.fanoutRoom(r, live.Event{Kind: KindEnter, Rev: now, Data: map[string]any{
		"room_id":       id64(r.id),
		"user":          person,
		"entrance_url":  s.mediaURL(e.AssetKey),
		"entrance_mime": e.AssetMime,
		"duration_ms":   hold,
		"sound_url":     s.mediaURL(e.SoundKey),
		"sound_mime":    e.SoundMime,
		"at_ms":         now,
	}}, 0)
}

// KindGameWin is one player's game win, told to every open room: a short
// centered strip on each screen, the same spirit as an entrance.
const KindGameWin = "live_game_win"

// AnnounceGameWin tells every open live room that user just won amount coins
// in game. Fire-and-forget off the game credit path — the credit never waits
// on it — and one publish per room (the room stream fans it to the audience),
// so the cost scales with open rooms, not with viewers. Devices in those rooms
// show the strip to everyone, including the winner if they are watching a LIVE.
//
// When Settings → Branding has an active game-win banner, the frame URL rides
// on the event so every device can slide the styled strip (same shape as
// welcome / lucky). Older apps ignore the field and keep the plain chip.
func (s *Service) AnnounceGameWin(user, amount int64, game, imageURL string) {
	if user == 0 || amount <= 0 {
		return
	}
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()
	if len(rooms) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	authors, err := s.st.AuthorsByIDs(ctx, []int64{user})
	if err != nil {
		return
	}
	a, ok := authors[user]
	if !ok {
		return
	}
	person := s.personFrom(ctx, user, a)
	now := time.Now().UnixMilli()
	banner := s.gameWinBannerURL()
	showName := true
	if s.policy != nil {
		showName = s.policy.Bool(KeyGameWinShowName, true)
	}
	// Which sprites an SVGA frame composites the winner's photo and the game's
	// picture into. Only meaningful alongside a frame, so they ride with it.
	avatarSlot, gameSlot := "", ""
	if banner != "" && s.policy != nil {
		avatarSlot = strings.TrimSpace(s.policy.String(KeyGameWinAvatarKey, ""))
		gameSlot = strings.TrimSpace(s.policy.String(KeyGameWinGameKey, ""))
	}
	imageURL = strings.TrimSpace(imageURL)
	for _, r := range rooms {
		payload := map[string]any{
			"room_id":         id64(r.id),
			"user":            person,
			"amount":          amount,
			"game":            game,
			"at_ms":           now,
			"show_game_name":  showName,
			"show_game_image": imageURL != "",
		}
		if banner != "" {
			payload["game_win_banner"] = banner
		}
		if avatarSlot != "" {
			payload["game_win_avatar_key"] = avatarSlot
		}
		if gameSlot != "" {
			payload["game_win_game_key"] = gameSlot
		}
		if imageURL != "" {
			payload["game_image"] = imageURL
		}
		s.hub.PublishRoom(r.id, live.Event{Kind: KindGameWin, Rev: now, Data: payload})
	}
}

// gameWinBannerURL is the absolute URL of the styled game-win toast when the
// dashboard has uploaded a frame and flipped Active on; empty otherwise.
func (s *Service) gameWinBannerURL() string {
	if s.policy == nil || !s.policy.Bool(KeyGameWinBannerActive, false) {
		return ""
	}
	return s.mediaURL(s.policy.String(KeyGameWinBannerKey, ""))
}

// Leave removes the viewer's presence. Not required for correctness (TTL
// covers a dead app) but makes the count drop instantly for a clean exit.
func (s *Service) Leave(user, roomID int64) {
	r := s.get(roomID)
	if r == nil {
		return
	}
	if user == r.host {
		if r.hostParked.Load() {
			s.leavePresent(r, user)
			return
		}
		if r.keepOpen.Load() {
			s.park(r)
		}
		return
	}
	r.pmu.Lock()
	p, ok := r.present[user]
	if ok {
		delete(r.present, user)
		if p.ghost {
			r.ghostN--
		}
		if p.mode == "sfu" && r.sfuSeats.Add(-1) < 0 {
			r.sfuSeats.Store(0)
		}
	}
	_, asked := r.pending[user]
	delete(r.pending, user)
	n := int64(len(r.present) - r.ghostN)
	r.pmu.Unlock()
	// Walking out of the room is leaving the stage too; the seat frees.
	s.stand(r, user, livetime.ReasonStand)
	if asked {
		s.requestGone(r, user)
	}
	if ok {
		r.viewers.Store(n)
		// A ghost was never in the count or the chat: their exit is silent.
		if !p.ghost {
			s.pushViewers(r, false)
			// A clean exit says goodbye in chat. A dead app (TTL sweep) just
			// fades from the count — no line for a connection that broke.
			go s.eventLine(r, user, "leave")
		}
	}
}

// Get is the resume read for a viewer whose player stalled.
func (s *Service) Get(roomID int64) (RoomView, error) {
	r := s.get(roomID)
	if r == nil {
		return RoomView{ID: id64(roomID), Live: false}, nil
	}
	return s.view(r), nil
}

// HostLive is the in-memory open room for this host, if any. No DB.
// Hidden (host away) rooms are omitted so a profile never shows LIVE
// for a picture nobody can watch — same as the Live tab listing.
func (s *Service) HostLive(host int64) (RoomView, bool) {
	if host == 0 {
		return RoomView{}, false
	}
	r := s.roomByHost(host)
	if r == nil || r.ended.Load() || (r.hidden.Load() && !r.keepOpen.Load()) {
		return RoomView{}, false
	}
	return s.view(r), true
}

// directoryRank is the Live All primary key. A video room currently in PK
// ranks as PK, not video; when the battle clears it falls back to its kind.
func directoryRank(r *room) int {
	if r.pk.Load() != nil {
		return 0
	}
	switch r.kind {
	case "video":
		return 1
	case "audio":
		return 2
	default:
		return 3
	}
}

// lessDirectory: an admin-pinned room first, then PK, then video, then audio,
// then any other kind; inside a group, busiest first, then newest (the same
// tie-break Open has always used).
func lessDirectory(a, b *room) bool {
	if pa, pb := a.pinned.Load(), b.pinned.Load(); pa != pb {
		return pa // a pinned, b not ⇒ a sorts first
	}
	ra, rb := directoryRank(a), directoryRank(b)
	if ra != rb {
		return ra < rb
	}
	vi, vj := a.viewers.Load(), b.viewers.Load()
	if vi != vj {
		return vi > vj
	}
	return a.started.After(b.started)
}

func sortDirectory(rooms []*room) {
	sort.Slice(rooms, func(i, j int) bool { return lessDirectory(rooms[i], rooms[j]) })
}

// Open lists rooms live now for the Live tab, bounded. All is ranked PK,
// then video, then audio, then other kinds; each group is busiest first then
// newest. The caller becomes a directory watcher for watcherTTL and receives
// live_directory frames as rooms start, end, or their audience moves.
func (s *Service) Open(ctx context.Context, user int64, limit int) []RoomView {
	// Ceiling matches AdminRooms (500). The app asks for 300 so Popular /
	// Party see the same set the console lists; a silent 100-cap used to
	// hide the quieter rooms (audio/Party especially) once video filled it.
	// Overshoot clamps to the ceiling (not back to the default): a client
	// that asks for more than this process allows still gets the full page.
	if limit <= 0 {
		limit = 50
	} else if limit > 500 {
		limit = 500
	}
	s.watch(user)
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	var friendHosts []int64
	for _, r := range s.open {
		if r.hidden.Load() && r.host != user && !r.keepOpen.Load() {
			continue // host away; nothing to watch yet
		}
		rooms = append(rooms, r)
		if r.audience == AudienceFriends && r.host != user {
			friendHosts = append(friendHosts, r.host)
		}
	}
	s.mu.RUnlock()
	// Friends rooms show only to the people those hosts follow: one probe
	// for all of them ("which of these hosts follow me"), not one per card.
	// A ghost sees every room — no probe at all.
	if len(friendHosts) > 0 && !s.isGhost(user) {
		allowed, err := s.st.FollowersOf(ctx, user, friendHosts)
		if err != nil {
			slog.Warn("live: friends filter", "err", err)
			allowed = nil // fail closed: a friends room is hidden, never leaked
		}
		kept := rooms[:0]
		for _, r := range rooms {
			if r.audience == AudienceFriends && r.host != user && !allowed[r.host] {
				continue
			}
			kept = append(kept, r)
		}
		rooms = kept
	}
	sortDirectory(rooms)
	if len(rooms) > limit {
		rooms = rooms[:limit]
	}
	out := make([]RoomView, 0, len(rooms))
	for _, r := range rooms {
		out = append(out, s.view(r))
	}
	return out
}

// Shutdown flushes accounting and stops the loops. Rooms stay open in the
// store: the SFU keeps carrying media and the next process reloads them, so a
// deploy is invisible to a host mid-broadcast.
func (s *Service) Shutdown(ctx context.Context) {
	s.once.Do(func() { close(s.stop) })
	select {
	case <-s.stopped:
	case <-ctx.Done():
	}
	s.flush(ctx, true)
}

// ─── loops ───────────────────────────────────────────────────────────────────

func (s *Service) loop() {
	defer close(s.stopped)
	sweep := time.NewTicker(sweepEvery)
	flush := time.NewTicker(flushEvery)
	defer sweep.Stop()
	defer flush.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-sweep.C:
			s.sweep()
		case <-flush.C:
			ctx, cancel := context.WithTimeout(context.Background(), flushEvery)
			s.flush(ctx, false)
			cancel()
		}
	}
}

// sweep expires silent viewers, ends rooms whose host vanished, and enforces
// the maximum length. Runs every sweepEvery; cost is O(open rooms + presence).
func (s *Service) sweep() {
	now := time.Now()
	nowMs := now.UnixMilli()
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()

	for _, r := range rooms {
		if r.ended.Load() {
			continue
		}
		if now.Sub(r.started) > maxLiveLength && !(r.keepOpen.Load() && r.hostParked.Load()) {
			s.close(r, "max_length")
			continue
		}
		if r.hostParked.Load() {
			if lim := s.keepOpenLeaveLimit(r); lim > 0 {
				at := r.hostParkedAt.Load()
				if at > 0 && nowMs-at >= lim.Milliseconds() {
					s.close(r, "keep_open_expired")
					continue
				}
			}
			// Every 10 minutes off the seat: remind them live time is paused.
			if at := r.hostParkedAt.Load(); at > 0 && nowMs-at >= parkNudgeEvery.Milliseconds() {
				last := r.parkNudgeAt.Load()
				if last == 0 || nowMs-last >= parkNudgeEvery.Milliseconds() {
					if r.parkNudgeAt.CompareAndSwap(last, nowMs) {
						s.nudgeParkedHost(r)
					}
				}
			}
		}
		if s.endIfCameraOffTooLong(r, nowMs) {
			continue
		}
		if nowMs-r.hostSeen.Load() > hostGrace.Milliseconds() {
			if r.keepOpen.Load() {
				// Leave-open rooms stay live. Park if the host never called
				// Leave (crash, kill): the host seat stays occupied, viewers stay.
				if !r.hostParked.Load() {
					s.park(r)
				} else if r.quiet.CompareAndSwap(false, true) {
					s.hostState(r, true)
				}
			} else {
				s.close(r, "host_lost")
				continue
			}
		}
		if nowMs-r.hostSeen.Load() > hostQuiet.Milliseconds() {
			if r.quiet.CompareAndSwap(false, true) {
				s.hostState(r, true)
			}
		}
		if !r.keepOpen.Load() && nowMs-r.hostSeen.Load() > hostAway.Milliseconds() {
			if r.hidden.CompareAndSwap(false, true) {
				s.directory("remove", s.view(r))
			}
		}
		changed := false
		var gone []int64
		r.pmu.Lock()
		for id, p := range r.present {
			if nowMs-p.seen > viewerTTL.Milliseconds() {
				delete(r.present, id)
				if p.ghost {
					r.ghostN--
				}
				if p.mode == "sfu" && r.sfuSeats.Add(-1) < 0 {
					r.sfuSeats.Store(0)
				}
				delete(r.pending, id)
				if id == r.host && r.parked() {
					// Host leave-open: presence can drop; the seat stays theirs.
					continue
				}
				if _, up := r.guests[id]; up {
					gone = append(gone, id)
				}
				changed = true
			}
		}
		n := int64(len(r.present) - r.ghostN)
		r.pmu.Unlock()
		// A seat whose owner's app died frees with their presence.
		for _, id := range gone {
			s.stand(r, id, livetime.ReasonDropped)
		}
		if changed {
			r.viewers.Store(n)
			s.pushViewers(r, false)
		}
	}

	s.retryCloses()

	// Expired directory watchers.
	s.wmu.Lock()
	for u, exp := range s.watchers {
		if exp < nowMs {
			delete(s.watchers, u)
		}
	}
	s.wmu.Unlock()
}

// flush writes dirty rooms' counters. Never on a request path.
func (s *Service) flush(ctx context.Context, all bool) {
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		rooms = append(rooms, r)
	}
	s.mu.RUnlock()
	for _, r := range rooms {
		if !all && !r.dirty.Swap(false) {
			continue
		}
		if err := s.st.TouchLiveRoom(ctx, r.id, r.stats()); err != nil {
			slog.Warn("live: flush", "room", r.id, "err", err)
			r.dirty.Store(true)
		}
	}
}

// reload rebuilds the open set from the store after a restart. Hosts get a
// full grace window to heartbeat again; viewers re-count as they heartbeat.
func (s *Service) reload(ctx context.Context) {
	rows, err := s.st.OpenLiveRooms(ctx)
	if err != nil {
		slog.Error("live: reload open rooms", "err", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(rows))
	for _, lr := range rows {
		ids = append(ids, lr.HostID)
	}
	briefs := s.hostBriefs(ctx, ids)
	now := time.Now()
	var dups []*room
	var adopted []*room
	s.mu.Lock()
	for _, lr := range rows {
		r := newRoom(lr.ID, lr.HostID, lr.Kind, lr.Title, lr.StartedAt, lr.CoverURL, lr.Tint, briefs[lr.HostID])
		r.bgURL = lr.BgURL
		if _, dup := s.byHost[lr.HostID]; dup {
			// Two open rows for one host can only be a crash between close
			// steps; keep the newest (rows are newest first) and finalise the rest.
			dups = append(dups, r)
			continue
		}
		r.audience = lr.Audience
		if r.audience == "" {
			r.audience = AudiencePublic
		}
		r.passHash = lr.PasswordHash
		r.clientID = lr.ClientID
		if lr.Kind == "audio" && lr.Seats >= 2 && lr.Seats <= maxAudioSeats {
			r.seats = lr.Seats
		}
		r.stageReq = lr.StageRequests
		r.lockedSeats = lr.LockedSeats
		r.keepOpen.Store(lr.KeepOpen)
		r.pinned.Store(lr.Pinned)
		r.hostParked.Store(lr.HostParked)
		if !lr.HostParkedAt.IsZero() {
			r.hostParkedAt.Store(lr.HostParkedAt.UnixMilli())
		} else if lr.HostParked {
			r.hostParkedAt.Store(now.UnixMilli())
		}
		r.peak.Store(int64(lr.PeakViewers))
		r.joins.Store(int64(lr.TotalJoins))
		r.giftCoins.Store(lr.GiftCoins)
		r.giftCount.Store(int64(lr.GiftCount))
		// The diamonds counter is memory-only; re-read what this room's
		// receivers were already credited so the pill survives a restart.
		if lr.GiftCoins > 0 {
			if d, err := s.roomDiamondsSeed(ctx, lr.ID); err == nil {
				r.giftDiamonds.Store(d)
			} else {
				slog.Warn("live: reload room diamonds", "room", lr.ID, "err", err)
			}
		}
		// The host gets a full grace window to heartbeat again; the ledger
		// keeps its own, persisted last-seen and is not affected by this.
		r.hostSeen.Store(now.UnixMilli())
		s.open[r.id] = r
		s.byHost[r.host] = r.id
		adopted = append(adopted, r)
	}
	s.mu.Unlock()
	for _, r := range adopted {
		if r.hostParked.Load() {
			r.keepRoles.Store(s.hostRoleIDs(ctx, r.host))
		}
	}
	for _, r := range dups {
		r.ended.Store(true)
		s.endRow(r, "host_restarted")
	}
	// Tell the ledger each room's facts and rebuild the stage from the open
	// seat rows + open time rows, so a co-host mid-sitting across a deploy
	// keeps counting and keeps their seat.
	for _, r := range adopted {
		s.lt.SetRoom(r.id, r.started, r.kind)
		opens := s.lt.OpenInRoom(r.id)
		seatRows, err := s.st.OpenSeatRows(ctx, r.id)
		if err != nil {
			slog.Warn("live: reload seats", "room", r.id, "err", err)
		}
		bySeatRow := make(map[int64]store.OpenSeatRow, len(seatRows))
		for _, sr := range seatRows {
			bySeatRow[sr.ID] = sr
		}
		hostLastSeen := time.Time{}
		r.pmu.Lock()
		for _, o := range opens {
			if o.Role == livetime.RoleHost {
				hostLastSeen = o.LastSeenAt
				continue
			}
			st := &seat{satAt: o.StartedAt.UnixMilli(), row: o.SeatRow}
			if sr, ok := bySeatRow[o.SeatRow]; ok {
				st.seat, st.satAt = sr.Seat, sr.SatAt.UnixMilli()
			} else {
				// Seat number unknown (row missing): first free seat.
				taken := map[int]bool{}
				for _, g := range r.guests {
					taken[g.seat] = true
				}
				for i := 1; i <= r.stageCap(); i++ {
					if !taken[i] {
						st.seat = i
						break
					}
				}
			}
			r.guests[o.UserID] = st
		}
		r.pmu.Unlock()
		// A host silent since before the restart is not listed until they
		// beat again; the room itself stays open for the grace window.
		if !r.keepOpen.Load() && !hostLastSeen.IsZero() && now.Sub(hostLastSeen) > hostAway {
			r.hidden.Store(true)
			r.quiet.Store(true)
		}
		if r.hostParked.Load() {
			r.quiet.Store(true)
		}
	}
	// Open time rows whose room is not open anywhere: finalise at their
	// last proof + allowance.
	s.lt.CloseOrphans(ctx, func(roomID int64) bool { return s.get(roomID) != nil }, now)
	slog.Info("live: reloaded open rooms", "n", len(adopted), "duplicates", len(dups))
}

// ─── internals ───────────────────────────────────────────────────────────────

// roomDiamondsSeed re-reads what receivers in this room were already credited
// after the split — the in-memory 💎 counter's seed when an open room is
// adopted after a restart. The engine's room projection when the engine is
// on; the legacy gift rows otherwise.
func (s *Service) roomDiamondsSeed(ctx context.Context, roomID int64) (int64, error) {
	if s.gifting != nil {
		return s.gifting.RoomDiamonds(ctx, roomID)
	}
	return s.st.LiveRoomGiftDiamonds(ctx, roomID)
}

func newRoom(id, host int64, kind, title string, started time.Time, cover, tint string, brief HostBrief) *room {
	return &room{
		id: id, host: host, kind: kind, title: title, started: started,
		name: "live-" + strconv.FormatInt(id, 10), coverURL: cover, tint: tint, hostInfo: brief,
		present: make(map[int64]*presence, 64), unique: make(map[int64]struct{}, 64), guests: map[int64]*seat{},
		pending: map[int64]int64{}, seats: defaultAudioSeats, stageReq: true,
		briefs: make(map[int64]Person, 32),
		mods:   map[int64]int64{}, muted: map[int64]int64{}, banned: map[int64]*sessionBan{},
	}
}

// defaultAudioSeats when the host picked none: the host and seven guests.
const defaultAudioSeats = 8

// isInside: already counted as present or invited on stage.
func (r *room) isInside(user int64) bool {
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if _, ok := r.present[user]; ok {
		return true
	}
	_, ok := r.guests[user]
	return ok
}

func (r *room) stats() store.LiveRoomStats {
	r.pmu.Lock()
	u := len(r.unique)
	r.pmu.Unlock()
	return store.LiveRoomStats{
		PeakViewers: int(r.peak.Load()), TotalJoins: int(r.joins.Load()), UniqueViewers: u,
		HeartbeatAt: time.UnixMilli(r.hostSeen.Load()),
		GiftCoins:   r.giftCoins.Load(), GiftCount: int(r.giftCount.Load()),
	}
}

func (s *Service) get(id int64) *room {
	s.mu.RLock()
	r := s.open[id]
	s.mu.RUnlock()
	return r
}

func (s *Service) roomByHost(host int64) *room {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if id, ok := s.byHost[host]; ok {
		return s.open[id]
	}
	return nil
}

func (s *Service) forget(r *room) {
	s.mu.Lock()
	delete(s.open, r.id)
	if s.byHost[r.host] == r.id {
		delete(s.byHost, r.host)
	}
	s.mu.Unlock()
}

// endRow finalises a room's row without any fan-out (never went live to
// anyone): the ledger closes whatever time rows the room has in the same
// transaction.
func (s *Service) endRow(r *room, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	now := time.Now()
	st := r.stats()
	if err := s.endRoomTx(ctx, r, reason, now, st); err != nil {
		slog.Error("live: end write", "room", r.id, "err", err)
		s.queueClose(r, reason, now, st)
		if err2 := s.st.EndLiveRoom(ctx, r.id, now, st, reason); err2 != nil {
			slog.Error("live: force end room row", "room", r.id, "err", err2)
		} else {
			_ = s.st.CloseRoomSeatSessions(ctx, r.id, now)
			if _, err3 := s.lt.CloseUser(ctx, r.host, r.id, reason, now, nil); err3 != nil {
				_ = s.lt.DropOpen(ctx, r.host)
			}
		}
	}
}

// endRoomTx is the one database transition of a room end: every open time
// row of the room closes under the ledger's rules, the room row and the open
// seat rows are finalised, all in one commit.
func (s *Service) endRoomTx(ctx context.Context, r *room, reason string, ended time.Time, st store.LiveRoomStats) error {
	// Who was on the clock, captured before the rows close so the reward
	// engine is told about every participant (host + seated co-hosts).
	var users []int64
	if s.rewards != nil {
		users = append(users, r.host)
		for _, o := range s.lt.OpenInRoom(r.id) {
			if o.UserID != r.host {
				users = append(users, o.UserID)
			}
		}
	}
	err := s.lt.CloseRoom(ctx, r.id, reason, ended, func(ctx context.Context, db store.DB) error {
		if err := s.st.EndLiveRoomTx(ctx, db, r.id, ended, st, reason); err != nil {
			return err
		}
		return s.st.CloseRoomSeatSessionsTx(ctx, db, r.id, ended)
	})
	if err == nil {
		s.rewardHint(users...)
	}
	return err
}

// clearHostOpenRoom finalises a DB-open room so Start can open a new one.
// Prefers a proper ledger CloseRoom; on failure force-ends the room row and
// drops the time row so the host is never permanently stuck.
func (s *Service) clearHostOpenRoom(ctx context.Context, host, roomID int64) error {
	now := time.Now()
	err := s.lt.CloseRoom(ctx, roomID, livetime.ReasonHostRestarted, now, func(ctx context.Context, db store.DB) error {
		if err := s.st.EndLiveRoomTx(ctx, db, roomID, now, store.LiveRoomStats{}, "host_restarted"); err != nil {
			return err
		}
		return s.st.CloseRoomSeatSessionsTx(ctx, db, roomID, now)
	})
	if err == nil {
		// Same hint as a normal end: the closed seat must enter the reward
		// snapshot before the next Open, or the HUD restarts from the full
		// threshold when the host goes live again.
		s.rewardHint(host)
		return nil
	}
	slog.Error("live: ledger close failed; force-clearing host room", "host", host, "room", roomID, "err", err)
	if err2 := s.st.EndLiveRoom(ctx, roomID, now, store.LiveRoomStats{}, "host_restarted"); err2 != nil {
		return err2
	}
	_ = s.st.CloseRoomSeatSessions(ctx, roomID, now)
	return s.clearHostOpenTime(ctx, host, roomID)
}

// clearHostOpenTime closes or drops any live_time_open row for the host so
// Open can insert a fresh segment. roomID 0 means any room.
func (s *Service) clearHostOpenTime(ctx context.Context, host, roomID int64) error {
	now := time.Now()
	if roomID != 0 {
		if _, err := s.lt.CloseUser(ctx, host, roomID, livetime.ReasonHostRestarted, now, nil); err != nil {
			slog.Error("live: CloseUser before start", "host", host, "room", roomID, "err", err)
		}
	}
	// DropOpen is a no-op when CloseUser already took the row; otherwise it
	// clears a stuck PK so Start is never blocked.
	return s.lt.DropOpen(ctx, host)
}

func (s *Service) queueClose(r *room, reason string, ended time.Time, st store.LiveRoomStats) {
	s.cmu.Lock()
	if _, dup := s.closeRetry[r.id]; !dup && len(s.closeRetry) < maxOpenRooms {
		s.closeRetry[r.id] = &pendingClose{room: r, reason: reason, ended: ended, stats: st}
	}
	s.cmu.Unlock()
}

// retryCloses lands room ends whose transaction failed. Runs every sweep.
func (s *Service) retryCloses() {
	s.cmu.Lock()
	if len(s.closeRetry) == 0 {
		s.cmu.Unlock()
		return
	}
	batch := make([]*pendingClose, 0, len(s.closeRetry))
	for _, pc := range s.closeRetry {
		batch = append(batch, pc)
	}
	s.cmu.Unlock()
	for _, pc := range batch {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := s.endRoomTx(ctx, pc.room, pc.reason, pc.ended, pc.stats)
		cancel()
		s.cmu.Lock()
		if err == nil {
			delete(s.closeRetry, pc.room.id)
		} else {
			pc.tries++
			slog.Error("live: end write retry", "room", pc.room.id, "tries", pc.tries, "err", err)
		}
		s.cmu.Unlock()
	}
}

// close ends a room for everyone: finalises the row, tells the host's
// devices, guests and every present viewer, and removes it from the
// directory. Idempotent; returns the summary.
func (s *Service) close(r *room, reason string) Summary {
	if r.ended.Swap(true) {
		return s.summaryOf(r, reason)
	}
	s.forget(r)
	ended := time.Now()
	st := r.stats()
	// The host's verified figure as the ledger will close it: read before
	// the transaction, which drops the registry entry after commit.
	run := s.lt.Running(r.host, r.id, ended)
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s.endRoomTx(wctx, r, reason, ended, st); err != nil {
		slog.Error("live: end write", "room", r.id, "err", err)
		s.queueClose(r, reason, ended, st)
		// Clear the one-open-room index immediately so the host can go live
		// again even while the ledger retry is still pending. Start also
		// force-clears; this stops the common "ended in the app, stuck on
		// the server" path without waiting for the next sweep.
		if err2 := s.st.EndLiveRoom(wctx, r.id, ended, st, reason); err2 != nil {
			slog.Error("live: force end room row", "room", r.id, "err", err2)
		} else {
			_ = s.st.CloseRoomSeatSessions(wctx, r.id, ended)
			// Prefer a proper ledger close for the host; only drop if that fails.
			if _, err3 := s.lt.CloseUser(wctx, r.host, r.id, reason, ended, nil); err3 != nil {
				slog.Error("live: force close host time", "room", r.id, "err", err3)
				_ = s.lt.DropOpen(wctx, r.host)
			}
		}
	}
	cancel()
	s.closePk(r)

	sum := Summary{
		RoomID: id64(r.id), Reason: reason,
		DurationSeconds: int(ended.Sub(r.started) / time.Second),
		PeakViewers:     st.PeakViewers, TotalJoins: st.TotalJoins, UniqueViewers: st.UniqueViewers,
		GiftCoins: st.GiftCoins, GiftDiamonds: r.giftDiamonds.Load(), GiftCount: st.GiftCount,
		VerifiedMs: run.VerifiedMs, PausedMs: run.PausedMs,
	}
	frame := live.Event{Kind: KindEnded, Rev: ended.UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "reason": reason, "summary": sum,
	}}
	s.hub.Publish(r.host, frame)
	// The room stream carries the end too, then closes: a viewer past the
	// per-user fan-out cap still learns the room is over.
	s.hub.PublishRoom(r.id, frame)
	go func() {
		time.Sleep(2 * time.Second) // let the frame drain before the socket closes
		s.hub.CloseRoom(r.id)
	}()

	r.pmu.Lock()
	targets := make([]int64, 0, len(r.guests)+len(r.present))
	for g := range r.guests {
		targets = append(targets, g)
	}
	for v := range r.present {
		if _, isGuest := r.guests[v]; !isGuest {
			targets = append(targets, v)
		}
	}
	r.pmu.Unlock()
	// Off the caller's path: a room of thousands is thousands of channel sends.
	go func() {
		for _, u := range targets {
			s.hub.Publish(u, frame)
		}
	}()

	view := s.view(r)
	view.Live = false
	s.directory("remove", view)
	return sum
}

func (s *Service) summaryOf(r *room, reason string) Summary {
	st := r.stats()
	return Summary{
		RoomID: id64(r.id), Reason: reason,
		DurationSeconds: int(time.Since(r.started) / time.Second),
		PeakViewers:     st.PeakViewers, TotalJoins: st.TotalJoins, UniqueViewers: st.UniqueViewers,
		GiftCoins: st.GiftCoins, GiftDiamonds: r.giftDiamonds.Load(), GiftCount: st.GiftCount,
	}
}

// pushViewers tells the host the count, at most every pushMinGap, and the
// directory at most every dirMinGap: a room gaining a thousand viewers a
// second must not send a thousand frames.
func (s *Service) pushViewers(r *room, force bool) {
	now := time.Now().UnixMilli()
	last := r.lastPush.Load()
	if force || now-last >= pushMinGap.Milliseconds() {
		if r.lastPush.CompareAndSwap(last, now) {
			// The whole room, not just the host: the count in every viewer's
			// header and the open "who is here" sheet move off this one frame
			// when someone leaves, instead of waiting for the next heartbeat.
			// Throttled per room by pushMinGap and capped by maxChatFanout,
			// so a stadium never turns one leave into a stadium of sends.
			go s.fanoutRoom(r, live.Event{Kind: KindViewers, Rev: now, Data: map[string]any{
				"room_id": id64(r.id), "viewers": r.viewers.Load(),
			}}, 0)
		}
	}
	lastDir := r.lastDir.Load()
	if force || now-lastDir >= dirMinGap.Milliseconds() {
		if r.lastDir.CompareAndSwap(lastDir, now) {
			s.directory("upsert", s.view(r))
		}
	}
}

// watch registers a directory watcher (bounded).
func (s *Service) watch(user int64) {
	if user == 0 {
		return
	}
	exp := time.Now().Add(watcherTTL).UnixMilli()
	s.wmu.Lock()
	if _, ok := s.watchers[user]; ok || len(s.watchers) < maxWatchers {
		s.watchers[user] = exp
	}
	s.wmu.Unlock()
}

// directory fans one room change out to every watcher. Runs off the caller's
// goroutine; the hub never blocks, so this is bounded by watcher count.
func (s *Service) directory(op string, view RoomView) {
	if s.hub == nil {
		return
	}
	s.wmu.RLock()
	if len(s.watchers) == 0 {
		s.wmu.RUnlock()
		return
	}
	now := time.Now().UnixMilli()
	targets := make([]int64, 0, len(s.watchers))
	for u, exp := range s.watchers {
		if exp >= now {
			targets = append(targets, u)
		}
	}
	s.wmu.RUnlock()
	ev := live.Event{Kind: KindDirectory, Rev: now, Data: map[string]any{"op": op, "room": view}}
	go func() {
		if view.Audience == AudienceFriends && op != "remove" {
			// A friends room is announced only to the host's circle: one probe
			// over the live watcher set, then the fan-out is the same as public.
			host, _ := strconv.ParseInt(view.HostID, 10, 64)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			allowed, err := s.st.FollowingFlags(ctx, host, targets)
			cancel()
			if err != nil {
				slog.Warn("live: friends directory", "err", err)
				return // the listing refresh applies the same filter; nothing leaks
			}
			kept := targets[:0]
			for _, u := range targets {
				if allowed[u] || u == host || s.isGhost(u) {
					kept = append(kept, u)
				}
			}
			targets = kept
		}
		for _, u := range targets {
			s.hub.Publish(u, ev)
		}
	}()
}

func (s *Service) hls(r *room) string {
	if s.cfg.HLSBase == "" {
		return ""
	}
	return s.cfg.HLSBase + "/" + r.name + "/index.m3u8"
}

func (s *Service) view(r *room) RoomView {
	r.pmu.Lock()
	guests := len(r.guests)
	seats, req := r.seats, r.stageReq
	// Tint and photo backdrop under the lock too: SetStyle repaints them mid-broadcast.
	cover, tint, bg := r.coverURL, r.tint, r.bgURL
	r.pmu.Unlock()
	return RoomView{
		ID: id64(r.id), HostID: id64(r.host), Host: r.hostBrief(), Kind: r.kind, Title: r.title,
		CoverURL: cover, Tint: tint, BgURL: bg,
		StartedAt: r.started.UTC().Format(time.RFC3339Nano), StartedAtMs: r.started.UnixMilli(),
		DurationSeconds: int64(time.Since(r.started) / time.Second),
		Viewers:         r.viewers.Load(), PeakViewers: r.peak.Load(), Guests: guests, Live: !r.ended.Load(),
		Audience: r.audience, Locked: r.passHash != "", HostAway: r.quiet.Load(),
		GiftCoins: r.giftCoins.Load(), GiftDiamonds: r.giftDiamonds.Load(), Seats: seats, Requests: req,
		Pk: s.pkOf(r), KeepOpen: r.keepOpen.Load(), HostParked: r.hostParked.Load(), Pinned: r.pinned.Load(),
	}
}

// SetStyle repaints the room mid-broadcast. A colour pick keeps the existing
// wash palette; a photo key (audio rooms only) is a backdrop this host
// uploaded (PUT /v1/live/bg). One live_style frame moves every viewer and
// the Live tab. A colour pick without bg clears a photo so the wash shows.
// sanitizeTint / OwnsLiveBg refuse anything a renderer must not paint.
func (s *Service) SetStyle(ctx context.Context, host, roomID int64, tint string, bg *string) error {
	r := s.get(roomID)
	if r == nil || r.ended.Load() {
		return errGone()
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can change the background.")
	}
	t := ""
	if strings.TrimSpace(tint) != "" {
		t = sanitizeTint(tint)
		if t == "" {
			return httpx.E(http.StatusBadRequest, "invalid_tint", "Pick a colour.")
		}
	}
	bgKey := ""
	setBg := bg != nil
	if setBg {
		if r.kind != "audio" {
			return httpx.E(http.StatusBadRequest, "not_audio", "A photo background is only for audio rooms.")
		}
		bgKey = strings.TrimSpace(*bg)
		if bgKey != "" && !media.OwnsLiveBg(host, bgKey) {
			return httpx.E(http.StatusBadRequest, "invalid_bg", "Pick the picture again.")
		}
	}
	if t == "" && !setBg {
		return httpx.E(http.StatusBadRequest, "invalid_style", "Pick a colour or a picture.")
	}
	r.pmu.Lock()
	if t != "" {
		r.tint = t
	}
	if setBg {
		r.bgURL = bgKey
	} else if t != "" {
		r.bgURL = ""
	}
	tintOut, bgOut := r.tint, r.bgURL
	r.pmu.Unlock()
	// Persist off the caller's path: a DB blip never blocks the repaint the
	// room already saw — a restart restores the previous look at worst.
	go func() {
		wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.st.SetLiveRoomTint(wctx, r.id, tintOut, bgOut); err != nil {
			slog.Warn("live: style write", "room", r.id, "err", err)
		}
	}()
	s.hub.PublishRoom(r.id, live.Event{Kind: KindStyle, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "tint": tintOut, "bg_url": bgOut,
	}})
	s.directory("upsert", s.view(r))
	return nil
}

// hostState tells everyone in the room the host went quiet or came back.
// Runs off the caller's path: a busy room is thousands of channel sends.
func (s *Service) hostState(r *room, away bool) {
	if s.hub == nil {
		return
	}
	now := time.Now().UnixMilli()
	ev := live.Event{Kind: KindHost, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "away": away,
	}}
	go s.fanoutRoom(r, ev, 0)
}

// fanoutRoom publishes ev to the host, guests and present viewers. skip is
// the sender (chat) who already has the optimistic line. Cap maxChatFanout
// so one line never becomes a stadium of sends on a request path.
func (s *Service) fanoutRoom(r *room, ev live.Event, skip int64) {
	if s.hub == nil {
		return
	}
	r.pmu.Lock()
	n := 1 + len(r.guests) + len(r.present)
	if n > maxChatFanout+1 {
		n = maxChatFanout + 1
	}
	targets := make([]int64, 0, n)
	if r.host != skip {
		targets = append(targets, r.host)
	}
	for g := range r.guests {
		if g == skip || g == r.host {
			continue
		}
		targets = append(targets, g)
		if len(targets) >= maxChatFanout {
			break
		}
	}
	if len(targets) < maxChatFanout {
		for v := range r.present {
			if v == skip {
				continue
			}
			if _, isGuest := r.guests[v]; isGuest {
				continue
			}
			targets = append(targets, v)
			if len(targets) >= maxChatFanout {
				break
			}
		}
	}
	r.pmu.Unlock()
	for _, u := range targets {
		s.hub.Publish(u, ev)
	}
}

// eventLine puts a wordless system line into the room's chat ("enter",
// "leave"): the person with their name, levels and badges like any typed
// line, the verb worded by the device from Event — language stays on the
// client. Same ephemeral fan-out as a typed line; nothing is stored.
//
// On "enter", also carries the dashboard welcome-toast banner URL (when
// active) so every device can slide the join strip without a second fan-out.
func (s *Service) eventLine(r *room, user int64, event string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	person, err := s.personOf(ctx, r, user)
	if err != nil {
		return
	}
	now := time.Now().UnixMilli()
	line := ChatLine{ID: id64(s.ids()), RoomID: id64(r.id), User: person, Event: event, AtMs: now}
	if event == "enter" {
		line.WelcomeBanner = s.welcomeBannerURL()
	}
	s.fanoutRoom(r, live.Event{Kind: KindChat, Rev: now, Data: line}, 0)
}

// welcomeBannerURL is the absolute URL of the styled join toast when the
// dashboard has uploaded a frame and flipped Active on; empty otherwise.
func (s *Service) welcomeBannerURL() string {
	if s.policy == nil || !s.policy.Bool(KeyWelcomeBannerActive, false) {
		return ""
	}
	return s.mediaURL(s.policy.String(KeyWelcomeBannerKey, ""))
}

// Chat posts one line into the room. Ephemeral: fanned out, never stored.
// ClientID is echoed so the sender's optimistic bubble settles. A sticker
// line needs no text; an aimed line (ToUserID) names someone in the room.
func (s *Service) Chat(ctx context.Context, user, roomID int64, in ChatInput) (ChatLine, error) {
	r := s.get(roomID)
	if r == nil {
		return ChatLine{}, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return ChatLine{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live to chat.")
	}
	if until := r.mutedUntil(user); until > 0 {
		return ChatLine{}, httpx.E(http.StatusForbidden, "live_muted", muteMessage(until))
	}
	text := strings.TrimSpace(in.Text)
	if text == "" && in.StickerID == 0 {
		return ChatLine{}, httpx.E(http.StatusBadRequest, "empty", "Type something to send.")
	}
	if len([]rune(text)) > maxChatRunes {
		return ChatLine{}, httpx.E(http.StatusBadRequest, "too_long", "That message is too long.")
	}
	if !s.chatTries.Allow(id64(user)) {
		return ChatLine{}, httpx.E(http.StatusTooManyRequests, "too_fast", "Slow down a moment.")
	}
	clientID := strings.TrimSpace(in.ClientID)
	if len(clientID) > 64 {
		clientID = clientID[:64]
	}
	var sticker *StickerView
	if in.StickerID != 0 {
		v, ok := s.stickerByID(ctx, in.StickerID)
		if !ok {
			return ChatLine{}, httpx.E(http.StatusUnprocessableEntity, "unknown_sticker", "That sticker is not available.")
		}
		sticker = &v
	}
	person, err := s.personOf(ctx, r, user)
	if err != nil {
		return ChatLine{}, mapErr(err)
	}
	person.Mod = s.isMod(ctx, r, user)
	var to *Person
	if in.ToUserID != 0 && in.ToUserID != user {
		// Only someone actually in the room can be named: a line aimed at a
		// stranger is dropped to the room rather than refused, since the
		// target may have just left.
		if in.ToUserID == r.host || r.isInside(in.ToUserID) {
			if p, err := s.personOf(ctx, r, in.ToUserID); err == nil {
				to = &p
			}
		}
	}
	now := time.Now().UnixMilli()
	line := ChatLine{
		ID: id64(s.ids()), RoomID: id64(r.id), ClientID: clientID,
		User: person, Text: text, Sticker: sticker, To: to, AtMs: now,
	}
	ev := live.Event{Kind: KindChat, Rev: now, Data: line}
	// Sender gets the settled line on the reply; everyone else on the stream.
	go s.fanoutRoom(r, ev, user)
	return line, nil
}

// People lists who is in the room right now: host first, then guests, then
// viewers newest-first, bounded. Cursor is the last joined_at_ms from the
// previous page (0 = first page). Only people already inside may read it.
func (s *Service) People(ctx context.Context, user, roomID int64, cursor int64, limit int) (People, error) {
	r := s.get(roomID)
	if r == nil {
		return People{}, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return People{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live to see who is here.")
	}
	return s.people(ctx, r, cursor, limit)
}

// people is the roster page itself, shared by the viewer door and the console.
func (s *Service) people(ctx context.Context, r *room, cursor int64, limit int) (People, error) {
	if limit <= 0 || limit > maxPeoplePage {
		limit = 50
	}

	type row struct {
		id, joined int64
		role       string
	}
	r.pmu.Lock()
	rows := make([]row, 0, 1+len(r.guests)+len(r.present))
	rows = append(rows, row{id: r.host, joined: r.started.UnixMilli(), role: "host"})
	for g := range r.guests {
		if g == r.host {
			continue
		}
		joined := r.started.UnixMilli()
		if p, ok := r.present[g]; ok && p.joined > 0 {
			joined = p.joined
		}
		rows = append(rows, row{id: g, joined: joined, role: "guest"})
	}
	for id, p := range r.present {
		if id == r.host || p.ghost {
			continue // a ghost is never on the roster
		}
		if _, isGuest := r.guests[id]; isGuest {
			continue
		}
		joined := p.joined
		if joined == 0 {
			joined = p.seen
		}
		rows = append(rows, row{id: id, joined: joined, role: "viewer"})
	}
	viewers := int64(len(r.present) - r.ghostN)
	r.pmu.Unlock()

	// Host, guests, then viewers by newest join. Cursor pages viewers only
	// (host/guests always lead the first page).
	sort.SliceStable(rows, func(i, j int) bool {
		ri, rj := rows[i], rows[j]
		rank := func(role string) int {
			switch role {
			case "host":
				return 0
			case "guest":
				return 1
			default:
				return 2
			}
		}
		if a, b := rank(ri.role), rank(rj.role); a != b {
			return a < b
		}
		return ri.joined > rj.joined
	})
	if cursor > 0 {
		kept := rows[:0]
		for _, row := range rows {
			if row.role == "viewer" && row.joined < cursor {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}

	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.id
	}
	briefs, err := s.peopleBriefs(ctx, r, ids)
	if err != nil {
		return People{}, mapErr(err)
	}
	mods := s.modSet(ctx, r)
	out := make([]Person, 0, len(rows))
	for _, row := range rows {
		p := briefs[row.id]
		p.Role = row.role
		p.JoinedAtMs = row.joined
		_, p.Mod = mods[row.id]
		out = append(out, p)
	}
	return People{Items: out, Viewers: viewers}, nil
}

func (s *Service) personOf(ctx context.Context, r *room, user int64) (Person, error) {
	if user == r.host {
		p := hostPerson(r.hostBrief())
		p.Role = "host"
		return p, nil
	}
	r.bmu.Lock()
	if p, ok := r.briefs[user]; ok {
		r.bmu.Unlock()
		return p, nil
	}
	r.bmu.Unlock()
	m, err := s.peopleBriefs(ctx, r, []int64{user})
	if err != nil {
		return Person{}, err
	}
	p := m[user]
	r.pmu.Lock()
	if _, ok := r.guests[user]; ok {
		p.Role = "guest"
	} else {
		p.Role = "viewer"
	}
	r.pmu.Unlock()
	return p, nil
}

func (s *Service) peopleBriefs(ctx context.Context, r *room, ids []int64) (map[int64]Person, error) {
	out := make(map[int64]Person, len(ids))
	missing := make([]int64, 0, len(ids))
	r.bmu.Lock()
	for _, id := range ids {
		if id == r.host {
			out[id] = hostPerson(r.hostBrief())
			continue
		}
		if p, ok := r.briefs[id]; ok {
			out[id] = p
			continue
		}
		missing = append(missing, id)
	}
	r.bmu.Unlock()
	if len(missing) == 0 {
		return out, nil
	}
	authors, err := s.st.AuthorsByIDs(ctx, missing)
	if err != nil {
		return nil, err
	}
	// Country / gender ride alongside the author read, exactly as the host
	// brief does (hostBriefs). One batched lookup each for the ids we did not
	// already have cached — not a read per person; kept in r.briefs so a card
	// tap or chat line reuses them.
	countries, err := s.st.UserCountries(ctx, missing)
	if err != nil {
		slog.Warn("live: people countries", "err", err)
		countries = map[int64]string{}
	}
	genders, err := s.st.UserGenders(ctx, missing)
	if err != nil {
		slog.Warn("live: people genders", "err", err)
		genders = map[int64]int16{}
	}
	r.bmu.Lock()
	for _, id := range missing {
		p := s.personFrom(ctx, id, authors[id])
		p.Country = strings.ToUpper(strings.TrimSpace(countries[id]))
		p.Gender = genderWire(genders[id])
		out[id] = p
		if len(r.briefs) < maxChatBriefs {
			r.briefs[id] = p
		}
	}
	r.bmu.Unlock()
	return out, nil
}

// personFrom is an author row as a room Person, level pictures included.
func (s *Service) personFrom(ctx context.Context, id int64, a store.Author) Person {
	p := Person{ID: id64(id), Username: a.Username, FullName: a.FullName, AvatarURL: a.AvatarURL,
		FrameURL: a.FrameKey, FrameMime: a.FrameMime, BadgeURL: a.BadgeKey, BadgeMime: a.BadgeMime}
	p.SenderLevel, p.ReceiverLevel = s.levelsOf(ctx, a.SentCoins, a.ReceivedCoins)
	return p
}

// levelsOf places lifetime coins on both ladders; nil, nil without a resolver.
func (s *Service) levelsOf(ctx context.Context, sent, received int64) (*levels.View, *levels.View) {
	if s.levels == nil {
		return nil, nil
	}
	return s.levels.Sender(ctx, sent), s.levels.Receiver(ctx, received)
}

// hostPerson is the host brief as a room Person.
func hostPerson(h HostBrief) Person {
	return Person{ID: h.ID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
		FrameURL: h.FrameURL, FrameMime: h.FrameMime, BadgeURL: h.BadgeURL, BadgeMime: h.BadgeMime,
		SenderLevel: h.SenderLevel, ReceiverLevel: h.ReceiverLevel, Country: h.Country, Gender: h.Gender}
}

// levelsMoved is called after a gift applied: the two people involved may
// have climbed a rung, so their cached briefs are rebuilt from the totals
// the transaction returned (no read), and the host's picture is swapped.
func (s *Service) levelsMoved(ctx context.Context, r *room, totals map[int64]store.GiftTotals) {
	if s.levels == nil || len(totals) == 0 {
		return
	}
	for id, t := range totals {
		sl, rl := s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
		if id == r.host {
			r.hostLevels.Store(&levelPair{sender: sl, receiver: rl})
			continue
		}
		r.bmu.Lock()
		if p, ok := r.briefs[id]; ok {
			p.SenderLevel, p.ReceiverLevel = sl, rl
			r.briefs[id] = p
		}
		r.bmu.Unlock()
	}
}

func (s *Service) hostBrief(ctx context.Context, host int64) (HostBrief, error) {
	m := s.hostBriefs(ctx, []int64{host})
	b, ok := m[host]
	if !ok {
		return HostBrief{ID: id64(host)}, nil
	}
	return b, nil
}

func (s *Service) hostBriefs(ctx context.Context, ids []int64) map[int64]HostBrief {
	out := make(map[int64]HostBrief, len(ids))
	authors, err := s.st.AuthorsByIDs(ctx, ids)
	if err != nil {
		slog.Warn("live: host briefs", "err", err)
		return out
	}
	countries, err := s.st.UserCountries(ctx, ids)
	if err != nil {
		slog.Warn("live: host countries", "err", err)
		countries = map[int64]string{}
	}
	genders, err := s.st.UserGenders(ctx, ids)
	if err != nil {
		slog.Warn("live: host genders", "err", err)
		genders = map[int64]int16{}
	}
	for _, id := range ids {
		a := authors[id]
		b := HostBrief{
			ID: id64(id), Username: a.Username, FullName: a.FullName, AvatarURL: a.AvatarURL,
			FrameURL: a.FrameKey, FrameMime: a.FrameMime,
			BadgeURL: a.BadgeKey, BadgeMime: a.BadgeMime,
			Country: strings.ToUpper(strings.TrimSpace(countries[id])),
			Gender:  genderWire(genders[id]),
		}
		b.SenderLevel, b.ReceiverLevel = s.levelsOf(ctx, a.SentCoins, a.ReceivedCoins)
		out[id] = b
	}
	return out
}

// genderWire maps profiles.gender codes to the same strings the profile API
// already ships (male | female | prefer_not). Unset stays empty.
func genderWire(code int16) string {
	switch code {
	case store.GenderMale:
		return "male"
	case store.GenderFemale:
		return "female"
	case store.GenderPreferNot:
		return "prefer_not"
	default:
		return ""
	}
}

// sanitizeTint accepts #RRGGBB / #AARRGGBB only.
func sanitizeTint(t string) string {
	t = strings.TrimSpace(t)
	if len(t) != 7 && len(t) != 9 {
		return ""
	}
	if t[0] != '#' {
		return ""
	}
	for _, c := range t[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return strings.ToUpper(t)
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
