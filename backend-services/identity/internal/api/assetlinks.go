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
	sha1CertRe       = regexp.MustCompile(`(?i)^([0-9A-F]{2}:){19}[0-9A-F]{2}$`)
	androidSuffixRe  = regexp.MustCompile(`^\.[a-z0-9_.]{1,32}$`)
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
	return normalizedCerts(h.settings.StringList(settings.KeyAndroidSHA256Certs), normalizeSHA256)
}

// androidSHA1Certs is display only: what to paste into a Google OAuth Android
// client. Nothing is verified against it.
func (h *handlers) androidSHA1Certs() []string {
	return normalizedCerts(h.settings.StringList(settings.KeyAndroidSHA1Certs), normalizeSHA1)
}

func (h *handlers) androidDebugSHA1Certs() []string {
	return normalizedCerts(h.settings.StringList(settings.KeyAndroidDebugSHA1Certs), normalizeSHA1)
}

// androidDebugPackage is the applicationId a debug build installs under: the
// release package plus the build's suffix. Empty when no package is set.
func (h *handlers) androidDebugPackage() string {
	pkg := strings.TrimSpace(h.settings.String(settings.KeyAndroidPackageName, ""))
	if pkg == "" {
		return ""
	}
	return pkg + h.settings.AndroidDebugSuffix()
}

func normalizedCerts(list []string, norm func(string) string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]struct{}{}
	for _, c := range list {
		n := norm(c)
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
func normalizeSHA256(s string) string { return normalizeFingerprint(s, 64, sha256CertRe) }

// normalizeSHA1 is the same, for the 20-byte form Google Cloud wants on an
// Android OAuth client.
func normalizeSHA1(s string) string { return normalizeFingerprint(s, 40, sha1CertRe) }

func normalizeFingerprint(s string, hexLen int, shape *regexp.Regexp) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(strings.ToUpper(s), " ", "")
	if !strings.Contains(s, ":") {
		hex := strings.ReplaceAll(s, "-", "")
		if len(hex) != hexLen {
			return ""
		}
		var b strings.Builder
		for i := 0; i < hexLen; i += 2 {
			if i > 0 {
				b.WriteByte(':')
			}
			b.WriteString(hex[i : i+2])
		}
		s = b.String()
	}
	if !shape.MatchString(s) {
		return ""
	}
	return strings.ToUpper(s)
}

func parseAndroidCertsInput(raw string) ([]string, error) {
	return parseFingerprintInput(raw, normalizeSHA256, "invalid_sha256",
		"Each fingerprint must be a SHA-256 cert (64 hex digits, optional colons). SHA-1 is not accepted for App Links.")
}

func parseAndroidSHA1Input(raw string) ([]string, error) {
	return parseFingerprintInput(raw, normalizeSHA1, "invalid_sha1",
		"Each fingerprint must be a SHA-1 cert (40 hex digits, optional colons) — the form a Google OAuth Android client takes.")
}

func parseFingerprintInput(raw string, norm func(string) string, code, message string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, p := range parts {
		n := norm(p)
		if n == "" {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			return nil, httpx.E(http.StatusUnprocessableEntity, code, message)
		}
		if _, dup := seen[n]; dup {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out, nil
}
