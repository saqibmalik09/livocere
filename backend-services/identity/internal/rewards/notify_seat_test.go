package rewards

import "testing"

func TestSeatGatedLiveNotice(t *testing.T) {
	if !seatGatedLiveNotice(ChanPush) {
		t.Fatal("push must be seat-gated")
	}
	if !seatGatedLiveNotice(ChanToast) {
		t.Fatal("live toast must be seat-gated")
	}
	if seatGatedLiveNotice(ChanNotic) {
		t.Fatal("inbox notice must not be seat-gated")
	}
	if seatGatedLiveNotice("") {
		t.Fatal("unknown channel must not be seat-gated")
	}
}
