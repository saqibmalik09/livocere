package api

import "testing"

func TestPersonLiveNil(t *testing.T) {
	id, kind, title := personLive(nil, 1, 2, true)
	if id != "" || kind != "" || title != "" {
		t.Fatalf("nil live service must fail closed, got %q %q %q", id, kind, title)
	}
	id, kind, title = personLive(nil, 1, 0, true)
	if id != "" || kind != "" || title != "" {
		t.Fatalf("zero host must fail closed, got %q %q %q", id, kind, title)
	}
}
