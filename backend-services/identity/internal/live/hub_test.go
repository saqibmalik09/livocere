package live

import "testing"

func TestPublishReachesEveryDeviceOfOneUser(t *testing.T) {
	hub := NewHub()
	phone := hub.Subscribe(7)
	tablet := hub.Subscribe(7)
	other := hub.Subscribe(8)
	defer phone.Close()
	defer tablet.Close()
	defer other.Close()

	hub.Publish(7, Event{Kind: KindProfile, Rev: 3})

	for name, sub := range map[string]*Sub{"phone": phone, "tablet": tablet} {
		select {
		case ev := <-sub.Events():
			if ev.Rev != 3 {
				t.Errorf("%s got rev %d", name, ev.Rev)
			}
		default:
			t.Errorf("%s received nothing", name)
		}
	}
	if len(other.Events()) != 0 {
		t.Error("another account's stream must not see this event")
	}
}

func TestPublishShedsOldestWhenSubscriberStalls(t *testing.T) {
	hub := NewHub()
	sub := hub.Subscribe(1)
	defer sub.Close()

	// Nobody is draining: the queue fills, then every further event costs the
	// oldest one instead of blocking the publisher.
	for i := 0; i < queue+5; i++ {
		hub.Publish(1, Event{Kind: KindWallet, Rev: int64(i)})
	}
	if sub.Dropped() == 0 {
		t.Error("a stalled subscriber should be told it lost events")
	}
	if len(sub.Events()) > queue {
		t.Errorf("queue grew to %d, cap is %d", len(sub.Events()), queue)
	}
	// The newest state must survive; a stale balance is the failure we care about.
	var last int64
	for len(sub.Events()) > 0 {
		last = (<-sub.Events()).Rev
	}
	if last != int64(queue+4) {
		t.Errorf("newest event kept = %d, want %d", last, queue+4)
	}
}

func TestSubscribeEvictsOldestDeviceAtCap(t *testing.T) {
	hub := NewHub()
	first := hub.Subscribe(42)
	for i := 1; i < perTopic; i++ {
		defer hub.Subscribe(42).Close()
	}
	newest := hub.Subscribe(42) // one past the cap
	defer newest.Close()

	select {
	case <-first.Done():
	default:
		t.Error("the oldest stream should have been evicted")
	}
	if got := hub.Subscribers(42); got != perTopic {
		t.Errorf("subscribers = %d, want %d", got, perTopic)
	}
}

func TestCloseIsIdempotent(t *testing.T) {
	hub := NewHub()
	sub := hub.Subscribe(5)
	sub.Close()
	sub.Close()
	if got := hub.Subscribers(5); got != 0 {
		t.Errorf("subscribers = %d, want 0", got)
	}
	// A publish after the last subscriber left must be a no-op, not a panic.
	hub.Publish(5, Event{Kind: KindProfile})
}
