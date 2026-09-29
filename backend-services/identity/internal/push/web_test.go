package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNormalizeVAPID(t *testing.T) {
	raw := make([]byte, 65)
	raw[0] = 0x04
	for i := 1; i < 65; i++ {
		raw[i] = byte(i)
	}
	want := base64.RawURLEncoding.EncodeToString(raw)
	got, err := NormalizeVAPID(want)
	if err != nil || got != want {
		t.Fatalf("got %q err %v", got, err)
	}
	std := base64.StdEncoding.EncodeToString(raw)
	got, err = NormalizeVAPID(std)
	if err != nil || got != want {
		t.Fatalf("std got %q err %v", got, err)
	}
	if _, err := NormalizeVAPID("not-a-key"); err == nil {
		t.Fatal("expected error")
	}
	empty, err := NormalizeVAPID("  ")
	if err != nil || empty != "" {
		t.Fatalf("empty = %q %v", empty, err)
	}
}

func TestProbeWebConfig(t *testing.T) {
	raw := make([]byte, 65)
	raw[0] = 0x04
	vapid := base64.RawURLEncoding.EncodeToString(raw)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "test-key" {
			http.Error(w, "bad key", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"projectId": "demo-proj"})
	}))
	t.Cleanup(srv.Close)
	prev := webProjectConfigURL
	webProjectConfigURL = srv.URL
	t.Cleanup(func() { webProjectConfigURL = prev })

	cfg := map[string]any{
		"apiKey":    "test-key",
		"projectId": "demo-proj",
		"appId":     "1:1:web:abc",
		"vapidKey":  vapid,
	}
	p := ProbeWebConfig(context.Background(), cfg)
	if !p.OK || !p.APIKey || !p.VAPID || p.ProjectID != "demo-proj" {
		t.Fatalf("%+v", p)
	}

	cfg["vapidKey"] = ""
	p = ProbeWebConfig(context.Background(), cfg)
	if p.OK || !p.APIKey || !strings.Contains(p.Detail, "Web Push") {
		t.Fatalf("missing vapid: %+v", p)
	}
}

func TestProbeFCMEmpty(t *testing.T) {
	p := ProbeFCM(context.Background(), nil)
	if p.OK {
		t.Fatal("empty should fail")
	}
}
