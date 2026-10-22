package rewards

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
)

// RosterAsset is one asset a host was paid on the day.
type RosterAsset struct {
	Asset  string `json:"asset"`
	Amount int64  `json:"amount"`
	Count  int    `json:"count"`
	// Versions that paid, e.g. ["v4", "v6"] — so a mid-day policy change is
	// visible right on the roster.
	Versions []string `json:"versions,omitempty"`
}

// RosterEntry is one host on the roster: time, rewards and gifts for the day.
type RosterEntry struct {
	UserID     int64         `json:"user_id"`
	LiveMs     int64         `json:"live_ms"`
	Start      *time.Time    `json:"start,omitempty"`
	End        *time.Time    `json:"end,omitempty"`
	Live       bool          `json:"live"`
	Role       string        `json:"role,omitempty"`
	Mode       string        `json:"mode,omitempty"`
	RoomID     int64         `json:"room_id"`
	Rewards    []RosterAsset `json:"rewards"`
	RewardLast *time.Time    `json:"reward_last_at,omitempty"`
	GiftCoins  int64         `json:"gift_coins"`
	GiftCount  int           `json:"gift_count"`
}

// RosterResult is the whole day roster plus headline counts.
type RosterResult struct {
	Day      string        `json:"day"`
	Calendar CalendarInfo  `json:"calendar"`
	Entries  []RosterEntry `json:"entries"`
	Hosts    int           `json:"hosts"`
	LiveNow  int           `json:"live_now"`
	TotalMs  int64         `json:"total_ms"`
}

// OnlineRoster lists every host who was live on a business day (default
// today) with their verified time, what each was paid, and the gifts they
// received. It reads the source tables directly, so it is correct even when
// a daily projection has not caught up.
func (s *Service) OnlineRoster(ctx context.Context, day string) (RosterResult, error) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return RosterResult{}, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	d := today
	if strings.TrimSpace(day) != "" {
		if d, err = livetime.ParseDay(day); err != nil {
			return RosterResult{}, verr("day", "use YYYY-MM-DD")
		}
	}
	if today.Before(d) {
		return RosterResult{}, verr("day", "that day has not started yet")
	}
	from, to := cal.Start(d), cal.End(d)
	res := RosterResult{Day: d.String(), Calendar: s.CalendarInfo(now), Entries: []RosterEntry{}}

	byUser := map[int64]*RosterEntry{}
	get := func(uid int64) *RosterEntry {
		e := byUser[uid]
		if e == nil {
			e = &RosterEntry{UserID: uid, Rewards: []RosterAsset{}}
			byUser[uid] = e
		}
		return e
	}

	times, err := s.st.RosterTimeForDay(ctx, from, to)
	if err != nil {
		return RosterResult{}, err
	}
	for _, t := range times {
		e := get(t.UserID)
		e.LiveMs += t.Ms
		st, en := t.Start, t.End
		if e.Start == nil || st.Before(*e.Start) {
			e.Start = &st
		}
		if e.End == nil || en.After(*e.End) {
			e.End = &en
		}
	}

	// Currently open rows only make sense for today.
	if d == today {
		opens, err := s.st.RosterOpenNow(ctx)
		if err != nil {
			return RosterResult{}, err
		}
		for _, o := range opens {
			e := get(o.UserID)
			e.Live = true
			e.Role, e.Mode, e.RoomID = roleName(o.Role), modeName(o.Mode), o.RoomID
			st := o.StartedAt
			if e.Start == nil || st.Before(*e.Start) {
				e.Start = &st
			}
			// Approximate running time; the exact figure is on the user page.
			if run := now.Sub(o.StartedAt).Milliseconds(); run > 0 {
				e.LiveMs += run
			}
		}
	}

	rewards, err := s.st.RosterRewardsForDay(ctx, d.Date())
	if err != nil {
		return RosterResult{}, err
	}
	for _, r := range rewards {
		e := get(r.UserID)
		if r.Amount != 0 {
			e.Rewards = append(e.Rewards, RosterAsset{Asset: r.Asset, Amount: r.Amount, Count: r.Count, Versions: s.versionLabels(r.VersionIDs)})
		}
		if r.LastAt != nil && (e.RewardLast == nil || r.LastAt.After(*e.RewardLast)) {
			e.RewardLast = r.LastAt
		}
	}

	gifts, err := s.st.RosterGiftsForDay(ctx, from, to)
	if err != nil {
		return RosterResult{}, err
	}
	for _, g := range gifts {
		// Gifts to accounts that were not live on the day are out of scope here.
		if e, ok := byUser[g.UserID]; ok {
			e.GiftCoins, e.GiftCount = g.Coins, g.Count
		}
	}

	for _, e := range byUser {
		res.Entries = append(res.Entries, *e)
		res.TotalMs += e.LiveMs
		if e.Live {
			res.LiveNow++
		}
	}
	res.Hosts = len(res.Entries)
	// Live hosts first (longest session on top), then everyone else with the
	// most recent activity on top, so a host who just ended is never buried.
	sort.Slice(res.Entries, func(i, j int) bool {
		a, b := res.Entries[i], res.Entries[j]
		if a.Live != b.Live {
			return a.Live
		}
		if a.Live {
			return a.LiveMs > b.LiveMs
		}
		at, bt := rosterLastSeen(a), rosterLastSeen(b)
		if !at.Equal(bt) {
			return at.After(bt)
		}
		return a.LiveMs > b.LiveMs
	})
	return res, nil
}

// rosterLastSeen is the entry's most recent activity: session end or last
// reward, whichever is later.
func rosterLastSeen(e RosterEntry) time.Time {
	var t time.Time
	if e.End != nil {
		t = *e.End
	}
	if e.RewardLast != nil && e.RewardLast.After(t) {
		t = *e.RewardLast
	}
	return t
}

// versionLabels maps ledger version ids to their display numbers ("v4").
func (s *Service) versionLabels(ids []int64) []string {
	if len(ids) == 0 {
		return nil
	}
	nos := make([]int, 0, len(ids))
	for _, id := range ids {
		if v := s.set.Version(id); v != nil {
			nos = append(nos, v.VersionNo)
		}
	}
	sort.Ints(nos)
	out := make([]string, 0, len(nos))
	for _, n := range nos {
		out = append(out, "v"+strconv.Itoa(n))
	}
	return out
}
