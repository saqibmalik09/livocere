package gifting

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	gstore "xani.dev/identity/internal/gifting/store"
)

// scopeKey addresses the rules of one scope.
type scopeKey struct {
	kind string
	id   int64
}

// rule is one active version, decoded once.
type rule struct {
	PolicyID    int64
	VersionID   int64
	Priority    int
	Scope       scopeKey
	Activation  string
	ActivatedAt time.Time
	Elig        *EligibilityBody
	Dist        *DistributionBody
	Rand        *RandomRewardBody
}

// catalogIndex is the tree the resolver walks.
type catalogIndex struct {
	cats    map[int64]gstore.Category
	gifts   map[int64]gstore.Gift
	byCat   map[int64][]int64 // category → gift ids (sorted by sort_order)
	kids    map[int64][]int64 // category → child categories
	version int64
	rev     int64
}

// ruleSet is one immutable snapshot of everything the engine needs to decide
// a gift without touching the database: rules, catalog, conversion.
type ruleSet struct {
	loadedAt time.Time
	rulesRev time.Time
	elig     map[scopeKey][]rule
	dist     map[scopeKey][]rule
	rand     map[scopeKey][]rule
	// distExcept holds "everywhere except one category" distribution rules
	// (priority DESC, as loaded). They resolve between the specific scopes
	// and global, and are skipped for gifts inside the excluded category.
	// Distribution-only by API contract; other kinds never load here.
	distExcept []rule
	cat        *catalogIndex
	conv       gstore.Conversion
}

// rules holds the current snapshot and refreshes it off the request path.
type rules struct {
	cur    atomic.Pointer[ruleSet]
	flight singleflight.Group
	st     *gstore.Store
	ttl    func() time.Duration
	// hint is bumped by admin writes in this process so the next read
	// reloads immediately instead of waiting out the TTL.
	hint atomic.Int64
	seen atomic.Int64
}

func newRules(st *gstore.Store, ttl func() time.Duration) *rules {
	return &rules{st: st, ttl: ttl}
}

// Invalidate forces a reload on the next read (same process).
func (r *rules) Invalidate() { r.hint.Add(1) }

// get returns the current snapshot, refreshing when stale. A failed refresh
// serves the previous snapshot: rules never become an error wall.
func (r *rules) get(ctx context.Context) (*ruleSet, error) {
	cur := r.cur.Load()
	h := r.hint.Load()
	if cur != nil && h == r.seen.Load() && time.Since(cur.loadedAt) < r.ttl() {
		return cur, nil
	}
	v, err, _ := r.flight.Do("rules", func() (any, error) {
		// Cheap change detection first: if nothing changed, just bump loadedAt.
		if cur != nil && h == r.seen.Load() {
			rev, err := r.st.RulesRev(ctx)
			if err == nil && rev.Equal(cur.rulesRev) {
				cat, cerr := r.st.LoadCatalog(ctx)
				if cerr == nil && cat.Rev == cur.cat.rev && cat.Version == cur.cat.version {
					fresh := *cur
					fresh.loadedAt = time.Now()
					r.cur.Store(&fresh)
					return &fresh, nil
				}
			}
		}
		fresh, err := r.load(ctx)
		if err != nil {
			if cur != nil {
				slog.Warn("gifting: rules refresh failed; serving previous", "err", err)
				return cur, nil
			}
			return nil, err
		}
		r.seen.Store(h)
		r.cur.Store(fresh)
		return fresh, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*ruleSet), nil
}

func (r *rules) load(ctx context.Context) (*ruleSet, error) {
	active, rev, err := r.st.LoadActiveRules(ctx)
	if err != nil {
		return nil, err
	}
	cat, err := r.st.LoadCatalog(ctx)
	if err != nil {
		return nil, err
	}
	conv, err := r.st.CurrentConversion(ctx)
	if err != nil {
		return nil, err
	}
	rs := &ruleSet{
		loadedAt: time.Now(), rulesRev: rev,
		elig: make(map[scopeKey][]rule, 16), dist: make(map[scopeKey][]rule, 16), rand: make(map[scopeKey][]rule, 4),
		cat: indexCatalog(cat), conv: conv,
	}
	for _, a := range active {
		k := scopeKey{a.ScopeKind, a.ScopeID}
		if a.ScopeKind == ScopeGlobal {
			k.id = 0
		}
		ru := rule{PolicyID: a.PolicyID, VersionID: a.VersionID, Priority: a.Priority, Scope: k, Activation: a.Activation, ActivatedAt: a.ActivatedAt}
		if a.ScopeKind == ScopeCategoryExcept {
			// Distribution-only (the API enforces it); any other kind at this
			// scope is inert rather than an error.
			if a.Kind != KindDistribution {
				slog.Error("gifting: skipping category_except version of unsupported kind", "version", a.VersionID, "kind", a.Kind)
				continue
			}
			b, err := ParseDistribution(a.Body)
			if err != nil {
				slog.Error("gifting: skipping unreadable distribution version", "version", a.VersionID, "err", err)
				continue
			}
			ru.Dist = &b
			rs.distExcept = append(rs.distExcept, ru) // LoadActiveRules already orders by priority DESC
			continue
		}
		switch a.Kind {
		case KindEligibility:
			b, err := ParseEligibility(a.Body)
			if err != nil {
				slog.Error("gifting: skipping unreadable eligibility version", "version", a.VersionID, "err", err)
				continue
			}
			ru.Elig = &b
			rs.elig[k] = append(rs.elig[k], ru)
		case KindDistribution:
			b, err := ParseDistribution(a.Body)
			if err != nil {
				slog.Error("gifting: skipping unreadable distribution version", "version", a.VersionID, "err", err)
				continue
			}
			ru.Dist = &b
			rs.dist[k] = append(rs.dist[k], ru)
		case KindRandomReward:
			b, err := ParseRandomReward(a.Body)
			if err != nil {
				slog.Error("gifting: skipping unreadable random_reward version", "version", a.VersionID, "err", err)
				continue
			}
			ru.Rand = &b
			rs.rand[k] = append(rs.rand[k], ru)
		}
	}
	// LoadActiveRules orders by priority DESC within a scope already.
	return rs, nil
}

func indexCatalog(c gstore.Catalog) *catalogIndex {
	idx := &catalogIndex{
		cats: make(map[int64]gstore.Category, len(c.Categories)), gifts: make(map[int64]gstore.Gift, len(c.Gifts)),
		byCat: make(map[int64][]int64, len(c.Categories)), kids: make(map[int64][]int64, len(c.Categories)),
		version: c.Version, rev: c.Rev,
	}
	for _, x := range c.Categories {
		idx.cats[x.ID] = x
		if x.ParentID > 0 {
			idx.kids[x.ParentID] = append(idx.kids[x.ParentID], x.ID)
		}
	}
	for _, g := range c.Gifts {
		idx.gifts[g.ID] = g
		for _, cid := range g.CategoryIDs {
			idx.byCat[cid] = append(idx.byCat[cid], g.ID)
		}
	}
	return idx
}

// scopeChain lists the scopes that apply to a gift, most specific first:
// the gift, each linked category (primary first) with its ancestors, global.
// Cycles in parent_id are cut by the visited set (and rejected on write).
func (idx *catalogIndex) scopeChain(giftID int64) []scopeKey {
	out := make([]scopeKey, 0, 8)
	out = append(out, scopeKey{ScopeGift, giftID})
	seen := make(map[int64]bool, 8)
	g, ok := idx.gifts[giftID]
	if ok {
		for _, cid := range g.CategoryIDs {
			for depth := 0; cid > 0 && depth < 32 && !seen[cid]; depth++ {
				seen[cid] = true
				out = append(out, scopeKey{ScopeCategory, cid})
				c, ok := idx.cats[cid]
				if !ok {
					break
				}
				cid = c.ParentID
			}
		}
	}
	out = append(out, scopeKey{ScopeGlobal, 0})
	return out
}

// categoryPath is every category id (linked + ancestors) for a gift.
func (idx *catalogIndex) categoryPath(giftID int64) []int64 {
	chain := idx.scopeChain(giftID)
	out := make([]int64, 0, len(chain))
	for _, k := range chain {
		if k.kind == ScopeCategory {
			out = append(out, k.id)
		}
	}
	return out
}

// underCategory reports whether a gift lives inside cat (via any of its
// linked categories or their ancestors).
func (idx *catalogIndex) underCategory(giftID, cat int64) bool {
	g, ok := idx.gifts[giftID]
	if !ok {
		return false
	}
	for _, cid := range g.CategoryIDs {
		if idx.isUnder(cid, cat) {
			return true
		}
	}
	return false
}

// isUnder reports whether category id is cat or a descendant of cat.
func (idx *catalogIndex) isUnder(id, cat int64) bool {
	for depth := 0; id > 0 && depth < 32; depth++ {
		if id == cat {
			return true
		}
		c, ok := idx.cats[id]
		if !ok {
			return false
		}
		id = c.ParentID
	}
	return false
}

// ResolvedEligibility is the merged, fully populated rule for one gift.
type ResolvedEligibility struct {
	Pairs          []RolePair
	AllowSelf      bool
	LiveModes      []string
	LiveRoles      []string
	RoomTypes      []string
	Conditions     []Condition
	MaxCount       int
	DailyCapCoins  int64
	HideWhenLocked bool
	Notify         NotifyResolved
	// VersionID is the most specific contributing version (pinned on the fact).
	VersionID int64
	// Sources maps field → version id for the admin debugger.
	Sources map[string]int64
}

// NotifyResolved is the effective announcement set.
type NotifyResolved struct {
	Chat, System, PushSender, PushReceiver bool
}

// Defaults are the built-in values when no policy says otherwise (the
// settings cache supplies them so the operator can change them live).
type Defaults struct {
	MaxCount    int
	Notify      NotifyResolved
	ReceiverBps int
}

// resolveEligibility merges field by field along the scope chain.
func (rs *ruleSet) resolveEligibility(giftID int64, d Defaults) ResolvedEligibility {
	out := ResolvedEligibility{AllowSelf: true, MaxCount: d.MaxCount, Notify: d.Notify, Sources: make(map[string]int64, 10)}
	set := func(field string, vid int64) bool {
		if _, done := out.Sources[field]; done {
			return false
		}
		out.Sources[field] = vid
		if out.VersionID == 0 {
			out.VersionID = vid
		}
		return true
	}
	for _, k := range rs.cat.scopeChain(giftID) {
		for _, ru := range rs.elig[k] {
			b := ru.Elig
			if b.Pairs != nil && set("pairs", ru.VersionID) {
				out.Pairs = *b.Pairs
			}
			if b.AllowSelf != nil && set("allow_self", ru.VersionID) {
				out.AllowSelf = *b.AllowSelf
			}
			if b.LiveModes != nil && set("live_modes", ru.VersionID) {
				out.LiveModes = *b.LiveModes
			}
			if b.LiveRoles != nil && set("live_roles", ru.VersionID) {
				out.LiveRoles = *b.LiveRoles
			}
			if b.RoomTypes != nil && set("room_types", ru.VersionID) {
				out.RoomTypes = *b.RoomTypes
			}
			if b.Conditions != nil && set("conditions", ru.VersionID) {
				out.Conditions = *b.Conditions
			}
			if b.MaxCount != nil && set("max_count", ru.VersionID) {
				out.MaxCount = *b.MaxCount
			}
			if b.DailyCapCoins != nil && set("daily_cap_coins", ru.VersionID) {
				out.DailyCapCoins = *b.DailyCapCoins
			}
			if b.HideWhenLocked != nil && set("hide_when_locked", ru.VersionID) {
				out.HideWhenLocked = *b.HideWhenLocked
			}
			if b.Notify != nil {
				n := b.Notify
				if n.Chat != nil && set("notify.chat", ru.VersionID) {
					out.Notify.Chat = *n.Chat
				}
				if n.System != nil && set("notify.system", ru.VersionID) {
					out.Notify.System = *n.System
				}
				if n.PushSender != nil && set("notify.push_sender", ru.VersionID) {
					out.Notify.PushSender = *n.PushSender
				}
				if n.PushReceiver != nil && set("notify.push_receiver", ru.VersionID) {
					out.Notify.PushReceiver = *n.PushReceiver
				}
			}
		}
	}
	if out.MaxCount <= 0 {
		out.MaxCount = 1_000
	}
	return out
}

// ResolvedDistribution is the effective plan for one gift.
type ResolvedDistribution struct {
	Allocations []Allocation
	Remainder   string
	VersionID   int64
	Sources     map[string]int64
}

// resolveDistribution: allocations and remainder each inherit separately.
// With no policy at all the legacy split applies (receiver_bps, rest to the
// platform) so switching the engine on changes nothing until a policy does.
func (rs *ruleSet) resolveDistribution(giftID int64, d Defaults) ResolvedDistribution {
	out := ResolvedDistribution{Remainder: FallbackPlatform, Sources: make(map[string]int64, 2)}
	apply := func(ru rule) {
		b := ru.Dist
		if b.Allocations != nil {
			if _, done := out.Sources["allocations"]; !done {
				out.Sources["allocations"] = ru.VersionID
				out.Allocations = *b.Allocations
				if out.VersionID == 0 {
					out.VersionID = ru.VersionID
				}
			}
		}
		if b.Remainder != nil {
			if _, done := out.Sources["remainder"]; !done {
				out.Sources["remainder"] = ru.VersionID
				out.Remainder = *b.Remainder
				if out.VersionID == 0 {
					out.VersionID = ru.VersionID
				}
			}
		}
	}
	for _, k := range rs.cat.scopeChain(giftID) {
		if k.kind == ScopeGlobal {
			// "Everywhere except one category" sits between the specific
			// scopes and global: it applies unless the gift is inside the
			// excluded category, which keeps its own rules or the global one.
			for _, ru := range rs.distExcept {
				if !rs.cat.underCategory(giftID, ru.Scope.id) {
					apply(ru)
				}
			}
		}
		for _, ru := range rs.dist[k] {
			apply(ru)
		}
	}
	if out.Allocations == nil {
		bps := d.ReceiverBps
		if bps <= 0 || bps > 10_000 {
			bps = 10_000
		}
		out.Allocations = []Allocation{{Target: TargetReceiver, Bps: bps, Asset: AssetDiamonds}}
	}
	return out
}

// ResolvedRandomReward is the effective random-reward config for one gift.
// Empty Tiers means no active policy covers this gift anywhere in its scope
// chain: the draw is skipped entirely and the send is unchanged.
type ResolvedRandomReward struct {
	Tiers            []RandomRewardTier
	MaxBps           int
	PerUserDayCoins  int64
	PlatformGuardBps int
	Notify           bool
	Message          string
	// BannerKey/BannerActive: the styled room toast frame. Empty key or
	// inactive means clients keep the plain strip — old apps ignore both.
	BannerKey    string
	BannerActive bool
	// Running band; all zero means the feature is off and the draw takes
	// the original per-gift path. See RandomRewardBody for what each does.
	WindowDays         int
	MaxReturnBps       int
	MaxLossBps         int
	AccumulateMinCoins int64
	AccumulateMinGifts int
	// HouseFunded: pay the drawn multiple of coins sent from the platform
	// instead of clamping to this sender's leftover share. Default false.
	HouseFunded bool
	VersionID   int64
	Sources     map[string]int64
}

// Running reports whether this scope judges a sender's gifts together over
// a window rather than one at a time. False is the path every policy took
// before the band existed: one draw, clamped to this gift's own platform
// share, no extra read and no extra write.
func (r ResolvedRandomReward) Running() bool {
	return r.MaxReturnBps > 0 || r.MaxLossBps > 0 || r.AccumulateMinCoins > 0 || r.AccumulateMinGifts > 0
}

// Window is the band's look-back in business days, today included.
func (r ResolvedRandomReward) Window() int {
	if r.WindowDays < 1 {
		return 1
	}
	return r.WindowDays
}

// resolveRandomReward merges field by field along the scope chain, the same
// inheritance rule eligibility uses. With no policy in the chain, Tiers
// stays nil and the caller must treat the feature as off for this gift.
func (rs *ruleSet) resolveRandomReward(giftID int64) ResolvedRandomReward {
	out := ResolvedRandomReward{MaxBps: maxRandomRewardBps, PlatformGuardBps: 2000, Notify: true, Sources: make(map[string]int64, 14)}
	set := func(field string, vid int64) bool {
		if _, done := out.Sources[field]; done {
			return false
		}
		out.Sources[field] = vid
		if out.VersionID == 0 {
			out.VersionID = vid
		}
		return true
	}
	for _, k := range rs.cat.scopeChain(giftID) {
		for _, ru := range rs.rand[k] {
			b := ru.Rand
			if b.Tiers != nil && set("tiers", ru.VersionID) {
				out.Tiers = *b.Tiers
			}
			if b.MaxBps != nil && set("max_bps", ru.VersionID) {
				if *b.MaxBps > 0 {
					out.MaxBps = *b.MaxBps
				}
			}
			if b.PerUserDayCoins != nil && set("per_user_day_coins", ru.VersionID) {
				out.PerUserDayCoins = *b.PerUserDayCoins
			}
			if b.PlatformGuardBps != nil && set("platform_guard_bps", ru.VersionID) {
				out.PlatformGuardBps = *b.PlatformGuardBps
			}
			if b.Notify != nil && set("notify", ru.VersionID) {
				out.Notify = *b.Notify
			}
			if b.Message != nil && set("message", ru.VersionID) {
				out.Message = *b.Message
			}
			if b.BannerKey != nil && set("banner_key", ru.VersionID) {
				out.BannerKey = strings.TrimSpace(*b.BannerKey)
			}
			if b.BannerActive != nil && set("banner_active", ru.VersionID) {
				out.BannerActive = *b.BannerActive
			}
			if b.WindowDays != nil && set("window_days", ru.VersionID) {
				out.WindowDays = *b.WindowDays
			}
			if b.MaxReturnBps != nil && set("max_return_bps", ru.VersionID) {
				out.MaxReturnBps = *b.MaxReturnBps
			}
			if b.MaxLossBps != nil && set("max_loss_bps", ru.VersionID) {
				out.MaxLossBps = *b.MaxLossBps
			}
			if b.AccumulateMinCoins != nil && set("accumulate_min_coins", ru.VersionID) {
				out.AccumulateMinCoins = *b.AccumulateMinCoins
			}
			if b.AccumulateMinGifts != nil && set("accumulate_min_gifts", ru.VersionID) {
				out.AccumulateMinGifts = *b.AccumulateMinGifts
			}
			if b.HouseFunded != nil && set("house_funded", ru.VersionID) {
				out.HouseFunded = *b.HouseFunded
			}
		}
	}
	return out
}

// Explain is the admin debugger's view of one gift's effective rules.
type Explain struct {
	GiftID       int64                `json:"gift_id,string"`
	Scopes       []string             `json:"scopes"`
	Eligibility  ResolvedEligibility  `json:"eligibility"`
	Distribution ResolvedDistribution `json:"distribution"`
	RandomReward ResolvedRandomReward `json:"random_reward"`
	Conversion   gstore.Conversion    `json:"conversion"`
	CatalogRev   int64                `json:"catalog_rev"`
}

// MarshalJSON renders Sources deterministically.
func (e ResolvedEligibility) MarshalJSON() ([]byte, error) {
	type alias ResolvedEligibility
	return json.Marshal(struct {
		alias
		Sources map[string]string `json:"sources"`
	}{alias(e), stringSources(e.Sources)})
}

// MarshalJSON renders Sources deterministically.
func (d ResolvedDistribution) MarshalJSON() ([]byte, error) {
	type alias ResolvedDistribution
	return json.Marshal(struct {
		alias
		Sources map[string]string `json:"sources"`
	}{alias(d), stringSources(d.Sources)})
}

// MarshalJSON renders Sources deterministically.
func (r ResolvedRandomReward) MarshalJSON() ([]byte, error) {
	type alias ResolvedRandomReward
	return json.Marshal(struct {
		alias
		Sources map[string]string `json:"sources"`
	}{alias(r), stringSources(r.Sources)})
}

func stringSources(m map[string]int64) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = itoa(v)
	}
	return out
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
