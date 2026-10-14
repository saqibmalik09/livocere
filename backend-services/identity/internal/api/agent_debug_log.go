package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

// #region agent log
var agentLogMu sync.Mutex

// agentDebugLog writes one NDJSON line for the submitFlow debug session.
// Best-effort only — never blocks money paths on logging failure.
func agentDebugLog(hypothesisID, location, message string, data map[string]any) {
	payload := map[string]any{
		"sessionId":    "f45a4d",
		"runId":        "pre-fix",
		"hypothesisId": hypothesisID,
		"location":     location,
		"message":      message,
		"data":         data,
		"timestamp":    time.Now().UnixMilli(),
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return
	}
	b = append(b, '\n')

	agentLogMu.Lock()
	paths := []string{
		`c:\projects\tiktok-global-platform\debug-f45a4d.log`,
		`debug-f45a4d.log`,
	}
	for _, p := range paths {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			continue
		}
		_, _ = f.Write(b)
		_ = f.Close()
		break
	}
	agentLogMu.Unlock()

	go func() {
		req, err := http.NewRequest(http.MethodPost,
			"http://127.0.0.1:7840/ingest/d056e666-b12a-49a4-97bc-32283e08dc06",
			bytes.NewReader(b[:len(b)-1]))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Debug-Session-Id", "f45a4d")
		client := &http.Client{Timeout: 400 * time.Millisecond}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()
}

// #endregion
