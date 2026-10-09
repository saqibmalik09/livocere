package broadcast

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"xani.dev/identity/internal/live"
	"xani.dev/pkg/httpx"
)

// Moderation, hearts and chat reactions.
//
// A host appoints moderators for a span of days; they follow the host from
// room to room (store). A moderator — or the host — can mute someone's chat
// for a few minutes (in memory, this room only), block them for the rest of
// this broadcast (in memory too: the ban dies with the room, so a host's
// block is never a standing sentence), or kick them out now (a two-minute
// block, so the door does not swing back). The settings-level blocklist is
// a different, deliberate door and is untouched by any of this.
// Moderators cannot touch the host or each other; only the host can.
//
// Hearts and reactions are ephemeral room frames on the room stream, the
// same pipe as gifts: one publish per event however large the room.

const (
	// KindLike: room stream — someone tapped the heart n times; likes is the
	// room total. Every device floats n hearts and shows the total.
	KindLike = "live_like"
	// KindChatReact: room stream — an emoji landed on (or left) a chat line.
	KindChatReact = "live_chat_react"
	// KindKicked: one user — you were removed from the room.
	KindKicked = "live_kicked"
	// KindMuted: one user — your chat is muted until until_ms (0 = lifted).
	KindMuted = "live_muted"
	// KindMods: room stream — the moderator set changed (badges repaint).
	KindMods = "live_mods"

	maxLikeBatch  = 50
	modMaxDays    = 365
	muteMaxMin    = 24 * 60
	kickBlockSpan = 2 * time.Minute
	maxEmojiRunes = 4
)

// sessionBan is one "shown the door" record for the current broadcast only.
type sessionBan struct {
	until  int64  // unix ms the door reopens; 0 = the rest of this session
	reason string // blocked | kicked
	atMs   int64
	by     int64
}

// bannedNow answers whether user is out of this room right now, and until
// when (0 = for the rest of this session). A lapsed kick stays in the map as
// the session's history, but its door is open again.
func (r *room) bannedNow(user int64) (int64, bool) {
	r.mmu.Lock()
	defer r.mmu.Unlock()
	b, ok := r.banned[user]
	if !ok {
		return 0, false
	}
	if b.until == 0 {
		return 0, true
	}
	if b.until <= time.Now().UnixMilli() {
		return 0, false
	}
	return b.until, true
}

// ModeratorView is one row of the host's moderator list.
type ModeratorView struct {
	User      Person `json:"user"`
	ExpiresMs int64  `json:"expires_ms"`
}

// ─── who may do what ─────────────────────────────────────────────────────────

// modSet returns the room host's live moderators (user → expiry unix ms),
// loading them once per room. Expired entries are dropped as seen.
func (s *Service) modSet(ctx context.Context, r *room) map[int64]int64 {
	r.mmu.Lock()
	defer r.mmu.Unlock()
	if !r.modsLoaded {
		r.modsLoaded = true
		mods, err := s.st.Moderators(ctx, r.host)
		if err != nil {
			// Read failed: no one is a moderator until the next look. Fail
			// closed on power, open on the room.
			r.modsLoaded = false
			slog.Warn("live: moderators read", "host", r.host, "err", err)
		}
		for _, m := range mods {
			r.mods[m.UserID] = m.Expires.UnixMilli()
		}
	}
	now := time.Now().UnixMilli()
	out := make(map[int64]int64, len(r.mods))
	for u, until := range r.mods {
		if until <= now {
			delete(r.mods, u)
			continue
		}
		out[u] = until
	}
	return out
}

func (s *Service) isMod(ctx context.Context, r *room, user int64) bool {
	if user == r.host {
		return false
	}
	_, ok := s.modSet(ctx, r)[user]
	return ok
}

// canModerate: the host over anyone; a moderator over viewers and guests
// only (not the host, not another moderator).
func (s *Service) canModerate(ctx context.Context, r *room, actor, target int64) error {
	if target == r.host {
		return httpx.E(http.StatusForbidden, "is_host", "The host cannot be moderated.")
	}
	if actor == r.host {
		return nil
	}
	mods := s.modSet(ctx, r)
	if _, ok := mods[actor]; !ok {
		return httpx.E(http.StatusForbidden, "not_moderator", "Only the host or a moderator can do that.")
	}
	if _, ok := mods[target]; ok {
		return httpx.E(http.StatusForbidden, "is_moderator", "Only the host can moderate a moderator.")
	}
	return nil
}

func (r *room) mutedUntil(user int64) int64 {
	r.mmu.Lock()
	defer r.mmu.Unlock()
	until, ok := r.muted[user]
	if !ok {
		return 0
	}
	if until <= time.Now().UnixMilli() {
		delete(r.muted, user)
		return 0
	}
	return until
}

// ─── moderators ──────────────────────────────────────────────────────────────

// Moderators lists the host's current moderators. Host and moderators may read.
func (s *Service) Moderators(ctx context.Context, user, roomID int64) ([]ModeratorView, error) {
	r := s.get(roomID)
	if r == nil {
		return nil, errGone()
	}
	if user != r.host && !s.isMod(ctx, r, user) {
		return nil, httpx.E(http.StatusForbidden, "not_moderator", "Only the host or a moderator can see this.")
	}
	mods := s.modSet(ctx, r)
	ids := make([]int64, 0, len(mods))
	for u := range mods {
		ids = append(ids, u)
	}
	briefs, err := s.peopleBriefs(ctx, r, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]ModeratorView, 0, len(ids))
	for _, u := range ids {
		p := briefs[u]
		p.Mod = true
		out = append(out, ModeratorView{User: p, ExpiresMs: mods[u]})
	}
	return out, nil
}

// SetModerator appoints user for days (1..365), or removes them (days <= 0).
// Host only. The room stream learns so badges repaint.
func (s *Service) SetModerator(ctx context.Context, host, roomID, user int64, days int) (ModeratorView, error) {
	r := s.get(roomID)
	if r == nil {
		return ModeratorView{}, errGone()
	}
	if host != r.host {
		return ModeratorView{}, httpx.E(http.StatusForbidden, "not_host", "Only the host can appoint moderators.")
	}
	if user == 0 || user == host {
		return ModeratorView{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick someone in the room.")
	}
	var untilMs int64
	if days <= 0 {
		if err := s.st.RemoveModerator(ctx, host, user); err != nil {
			return ModeratorView{}, mapErr(err)
		}
		r.mmu.Lock()
		delete(r.mods, user)
		r.mmu.Unlock()
	} else {
		if days > modMaxDays {
			days = modMaxDays
		}
		until := time.Now().Add(time.Duration(days) * 24 * time.Hour)
		if err := s.st.SetModerator(ctx, host, user, until); err != nil {
			return ModeratorView{}, mapErr(err)
		}
		untilMs = until.UnixMilli()
		s.modSet(ctx, r) // make sure the set is loaded before we add to it
		r.mmu.Lock()
		r.mods[user] = untilMs
		r.mmu.Unlock()
	}
	p, err := s.personOf(ctx, r, user)
	if err != nil {
		return ModeratorView{}, mapErr(err)
	}
	p.Mod = untilMs > 0
	now := time.Now().UnixMilli()
	s.hub.PublishRoom(r.id, live.Event{Kind: KindMods, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "user": p, "mod": p.Mod, "expires_ms": untilMs,
	}})
	// The person themself learns on their own stream too (their controls change).
	s.hub.Publish(user, live.Event{Kind: KindMods, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "user": p, "mod": p.Mod, "expires_ms": untilMs,
	}})
	return ModeratorView{User: p, ExpiresMs: untilMs}, nil
}

// ─── mute · block · kick ─────────────────────────────────────────────────────

// Moderate applies one action to target: mute | unmute | block | unblock |
// kick. minutes bounds mute (≤ 24 h) and block (≤ 30 days); kick ignores it.
func (s *Service) Moderate(ctx context.Context, actor, roomID, target int64, action string, minutes int) (int64, error) {
	r := s.get(roomID)
	if r == nil {
		return 0, errGone()
	}
	if target == 0 {
		return 0, httpx.E(http.StatusBadRequest, "invalid_user", "Pick someone in the room.")
	}
	if err := s.canModerate(ctx, r, actor, target); err != nil {
		return 0, err
	}
	now := time.Now()
	switch action {
	case "mute":
		if minutes <= 0 {
			minutes = 5
		}
		if minutes > muteMaxMin {
			minutes = muteMaxMin
		}
		until := now.Add(time.Duration(minutes) * time.Minute).UnixMilli()
		r.mmu.Lock()
		r.muted[target] = until
		r.mmu.Unlock()
		s.hub.Publish(target, live.Event{Kind: KindMuted, Rev: now.UnixMilli(), Data: map[string]any{
			"room_id": id64(r.id), "until_ms": until,
		}})
		return until, nil
	case "unmute":
		r.mmu.Lock()
		delete(r.muted, target)
		r.mmu.Unlock()
		s.hub.Publish(target, live.Event{Kind: KindMuted, Rev: now.UnixMilli(), Data: map[string]any{
			"room_id": id64(r.id), "until_ms": 0,
		}})
		return 0, nil
	case "block":
		// Session-scoped by design, whatever minutes an older build sends:
		// the ban lives in the room's memory and lifts by itself when this
		// live ends. Nothing is written to the store, so a block here never
		// follows the host to their next broadcast or needs the settings
		// blocklist to undo.
		r.mmu.Lock()
		r.banned[target] = &sessionBan{reason: "blocked", atMs: now.UnixMilli(), by: actor}
		r.mmu.Unlock()
		s.evict(r, target, "blocked", 0)
		return 0, nil
	case "unblock":
		r.mmu.Lock()
		delete(r.banned, target)
		r.mmu.Unlock()
		// Bans written by older builds may still sit in the store; clear
		// those too, so unblock means unblocked everywhere.
		if err := s.st.ClearLiveBan(ctx, r.host, target); err != nil {
			return 0, mapErr(err)
		}
		return 0, nil
	case "kick":
		until := now.Add(kickBlockSpan)
		r.mmu.Lock()
		r.banned[target] = &sessionBan{until: until.UnixMilli(), reason: "kicked", atMs: now.UnixMilli(), by: actor}
		r.mmu.Unlock()
		s.evict(r, target, "kicked", until.UnixMilli())
		return until.UnixMilli(), nil
	}
	return 0, httpx.E(http.StatusBadRequest, "invalid_action", "Unknown moderation action.")
}

// SessionBanView is one row of the host's "removed this live" list.
type SessionBanView struct {
	User   Person `json:"user"`
	Reason string `json:"reason"` // blocked | kicked
	// UntilMs: when the door reopens; 0 = the rest of this session.
	UntilMs int64 `json:"until_ms"`
	AtMs    int64 `json:"at_ms"`
	// Active: still kept out right now. A lapsed kick stays listed as what
	// happened this session, with its door already open.
	Active bool `json:"active"`
}

// SessionBans lists everyone blocked or kicked in this broadcast, newest
// first. Host and moderators may read; the list dies with the room, exactly
// like the bans on it.
func (s *Service) SessionBans(ctx context.Context, user, roomID int64) ([]SessionBanView, error) {
	r := s.get(roomID)
	if r == nil {
		return nil, errGone()
	}
	if user != r.host && !s.isMod(ctx, r, user) {
		return nil, httpx.E(http.StatusForbidden, "not_moderator", "Only the host or a moderator can see this.")
	}
	now := time.Now().UnixMilli()
	r.mmu.Lock()
	ids := make([]int64, 0, len(r.banned))
	bans := make([]sessionBan, 0, len(r.banned))
	for u, b := range r.banned {
		ids = append(ids, u)
		bans = append(bans, *b)
	}
	r.mmu.Unlock()
	briefs, err := s.peopleBriefs(ctx, r, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]SessionBanView, 0, len(ids))
	for i, u := range ids {
		b := bans[i]
		out = append(out, SessionBanView{
			User: briefs[u], Reason: b.reason, UntilMs: b.until, AtMs: b.atMs,
			Active: b.until == 0 || b.until > now,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AtMs > out[j].AtMs })
	return out, nil
}

// evict removes user from the room now — off the stage, out of the
// audience, request withdrawn — and tells their device why.
func (s *Service) evict(r *room, user int64, reason string, untilMs int64) {
	s.Leave(user, r.id)
	s.hub.Publish(user, live.Event{Kind: KindKicked, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "reason": reason, "until_ms": untilMs,
	}})
}

func banMessage(until time.Time) string {
	return "You were removed from this live. You can join again " + spanText(time.Until(until)) + "."
}

func muteMessage(untilMs int64) string {
	return "Your chat is muted for " + spanText(time.Until(time.UnixMilli(untilMs))) + "."
}

func spanText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "in under a minute"
	case d < time.Hour:
		return fmt.Sprintf("in %d min", int(d.Minutes()+0.5))
	case d < 48*time.Hour:
		return fmt.Sprintf("in %d h", int(d.Hours()+0.5))
	default:
		return fmt.Sprintf("in %d days", int(d.Hours()/24+0.5))
	}
}

// ─── hearts ──────────────────────────────────────────────────────────────────

// Like adds n hearts (1..50, batched on the device) and tells the room.
// Returns the room total.
func (s *Service) Like(user, roomID int64, n int) (int64, error) {
	r := s.get(roomID)
	if r == nil {
		return 0, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return 0, httpx.E(http.StatusForbidden, "not_in_room", "Join the live to react.")
	}
	if n <= 0 {
		n = 1
	}
	if n > maxLikeBatch {
		n = maxLikeBatch
	}
	if !s.likeTries.Allow(id64(user)) {
		return r.likes.Load(), nil // silently coalesced; the device keeps its own hearts
	}
	total := r.likes.Add(int64(n))
	now := time.Now().UnixMilli()
	s.hub.PublishRoom(r.id, live.Event{Kind: KindLike, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "user_id": id64(user), "n": n, "likes": total,
	}})
	if r.takeLikeLine(user, now) {
		go s.likeLine(r, user, now)
	}
	return total, nil
}

const (
	likeLineGap = 60 * time.Second
	maxLikeLine = 4096
)

// takeLikeLine reports whether user's hearts earn a chat line now.
func (r *room) takeLikeLine(user, now int64) bool {
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if r.likeLines == nil || len(r.likeLines) >= maxLikeLine {
		r.likeLines = make(map[int64]int64, 64)
	}
	if last, ok := r.likeLines[user]; ok && now-last < likeLineGap.Milliseconds() {
		return false
	}
	r.likeLines[user] = now
	return true
}

// likeLine puts "<name> sent a like" into the room's chat. Same ephemeral
// fan-out as a typed line; the device words it from Event.
func (s *Service) likeLine(r *room, user, now int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	person, err := s.personOf(ctx, r, user)
	if err != nil {
		return
	}
	line := ChatLine{ID: id64(s.ids()), RoomID: id64(r.id), User: person, Event: "like", AtMs: now}
	// Skip the liker: their device drew its own line the moment they tapped,
	// so the fanout reaching them again would double it.
	s.fanoutRoom(r, live.Event{Kind: KindChat, Rev: now, Data: line}, user)
}

// ─── chat reactions ──────────────────────────────────────────────────────────

// ReactChat puts emoji on chat line lineID for everyone in the room (or
// takes it off with remove). Lines are ephemeral, so reactions are too: a
// device that missed the line ignores the frame.
func (s *Service) ReactChat(ctx context.Context, user, roomID, lineID int64, emoji string, remove bool) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if user != r.host && !r.isInside(user) {
		return httpx.E(http.StatusForbidden, "not_in_room", "Join the live to react.")
	}
	if until := r.mutedUntil(user); until > 0 {
		return httpx.E(http.StatusForbidden, "live_muted", muteMessage(until))
	}
	emoji = strings.TrimSpace(emoji)
	if lineID == 0 || emoji == "" || utf8.RuneCountInString(emoji) > maxEmojiRunes || len(emoji) > 32 {
		return httpx.E(http.StatusBadRequest, "invalid_reaction", "Pick an emoji.")
	}
	if !s.chatTries.Allow(id64(user)) {
		return httpx.E(http.StatusTooManyRequests, "too_fast", "Slow down a moment.")
	}
	person, err := s.personOf(ctx, r, user)
	if err != nil {
		return mapErr(err)
	}
	op := "add"
	if remove {
		op = "remove"
	}
	s.hub.PublishRoom(r.id, live.Event{Kind: KindChatReact, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "line_id": id64(lineID), "emoji": emoji, "op": op, "user": person,
	}})
	return nil
}
