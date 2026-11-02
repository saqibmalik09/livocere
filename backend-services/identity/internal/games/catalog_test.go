package games

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCatalogParsesFullMode(t *testing.T) {
	const body = `{
	  "success": true,
	  "message": "ok",
	  "data": {
	    "appKey": "ES5ajVSs48",
	    "frontendBaseUrl": "https://wavegames.online",
	    "fullModeGames": [
	      {
	        "id": 82,
	        "gameId": 82,
	        "name": "Dragon Vs Tiger",
	        "status": "active",
	        "routeSlug": "dragonvstiger",
	        "playable": true,
	        "suggestedSheetHeightPercent": 100,
	        "images": {"listing": "https://example.com/dvt.jpg"},
	        "url": "https://wavegames.online/games/dragonvstiger?appKey=ES5ajVSs48&gameId=82&embed=full",
	        "urlTemplate": "https://wavegames.online/games/dragonvstiger?appKey=ES5ajVSs48&gameId=82&embed=full&token={token}"
	      }
	    ],
	    "halfModeGames": [
	      {
	        "id": 82,
	        "gameId": 82,
	        "name": "Dragon Vs Tiger",
	        "status": "active",
	        "routeSlug": "dragonvstiger",
	        "playable": true,
	        "suggestedSheetHeightPercent": 55,
	        "images": {"listing": "https://example.com/dvt.jpg"},
	        "url": "https://wavegames.online/games/dragonvstiger?appKey=ES5ajVSs48&gameId=82&embed=half",
	        "urlTemplate": "https://wavegames.online/games/dragonvstiger?appKey=ES5ajVSs48&gameId=82&embed=half&token={token}"
	      }
	    ]
	  }
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("appKey") == "" {
			t.Errorf("missing appKey")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	src := &CatalogSource{URL: srv.URL, AppKey: "ES5ajVSs48", Client: srv.Client()}
	cat, err := src.FullMode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Games) != 1 {
		t.Fatalf("games=%d", len(cat.Games))
	}
	g := cat.Games[0]
	if g.Name != "Dragon Vs Tiger" || g.GameID != 82 {
		t.Fatalf("card=%+v", g)
	}
	if !strings.Contains(g.PlayURL, "{token}") {
		t.Fatalf("play url missing token placeholder: %s", g.PlayURL)
	}
	if !strings.Contains(g.PlayURL, "embed=full") {
		t.Fatalf("full play url missing embed=full: %s", g.PlayURL)
	}
	if g.ListingImage == "" {
		t.Fatal("missing listing image")
	}
	if len(cat.HalfModeGames) != 1 {
		t.Fatalf("half=%d", len(cat.HalfModeGames))
	}
	h := cat.HalfModeGames[0]
	if h.SheetHeightPercent != 55 {
		t.Fatalf("half height=%d want 55", h.SheetHeightPercent)
	}
	if !strings.Contains(h.PlayURL, "embed=half") {
		t.Fatalf("half play url missing embed=half: %s", h.PlayURL)
	}
	if got := src.LookupListingImage(context.Background(), "Dragon Vs Tiger", 0); got != "https://example.com/dvt.jpg" {
		t.Fatalf("lookup by name=%q", got)
	}
	if got := src.LookupListingImage(context.Background(), "dragonvstiger", 0); got != "https://example.com/dvt.jpg" {
		t.Fatalf("lookup by slug=%q", got)
	}
	if got := src.LookupListingImage(context.Background(), "DragonVsTiger", 0); got != "https://example.com/dvt.jpg" {
		t.Fatalf("lookup compact=%q", got)
	}
	if got := src.LookupListingImage(context.Background(), "", 82); got != "https://example.com/dvt.jpg" {
		t.Fatalf("lookup by id=%q", got)
	}
	if got := src.LookupListingImage(context.Background(), "missing", 0); got != "" {
		t.Fatalf("lookup missing=%q", got)
	}
	if got := src.LookupListingName(context.Background(), "", 82); got != "Dragon Vs Tiger" {
		t.Fatalf("name by id=%q", got)
	}
	if got := src.LookupListingName(context.Background(), "dragonvstiger", 0); got != "Dragon Vs Tiger" {
		t.Fatalf("name by slug=%q", got)
	}
}

func TestCatalogParsesNestedUrls(t *testing.T) {
	const body = `{
	  "success": true,
	  "message": "Tenant games fetched successfully",
	  "data": {
	    "appKey": "vEkycIVaMe",
	    "frontendBaseUrl": "https://my.wavegames.online",
	    "games": [
	      {
	        "id": 1,
	        "gameId": 1,
	        "name": "Greedy Lion",
	        "status": "active",
	        "routeSlug": "greedy",
	        "playable": true,
	        "images": {"listing": "https://cdn.example/greedy.png"},
	        "urls": {
	          "path": "/games/greedy",
	          "fullUrl": "https://my.wavegames.online/games/greedy?appKey=vEkycIVaMe&gameId=1&embed=full",
	          "halfUrl": "https://my.wavegames.online/games/greedy?appKey=vEkycIVaMe&gameId=1&embed=half",
	          "urlTemplate": "https://my.wavegames.online/games/greedy?appKey=vEkycIVaMe&gameId=1&token=%7Btoken%7D&embed=%7Bembed%7D"
	        }
	      }
	    ]
	  }
	}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("appKey") != "vEkycIVaMe" {
			t.Errorf("appKey=%s", r.URL.Query().Get("appKey"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	src := &CatalogSource{URL: srv.URL, AppKey: "vEkycIVaMe", Client: srv.Client()}
	cat, err := src.FullMode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Games) != 1 {
		t.Fatalf("games=%d (nested urls were dropped)", len(cat.Games))
	}
	g := cat.Games[0]
	if g.Name != "Greedy Lion" || g.GameID != 1 {
		t.Fatalf("card=%+v", g)
	}
	if !strings.Contains(g.PlayURL, "embed=full") {
		t.Fatalf("full url missing embed=full: %s", g.PlayURL)
	}
	if !strings.Contains(g.PlayURL, "{token}") {
		t.Fatalf("play url missing {token}: %s", g.PlayURL)
	}
	if strings.Contains(g.PlayURL, "%7B") {
		t.Fatalf("play url still percent-encoded: %s", g.PlayURL)
	}
	if strings.Contains(g.PlayURL, "my.wavegames.online") {
		t.Fatalf("play url still on API host: %s", g.PlayURL)
	}
	if !strings.Contains(g.PlayURL, "https://wavegames.online/games/greedy") {
		t.Fatalf("play url not on games frontend: %s", g.PlayURL)
	}
}
