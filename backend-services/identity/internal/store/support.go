package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	TicketPending   = "pending"
	TicketOngoing   = "ongoing"
	TicketCompleted = "completed"
)

// SupportTicket is a "Report a problem" submission.
type SupportTicket struct {
	ID             int64     `json:"id,string"`
	UserID         int64     `json:"user_id,string"`
	Subject        string    `json:"subject"`
	Body           string    `json:"body"`
	Status         string    `json:"status"`
	AttachmentKeys []string  `json:"attachment_keys"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Username       string    `json:"username,omitempty"`
	FullName       string    `json:"full_name,omitempty"`
	ReplyCount     int       `json:"reply_count,omitempty"`
}

// SupportReply is one message on a ticket thread.
type SupportReply struct {
	ID        int64     `json:"id,string"`
	TicketID  int64     `json:"ticket_id,string"`
	AuthorID  int64     `json:"author_id,string"`
	Body      string    `json:"body"`
	IsStaff   bool      `json:"is_staff"`
	CreatedAt time.Time `json:"created_at"`
	Username  string    `json:"username,omitempty"`
	FullName  string    `json:"full_name,omitempty"`
}

func normalizeTicketStatus(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case TicketPending, TicketOngoing, TicketCompleted:
		return s, nil
	default:
		return "", errors.New("status must be pending, ongoing, or completed")
	}
}

func (s *Store) CreateSupportTicket(ctx context.Context, id, userID int64, subject, body string, keys []string) (SupportTicket, error) {
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	if subject == "" {
		return SupportTicket{}, errors.New("subject required")
	}
	if body == "" {
		return SupportTicket{}, errors.New("message required")
	}
	if len(keys) > 3 {
		return SupportTicket{}, errors.New("at most 3 attachments")
	}
	clean := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" {
			clean = append(clean, k)
		}
	}
	var t SupportTicket
	err := s.pool.QueryRow(ctx,
		`INSERT INTO support_tickets (id, user_id, subject, body, status, attachment_keys)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, user_id, subject, body, status, attachment_keys, created_at, updated_at`,
		id, userID, subject, body, TicketPending, clean,
	).Scan(&t.ID, &t.UserID, &t.Subject, &t.Body, &t.Status, &t.AttachmentKeys, &t.CreatedAt, &t.UpdatedAt)
	if t.AttachmentKeys == nil {
		t.AttachmentKeys = []string{}
	}
	return t, err
}

func (s *Store) GetSupportTicket(ctx context.Context, id int64) (SupportTicket, error) {
	var t SupportTicket
	err := s.pool.QueryRow(ctx,
		`SELECT t.id, t.user_id, t.subject, t.body, t.status, t.attachment_keys, t.created_at, t.updated_at,
		        COALESCE(u.username, ''), COALESCE(p.full_name, ''),
		        (SELECT COUNT(*)::int FROM support_ticket_replies r WHERE r.ticket_id = t.id)
		 FROM support_tickets t
		 LEFT JOIN users u ON u.id = t.user_id
		 LEFT JOIN profiles p ON p.user_id = t.user_id
		 WHERE t.id = $1`, id,
	).Scan(&t.ID, &t.UserID, &t.Subject, &t.Body, &t.Status, &t.AttachmentKeys, &t.CreatedAt, &t.UpdatedAt,
		&t.Username, &t.FullName, &t.ReplyCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupportTicket{}, ErrNotFound
	}
	if t.AttachmentKeys == nil {
		t.AttachmentKeys = []string{}
	}
	return t, err
}

func (s *Store) ListMySupportTickets(ctx context.Context, userID int64, limit int) ([]SupportTicket, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT t.id, t.user_id, t.subject, t.body, t.status, t.attachment_keys, t.created_at, t.updated_at,
		        '', '',
		        (SELECT COUNT(*)::int FROM support_ticket_replies r WHERE r.ticket_id = t.id)
		 FROM support_tickets t
		 WHERE t.user_id = $1
		 ORDER BY t.updated_at DESC
		 LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTickets(rows)
}

func (s *Store) ListSupportTicketsAdmin(ctx context.Context, status string, limit int) ([]SupportTicket, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	status = strings.ToLower(strings.TrimSpace(status))
	var rows pgx.Rows
	var err error
	if status == "" {
		rows, err = s.pool.Query(ctx,
			`SELECT t.id, t.user_id, t.subject, t.body, t.status, t.attachment_keys, t.created_at, t.updated_at,
			        COALESCE(u.username, ''), COALESCE(p.full_name, ''),
			        (SELECT COUNT(*)::int FROM support_ticket_replies r WHERE r.ticket_id = t.id)
			 FROM support_tickets t
			 LEFT JOIN users u ON u.id = t.user_id
			 LEFT JOIN profiles p ON p.user_id = t.user_id
			 ORDER BY t.updated_at DESC
			 LIMIT $1`, limit)
	} else {
		if _, err := normalizeTicketStatus(status); err != nil {
			return nil, err
		}
		rows, err = s.pool.Query(ctx,
			`SELECT t.id, t.user_id, t.subject, t.body, t.status, t.attachment_keys, t.created_at, t.updated_at,
			        COALESCE(u.username, ''), COALESCE(p.full_name, ''),
			        (SELECT COUNT(*)::int FROM support_ticket_replies r WHERE r.ticket_id = t.id)
			 FROM support_tickets t
			 LEFT JOIN users u ON u.id = t.user_id
			 LEFT JOIN profiles p ON p.user_id = t.user_id
			 WHERE t.status = $1
			 ORDER BY t.updated_at DESC
			 LIMIT $2`, status, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTickets(rows)
}

// CountSupportTickets returns how many tickets match status (empty = all).
func (s *Store) CountSupportTickets(ctx context.Context, status string) (int64, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	var n int64
	var err error
	if status == "" {
		err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM support_tickets`).Scan(&n)
	} else {
		if _, err := normalizeTicketStatus(status); err != nil {
			return 0, err
		}
		err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM support_tickets WHERE status = $1`, status).Scan(&n)
	}
	return n, err
}

func scanTickets(rows pgx.Rows) ([]SupportTicket, error) {
	out := make([]SupportTicket, 0, 32)
	for rows.Next() {
		var t SupportTicket
		if err := rows.Scan(&t.ID, &t.UserID, &t.Subject, &t.Body, &t.Status, &t.AttachmentKeys, &t.CreatedAt, &t.UpdatedAt,
			&t.Username, &t.FullName, &t.ReplyCount); err != nil {
			return nil, err
		}
		if t.AttachmentKeys == nil {
			t.AttachmentKeys = []string{}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) UpdateSupportTicketStatus(ctx context.Context, id int64, status string) (SupportTicket, error) {
	status, err := normalizeTicketStatus(status)
	if err != nil {
		return SupportTicket{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE support_tickets SET status = $2, updated_at = now() WHERE id = $1`, id, status)
	if err != nil {
		return SupportTicket{}, err
	}
	if tag.RowsAffected() == 0 {
		return SupportTicket{}, ErrNotFound
	}
	return s.GetSupportTicket(ctx, id)
}

func (s *Store) AddSupportReply(ctx context.Context, id, ticketID, authorID int64, body string, isStaff bool) (SupportReply, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return SupportReply{}, errors.New("message required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SupportReply{}, err
	}
	defer tx.Rollback(ctx)

	var owner int64
	var status string
	err = tx.QueryRow(ctx, `SELECT user_id, status FROM support_tickets WHERE id = $1 FOR UPDATE`, ticketID).Scan(&owner, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupportReply{}, ErrNotFound
	}
	if err != nil {
		return SupportReply{}, err
	}
	if !isStaff && owner != authorID {
		return SupportReply{}, ErrNotFound
	}

	var r SupportReply
	err = tx.QueryRow(ctx,
		`INSERT INTO support_ticket_replies (id, ticket_id, author_id, body, is_staff)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, ticket_id, author_id, body, is_staff, created_at`,
		id, ticketID, authorID, body, isStaff,
	).Scan(&r.ID, &r.TicketID, &r.AuthorID, &r.Body, &r.IsStaff, &r.CreatedAt)
	if err != nil {
		return SupportReply{}, err
	}

	// Staff reply on a pending ticket moves it to ongoing.
	if isStaff && status == TicketPending {
		if _, err := tx.Exec(ctx, `UPDATE support_tickets SET status = $2, updated_at = now() WHERE id = $1`, ticketID, TicketOngoing); err != nil {
			return SupportReply{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE support_tickets SET updated_at = now() WHERE id = $1`, ticketID); err != nil {
			return SupportReply{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return SupportReply{}, err
	}
	return r, nil
}

func (s *Store) ListSupportReplies(ctx context.Context, ticketID int64) ([]SupportReply, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.id, r.ticket_id, r.author_id, r.body, r.is_staff, r.created_at,
		        COALESCE(u.username, ''), COALESCE(p.full_name, '')
		 FROM support_ticket_replies r
		 LEFT JOIN users u ON u.id = r.author_id
		 LEFT JOIN profiles p ON p.user_id = r.author_id
		 WHERE r.ticket_id = $1
		 ORDER BY r.id`, ticketID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SupportReply, 0, 16)
	for rows.Next() {
		var r SupportReply
		if err := rows.Scan(&r.ID, &r.TicketID, &r.AuthorID, &r.Body, &r.IsStaff, &r.CreatedAt, &r.Username, &r.FullName); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
