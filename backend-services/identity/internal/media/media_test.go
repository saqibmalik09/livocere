package media

import "testing"

func TestChunkForScalesWithSize(t *testing.T) {
	cases := []struct {
		size int64
		want int32
	}{
		{1, 1 << 20},
		{8 << 20, 1 << 20},
		{9 << 20, 4 << 20},
		{256 << 20, 4 << 20},
		{1 << 30, 8 << 20},
	}
	for _, c := range cases {
		if got := chunkFor(c.size); got != c.want {
			t.Errorf("chunkFor(%d) = %d, want %d", c.size, got, c.want)
		}
	}
}

func TestPickRungsNeverUpscales(t *testing.T) {
	// A 720x1280 phone clip gets 720p and below, never 1080p.
	rungs := pickRungs(Probe{Width: 720, Height: 1280})
	if len(rungs) != 5 || rungs[0].Name != "720p" || rungs[len(rungs)-1].Name != "144p" {
		t.Fatalf("unexpected ladder %+v", rungs)
	}
	// A 1080x1920 clip gets the full ladder.
	if got := len(pickRungs(Probe{Width: 1080, Height: 1920})); got != 6 {
		t.Fatalf("full ladder should be 6 rungs, got %d", got)
	}
	// A 4K landscape clip still tops out at 1080p on the shorter side.
	rungs = pickRungs(Probe{Width: 3840, Height: 2160})
	if rungs[0].Name != "1080p" {
		t.Fatalf("4K should cap at 1080p, got %s", rungs[0].Name)
	}
	// Tiny sources get one rung at their own size.
	rungs = pickRungs(Probe{Width: 100, Height: 100})
	if len(rungs) != 1 || rungs[0].Short != 100 {
		t.Fatalf("tiny source ladder %+v", rungs)
	}
}

func TestDimsKeepAspectAndEven(t *testing.T) {
	// 9:16 vertical at 720 short side → 720x1280.
	w, h := dims(Probe{Width: 1080, Height: 1920}, 720, false)
	if w != 720 || h != 1280 {
		t.Fatalf("vertical 720: got %dx%d", w, h)
	}
	// 16:9 landscape at 480 short side → 852x480 rounded even.
	w, h = dims(Probe{Width: 1920, Height: 1080}, 480, true)
	if h != 480 || w%2 != 0 || w < 850 || w > 854 {
		t.Fatalf("landscape 480: got %dx%d", w, h)
	}
	// Odd source heights round down to even.
	w, h = dims(Probe{Width: 1079, Height: 1919}, 144, false)
	if w%2 != 0 || h%2 != 0 {
		t.Fatalf("odd dims not evened: %dx%d", w, h)
	}
}

func TestSecondsParsesFFprobeDurations(t *testing.T) {
	if got := seconds("12.345"); got != 12345 {
		t.Fatalf("got %d", got)
	}
	if got := seconds("N/A"); got != 0 {
		t.Fatalf("N/A should be 0, got %d", got)
	}
	if got := seconds(""); got != 0 {
		t.Fatalf("empty should be 0, got %d", got)
	}
}

func TestPartKeyIsStagingScoped(t *testing.T) {
	if partKey(42, 3) != "up/42/3" || stagingPrefix(42) != "up/42" {
		t.Fatal("staging key layout changed; the sweeper and the nginx deny rule depend on it")
	}
}
