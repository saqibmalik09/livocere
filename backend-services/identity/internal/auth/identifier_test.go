package auth

import (
	"testing"

	"xani.dev/identity/internal/store"
)

func TestClassifyIdentifier(t *testing.T) {
	cases := []struct {
		in       string
		kind     store.IdentifierKind
		expected string
	}{
		{"Alice@Example.com", store.ByEmail, "alice@example.com"},
		{" bob@x.io ", store.ByEmail, "bob@x.io"},
		{"+14155550101", store.ByPhone, "+14155550101"},
		{"03001234567", store.ByPhone, "03001234567"},
		{"cool.user_99", store.ByUsername, "cool.user_99"},
		{"shorty", store.ByUsername, "shorty"},
	}
	for _, c := range cases {
		kind, value := ClassifyIdentifier(c.in)
		if kind != c.kind || value != c.expected {
			t.Errorf("ClassifyIdentifier(%q) = (%v, %q), want (%v, %q)", c.in, kind, value, c.kind, c.expected)
		}
	}
}

func TestValidUsername(t *testing.T) {
	valid := []string{"abc", "user.name", "a_b_c", "User123"}
	invalid := []string{"ab", "has space", "emoji😀", "way.too.long.username.exceeding.thirty.chars", "semi;colon"}
	for _, v := range valid {
		if !ValidUsername(v) {
			t.Errorf("%q should be valid", v)
		}
	}
	for _, v := range invalid {
		if ValidUsername(v) {
			t.Errorf("%q should be invalid", v)
		}
	}
}

func TestValidEmail(t *testing.T) {
	if !ValidEmail("a@b.co") {
		t.Error("a@b.co should be valid")
	}
	for _, v := range []string{"nope", "@x.com", "a@b", "a b@c.io"} {
		if ValidEmail(v) {
			t.Errorf("%q should be invalid", v)
		}
	}
}

func TestUsernameFromEmail(t *testing.T) {
	cases := map[string]string{
		"jane.doe@gmail.com":  "jane.doe",
		"a+tag@x.io":          "atag",
		"x@y.z":               "userx",
		"UPPER_case9@mail.io": "UPPER_case9",
	}
	for in, want := range cases {
		if got := UsernameFromEmail(in); got != want {
			t.Errorf("UsernameFromEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidCountry(t *testing.T) {
	if !ValidCountry("") || !ValidCountry("PK") || !ValidCountry("us") {
		t.Error("empty, PK, us should be accepted")
	}
	if ValidCountry("USA") || ValidCountry("1x") {
		t.Error("USA and 1x should be rejected")
	}
}
