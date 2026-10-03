package store

import (
	"context"
	"time"
)

// UserNotice is one row on the inbox notifications tab.
type UserNotice struct {
	ID        int64
	UserID    int64
	Kind      string
	Title     string
	Body      string
	RefID     int64
	CreatedAt time.Time
}

// InsertUserNoticeIdem writes one notice; a row with the same id already
// present is left alone (retry-safe for outbox deliveries).
func (s *Store) InsertUserNoticeIdem(ctx context.Context, n UserNotice) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_notices (id, user_id, kind, title, body, ref_id) VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (id) DO NOTHING`,
		n.ID, n.UserID, n.Kind, n.Title, n.Body, n.RefID)
	return err
}

// InsertUserNotice writes one notice.
func (s *Store) InsertUserNotice(ctx context.Context, n UserNotice) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_notices (id, user_id, kind, title, body, ref_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		n.ID, n.UserID, n.Kind, n.Title, n.Body, n.RefID)
	return err
}

// ListUserNotices pages a person's notices newest first. beforeID 0 = first page.
func (s *Store) ListUserNotices(ctx context.Context, userID, beforeID int64, limit int) ([]UserNotice, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	if beforeID <= 0 {
		beforeID = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, kind, title, body, ref_id, created_at FROM user_notices
		  WHERE user_id = $1 AND id < $2 ORDER BY id DESC LIMIT $3`,
		userID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserNotice, 0, limit)
	for rows.Next() {
		var n UserNotice
		if err := rows.Scan(&n.ID, &n.UserID, &n.Kind, &n.Title, &n.Body, &n.RefID, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UnreadNoticeCount counts notices above the user's read boundary, capped at
// 100 so the badge query never walks an unbounded backlog.
func (s *Store) UnreadNoticeCount(ctx context.Context, userID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT COUNT(*) FROM (
		   SELECT 1 FROM user_notices
		    WHERE user_id = $1
		      AND id > COALESCE((SELECT last_seen_id FROM user_notice_reads WHERE user_id = $1), 0)
		    LIMIT 100
		 ) t`, userID).Scan(&n)
	return n, err
}

// MarkNoticesSeen moves the read boundary forward. lastID 0 means "everything
// so far". The boundary never moves backwards.
func (s *Store) MarkNoticesSeen(ctx context.Context, userID, lastID int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_notice_reads (user_id, last_seen_id, updated_at)
		 VALUES ($1,
		         CASE WHEN $2 > 0 THEN $2
		              ELSE COALESCE((SELECT MAX(id) FROM user_notices WHERE user_id = $1), 0) END,
		         now())
		 ON CONFLICT (user_id) DO UPDATE
		    SET last_seen_id = GREATEST(user_notice_reads.last_seen_id, EXCLUDED.last_seen_id),
		        updated_at = now()`,
		userID, lastID)
	return err
}
