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
	if g.ListingImage == "" {
		t.Fatal("missing listing image")
	}
}
