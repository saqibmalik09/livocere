package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	GiftStatusInactive int16 = 0
	GiftStatusActive   int16 = 1
)

// GiftCategory is a top-level gift group (e.g. Classic, Luxury).
type GiftCategory struct {
	ID          int64     `json:"id,string"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      int16     `json:"status"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	GiftCount   int       `json:"gift_count,omitempty"`
}

// Gift is one catalog item with coin price and media keys.
type Gift struct {
	ID             int64     `json:"id,string"`
	CategoryID     int64     `json:"category_id,string"`
	CategoryTitle  string    `json:"category_title,omitempty"`
	Title          string    `json:"title"`
	Description    string    `json:"description"`
	CoinPrice      int64     `json:"coin_price"`
	ListingKey     string    `json:"listing_key"`
	AnimationKey   string    `json:"animation_key"`
	AnimationMime  string    `json:"animation_mime"`
	Status         int16     `json:"status"`
	SortOrder      int       `json:"sort_order"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// GiftListFilter drives admin catalog listing.
type GiftListFilter struct {
	Q          string
	CategoryID int64 // 0 = any
	Status     *int16
	Sort       string // newest | price_asc | price_desc | title
	AfterAt    *time.Time
	AfterID    int64
	AfterPrice *int64
	AfterTitle string
	Limit      int
}

// CreateGiftCategory inserts a category.
func (s *Store) CreateGiftCategory(ctx context.Context, id int64, title, description string, status int16, sortOrder int) (GiftCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return GiftCategory{}, errors.New("title required")
	}
	if status != GiftStatusActive && status != GiftStatusInactive {
		status = GiftStatusActive
	}
	var c GiftCategory
	err := s.pool.QueryRow(ctx,
		`INSERT INTO gift_categories (id, title, description, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, title, description, status, sort_order, created_at, updated_at`,
		id, title, strings.TrimSpace(description), status, sortOrder,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

// UpdateGiftCategory patches a category.
func (s *Store) UpdateGiftCategory(ctx context.Context, id int64, title, description string, status int16, sortOrder int) (GiftCategory, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return GiftCategory{}, errors.New("title required")
	}
	var c GiftCategory
	err := s.pool.QueryRow(ctx,
		`UPDATE gift_categories
		 SET title = $2, description = $3, status = $4, sort_order = $5, updated_at = now()
		 WHERE id = $1
		 RETURNING id, title, description, status, sort_order, created_at, updated_at`,
		id, title, strings.TrimSpace(description), status, sortOrder,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return GiftCategory{}, ErrNotFound
	}
	return c, err
}

// ListGiftCategories returns categories with gift counts.
func (s *Store) ListGiftCategories(ctx context.Context, status *int16) ([]GiftCategory, error) {
	var rows pgx.Rows
	var err error
	if status != nil {
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.title, c.description, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM gifts g WHERE g.category_id = c.id)
			 FROM gift_categories c
			 WHERE c.status = $1
			 ORDER BY c.sort_order, c.id`, *status)
	} else {
		rows, err = s.pool.Query(ctx,
			`SELECT c.id, c.title, c.description, c.status, c.sort_order, c.created_at, c.updated_at,
			        (SELECT count(*)::int FROM gifts g WHERE g.category_id = c.id)
			 FROM gift_categories c
			 ORDER BY c.sort_order, c.id`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GiftCategory, 0, 16)
	for rows.Next() {
		var c GiftCategory
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &c.GiftCount); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetGiftCategory loads one category.
func (s *Store) GetGiftCategory(ctx context.Context, id int64) (GiftCategory, error) {
	var c GiftCategory
	err := s.pool.QueryRow(ctx,
		`SELECT id, title, description, status, sort_order, created_at, updated_at
		 FROM gift_categories WHERE id = $1`, id,
	).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return GiftCategory{}, ErrNotFound
	}
	return c, err
}

// CreateGift inserts a gift row.
func (s *Store) CreateGift(ctx context.Context, g Gift) (Gift, error) {
	g.Title = strings.TrimSpace(g.Title)
	if g.Title == "" {
		return Gift{}, errors.New("title required")
	}
	if g.Status != GiftStatusActive && g.Status != GiftStatusInactive {
		g.Status = GiftStatusActive
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO gifts (id, category_id, title, description, coin_price, listing_key, animation_key, animation_mime, status, sort_order)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		 RETURNING id, category_id, title, description, coin_price, listing_key, animation_key, animation_mime, status, sort_order, created_at, updated_at`,
		g.ID, g.CategoryID, g.Title, strings.TrimSpace(g.Description), g.CoinPrice,
		g.ListingKey, g.AnimationKey, g.AnimationMime, g.Status, g.SortOrder,
	).Scan(&g.ID, &g.CategoryID, &g.Title, &g.Description, &g.CoinPrice, &g.ListingKey, &g.AnimationKey, &g.AnimationMime, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	return g, err
}

// UpdateGift patches a gift.
func (s *Store) UpdateGift(ctx context.Context, g Gift) (Gift, error) {
	g.Title = strings.TrimSpace(g.Title)
	if g.Title == "" {
		return Gift{}, errors.New("title required")
	}
	err := s.pool.QueryRow(ctx,
		`UPDATE gifts SET
		   category_id = $2, title = $3, description = $4, coin_price = $5,
		   listing_key = CASE WHEN $6 = '' THEN listing_key ELSE $6 END,
		   animation_key = CASE WHEN $7 = '' THEN animation_key ELSE $7 END,
		   animation_mime = CASE WHEN $7 = '' THEN animation_mime ELSE $8 END,
		   status = $9, sort_order = $10, updated_at = now()
		 WHERE id = $1
		 RETURNING id, category_id, title, description, coin_price, listing_key, animation_key, animation_mime, status, sort_order, created_at, updated_at`,
		g.ID, g.CategoryID, g.Title, strings.TrimSpace(g.Description), g.CoinPrice,
		g.ListingKey, g.AnimationKey, g.AnimationMime, g.Status, g.SortOrder,
	).Scan(&g.ID, &g.CategoryID, &g.Title, &g.Description, &g.CoinPrice, &g.ListingKey, &g.AnimationKey, &g.AnimationMime, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Gift{}, ErrNotFound
	}
	return g, err
}

// GetGift loads one gift with category title.
func (s *Store) GetGift(ctx context.Context, id int64) (Gift, error) {
	var g Gift
	err := s.pool.QueryRow(ctx,
		`SELECT g.id, g.category_id, c.title, g.title, g.description, g.coin_price,
		        g.listing_key, g.animation_key, g.animation_mime, g.status, g.sort_order, g.created_at, g.updated_at
		 FROM gifts g JOIN gift_categories c ON c.id = g.category_id
		 WHERE g.id = $1`, id,
	).Scan(&g.ID, &g.CategoryID, &g.CategoryTitle, &g.Title, &g.Description, &g.CoinPrice,
		&g.ListingKey, &g.AnimationKey, &g.AnimationMime, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Gift{}, ErrNotFound
	}
	return g, err
}

// DeleteGift removes a gift row.
func (s *Store) DeleteGift(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM gifts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListGifts returns a filtered, sorted, keyset page of gifts.
func (s *Store) ListGifts(ctx context.Context, f GiftListFilter) ([]Gift, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 40
	}
	sort := f.Sort
	if sort == "" {
		sort = "newest"
	}
	q := strings.ToLower(strings.TrimSpace(f.Q))

	args := make([]any, 0, 10)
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
	if q != "" {
		where = append(where, "lower(g.title) >= "+arg(q)+" AND lower(g.title) < "+arg(q+"~"))
	}

	var order string
	switch sort {
	case "price_asc":
		order = "g.coin_price ASC, g.id ASC"
		if f.AfterPrice != nil && f.AfterID > 0 {
			where = append(where, "(g.coin_price, g.id) > ("+arg(*f.AfterPrice)+", "+arg(f.AfterID)+")")
		}
	case "price_desc":
		order = "g.coin_price DESC, g.id DESC"
		if f.AfterPrice != nil && f.AfterID > 0 {
			where = append(where, "(g.coin_price, g.id) < ("+arg(*f.AfterPrice)+", "+arg(f.AfterID)+")")
		}
	case "title":
		order = "lower(g.title) ASC, g.id ASC"
		if f.AfterTitle != "" && f.AfterID > 0 {
			where = append(where, "(lower(g.title), g.id) > ("+arg(strings.ToLower(f.AfterTitle))+", "+arg(f.AfterID)+")")
		}
	default: // newest
		order = "g.created_at DESC, g.id DESC"
		if f.AfterAt != nil && f.AfterID > 0 {
			where = append(where, "(g.created_at, g.id) < ("+arg(*f.AfterAt)+", "+arg(f.AfterID)+")")
		}
	}

	sql := `SELECT g.id, g.category_id, c.title, g.title, g.description, g.coin_price,
	               g.listing_key, g.animation_key, g.animation_mime, g.status, g.sort_order, g.created_at, g.updated_at
	        FROM gifts g JOIN gift_categories c ON c.id = g.category_id`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += " ORDER BY " + order + " LIMIT " + arg(f.Limit)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Gift, 0, f.Limit)
	for rows.Next() {
		var g Gift
		if err := rows.Scan(&g.ID, &g.CategoryID, &g.CategoryTitle, &g.Title, &g.Description, &g.CoinPrice,
			&g.ListingKey, &g.AnimationKey, &g.AnimationMime, &g.Status, &g.SortOrder, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
