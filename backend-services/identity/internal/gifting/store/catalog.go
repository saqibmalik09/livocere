package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// Category is one node of the catalog tree (public.gift_categories +
// parent_id). The gifting store reads the shared catalog; writes to titles
// and prices stay with the existing admin catalog handlers.
type Category struct {
	ID        int64     `json:"id,string"`
	ParentID  int64     `json:"parent_id,string,omitempty"`
	Title     string    `json:"title"`
	Status    int16     `json:"status"`
	SortOrder int       `json:"sort_order"`
	Lucky     bool      `json:"lucky"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Gift is one catalog item with every category it is linked to.
type Gift struct {
	ID            int64     `json:"id,string"`
	CategoryID    int64     `json:"category_id,string"` // primary (public.gifts.category_id)
	CategoryIDs   []int64   `json:"category_ids"`       // primary + links
	Title         string    `json:"title"`
	CoinPrice     int64     `json:"coin_price"`
	ListingKey    string    `json:"listing_key"`
	AnimationKey  string    `json:"animation_key"`
	AnimationMime string    `json:"animation_mime"`
	SoundKey      string    `json:"sound_key"`
	SoundMime     string    `json:"sound_mime"`
	DurationMs    int       `json:"duration_ms"`
	Status        int16     `json:"status"`
	SortOrder     int       `json:"sort_order"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Catalog is the whole tree in one read: categories (all statuses, the
// engine filters), gifts, links.
type Catalog struct {
	Categories []Category
	Gifts      []Gift
	Version    int64
	Rev        int64 // max updated_at ms across the catalog
}

// LoadCatalog reads the shared catalog + gifting links. Three indexed reads,
// no joins fan-out; the engine caches the result.
func (s *Store) LoadCatalog(ctx context.Context) (Catalog, error) {
	var out Catalog
	rows, err := s.pool.Query(ctx,
		`SELECT id, COALESCE(parent_id, 0), title, status, sort_order, lucky, updated_at
		 FROM public.gift_categories ORDER BY sort_order, id LIMIT 2000`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Title, &c.Status, &c.SortOrder, &c.Lucky, &c.UpdatedAt); err != nil {
			rows.Close()
			return out, err
		}
		if t := c.UpdatedAt.UnixMilli(); t > out.Rev {
			out.Rev = t
		}
		out.Categories = append(out.Categories, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT id, category_id, title, coin_price, listing_key, animation_key, animation_mime,
		        sound_key, sound_mime, duration_ms, status, sort_order, updated_at
		 FROM public.gifts ORDER BY sort_order, id LIMIT 20000`)
	if err != nil {
		return out, err
	}
	byID := make(map[int64]int, 256)
	for rows.Next() {
		var g Gift
		if err := rows.Scan(&g.ID, &g.CategoryID, &g.Title, &g.CoinPrice, &g.ListingKey, &g.AnimationKey, &g.AnimationMime,
			&g.SoundKey, &g.SoundMime, &g.DurationMs, &g.Status, &g.SortOrder, &g.UpdatedAt); err != nil {
			rows.Close()
			return out, err
		}
		if t := g.UpdatedAt.UnixMilli(); t > out.Rev {
			out.Rev = t
		}
		g.CategoryIDs = []int64{g.CategoryID}
		byID[g.ID] = len(out.Gifts)
		out.Gifts = append(out.Gifts, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.pool.Query(ctx,
		`SELECT gift_id, category_id FROM gifting.gift_category_links ORDER BY category_id, sort_order, gift_id LIMIT 100000`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var gid, cid int64
		if err := rows.Scan(&gid, &cid); err != nil {
			rows.Close()
			return out, err
		}
		i, ok := byID[gid]
		if !ok {
			continue
		}
		dup := false
		for _, x := range out.Gifts[i].CategoryIDs {
			if x == cid {
				dup = true
				break
			}
		}
		if !dup {
			out.Gifts[i].CategoryIDs = append(out.Gifts[i].CategoryIDs, cid)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(max(version), 0) FROM gifting.catalog_versions`).Scan(&out.Version); err != nil {
		return out, err
	}
	return out, nil
}

// SnapshotCatalog records a new catalog version (called after any admin
// catalog mutation). The snapshot is compact: ids, parents, titles, links.
func (s *Store) SnapshotCatalog(ctx context.Context, actor int64, c Catalog) (int64, error) {
	type cat struct {
		ID     int64  `json:"id"`
		Parent int64  `json:"parent,omitempty"`
		Title  string `json:"title"`
		Status int16  `json:"status"`
	}
	type gift struct {
		ID    int64   `json:"id"`
		Cats  []int64 `json:"cats"`
		Title string  `json:"title"`
		Coins int64   `json:"coins"`
	}
	snap := struct {
		Categories []cat  `json:"categories"`
		Gifts      []gift `json:"gifts"`
	}{}
	for _, x := range c.Categories {
		snap.Categories = append(snap.Categories, cat{x.ID, x.ParentID, x.Title, x.Status})
	}
	for _, g := range c.Gifts {
		snap.Gifts = append(snap.Gifts, gift{g.ID, g.CategoryIDs, g.Title, g.CoinPrice})
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return 0, err
	}
	var v int64
	err = s.pool.QueryRow(ctx,
		`INSERT INTO gifting.catalog_versions (snapshot, created_by) VALUES ($1, $2) RETURNING version`,
		raw, actor).Scan(&v)
	return v, err
}

// SetCategoryParent moves a category under another (0 = top level). The
// caller has already rejected cycles against the cached tree.
func (s *Store) SetCategoryParent(ctx context.Context, id, parentID int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE public.gift_categories SET parent_id = NULLIF($2, 0), updated_at = now() WHERE id = $1`, id, parentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LinkGift adds a gift to an extra category (idempotent).
func (s *Store) LinkGift(ctx context.Context, giftID, categoryID int64, sortOrder int) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO gifting.gift_category_links (gift_id, category_id, sort_order) VALUES ($1, $2, $3)
		 ON CONFLICT (gift_id, category_id) DO UPDATE SET sort_order = EXCLUDED.sort_order`,
		giftID, categoryID, sortOrder)
	return err
}

// UnlinkGift removes a gift from an extra category. The primary link
// (gifts.category_id) cannot be removed here; it is the catalog's own field.
func (s *Store) UnlinkGift(ctx context.Context, giftID, categoryID int64) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM gifting.gift_category_links l USING public.gifts g
		 WHERE l.gift_id = $1 AND l.category_id = $2 AND g.id = l.gift_id AND g.category_id <> l.category_id`,
		giftID, categoryID)
	return err
}

// Conversion is the coins → value → diamonds rate of one version.
type Conversion struct {
	Version         int       `json:"version"`
	CoinValueNum    int64     `json:"coin_value_num"`
	CoinValueDen    int64     `json:"coin_value_den"`
	ValueDiamondNum int64     `json:"value_diamond_num"`
	ValueDiamondDen int64     `json:"value_diamond_den"`
	Note            string    `json:"note"`
	ActivatedAt     time.Time `json:"activated_at"`
}

// CurrentConversion is the newest version (1:1:1 seeded).
func (s *Store) CurrentConversion(ctx context.Context) (Conversion, error) {
	var c Conversion
	err := s.pool.QueryRow(ctx,
		`SELECT version, coin_value_num, coin_value_den, value_diamond_num, value_diamond_den, note, activated_at
		 FROM gifting.conversion_versions ORDER BY version DESC LIMIT 1`).
		Scan(&c.Version, &c.CoinValueNum, &c.CoinValueDen, &c.ValueDiamondNum, &c.ValueDiamondDen, &c.Note, &c.ActivatedAt)
	if noRows(err) {
		return Conversion{Version: 1, CoinValueNum: 1, CoinValueDen: 1, ValueDiamondNum: 1, ValueDiamondDen: 1}, nil
	}
	return c, err
}

// AddConversion appends a new rate version; old facts keep theirs.
func (s *Store) AddConversion(ctx context.Context, actor int64, c Conversion) (Conversion, error) {
	if c.CoinValueNum <= 0 || c.CoinValueDen <= 0 || c.ValueDiamondNum <= 0 || c.ValueDiamondDen <= 0 {
		return Conversion{}, ErrConflict
	}
	err := s.pool.QueryRow(ctx,
		`INSERT INTO gifting.conversion_versions (version, coin_value_num, coin_value_den, value_diamond_num, value_diamond_den, note, created_by)
		 VALUES ((SELECT COALESCE(max(version), 0) + 1 FROM gifting.conversion_versions), $1, $2, $3, $4, $5, $6)
		 RETURNING version, activated_at`,
		c.CoinValueNum, c.CoinValueDen, c.ValueDiamondNum, c.ValueDiamondDen, strings.TrimSpace(c.Note), actor).
		Scan(&c.Version, &c.ActivatedAt)
	return c, err
}
