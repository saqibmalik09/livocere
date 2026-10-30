package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// CrashReport is one incoming client crash, already trimmed by the handler.
type CrashReport struct {
	Exception  string
	Message    string
	Frame      string
	Trace      string
	AppVersion string
	Android    string
	Device     string
}

// CrashGroup is one distinct crash as the admin table shows it.
type CrashGroup struct {
	Fingerprint string     `json:"fingerprint"`
	Exception   string     `json:"exception"`
	Message     string     `json:"message"`
	Frame       string     `json:"frame"`
	Trace       string     `json:"trace"`
	AppVersion  string     `json:"app_version"`
	Android     string     `json:"android"`
	Device      string     `json:"device"`
	Reports     int64      `json:"reports"`
	FirstSeen   time.Time  `json:"first_seen"`
	LastSeen    time.Time  `json:"last_seen"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

// CrashFingerprint groups reports of the same bug. Exception class plus the
// first app frame is what makes two crashes "the same crash" to a human
// reading a list; the message is deliberately excluded because it usually
// carries a varying id ("Key camp-1234 was already used") that would split
// one bug into thousands of rows.
//
// Computed here and never taken from the client, so a public endpoint cannot
// be used to mint unbounded rows.
func CrashFingerprint(exception, frame string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(exception) + "\n" + strings.TrimSpace(frame)))
	return hex.EncodeToString(sum[:16])
}

// RecordAppCrash folds one report into its group: a new crash inserts, a
// known one bumps the count and refreshes the sample. One primary-key
// upsert, so a mass-crash event costs one row write per report and never
// grows the table.
//
// A report against a group an operator already marked resolved clears that
// flag: the fix did not take, or it came back, and it has to be visible
// again rather than staying quietly ticked off.
func (s *Store) RecordAppCrash(ctx context.Context, in CrashReport) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_crash_reports
		    (fingerprint, exception, message, frame, trace, app_version, android, device, reports, first_seen, last_seen)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, now(), now())
		ON CONFLICT (fingerprint) DO UPDATE SET
		    message     = EXCLUDED.message,
		    trace       = EXCLUDED.trace,
		    app_version = EXCLUDED.app_version,
		    android     = EXCLUDED.android,
		    device      = EXCLUDED.device,
		    reports     = app_crash_reports.reports + 1,
		    last_seen   = now(),
		    resolved_at = NULL`,
		CrashFingerprint(in.Exception, in.Frame),
		in.Exception, in.Message, in.Frame, in.Trace, in.AppVersion, in.Android, in.Device)
	return err
}

// ListAppCrashes is the admin table: what is breaking, worst first. Bounded
// by limit; unresolved groups lead, then newest.
func (s *Store) ListAppCrashes(ctx context.Context, includeResolved bool, limit int) ([]CrashGroup, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT fingerprint, exception, message, frame, trace, app_version, android, device,
		       reports, first_seen, last_seen, resolved_at
		  FROM app_crash_reports
		 WHERE ($1 OR resolved_at IS NULL)
		 ORDER BY (resolved_at IS NULL) DESC, last_seen DESC
		 LIMIT $2`, includeResolved, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CrashGroup, 0, limit)
	for rows.Next() {
		var g CrashGroup
		if err := rows.Scan(&g.Fingerprint, &g.Exception, &g.Message, &g.Frame, &g.Trace,
			&g.AppVersion, &g.Android, &g.Device, &g.Reports, &g.FirstSeen, &g.LastSeen, &g.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ResolveAppCrash ticks a group off (or puts it back). A later report
// un-resolves it again, so this is a statement about the fix that shipped,
// not a way to silence a crash.
func (s *Store) ResolveAppCrash(ctx context.Context, fingerprint string, resolved bool) error {
	var at any
	if resolved {
		at = time.Now().UTC()
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE app_crash_reports SET resolved_at = $2 WHERE fingerprint = $1`, fingerprint, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
