package broadcast

import "testing"

type mapPolicy map[string]any

func (m mapPolicy) Int(key string, def int) int {
	if v, ok := m[key]; ok {
		switch n := v.(type) {
		case int:
			if n > 0 {
				return n
			}
		}
	}
	return def
}

func (m mapPolicy) String(key, def string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return def
}

func (m mapPolicy) Bool(key string, def bool) bool {
	if v, ok := m[key]; ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func TestGameWinBannerURL(t *testing.T) {
	s := &Service{mediaBase: "https://cdn.example.com/media"}
	if s.gameWinBannerURL() != "" {
		t.Fatal("nil policy must not send a frame")
	}
	s.policy = mapPolicy{
		KeyGameWinBannerActive: true,
		KeyGameWinBannerKey:    "br/1/gamewin.png",
	}
	if got := s.gameWinBannerURL(); got != "https://cdn.example.com/media/br/1/gamewin.png" {
		t.Fatalf("active+key: got %q", got)
	}
	s.policy = mapPolicy{
		KeyGameWinBannerActive: false,
		KeyGameWinBannerKey:    "br/1/gamewin.png",
	}
	if s.gameWinBannerURL() != "" {
		t.Fatal("inactive must keep the plain chip")
	}
	s.policy = mapPolicy{KeyGameWinBannerActive: true}
	if s.gameWinBannerURL() != "" {
		t.Fatal("active without a file must keep the plain chip")
	}
}
