package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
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

// Sender delivers high-priority FCM data messages. Nil-safe: a missing
// credentials file makes every send a no-op so identity still boots.
type Sender struct {
	project string
	ts      oauth2.TokenSource
	client  *http.Client
}

// NewFromFile builds a sender from a Firebase service-account JSON. Empty path
// or a missing file returns a no-op sender (logged once), never an error that
// would take the API down.
func NewFromFile(path, projectOverride string) *Sender {
	path = strings.TrimSpace(path)
	if path == "" {
		slog.Warn("push: FCM_CREDENTIALS_FILE unset; incoming-call push disabled")
		return &Sender{}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		slog.Warn("push: cannot read FCM credentials; incoming-call push disabled", "path", path, "err", err)
		return &Sender{}
	}
	creds, err := google.CredentialsFromJSON(context.Background(), raw,
		"https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		slog.Warn("push: invalid FCM credentials JSON; incoming-call push disabled", "err", err)
		return &Sender{}
	}
	project := strings.TrimSpace(projectOverride)
	if project == "" {
		var meta struct {
			ProjectID string `json:"project_id"`
		}
		_ = json.Unmarshal(raw, &meta)
		project = meta.ProjectID
	}
	if project == "" {
		slog.Warn("push: FCM project_id missing; set FCM_PROJECT_ID")
		return &Sender{}
	}
	slog.Info("push: FCM ready", "project", project)
	return &Sender{
		project: project,
		ts:      creds.TokenSource,
		client:  &http.Client{Timeout: 8 * time.Second},
	}
}

// Ready is true when a real send will leave the box.
func (s *Sender) Ready() bool { return s != nil && s.ts != nil && s.project != "" }

// SendCallInvite wakes a device for an incoming call. Failures are logged and
// returned so the caller can drop a dead token; the call itself still rings
// over the SSE stream for anyone who is online.
func (s *Sender) SendCallInvite(ctx context.Context, inv CallInvite) error {
	if !s.Ready() || inv.Token == "" {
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
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	tok, err := s.ts.Token()
	if err != nil {
		return fmt.Errorf("fcm token: %w", err)
	}
	url := "https://fcm.googleapis.com/v1/projects/" + s.project + "/messages:send"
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
	// Unregistered / InvalidArgument → caller should delete the token.
	if res.StatusCode == http.StatusNotFound ||
		bytes.Contains(respBody, []byte("UNREGISTERED")) ||
		bytes.Contains(respBody, []byte("INVALID_ARGUMENT")) {
		return fmt.Errorf("fcm dead token: %s", truncate(respBody))
	}
	return fmt.Errorf("fcm %d: %s", res.StatusCode, truncate(respBody))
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
