package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// StoreCategory is a nestable shop category (parent_id nil = top level).
type StoreCategory struct {
	ID          int64  `json:"id,string"`
	ParentID    *int64 `json:"parent_id,omitempty,string"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Icon names the glyph the profile shelf draws for this category
	// (StoreCategoryIcons). Empty = the client derives one from the item kinds.
	Icon       string    `json:"icon"`
	Status     int16     `json:"status"`
	SortOrder  int       `json:"sort_order"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	ChildCount int       `json:"child_count,omitempty"`
	Depth      int       `json:"depth,omitempty"`
}

// StoreCategoryIcons is the vocabulary the apps know how to draw. The admin
// form offers exactly these; anything else is stored as "" (auto).
var StoreCategoryIcons = []string{"frame", "badge", "entrance", "vip", "bubble", "crown", "star", "gift", "diamond", "bag"}

func normalizeCategoryIcon(icon string) string {
	icon = strings.ToLower(strings.TrimSpace(icon))
	for _, k := range StoreCategoryIcons {
		if k == icon {
			return icon
		}
	}
	return ""
}

const storeCategoryCols = `id, parent_id, title, description, icon, status, sort_order, created_at, updated_at`

func (c *StoreCategory) scanFields() []any {
	return []any{&c.ID, &c.ParentID, &c.Title, &c.Description, &c.Icon, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt}
}

// CreateStoreCategory inserts a root or child category.
func (s *Store) CreateStoreCategory(ctx context.Context, id int64, parentID *int64, title, description, icon string, status int16, sortOrder int) (StoreCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StoreCategory{}, errors.New("title required")
	}
	if status != GiftStatusActive && status != GiftStatusInactive {
		status = GiftStatusActive
	}
	if parentID != nil {
		if _, err := s.GetStoreCategory(ctx, *parentID); err != nil {
			return StoreCategory{}, errors.New("parent category not found")
		}
	}
	var c StoreCategory
	err := s.pool.QueryRow(ctx,
		`INSERT INTO store_categories (id, parent_id, title, description, icon, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING `+storeCategoryCols,
		id, parentID, title, strings.TrimSpace(description), normalizeCategoryIcon(icon), status, sortOrder,
	).Scan(c.scanFields()...)
	return c, err
}

// UpdateStoreCategory patches a category (does not move parent here).
func (s *Store) UpdateStoreCategory(ctx context.Context, id int64, parentID *int64, clearParent bool, title, description, icon string, status int16, sortOrder int) (StoreCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StoreCategory{}, errors.New("title required")
	}
	existing, err := s.GetStoreCategory(ctx, id)
	if err != nil {
		return StoreCategory{}, err
	}
	if clearParent {
		parentID = nil
	} else if parentID != nil {
		if *parentID == id {
			return StoreCategory{}, errors.New("category cannot be its own parent")
		}
		// Prevent cycles: walk up from proposed parent.
		cur := parentID
		for cur != nil {
			if *cur == id {
				return StoreCategory{}, errors.New("cannot nest under a descendant")
			}
			p, err := s.GetStoreCategory(ctx, *cur)
			if err != nil {
				return StoreCategory{}, errors.New("parent category not found")
			}
			cur = p.ParentID
		}
	} else {
		// keep existing parent — load and pass through
		parentID = existing.ParentID
	}

	var c StoreCategory
	err = s.pool.QueryRow(ctx,
		`UPDATE store_categories
		 SET parent_id = $2, title = $3, description = $4, icon = $5, status = $6, sort_order = $7, updated_at = now()
		 WHERE id = $1
		 RETURNING `+storeCategoryCols,
		id, parentID, title, strings.TrimSpace(description), normalizeCategoryIcon(icon), status, sortOrder,
	).Scan(c.scanFields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoreCategory{}, ErrNotFound
	}
	return c, err
}

// GetStoreCategory loads one row.
func (s *Store) GetStoreCategory(ctx context.Context, id int64) (StoreCategory, error) {
	var c StoreCategory
	err := s.pool.QueryRow(ctx,
		`SELECT `+storeCategoryCols+` FROM store_categories WHERE id = $1`, id,
	).Scan(c.scanFields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoreCategory{}, ErrNotFound
	}
	return c, err
}

// ListStoreCategories returns a flat list with child counts (UI builds the tree).
func (s *Store) ListStoreCategories(ctx context.Context, status *int16) ([]StoreCategory, error) {
	const sel = `SELECT c.id, c.parent_id, c.title, c.description, c.icon, c.status, c.sort_order, c.created_at, c.updated_at,
	                    (SELECT count(*)::int FROM store_categories ch WHERE ch.parent_id = c.id)
	             FROM store_categories c`
	var rows pgx.Rows
	var err error
	if status != nil {
		rows, err = s.pool.Query(ctx, sel+` WHERE c.status = $1 ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`, *status)
	} else {
		rows, err = s.pool.Query(ctx, sel+` ORDER BY c.parent_id NULLS FIRST, c.sort_order, c.id`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StoreCategory, 0, 32)
	for rows.Next() {
		var c StoreCategory
		if err := rows.Scan(append(c.scanFields(), &c.ChildCount)...); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteStoreCategory removes a category (children cascade).
func (s *Store) DeleteStoreCategory(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM store_categories WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
