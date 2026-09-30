package push

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// CallInvite is what the phone needs to raise the incoming-call UI from a
// background / killed state. Data-only (no notification body) so Android can
// wake our CallService without the system drawing a generic banner first.
type CallInvite struct {
	Token    string
	CallID   string
	Kind     string // audio | video
	CallerID string
	Name     string
	Avatar   string
}

// Source returns the current FCM credential JSON and an optional project_id
// override. Returning empty raw disables push until credentials appear (e.g.
// after an admin PUT into app_settings).
type Source func() (raw []byte, projectOverride string)

// Sender delivers high-priority FCM data messages. Credentials are loaded
// lazily from Source and rebuilt when the JSON fingerprint changes, so a
// dashboard rotation takes effect without restarting identity.
type Sender struct {
	source Source
	client *http.Client

	// BrandImageURL returns an absolute HTTPS URL for the product favicon
	// (large notification icon). Empty when unset — FCM still sends without it.
	BrandImageURL func() string

	mu          sync.Mutex
	project     string
	ts          oauth2.TokenSource
	fingerprint string
}

// New builds a sender that pulls credentials from source on each send (cheap
// when unchanged). A nil source yields a permanent no-op sender.
func New(source Source) *Sender {
	if source == nil {
		return &Sender{}
	}
	return &Sender{
		source: source,
		client: &http.Client{Timeout: 8 * time.Second},
	}
}

// NewFromFile is the optional disk bootstrap. Prefer app_settings via
// SettingsSource; keep this for one-shot ops that already dropped a file.
func NewFromFile(path, projectOverride string) *Sender {
	return New(FileSource(path, projectOverride))
}

// FileSource reads a Firebase service-account file once per call (os.ReadFile
// is fine — only hit when the in-memory fingerprint is empty or stale).
func FileSource(path, projectOverride string) Source {
	path = strings.TrimSpace(path)
	projectOverride = strings.TrimSpace(projectOverride)
	return func() ([]byte, string) {
		if path == "" {
			return nil, projectOverride
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, projectOverride
		}
		return raw, projectOverride
	}
}

// ChainSource returns the first non-empty credential blob from sources.
func ChainSource(sources ...Source) Source {
	return func() ([]byte, string) {
		for _, s := range sources {
			if s == nil {
				continue
			}
			raw, proj := s()
			if len(raw) > 0 {
				return raw, proj
			}
		}
		return nil, ""
	}
}

// Ready is true when credentials resolve and a real send will leave the box.
func (s *Sender) Ready() bool {
	if s == nil {
		return false
	}
	_ = s.ensure(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ts != nil && s.project != ""
}

func (s *Sender) ensure(ctx context.Context) error {
	if s == nil || s.source == nil {
		return nil
	}
	raw, projectOverride := s.source()
	if len(raw) == 0 {
		s.mu.Lock()
		s.ts, s.project, s.fingerprint = nil, "", ""
		s.mu.Unlock()
		return nil
	}
	sa, err := SelectServiceAccount(raw, "")
	if err != nil {
		return err
	}
	sum := sha256.Sum256(sa)
	fp := hex.EncodeToString(sum[:])

	s.mu.Lock()
	defer s.mu.Unlock()
	if fp == s.fingerprint && s.ts != nil {
		return nil
	}
	creds, err := google.CredentialsFromJSON(ctx, sa,
		"https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		slog.Warn("push: invalid FCM credentials JSON; incoming-call push disabled", "err", err)
		s.ts, s.project, s.fingerprint = nil, "", ""
		return err
	}
	project := strings.TrimSpace(projectOverride)
	if project == "" {
		project = projectIDFromSA(sa)
	}
	if project == "" {
		slog.Warn("push: FCM project_id missing")
		s.ts, s.project, s.fingerprint = nil, "", ""
		return fmt.Errorf("fcm project_id missing")
	}
	if s.fingerprint != fp {
		slog.Info("push: FCM ready", "project", project)
	}
	s.project = project
	s.ts = creds.TokenSource
	s.fingerprint = fp
	return nil
}

// SendCallInvite wakes a device for an incoming call. Failures are logged and
// returned so the caller can drop a dead token; the call itself still rings
// over the SSE stream for anyone who is online.
func (s *Sender) SendCallInvite(ctx context.Context, inv CallInvite) error {
	if s == nil || inv.Token == "" {
		return nil
	}
	if err := s.ensure(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	ts, project := s.ts, s.project
	s.mu.Unlock()
	if ts == nil || project == "" {
		return nil
	}
	body := map[string]any{
		"message": map[string]any{
			"token": inv.Token,
			"data": map[string]string{
				"type":      "call_invite",
				"call_id":   inv.CallID,
				"kind":      inv.Kind,
				"caller_id": inv.CallerID,
				"name":      inv.Name,
				"avatar":    inv.Avatar,
			},
			// High priority + Android channel so Doze still delivers within
			"android": map[string]any{
				"priority": "HIGH",
				"ttl":      "60s",
			},
			"apns": map[string]any{
				"headers": map[string]string{
					"apns-priority":  "10",
					"apns-push-type": "alert",
				},
				"payload": map[string]any{
					"aps": map[string]any{
						"alert": map[string]string{
							"title": inv.Name,
							"body":  callBody(inv.Kind),
						},
						"sound": "default",
					},
				},
			},
		},
	}
	return s.postMessage(ctx, ts, project, body)
}

// SendNotice delivers a visible notification (title + body) to one FCM token.
// imageURL is an optional absolute favicon/brand image for the large icon.
func (s *Sender) SendNotice(ctx context.Context, token, title, body string) error {
	if s == nil || token == "" {
		return nil
	}
	if err := s.ensure(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	ts, project := s.ts, s.project
	s.mu.Unlock()
	if ts == nil || project == "" {
		return fmt.Errorf("fcm not configured")
	}
	imageURL := ""
	if s.BrandImageURL != nil {
		imageURL = strings.TrimSpace(s.BrandImageURL())
	}
	androidNotif := map[string]any{
		"channel_id": "xani_notices",
		"sound":      "default",
		// Drawable in the Android APK (white silhouette). Must match
		// res/drawable/ic_stat_brand.xml — FCM cannot ship a remote small icon.
		"icon": "ic_stat_brand",
		"color": "#7C3AED",
	}
	if imageURL != "" {
		androidNotif["image"] = imageURL
	}
	notif := map[string]string{
		"title": title,
		"body":  body,
	}
	if imageURL != "" {
		notif["image"] = imageURL
	}
	payload := map[string]any{
		"message": map[string]any{
			"token":        token,
			"notification": notif,
			"data": map[string]string{
				"type":  "notice",
				"title": title,
				"body":  body,
				"image": imageURL,
			},
			"android": map[string]any{
				"priority":     "HIGH",
				"notification": androidNotif,
			},
			"apns": map[string]any{
				"headers": map[string]string{
					"apns-priority":  "10",
					"apns-push-type": "alert",
				},
				"payload": map[string]any{
					"aps": map[string]any{
						"alert": map[string]string{"title": title, "body": body},
						"sound": "default",
						"mutable-content": 1,
					},
				},
			},
		},
	}
	return s.postMessage(ctx, ts, project, payload)
}

func (s *Sender) postMessage(ctx context.Context, ts oauth2.TokenSource, project string, body map[string]any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	tok, err := ts.Token()
	if err != nil {
		return fmt.Errorf("fcm token: %w", err)
	}
	url := "https://fcm.googleapis.com/v1/projects/" + project + "/messages:send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	if res.StatusCode == http.StatusNotFound ||
		bytes.Contains(respBody, []byte("UNREGISTERED")) ||
		bytes.Contains(respBody, []byte("INVALID_ARGUMENT")) {
		return fmt.Errorf("fcm dead token: %s", truncate(respBody))
	}
	return fmt.Errorf("fcm %d: %s", res.StatusCode, truncate(respBody))
}

func ExplainFail(err error, kind string) string {
	switch kind {
	case "no_sender":
		return "Firebase is not set up. Save a service account in Settings → Firebase."
	case "no_token":
		return "No device push token. Open the app once so it can register."
	case "tokens":
		return "Could not load this account’s push tokens."
	}
	if err == nil {
		return "Send failed."
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not configured"), strings.Contains(msg, "invalid fcm"), strings.Contains(msg, "invalid credentials"):
		return "Firebase credentials are missing or invalid. Check Settings → Firebase."
	case strings.Contains(msg, "dead token"), strings.Contains(msg, "unregistered"):
		return "This device’s push token is no longer valid. Ask them to open the app again."
	case strings.Contains(msg, "fcm token"):
		return "Could not get an FCM access token from Google. Check the service account."
	case strings.Contains(msg, "fcm 403"), strings.Contains(msg, "permission"):
		return "Google refused FCM (permission). Check the Firebase project and service account."
	case strings.Contains(msg, "fcm 404"):
		return "FCM project was not found."
	case strings.Contains(msg, "deadline"), strings.Contains(msg, "timeout"):
		return "Google timed out. Try again."
	default:
		return "FCM did not accept the message."
	}
}

func IsDeadToken(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "dead token") ||
		strings.Contains(msg, "UNREGISTERED") ||
		strings.Contains(msg, "INVALID_ARGUMENT")
}

func callBody(kind string) string {
	if kind == "video" {
		return "Incoming video call"
	}
	return "Incoming voice call"
}

func truncate(b []byte) string {
	s := string(b)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

func projectIDFromSA(raw []byte) string {
	var meta struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(raw, &meta)
	return strings.TrimSpace(meta.ProjectID)
}

// ─── credential document shapes ──────────────────────────────────────────────

// fcmDoc is the multi-account wrapper stored in app_settings. A bare Firebase
// service-account object is also accepted and normalized on write.
type fcmDoc struct {
	Default  string      `json:"default,omitempty"`
	Accounts []fcmAccount `json:"accounts"`
}

type fcmAccount struct {
	ID             string          `json:"id"`
	ServiceAccount json.RawMessage `json:"service_account"`
}

// NormalizeFCMCredentials accepts either a raw Firebase SA JSON or the
// multi-account wrapper and returns a canonical wrapper suitable for storage.
func NormalizeFCMCredentials(raw []byte) (json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("empty credentials")
	}
	if !json.Valid(raw) {
		return nil, fmt.Errorf("credentials must be JSON")
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("credentials must be a JSON object")
	}
	if _, ok := probe["accounts"]; ok {
		var doc fcmDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("invalid multi-account credentials")
		}
		if len(doc.Accounts) == 0 {
			return nil, fmt.Errorf("accounts list is empty")
		}
		ids := make(map[string]struct{}, len(doc.Accounts))
		for i, a := range doc.Accounts {
			id := strings.TrimSpace(a.ID)
			if id == "" {
				id = "default"
				doc.Accounts[i].ID = id
			}
			if _, dup := ids[id]; dup {
				return nil, fmt.Errorf("duplicate account id %q", id)
			}
			ids[id] = struct{}{}
			if err := validateServiceAccount(a.ServiceAccount); err != nil {
				return nil, fmt.Errorf("account %q: %w", id, err)
			}
		}
		if doc.Default == "" {
			doc.Default = doc.Accounts[0].ID
		}
		if _, ok := ids[doc.Default]; !ok {
			return nil, fmt.Errorf("default account %q not in accounts", doc.Default)
		}
		out, err := json.Marshal(doc)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	// Bare Firebase service-account file.
	if err := validateServiceAccount(raw); err != nil {
		return nil, err
	}
	doc := fcmDoc{
		Default: "default",
		Accounts: []fcmAccount{{
			ID:             "default",
			ServiceAccount: json.RawMessage(append([]byte(nil), raw...)),
		}},
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SelectServiceAccount picks one SA JSON from a stored blob (wrapper or bare).
func SelectServiceAccount(raw []byte, accountID string) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("empty credentials")
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, err
	}
	if _, ok := probe["accounts"]; !ok {
		if err := validateServiceAccount(raw); err != nil {
			return nil, err
		}
		return raw, nil
	}
	var doc fcmDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	want := strings.TrimSpace(accountID)
	if want == "" {
		want = doc.Default
	}
	if want == "" && len(doc.Accounts) > 0 {
		want = doc.Accounts[0].ID
	}
	for _, a := range doc.Accounts {
		if a.ID == want || (want == "" && a.ID == "default") {
			if err := validateServiceAccount(a.ServiceAccount); err != nil {
				return nil, err
			}
			return a.ServiceAccount, nil
		}
	}
	return nil, fmt.Errorf("fcm account %q not found", want)
}

// FCMStatus is the safe, public summary for admin GET (no private keys).
type FCMStatus struct {
	Configured bool     `json:"configured"`
	Default    string   `json:"default,omitempty"`
	AccountIDs []string `json:"account_ids,omitempty"`
	ProjectID  string   `json:"project_id,omitempty"`
}

// DescribeFCMCredentials summarizes stored credentials without leaking secrets.
func DescribeFCMCredentials(raw []byte) FCMStatus {
	if len(raw) == 0 || string(raw) == "null" {
		return FCMStatus{Configured: false}
	}
	sa, err := SelectServiceAccount(raw, "")
	if err != nil {
		return FCMStatus{Configured: false}
	}
	status := FCMStatus{
		Configured: true,
		ProjectID:  projectIDFromSA(sa),
	}
	var probe map[string]json.RawMessage
	_ = json.Unmarshal(raw, &probe)
	if _, ok := probe["accounts"]; ok {
		var doc fcmDoc
		if json.Unmarshal(raw, &doc) == nil {
			status.Default = doc.Default
			for _, a := range doc.Accounts {
				status.AccountIDs = append(status.AccountIDs, a.ID)
			}
		}
	} else {
		status.Default = "default"
		status.AccountIDs = []string{"default"}
	}
	return status
}

func validateServiceAccount(raw []byte) error {
	if len(bytes.TrimSpace(raw)) == 0 || string(raw) == "null" {
		return fmt.Errorf("service_account is empty")
	}
	var meta struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		PrivateKey  string `json:"private_key"`
		ClientEmail string `json:"client_email"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return fmt.Errorf("service_account must be a JSON object")
	}
	if meta.Type != "" && meta.Type != "service_account" {
		return fmt.Errorf("expected type service_account")
	}
	if strings.TrimSpace(meta.ProjectID) == "" {
		return fmt.Errorf("project_id required")
	}
	if strings.TrimSpace(meta.PrivateKey) == "" {
		return fmt.Errorf("private_key required")
	}
	if strings.TrimSpace(meta.ClientEmail) == "" {
		return fmt.Errorf("client_email required")
	}
	return nil
}
