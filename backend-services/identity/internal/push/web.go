package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const identityToolkitProjectConfig = "https://www.googleapis.com/identitytoolkit/v3/relyingparty/getProjectConfig"

// webProjectConfigURL is the Identity Toolkit check; tests swap it.
var webProjectConfigURL = identityToolkitProjectConfig

// WebProbe is a safe summary of a Firebase web SDK config check.
type WebProbe struct {
	OK        bool   `json:"ok"`
	ProjectID string `json:"project_id,omitempty"`
	APIKey    bool   `json:"api_key"`
	VAPID     bool   `json:"vapid"`
	Detail    string `json:"detail"`
}

// FCMProbe is a safe summary of a service-account token check.
type FCMProbe struct {
	OK        bool   `json:"ok"`
	ProjectID string `json:"project_id,omitempty"`
	Detail    string `json:"detail"`
}

// ConfigString reads a string field from a loosely typed JSON object.
func ConfigString(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := obj[k]
		if !ok || v == nil {
			continue
		}
		if s, ok := v.(string); ok {
			if t := strings.TrimSpace(s); t != "" {
				return t
			}
		}
	}
	return ""
}

// VAPIDFromConfig returns vapidKey / vapid_key from a web config object.
func VAPIDFromConfig(obj map[string]any) string {
	return ConfigString(obj, "vapidKey", "vapid_key")
}

// NormalizeVAPID accepts the Firebase Console Web Push certificate (VAPID
// public key). Empty is allowed (clears the field).
func NormalizeVAPID(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return "", nil
	}
	if strings.Contains(s, "BEGIN") {
		return "", fmt.Errorf("paste the Web Push certificate key pair, not a PEM file")
	}
	enc := s
	switch {
	case strings.ContainsAny(enc, "+/"):
		if b, err := base64.StdEncoding.DecodeString(enc); err == nil {
			return encodeVAPID(b)
		}
		if b, err := base64.RawStdEncoding.DecodeString(enc); err == nil {
			return encodeVAPID(b)
		}
	default:
		if b, err := base64.RawURLEncoding.DecodeString(enc); err == nil {
			return encodeVAPID(b)
		}
		if b, err := base64.URLEncoding.DecodeString(enc); err == nil {
			return encodeVAPID(b)
		}
		if b, err := base64.StdEncoding.DecodeString(enc); err == nil {
			return encodeVAPID(b)
		}
	}
	return "", fmt.Errorf("web push certificate is not a valid VAPID public key")
}

func encodeVAPID(b []byte) (string, error) {
	if len(b) != 65 {
		return "", fmt.Errorf("web push certificate must be an uncompressed P-256 public key")
	}
	if b[0] != 0x04 {
		return "", fmt.Errorf("web push certificate must be an uncompressed P-256 public key")
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ApplyVAPID stores the canonical vapidKey on the web config (or removes it).
func ApplyVAPID(obj map[string]any, vapid string) error {
	n, err := NormalizeVAPID(vapid)
	if err != nil {
		return err
	}
	delete(obj, "vapid_key")
	if n == "" {
		delete(obj, "vapidKey")
		return nil
	}
	obj["vapidKey"] = n
	return nil
}

// ProbeFCM minting a Google OAuth token for firebase.messaging. It does not
// send a push. Failures never include the private key.
func ProbeFCM(ctx context.Context, raw []byte) FCMProbe {
	if len(raw) == 0 || string(raw) == "null" {
		return FCMProbe{OK: false, Detail: "Service account is not configured."}
	}
	sa, err := SelectServiceAccount(raw, "")
	if err != nil {
		return FCMProbe{OK: false, Detail: "Service account JSON is not valid."}
	}
	project := projectIDFromSA(sa)
	sender := New(func() ([]byte, string) { return raw, "" })
	if err := sender.ensure(ctx); err != nil {
		return FCMProbe{OK: false, ProjectID: project, Detail: "Google rejected the service account."}
	}
	sender.mu.Lock()
	ts := sender.ts
	if sender.project != "" {
		project = sender.project
	}
	sender.mu.Unlock()
	if ts == nil {
		return FCMProbe{OK: false, ProjectID: project, Detail: "Could not build an FCM token source."}
	}
	tok, err := ts.Token()
	if err != nil || tok == nil || tok.AccessToken == "" {
		return FCMProbe{OK: false, ProjectID: project, Detail: "Could not obtain an FCM access token."}
	}
	return FCMProbe{OK: true, ProjectID: project, Detail: "Service account can talk to FCM."}
}

// ProbeWebConfig checks required fields, VAPID shape, and that the public
// apiKey is accepted by Identity Toolkit.
func ProbeWebConfig(ctx context.Context, cfg map[string]any) WebProbe {
	return probeWebConfig(ctx, cfg, nil)
}

func probeWebConfig(ctx context.Context, cfg map[string]any, client *http.Client) WebProbe {
	out := WebProbe{Detail: "Web config is not configured."}
	if len(cfg) == 0 {
		return out
	}
	apiKey := ConfigString(cfg, "apiKey", "api_key")
	projectID := ConfigString(cfg, "projectId", "project_id")
	appID := ConfigString(cfg, "appId", "app_id")
	out.ProjectID = projectID
	vapid := VAPIDFromConfig(cfg)
	if vapid != "" {
		if _, err := NormalizeVAPID(vapid); err != nil {
			out.Detail = "Web Push certificate is not a valid VAPID key."
			return out
		}
		out.VAPID = true
	}
	if apiKey == "" || projectID == "" || appID == "" {
		out.Detail = "Web config needs apiKey, projectId, and appId."
		return out
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	base := webProjectConfigURL
	if base == "" {
		base = identityToolkitProjectConfig
	}
	u := base + "?key=" + url.QueryEscape(apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		out.Detail = "Could not build the web config check."
		return out
	}
	res, err := client.Do(req)
	if err != nil {
		out.Detail = "Could not reach Google to check the web API key."
		return out
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
	if res.StatusCode >= 400 {
		out.Detail = "Google rejected the web API key."
		return out
	}
	var parsed struct {
		ProjectID string `json:"projectId"`
	}
	_ = json.Unmarshal(body, &parsed)
	if parsed.ProjectID != "" && !strings.EqualFold(parsed.ProjectID, projectID) {
		out.Detail = "API key belongs to a different Firebase project."
		return out
	}
	out.APIKey = true
	if !out.VAPID {
		out.OK = false
		out.Detail = "API key is valid. Add the Web Push certificate (VAPID key) for browser push."
		return out
	}
	out.OK = true
	out.Detail = "Web config and Web Push certificate look good."
	return out
}
