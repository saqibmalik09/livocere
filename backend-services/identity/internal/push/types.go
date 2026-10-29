package push

import (
	"strings"
	"time"
)

// Category is a notification type. Everything a push does — which Android
// channel it lands in, whether the user can turn it off, how long it may sit
// in FCM — is decided here, never at the call site.
type Category string

const (
	CatMessages      Category = "messages"
	CatAudioCalls    Category = "audio_calls"
	CatVideoCalls    Category = "video_calls"
	CatLive          Category = "live"
	CatComments      Category = "comments"
	CatReplies       Category = "replies"
	CatMentions      Category = "mentions"
	CatAccount       Category = "account"
	CatAnnouncements Category = "announcements"
)

// Spec describes one category.
type Spec struct {
	Category Category `json:"category"`
	Label    string   `json:"label"`
	// Bit is the preference bit; 0 = not user-controllable (account safety,
	// console announcements — the OS toggle still applies).
	Bit     int64         `json:"-"`
	Toggle  bool          `json:"toggle"`
	Channel string        `json:"channel"`
	High    bool          `json:"high_priority"`
	TTL     time.Duration `json:"-"`
	TTLSec  int           `json:"ttl_sec"`
}

var registry = []Spec{
	{Category: CatMessages, Label: "Messages", Bit: 1 << 0, Channel: "xani_messages", High: true, TTL: 24 * time.Hour},
	{Category: CatAudioCalls, Label: "Audio calls", Bit: 1 << 1, Channel: "xani_calls", High: true, TTL: time.Minute},
	{Category: CatVideoCalls, Label: "Video calls", Bit: 1 << 2, Channel: "xani_calls", High: true, TTL: time.Minute},
	{Category: CatLive, Label: "Live", Bit: 1 << 3, Channel: "xani_live", High: true, TTL: 30 * time.Minute},
	{Category: CatComments, Label: "Video comments", Bit: 1 << 4, Channel: "xani_social", TTL: 24 * time.Hour},
	{Category: CatReplies, Label: "Comment replies", Bit: 1 << 5, Channel: "xani_social", TTL: 24 * time.Hour},
	{Category: CatMentions, Label: "Mentions", Bit: 1 << 6, Channel: "xani_social", TTL: 24 * time.Hour},
	{Category: CatAccount, Label: "Account and safety", Channel: "xani_notices", High: true, TTL: 72 * time.Hour},
	{Category: CatAnnouncements, Label: "Announcements", Channel: "xani_notices", TTL: 72 * time.Hour},
}

var byCategory = func() map[Category]Spec {
	m := make(map[Category]Spec, len(registry))
	for i := range registry {
		registry[i].Toggle = registry[i].Bit != 0
		registry[i].TTLSec = int(registry[i].TTL / time.Second)
		m[registry[i].Category] = registry[i]
	}
	return m
}()

// Specs lists every category in display order.
func Specs() []Spec { return append([]Spec(nil), registry...) }

// Lookup returns the spec for a category.
func Lookup(c Category) (Spec, bool) {
	s, ok := byCategory[c]
	return s, ok
}

// Allowed reports whether muted permits this category. Unknown categories are
// refused so a typo can never bypass preferences.
func Allowed(c Category, muted int64) bool {
	s, ok := byCategory[c]
	if !ok {
		return false
	}
	return s.Bit == 0 || muted&s.Bit == 0
}

// Prefs is the settings screen's view: category → on.
func Prefs(muted int64) map[Category]bool {
	out := make(map[Category]bool, len(registry))
	for _, s := range registry {
		if s.Toggle {
			out[s.Category] = muted&s.Bit == 0
		}
	}
	return out
}

// ApplyPrefs folds a partial {category: on} update into muted. Unknown or
// non-toggleable keys are rejected.
func ApplyPrefs(muted int64, in map[string]bool) (int64, bool) {
	for k, on := range in {
		s, ok := byCategory[Category(k)]
		if !ok || !s.Toggle {
			return muted, false
		}
		if on {
			muted &^= s.Bit
		} else {
			muted |= s.Bit
		}
	}
	return muted, true
}

// ─── destinations ────────────────────────────────────────────────────────────

// Destinations the app knows how to open, with the only params each accepts.
// Pushes never carry free-form links: the client maps dest → screen.
var destParams = map[string][]string{
	"conversation":   {"conv_id", "peer_id"},
	"live":           {"room_id", "host_id"},
	"post":           {"post_id", "comment_id"},
	"profile":        {"user_id"},
	"support_ticket": {"ticket_id"},
	"role_request":   {"request_id"},
	"notices":        {},
	"home":           {},
	// session_end: an account or device ban kicked this session. The client
	// treats this dest as a forced sign-out (by "uid"), not a tap target.
	"session_end": {},
}

// ValidRoute reports whether dest is known and every param is an allowed key
// with a numeric id value.
func ValidRoute(dest string, params map[string]string) bool {
	keys, ok := destParams[dest]
	if !ok {
		return false
	}
	for k, v := range params {
		if !contains(keys, k) || !numericID(v) {
			return false
		}
	}
	return true
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func numericID(v string) bool {
	if v == "" || len(v) > 20 {
		return false
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return false
		}
	}
	return true
}

// Note is one notification before it is addressed to devices.
type Note struct {
	Category Category
	Title    string
	Body     string
	Dest     string
	Params   map[string]string
	// Tag collapses on the device: a newer note with the same tag replaces
	// the older one (e.g. one row per conversation).
	Tag   string
	Image string
	// To is the recipient account, stamped per delivery so the device can
	// refuse a note meant for an account that is no longer signed in.
	To int64
}

// Clip bounds a user-authored preview so a push never carries a whole message.
func Clip(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
