// Package levels resolves a lifetime coin total into a gifting level. The
// ladders (sender / receiver) are dashboard data, cached in memory and
// looked up by binary search: a chat line, a gift banner or a people list
// decorates every name with a level picture at the cost of a slice probe,
// never a query.
package levels

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"xani.dev/identity/internal/store"
)

// cacheTTL bounds how stale a ladder can be after an admin edit in another
// process; the local admin write drops the cache at once.
const cacheTTL = 60 * time.Second

// View is one level as every client renders it.
type View struct {
	// Level is the rung number, 1 = the lowest tier reached. Slug is the
	// dashboard's label for it ("1", "Gold"), Title the longer name.
	Level     int    `json:"level"`
	Slug      string `json:"slug"`
	Title     string `json:"title,omitempty"`
	AssetURL  string `json:"asset_url,omitempty"`
	AssetMime string `json:"asset_mime,omitempty"`
	// ThresholdCoins is what this rung took; NextCoins the next rung's bar
	// (0 = top of the ladder).
	ThresholdCoins int64 `json:"threshold_coins"`
	NextCoins      int64 `json:"next_coins,omitempty"`
}

// Ladder is one whole kind, lowest first, for the app's progress screen and
// the dashboard.
type Ladder struct {
	Kind  string `json:"kind"`
	Tiers []View `json:"tiers"`
}

// Catalog is both ladders in one read.
type Catalog struct {
	Sender   Ladder `json:"sender"`
	Receiver Ladder `json:"receiver"`
	Rev      int64  `json:"rev"`
}

type snapshot struct {
	sender, receiver []View // sorted by ThresholdCoins ascending
	rev              int64
	fetched          time.Time
}

// Resolver caches the ladders and answers level lookups.
type Resolver struct {
	st        *store.Store
	mediaBase string

	mu     sync.RWMutex
	snap   *snapshot
	flight singleflight.Group
}

// New builds a resolver over the store; mediaBase turns asset keys into URLs.
func New(st *store.Store, mediaBase string) *Resolver {
	return &Resolver{st: st, mediaBase: strings.TrimRight(mediaBase, "/")}
}

// Invalidate drops the cache after an admin write.
func (r *Resolver) Invalidate() {
	r.mu.Lock()
	r.snap = nil
	r.mu.Unlock()
}

// Sender is the level a person with sentCoins given has reached; nil below
// the first rung (or with no ladder configured).
func (r *Resolver) Sender(ctx context.Context, sentCoins int64) *View {
	s := r.load(ctx)
	if s == nil {
		return nil
	}
	return pick(s.sender, sentCoins)
}

// Receiver is the level a person with receivedCoins taken in has reached.
func (r *Resolver) Receiver(ctx context.Context, receivedCoins int64) *View {
	s := r.load(ctx)
	if s == nil {
		return nil
	}
	return pick(s.receiver, receivedCoins)
}

// Catalog is both ladders for the app and the dashboard.
func (r *Resolver) Catalog(ctx context.Context) (Catalog, error) {
	s, err := r.loadErr(ctx)
	if err != nil {
		return Catalog{}, err
	}
	return Catalog{
		Sender:   Ladder{Kind: store.LevelKindSender, Tiers: s.sender},
		Receiver: Ladder{Kind: store.LevelKindReceiver, Tiers: s.receiver},
		Rev:      s.rev,
	}, nil
}

// pick is the highest rung whose threshold coins has reached.
func pick(tiers []View, coins int64) *View {
	if len(tiers) == 0 {
		return nil
	}
	// First index whose threshold exceeds coins; the rung before it is ours.
	i := sort.Search(len(tiers), func(i int) bool { return tiers[i].ThresholdCoins > coins })
	if i == 0 {
		return nil
	}
	v := tiers[i-1]
	return &v
}

func (r *Resolver) load(ctx context.Context) *snapshot {
	s, _ := r.loadErr(ctx)
	return s
}

func (r *Resolver) loadErr(ctx context.Context) (*snapshot, error) {
	r.mu.RLock()
	s := r.snap
	r.mu.RUnlock()
	if s != nil && time.Since(s.fetched) < cacheTTL {
		return s, nil
	}
	v, err, _ := r.flight.Do("ladders", func() (any, error) {
		active := store.GiftStatusActive
		tiers, err := r.st.ListLevelTiers(ctx, "", &active)
		if err != nil {
			// Serve the stale copy over an error: a name must still render.
			if s != nil {
				return s, nil
			}
			return nil, err
		}
		fresh := r.build(tiers)
		r.mu.Lock()
		r.snap = fresh
		r.mu.Unlock()
		return fresh, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*snapshot), nil
}

func (r *Resolver) build(tiers []store.LevelTier) *snapshot {
	s := &snapshot{fetched: time.Now()}
	var sender, receiver []store.LevelTier
	for _, t := range tiers {
		if t.Kind == store.LevelKindReceiver {
			receiver = append(receiver, t)
		} else {
			sender = append(sender, t)
		}
		if ms := t.UpdatedAt.UnixMilli(); ms > s.rev {
			s.rev = ms
		}
	}
	s.sender = r.views(sender)
	s.receiver = r.views(receiver)
	return s
}

// views numbers a ladder 1..n by ascending threshold (the store already
// orders it) and fills each rung's next bar.
func (r *Resolver) views(tiers []store.LevelTier) []View {
	sort.SliceStable(tiers, func(i, j int) bool { return tiers[i].ThresholdCoins < tiers[j].ThresholdCoins })
	out := make([]View, 0, len(tiers))
	for i, t := range tiers {
		v := View{
			Level: i + 1, Slug: t.Slug, Title: t.Title,
			AssetURL: r.url(t.AssetKey), AssetMime: t.AssetMime,
			ThresholdCoins: t.ThresholdCoins,
		}
		if i+1 < len(tiers) {
			v.NextCoins = tiers[i+1].ThresholdCoins
		}
		out = append(out, v)
	}
	return out
}

// FirstBar is the lowest rung's threshold (what someone at level 0 is
// working toward); 0 when the ladder is empty.
func (r *Resolver) FirstBar(ctx context.Context, kind string) int64 {
	s := r.load(ctx)
	if s == nil {
		return 0
	}
	tiers := s.sender
	if kind == store.LevelKindReceiver {
		tiers = s.receiver
	}
	if len(tiers) == 0 {
		return 0
	}
	return tiers[0].ThresholdCoins
}

func (r *Resolver) url(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	if r.mediaBase == "" {
		return key
	}
	return r.mediaBase + "/" + strings.TrimLeft(key, "/")
}
