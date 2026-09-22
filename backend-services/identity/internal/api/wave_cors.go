package api

import (
	"net/http"
	"os"
	"strings"
)

// waveCORS wraps Wave tenant routes so game pages on wavegames.online can call
// userInfo/submitFlow from the browser WebView. Without these headers axios
// surfaces a generic "Network Error" and the game shows Launch Error.
func waveCORS(next http.HandlerFunc) http.HandlerFunc {
	extra := strings.TrimSpace(os.Getenv("GAMES_CORS_ORIGINS")) // comma-separated extras
	return func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if allowWaveOrigin(origin, extra) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func allowWaveOrigin(origin, extraCSV string) bool {
	if origin == "" {
		return false
	}
	o := strings.ToLower(origin)
	if o == "https://wavegames.online" || o == "https://www.wavegames.online" ||
		o == "https://my.wavegames.online" {
		return true
	}
	// Preview / staging hosts: https://*.wavegames.online
	if strings.HasPrefix(o, "https://") && strings.HasSuffix(o, ".wavegames.online") {
		return true
	}
	if strings.HasPrefix(o, "http://localhost:") || o == "http://localhost" ||
		strings.HasPrefix(o, "http://127.0.0.1:") || o == "http://127.0.0.1" {
		return true
	}
	for _, part := range strings.Split(extraCSV, ",") {
		if strings.EqualFold(strings.TrimSpace(part), origin) {
			return true
		}
	}
	return false
}
