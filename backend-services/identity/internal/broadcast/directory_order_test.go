package broadcast

import (
	"testing"
	"time"
)

func dirRoom(id int64, kind string, viewers int64, started time.Time, inPK bool) *room {
	r := &room{id: id, kind: kind, started: started}
	r.viewers.Store(viewers)
	if inPK {
		r.pk.Store(&pkBattle{id: id})
	}
	return r
}

func TestDirectoryOrder(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	newer := t0.Add(time.Minute)
	rooms := []*room{
		dirRoom(1, "video", 1_000_000, t0, false),
		dirRoom(2, "audio", 1_000_000, t0, false),
		dirRoom(3, "video", 10, t0, true),
		dirRoom(4, "video", 5, t0, false),
		dirRoom(5, "audio", 50, t0, false),
		dirRoom(6, "video", 100, t0, true),
		dirRoom(7, "game", 9_000_000, t0, false),
		dirRoom(8, "video", 5, newer, false),
	}
	sortDirectory(rooms)
	want := []int64{6, 3, 1, 8, 4, 2, 5, 7}
	if len(rooms) != len(want) {
		t.Fatalf("len=%d want %d", len(rooms), len(want))
	}
	for i, id := range want {
		if rooms[i].id != id {
			got := make([]int64, len(rooms))
			for j, r := range rooms {
				got[j] = r.id
			}
			t.Fatalf("order=%v want %v (at %d got %d)", got, want, i, rooms[i].id)
		}
	}
}

func TestDirectoryOrderKeys(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	pk10 := dirRoom(1, "video", 10, t0, true)
	video1M := dirRoom(2, "video", 1_000_000, t0, false)
	video5 := dirRoom(3, "video", 5, t0, false)
	audio1M := dirRoom(4, "audio", 1_000_000, t0, false)
	pk100 := dirRoom(5, "video", 100, t0, true)
	unknown := dirRoom(6, "other", 9_000_000, t0, false)

	if !lessDirectory(pk10, video1M) {
		t.Fatal("PK 10 viewers must sit above video 1M")
	}
	if !lessDirectory(video5, audio1M) {
		t.Fatal("video 5 viewers must sit above audio 1M")
	}
	if !lessDirectory(pk100, pk10) {
		t.Fatal("within PK, higher viewers first")
	}
	if !lessDirectory(audio1M, unknown) {
		t.Fatal("unknown kind last")
	}
	if lessDirectory(video1M, pk10) {
		t.Fatal("video must not outrank PK")
	}
}

func TestOpenWindowsPKAheadOfPopularVideo(t *testing.T) {
	t0 := time.Unix(1_700_000_000, 0)
	s := &Service{open: map[int64]*room{}}
	s.open[1] = dirRoom(1, "video", 1_000_000, t0, false)
	s.open[2] = dirRoom(2, "audio", 2_000_000, t0, false)
	s.open[3] = dirRoom(3, "video", 10, t0, true)
	out := s.Open(t.Context(), 0, 2)
	if len(out) != 2 {
		t.Fatalf("len=%d want 2", len(out))
	}
	if out[0].ID != "3" || out[0].Pk == nil {
		t.Fatalf("first=%+v want PK room 3", out[0])
	}
	if out[1].ID != "1" {
		t.Fatalf("second=%s want video 1", out[1].ID)
	}
}
