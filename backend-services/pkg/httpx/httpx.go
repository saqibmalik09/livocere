// Package httpx is the single HTTP contract every Xani service speaks.
//
// EVERY response — success or failure, every endpoint, every version — is the
// same four-key envelope so one client class can parse all of them:
//
//	{ "statusCode": 200, "error": false, "message": "OK", "data": { ... } }
//	{ "statusCode": 409, "error": true,  "message": "That username is taken.",
//	  "code": "duplicate_username", "data": {} }
//
// `data` is ALWAYS a JSON object (never null, never a bare array) so clients
// can index it without null checks; lists live at `data.items`. `code` is the
// stable machine string clients branch on — `message` is human text that may
// be reworded or localized at any time and must never be parsed.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Error is an API failure with a stable machine code.
type Error struct {
	Status  int            // HTTP status
	Code    string         // stable machine code, e.g. "duplicate_email"
	Message string         // human text, safe to show in UI
	Fields  map[string]any // optional per-field validation detail
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// E builds an API error.
func E(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// WithFields attaches per-field validation detail, surfaced as data.fields.
func (e *Error) WithFields(fields map[string]any) *Error {
	e.Fields = fields
	return e
}

// Envelope is the wire shape. Keys are fixed and always present (except the
// error-only `code`), because clients decode one struct for every call.
type Envelope struct {
	StatusCode int    `json:"statusCode"`
	Error      bool   `json:"error"`
	Message    string `json:"message"`
	Code       string `json:"code,omitempty"`
	Data       any    `json:"data"`
}

var emptyData = struct{}{}

// WriteJSON writes a success envelope. Pass nil data for "no body needed".
func WriteJSON(w http.ResponseWriter, status int, message string, data any) {
	if message == "" {
		message = "OK"
	}
	if data == nil {
		data = emptyData
	}
	write(w, Envelope{StatusCode: status, Error: false, Message: message, Data: data})
}

// WriteList writes a keyset-paginated collection. Lists are never the root of
// `data`; they are `data.items` with `data.next_cursor` so a response can grow
// new fields without breaking a single client.
func WriteList(w http.ResponseWriter, message string, items any, nextCursor string) {
	if items == nil {
		items = []any{}
	}
	payload := map[string]any{"items": items}
	if nextCursor != "" {
		payload["next_cursor"] = nextCursor
	}
	WriteJSON(w, http.StatusOK, message, payload)
}

// WriteError writes a failure envelope. Unknown errors become opaque 500s so
// internal detail (SQL, hostnames, stack shape) never reaches a client.
func WriteError(w http.ResponseWriter, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		slog.Error("unhandled internal error", "err", err)
		apiErr = E(http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
	data := any(emptyData)
	if len(apiErr.Fields) > 0 {
		data = map[string]any{"fields": apiErr.Fields}
	}
	write(w, Envelope{
		StatusCode: apiErr.Status,
		Error:      true,
		Message:    apiErr.Message,
		Code:       apiErr.Code,
		Data:       data,
	})
}

func write(w http.ResponseWriter, env Envelope) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(env.StatusCode)
	_ = json.NewEncoder(w).Encode(env)
}

// ReadJSON decodes a bounded request body into dst.
//
// Unknown fields are ignored on purpose: an app build is often a step ahead
// of the server it talks to (store rollout vs. deploy window), and a new
// optional field must degrade to "not set", never to a 400 on a core flow.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		return E(http.StatusUnsupportedMediaType, "unsupported_media_type", "Send JSON.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return E(http.StatusBadRequest, "invalid_request", "The request body could not be read.")
	}
	return nil
}

// ClientIP extracts the caller IP, trusting standard proxy headers (we run
// behind nginx, which sets X-Forwarded-For).
func ClientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if i := strings.IndexByte(fwd, ','); i > 0 {
			return strings.TrimSpace(fwd[:i])
		}
		return strings.TrimSpace(fwd)
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return strings.TrimSpace(ip)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Bearer extracts the access token from the Authorization header.
func Bearer(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return "", false
	}
	return token, true
}

// RateLimiter is a bounded in-memory token bucket per key. Old buckets are
// evicted on sweep, so hostile key cardinality cannot grow the map without
// bound (the distributed limiter arrives with the cache plane).
type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	rate     float64 // tokens per second
	burst    float64
	maxKeys  int
	lastSwep time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewRateLimiter allows `burst` immediate requests and `perMinute` sustained.
func NewRateLimiter(perMinute, burst, maxKeys int) *RateLimiter {
	return &RateLimiter{
		buckets:  make(map[string]*bucket),
		rate:     float64(perMinute) / 60.0,
		burst:    float64(burst),
		maxKeys:  maxKeys,
		lastSwep: time.Now(),
	}
}

// Allow reports whether the key may proceed now.
func (l *RateLimiter) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSwep) > time.Minute || len(l.buckets) > l.maxKeys {
		for k, b := range l.buckets {
			if now.Sub(b.last) > 2*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastSwep = now
	}

	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.maxKeys {
			return false // fail closed under map pressure
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens += now.Sub(b.last).Seconds() * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// LimitMiddleware rejects over-limit calls with 429, keyed by client IP+path.
func LimitMiddleware(l *RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(ClientIP(r) + "|" + r.URL.Path) {
			WriteError(w, E(http.StatusTooManyRequests, "rate_limited", "Too many attempts. Please wait a moment and try again."))
			return
		}
		next.ServeHTTP(w, r)
	})
}
