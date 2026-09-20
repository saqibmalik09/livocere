package auth

import (
	"regexp"
	"strings"

	"xani.dev/identity/internal/store"
)

var (
	usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._]{3,30}$`)
	emailRe    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phoneRe    = regexp.MustCompile(`^\+?[0-9]{7,15}$`)
	countryRe  = regexp.MustCompile(`^[A-Za-z]{2}$`)
)

// ClassifyIdentifier decides whether a login identifier is an email, a phone
// number (E.164-ish), or a username. One endpoint, no client-side switches.
func ClassifyIdentifier(raw string) (store.IdentifierKind, string) {
	v := strings.TrimSpace(raw)
	switch {
	case strings.ContainsRune(v, '@'):
		return store.ByEmail, strings.ToLower(v)
	case phoneRe.MatchString(v):
		return store.ByPhone, normalizePhone(v)
	default:
		return store.ByUsername, v
	}
}

func normalizePhone(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "+") {
		return "+" + strings.TrimLeft(v[1:], "0")
	}
	return v
}

// ValidUsername checks the product username rules.
func ValidUsername(v string) bool { return usernameRe.MatchString(v) }

// ValidEmail checks basic email shape (deliverability comes with OTP later).
func ValidEmail(v string) bool { return emailRe.MatchString(v) && len(v) <= 254 }

// ValidCountry checks ISO-3166-1 alpha-2 shape.
func ValidCountry(v string) bool { return v == "" || countryRe.MatchString(v) }

// UsernameFromEmail derives a signup-suggested username from an email local
// part, sanitized to the username alphabet.
func UsernameFromEmail(email string) string {
	local := email
	if i := strings.IndexByte(email, '@'); i > 0 {
		local = email[:i]
	}
	var b strings.Builder
	for _, r := range local {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_':
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) < 3 {
		out = "user" + out
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}
