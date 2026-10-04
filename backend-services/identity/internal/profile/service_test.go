package profile

import (
	"strings"
	"testing"
	"time"
)

func TestNormalizeUsername(t *testing.T) {
	cases := map[string]string{
		" @Zara_W ": "zara_w",
		"@@nope":    "@nope", // only the handle prefix is dropped, not an inner one
		"Leo.99":    "leo.99",
	}
	for in, want := range cases {
		if got := normalizeUsername(in); got != want {
			t.Errorf("normalizeUsername(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOneLineFlattensAndCuts(t *testing.T) {
	got := oneLine("  Zara \n\t Wilde \u0007 ", MaxFullName)
	if got != "Zara Wilde" {
		t.Errorf("oneLine = %q, want %q", got, "Zara Wilde")
	}
	// Budget is in runes, not bytes: an emoji status must not be cut mid-character.
	long := strings.Repeat("🌙", MaxStatus+10)
	if runes := len([]rune(oneLine(long, MaxStatus))); runes != MaxStatus {
		t.Errorf("oneLine kept %d runes, want %d", runes, MaxStatus)
	}
}

func TestMultiLineKeepsParagraphs(t *testing.T) {
	got := multiLine("line one\r\nline two\u0000", MaxBio)
	if got != "line one\nline two" {
		t.Errorf("multiLine = %q", got)
	}
}

func TestCooldownDaysRoundsUp(t *testing.T) {
	window := 30 * 24 * time.Hour
	if days := cooldownDays(time.Time{}, window); days != 0 {
		t.Errorf("never changed = %d, want 0", days)
	}
	if days := cooldownDays(time.Now().Add(-window), window); days != 0 {
		t.Errorf("window elapsed = %d, want 0", days)
	}
	// A partial day still blocks the change, so 29d12h must read as 30, not 29.
	if days := cooldownDays(time.Now().Add(-12*time.Hour), window); days != 30 {
		t.Errorf("12h into a 30d window = %d, want 30", days)
	}
}

func TestPatchOfValidates(t *testing.T) {
	empty := ""
	if _, err := patchOf(UpdateInput{FullName: &empty}); err == nil {
		t.Error("an empty name should be refused")
	}
	bad := "alien"
	if _, err := patchOf(UpdateInput{Gender: &bad}); err == nil {
		t.Error("an unknown gender should be refused")
	}

	name, gender := " Mika ", "female"
	patch, err := patchOf(UpdateInput{FullName: &name, Gender: &gender})
	if err != nil {
		t.Fatalf("patchOf: %v", err)
	}
	if *patch.FullName != "Mika" {
		t.Errorf("full name = %q", *patch.FullName)
	}
	if patch.Bio != nil || patch.Status != nil {
		t.Error("fields that were not sent must stay nil")
	}
}
