package store

import (
	"context"
	"log/slog"
	"time"
)

// Attempt kinds.
const (
	KindSignupEmail      int16 = 1
	KindGoogle           int16 = 2
	KindLogin            int16 = 3
	KindRefresh          int16 = 4
	KindPasswordActivate int16 = 5
	KindLogout           int16 = 6
	KindPasswordReset    int16 = 7
	KindEmailVerify      int16 = 8
	KindRoleChange       int16 = 9
	KindPasswordChange   int16 = 10
	KindAccountDelete    int16 = 11
)

// Attempt outcomes.
const (
	OutcomeOK                    int16 = 1
	OutcomeBlockedDevice         int16 = 2
	OutcomeBlockedIdentity       int16 = 3
	OutcomeDeviceLimit           int16 = 4
	OutcomeBadCredentials        int16 = 5
	OutcomeDuplicate             int16 = 6
	OutcomeInvalid               int16 = 7
	OutcomeCountryBlocked        int16 = 8
	OutcomeTokenReuse            int16 = 9
	OutcomePasswordLoginInactive int16 = 10
	OutcomeError                 int16 = 11
)

// Attempt is one audit-log row.
type Attempt struct {
	Kind       int16
	Identifier string
	UserID     int64 // 0 when unknown
	DeviceID   int64 // 0 when unknown
	IP         string
	Outcome    int16
	Message    string
}

// AttemptLogger writes the security audit log asynchronously: the auth hot
// path enqueues and returns; a single writer drains. If the buffer is full
// the attempt is dropped with a warning — logging never stalls a login.
type AttemptLogger struct {
	store *Store
	ids   func() int64
	ch    chan Attempt
	done  chan struct{}
}

// NewAttemptLogger starts the background writer.
func NewAttemptLogger(s *Store, nextID func() int64) *AttemptLogger {
	l := &AttemptLogger{
		store: s,
		ids:   nextID,
		ch:    make(chan Attempt, 1024),
		done:  make(chan struct{}),
	}
	go l.run()
	return l
}

// Log enqueues an attempt without blocking.
func (l *AttemptLogger) Log(a Attempt) {
	select {
	case l.ch <- a:
	default:
		slog.Warn("auth attempt log dropped: buffer full")
	}
}

// Close drains pending rows and stops the writer.
func (l *AttemptLogger) Close() {
	close(l.ch)
	<-l.done
}

func (l *AttemptLogger) run() {
	defer close(l.done)
	for a := range l.ch {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		// Pass SQL NULL (not 0) for unknown ids. `nullif($n, 0)` makes Postgres
		// infer int4 from the literal 0, which cannot hold a snowflake BIGINT.
		var userID, deviceID any
		if a.UserID != 0 {
			userID = a.UserID
		}
		if a.DeviceID != 0 {
			deviceID = a.DeviceID
		}
		var identifier, ip any
		if a.Identifier != "" {
			identifier = a.Identifier
		}
		if a.IP != "" {
			ip = a.IP
		}
		_, err := l.store.pool.Exec(ctx,
			`INSERT INTO auth_attempts (id, kind, identifier, user_id, device_id, ip, outcome, message)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			l.ids(), a.Kind, identifier, userID, deviceID, ip, a.Outcome, a.Message,
		)
		cancel()
		if err != nil {
			slog.Error("auth attempt log write failed", "err", err)
		}
	}
}
