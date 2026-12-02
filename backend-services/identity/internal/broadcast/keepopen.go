package broadcast

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/call"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/push"
	"xani.dev/pkg/httpx"
)

// KeyKeepOpenRoleIDs is the dashboard CSV of role ids that may leave a
// room they created without closing it. Empty = nobody. Roles are data.
const KeyKeepOpenRoleIDs = "live.keep_open_role_ids"

// KeyKeepOpenLimits is JSON {roleId: seconds}. 0 or omitted = no auto-close
// after that role leaves a keep-open room. Default for every role is 0.
const KeyKeepOpenLimits = "live.keep_open_limits"

// maxKeepOpenLeave is the longest leave-seat timer an operator may set.
const maxKeepOpenLeave = 30 * 24 * time.Hour

// KindKeepOpen is the room/host frame when the keep-open toggle or park
// state moves, so every device settles without waiting for a heartbeat.
const KindKeepOpen = "live_keep_open"

func (r *room) parked() bool {
	return r.keepOpen.Load() && r.hostParked.Load()
}

func parseRoleIDCSV(s string) []int16 {
	out := make([]int16, 0, 8)
	seen := map[int16]struct{}{}
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 16)
		if err != nil || n <= 0 {
			continue
		}
		id := int16(n)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func roleOverlap(have, want []int16) bool {
	if len(want) == 0 || len(have) == 0 {
		return false
	}
	set := make(map[int16]struct{}, len(have))
	for _, id := range have {
		set[id] = struct{}{}
	}
	for _, id := range want {
		if _, ok := set[id]; ok {
			return true
		}
	}
	return false
}

func (s *Service) keepOpenRoleIDs() []int16 {
	if s.policy == nil {
		return nil
	}
	return parseRoleIDCSV(s.policy.String(KeyKeepOpenRoleIDs, ""))
}

func parseKeepOpenLimits(raw string) map[int16]time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" {
		return nil
	}
	var obj map[string]int64
	if json.Unmarshal([]byte(raw), &obj) != nil {
		return nil
	}
	out := make(map[int16]time.Duration, len(obj))
	for k, sec := range obj {
		n, err := strconv.ParseInt(strings.TrimSpace(k), 10, 16)
		if err != nil || n <= 0 || sec <= 0 {
			continue
		}
		d := time.Duration(sec) * time.Second
		if d > maxKeepOpenLeave {
			d = maxKeepOpenLeave
		}
		out[int16(n)] = d
	}
	return out
}

func (s *Service) keepOpenLimits() map[int16]time.Duration {
	if s.policy == nil {
		return nil
	}
	return parseKeepOpenLimits(s.policy.String(KeyKeepOpenLimits, ""))
}

func leaveLimitFor(have, want []int16, limits map[int16]time.Duration) time.Duration {
	if len(have) == 0 || len(want) == 0 || len(limits) == 0 {
		return 0
	}
	allow := make(map[int16]struct{}, len(want))
	for _, id := range want {
		allow[id] = struct{}{}
	}
	var min time.Duration
	found := false
	for _, id := range have {
		if _, ok := allow[id]; !ok {
			continue
		}
		lim, ok := limits[id]
		if !ok || lim <= 0 {
			continue
		}
		if !found || lim < min {
			min = lim
			found = true
		}
	}
	if !found {
		return 0
	}
	return min
}

func (s *Service) hostRoleIDs(ctx context.Context, host int64) []int16 {
	if host == 0 || s.st == nil {
		return nil
	}
	have, err := s.st.UserActiveRoleIDs(ctx, host)
	if err != nil {
		slog.Warn("live: keep-open roles", "host", host, "err", err)
		return nil
	}
	return have
}

func (s *Service) rememberKeepRoles(ctx context.Context, r *room) []int16 {
	if r == nil {
		return nil
	}
	have := s.hostRoleIDs(ctx, r.host)
	if have != nil {
		r.keepRoles.Store(append([]int16(nil), have...))
	}
	return have
}

func (s *Service) cachedKeepRoles(r *room) []int16 {
	if r == nil {
		return nil
	}
	v, _ := r.keepRoles.Load().([]int16)
	return v
}

func (s *Service) keepOpenLeaveLimit(r *room) time.Duration {
	return leaveLimitFor(s.cachedKeepRoles(r), s.keepOpenRoleIDs(), s.keepOpenLimits())
}

// HostMayKeepOpen is true when the host holds at least one dashboard-listed
// role. Empty list is fail-closed: nobody gets the toggle. One membership
// read, not on the heartbeat path.
func (s *Service) HostMayKeepOpen(ctx context.Context, host int64) bool {
	want := s.keepOpenRoleIDs()
	if len(want) == 0 || host == 0 {
		return false
	}
	return roleOverlap(s.hostRoleIDs(ctx, host), want)
}

// SetKeepOpen is the three-dot toggle (host) or the console override (admin).
// Turning it on requires an allowed role unless admin is true. Turning it off
// never unparks: a room already left-open stays until End.
func (s *Service) SetKeepOpen(ctx context.Context, user, roomID int64, on, admin bool) error {
	r := s.get(roomID)
	if r == nil || r.ended.Load() {
		return errGone()
	}
	if !admin && user != r.host {
		return httpx.E(http.StatusForbidden, "not_host", "Only the host can change this.")
	}
	if on && !admin && !s.HostMayKeepOpen(ctx, r.host) {
		return httpx.E(http.StatusForbidden, "keep_open_forbidden",
			"Your role cannot leave a room open.")
	}
	if r.keepOpen.Load() == on {
		s.pushKeepOpen(r)
		return nil
	}
	r.keepOpen.Store(on)
	s.persistKeepOpen(r)
	s.pushKeepOpen(r)
	return nil
}

// parkNudgeEvery is how often a keep-open host who left their seat is told
// that live time is not counting and to come back.
const parkNudgeEvery = 10 * time.Minute

// park keeps the room live after the host walks out: no live_ended, no
// directory remove. Viewers and other sitters stay. Host live-time stops at
// once — minutes only count while they are on the host seat. Callers already
// checked keepOpen.
func (s *Service) park(r *room) {
	if r == nil || r.ended.Load() {
		return
	}
	if !r.hostParked.CompareAndSwap(false, true) {
		return
	}
	r.keepOpen.Store(true)
	now := time.Now()
	r.hostParkedAt.CompareAndSwap(0, now.UnixMilli())
	r.parkNudgeAt.Store(0)
	if s.cachedKeepRoles(r) == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		s.rememberKeepRoles(ctx, r)
		cancel()
	}
	if r.quiet.CompareAndSwap(false, true) {
		s.hostState(r, true)
	}
	// Off the seat: freeze host minutes immediately (not after allowance).
	if s.lt != nil {
		wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if _, err := s.lt.CloseUser(wctx, r.host, r.id, livetime.ReasonHostParked, now, nil); err != nil {
			slog.Warn("live: park close host time", "room", r.id, "host", r.host, "err", err)
		} else {
			s.rewardHint(r.host)
		}
		cancel()
	}
	s.persistKeepOpen(r)
	s.pushKeepOpen(r)
	s.pushStage(r)
	s.directory("upsert", s.view(r))
}

func (s *Service) unpark(r *room) {
	if r == nil || !r.hostParked.Swap(false) {
		return
	}
	r.hostParkedAt.Store(0)
	r.parkNudgeAt.Store(0)
	s.stand(r, r.host, "stand")
	if r.quiet.CompareAndSwap(true, false) && !r.ended.Load() {
		s.hostState(r, false)
	}
	s.persistKeepOpen(r)
	s.pushKeepOpen(r)
	s.pushStage(r)
}

// resumeParkedHost puts the host back on the host seat with live-time
// counting. If they were parked, the gap is not counted and the room stays
// open. If they were already on seat (same client_id retry), Open replays
// and Beat refreshes the HUD. Used by Start, TakeSeat, and RequestStage so
// returning never requires End + Start.
func (s *Service) resumeParkedHost(ctx context.Context, r *room) error {
	if r == nil || r.ended.Load() {
		return errGone()
	}
	now := time.Now()
	if r.parked() {
		s.unpark(r)
	}
	r.pmu.Lock()
	blocked := hostTimeBlocked(r.kind, r.hostMuted, r.hostCamOff)
	r.pmu.Unlock()
	if blocked {
		s.pauseHostTime(r)
	} else if s.lt != nil {
		if _, err := s.lt.Open(ctx, livetime.OpenInput{
			UserID: r.host, RoomID: r.id, Role: livetime.RoleHost, Kind: r.kind, RoomStart: r.started, Now: now,
		}, nil); err != nil {
			slog.Error("live: resume open host time", "room", r.id, "host", r.host, "err", err)
			return errUnavailable()
		}
		s.lt.Beat(r.host, r.id, now)
	}
	r.hostSeen.Store(now.UnixMilli())
	if r.hidden.CompareAndSwap(true, false) && !r.ended.Load() {
		s.directory("upsert", s.view(r))
	}
	s.rewardHint(r.host)
	return nil
}

// hostSeatDoor mints the host publish token after a parked return-to-seat.
func (s *Service) hostSeatDoor(r *room) (StageSeat, error) {
	if s.rooms == nil {
		return StageSeat{}, errUnavailable()
	}
	token, url, err := s.rooms.Token(call.RoomGrant{
		Room: r.name, Identity: id64(r.host), Name: "host", Publish: true, Subscribe: true,
	}, s.cfg.TokenTTL)
	if err != nil {
		slog.Error("live: parked host seat token", "room", r.id, "host", r.host, "err", err)
		return StageSeat{}, errUnavailable()
	}
	return StageSeat{Seat: 0, SFU: call.RoomJoin{URL: url, Token: token, Room: r.name}}, nil
}

// nudgeParkedHost tells a keep-open host their room is still live but seat
// time is not counting — push + in-app frame, at most once per parkNudgeEvery.
func (s *Service) nudgeParkedHost(r *room) {
	if r == nil || r.ended.Load() || !r.hostParked.Load() || s.hub == nil {
		return
	}
	now := time.Now().UnixMilli()
	ids := s.keepOpenRoleIDs()
	roles := make([]int, 0, len(ids))
	for _, id := range ids {
		roles = append(roles, int(id))
	}
	s.hub.Publish(r.host, live.Event{Kind: KindKeepOpen, Rev: now, Data: map[string]any{
		"room_id":            id64(r.id),
		"keep_open":          r.keepOpen.Load(),
		"host_parked":        true,
		"nudge":              "return_to_seat",
		"keep_open_role_ids": roles,
	}})
	if s.push == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s.push.Notify(ctx, []int64{r.host}, push.Note{
		Category: push.CatLive,
		Title:    "Your live is still open",
		Body:     "Time is not counting while you are off the seat. Come back to continue.",
		Dest:     "live",
		Params:   map[string]string{"room_id": id64(r.id), "host_id": id64(r.host)},
		Tag:      "live-park-" + id64(r.id),
	})
}

func (s *Service) persistKeepOpen(r *room) {
	if s.st == nil || r == nil {
		return
	}
	go func() {
		wctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var parkedAt time.Time
		if r.hostParked.Load() {
			if ms := r.hostParkedAt.Load(); ms > 0 {
				parkedAt = time.UnixMilli(ms).UTC()
			}
		}
		if err := s.st.SetLiveRoomKeepOpen(wctx, r.id, r.keepOpen.Load(), r.hostParked.Load(), parkedAt); err != nil {
			slog.Warn("live: keep-open write", "room", r.id, "err", err)
		}
	}()
}

func (s *Service) pushKeepOpen(r *room) {
	if r == nil || r.ended.Load() || s.hub == nil {
		return
	}
	now := time.Now().UnixMilli()
	ids := s.keepOpenRoleIDs()
	roles := make([]int, 0, len(ids))
	for _, id := range ids {
		roles = append(roles, int(id))
	}
	s.fanoutRoom(r, live.Event{Kind: KindKeepOpen, Rev: now, Data: map[string]any{
		"room_id":            id64(r.id),
		"keep_open":          r.keepOpen.Load(),
		"host_parked":        r.hostParked.Load(),
		"keep_open_role_ids": roles,
	}}, 0)
}

// BroadcastKeepOpenPolicy tells every current host the dashboard role list
// moved, so the three-dot toggle appears or disappears without a restart.
func (s *Service) BroadcastKeepOpenPolicy() {
	if s.hub == nil {
		return
	}
	ids := s.keepOpenRoleIDs()
	roles := make([]int, 0, len(ids))
	for _, id := range ids {
		roles = append(roles, int(id))
	}
	s.mu.RLock()
	rooms := make([]*room, 0, len(s.open))
	for _, r := range s.open {
		if !r.ended.Load() {
			rooms = append(rooms, r)
		}
	}
	s.mu.RUnlock()
	now := time.Now().UnixMilli()
	for _, r := range rooms {
		s.hub.Publish(r.host, live.Event{Kind: KindKeepOpen, Rev: now, Data: map[string]any{
			"room_id":            id64(r.id),
			"keep_open":          r.keepOpen.Load(),
			"host_parked":        r.hostParked.Load(),
			"keep_open_role_ids": roles,
		}})
	}
}

func (s *Service) leavePresent(r *room, user int64) {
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
	if user != r.host || !r.keepOpen.Load() {
		s.stand(r, user, "stand")
	}
	if asked {
		s.requestGone(r, user)
	}
	if ok {
		r.viewers.Store(n)
		s.pushViewers(r, true)
	}
}
