package store

import (
	"strings"
	"testing"
)

func TestNormalizePhoneValue(t *testing.T) {
	ok := []string{"+923001234567", "923001234567", "+1 (415) 555-2671", "+44 7700 900123"}
	for _, in := range ok {
		if _, good := NormalizePhoneValue(in); !good {
			t.Errorf("NormalizePhoneValue(%q) rejected valid number", in)
		}
	}
	bad := []string{"84937)", "84937", "abc", "+123", "001234567890", "++92300", "92-abc-1234"}
	for _, in := range bad {
		if out, good := NormalizePhoneValue(in); good {
			t.Errorf("NormalizePhoneValue(%q) = %q, want reject", in, out)
		}
	}
}

func TestValidateWhatsAppTextField(t *testing.T) {
	form := FormFields{{Key: "whatsapp", Label: "WhatsApp", Type: FieldText, Required: true}}
	if _, err := form.Validate(map[string]any{"whatsapp": "84937)"}); err == nil {
		t.Fatal("expected reject for 84937)")
	}
	raw, err := form.Validate(map[string]any{"whatsapp": "+923001234567"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "+923001234567") {
		t.Fatalf("clean answers = %s", raw)
	}
}
