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
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/sync/singleflight"
)

const (
	defaultCatalogURL = "https://my.wavegames.online/admin/game/list"
	defaultAppKey     = "vEkycIVaMe"
	defaultPlayHost   = "wavegames.online"
	catalogTTL        = 15 * time.Second
	catalogTimeout    = 6 * time.Second
)

// GameCard is one playable title as the Games tab / live sheet lists it.
type GameCard struct {
	ID           int64  `json:"id"`
	GameID       int64  `json:"game_id"`
	Name         string `json:"name"`
	RouteSlug    string `json:"route_slug"`
	ListingImage string `json:"listing_image"`
	// PlayURL still contains the literal `{token}` placeholder for the app
	// to replace with the signed-in access token.
	PlayURL string `json:"play_url"`
	// SheetHeightPercent is Wave's suggested host sheet height for this tray
	// (100 for full-mode listing, typically ~50–60 for half-mode / live).
	SheetHeightPercent int `json:"sheet_height_percent"`
}

// Catalog is what /v1/games/catalog returns.
type Catalog struct {
	AppKey   string     `json:"app_key"`
	Frontend string     `json:"frontend_base_url"`
	// Games is the full-mode tray (Games tab — full-screen WebView).
	Games []GameCard `json:"games"`
	// HalfModeGames is the half-mode tray (live broadcast bottom sheet —
	// partial-height WebView with embed=half and Wave's suggested %).
	HalfModeGames []GameCard `json:"half_mode_games"`
	Fetched       time.Time  `json:"fetched_at"`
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
	return "https://api.zevolive.com"
}

func withTenantBase(play string) string {
	play = rewritePlayFrontend(play)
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

func playFrontendOrigin() string {
	for _, k := range []string{"GAMES_FRONTEND_URL", "GAMES_PLAY_ORIGIN"} {
		if v := strings.TrimRight(strings.TrimSpace(os.Getenv(k)), "/"); v != "" {
			return v
		}
	}
	return "https://" + defaultPlayHost
}

// rewritePlayFrontend swaps Wave API hosts (my.wavegames.online) onto the
// Next.js games origin. Nest has no /games/:slug route — that 404 is this miss.
func rewritePlayFrontend(play string) string {
	u, err := url.Parse(strings.TrimSpace(play))
	if err != nil || u.Host == "" {
		return play
	}
	host := strings.ToLower(u.Hostname())
	if host != "my.wavegames.online" && host != "api.wavegames.online" && !strings.HasSuffix(host, ".my.wavegames.online") {
		return play
	}
	front, err := url.Parse(playFrontendOrigin())
	if err != nil || strings.TrimSpace(front.Host) == "" {
		u.Scheme = "https"
		u.Host = defaultPlayHost
		return u.String()
	}
	if front.Scheme != "" {
		u.Scheme = front.Scheme
	} else if u.Scheme == "" {
		u.Scheme = "https"
	}
	u.Host = front.Host
	return u.String()
}

// LookupListingImage returns the catalog listing URL for a win. Matches game
// id first (Wave's gameId), then name / route slug / compact form
// ("Lucky 77" ↔ "lucky77"). Empty when the catalog is down or nothing matches.
func (s *CatalogSource) LookupListingImage(ctx context.Context, gameName string, gameID int64) string {
	if s == nil {
		return ""
	}
	cat, err := s.FullMode(ctx)
	if err != nil {
		return ""
	}
	return cat.listingImageFor(gameName, gameID)
}

// LookupListingName is the catalog display title for a win (e.g. "Lucky 77").
// Same match rules as LookupListingImage. Empty when nothing matches.
func (s *CatalogSource) LookupListingName(ctx context.Context, gameName string, gameID int64) string {
	if s == nil {
		return strings.TrimSpace(gameName)
	}
	cat, err := s.FullMode(ctx)
	if err != nil {
		return strings.TrimSpace(gameName)
	}
	if n := cat.listingNameFor(gameName, gameID); n != "" {
		return n
	}
	return strings.TrimSpace(gameName)
}

func (c Catalog) listingImageFor(gameName string, gameID int64) string {
	want := strings.ToLower(strings.TrimSpace(gameName))
	compact := compactGameKey(want)
	if gameID == 0 {
		if n, err := strconv.ParseInt(want, 10, 64); err == nil {
			gameID = n
		}
	}
	pick := func(g GameCard) string {
		img := strings.TrimSpace(g.ListingImage)
		if img == "" {
			return ""
		}
		if gameID > 0 && (g.GameID == gameID || g.ID == gameID) {
			return img
		}
		name := strings.ToLower(strings.TrimSpace(g.Name))
		slug := strings.ToLower(strings.TrimSpace(g.RouteSlug))
		if want != "" && (name == want || slug == want) {
			return img
		}
		if compact != "" && (compactGameKey(name) == compact || compactGameKey(slug) == compact) {
			return img
		}
		return ""
	}
	for _, g := range c.Games {
		if img := pick(g); img != "" {
			return img
		}
	}
	for _, g := range c.HalfModeGames {
		if img := pick(g); img != "" {
			return img
		}
	}
	return ""
}

func (c Catalog) listingNameFor(gameName string, gameID int64) string {
	want := strings.ToLower(strings.TrimSpace(gameName))
	compact := compactGameKey(want)
	if gameID == 0 {
		if n, err := strconv.ParseInt(want, 10, 64); err == nil {
			gameID = n
		}
	}
	pick := func(g GameCard) string {
		name := strings.TrimSpace(g.Name)
		if name == "" {
			return ""
		}
		if gameID > 0 && (g.GameID == gameID || g.ID == gameID) {
			return name
		}
		low := strings.ToLower(name)
		slug := strings.ToLower(strings.TrimSpace(g.RouteSlug))
		if want != "" && (low == want || slug == want) {
			return name
		}
		if compact != "" && (compactGameKey(low) == compact || compactGameKey(slug) == compact) {
			return name
		}
		return ""
	}
	for _, g := range c.Games {
		if n := pick(g); n != "" {
			return n
		}
	}
	for _, g := range c.HalfModeGames {
		if n := pick(g); n != "" {
			return n
		}
	}
	return ""
}

func compactGameKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// FullMode returns the catalog (full + half trays), serving a short-lived cache
// so opening the Games tab / live sheet never storms Wave and never blocks the
// UI on a cold miss twice.
func (s *CatalogSource) FullMode(ctx context.Context) (Catalog, error) {
	s.mu.Lock()
	if time.Now().Before(s.until) && (len(s.cached.Games) > 0 || len(s.cached.HalfModeGames) > 0) {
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
		if len(stale.Games) > 0 || len(stale.HalfModeGames) > 0 {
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

	// Full-mode default height is 100 (Games tab owns the whole screen).
	// Half-mode default is Wave's 60 — never treat a missing half % as fullscreen.
	full := mapWaveGames(data.FullModeGames, 100)
	if len(full) == 0 {
		// Older Wave payloads only shipped a flat `games` array.
		full = mapWaveGames(data.Games, 100)
	}
	half := mapWaveGames(data.HalfModeGames, 60)

	frontend := strings.TrimRight(strings.TrimSpace(data.FrontendBaseURL), "/")
	if rewritten := rewritePlayFrontend(frontend + "/"); rewritten != "" {
		if u, err := url.Parse(rewritten); err == nil && u.Scheme != "" && u.Host != "" {
			frontend = u.Scheme + "://" + u.Host
		}
	}

	return Catalog{
		AppKey:        firstNonEmpty(data.AppKey, s.AppKey),
		Frontend:      frontend,
		Games:         full,
		HalfModeGames: half,
		Fetched:       time.Now().UTC(),
	}, nil
}

// mapWaveGames turns one Wave tray into GameCards. defaultHeight is used when
// Wave omits suggestedSheetHeightPercent (100 full / 60 half).
func mapWaveGames(src []waveListGame, defaultHeight int) []GameCard {
	if defaultHeight <= 0 {
		defaultHeight = 60
	}
	out := make([]GameCard, 0, len(src))
	seen := make(map[int64]struct{}, len(src))
	for _, g := range src {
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
		play := playURLFromWave(g, defaultHeight < 100)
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
			h = defaultHeight
		}
		if h > 100 {
			h = 100
		}
		listing := ""
		if g.Images != nil {
			listing = strings.TrimSpace(g.Images.Listing)
		}
		out = append(out, GameCard{
			ID: g.ID, GameID: id, Name: g.Name, RouteSlug: g.RouteSlug,
			ListingImage: listing, PlayURL: withTenantBase(play), SheetHeightPercent: h,
		})
	}
	return out
}

type waveListResponse struct {
	Success bool          `json:"success"`
	Message string        `json:"message"`
	Data    *waveListData `json:"data"`
}

type waveListData struct {
	AppKey          string         `json:"appKey"`
	FrontendBaseURL string         `json:"frontendBaseUrl"`
	FullModeGames   []waveListGame `json:"fullModeGames"`
	HalfModeGames   []waveListGame `json:"halfModeGames"`
	Games           []waveListGame `json:"games"`
}

type waveListGame struct {
	ID                          int64           `json:"id"`
	GameID                      int64           `json:"gameId"`
	Name                        string          `json:"name"`
	Status                      string          `json:"status"`
	RouteSlug                   string          `json:"routeSlug"`
	Playable                    bool            `json:"playable"`
	SuggestedSheetHeightPercent int             `json:"suggestedSheetHeightPercent"`
	Images                      *waveListImages `json:"images"`
	URL                         string          `json:"url"`
	URLTemplate                 string          `json:"urlTemplate"`
	URLs                        *waveListURLs   `json:"urls"`
}

type waveListURLs struct {
	Path        string `json:"path"`
	FullURL     string `json:"fullUrl"`
	HalfURL     string `json:"halfUrl"`
	URL         string `json:"url"`
	URLTemplate string `json:"urlTemplate"`
}

// playURLFromWave prefers the nested `urls` object Wave ships today, then the
// older top-level url / urlTemplate fields. Full tray uses fullUrl; half tray
// uses halfUrl. `{token}` / `{embed}` stay literal even if Wave percent-encoded
// the braces.
func playURLFromWave(g waveListGame, half bool) string {
	var play string
	if g.URLs != nil {
		if half {
			play = strings.TrimSpace(g.URLs.HalfURL)
		}
		if play == "" {
			play = strings.TrimSpace(g.URLs.FullURL)
		}
		if play == "" {
			play = strings.TrimSpace(g.URLs.URLTemplate)
		}
		if play == "" {
			play = strings.TrimSpace(g.URLs.URL)
		}
	}
	if play == "" {
		play = strings.TrimSpace(g.URLTemplate)
	}
	if play == "" {
		play = strings.TrimSpace(g.URL)
	}
	play = unescapeWavePlaceholders(play)
	if strings.Contains(play, "{embed}") {
		embed := "full"
		if half {
			embed = "half"
		}
		play = strings.ReplaceAll(play, "{embed}", embed)
	}
	return play
}

func unescapeWavePlaceholders(s string) string {
	repl := [][2]string{
		{"%7Btoken%7D", "{token}"},
		{"%7btoken%7d", "{token}"},
		{"%7Bembed%7D", "{embed}"},
		{"%7bembed%7d", "{embed}"},
	}
	for _, p := range repl {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	return s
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
