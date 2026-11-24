package broadcast

import (
	"context"
	"testing"
	"time"
)

func TestRoleOverlap(t *testing.T) {
	if roleOverlap(nil, []int16{2}) {
		t.Fatal("empty have")
	}
	if roleOverlap([]int16{1, 2}, nil) {
		t.Fatal("empty want")
	}
	if !roleOverlap([]int16{1, 4, 7}, []int16{4, 9}) {
		t.Fatal("overlap")
	}
	if roleOverlap([]int16{1, 2}, []int16{8}) {
		t.Fatal("no overlap")
	}
}

func TestParseRoleIDCSV(t *testing.T) {
	got := parseRoleIDCSV(" 3, 3, x, 0, 12 ")
	if len(got) != 2 || got[0] != 3 || got[1] != 12 {
		t.Fatalf("got %v", got)
	}
}

func TestSweepKeepsOpenRoom(t *testing.T) {
	s := &Service{
		open:   map[int64]*room{},
		byHost: map[int64]int64{},
	}
	r := newRoom(11, 7, "video", "t", time.Now().Add(-10*time.Minute), "", "", HostBrief{})
	r.keepOpen.Store(true)
	r.hostSeen.Store(time.Now().Add(-10 * time.Minute).UnixMilli())
	s.open[11] = r
	s.byHost[7] = 11
	s.sweep()
	if r.ended.Load() {
		t.Fatal("keep-open room must not host_lost")
	}
	if r.hidden.Load() {
		t.Fatal("keep-open room must stay listed")
	}
	if !r.hostParked.Load() {
		t.Fatal("keep-open host past grace must park")
	}
	if !r.quiet.Load() {
		t.Fatal("viewers should see the host as away")
	}
}

func TestLeaveParksKeepOpenHost(t *testing.T) {
	s := &Service{
		open:   map[int64]*room{},
		byHost: map[int64]int64{},
		hub:    nil,
	}
	r := newRoom(13, 9, "audio", "t", time.Now(), "", "", HostBrief{ID: "9"})
	r.keepOpen.Store(true)
	r.guests[42] = &seat{seat: 1, satAt: time.Now().UnixMilli()}
	r.briefs[42] = Person{ID: "42"}
	s.open[13] = r
	s.byHost[9] = 13
	s.Leave(9, 13)
	if r.ended.Load() {
		t.Fatal("parked room must stay open")
	}
	if !r.hostParked.Load() {
		t.Fatal("host must be parked")
	}
	if r.guests[42] == nil {
		t.Fatal("other sitters must stay on their seats")
	}
	v := s.stageView(context.Background(), r)
	foundHost := false
	for _, m := range v.Members {
		if m.Seat == 0 {
			foundHost = true
		}
	}
	if !foundHost {
		t.Fatal("host must stay on seat 0")
	}
}

func TestParseKeepOpenLimits(t *testing.T) {
	got := parseKeepOpenLimits(`{"5": 0, "12": 1800, "x": 9}`)
	if len(got) != 1 || got[12] != 30*time.Minute {
		t.Fatalf("got %v", got)
	}
	if parseKeepOpenLimits("") != nil {
		t.Fatal("empty")
	}
}

func TestResumeParkedHostClearsPark(t *testing.T) {
	s := &Service{
		open:   map[int64]*room{},
		byHost: map[int64]int64{},
	}
	r := newRoom(21, 3, "audio", "t", time.Now(), "", "", HostBrief{ID: "3"})
	r.keepOpen.Store(true)
	r.hostParked.Store(true)
	r.hostParkedAt.Store(time.Now().UnixMilli())
	r.quiet.Store(true)
	s.open[21] = r
	s.byHost[3] = 21
	// No livetime service: resume still unparks so Beat can run after Open is wired.
	if err := s.resumeParkedHost(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if r.hostParked.Load() {
		t.Fatal("host must be unparked on seat return")
	}
	if r.quiet.Load() {
		t.Fatal("host must not stay away after seat return")
	}
}

func TestLeaveLimitFor(t *testing.T) {
	have := []int16{5, 12}
	want := []int16{5, 12, 9}
	if d := leaveLimitFor(have, want, nil); d != 0 {
		t.Fatal("no limits")
	}
	if d := leaveLimitFor(have, want, map[int16]time.Duration{12: time.Hour, 5: 10 * time.Minute}); d != 10*time.Minute {
		t.Fatalf("shortest, got %s", d)
	}
	if d := leaveLimitFor(have, want, map[int16]time.Duration{9: time.Hour}); d != 0 {
		t.Fatal("no overlapping limited role")
	}
}

func TestHostLiveKeepOpenHidden(t *testing.T) {
	s := &Service{open: map[int64]*room{}, byHost: map[int64]int64{}}
	r := &room{id: 9, host: 1, kind: "audio", started: time.Now(), guests: map[int64]*seat{}}
	s.open[9] = r
	s.byHost[1] = 9
	r.hidden.Store(true)
	if _, ok := s.HostLive(1); ok {
		t.Fatal("hidden without keep-open")
	}
	r.keepOpen.Store(true)
	if _, ok := s.HostLive(1); !ok {
		t.Fatal("keep-open hidden room is still the host's live")
	}
}
