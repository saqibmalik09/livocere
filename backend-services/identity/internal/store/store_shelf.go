package store

import (
	"context"
	"sort"
	"time"
)

// ShelfCategory is one top-level store category as the profile shelf shows
// it: what the shop sells there, and what this user already holds in it.
// Sub-categories roll up into their root; inactive categories never appear.
type ShelfCategory struct {
	ID    int64  `json:"id,string"`
	Title string `json:"title"`
	// Icon: the admin's pick, or the dominant item kind when none was chosen.
	Icon      string `json:"icon"`
	Kind      string `json:"kind"`
	SortOrder int    `json:"sort_order"`
	// Items for sale (active, under this root or any descendant).
	Items int `json:"items"`
	// The user's own: owned = unexpired, active = worn now, expired = lapsed.
	Owned   int `json:"owned"`
	Active  int `json:"active"`
	Expired int `json:"expired"`
	// Soonest unexpired expiry and newest acquisition, ms since epoch (0 = none).
	ExpiringMs int64 `json:"expiring_ms"`
	LatestMs   int64 `json:"latest_ms"`
}

// ShelfBonus summarises everything the user got for free (signup pack, role
// pack, admin grant). Available is true when a signup pack is switched on,
// so the shelf can show the tile before a brand-new user owns anything.
type ShelfBonus struct {
	Available bool  `json:"available"`
	Owned     int   `json:"owned"`
	Active    int   `json:"active"`
	Expired   int   `json:"expired"`
	LatestMs  int64 `json:"latest_ms"`
}

// Shelf is GET /v1/store/shelf: the profile's store strip in one read.
type Shelf struct {
	Categories []ShelfCategory `json:"categories"`
	Bonus      ShelfBonus      `json:"bonus"`
}

// StoreShelf computes the profile shelf for one user: active root categories
// in admin order, each with sale and ownership counts. Four bounded reads;
// the client caches the result and refreshes it on purchase / activation.
func (s *Store) StoreShelf(ctx context.Context, userID int64, now time.Time) (Shelf, error) {
	active := int16(GiftStatusActive)
	cats, err := s.ListStoreCategories(ctx, &active)
	if err != nil {
		return Shelf{}, err
	}
	// Child → root, walking only through active categories so a sub-category
	// under an inactive root disappears with it.
	byID := make(map[int64]StoreCategory, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
	}
	rootOf := func(id int64) (int64, bool) {
		cur, ok := byID[id]
		if !ok {
			return 0, false
		}
		for depth := 0; cur.ParentID != nil && depth < 16; depth++ {
			p, ok := byID[*cur.ParentID]
			if !ok {
				return 0, false
			}
			cur = p
		}
		return cur.ID, true
	}
	out := make(map[int64]*ShelfCategory, len(cats))
	order := make([]int64, 0, len(cats))
	for _, c := range cats {
		if c.ParentID != nil {
			continue
		}
		out[c.ID] = &ShelfCategory{ID: c.ID, Title: c.Title, Icon: c.Icon, SortOrder: c.SortOrder}
		order = append(order, c.ID)
	}

	// Sale counts and the dominant kind per root.
	kindCount := make(map[int64]map[string]int, len(order))
	rows, err := s.pool.Query(ctx,
		`SELECT category_id, kind, count(*)::int FROM store_items WHERE status = $1 GROUP BY category_id, kind`, active)
	if err != nil {
		return Shelf{}, err
	}
	for rows.Next() {
		var catID int64
		var kind string
		var n int
		if err := rows.Scan(&catID, &kind, &n); err != nil {
			rows.Close()
			return Shelf{}, err
		}
		root, ok := rootOf(catID)
		if !ok {
			continue
		}
		sc := out[root]
		if sc == nil {
			continue
		}
		sc.Items += n
		m := kindCount[root]
		if m == nil {
			m = map[string]int{}
			kindCount[root] = m
		}
		m[kind] += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Shelf{}, err
	}
	for id, m := range kindCount {
		best, bestN := "", -1
		for k, n := range m {
			if n > bestN || (n == bestN && k < best) {
				best, bestN = k, n
			}
		}
		out[id].Kind = best
		if out[id].Icon == "" {
			out[id].Icon = best
		}
	}

	// The user's own items, folded into their root category and into the
	// free-items summary. Bounded: nobody holds more than a few hundred.
	var bonus ShelfBonus
	rows, err = s.pool.Query(ctx,
		`SELECT i.category_id, f.source, f.active, f.expires_at, f.created_at
		 FROM user_frames f JOIN store_items i ON i.id = f.item_id
		 WHERE f.user_id = $1
		 ORDER BY f.created_at DESC LIMIT 500`, userID)
	if err != nil {
		return Shelf{}, err
	}
	for rows.Next() {
		var catID int64
		var source string
		var isActive bool
		var expiresAt *time.Time
		var createdAt time.Time
		if err := rows.Scan(&catID, &source, &isActive, &expiresAt, &createdAt); err != nil {
			rows.Close()
			return Shelf{}, err
		}
		expired := expiresAt != nil && expiresAt.Before(now)
		createdMs := createdAt.UnixMilli()
		var expMs int64
		if expiresAt != nil && !expired {
			expMs = expiresAt.UnixMilli()
		}
		if root, ok := rootOf(catID); ok {
			if sc := out[root]; sc != nil {
				tally(&sc.Owned, &sc.Active, &sc.Expired, &sc.ExpiringMs, &sc.LatestMs, isActive, expired, expMs, createdMs)
			}
		}
		if source != "purchase" {
			var discard int64
			tally(&bonus.Owned, &bonus.Active, &bonus.Expired, &discard, &bonus.LatestMs, isActive, expired, expMs, createdMs)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Shelf{}, err
	}

	// A switched-on signup pack makes the free tile worth showing even before
	// the grant has landed (or when the pack was added after the user joined).
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM reward_rules r JOIN store_items i ON i.id = r.item_id
		                WHERE r.trigger = 'signup' AND r.enabled AND i.status = $1)`, active,
	).Scan(&bonus.Available); err != nil {
		return Shelf{}, err
	}
	bonus.Available = bonus.Available || bonus.Owned > 0 || bonus.Expired > 0

	list := make([]ShelfCategory, 0, len(order))
	for _, id := range order {
		// Every active top-level category is a box, items in it or not: the
		// admin's Active toggle is the visibility switch, and a just-created
		// "VIP" must not stay invisible until its first item lands.
		list = append(list, *out[id])
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].SortOrder != list[j].SortOrder {
			return list[i].SortOrder < list[j].SortOrder
		}
		return list[i].ID < list[j].ID
	})
	return Shelf{Categories: list, Bonus: bonus}, nil
}

func tally(owned, active, expired *int, expiringMs, latestMs *int64, isActive, isExpired bool, expMs, createdMs int64) {
	if isExpired {
		*expired++
	} else {
		*owned++
		if isActive {
			*active++
		}
		if expMs > 0 && (*expiringMs == 0 || expMs < *expiringMs) {
			*expiringMs = expMs
		}
	}
	if createdMs > *latestMs {
		*latestMs = createdMs
	}
}
