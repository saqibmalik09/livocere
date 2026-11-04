package broadcast

import (
	"context"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"xani.dev/identity/internal/store"
)

// stickerCatalogTTL bounds how stale the app's sticker tray can be after an
// admin edit; the admin write also drops the cache, so this is the floor for
// a second process.
const stickerCatalogTTL = 30 * time.Second

// StickerView is one sticker as the tray and a chat line render it.
type StickerView struct {
	ID         string `json:"id"`
	CategoryID string `json:"category_id"`
	Title      string `json:"title"`
	ImageURL   string `json:"image_url"`
	ImageMime  string `json:"image_mime,omitempty"`
}

// StickerCategoryView is one tab of the tray.
type StickerCategoryView struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Stickers []StickerView `json:"stickers"`
}

// StickerCatalogView is the whole tray in one read.
type StickerCatalogView struct {
	Categories []StickerCategoryView `json:"categories"`
	// Rev changes when the catalog does; clients cache by it.
	Rev int64 `json:"rev"`
}

type stickerCatalog struct {
	view    StickerCatalogView
	byID    map[int64]StickerView
	fetched time.Time
}

type stickerState struct {
	mu     sync.RWMutex
	cat    *stickerCatalog
	flight singleflight.Group
}

// StickerCatalog is the tray: active categories with their active stickers,
// absolute image URLs. A cache read; a DB hiccup serves the last good copy.
func (s *Service) StickerCatalog(ctx context.Context) (StickerCatalogView, error) {
	c, err := s.stickerCat(ctx)
	if err != nil {
		return StickerCatalogView{}, mapErr(err)
	}
	return c.view, nil
}

// InvalidateStickerCatalog drops the cache after an admin write.
func (s *Service) InvalidateStickerCatalog() {
	s.stickers.mu.Lock()
	s.stickers.cat = nil
	s.stickers.mu.Unlock()
}

func (s *Service) stickerCat(ctx context.Context) (*stickerCatalog, error) {
	s.stickers.mu.RLock()
	c := s.stickers.cat
	s.stickers.mu.RUnlock()
	if c != nil && time.Since(c.fetched) < stickerCatalogTTL {
		return c, nil
	}
	v, err, _ := s.stickers.flight.Do("catalog", func() (any, error) {
		cats, items, err := s.st.ActiveStickerCatalog(ctx)
		if err != nil {
			// Serve the stale copy over an error wall: the tray must open.
			if c != nil {
				return c, nil
			}
			return nil, err
		}
		fresh := s.buildStickerCatalog(cats, items)
		s.stickers.mu.Lock()
		s.stickers.cat = fresh
		s.stickers.mu.Unlock()
		return fresh, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*stickerCatalog), nil
}

func (s *Service) buildStickerCatalog(cats []store.StickerCategory, items []store.Sticker) *stickerCatalog {
	byCat := make(map[int64][]StickerView, len(cats))
	byID := make(map[int64]StickerView, len(items))
	var rev int64
	for _, c := range cats {
		if t := c.UpdatedAt.UnixMilli(); t > rev {
			rev = t
		}
	}
	for _, g := range items {
		v := s.stickerView(g)
		byCat[g.CategoryID] = append(byCat[g.CategoryID], v)
		byID[g.ID] = v
		if t := g.UpdatedAt.UnixMilli(); t > rev {
			rev = t
		}
	}
	out := make([]StickerCategoryView, 0, len(cats))
	for _, c := range cats {
		list := byCat[c.ID]
		if len(list) == 0 {
			continue // an empty tab is noise on a phone
		}
		out = append(out, StickerCategoryView{ID: id64(c.ID), Title: c.Title, Stickers: list})
	}
	return &stickerCatalog{view: StickerCatalogView{Categories: out, Rev: rev}, byID: byID, fetched: time.Now()}
}

func (s *Service) stickerView(g store.Sticker) StickerView {
	return StickerView{
		ID: id64(g.ID), CategoryID: id64(g.CategoryID), Title: g.Title,
		ImageURL: s.mediaURL(g.ImageKey), ImageMime: stickerMime(g.ImageKey),
	}
}

// stickerMime derives the player hint from the stored key's extension: the
// upload path keeps the original extension, and the app picks a decoder from
// the mime (animated WebP / GIF / Lottie / SVGA / still).
func stickerMime(key string) string {
	switch strings.ToLower(path.Ext(strings.TrimSpace(key))) {
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json"
	case ".svga":
		return "application/svga"
	}
	return ""
}

// stickerByID answers from the cache, falling back to one read for a sticker
// that was just activated (the cache is at most stickerCatalogTTL behind).
func (s *Service) stickerByID(ctx context.Context, id int64) (StickerView, bool) {
	c, err := s.stickerCat(ctx)
	if err == nil {
		if v, ok := c.byID[id]; ok {
			return v, true
		}
	}
	g, err := s.st.GetSticker(ctx, id)
	if err != nil || g.Status != store.GiftStatusActive || strings.TrimSpace(g.ImageKey) == "" {
		return StickerView{}, false
	}
	return s.stickerView(g), true
}
