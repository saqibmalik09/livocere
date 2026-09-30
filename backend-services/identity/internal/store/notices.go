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
