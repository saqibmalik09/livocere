package broadcast

import (
	"testing"
	"time"
)

func TestHostLive(t *testing.T) {
	s := &Service{
		open:   map[int64]*room{},
		byHost: map[int64]int64{},
	}
	if _, ok := s.HostLive(0); ok {
		t.Fatal("zero host")
	}
	if _, ok := s.HostLive(1); ok {
		t.Fatal("empty")
	}
	r := &room{id: 9, host: 1, kind: "audio", started: time.Now(), guests: map[int64]*seat{}}
	s.open[9] = r
	s.byHost[1] = 9
	view, ok := s.HostLive(1)
	if !ok || view.ID != "9" || view.Kind != "audio" || !view.Live {
		t.Fatalf("got %+v ok=%v", view, ok)
	}
	r.hidden.Store(true)
	if _, ok := s.HostLive(1); ok {
		t.Fatal("hidden")
	}
	r.hidden.Store(false)
	r.ended.Store(true)
	if _, ok := s.HostLive(1); ok {
		t.Fatal("ended")
	}
}
