package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// StickerCategory groups sticker options (e.g. Emotions, Reactions).
type StickerCategory struct {
	ID           int64     `json:"id,string"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Status       int16     `json:"status"`
	SortOrder    int       `json:"sort_order"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	StickerCount int       `json:"sticker_count,omitempty"`
}

// Sticker is one option under a category (image asset).
type Sticker struct {
	ID            int64     `json:"id,string"`
	CategoryID    int64     `json:"category_id,string"`
	CategoryTitle string    `json:"category_title,omitempty"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	ImageKey      string    `json:"image_key"`
	Status        int16     `json:"status"`
	SortOrder     int       `json:"sort_order"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// StickerListFilter drives admin listing.
type StickerListFilter struct {
	Q          string
	CategoryID int64
	Status     *int16
	AfterAt    *time.Time
	AfterID    int64
	Limit      int
}

// CreateStickerCategory inserts a category.
func (s *Store) CreateStickerCategory(ctx context.Context, id int64, title, description string, status int16, sortOrder int) (StickerCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StickerCategory{}, errors.New("title required")
	}
	if status != GiftStatusActive && status != GiftStatusInactive {
		status = GiftStatusActive
	}
	var c StickerCategory
	err := s.pool.QueryRow(ctx,
		`INSERT INTO sticker_categories (id, title, description, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, title, description, status, sort_order, created_at, updated_at`,
		id, title, strings.TrimSpace(description), status, sortOrder,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

// UpdateStickerCategory patches a category.
func (s *Store) UpdateStickerCategory(ctx context.Context, id int64, title, description string, status int16, sortOrder int) (StickerCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return StickerCategory{}, errors.New("title required")
	}
	var c StickerCategory
	err := s.pool.QueryRow(ctx,
		`UPDATE sticker_categories
		 SET title = $2, description = $3, status = $4, sort_order = $5, updated_at = now()
		 WHERE id = $1
		 RETURNING id, title, description, status, sort_order, created_at, updated_at`,
		id, title, strings.TrimSpace(description), status, sortOrder,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StickerCategory{}, ErrNotFound
	}
	return c, err
}

// ListStickerCategories returns categories with option counts.
func (s *Store) ListStickerCategories(ctx context.Context, status *int16) ([]StickerCategory, error) {
	var rows pgx.Rows
	var err error
	if status != nil {
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.title, c.description, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM stickers g WHERE g.category_id = c.id)
			 FROM sticker_categories c
			 WHERE c.status = $1
			 ORDER BY c.sort_order, c.id`, *status)
	} else {
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.title, c.description, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM stickers g WHERE g.category_id = c.id)
			 FROM sticker_categories c
			 ORDER BY c.sort_order, c.id`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StickerCategory, 0, 16)
	for rows.Next() {
		var c StickerCategory
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &c.StickerCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetStickerCategory loads one category.
func (s *Store) GetStickerCategory(ctx context.Context, id int64) (StickerCategory, error) {
	var c StickerCategory
	err := s.pool.QueryRow(ctx,
		`SELECT id, title, description, status, sort_order, created_at, updated_at
		 FROM sticker_categories WHERE id = $1`, id,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return StickerCategory{}, ErrNotFound
	}
	return c, err
}

// CreateSticker inserts an option.
func (s *Store) CreateSticker(ctx context.Context, g Sticker) (Sticker, error) {
	g.Title = strings.TrimSpace(g.Title)
	if g.Title == "" {
		return Sticker{}, errors.New("title required")
	}
	if g.Status != GiftStatusActive && g.Status != GiftStatusInactive {
		g.Status = GiftStatusActive
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO stickers (id, category_id, title, description, image_key, status, sort_order)
		 VALUES ($1,$2,$3,$4,$5,$6,$7)
		 RETURNING id, category_id, title, description, image_key, status, sort_order, created_at, updated_at`,
		g.ID, g.CategoryID, g.Title, strings.TrimSpace(g.Description), g.ImageKey, g.Status, g.SortOrder,
	).Scan(&g.ID, &g.CategoryID, &g.Title, &g.Description, &g.ImageKey, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}

// UpdateSticker patches an option.
func (s *Store) UpdateSticker(ctx context.Context, g Sticker) (Sticker, error) {
	g.Title = strings.TrimSpace(g.Title)
	if g.Title == "" {
		return Sticker{}, errors.New("title required")
	}
	err := s.pool.QueryRow(ctx,
		`UPDATE stickers SET
		   category_id = $2, title = $3, description = $4,
		   image_key = CASE WHEN $5 = '' THEN image_key ELSE $5 END,
		   status = $6, sort_order = $7, updated_at = now()
		 WHERE id = $1
		 RETURNING id, category_id, title, description, image_key, status, sort_order, created_at, updated_at`,
		g.ID, g.CategoryID, g.Title, strings.TrimSpace(g.Description), g.ImageKey, g.Status, g.SortOrder,
	).Scan(&g.ID, &g.CategoryID, &g.Title, &g.Description, &g.ImageKey, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sticker{}, ErrNotFound
	}
	return g, err
}

// GetSticker loads one option with category title.
func (s *Store) GetSticker(ctx context.Context, id int64) (Sticker, error) {
	var g Sticker
	err := s.pool.QueryRow(ctx,
		`SELECT g.id, g.category_id, c.title, g.title, g.description, g.image_key,
		        g.status, g.sort_order, g.created_at, g.updated_at
		 FROM stickers g JOIN sticker_categories c ON c.id = g.category_id
		 WHERE g.id = $1`, id,
	).Scan(&g.ID, &g.CategoryID, &g.CategoryTitle, &g.Title, &g.Description, &g.ImageKey,
		&g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sticker{}, ErrNotFound
	}
	return g, err
}

// ListStickers returns a keyset page (newest first).
func (s *Store) ListStickers(ctx context.Context, f StickerListFilter) ([]Sticker, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 40
	}
	args := make([]any, 0, 8)
	where := make([]string, 0, 6)
	arg := func(v any) string {
		args = append(args, v)
		return "$" + itoa(len(args))
	}
	if f.CategoryID > 0 {
		where = append(where, "g.category_id = "+arg(f.CategoryID))
	}
	if f.Status != nil {
		where = append(where, "g.status = "+arg(*f.Status))
	}
	if q := strings.ToLower(strings.TrimSpace(f.Q)); q != "" {
		where = append(where, "lower(g.title) >= "+arg(q)+" AND lower(g.title) < "+arg(q+"~"))
	}
	if f.AfterAt != nil && f.AfterID > 0 {
		where = append(where, "(g.created_at, g.id) < ("+arg(*f.AfterAt)+", "+arg(f.AfterID)+")")
	}
	sql := `SELECT g.id, g.category_id, c.title, g.title, g.description, g.image_key,
	               g.status, g.sort_order, g.created_at, g.updated_at
	        FROM stickers g JOIN sticker_categories c ON c.id = g.category_id`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += " ORDER BY g.created_at DESC, g.id DESC LIMIT " + arg(f.Limit)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Sticker, 0, f.Limit)
	for rows.Next() {
		var g Sticker
		if err := rows.Scan(&g.ID, &g.CategoryID, &g.CategoryTitle, &g.Title, &g.Description, &g.ImageKey,
			&g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ActiveStickerCatalog is what the app's sticker tray shows: active
// categories in dashboard order, each with its active stickers in order.
// One bounded read; the broadcast service caches it.
func (s *Store) ActiveStickerCatalog(ctx context.Context) ([]StickerCategory, []Sticker, error) {
	active := GiftStatusActive
	cats, err := s.ListStickerCategories(ctx, &active)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.pool.Query(ctx,
		`SELECT g.id, g.category_id, c.title, g.title, g.description, g.image_key,
		        g.status, g.sort_order, g.created_at, g.updated_at
		 FROM stickers g JOIN sticker_categories c ON c.id = g.category_id
		 WHERE g.status = $1 AND c.status = $1 AND g.image_key <> ''
		 ORDER BY c.sort_order, c.id, g.sort_order, g.id
		 LIMIT 2000`, active)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := make([]Sticker, 0, 256)
	for rows.Next() {
		var g Sticker
		if err := rows.Scan(&g.ID, &g.CategoryID, &g.CategoryTitle, &g.Title, &g.Description, &g.ImageKey,
			&g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, nil, err
		}
		out = append(out, g)
	}
	return cats, out, rows.Err()
}

// DeleteSticker removes an option.
func (s *Store) DeleteSticker(ctx context.Context, id int64) (Sticker, error) {
	existing, err := s.GetSticker(ctx, id)
	if err != nil {
		return Sticker{}, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM stickers WHERE id = $1`, id)
	if err != nil {
		return Sticker{}, err
	}
	if tag.RowsAffected() == 0 {
		return Sticker{}, ErrNotFound
	}
	return existing, nil
}
