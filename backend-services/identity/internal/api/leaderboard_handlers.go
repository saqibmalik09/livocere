package api

import (
	"net/http"
	"sync"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Live leaderboards: top gift senders (coins spent), top hosts (diamonds
// earned), top agencies (downline diamonds), top creators (post-gift
// earnings) and top gamers (coins credited as game wins), each over daily /
// weekly / monthly / all-time windows, 15 rows max.
//
// Hot-path cost is a map lookup: every board is cached in-process, and a
// per-key mutex acts as singleflight so a cold or expired key runs its
// aggregate exactly once no matter how many requests race on it. Twenty
// keys total (5 kinds × 4 periods) — a traffic spike can never add database
// load beyond one query per key per TTL, and other endpoints are untouched.

const (
	leaderboardTTL = 15 * time.Minute
	// Creator earnings move slower than live gifting; half the refresh rate.
	leaderboardCreatorsTTL = 30 * time.Minute
	leaderboardSize        = 15
)

type lbEntry struct {
	mu   sync.Mutex // serialises the refresh: singleflight per key
	at   time.Time  // when rows were computed; zero = never
	rows []store.LeaderboardRow
}

type leaderboardCache struct {
	mu      sync.Mutex
	entries map[string]*lbEntry
}

func (c *leaderboardCache) entry(key string) *lbEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]*lbEntry, 20)
	}
	e := c.entries[key]
	if e == nil {
		e = &lbEntry{}
		c.entries[key] = e
	}
	return e
}

var lbCache leaderboardCache

// GET /v1/leaderboard?kind=senders|hosts|agencies|creators|gamers&period=daily|weekly|monthly|total
func (h *handlers) leaderboard(w http.ResponseWriter, r *http.Request, _ principal) {
	kind := r.URL.Query().Get("kind")
	switch kind {
	case "senders", "hosts", "agencies", "creators", "gamers":
	default:
		kind = "senders"
	}
	period := r.URL.Query().Get("period")
	switch period {
	case "daily", "weekly", "monthly", "total":
	default:
		period = "daily"
	}
	ttl := leaderboardTTL
	if kind == "creators" {
		ttl = leaderboardCreatorsTTL
	}

	e := lbCache.entry(kind + ":" + period)
	e.mu.Lock()
	defer e.mu.Unlock()
	if time.Since(e.at) > ttl {
		from := store.LeaderboardFrom(period, time.Now().UTC())
		var rows []store.LeaderboardRow
		var err error
		switch kind {
		case "hosts":
			rows, err = h.store.TopGiftReceivers(r.Context(), from, leaderboardSize)
		case "agencies":
			rows, err = h.store.TopAgencies(r.Context(), from, leaderboardSize)
		case "creators":
			rows, err = h.store.TopCreators(r.Context(), from, leaderboardSize)
		case "gamers":
			rows, err = h.store.TopGamers(r.Context(), from, leaderboardSize)
		default:
			rows, err = h.store.TopGiftSenders(r.Context(), from, leaderboardSize)
		}
		if err != nil {
			if e.at.IsZero() { // nothing stale to serve
				httpx.WriteError(w, err)
				return
			}
			// Serve the stale board rather than an error wall, and retry
			// the refresh in a minute — not on every request.
			e.at = time.Now().Add(time.Minute - ttl)
		} else {
			e.rows = rows
			e.at = time.Now()
		}
	}
	if kind == "gamers" && h.grank != nil {
		// Stamp the winning-ranking level on each row from the in-memory
		// ladder (no query, 15 rows). Done at serve time, under the same
		// lock the rows are written under, so a threshold edit shows up
		// without waiting out the board's TTL.
		h.grank.DecorateBoard(r.Context(), e.rows)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"kind":           kind,
		"period":         period,
		"items":          e.rows,
		"computed_at_ms": e.at.UnixMilli(),
		"ttl_ms":         int64(ttl / time.Millisecond),
	})
}
