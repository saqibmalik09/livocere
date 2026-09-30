package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// PushToken is one device's FCM registration.
type PushToken struct {
	DeviceID int64
	UserID   int64
	Token    string
	Platform int16 // 1 android · 2 ios · 3 web
}

// UpsertPushToken replaces the token for this device. A reinstall that gets a
// new FCM token must not leave the old one delivering to a ghost. The same FCM
// string can also move between device rows (account switch / reinstall before
// the old row dies): clear the UNIQUE(token) holder first so the upsert cannot
// fail and leave the account with no live token.
func (s *Store) UpsertPushToken(ctx context.Context, deviceID, userID int64, token string, platform int16, appVersion string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("upsert push token begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		DELETE FROM device_push_tokens
		WHERE token = $1 AND device_id <> $2`, token, deviceID); err != nil {
		return fmt.Errorf("upsert push token clear: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO device_push_tokens (device_id, user_id, token, platform, app_version, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (device_id) DO UPDATE
		SET user_id = EXCLUDED.user_id,
		    token = EXCLUDED.token,
		    platform = EXCLUDED.platform,
		    app_version = EXCLUDED.app_version,
		    updated_at = now()`,
		deviceID, userID, token, platform, appVersion,
	); err != nil {
		return fmt.Errorf("upsert push token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("upsert push token commit: %w", err)
	}
	return nil
}

// ClearPushToken drops a token the provider said is dead (Unregistered).
func (s *Store) ClearPushToken(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_push_tokens WHERE token = $1`, token)
	if err != nil {
		return fmt.Errorf("clear push token: %w", err)
	}
	return nil
}

// ClearDevicePushToken clears whatever this device had registered.
func (s *Store) ClearDevicePushToken(ctx context.Context, deviceID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM device_push_tokens WHERE device_id = $1`, deviceID)
	if err != nil {
		return fmt.Errorf("clear device push token: %w", err)
	}
	return nil
}

// PushTokensForUsers returns every live token registered by the given
// accounts. Only the account that registered the device receives its pushes,
// so a phone that switched accounts never shows the previous account's mail.
func (s *Store) PushTokensForUsers(ctx context.Context, userIDs []int64) ([]PushToken, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT device_id, user_id, token, platform
		FROM device_push_tokens
		WHERE user_id = ANY($1)`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("push tokens: %w", err)
	}
	defer rows.Close()
	out := make([]PushToken, 0, len(userIDs))
	for rows.Next() {
		var t PushToken
		if err := rows.Scan(&t.DeviceID, &t.UserID, &t.Token, &t.Platform); err != nil {
			return nil, fmt.Errorf("scan push token: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// MarkPushTokens stamps the last provider outcome on each device in one write.
func (s *Store) MarkPushTokens(ctx context.Context, okDevices, failedDevices []int64) error {
	if len(okDevices) == 0 && len(failedDevices) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE device_push_tokens
		SET last_success_at = CASE WHEN device_id = ANY($1) THEN now() ELSE last_success_at END,
		    last_failure_at = CASE WHEN device_id = ANY($2) THEN now() ELSE last_failure_at END
		WHERE device_id = ANY($1) OR device_id = ANY($2)`, okDevices, failedDevices)
	if err != nil {
		return fmt.Errorf("mark push tokens: %w", err)
	}
	return nil
}

// ─── preferences ─────────────────────────────────────────────────────────────

// NotificationMuted returns the muted bitmask for one account (0 = all on).
func (s *Store) NotificationMuted(ctx context.Context, userID int64) (int64, error) {
	var muted int64
	err := s.pool.QueryRow(ctx, `SELECT muted FROM notification_prefs WHERE user_id = $1`, userID).Scan(&muted)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("notification prefs: %w", err)
	}
	return muted, nil
}

// NotificationMutedMany returns muted bitmasks for accounts that changed the
// default; absent ids are all-on.
func (s *Store) NotificationMutedMany(ctx context.Context, userIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64)
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, muted FROM notification_prefs
		WHERE user_id = ANY($1) AND muted <> 0`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("notification prefs many: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, m int64
		if err := rows.Scan(&id, &m); err != nil {
			return nil, fmt.Errorf("scan notification prefs: %w", err)
		}
		out[id] = m
	}
	return out, rows.Err()
}

// SetNotificationMuted stores the whole bitmask (last write wins).
func (s *Store) SetNotificationMuted(ctx context.Context, userID, muted int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO notification_prefs (user_id, muted, updated_at) VALUES ($1, $2, now())
		ON CONFLICT (user_id) DO UPDATE SET muted = EXCLUDED.muted, updated_at = now()`, userID, muted)
	if err != nil {
		return fmt.Errorf("set notification prefs: %w", err)
	}
	return nil
}

// ─── delivery queue ──────────────────────────────────────────────────────────

// Push delivery states.
const (
	PushPending int16 = 0
	PushSent    int16 = 1
	PushSkipped int16 = 2
	PushFailed  int16 = 3
)

// PushEvent is one notification, shared by every recipient's delivery row.
type PushEvent struct {
	ID        int64
	Category  string
	Title     string
	Body      string
	Dest      string
	Params    map[string]string
	Tag       string
	Image     string
	TTLSec    int32
	CreatedAt time.Time
}

// PushJob is one claimed delivery.
type PushJob struct {
	EventID  int64
	UserID   int64
	Attempts int16
}

// PushOutcome closes (or reschedules) one delivery.
type PushOutcome struct {
	EventID int64
	UserID  int64
	State   int16
	Reason  string
	NextAt  time.Time // only read when State == PushPending
}

// InsertPushEvent stores the event and one pending delivery per recipient in
// one transaction. Replaying the same event id is a no-op.
func (s *Store) InsertPushEvent(ctx context.Context, ev PushEvent, userIDs []int64) error {
	params, err := json.Marshal(ev.Params)
	if err != nil {
		return fmt.Errorf("push event params: %w", err)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("push event begin: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO push_events (id, category, title, body, dest, params, tag, image, ttl_sec)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO NOTHING`,
		ev.ID, ev.Category, ev.Title, ev.Body, ev.Dest, params, ev.Tag, ev.Image, ev.TTLSec); err != nil {
		return fmt.Errorf("push event: %w", err)
	}
	if len(userIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO push_deliveries (event_id, user_id)
			SELECT $1, u FROM unnest($2::bigint[]) AS u
			ON CONFLICT DO NOTHING`, ev.ID, userIDs); err != nil {
			return fmt.Errorf("push deliveries: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// EnqueueFollowerPush adds one page of a host's followers to an event, walking
// follower_id as a keyset. Returns the last follower id and the page size.
func (s *Store) EnqueueFollowerPush(ctx context.Context, eventID, hostID, afterID int64, limit int) (int64, int, error) {
	var last int64
	var n int
	err := s.pool.QueryRow(ctx, `
		WITH page AS (
			SELECT follower_id FROM follows
			WHERE followee_id = $2 AND follower_id > $3
			ORDER BY follower_id
			LIMIT $4
		), ins AS (
			INSERT INTO push_deliveries (event_id, user_id)
			SELECT $1, follower_id FROM page
			ON CONFLICT DO NOTHING
		)
		SELECT COALESCE(max(follower_id), 0), count(*) FROM page`,
		eventID, hostID, afterID, limit).Scan(&last, &n)
	if err != nil {
		return 0, 0, fmt.Errorf("enqueue follower push: %w", err)
	}
	return last, n, nil
}

// ClaimPushDeliveries leases up to limit due deliveries. The lease pushes
// next_at forward so a crashed worker's rows come back on their own.
func (s *Store) ClaimPushDeliveries(ctx context.Context, limit int, lease time.Duration) ([]PushJob, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT event_id, user_id FROM push_deliveries
			WHERE state = 0 AND next_at <= now()
			ORDER BY next_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE push_deliveries d
		SET next_at = now() + make_interval(secs => $2), attempts = d.attempts + 1, updated_at = now()
		FROM due
		WHERE d.event_id = due.event_id AND d.user_id = due.user_id
		RETURNING d.event_id, d.user_id, d.attempts`, limit, lease.Seconds())
	if err != nil {
		return nil, fmt.Errorf("claim push: %w", err)
	}
	defer rows.Close()
	out := make([]PushJob, 0, limit)
	for rows.Next() {
		var j PushJob
		if err := rows.Scan(&j.EventID, &j.UserID, &j.Attempts); err != nil {
			return nil, fmt.Errorf("scan push job: %w", err)
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// PushEventsByIDs loads the events a claimed batch refers to.
func (s *Store) PushEventsByIDs(ctx context.Context, ids []int64) (map[int64]PushEvent, error) {
	out := make(map[int64]PushEvent, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, category, title, body, dest, params, tag, image, ttl_sec, created_at
		FROM push_events WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("push events: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e PushEvent
		var params []byte
		if err := rows.Scan(&e.ID, &e.Category, &e.Title, &e.Body, &e.Dest, &params, &e.Tag, &e.Image, &e.TTLSec, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan push event: %w", err)
		}
		_ = json.Unmarshal(params, &e.Params)
		out[e.ID] = e
	}
	return out, rows.Err()
}

// FinishPushDeliveries writes a whole batch of outcomes in one statement.
func (s *Store) FinishPushDeliveries(ctx context.Context, outs []PushOutcome) error {
	if len(outs) == 0 {
		return nil
	}
	events := make([]int64, len(outs))
	users := make([]int64, len(outs))
	states := make([]int16, len(outs))
	reasons := make([]string, len(outs))
	nexts := make([]time.Time, len(outs))
	now := time.Now()
	for i, o := range outs {
		events[i], users[i], states[i], reasons[i] = o.EventID, o.UserID, o.State, o.Reason
		nexts[i] = o.NextAt
		if nexts[i].IsZero() {
			nexts[i] = now
		}
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE push_deliveries d
		SET state = o.state, reason = o.reason, next_at = o.next_at, updated_at = now()
		FROM unnest($1::bigint[], $2::bigint[], $3::smallint[], $4::text[], $5::timestamptz[])
		     AS o(event_id, user_id, state, reason, next_at)
		WHERE d.event_id = o.event_id AND d.user_id = o.user_id`,
		events, users, states, reasons, nexts)
	if err != nil {
		return fmt.Errorf("finish push: %w", err)
	}
	return nil
}

// PrunePushEvents drops old events (and their deliveries) in bounded batches.
func (s *Store) PrunePushEvents(ctx context.Context, before time.Time, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM push_events
		WHERE id IN (SELECT id FROM push_events WHERE created_at < $1 LIMIT $2)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("prune push: %w", err)
	}
	return tag.RowsAffected(), nil
}

// PushStatRow is one category × state bucket.
type PushStatRow struct {
	Category string `json:"category"`
	State    int16  `json:"state"`
	Reason   string `json:"reason"`
	Count    int64  `json:"count"`
}

// PushStats buckets recent deliveries for the console.
func (s *Store) PushStats(ctx context.Context, since time.Time) ([]PushStatRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.category, d.state, CASE WHEN d.state IN (2, 3) THEN d.reason ELSE '' END, count(*)
		FROM push_deliveries d
		JOIN push_events e ON e.id = d.event_id
		WHERE d.updated_at >= $1
		GROUP BY 1, 2, 3
		ORDER BY 1, 2, 4 DESC
		LIMIT 200`, since)
	if err != nil {
		return nil, fmt.Errorf("push stats: %w", err)
	}
	defer rows.Close()
	out := make([]PushStatRow, 0, 32)
	for rows.Next() {
		var r PushStatRow
		if err := rows.Scan(&r.Category, &r.State, &r.Reason, &r.Count); err != nil {
			return nil, fmt.Errorf("scan push stats: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
