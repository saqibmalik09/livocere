package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// StoreItem is one thing the shop sells: an avatar frame, a VIP pass, an
// entrance effect, a chat bubble. The preview is the shop card image; the
// asset is what the app wears or plays (PNG/WebP, SVGA, Lottie JSON, MP4).
type StoreItem struct {
	ID            int64     `json:"id,string"`
	CategoryID    int64     `json:"category_id,string"`
	Kind          string    `json:"kind"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	CoinPrice     int64     `json:"coin_price"`
	DurationDays  int       `json:"duration_days"`
	PreviewKey    string    `json:"preview_key"`
	PreviewMime   string    `json:"preview_mime"`
	AssetKey      string    `json:"asset_key"`
	AssetMime     string    `json:"asset_mime"`
	// DurationMs is how long the effect holds the screen when it plays
	// (entrances); 0 means the app's default (five seconds).
	DurationMs int `json:"duration_ms"`
	// SoundKey/SoundMime: an optional audio file (mp3/wav/aac/ogg) played to
	// the whole room while the effect shows.
	SoundKey  string `json:"sound_key"`
	SoundMime string `json:"sound_mime"`
	Status    int16  `json:"status"`
	SortOrder     int       `json:"sort_order"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	CategoryTitle string    `json:"category_title,omitempty"`
}

// StoreItemKinds is the accepted set; new kinds are a code change, not a schema one.
var StoreItemKinds = map[string]bool{
	"frame": true, "vip": true, "entrance": true, "bubble": true, "badge": true,
}

func normalizeStoreItem(it *StoreItem) error {
	it.Title = strings.TrimSpace(it.Title)
	if it.Title == "" {
		return errors.New("title required")
	}
	it.Kind = strings.ToLower(strings.TrimSpace(it.Kind))
	if it.Kind == "" {
		it.Kind = "frame"
	}
	if !StoreItemKinds[it.Kind] {
		return errors.New("unknown item kind")
	}
	if it.CoinPrice < 0 {
		return errors.New("price cannot be negative")
	}
	if it.DurationDays < 0 {
		return errors.New("duration cannot be negative")
	}
	if it.DurationMs < 0 {
		it.DurationMs = 0
	}
	if it.DurationMs > 30_000 {
		it.DurationMs = 30_000 // half a minute is a takeover, not an entrance
	}
	if it.Status != GiftStatusActive && it.Status != GiftStatusInactive {
		it.Status = GiftStatusActive
	}
	it.Description = strings.TrimSpace(it.Description)
	it.PreviewKey = strings.TrimSpace(it.PreviewKey)
	it.AssetKey = strings.TrimSpace(it.AssetKey)
	it.SoundKey = strings.TrimSpace(it.SoundKey)
	return nil
}

const storeItemCols = `i.id, i.category_id, i.kind, i.title, i.description, i.coin_price, i.duration_days,
	i.preview_key, i.preview_mime, i.asset_key, i.asset_mime, i.duration_ms, i.sound_key, i.sound_mime,
	i.status, i.sort_order, i.created_at, i.updated_at`

func scanStoreItem(row pgx.Row) (StoreItem, error) {
	var it StoreItem
	err := row.Scan(&it.ID, &it.CategoryID, &it.Kind, &it.Title, &it.Description, &it.CoinPrice, &it.DurationDays,
		&it.PreviewKey, &it.PreviewMime, &it.AssetKey, &it.AssetMime, &it.DurationMs, &it.SoundKey, &it.SoundMime,
		&it.Status, &it.SortOrder, &it.CreatedAt, &it.UpdatedAt)
	return it, err
}

// CreateStoreItem inserts one item under an existing category.
func (s *Store) CreateStoreItem(ctx context.Context, it StoreItem) (StoreItem, error) {
	if err := normalizeStoreItem(&it); err != nil {
		return StoreItem{}, err
	}
	if _, err := s.GetStoreCategory(ctx, it.CategoryID); err != nil {
		return StoreItem{}, errors.New("category not found")
	}
	row := s.pool.QueryRow(ctx,
		`INSERT INTO store_items (id, category_id, kind, title, description, coin_price, duration_days,
		                          preview_key, preview_mime, asset_key, asset_mime,
		                          duration_ms, sound_key, sound_mime, status, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		 RETURNING `+strings.ReplaceAll(storeItemCols, "i.", ""),
		it.ID, it.CategoryID, it.Kind, it.Title, it.Description, it.CoinPrice, it.DurationDays,
		it.PreviewKey, it.PreviewMime, it.AssetKey, it.AssetMime,
		it.DurationMs, it.SoundKey, it.SoundMime, it.Status, it.SortOrder)
	return scanStoreItem(row)
}

// UpdateStoreItem overwrites the mutable fields of one item.
func (s *Store) UpdateStoreItem(ctx context.Context, it StoreItem) (StoreItem, error) {
	if err := normalizeStoreItem(&it); err != nil {
		return StoreItem{}, err
	}
	if _, err := s.GetStoreCategory(ctx, it.CategoryID); err != nil {
		return StoreItem{}, errors.New("category not found")
	}
	row := s.pool.QueryRow(ctx,
		`UPDATE store_items SET category_id = $2, kind = $3, title = $4, description = $5, coin_price = $6,
		        duration_days = $7, preview_key = $8, preview_mime = $9, asset_key = $10, asset_mime = $11,
		        duration_ms = $12, sound_key = $13, sound_mime = $14,
		        status = $15, sort_order = $16, updated_at = now()
		 WHERE id = $1
		 RETURNING `+strings.ReplaceAll(storeItemCols, "i.", ""),
		it.ID, it.CategoryID, it.Kind, it.Title, it.Description, it.CoinPrice, it.DurationDays,
		it.PreviewKey, it.PreviewMime, it.AssetKey, it.AssetMime,
		it.DurationMs, it.SoundKey, it.SoundMime, it.Status, it.SortOrder)
	out, err := scanStoreItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoreItem{}, ErrNotFound
	}
	return out, err
}

// GetStoreItem loads one row.
func (s *Store) GetStoreItem(ctx context.Context, id int64) (StoreItem, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+storeItemCols+` FROM store_items i WHERE i.id = $1`, id)
	it, err := scanStoreItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoreItem{}, ErrNotFound
	}
	return it, err
}

// DeleteStoreItem removes one item and returns it so the caller can drop its blobs.
func (s *Store) DeleteStoreItem(ctx context.Context, id int64) (StoreItem, error) {
	row := s.pool.QueryRow(ctx,
		`DELETE FROM store_items WHERE id = $1
		 RETURNING `+strings.ReplaceAll(storeItemCols, "i.", ""), id)
	it, err := scanStoreItem(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoreItem{}, ErrNotFound
	}
	return it, err
}

// StoreItemFilter narrows ListStoreItems; zero values mean "everything".
type StoreItemFilter struct {
	CategoryID int64
	Kind       string
	Status     *int16
}

// ListStoreItems returns a category's (or the whole shop's) items in shop
// order. Admin lists per category, so the result is naturally small; a hard
// cap keeps a runaway catalog from becoming an unbounded read.
func (s *Store) ListStoreItems(ctx context.Context, f StoreItemFilter) ([]StoreItem, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if f.CategoryID > 0 {
		args = append(args, f.CategoryID)
		where = append(where, "i.category_id = $"+strconv.Itoa(len(args)))
	}
	if k := strings.ToLower(strings.TrimSpace(f.Kind)); k != "" {
		args = append(args, k)
		where = append(where, "i.kind = $"+strconv.Itoa(len(args)))
	}
	if f.Status != nil {
		args = append(args, *f.Status)
		where = append(where, "i.status = $"+strconv.Itoa(len(args)))
	}
	q := `SELECT ` + storeItemCols + `, c.title
	      FROM store_items i JOIN store_categories c ON c.id = i.category_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY i.sort_order, i.id LIMIT 500"
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StoreItem, 0, 32)
	for rows.Next() {
		var it StoreItem
		if err := rows.Scan(&it.ID, &it.CategoryID, &it.Kind, &it.Title, &it.Description, &it.CoinPrice, &it.DurationDays,
			&it.PreviewKey, &it.PreviewMime, &it.AssetKey, &it.AssetMime,
			&it.DurationMs, &it.SoundKey, &it.SoundMime, &it.Status, &it.SortOrder,
			&it.CreatedAt, &it.UpdatedAt, &it.CategoryTitle); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
