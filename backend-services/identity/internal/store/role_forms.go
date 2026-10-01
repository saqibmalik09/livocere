package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Field types a role application form may use. The dashboard builds the
// form; the app renders it from this vocabulary, so adding a role never
// needs a client release.
const (
	FieldText     = "text"
	FieldTextarea = "textarea"
	FieldNumber   = "number"
	FieldDropdown = "dropdown"
	FieldCountry  = "country"
	FieldPhone    = "phone"
	// FieldWhatsApp is a phone number meant for WhatsApp; same rules as phone.
	FieldWhatsApp = "whatsapp"
)

// FieldTypes is the closed vocabulary, in display order.
var FieldTypes = []string{FieldText, FieldTextarea, FieldNumber, FieldDropdown, FieldCountry, FieldPhone, FieldWhatsApp}

// FormField is one input on a role's application form.
//
//	Min / Max mean: text/textarea → character count; number → value range;
//	dropdown/country/phone → ignored.
type FormField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Hint     string   `json:"hint,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
	Options  []string `json:"options,omitempty"` // dropdown
}

// FormFields is the ordered form stored on roles.form.
type FormFields []FormField

// Limits that keep a form usable on a phone and cheap to validate.
const (
	MaxFormFields  = 40
	MaxFormOptions = 100
	maxFieldLabel  = 80
	maxFieldHint   = 160
	maxOptionLen   = 80
	maxTextAnswer  = 4000
)

var fieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// ErrInvalidForm carries a human message for a bad form definition.
type ErrInvalidForm struct{ Msg string }

func (e ErrInvalidForm) Error() string { return e.Msg }

// Normalize trims, lowercases keys, derives missing keys from labels and
// validates the definition. Returned error is an ErrInvalidForm.
func (f FormFields) Normalize() (FormFields, error) {
	if len(f) > MaxFormFields {
		return nil, ErrInvalidForm{fmt.Sprintf("A form can have at most %d fields.", MaxFormFields)}
	}
	out := make(FormFields, 0, len(f))
	seen := make(map[string]struct{}, len(f))
	for i, fld := range f {
		n := i + 1
		fld.Label = strings.TrimSpace(fld.Label)
		fld.Hint = strings.TrimSpace(fld.Hint)
		fld.Type = strings.ToLower(strings.TrimSpace(fld.Type))
		if fld.Label == "" {
			return nil, ErrInvalidForm{fmt.Sprintf("Field %d needs a label.", n)}
		}
		if utf8.RuneCountInString(fld.Label) > maxFieldLabel {
			return nil, ErrInvalidForm{fmt.Sprintf("Field %d: label is too long (max %d characters).", n, maxFieldLabel)}
		}
		if utf8.RuneCountInString(fld.Hint) > maxFieldHint {
			return nil, ErrInvalidForm{fmt.Sprintf("“%s”: hint is too long (max %d characters).", fld.Label, maxFieldHint)}
		}
		fld.Key = strings.ToLower(strings.TrimSpace(fld.Key))
		if fld.Key == "" {
			fld.Key = keyFromLabel(fld.Label)
		}
		if !fieldKeyRe.MatchString(fld.Key) {
			return nil, ErrInvalidForm{fmt.Sprintf("“%s”: key must be lowercase letters, numbers or underscores and start with a letter.", fld.Label)}
		}
		if _, dup := seen[fld.Key]; dup {
			return nil, ErrInvalidForm{fmt.Sprintf("Two fields share the key “%s”. Keys must be unique.", fld.Key)}
		}
		seen[fld.Key] = struct{}{}
		if !validFieldType(fld.Type) {
			return nil, ErrInvalidForm{fmt.Sprintf("“%s”: unknown field type “%s”.", fld.Label, fld.Type)}
		}
		switch fld.Type {
		case FieldDropdown:
			opts := make([]string, 0, len(fld.Options))
			optSeen := make(map[string]struct{}, len(fld.Options))
			for _, o := range fld.Options {
				o = strings.TrimSpace(o)
				if o == "" {
					continue
				}
				if utf8.RuneCountInString(o) > maxOptionLen {
					return nil, ErrInvalidForm{fmt.Sprintf("“%s”: option “%s” is too long.", fld.Label, o)}
				}
				if _, dup := optSeen[o]; dup {
					continue
				}
				optSeen[o] = struct{}{}
				opts = append(opts, o)
			}
			if len(opts) < 2 {
				return nil, ErrInvalidForm{fmt.Sprintf("“%s”: a dropdown needs at least two options.", fld.Label)}
			}
			if len(opts) > MaxFormOptions {
				return nil, ErrInvalidForm{fmt.Sprintf("“%s”: at most %d options.", fld.Label, MaxFormOptions)}
			}
			fld.Options = opts
			fld.Min, fld.Max = nil, nil
		case FieldText, FieldTextarea:
			fld.Options = nil
			if fld.Min != nil && (*fld.Min < 0 || *fld.Min != float64(int64(*fld.Min))) {
				return nil, ErrInvalidForm{fmt.Sprintf("“%s”: minimum length must be a whole number ≥ 0.", fld.Label)}
			}
			if fld.Max != nil && (*fld.Max < 1 || *fld.Max > maxTextAnswer || *fld.Max != float64(int64(*fld.Max))) {
				return nil, ErrInvalidForm{fmt.Sprintf("“%s”: maximum length must be a whole number between 1 and %d.", fld.Label, maxTextAnswer)}
			}
		case FieldNumber:
			fld.Options = nil
		default: // country, phone, whatsapp
			fld.Options = nil
			fld.Min, fld.Max = nil, nil
		}
		if fld.Min != nil && fld.Max != nil && *fld.Min > *fld.Max {
			return nil, ErrInvalidForm{fmt.Sprintf("“%s”: minimum cannot be greater than maximum.", fld.Label)}
		}
		out = append(out, fld)
	}
	return out, nil
}

func validFieldType(t string) bool {
	for _, k := range FieldTypes {
		if k == t {
			return true
		}
	}
	return false
}

func keyFromLabel(label string) string {
	var b strings.Builder
	prevUnderscore := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevUnderscore = false
		default:
			if b.Len() > 0 && !prevUnderscore {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
	}
	key := strings.Trim(b.String(), "_")
	if key == "" || key[0] < 'a' || key[0] > 'z' {
		key = "f_" + key
	}
	if len(key) > 40 {
		key = strings.Trim(key[:40], "_")
	}
	return key
}

// ErrFormAnswer is one validation failure on a submitted form.
type ErrFormAnswer struct {
	Key string
	Msg string
}

func (e ErrFormAnswer) Error() string { return e.Msg }

var (
	// Digits after optional +, 7–15 total (E.164). Formatting chars are stripped first.
	phoneDigitsRe = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)
	countryRe     = regexp.MustCompile(`^[A-Z]{2}$`)
)

// NormalizePhoneValue strips common formatting and validates E.164-ish length.
// Returns the compact form (leading + kept when present) or an empty string when invalid.
func NormalizePhoneValue(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == '+' && i == 0 && b.Len() == 0:
			b.WriteByte('+')
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.' || r == '\u00a0':
			// ignore formatting
		default:
			return "", false // letters, trailing ')', etc.
		}
	}
	out := b.String()
	if !phoneDigitsRe.MatchString(out) {
		return "", false
	}
	return out, true
}

// phoneLike reports fields that must hold a phone/WhatsApp number even when
// older forms stored them as free text (key/label heuristics).
func phoneLike(fld FormField) bool {
	switch fld.Type {
	case FieldPhone, FieldWhatsApp:
		return true
	}
	k := strings.ToLower(fld.Key)
	switch k {
	case "phone", "mobile", "whatsapp", "wa", "tel", "cellphone", "cell":
		return true
	}
	if strings.Contains(k, "whatsapp") || strings.Contains(k, "phone") || strings.HasSuffix(k, "_wa") {
		return true
	}
	label := strings.ToLower(fld.Label)
	return strings.Contains(label, "whatsapp") || strings.Contains(label, "wa number")
}

// Validate checks a candidate's answers against the form and returns the
// cleaned answers (trimmed strings, numbers as float64, countries upper
// case) ready to store. Unknown keys are dropped; the first problem is
// returned as an ErrFormAnswer so the client can mark the field.
func (f FormFields) Validate(answers map[string]any) (json.RawMessage, error) {
	if len(f) == 0 {
		return nil, nil
	}
	clean := make(map[string]any, len(f))
	for _, fld := range f {
		raw, present := answers[fld.Key]
		str, num, empty := coerceAnswer(raw)
		if !present || empty {
			if fld.Required {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” is required.", fld.Label)}
			}
			continue
		}
		if phoneLike(fld) {
			compact, ok := NormalizePhoneValue(str)
			if !ok {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be a valid phone number with country code (digits only, e.g. +923001234567).", fld.Label)}
			}
			clean[fld.Key] = compact
			continue
		}
		switch fld.Type {
		case FieldText, FieldTextarea:
			if utf8.RuneCountInString(str) > maxTextAnswer {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” is too long.", fld.Label)}
			}
			n := float64(utf8.RuneCountInString(str))
			if fld.Min != nil && n < *fld.Min {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be at least %d characters.", fld.Label, int(*fld.Min))}
			}
			if fld.Max != nil && n > *fld.Max {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be at most %d characters.", fld.Label, int(*fld.Max))}
			}
			clean[fld.Key] = str
		case FieldNumber:
			if num == nil {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be a number.", fld.Label)}
			}
			if fld.Min != nil && *num < *fld.Min {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be at least %s.", fld.Label, trimFloat(*fld.Min))}
			}
			if fld.Max != nil && *num > *fld.Max {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("“%s” must be at most %s.", fld.Label, trimFloat(*fld.Max))}
			}
			clean[fld.Key] = *num
		case FieldDropdown:
			ok := false
			for _, o := range fld.Options {
				if o == str {
					ok = true
					break
				}
			}
			if !ok {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("Choose one of the options for “%s”.", fld.Label)}
			}
			clean[fld.Key] = str
		case FieldCountry:
			code := strings.ToUpper(str)
			if !countryRe.MatchString(code) {
				return nil, ErrFormAnswer{fld.Key, fmt.Sprintf("Pick a country for “%s”.", fld.Label)}
			}
			clean[fld.Key] = code
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return nil, errors.New("form answers could not be encoded")
	}
	return b, nil
}

// coerceAnswer accepts a string or a JSON number and reports emptiness.
func coerceAnswer(v any) (str string, num *float64, empty bool) {
	switch t := v.(type) {
	case nil:
		return "", nil, true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return "", nil, true
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return s, &n, false
		}
		return s, nil, false
	case float64:
		return trimFloat(t), &t, false
	case json.Number:
		n, err := t.Float64()
		if err != nil {
			return t.String(), nil, false
		}
		return t.String(), &n, false
	case bool:
		if t {
			return "true", nil, false
		}
		return "false", nil, false
	default:
		return "", nil, true
	}
}

func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}
