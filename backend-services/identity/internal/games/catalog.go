// Package games is the Wave Games tenant bridge: catalog proxy for the app,
// and the /wave/game/* endpoints Wave calls with the player's access token.
package games

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	defaultCatalogURL = "https://my.wavegames.online/admin/game/list"
	defaultAppKey     = "ES5ajVSs48"
	catalogTTL        = 15 * time.Second
	catalogTimeout    = 6 * time.Second
)

// GameCard is one playable title as the Games tab lists it (full mode).
type GameCard struct {
	ID           int64  `json:"id"`
	GameID       int64  `json:"game_id"`
	Name         string `json:"name"`
	RouteSlug    string `json:"route_slug"`
	ListingImage string `json:"listing_image"`
	// PlayURL is the full-mode URL with token={token} still literal for the app
	// to replace with the signed-in access token.
	PlayURL string `json:"play_url"`
	// SheetHeightPercent is the suggested sheet height Wave reports for full mode.
	SheetHeightPercent int `json:"sheet_height_percent"`
}

// Catalog is what /v1/games/catalog returns.
type Catalog struct {
	AppKey   string     `json:"app_key"`
	Frontend string     `json:"frontend_base_url"`
	Games    []GameCard `json:"games"`
	Fetched  time.Time  `json:"fetched_at"`
}

// CatalogSource pulls the partner list from Wave's admin API.
type CatalogSource struct {
	URL    string
	AppKey string
	Client *http.Client

	flight singleflight.Group
	mu     sync.Mutex
	cached Catalog
	until  time.Time
}

// NewCatalogSource reads GAMES_CATALOG_URL / GAMES_APP_KEY, falling back to the
// Omni production catalog the product is wired against.
func NewCatalogSource() *CatalogSource {
	u := strings.TrimSpace(os.Getenv("GAMES_CATALOG_URL"))
	if u == "" {
		u = defaultCatalogURL
	}
	key := strings.TrimSpace(os.Getenv("GAMES_APP_KEY"))
	if key == "" {
		key = defaultAppKey
	}
	return &CatalogSource{
		URL:    u,
		AppKey: key,
		Client: &http.Client{Timeout: catalogTimeout},
	}
}

// tenantBaseOverride is appended as tenantBase= on every play URL so the game
// WebView calls userInfo on the live identity host even when Wave admin still
// lists an outdated productionBaseUrl (e.g. apex vs api subdomain).
func tenantBaseOverride() string {
	for _, k := range []string{"GAMES_TENANT_BASE_URL", "IDENTITY_PUBLIC_URL"} {
		if v := strings.TrimRight(strings.TrimSpace(os.Getenv(k)), "/"); v != "" {
			return v
		}
	}
	// Matches client-apps/brand.env API_BASE_URL for this product.
	return "https://api.smilee.online"
}

func withTenantBase(play string) string {
	base := tenantBaseOverride()
	if base == "" || strings.Contains(play, "tenantBase=") {
		return play
	}
	sep := "?"
	if strings.Contains(play, "?") {
		sep = "&"
	}
	return play + sep + "tenantBase=" + url.QueryEscape(base)
}

// FullMode returns full-mode games, serving a short-lived cache so opening the
// Games tab never storms Wave and never blocks the UI on a cold miss twice.
func (s *CatalogSource) FullMode(ctx context.Context) (Catalog, error) {
	s.mu.Lock()
	if time.Now().Before(s.until) && len(s.cached.Games) > 0 {
		out := s.cached
		s.mu.Unlock()
		return out, nil
	}
	s.mu.Unlock()

	v, err, _ := s.flight.Do(s.AppKey, func() (any, error) {
		return s.fetch(ctx)
	})
	if err != nil {
		s.mu.Lock()
		stale := s.cached
		s.mu.Unlock()
		if len(stale.Games) > 0 {
			slog.Warn("games catalog refresh failed; serving stale", "err", err)
			return stale, nil
		}
		return Catalog{}, err
	}
	out := v.(Catalog)
	s.mu.Lock()
	s.cached = out
	s.until = time.Now().Add(catalogTTL)
	s.mu.Unlock()
	return out, nil
}

func (s *CatalogSource) fetch(ctx context.Context) (Catalog, error) {
	u, err := url.Parse(s.URL)
	if err != nil {
		return Catalog{}, err
	}
	q := u.Query()
	q.Set("appKey", s.AppKey)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Catalog{}, err
	}
	req.Header.Set("Accept", "application/json")

	res, err := s.Client.Do(req)
	if err != nil {
		return Catalog{}, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return Catalog{}, err
	}

	var raw waveListResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return Catalog{}, err
	}
	if !raw.Success && raw.Data == nil {
		return Catalog{}, errCatalog(raw.Message)
	}
	data := raw.Data
	if data == nil {
		return Catalog{}, errCatalog("empty catalog")
	}

	cards := make([]GameCard, 0, len(data.FullModeGames))
	seen := make(map[int64]struct{}, len(data.FullModeGames))
	for _, g := range data.FullModeGames {
		if !g.Playable && g.Status != "" && !strings.EqualFold(g.Status, "active") {
			continue
		}
		id := g.GameID
		if id == 0 {
			id = g.ID
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		play := strings.TrimSpace(g.URLTemplate)
		if play == "" {
			play = strings.TrimSpace(g.URL)
		}
		if play == "" {
			continue
		}
		// Guarantee the app can string-replace the session token.
		if !strings.Contains(play, "{token}") {
			sep := "?"
			if strings.Contains(play, "?") {
				sep = "&"
			}
			play = play + sep + "token={token}"
		}
		h := g.SuggestedSheetHeightPercent
		if h <= 0 {
			h = 100
		}
		listing := ""
		if g.Images != nil {
			listing = strings.TrimSpace(g.Images.Listing)
		}
		cards = append(cards, GameCard{
			ID: g.ID, GameID: id, Name: g.Name, RouteSlug: g.RouteSlug,
			ListingImage: listing, PlayURL: withTenantBase(play), SheetHeightPercent: h,
		})
	}

	return Catalog{
		AppKey:   firstNonEmpty(data.AppKey, s.AppKey),
		Frontend: data.FrontendBaseURL,
		Games:    cards,
		Fetched:  time.Now().UTC(),
	}, nil
}

type waveListResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message"`
	Data    *waveListData  `json:"data"`
}

type waveListData struct {
	AppKey          string          `json:"appKey"`
	FrontendBaseURL string          `json:"frontendBaseUrl"`
	FullModeGames   []waveListGame  `json:"fullModeGames"`
	Games           []waveListGame  `json:"games"`
}

type waveListGame struct {
	ID                         int64            `json:"id"`
	GameID                     int64            `json:"gameId"`
	Name                       string           `json:"name"`
	Status                     string           `json:"status"`
	RouteSlug                  string           `json:"routeSlug"`
	Playable                   bool             `json:"playable"`
	SuggestedSheetHeightPercent int             `json:"suggestedSheetHeightPercent"`
	Images                     *waveListImages  `json:"images"`
	URL                        string           `json:"url"`
	URLTemplate                string           `json:"urlTemplate"`
}

type waveListImages struct {
	Listing string `json:"listing"`
}

type catalogError string

func (e catalogError) Error() string { return string(e) }

func errCatalog(msg string) error {
	if strings.TrimSpace(msg) == "" {
		msg = "catalog unavailable"
	}
	return catalogError(msg)
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
