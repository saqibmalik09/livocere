package pkrank

import (
	"testing"

	"xani.dev/identity/internal/store"
)

func TestClassifySide(t *testing.T) {
	gate := &store.PkRankLevel{MinReceivedCoins: 4500, MinSentCoins: 0}
	sentGate := &store.PkRankLevel{MinReceivedCoins: 0, MinSentCoins: 1000}

	tests := []struct {
		name   string
		full   bool
		end    string
		winner int
		left   bool
		recv   int64
		sent   int64
		gate   *store.PkRankLevel
		want   classed
	}{
		{
			name: "end pk too short",
			full: false, end: EndStopped, winner: 1, left: true, recv: 9000,
			want: classed{result: ResultCancelled, skip: SkipCancelled},
		},
		{
			name: "opponent left too short",
			full: false, end: EndHostLeft, winner: 1, left: true,
			want: classed{result: ResultCancelled, skip: SkipOpponentLeft},
		},
		{
			name: "timer too short",
			full: false, winner: 1, left: true,
			want: classed{result: ResultCancelled, skip: SkipTooShort},
		},
		{
			name: "draw",
			full: true, winner: 0, left: true,
			want: classed{result: ResultDraw, skip: SkipDraw},
		},
		{
			name: "loss",
			full: true, winner: 2, left: true,
			want: classed{result: ResultLoss, skip: SkipLoss},
		},
		{
			name: "win counted no gate",
			full: true, winner: 1, left: true, recv: 10,
			want: classed{result: ResultWin, counted: true},
		},
		{
			name: "win counted gift gate met",
			full: true, winner: 1, left: true, recv: 4500, gate: gate,
			want: classed{result: ResultWin, counted: true},
		},
		{
			name: "win gift min miss",
			full: true, winner: 1, left: true, recv: 120, gate: gate,
			want: classed{result: ResultWin, skip: SkipGiftMin, needRecv: 4500},
		},
		{
			name: "win sent gate miss",
			full: true, winner: 2, left: false, recv: 0, sent: 50, gate: sentGate,
			want: classed{result: ResultWin, skip: SkipGiftMin, needSent: 1000},
		},
		{
			name: "right side win",
			full: true, winner: 2, left: false, recv: 4500, gate: gate,
			want: classed{result: ResultWin, counted: true},
		},
		{
			name: "end pk at full duration still a win",
			full: true, end: EndStopped, winner: 1, left: true, recv: 4500, gate: gate,
			want: classed{result: ResultWin, counted: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifySide(tt.full, tt.end, tt.winner, tt.left, tt.recv, tt.sent, tt.gate)
			if got != tt.want {
				t.Fatalf("got %+v want %+v", got, tt.want)
			}
		})
	}
}

func TestMatchReasonText(t *testing.T) {
	got := matchReasonText(store.PkWin{
		ElapsedSec: 45, DurationSec: 300, Result: ResultCancelled, SkipReason: SkipCancelled,
	}, 300)
	if got != "Ended early (End PK) after 45s; Random PK must run 5m." {
		t.Fatalf("cancelled: %q", got)
	}
	got = matchReasonText(store.PkWin{
		Result: ResultWin, SkipReason: SkipGiftMin,
		ReceivedDiamonds: 120, GateNeedReceived: 4500,
	}, 300)
	if got != "Win not counted: need 4500 diamonds received (got 120)." {
		t.Fatalf("gift min: %q", got)
	}
	got = matchReasonText(store.PkWin{Result: ResultWin, Counted: true}, 300)
	if got != "Counted as a win." {
		t.Fatalf("counted: %q", got)
	}
	got = matchReasonText(store.PkWin{Result: ResultWin, SkipReason: SkipNotRandom}, 300)
	if got != "Friend PK — only Random PK counts toward ranking." {
		t.Fatalf("friend: %q", got)
	}
}
