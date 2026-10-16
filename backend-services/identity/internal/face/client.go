// Package face is the face-verification engine: server-issued liveness
// challenges, a bounded worker queue in front of the xani-face sidecar
// (detect + embed + anti-spoof), pgvector duplicate search, and the
// fail-closed decision logic. Every failure path lands on "pending" or an
// explicit retryable error — no failure can produce "verified".
package face

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"time"
)

// sidecarClient talks to the local xani-face process. One tight timeout per
// call; the circuit above it is the bounded queue — when the sidecar is slow
// the queue fills and new submissions are told to retry, instead of piling
// goroutines onto a struggling process.
type sidecarClient struct {
	base string
	http *http.Client
}

func newSidecar(base string, timeout time.Duration) *sidecarClient {
	return &sidecarClient{base: base, http: &http.Client{Timeout: timeout}}
}

// processResult is the sidecar's verdict on one capture.
type processResult struct {
	OK bool `json:"ok"`
	// Code on failure: no_face | multi_face | low_quality | spoof |
	// challenge_failed. Empty when OK.
	Code         string    `json:"code"`
	Reason       string    `json:"reason"`
	Embedding    []float32 `json:"embedding"`
	Quality      float32   `json:"quality"`
	SpoofScore   float32   `json:"spoof_score"`
	ModelVersion string    `json:"model_version"`
	// ThumbB64 is a ~96px JPEG the dashboard lists use, made by the sidecar so
	// the Go process never decodes images.
	ThumbB64 string `json:"thumb_b64"`
}

// process sends the final frame plus the challenge keyframes and the issued
// sequence; the sidecar validates the head-turn geometry, runs anti-spoof on
// the final frame, and returns the embedding.
func (c *sidecarClient) process(ctx context.Context, final []byte, frames [][]byte, sequence []string, minQuality float64) (processResult, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	seq, _ := json.Marshal(sequence)
	if err := w.WriteField("sequence", string(seq)); err != nil {
		return processResult{}, err
	}
	if err := w.WriteField("min_quality", strconv.FormatFloat(minQuality, 'f', -1, 64)); err != nil {
		return processResult{}, err
	}
	part, err := w.CreateFormFile("final", "final.jpg")
	if err != nil {
		return processResult{}, err
	}
	if _, err := part.Write(final); err != nil {
		return processResult{}, err
	}
	for i, f := range frames {
		p, err := w.CreateFormFile(fmt.Sprintf("frame%d", i), fmt.Sprintf("frame%d.jpg", i))
		if err != nil {
			return processResult{}, err
		}
		if _, err := p.Write(f); err != nil {
			return processResult{}, err
		}
	}
	if err := w.Close(); err != nil {
		return processResult{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/process", &body)
	if err != nil {
		return processResult{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return processResult{}, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode/100 != 2 {
		return processResult{}, fmt.Errorf("face sidecar: status %d", resp.StatusCode)
	}
	var out processResult
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return processResult{}, err
	}
	return out, nil
}

// thumb decodes the sidecar's base64 thumbnail ("" when absent).
func (r processResult) thumb() []byte {
	if r.ThumbB64 == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(r.ThumbB64)
	if err != nil {
		return nil
	}
	return b
}
