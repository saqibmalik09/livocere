package rewards

import (
	"context"
	"sort"
	"sync"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Policy is one version of one campaign, parsed and ready to evaluate.
type Policy struct {
	store.RewardVersion
	Campaign   store.RewardCampaign
	Cond       *condNode // nil = no conditions
	Thresholds []int64   // fixed levels ascending (fixed_levels only)
	byMs       map[int64]store.RewardLevel
	levelCond  map[int64]*condNode // per-level tree by threshold_ms (nil = none)
	cycle      cycleRule           // period_kind = cycle
}

func newPolicy(v store.RewardVersion, c store.RewardCampaign) (*Policy, error) {
	p := &Policy{RewardVersion: v, Campaign: c, byMs: map[int64]store.RewardLevel{}, levelCond: map[int64]*condNode{}}
	if len(v.Conditions) > 2 { // more than "{}"
		n, err := parseConditions(v.Conditions)
		if err != nil {
			return nil, err
		}
		p.Cond = n
	}
	for _, l := range v.Levels {
		p.Thresholds = append(p.Thresholds, l.ThresholdMs)
		p.byMs[l.ThresholdMs] = l
		if len(l.Conditions) > 2 {
			n, err := parseConditions(l.Conditions)
			if err != nil {
				return nil, err
			}
			if n != nil {
				p.levelCond[l.ThresholdMs] = n
			}
		}
	}
	sort.Slice(p.Thresholds, func(i, j int) bool { return p.Thresholds[i] < p.Thresholds[j] })
	if v.PeriodKind == PeriodCycle {
		p.cycle = cycleRule{Weekdays: v.CycleWeekdays, DaysOfMonth: v.CycleDaysOfMonth, EveryDays: v.CycleEveryDays}
		if v.CycleAnchor != nil {
			p.cycle.Anchor = livetime.DayFromDate(*v.CycleAnchor)
		}
	}
	return p, nil
}

// Level returns the fixed level at a threshold (zero value when none).
func (p *Policy) Level(thresholdMs int64) (store.RewardLevel, bool) {
	l, ok := p.byMs[thresholdMs]
	return l, ok
}

// LevelCond is the per-level condition tree (nil = none).
func (p *Policy) LevelCond(thresholdMs int64) *condNode { return p.levelCond[thresholdMs] }

// levelHasCaps reports whether a level carries a repeat cap (one ledger
// count per issue when true, nothing otherwise).
func levelHasCaps(l store.RewardLevel) bool {
	return l.MaxTotal > 0 || l.MaxPerDay > 0 || l.MaxPerWeek > 0 || l.MaxPerMonth > 0
}

// levelHasSchedule reports whether a level is limited to certain days.
func levelHasSchedule(l store.RewardLevel) bool {
	return len(l.DaysOfWeek) > 0 || len(l.DaysOfMonth) > 0 || l.ActiveFrom != nil || l.ActiveUntil != nil
}

// dirtyMask unions the version tree and every level tree, so a gift wakes
// a user whose only gift condition sits on one level.
func (p *Policy) dirtyMask() int {
	m := 0
	if p.Cond != nil {
		m |= p.Cond.dirtyMask()
	}
	for _, n := range p.levelCond {
		m |= n.dirtyMask()
	}
	return m
}

// ResumeFloor is the threshold treated as already consumed when a
// returning person opens a new period under reset_to_level_no = X: the
// level just below X. 0 when the rule is off, for repeating rewards, or
// when X is the first level.
func (p *Policy) ResumeFloor() int64 {
	if p.RewardMode != RewardFixedLevels || p.ResetToLevelNo <= 1 || len(p.Thresholds) == 0 {
		return 0
	}
	i := p.ResetToLevelNo - 2 // index of level X-1
	if i >= len(p.Thresholds) {
		i = len(p.Thresholds) - 1
	}
	return p.Thresholds[i]
}

// PreviousThreshold is the threshold of the level below (0 for the first).
func (p *Policy) PreviousThreshold(thresholdMs int64) int64 {
	i := sort.Search(len(p.Thresholds), func(i int) bool { return p.Thresholds[i] >= thresholdMs })
	if i == 0 || i >= len(p.Thresholds) || p.Thresholds[i] != thresholdMs {
		return 0
	}
	return p.Thresholds[i-1]
}

func (p *Policy) roleAllowed(role int16) bool {
	for _, r := range p.EligibleRoles {
		if r == role {
			return true
		}
	}
	return false
}

// Active reports whether this version can decide a NEW threshold at `at`:
// the campaign is active and `at` falls in the version's window.
func (p *Policy) activeAt(at time.Time) bool {
	if p.EffectiveFrom == nil || at.Before(*p.EffectiveFrom) {
		return false
	}
	if p.EffectiveTo != nil && !at.Before(*p.EffectiveTo) {
		return false
	}
	return true
}

func (p *Policy) campaignLive() bool { return p.Campaign.Status == "active" }

// Amount for a threshold and role. Amount depends on role only (v1);
// mode never changes it.
func (p *Policy) Amount(thresholdMs int64, role int16) (asset string, amount int64, level store.RewardLevel) {
	if p.RewardMode == RewardRepeating {
		amt := p.RepeatAmount
		if role == RoleCohost && p.RepeatAmountCohost != nil {
			amt = *p.RepeatAmountCohost
		}
		return p.RepeatAsset, amt, store.RewardLevel{ThresholdMs: thresholdMs, Asset: p.RepeatAsset, Amount: amt}
	}
	l, ok := p.byMs[thresholdMs]
	if !ok {
		return "", 0, store.RewardLevel{}
	}
	amt := l.Amount
	if role == RoleCohost && l.AmountCohost != nil {
		amt = *l.AmountCohost
	}
	return l.Asset, amt, l
}

// ReachedThresholds lists thresholds with consumedMax < t <= verified.
// Fixed: the configured levels. Repeating: boundaries of this version's
// interval strictly above consumedMax, so a version change never re-pays a
// consumed threshold and the next boundary is the first one above it.
func (p *Policy) ReachedThresholds(consumedMax, verified int64) []int64 {
	var out []int64
	if p.RewardMode == RewardRepeating {
		if p.RepeatIntervalMs <= 0 {
			return nil
		}
		k := consumedMax/p.RepeatIntervalMs + 1
		for t := k * p.RepeatIntervalMs; t <= verified; t += p.RepeatIntervalMs {
			out = append(out, t)
			if len(out) >= 1000 { // 12h cap / 1-minute interval is 720
				break
			}
		}
		return out
	}
	for _, t := range p.Thresholds {
		if t > consumedMax && t <= verified {
			out = append(out, t)
		}
	}
	return out
}

// NextThreshold is the first threshold strictly above `above` (0 = none).
func (p *Policy) NextThreshold(above int64) int64 {
	if p.RewardMode == RewardRepeating {
		if p.RepeatIntervalMs <= 0 {
			return 0
		}
		return (above/p.RepeatIntervalMs + 1) * p.RepeatIntervalMs
	}
	for _, t := range p.Thresholds {
		if t > above {
			return t
		}
	}
	return 0
}

// LevelNo for a threshold (repeating: the occurrence index).
func (p *Policy) LevelNo(thresholdMs int64) int {
	if p.RewardMode == RewardRepeating {
		if p.RepeatIntervalMs <= 0 {
			return 0
		}
		return int(thresholdMs / p.RepeatIntervalMs)
	}
	if l, ok := p.byMs[thresholdMs]; ok {
		return l.LevelNo
	}
	return 0
}

// Set is the in-memory policy set: every version that can decide a reward,
// grouped by campaign, ordered by effective_from. Reloaded on change and
// periodically; reads are lock-free copies.
type Set struct {
	mu        sync.RWMutex
	byCamp    map[int64][]*Policy // timeline ascending
	campaigns []store.RewardCampaign
	loadedAt  time.Time
}

func (s *Set) load(ctx context.Context, st *store.Store) error {
	vs, camps, err := st.LoadRewardPolicies(ctx)
	if err != nil {
		return err
	}
	by := map[int64][]*Policy{}
	for _, v := range vs {
		p, err := newPolicy(v, camps[v.CampaignID])
		if err != nil {
			// A stored version that no longer parses is a developer bug
			// (vocabulary changed under it). Skip it loudly rather than
			// poison the whole set.
			continue
		}
		by[v.CampaignID] = append(by[v.CampaignID], p)
	}
	for id := range by {
		sort.SliceStable(by[id], func(i, j int) bool {
			return by[id][i].EffectiveFrom.Before(*by[id][j].EffectiveFrom)
		})
	}
	var list []store.RewardCampaign
	for _, c := range camps {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	s.mu.Lock()
	s.byCamp, s.campaigns, s.loadedAt = by, list, time.Now()
	s.mu.Unlock()
	return nil
}

// ActiveCampaigns returns the campaign ids that have a version active at `at`.
func (s *Set) ActiveCampaigns(at time.Time) []int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []int64
	for id, tl := range s.byCamp {
		for _, p := range tl {
			if p.campaignLive() && p.activeAt(at) {
				out = append(out, id)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// Timeline returns the versions of a campaign ascending by effective_from.
func (s *Set) Timeline(campaignID int64) []*Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.byCamp[campaignID]
}

// Current is the version active at `at` (nil if none).
func (s *Set) Current(campaignID int64, at time.Time) *Policy {
	for _, p := range s.Timeline(campaignID) {
		if p.activeAt(at) {
			return p
		}
	}
	return nil
}

// Version looks a version id up across the set.
func (s *Set) Version(id int64) *Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, tl := range s.byCamp {
		for _, p := range tl {
			if p.ID == id {
				return p
			}
		}
	}
	return nil
}

// Resolve is the deterministic version choice for a period:
//
//	new_periods   version active at the period start
//	new_sessions  version active at sessionStartedAt (MIN segment start)
//	immediate     version active at `at`
//
// The behaviour itself is read from the version current at `at`; when none
// is current (campaign disabled / gap) the result is nil and callers block
// with POLICY_DISABLED. Never depends on when a row happened to be
// inserted; the reconciler calls this with the historical reach time.
func (s *Set) Resolve(campaignID int64, periodStart, sessionStartedAt, at time.Time) *Policy {
	cur := s.Current(campaignID, at)
	if cur == nil {
		return nil
	}
	anchor := at
	switch cur.ChangeBehavior {
	case BehaviorNewPeriods:
		anchor = periodStart
	case BehaviorNewSessions:
		if !sessionStartedAt.IsZero() {
			anchor = sessionStartedAt
		}
	}
	if anchor.Before(at) {
		if p := s.Current(campaignID, anchor); p != nil {
			return p
		}
		// The campaign did not exist yet at the anchor: the first version
		// whose window begins before `at` applies (a new campaign pays for
		// the current period from its activation).
		for _, p := range s.Timeline(campaignID) {
			if p.EffectiveFrom != nil && !p.EffectiveFrom.After(at) {
				if p.EffectiveTo == nil || at.Before(*p.EffectiveTo) {
					return p
				}
			}
		}
	}
	return cur
}

// Campaigns lists campaigns (any status).
func (s *Set) Campaigns() []store.RewardCampaign {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.campaigns
}
