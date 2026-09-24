package live

import (
	"sync"
	"testing"
)

func TestRoomPublishReachesEveryoneInTheRoomOnly(t *testing.T) {
	hub := NewHub()
	a := hub.SubscribeRoom(100)
	b := hub.SubscribeRoom(100)
	elsewhere := hub.SubscribeRoom(200)
	user := hub.Subscribe(100) // same numeric id in the user space must not collide
	defer a.Close()
	defer b.Close()
	defer elsewhere.Close()
	defer user.Close()

	hub.PublishRoom(100, Event{Kind: "live_gift", Rev: 9})

	for name, sub := range map[string]*Sub{"a": a, "b": b} {
		select {
		case ev := <-sub.Events():
			if ev.Rev != 9 {
				t.Errorf("%s got rev %d", name, ev.Rev)
			}
		default:
			t.Errorf("%s received nothing", name)
		}
	}
	if len(elsewhere.Events()) != 0 {
		t.Error("another room's stream must not see this gift")
	}
	if len(user.Events()) != 0 {
		t.Error("a user topic with the same id must not see a room frame")
	}
	if hub.RoomSubscribers(100) != 2 {
		t.Errorf("room subscribers = %d, want 2", hub.RoomSubscribers(100))
	}
}

func TestRoomCloseEvictsAndLeaveIsIdempotent(t *testing.T) {
	hub := NewHub()
	a := hub.SubscribeRoom(5)
	b := hub.SubscribeRoom(5)
	a.Close()
	a.Close() // twice is fine
	if hub.RoomSubscribers(5) != 1 {
		t.Fatalf("after one leave: %d subs", hub.RoomSubscribers(5))
	}
	hub.CloseRoom(5)
	select {
	case <-b.Done():
	default:
		t.Error("CloseRoom must fire Done on the remaining stream")
	}
	if hub.RoomSubscribers(5) != 0 || hub.roomCount.Load() != 0 {
		t.Errorf("room not fully released: subs=%d count=%d", hub.RoomSubscribers(5), hub.roomCount.Load())
	}
}

func TestRoomPublishNeverBlocksOnAStalledViewer(t *testing.T) {
	hub := NewHub()
	stalled := hub.SubscribeRoom(1)
	defer stalled.Close()
	for i := 0; i < roomQueue+10; i++ {
		hub.PublishRoom(1, Event{Kind: "live_gift", Rev: int64(i)})
	}
	if stalled.Dropped() == 0 {
		t.Error("a stalled room stream must report shed frames")
	}
	// Concurrent publishers and leavers: no deadlock, no panic.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s := hub.SubscribeRoom(1)
			s.Close()
		}()
		go func() {
			defer wg.Done()
			hub.PublishRoom(1, Event{Kind: "live_gift"})
		}()
	}
	wg.Wait()
}
