package api

import "testing"

func TestPersonLiveNil(t *testing.T) {
	id, kind := personLive(nil, 1, 2, true)
	if id != "" || kind != "" {
		t.Fatalf("nil live service must fail closed, got %q %q", id, kind)
	}
	id, kind = personLive(nil, 1, 0, true)
	if id != "" || kind != "" {
		t.Fatalf("zero host must fail closed, got %q %q", id, kind)
	}
}
