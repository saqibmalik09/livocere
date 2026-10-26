package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	PushJobQueued  int16 = 1
	PushJobSending int16 = 2
	PushJobDone    int16 = 3
	PushJobFailed  int16 = 4

	PushRcptPending int16 = 0
	PushRcptSent    int16 = 1
	PushRcptFailed  int16 = 2
	PushRcptSkipped int16 = 3

	// Delivery channels (bitmask on admin_push_jobs.channels).
	PushChannelPush  int16 = 1 // device push
	PushChannelInbox int16 = 2 // inbox system notice
)

type AdminPushJob struct {
	ID         int64      `json:"id,string"`
	CreatedBy  int64      `json:"created_by,string"`
	Title      string     `json:"title"`
	Body       string     `json:"body"`
	Audience   string     `json:"audience"`
	Channels   int16      `json:"channels"`
	Status     int16      `json:"status"`
	Total      int        `json:"total"`
	Sent       int        `json:"sent"`
	Failed     int        `json:"failed"`
	Skipped    int        `json:"skipped"`
	FailReason string     `json:"fail_reason,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

type AdminPushPerson struct {
	ID        int64  `json:"id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL  string `json:"avatar_url"`
	Status     int16  `json:"status,omitempty"`
	FailReason string `json:"fail_reason,omitempty"`
}

func (s *Store) CreateAdminPushJob(ctx context.Context, id, by int64, title, body, audience string, channels int16) error {
	if channels == 0 {
		channels = PushChannelPush
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO admin_push_jobs (id, created_by, title, body, audience, channels, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, by, title, body, audience, channels, PushJobSending)
	if err != nil {
		return fmt.Errorf("create push job: %w", err)
	}
	return nil
}

func (s *Store) GetAdminPushJob(ctx context.Context, id int64) (AdminPushJob, error) {
	var j AdminPushJob
	err := s.pool.QueryRow(ctx, `
		SELECT id, created_by, title, body, audience, channels, status, total, sent, failed, skipped,
		       COALESCE(fail_reason, ''), created_at, started_at, finished_at
		FROM admin_push_jobs WHERE id = $1`, id).Scan(
		&j.ID, &j.CreatedBy, &j.Title, &j.Body, &j.Audience, &j.Channels, &j.Status,
		&j.Total, &j.Sent, &j.Failed, &j.Skipped, &j.FailReason, &j.CreatedAt, &j.StartedAt, &j.FinishedAt,
	)
	if err != nil {
		return j, err
	}
	return j, nil
}

func (s *Store) ListAdminPushJobs(ctx context.Context, afterID int64, limit int) ([]AdminPushJob, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, created_by, title, body, audience, channels, status, total, sent, failed, skipped,
		       COALESCE(fail_reason, ''), created_at, started_at, finished_at
		FROM admin_push_jobs
		WHERE ($1 = 0 OR id < $1)
		ORDER BY id DESC
		LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list push jobs: %w", err)
	}
	defer rows.Close()
	out := make([]AdminPushJob, 0, limit)
	for rows.Next() {
		var j AdminPushJob
		if err := rows.Scan(
			&j.ID, &j.CreatedBy, &j.Title, &j.Body, &j.Audience, &j.Channels, &j.Status,
			&j.Total, &j.Sent, &j.Failed, &j.Skipped, &j.FailReason, &j.CreatedAt, &j.StartedAt, &j.FinishedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Store) HasActiveAdminPushJob(ctx context.Context) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM admin_push_jobs WHERE status IN (1, 2)`).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) NextQueuedAdminPushJob(ctx context.Context) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM admin_push_jobs WHERE status = $1 ORDER BY id LIMIT 1`, PushJobQueued).Scan(&id)
	return id, err
}

func (s *Store) QueueAdminPushJob(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs SET status = $2 WHERE id = $1 AND status = $3`,
		id, PushJobQueued, PushJobSending)
	return err
}

func (s *Store) MarkAdminPushJobSending(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs SET status = $2, started_at = COALESCE(started_at, now())
		WHERE id = $1 AND status IN ($3, $2)`,
		id, PushJobSending, PushJobQueued)
	return err
}

func (s *Store) FinishAdminPushJob(ctx context.Context, id int64, ok bool) error {
	st := PushJobDone
	if !ok {
		st = PushJobFailed
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs SET status = $2, finished_at = now() WHERE id = $1`, id, st)
	return err
}

func (s *Store) ResumeSendingAdminPushJobs(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs SET status = $1 WHERE status = $2`, PushJobQueued, PushJobSending)
	return err
}

func (s *Store) SetAdminPushJobTotal(ctx context.Context, id int64, total int) error {
	_, err := s.pool.Exec(ctx, `UPDATE admin_push_jobs SET total = $2 WHERE id = $1`, id, total)
	return err
}

func (s *Store) AddAdminPushJobCounts(ctx context.Context, id int64, sent, failed, skipped int) error {
	if sent == 0 && failed == 0 && skipped == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs
		SET sent = sent + $2, failed = failed + $3, skipped = skipped + $4
		WHERE id = $1`, id, sent, failed, skipped)
	return err
}

func (s *Store) InsertAdminPushRecipientsUsers(ctx context.Context, jobID int64, userIDs []int64) (int, error) {
	if len(userIDs) == 0 {
		return 0, nil
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO admin_push_recipients (job_id, user_id, username, full_name, avatar_url, status)
		SELECT $1, u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''), 0
		FROM users u
		JOIN profiles p ON p.user_id = u.id
		WHERE u.id = ANY($2) AND u.state = 1
		ON CONFLICT DO NOTHING`, jobID, userIDs)
	if err != nil {
		return 0, fmt.Errorf("insert push recipients: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) InsertAdminPushRecipientsRoles(ctx context.Context, jobID int64, roleIDs []int16) (int, error) {
	if len(roleIDs) == 0 {
		return 0, nil
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO admin_push_recipients (job_id, user_id, username, full_name, avatar_url, status)
		SELECT DISTINCT $1, u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''), 0
		FROM user_roles ur
		JOIN users u ON u.id = ur.user_id AND u.state = 1
		JOIN profiles p ON p.user_id = u.id
		WHERE ur.role_id = ANY($2)
		  AND ur.scope_type = $3
		  AND (ur.expires_at IS NULL OR ur.expires_at > now())
		ON CONFLICT DO NOTHING`, jobID, roleIDs, ScopeGlobal)
	if err != nil {
		return 0, fmt.Errorf("insert push role recipients: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) InsertAdminPushRecipientsAll(ctx context.Context, jobID int64) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO admin_push_recipients (job_id, user_id, username, full_name, avatar_url, status)
		SELECT $1, u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''), 0
		FROM users u
		LEFT JOIN profiles p ON p.user_id = u.id
		WHERE u.state = 1
		ON CONFLICT DO NOTHING`, jobID)
	if err != nil {
		return 0, fmt.Errorf("insert push all recipients: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) CountAdminPushPreviewAll(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM users WHERE state = 1`).Scan(&n)
	return n, err
}

func (s *Store) PreviewAdminPushAll(ctx context.Context, limit int) ([]AdminPushPerson, error) {
	if limit <= 0 || limit > 80 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, '')
		FROM users u
		LEFT JOIN profiles p ON p.user_id = u.id
		WHERE u.state = 1
		ORDER BY u.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPushPeople(rows)
}

func (s *Store) PreviewAdminPushUsers(ctx context.Context, userIDs []int64, limit int) ([]AdminPushPerson, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 80 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, '')
		FROM users u
		JOIN profiles p ON p.user_id = u.id
		WHERE u.id = ANY($1) AND u.state = 1
		ORDER BY u.id
		LIMIT $2`, userIDs, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPushPeople(rows)
}

func (s *Store) CountAdminPushUsers(ctx context.Context, userIDs []int64) (int, error) {
	if len(userIDs) == 0 {
		return 0, nil
	}
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM users WHERE id = ANY($1) AND state = 1`, userIDs).Scan(&n)
	return n, err
}

func (s *Store) PreviewAdminPushRoles(ctx context.Context, roleIDs []int16, limit int) ([]AdminPushPerson, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 80 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT u.id, u.username::text, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, '')
		FROM user_roles ur
		JOIN users u ON u.id = ur.user_id AND u.state = 1
		JOIN profiles p ON p.user_id = u.id
		WHERE ur.role_id = ANY($1)
		  AND ur.scope_type = $2
		  AND (ur.expires_at IS NULL OR ur.expires_at > now())
		ORDER BY u.id
		LIMIT $3`, roleIDs, ScopeGlobal, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPushPeople(rows)
}

func (s *Store) CountAdminPushRoles(ctx context.Context, roleIDs []int16) (int, error) {
	if len(roleIDs) == 0 {
		return 0, nil
	}
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(DISTINCT ur.user_id)
		FROM user_roles ur
		JOIN users u ON u.id = ur.user_id AND u.state = 1
		WHERE ur.role_id = ANY($1)
		  AND ur.scope_type = $2
		  AND (ur.expires_at IS NULL OR ur.expires_at > now())`, roleIDs, ScopeGlobal).Scan(&n)
	return n, err
}

func (s *Store) ListAdminPushRecipients(ctx context.Context, jobID int64, status int16, afterID int64, limit int) ([]AdminPushPerson, error) {
	if limit <= 0 || limit > 80 {
		limit = 40
	}
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, username, full_name, avatar_url, status, COALESCE(fail_reason, '')
		FROM admin_push_recipients
		WHERE job_id = $1 AND status = $2 AND ($3 = 0 OR user_id > $3)
		ORDER BY user_id
		LIMIT $4`, jobID, status, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AdminPushPerson, 0, limit)
	for rows.Next() {
		var p AdminPushPerson
		if err := rows.Scan(&p.ID, &p.Username, &p.FullName, &p.AvatarURL, &p.Status, &p.FailReason); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ClaimAdminPushRecipients(ctx context.Context, jobID int64, limit int) ([]AdminPushPerson, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, username, full_name, avatar_url, status
		FROM admin_push_recipients
		WHERE job_id = $1 AND status = $2
		ORDER BY user_id
		LIMIT $3`, jobID, PushRcptPending, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPushPeopleStatus(rows)
}

func (s *Store) SetAdminPushRecipientStatus(ctx context.Context, jobID, userID int64, status int16, reason string) error {
	if len(reason) > 200 {
		reason = reason[:200]
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_recipients SET status = $3, fail_reason = $5
		WHERE job_id = $1 AND user_id = $2 AND status = $4`,
		jobID, userID, status, PushRcptPending, reason)
	return err
}

func (s *Store) SetAdminPushJobFailReason(ctx context.Context, id int64, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil
	}
	if len(reason) > 240 {
		reason = reason[:240]
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE admin_push_jobs SET fail_reason = $2
		WHERE id = $1 AND fail_reason = ''`, id, reason)
	return err
}

func scanPushPeople(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]AdminPushPerson, error) {
	out := make([]AdminPushPerson, 0, 16)
	for rows.Next() {
		var p AdminPushPerson
		if err := rows.Scan(&p.ID, &p.Username, &p.FullName, &p.AvatarURL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func scanPushPeopleStatus(rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
}) ([]AdminPushPerson, error) {
	out := make([]AdminPushPerson, 0, 16)
	for rows.Next() {
		var p AdminPushPerson
		if err := rows.Scan(&p.ID, &p.Username, &p.FullName, &p.AvatarURL, &p.Status); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
