package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// BannerCategory is a nestable banner node (parent → child) with an optional image.
// Placement tags where clients use it (splash, home, promo, …).
type BannerCategory struct {
	ID          int64     `json:"id,string"`
	ParentID    *int64    `json:"parent_id,omitempty,string"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ImageKey    string    `json:"image_key"`
	Placement   string    `json:"placement"`
	Status      int16     `json:"status"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	ChildCount  int       `json:"child_count,omitempty"`
}

// CreateBannerCategory inserts a root or child banner node.
func (s *Store) CreateBannerCategory(ctx context.Context, id int64, parentID *int64, title, description, imageKey, placement string, status int16, sortOrder int) (BannerCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return BannerCategory{}, errors.New("title required")
	}
	if status != GiftStatusActive && status != GiftStatusInactive {
		status = GiftStatusActive
	}
	placement = strings.ToLower(strings.TrimSpace(placement))
	if parentID != nil {
		if _, err := s.GetBannerCategory(ctx, *parentID); err != nil {
			return BannerCategory{}, errors.New("parent category not found")
		}
	}
	var c BannerCategory
	err := s.pool.QueryRow(ctx,
		`INSERT INTO banner_categories (id, parent_id, title, description, image_key, placement, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id, parent_id, title, description, image_key, placement, status, sort_order, created_at, updated_at`,
		id, parentID, title, strings.TrimSpace(description), strings.TrimSpace(imageKey), placement, status, sortOrder,
	).Scan(&c.ID, &c.ParentID, &c.Title, &c.Description, &c.ImageKey, &c.Placement, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

// UpdateBannerCategory patches a banner node.
func (s *Store) UpdateBannerCategory(ctx context.Context, id int64, parentID *int64, clearParent bool, title, description, imageKey, placement string, status int16, sortOrder int, clearImage bool) (BannerCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return BannerCategory{}, errors.New("title required")
	}
	existing, err := s.GetBannerCategory(ctx, id)
	if err != nil {
		return BannerCategory{}, err
	}
	placement = strings.ToLower(strings.TrimSpace(placement))
	if clearParent {
		parentID = nil
	} else if parentID != nil {
		if *parentID == id {
			return BannerCategory{}, errors.New("category cannot be its own parent")
		}
		cur := parentID
		for cur != nil {
			if *cur == id {
				return BannerCategory{}, errors.New("cannot nest under a descendant")
			}
			p, err := s.GetBannerCategory(ctx, *cur)
			if err != nil {
				return BannerCategory{}, errors.New("parent category not found")
			}
			cur = p.ParentID
		}
	} else {
		parentID = existing.ParentID
	}
	img := strings.TrimSpace(imageKey)
	if clearImage {
		img = ""
	} else if img == "" {
		img = existing.ImageKey
	}

	var c BannerCategory
	err = s.pool.QueryRow(ctx,
		`UPDATE banner_categories
		 SET parent_id = $2, title = $3, description = $4, image_key = $5, placement = $6,
		     status = $7, sort_order = $8, updated_at = now()
		 WHERE id = $1
		 RETURNING id, parent_id, title, description, image_key, placement, status, sort_order, created_at, updated_at`,
		id, parentID, title, strings.TrimSpace(description), img, placement, status, sortOrder,
	).Scan(&c.ID, &c.ParentID, &c.Title, &c.Description, &c.ImageKey, &c.Placement, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return BannerCategory{}, ErrNotFound
	}
	return c, err
}

// GetBannerCategory loads one row.
func (s *Store) GetBannerCategory(ctx context.Context, id int64) (BannerCategory, error) {
	var c BannerCategory
	err := s.pool.QueryRow(ctx,
		`SELECT id, parent_id, title, description, image_key, placement, status, sort_order, created_at, updated_at
		 FROM banner_categories WHERE id = $1`, id,
	).Scan(&c.ID, &c.ParentID, &c.Title, &c.Description, &c.ImageKey, &c.Placement, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return BannerCategory{}, ErrNotFound
	}
	return c, err
}

// ListBannerCategories returns a flat list with child counts (UI builds the tree).
func (s *Store) ListBannerCategories(ctx context.Context, status *int16, placement string) ([]BannerCategory, error) {
	placement = strings.ToLower(strings.TrimSpace(placement))
	var rows pgx.Rows
	var err error
	switch {
	case status != nil && placement != "":
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.parent_id, c.title, c.description, c.image_key, c.placement, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM banner_categories ch WHERE ch.parent_id = c.id)
			 FROM banner_categories c
			 WHERE c.status = $1 AND c.placement = $2
			 ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`, *status, placement)
	case status != nil:
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.parent_id, c.title, c.description, c.image_key, c.placement, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM banner_categories ch WHERE ch.parent_id = c.id)
			 FROM banner_categories c
			 WHERE c.status = $1
			 ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`, *status)
	case placement != "":
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.parent_id, c.title, c.description, c.image_key, c.placement, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM banner_categories ch WHERE ch.parent_id = c.id)
			 FROM banner_categories c
			 WHERE c.placement = $1
			 ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`, placement)
	default:
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.parent_id, c.title, c.description, c.image_key, c.placement, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM banner_categories ch WHERE ch.parent_id = c.id)
			 FROM banner_categories c
			 ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]BannerCategory, 0, 32)
	for rows.Next() {
		var c BannerCategory
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Title, &c.Description, &c.ImageKey, &c.Placement, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &c.ChildCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListActiveBannersByPlacement returns active nodes for a client placement (flat).
func (s *Store) ListActiveBannersByPlacement(ctx context.Context, placement string, limit int) ([]BannerCategory, error) {
	placement = strings.ToLower(strings.TrimSpace(placement))
	if placement == "" {
		return nil, errors.New("placement required")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, parent_id, title, description, image_key, placement, status, sort_order, created_at, updated_at
		 FROM banner_categories
		 WHERE status = 1 AND placement = $1 AND image_key <> ''
		 ORDER BY sort_order, id
		 LIMIT $2`, placement, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]BannerCategory, 0, limit)
	for rows.Next() {
		var c BannerCategory
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Title, &c.Description, &c.ImageKey, &c.Placement, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteBannerCategory removes a node (children cascade).
func (s *Store) DeleteBannerCategory(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM banner_categories WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
