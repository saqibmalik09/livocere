package broadcast

import (
	"context"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// The stage is who publishes besides the host: co-hosts in a video room,
// seats in an audio room. One model serves both — a member holds a seat
// number, a mic state, the coins gifted to them while up, and the moment
// they sat down. The host is seat 0 and always on it.
//
// State is one snapshot the whole room shares (live_stage on the room
// stream). It is small (≤ 36 people) and idempotent, so a burst of changes
// — five people sitting down in the same second, a lucky-gift combo raining
// coins on one seat — coalesces into one frame per stageMinGap, and a
// device that missed a frame is right again on the next. Nothing here
// scales with the audience: a stadium learns the stage moved from one
// PublishRoom, the same as a gift.

const (
	// KindStage is the room stream's stage snapshot.
	KindStage = "live_stage"
	// KindStageRequest reaches the host only: someone asked to co-host (or
	// withdrew, op "remove").
	KindStageRequest = "live_stage_request"
	// KindStageDenied reaches one requester: the host said no.
	KindStageDenied = "live_stage_denied"
	// KindStageOff reaches one member: they are off the stage (host dropped
	// them, or their own leave landed on another device). Carries a viewer
	// seat so the device keeps watching without a second door.
	KindStageOff = "live_stage_off"

	maxAudioSeats = 45 // host included
	// maxVideoStage: co-hosts beside the host. Every publisher is a stream
	// every device decodes; six pictures is where a mid-range phone stops.
	maxVideoStage = 6
	maxRequests   = 200
	// stageMinGap: two stage frames are never closer than this; a burst
	// coalesces into the trailing one.
	stageMinGap = 250 * time.Millisecond
)

// seat is one person on stage.
type seat struct {
	seat  int
	satAt int64 // unix ms
	muted bool
	// cam: this co-host turned their own camera on. Always starts false —
	// the host's rule opens the door, the co-host walks through it.
	cam   bool
	coins int64 // gifted to them while on this seat
	// diamonds actually credited to them by the gift split while on this
	// seat — what the seat box shows, so a 70% policy reads 70, never the
	// sender's 100 coins.
	diamonds int64
	row      int64 // live_seat_sessions id; 0 when the write failed
}

// StageMember is one seat as the room sees it.
type StageMember struct {
	User    Person `json:"user"`
	Seat    int    `json:"seat"`
	Muted   bool   `json:"muted"`
	SatAtMs int64  `json:"sat_at_ms"`
	// Cam: this person is publishing their camera right now. A co-host's own
	// choice, never the host's: every device draws their picture until they
	// say otherwise, so allowing cameras cannot expose a room full of people
	// who never turned one on. The host (seat 0) is their room's camera in a
	// video room.
	Cam bool `json:"cam"`
	// Coins gifted to this person while on stage in this room.
	Coins int64 `json:"coins"`
	// Diamonds actually credited to this person by the gift split while on
	// stage — what the seat box displays. Coins stays the raw gift spend for
	// clients that still read it.
	Diamonds int64 `json:"diamonds"`
}

// StageView is the stage snapshot: capacity, policy and everyone on it,
// host first.
type StageView struct {
	RoomID string `json:"room_id"`
	Kind   string `json:"kind"`
	// Seats: how many seats exist, the host's included (seat 0). Video
	// rooms: 1 + the co-host cap.
	Seats int `json:"seats"`
	// Requests: viewers may ask to join (video). Audio seats are open doors.
	Requests bool `json:"requests"`
	// GuestCam: video co-hosts may turn their camera on (host's choice,
	// default off). Off means their seat token can publish the mic only.
	GuestCam bool          `json:"guest_cam"`
	Members  []StageMember `json:"members"`
	// LockedSeats: audio seats nobody may sit on (host/moderator's hold).
	// A member already on a locked seat stays; the lock bites on the empty one.
	LockedSeats []int `json:"locked_seats,omitempty"`
	Rev         int64 `json:"rev"`
}

// StageRequest is one person waiting for the host's yes.
type StageRequest struct {
	User Person `json:"user"`
	AtMs int64  `json:"at_ms"`
}

// StageSeat is the answer to sitting down: which seat, and the publishing door.
type StageSeat struct {
	Seat int           `json:"seat"`
	SFU  call.RoomJoin `json:"sfu"`
}

// StageInput is the host's stage policy update; nil leaves a field alone.
type StageInput struct {
	Seats    *int
	Requests *bool
	GuestCam *bool
}

// guestGrant is a co-host's publishing door: the mic always, the camera only
// in a video room whose host allows it. The SFU enforces the list, so a
// patched app cannot turn a camera on that the host kept off.
func (s *Service) guestGrant(r *room, user int64) call.RoomGrant {
	g := call.RoomGrant{Room: r.name, Identity: id64(user), Name: "guest", Publish: true, Subscribe: true}
	r.pmu.Lock()
	cam := r.kind == "video" && r.guestCam
	r.pmu.Unlock()
	if cam {
		g.Sources = []string{"microphone", "camera"}
	} else {
		g.Sources = []string{"microphone"}
	}
	return g
}

// stageCap: how many people besides the host may be up.
func (r *room) stageCap() int {
	if r.kind == "audio" {
		return r.seats - 1
	}
	return maxVideoStage
}

// ─── host policy ─────────────────────────────────────────────────────────────

// SetStage lets the host open/close co-host requests and, in an audio room,
// change the seat count. Seats can grow live — nobody moves — and shrink only
// down to the last occupied seat.
func (s *Service) SetStage(ctx context.Context, host, roomID int64, in StageInput) (StageView, error) {
	r := s.get(roomID)
	if r == nil {
		return StageView{}, errGone()
	}
	if r.host != host {
		return StageView{}, httpx.E(http.StatusForbidden, "not_host", "Only the host can change the stage.")
	}
	r.pmu.Lock()
	if in.Seats != nil && r.kind == "audio" {
		want := *in.Seats
		if want < 2 || want > maxAudioSeats {
			r.pmu.Unlock()
			return StageView{}, httpx.E(http.StatusBadRequest, "invalid_seats", "Seats must be between 2 and 45.")
		}
		top := 0
		for _, st := range r.guests {
			if st.seat > top {
				top = st.seat
			}
		}
		if want <= top {
			r.pmu.Unlock()
			return StageView{}, httpx.E(http.StatusConflict, "seats_occupied", "Someone is sitting past that seat.")
		}
		r.seats = want
	}
	if in.Requests != nil {
		r.stageReq = *in.Requests
		if !r.stageReq {
			// Closing the door clears the queue; each requester learns from
			// the snapshot that requests are off.
			for u := range r.pending {
				delete(r.pending, u)
			}
		}
	}
	// Co-hosts already up hold tokens minted under the old camera rule:
	// they get a fresh door so the SFU enforces the new one at once.
	var regrant []int64
	if in.GuestCam != nil && r.kind == "video" && r.guestCam != *in.GuestCam {
		r.guestCam = *in.GuestCam
		for u, st := range r.guests {
			// Whichever way the rule moved, every camera goes off: opening
			// the door must not switch on six people who never asked for it,
			// and closing it takes the camera from those who had.
			st.cam = false
			regrant = append(regrant, u)
		}
	}
	seats, req := r.seats, r.stageReq
	r.pmu.Unlock()

	if len(regrant) > 0 {
		go s.regrantGuests(r, regrant)
	}

	go func() {
		wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.st.SetLiveRoomStage(wctx, r.id, seats, req); err != nil {
			slog.Warn("live: stage policy write", "room", r.id, "err", err)
		}
	}()
	s.pushStage(r)
	return s.stageView(ctx, r), nil
}

// regrantGuests sends each co-host still on stage a door minted under the
// room's current camera rule. Off the host's path: one sign + one publish each,
// bounded by maxVideoStage.
func (s *Service) regrantGuests(r *room, users []int64) {
	if s.rooms == nil {
		return
	}
	for _, u := range users {
		r.pmu.Lock()
		st, up := r.guests[u]
		n := 0
		if up {
			n = st.seat
		}
		cam := r.guestCam
		r.pmu.Unlock()
		if !up {
			continue
		}
		token, url, err := s.rooms.Token(s.guestGrant(r, u), s.cfg.TokenTTL)
		if err != nil {
			slog.Warn("live: guest regrant", "room", r.id, "user", u, "err", err)
			continue
		}
		s.hub.Publish(u, live.Event{Kind: KindGuest, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"room_id": id64(r.id), "seat": n, "regrant": true, "guest_cam": cam,
			"sfu": call.RoomJoin{URL: url, Token: token, Room: r.name},
		}})
	}
}

// Stage is the resume read.
func (s *Service) Stage(ctx context.Context, user, roomID int64) (StageView, error) {
	r := s.get(roomID)
	if r == nil {
		return StageView{}, errGone()
	}
	if user != r.host && !r.isInside(user) {
		return StageView{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	return s.stageView(ctx, r), nil
}

// ─── requests (video) ────────────────────────────────────────────────────────

// RequestStage is a viewer asking to co-host. The host's devices get one
// frame; nobody else hears about it.
func (s *Service) RequestStage(ctx context.Context, user, roomID int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if user == r.host {
		if !r.parked() {
			return httpx.E(http.StatusBadRequest, "is_host", "You are the host.")
		}
		if !r.isInside(user) {
			return httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
		}
		// Back on the host seat: reopen host live-time without End + Start.
		if err := s.resumeParkedHost(ctx, r); err != nil {
			return err
		}
		door, err := s.hostSeatDoor(r)
		if err != nil {
			return err
		}
		s.hub.Publish(user, live.Event{Kind: KindGuest, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"room_id": id64(r.id), "seat": door.Seat, "sfu": door.SFU, "host_resume": true,
		}})
		return nil
	}
	if r.kind != "video" {
		return httpx.E(http.StatusBadRequest, "open_seats", "Tap a seat to join.")
	}
	if !r.isInside(user) {
		return httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	if !s.chatTries.Allow(id64(user)) {
		return httpx.E(http.StatusTooManyRequests, "slow_down", "Please wait a moment.")
	}
	r.pmu.Lock()
	if !r.stageReq {
		r.pmu.Unlock()
		return httpx.E(http.StatusForbidden, "requests_closed", "The host is not taking co-host requests.")
	}
	if _, up := r.guests[user]; up {
		r.pmu.Unlock()
		return httpx.E(http.StatusConflict, "on_stage", "You are already on stage.")
	}
	if _, dup := r.pending[user]; dup {
		r.pmu.Unlock()
		return nil // the same tap twice is one request
	}
	if len(r.pending) >= maxRequests {
		r.pmu.Unlock()
		return httpx.E(http.StatusConflict, "queue_full", "Too many requests right now. Try again shortly.")
	}
	now := time.Now().UnixMilli()
	r.pending[user] = now
	r.pmu.Unlock()

	person, err := s.personOf(ctx, r, user)
	if err != nil {
		return mapErr(err)
	}
	person.Role = "viewer"
	s.hub.Publish(r.host, live.Event{Kind: KindStageRequest, Rev: now, Data: map[string]any{
		"room_id": id64(r.id), "op": "add", "user": person, "at_ms": now,
	}})
	return nil
}

// CancelStageRequest withdraws a pending request.
func (s *Service) CancelStageRequest(user, roomID int64) {
	r := s.get(roomID)
	if r == nil {
		return
	}
	r.pmu.Lock()
	_, had := r.pending[user]
	delete(r.pending, user)
	r.pmu.Unlock()
	if had {
		s.requestGone(r, user)
	}
}

func (s *Service) requestGone(r *room, user int64) {
	s.hub.Publish(r.host, live.Event{Kind: KindStageRequest, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "op": "remove", "user": Person{ID: id64(user)},
	}})
}

// StageRequests is the host's queue, oldest first — the resync when the
// host's screen opens or comes back.
func (s *Service) StageRequests(ctx context.Context, host, roomID int64) ([]StageRequest, error) {
	r := s.get(roomID)
	if r == nil {
		return nil, errGone()
	}
	if r.host != host {
		return nil, httpx.E(http.StatusForbidden, "not_host", "Only the host sees requests.")
	}
	r.pmu.Lock()
	ids := make([]int64, 0, len(r.pending))
	ats := make(map[int64]int64, len(r.pending))
	for u, at := range r.pending {
		ids = append(ids, u)
		ats[u] = at
	}
	r.pmu.Unlock()
	sort.Slice(ids, func(i, j int) bool { return ats[ids[i]] < ats[ids[j]] })
	briefs, err := s.peopleBriefs(ctx, r, ids)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]StageRequest, 0, len(ids))
	for _, u := range ids {
		p := briefs[u]
		p.Role = "viewer"
		out = append(out, StageRequest{User: p, AtMs: ats[u]})
	}
	return out, nil
}

// AcceptStage seats a requester (or anyone the host picks — an invite is an
// accept without a request). They receive live_guest with a publishing seat.
func (s *Service) AcceptStage(ctx context.Context, host, roomID, user int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can accept co-hosts.")
	}
	if user == host || user == 0 {
		return httpx.E(http.StatusBadRequest, "invalid_user", "Pick someone in the room.")
	}
	blocked, err := s.st.Blocked(ctx, host, user)
	if err != nil {
		return mapErr(err)
	}
	if blocked {
		return httpx.E(http.StatusForbidden, "blocked", "You cannot invite this account.")
	}
	n, err := s.sit(r, user, 0)
	if err != nil {
		return err
	}
	token, url, err := s.rooms.Token(s.guestGrant(r, user), s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: guest token", "err", err)
		s.stand(r, user, livetime.ReasonStand)
		return errUnavailable()
	}
	s.hub.Publish(user, live.Event{Kind: KindGuest, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "seat": n, "sfu": call.RoomJoin{URL: url, Token: token, Room: r.name},
	}})
	return nil
}

// RejectStage drops a request and tells the requester.
func (s *Service) RejectStage(host, roomID, user int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can decline co-hosts.")
	}
	r.pmu.Lock()
	_, had := r.pending[user]
	delete(r.pending, user)
	r.pmu.Unlock()
	if had {
		s.hub.Publish(user, live.Event{Kind: KindStageDenied, Rev: time.Now().UnixMilli(), Data: map[string]any{
			"room_id": id64(r.id),
		}})
	}
	return nil
}

// DropStage takes a member off the stage. They stay in the room as a viewer:
// the frame they get carries a subscribe-only seat.
func (s *Service) DropStage(host, roomID, user int64) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if r.host != host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can remove co-hosts.")
	}
	if !s.stand(r, user, livetime.ReasonKicked) {
		return nil
	}
	s.hub.Publish(user, live.Event{Kind: KindStageOff, Rev: time.Now().UnixMilli(), Data: map[string]any{
		"room_id": id64(r.id), "reason": "host_dropped", "sfu": s.viewerSeat(r, user),
	}})
	return nil
}

// ─── seats (audio) and self-service ──────────────────────────────────────────

// TakeSeat sits a viewer on an audio seat (want: 1..seats-1, or 0 for the
// first free one). Open door: no request, no host tap. A keep-open host who
// left and taps a seat again is put back on the host seat with live-time
// counting — no End + Start required.
func (s *Service) TakeSeat(ctx context.Context, user, roomID int64, want int) (StageSeat, error) {
	r := s.get(roomID)
	if r == nil {
		return StageSeat{}, errGone()
	}
	if user == r.host {
		if !r.parked() {
			return StageSeat{}, httpx.E(http.StatusBadRequest, "is_host", "You are the host.")
		}
		if !r.isInside(user) {
			return StageSeat{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
		}
		if err := s.resumeParkedHost(ctx, r); err != nil {
			return StageSeat{}, err
		}
		return s.hostSeatDoor(r)
	}
	if r.kind != "audio" {
		return StageSeat{}, httpx.E(http.StatusBadRequest, "ask_host", "Ask the host to join as a co-host.")
	}
	if !r.isInside(user) {
		return StageSeat{}, httpx.E(http.StatusForbidden, "not_in_room", "Join the live first.")
	}
	blocked, err := s.st.Blocked(ctx, r.host, user)
	if err != nil {
		return StageSeat{}, mapErr(err)
	}
	if blocked {
		return StageSeat{}, httpx.E(http.StatusForbidden, "blocked", "You cannot join this stage.")
	}
	n, err := s.sit(r, user, want)
	if err != nil {
		return StageSeat{}, err
	}
	token, url, err := s.rooms.Token(s.guestGrant(r, user), s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: seat token", "err", err)
		s.stand(r, user, livetime.ReasonStand)
		return StageSeat{}, errUnavailable()
	}
	return StageSeat{Seat: n, SFU: call.RoomJoin{URL: url, Token: token, Room: r.name}}, nil
}

// LeaveStage steps a member down; they keep watching. The answer is a
// subscribe-only seat for the device to fall back to.
func (s *Service) LeaveStage(user, roomID int64) (call.RoomJoin, error) {
	r := s.get(roomID)
	if r == nil {
		return call.RoomJoin{}, errGone()
	}
	if user == r.host && !r.parked() {
		return call.RoomJoin{}, httpx.E(http.StatusBadRequest, "is_host", "End the live to leave.")
	}
	s.stand(r, user, livetime.ReasonStand)
	return s.viewerSeat(r, user), nil
}

// SetStageMuted records a member's (or the host's) mic state so every seat
// box shows it. The mute itself happens on the device's track.
func (s *Service) SetStageMuted(user, roomID int64, muted bool) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	r.pmu.Lock()
	changed := false
	if user == r.host {
		changed = r.hostMuted != muted
		r.hostMuted = muted
	} else if st, ok := r.guests[user]; ok {
		changed = st.muted != muted
		st.muted = muted
	} else {
		r.pmu.Unlock()
		return httpx.E(http.StatusConflict, "not_on_stage", "You are not on stage.")
	}
	r.pmu.Unlock()
	if changed {
		s.pushStage(r)
		if user == r.host {
			s.syncHostMediaTime(r)
		}
	}
	return nil
}

// SetStageCam records a publisher's own camera state so every device draws
// their tile right: their profile picture while it is off, their stream once
// they turn it on. The camera itself is published by their device.
//
// The host reports their own camera so live-time can freeze while it is off.
// A co-host's camera is their own button; the host's guest-cam rule is only
// the door. Turning one on while the room keeps guest cameras closed is
// refused — the SFU would drop the track anyway, and every other device would
// be left drawing a black tile for someone who is not publishing.
func (s *Service) SetStageCam(user, roomID int64, on bool) error {
	r := s.get(roomID)
	if r == nil {
		return errGone()
	}
	if user == r.host {
		if r.kind != "video" {
			return nil
		}
		r.pmu.Lock()
		off := !on
		changed := r.hostCamOff != off
		r.applyHostCam(off, time.Now().UnixMilli())
		r.pmu.Unlock()
		if changed {
			s.pushStage(r)
			s.syncHostMediaTime(r)
		}
		return nil
	}
	r.pmu.Lock()
	st, up := r.guests[user]
	if !up {
		r.pmu.Unlock()
		return httpx.E(http.StatusConflict, "not_on_stage", "You are not on stage.")
	}
	if on && (r.kind != "video" || !r.guestCam) {
		r.pmu.Unlock()
		return httpx.E(http.StatusForbidden, "camera_closed", "The host has co-host cameras turned off.")
	}
	changed := st.cam != on
	st.cam = on
	r.pmu.Unlock()
	if changed {
		s.pushStage(r)
	}
	return nil
}

// SetSeatLock locks or unlocks audio seats so nobody can sit on them — one
// seat held for a friend, or (all) the whole row while the host talks. Host
// or moderator only, enforced here; a member already sitting is never
// ejected by a lock, it bites once the seat is empty. The room learns from
// the next stage frame; the caller gets the fresh view to settle at once.
func (s *Service) SetSeatLock(ctx context.Context, user, roomID int64, seatN int, locked, all bool) (StageView, error) {
	r := s.get(roomID)
	if r == nil {
		return StageView{}, errGone()
	}
	if r.kind != "audio" {
		return StageView{}, httpx.E(http.StatusBadRequest, "not_audio", "Only audio rooms have seats to lock.")
	}
	if user != r.host && !s.isMod(ctx, r, user) {
		return StageView{}, httpx.E(http.StatusForbidden, "not_allowed", "Only the host or a moderator can lock seats.")
	}
	r.pmu.Lock()
	before := r.lockedSeats
	switch {
	case all && locked:
		var m int64
		for i := 1; i < r.seats; i++ {
			m |= 1 << uint(i)
		}
		r.lockedSeats = m
	case all:
		r.lockedSeats = 0
	default:
		if seatN < 1 || seatN >= r.seats {
			r.pmu.Unlock()
			return StageView{}, httpx.E(http.StatusBadRequest, "no_such_seat", "That seat does not exist.")
		}
		if locked {
			r.lockedSeats |= 1 << uint(seatN)
		} else {
			r.lockedSeats &^= 1 << uint(seatN)
		}
	}
	mask := r.lockedSeats
	r.pmu.Unlock()
	if mask != before {
		// Persist off the caller's path: a DB blip never blocks the lock the
		// room already enforces — a restart loses at worst this one change.
		go func() {
			wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := s.st.SetLiveRoomLocks(wctx, r.id, mask); err != nil {
				slog.Warn("live: seat locks write", "room", r.id, "err", err)
			}
		}()
		s.pushStage(r)
	}
	return s.stageView(ctx, r), nil
}

// ─── internals ───────────────────────────────────────────────────────────────

// sit puts user on a seat. want 0 = first free; a video room ignores want and
// numbers co-hosts in arrival order. Returns the seat taken.
func (s *Service) sit(r *room, user int64, want int) (int, error) {
	now := time.Now()
	r.pmu.Lock()
	if r.ended.Load() {
		r.pmu.Unlock()
		return 0, errGone()
	}
	if st, up := r.guests[user]; up {
		r.pmu.Unlock()
		return st.seat, nil // already up: same seat, no second row
	}
	if len(r.guests) >= r.stageCap() {
		r.pmu.Unlock()
		return 0, httpx.E(http.StatusConflict, "stage_full", "The stage is full.")
	}
	taken := make(map[int]struct{}, len(r.guests))
	for _, st := range r.guests {
		taken[st.seat] = struct{}{}
	}
	n := 0
	if r.kind == "audio" && want > 0 {
		if want >= r.seats {
			r.pmu.Unlock()
			return 0, httpx.E(http.StatusBadRequest, "no_such_seat", "That seat does not exist.")
		}
		// Enforced here, not in the UI: a locked seat refuses everyone
		// whatever device they tapped from. The host's invite (AcceptStage)
		// lands on the auto-pick path below, which skips locks the same way.
		if r.lockedSeats&(1<<uint(want)) != 0 {
			r.pmu.Unlock()
			return 0, httpx.E(http.StatusForbidden, "seat_locked", "That seat is locked.")
		}
		if _, busy := taken[want]; busy {
			r.pmu.Unlock()
			return 0, httpx.E(http.StatusConflict, "seat_taken", "Someone just took that seat.")
		}
		n = want
	} else {
		sawLocked := false
		for i := 1; i <= r.stageCap(); i++ {
			if _, busy := taken[i]; busy {
				continue
			}
			if r.kind == "audio" && r.lockedSeats&(1<<uint(i)) != 0 {
				sawLocked = true
				continue
			}
			n = i
			break
		}
		if n == 0 {
			r.pmu.Unlock()
			// Every free seat was a locked one: say so — "full" would send
			// the person hunting for a seat that is deliberately held.
			if sawLocked {
				return 0, httpx.E(http.StatusForbidden, "seat_locked", "The host locked the seats.")
			}
			return 0, httpx.E(http.StatusConflict, "stage_full", "The stage is full.")
		}
	}
	row := s.ids()
	// Reserve the seat first so a second sit in flight sees it taken; the
	// seat row and the co-host's time row then commit together. If that
	// fails the reservation is released and the caller gets the error.
	r.guests[user] = &seat{seat: n, satAt: now.UnixMilli(), row: row}
	delete(r.pending, user)
	r.pmu.Unlock()

	// Keep-open host return-to-seat goes through TakeSeat/RequestStage →
	// resumeParkedHost (host token + RoleHost time). Never open a co-host
	// segment for the room owner — that would refuse hosting_elsewhere.
	if user == r.host {
		r.pmu.Lock()
		if st, ok := r.guests[user]; ok && st.row == row {
			delete(r.guests, user)
		}
		r.pmu.Unlock()
		s.pushStage(r)
		return 0, httpx.E(http.StatusBadRequest, "is_host", "Return to the host seat to resume live time.")
	}

	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	opened, err := s.lt.Open(wctx, livetime.OpenInput{
		UserID: user, RoomID: r.id, Role: livetime.RoleCohost, Kind: r.kind, RoomStart: r.started, Now: now, SeatRow: row,
	}, func(ctx context.Context, db store.DB) error {
		return s.st.OpenSeatSessionTx(ctx, db, row, r.id, user, n, now)
	})
	cancel()
	if err != nil {
		r.pmu.Lock()
		if st, ok := r.guests[user]; ok && st.row == row {
			delete(r.guests, user)
		}
		r.pmu.Unlock()
		if livetime.IsConflict(err) {
			return 0, err // hosting_elsewhere: their own live is still open
		}
		slog.Error("live: seat open", "room", r.id, "user", user, "err", err)
		return 0, errUnavailable()
	}
	if opened.MovedFromRoom != 0 && opened.MovedFromRoom != r.id {
		// They were on another stage in this process: that seat frees now
		// (the ledger already closed it in the same transaction).
		if other := s.get(opened.MovedFromRoom); other != nil {
			other.pmu.Lock()
			_, was := other.guests[user]
			delete(other.guests, user)
			other.pmu.Unlock()
			if was {
				s.pushStage(other)
				s.hub.Publish(user, live.Event{Kind: KindStageOff, Rev: now.UnixMilli(), Data: map[string]any{
					"room_id": id64(other.id), "reason": "moved", "sfu": s.viewerSeat(other, user),
				}})
			}
		}
	}
	r.pmu.Lock()
	// Sitting is a publishing seat on the SFU whatever door they came in by.
	if p, ok := r.present[user]; ok && p.mode != "sfu" {
		p.mode = "sfu"
		r.sfuSeats.Add(1)
	}
	r.pmu.Unlock()
	s.pushStage(r)
	s.rewardHint(user)
	return n, nil
}

// stand takes user off the stage. False when they were not on it. reason is
// the ledger's end reason (stand · kicked · cohost_lost).
func (s *Service) stand(r *room, user int64, reason string) bool {
	r.pmu.Lock()
	st, up := r.guests[user]
	if up {
		delete(r.guests, user)
	}
	r.pmu.Unlock()
	if !up {
		return false
	}
	if user == r.host {
		s.pushStage(r)
		return true
	}
	now := time.Now()
	wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.lt.CloseUser(wctx, user, r.id, reason, now, func(ctx context.Context, db store.DB) error {
		if st.row == 0 {
			return nil
		}
		return s.st.CloseSeatSessionTx(ctx, db, st.row, now)
	}); err != nil {
		// The time row stays open and the reconciler / room end closes it
		// under the presence rule; the seat itself is free now.
		slog.Error("live: seat close", "room", r.id, "user", user, "err", err)
	} else {
		s.rewardHint(user)
	}
	s.pushStage(r)
	return true
}

// viewerSeat mints a subscribe-only door for someone stepping down. Empty
// when the SFU is unreachable; the device then falls back through Join.
func (s *Service) viewerSeat(r *room, user int64) call.RoomJoin {
	if s.rooms == nil {
		return call.RoomJoin{}
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(user), Name: "viewer", Publish: false, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		return call.RoomJoin{}
	}
	return call.RoomJoin{URL: url, Token: token, Room: r.name}
}

// stageCoins credits a gift to the receiver's seat box: the raw coin spend
// and the diamonds the split actually paid them (what the box displays).
// Only stage members have a box; a gift to a viewer moves nothing here.
func (s *Service) stageCoins(r *room, receiver, coins, diamonds int64) {
	if coins <= 0 && diamonds <= 0 {
		return
	}
	if receiver == r.host {
		r.hostCoins.Add(coins)
		r.hostDiamonds.Add(diamonds)
		s.pushStage(r)
		return
	}
	r.pmu.Lock()
	st, up := r.guests[receiver]
	if up {
		st.coins += coins
		st.diamonds += diamonds
	}
	r.pmu.Unlock()
	if up {
		s.pushStage(r)
	}
}

// pushStage schedules one stage frame for the room, coalescing everything
// that changes within stageMinGap into the trailing frame. Never on the
// caller's path.
func (s *Service) pushStage(r *room) {
	if s.hub == nil {
		return
	}
	if !r.stageDue.CompareAndSwap(false, true) {
		return // a frame is already on its way and will carry this change
	}
	go func() {
		wait := stageMinGap.Milliseconds() - (time.Now().UnixMilli() - r.lastStage.Load())
		if wait > 0 {
			time.Sleep(time.Duration(wait) * time.Millisecond)
		}
		r.stageDue.Store(false)
		r.lastStage.Store(time.Now().UnixMilli())
		if r.ended.Load() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		v := s.stageView(ctx, r)
		cancel()
		s.hub.PublishRoom(r.id, live.Event{Kind: KindStage, Rev: v.Rev, Data: v})
	}()
}

// stageView builds the snapshot: host at seat 0, then members by seat.
func (s *Service) stageView(ctx context.Context, r *room) StageView {
	r.pmu.Lock()
	ids := make([]int64, 0, len(r.guests))
	seats := make(map[int64]seat, len(r.guests))
	for u, st := range r.guests {
		ids = append(ids, u)
		seats[u] = *st
	}
	total, req, hostMuted, hostCamOff, guestCam := r.seats, r.stageReq, r.hostMuted, r.hostCamOff, r.guestCam
	lockMask := r.lockedSeats
	r.pmu.Unlock()
	if r.kind != "audio" {
		total = 1 + maxVideoStage
	}
	var locked []int
	parked := r.hostParked.Load()
	if parked {
		locked = append(locked, 0)
	}
	for i := 1; i < total; i++ {
		if lockMask&(1<<uint(i)) != 0 {
			locked = append(locked, i)
		}
	}

	briefs, err := s.peopleBriefs(ctx, r, ids)
	if err != nil {
		briefs = map[int64]Person{}
	}
	members := make([]StageMember, 0, 1+len(ids))
	hp := hostPerson(r.hostBrief())
	hp.Role = "host"
	members = append(members, StageMember{
		User: hp, Seat: 0, Muted: hostMuted, Cam: r.kind == "video" && !parked && !hostCamOff,
		SatAtMs: r.started.UnixMilli(), Coins: r.hostCoins.Load(), Diamonds: r.hostDiamonds.Load(),
	})
	for _, u := range ids {
		p, ok := briefs[u]
		if !ok {
			p = Person{ID: id64(u)}
		}
		p.Role = "guest"
		st := seats[u]
		members = append(members, StageMember{
			User: p, Seat: st.seat, Muted: st.muted, Cam: st.cam,
			SatAtMs: st.satAt, Coins: st.coins, Diamonds: st.diamonds,
		})
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Seat < members[j].Seat })
	return StageView{
		RoomID: id64(r.id), Kind: r.kind, Seats: total, Requests: req, GuestCam: guestCam, Members: members,
		LockedSeats: locked,
		Rev:         time.Now().UnixMilli(),
	}
}
