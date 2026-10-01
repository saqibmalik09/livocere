package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"xani.dev/identity/internal/settings"
	"xani.dev/pkg/httpx"
)

// Digital Asset Links document for Android App Links verification.
// https://developer.android.com/training/app-links/verify-android-applinks

type assetLinkTarget struct {
	Namespace              string   `json:"namespace"`
	PackageName            string   `json:"package_name"`
	SHA256CertFingerprints []string `json:"sha256_cert_fingerprints"`
}

type assetLinkStatement struct {
	Relation []string        `json:"relation"`
	Target   assetLinkTarget `json:"target"`
}

var (
	androidPackageRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)
	sha256CertRe     = regexp.MustCompile(`(?i)^([0-9A-F]{2}:){31}[0-9A-F]{2}$`)
)

// assetLinks serves GET /.well-known/assetlinks.json (and /v1/public/assetlinks.json).
// Empty package or certs → empty JSON array (verification fails closed until configured).
func (h *handlers) assetLinks(w http.ResponseWriter, _ *http.Request) {
	pkg := strings.TrimSpace(h.settings.String(settings.KeyAndroidPackageName, ""))
	certs := h.androidSHA256Certs()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	if pkg == "" || len(certs) == 0 {
		_, _ = w.Write([]byte("[]\n"))
		return
	}
	doc := []assetLinkStatement{{
		Relation: []string{"delegate_permission/common.handle_all_urls"},
		Target: assetLinkTarget{
			Namespace:              "android_app",
			PackageName:            pkg,
			SHA256CertFingerprints: certs,
		},
	}}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
}

func (h *handlers) androidSHA256Certs() []string {
	list := h.settings.StringList(settings.KeyAndroidSHA256Certs)
	out := make([]string, 0, len(list))
	seen := map[string]struct{}{}
	for _, c := range list {
		n := normalizeSHA256(c)
		if n == "" {
			continue
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}

// normalizeSHA256 accepts colon-hex or continuous hex; returns uppercase colon form.
func normalizeSHA256(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(strings.ToUpper(s), " ", "")
	if !strings.Contains(s, ":") {
		hex := strings.ReplaceAll(s, "-", "")
		if len(hex) != 64 {
			return ""
		}
		var b strings.Builder
		for i := 0; i < 64; i += 2 {
			if i > 0 {
				b.WriteByte(':')
			}
			b.WriteString(hex[i : i+2])
		}
		s = b.String()
	}
	if !sha256CertRe.MatchString(s) {
		return ""
	}
	return strings.ToUpper(s)
}

func parseAndroidCertsInput(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, p := range parts {
		n := normalizeSHA256(p)
		if n == "" {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			return nil, httpx.E(http.StatusUnprocessableEntity, "invalid_sha256",
				"Each fingerprint must be a SHA-256 cert (64 hex digits, optional colons). SHA-1 is not accepted for App Links.")
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out, nil
}
