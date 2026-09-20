// Package httpx: shared HTTP plumbing — JSON envelopes, structured errors,
// request IDs, client IP extraction, body limits, and an in-memory token
// bucket rate limiter (per-instance; the distributed limiter arrives with
// the gateway/cache plane).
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

// Error is a structured API error with a stable machine code.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// E builds an API error.
func E(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

type envelope struct {
	Data  any    `json:"data,omitempty"`
	Error *Error `json:"error,omitempty"`
}

// WriteJSON writes a success envelope.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Data: data})
}

// WriteError writes an error envelope; unknown errors become opaque 500s.
func WriteError(w http.ResponseWriter, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		slog.Error("internal error", "err", err)
		apiErr = E(http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(envelope{Error: apiErr})
}

// ReadJSON decodes a bounded request body into dst.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return E(http.StatusBadRequest, "invalid_request", "Malformed request body.")
	}
	return nil
}

// ClientIP extracts the caller IP, trusting standard proxy headers.
func ClientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		if i := strings.IndexByte(fwd, ','); i > 0 {
			return strings.TrimSpace(fwd[:i])
		}
		return strings.TrimSpace(fwd)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// RateLimiter is a bounded in-memory token bucket per key. Old buckets are
// evicted on sweep; memory is capped so hostile key cardinality cannot grow
// the map without bound.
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

// LimitMiddleware rejects over-limit calls with 429, keyed by client IP.
func LimitMiddleware(l *RateLimiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(ClientIP(r) + "|" + r.URL.Path) {
			WriteError(w, E(http.StatusTooManyRequests, "rate_limited", "Too many attempts. Slow down."))
			return
		}
		next.ServeHTTP(w, r)
	})
}
