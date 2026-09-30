package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// LegalArticle is a Terms & Policies topic (CMS). Same shape as HelpArticle.
type LegalArticle struct {
	ID           int64     `json:"id,string"`
	Title        string    `json:"title"`
	Body         string    `json:"body"`
	Status       int16     `json:"status"`
	SortOrder    int       `json:"sort_order"`
	LikeCount    int       `json:"like_count"`
	DislikeCount int       `json:"dislike_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	MyVote       int16     `json:"my_vote,omitempty"`
}

func (s *Store) CreateLegalArticle(ctx context.Context, id int64, title, body string, status int16, sortOrder int) (LegalArticle, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return LegalArticle{}, errors.New("title required")
	}
	if status != HelpStatusInactive && status != HelpStatusPublished {
		status = HelpStatusPublished
	}
	var a LegalArticle
	err := s.pool.QueryRow(ctx,
		`INSERT INTO legal_articles (id, title, body, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, title, body, status, sort_order, like_count, dislike_count, created_at, updated_at`,
		id, title, strings.TrimSpace(body), status, sortOrder,
	).Scan(&a.ID, &a.Title, &a.Body, &a.Status, &a.SortOrder, &a.LikeCount, &a.DislikeCount, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

func (s *Store) UpdateLegalArticle(ctx context.Context, id int64, title, body string, status int16, sortOrder int) (LegalArticle, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return LegalArticle{}, errors.New("title required")
	}
	var a LegalArticle
	err := s.pool.QueryRow(ctx,
		`UPDATE legal_articles
		 SET title = $2, body = $3, status = $4, sort_order = $5, updated_at = now()
		 WHERE id = $1
		 RETURNING id, title, body, status, sort_order, like_count, dislike_count, created_at, updated_at`,
		id, title, strings.TrimSpace(body), status, sortOrder,
	).Scan(&a.ID, &a.Title, &a.Body, &a.Status, &a.SortOrder, &a.LikeCount, &a.DislikeCount, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LegalArticle{}, ErrNotFound
	}
	return a, err
}

func (s *Store) DeleteLegalArticle(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM legal_articles WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetLegalArticle(ctx context.Context, id int64, viewerID int64) (LegalArticle, error) {
	var a LegalArticle
	err := s.pool.QueryRow(ctx,
		`SELECT id, title, body, status, sort_order, like_count, dislike_count, created_at, updated_at
		 FROM legal_articles WHERE id = $1`, id,
	).Scan(&a.ID, &a.Title, &a.Body, &a.Status, &a.SortOrder, &a.LikeCount, &a.DislikeCount, &a.CreatedAt, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LegalArticle{}, ErrNotFound
	}
	if err != nil {
		return LegalArticle{}, err
	}
	if viewerID > 0 {
		_ = s.pool.QueryRow(ctx,
			`SELECT vote FROM legal_article_votes WHERE article_id = $1 AND user_id = $2`,
			id, viewerID,
		).Scan(&a.MyVote)
	}
	return a, nil
}

func (s *Store) ListLegalArticles(ctx context.Context, publishedOnly bool, viewerID int64) ([]LegalArticle, error) {
	q := `SELECT id, title, body, status, sort_order, like_count, dislike_count, created_at, updated_at
	      FROM legal_articles`
	if publishedOnly {
		q += ` WHERE status = 1`
	}
	q += ` ORDER BY sort_order, id`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LegalArticle, 0, 32)
	ids := make([]int64, 0, 32)
	for rows.Next() {
		var a LegalArticle
		if err := rows.Scan(&a.ID, &a.Title, &a.Body, &a.Status, &a.SortOrder, &a.LikeCount, &a.DislikeCount, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
		ids = append(ids, a.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if viewerID > 0 && len(ids) > 0 {
		votes, err := s.legalVotesFor(ctx, viewerID, ids)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].MyVote = votes[out[i].ID]
		}
	}
	return out, nil
}

func (s *Store) legalVotesFor(ctx context.Context, userID int64, ids []int64) (map[int64]int16, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT article_id, vote FROM legal_article_votes WHERE user_id = $1 AND article_id = ANY($2)`,
		userID, ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[int64]int16, len(ids))
	for rows.Next() {
		var id int64
		var v int16
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

// VoteLegalArticle sets like (1), dislike (-1), or clears (0).
func (s *Store) VoteLegalArticle(ctx context.Context, articleID, userID int64, vote int16) (LegalArticle, error) {
	if vote != -1 && vote != 0 && vote != 1 {
		return LegalArticle{}, errors.New("vote must be -1, 0, or 1")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return LegalArticle{}, err
	}
	defer tx.Rollback(ctx)

	var status int16
	err = tx.QueryRow(ctx, `SELECT status FROM legal_articles WHERE id = $1 FOR UPDATE`, articleID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return LegalArticle{}, ErrNotFound
	}
	if err != nil {
		return LegalArticle{}, err
	}
	if status != HelpStatusPublished {
		return LegalArticle{}, ErrNotFound
	}

	var prev int16
	err = tx.QueryRow(ctx,
		`SELECT vote FROM legal_article_votes WHERE article_id = $1 AND user_id = $2 FOR UPDATE`,
		articleID, userID,
	).Scan(&prev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return LegalArticle{}, err
	}
	had := err == nil

	if had && prev == vote {
		return s.GetLegalArticle(ctx, articleID, userID)
	}

	if had {
		if prev == 1 {
			if _, err := tx.Exec(ctx, `UPDATE legal_articles SET like_count = GREATEST(like_count - 1, 0), updated_at = now() WHERE id = $1`, articleID); err != nil {
				return LegalArticle{}, err
			}
		} else if prev == -1 {
			if _, err := tx.Exec(ctx, `UPDATE legal_articles SET dislike_count = GREATEST(dislike_count - 1, 0), updated_at = now() WHERE id = $1`, articleID); err != nil {
				return LegalArticle{}, err
			}
		}
	}

	if vote == 0 {
		if had {
			if _, err := tx.Exec(ctx, `DELETE FROM legal_article_votes WHERE article_id = $1 AND user_id = $2`, articleID, userID); err != nil {
				return LegalArticle{}, err
			}
		}
	} else {
		if had {
			if _, err := tx.Exec(ctx, `UPDATE legal_article_votes SET vote = $3, updated_at = now() WHERE article_id = $1 AND user_id = $2`, articleID, userID, vote); err != nil {
				return LegalArticle{}, err
			}
		} else {
			if _, err := tx.Exec(ctx, `INSERT INTO legal_article_votes (article_id, user_id, vote) VALUES ($1, $2, $3)`, articleID, userID, vote); err != nil {
				return LegalArticle{}, err
			}
		}
		if vote == 1 {
			if _, err := tx.Exec(ctx, `UPDATE legal_articles SET like_count = like_count + 1, updated_at = now() WHERE id = $1`, articleID); err != nil {
				return LegalArticle{}, err
			}
		} else {
			if _, err := tx.Exec(ctx, `UPDATE legal_articles SET dislike_count = dislike_count + 1, updated_at = now() WHERE id = $1`, articleID); err != nil {
				return LegalArticle{}, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return LegalArticle{}, err
	}
	return s.GetLegalArticle(ctx, articleID, userID)
}
