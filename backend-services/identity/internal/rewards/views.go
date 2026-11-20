package rewards

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Every view below is expressed in the Live Time business calendar: the
// day label of a reward is the day its threshold was reached in that
// calendar, and every timestamp is rendered in that time zone, so the
// Rewards page and the Live Time page agree on which day a minute and its
// reward belong to.

// CalendarInfo is sent with every response so clients can render local times.
type CalendarInfo struct {
	TZ        string `json:"tz"`
	DayStart  string `json:"day_start"`
	WeekStart string `json:"week_start"`
	Today     string `json:"today"`
	Now       string `json:"now"`
}

func (s *Service) CalendarInfo(now time.Time) CalendarInfo {
	cal := s.Calendar()
	return CalendarInfo{TZ: cal.Loc.String(), DayStart: cal.DayStartString(), WeekStart: cal.WeekStart.String(),
		Today: cal.DayOf(now).String(), Now: now.In(cal.Loc).Format(time.RFC3339)}
}

// LedgerView is one reward as every surface shows it.
type LedgerView struct {
	ID             int64      `json:"id,string"`
	Kind           string     `json:"kind"`
	CampaignID     int64      `json:"campaign_id,string"`
	Campaign       string     `json:"campaign"`
	VersionNo      int        `json:"version_no"`
	UserID         int64      `json:"user_id,string"`
	// Day is the business day the threshold was REACHED (reward_day).
	// PayDay is the business day the reward was actually PAID/decided
	// (earned_at) — the day every cap (MaxPerDay, the admin's day filter,
	// the "Day · completed" column) counts. They differ only for a
	// backlog hour paid after its own day closed.
	Day            string     `json:"day"`
	PayDay         string     `json:"pay_day"`
	PeriodKind     string     `json:"period_kind"`
	PeriodKey      string     `json:"period_key"`
	Role           string     `json:"role"`
	ModeRule       string     `json:"mode_rule"`
	RequiredMs     int64      `json:"required_ms"`
	VerifiedMs     int64      `json:"verified_ms"`
	// RepeatIntervalMs: for repeating rewards, the time ONE reward takes
	// (e.g. 1h). RequiredMs is then the cumulative mark in the period —
	// RequiredMs/RepeatIntervalMs-th reward — not a standalone requirement,
	// and the UI words it that way.
	RepeatIntervalMs int64 `json:"repeat_interval_ms,omitempty"`
	Asset          string     `json:"asset"`
	Amount         int64      `json:"amount"`
	Status         string     `json:"status"`
	StatusLabel    string     `json:"status_label"`
	Delivery       string     `json:"delivery"`
	Source         string     `json:"source"`
	ReachedAt      time.Time  `json:"reached_at"`
	EvaluatedAt    time.Time  `json:"evaluated_at"`
	EarnedAt       time.Time  `json:"earned_at"`
	IssuedAt       *time.Time `json:"issued_at,omitempty"`
	ClaimableFrom  *time.Time `json:"claimable_from,omitempty"`
	ClaimableUntil *time.Time `json:"claimable_until,omitempty"`
	ClaimedAt      *time.Time `json:"claimed_at,omitempty"`
	BalanceBefore  *int64     `json:"balance_before,omitempty"`
	BalanceAfter   *int64     `json:"balance_after,omitempty"`
	WalletRef      *string    `json:"wallet_ref,omitempty"`
	DelayMs        int64      `json:"delay_ms"` // issued_at - reached_at
	Message        Message    `json:"message"`
	Note           string     `json:"note,omitempty"`
}

// View renders a ledger row for any API response.
func (s *Service) View(l store.RewardLedgerRow) LedgerView { return s.view(l) }

func (s *Service) view(l store.RewardLedgerRow) LedgerView {
	cal := s.Calendar()
	camp, _ := s.campaign(l.CampaignID)
	verNo := 0
	var repeatMs int64
	if v := s.set.Version(l.VersionID); v != nil {
		verNo = v.VersionNo
		if v.RewardMode == RewardRepeating {
			repeatMs = v.RepeatIntervalMs
		}
	}
	out := LedgerView{
		ID: l.ID, Kind: l.EntryKind, CampaignID: l.CampaignID, Campaign: camp.Name, VersionNo: verNo, UserID: l.UserID,
		Day: livetime.DayFromDate(l.RewardDay).String(), PayDay: cal.DayOf(l.EarnedAt).String(), PeriodKind: l.PeriodKind, PeriodKey: l.PeriodKey,
		Role: roleName(l.Role), ModeRule: l.Mode, RequiredMs: l.RequiredMs, VerifiedMs: l.VerifiedMs, RepeatIntervalMs: repeatMs, Asset: l.Asset, Amount: l.Amount,
		Status: userStatus(l.Status), Delivery: l.Delivery, Source: l.Source, ReachedAt: l.ThresholdReachedAt, EvaluatedAt: l.EvaluatedAt,
		EarnedAt: l.EarnedAt, IssuedAt: l.IssuedAt, ClaimableFrom: l.ClaimableFrom, ClaimableUntil: l.ClaimableUntil, ClaimedAt: l.ClaimedAt,
		BalanceBefore: l.BalanceBefore, BalanceAfter: l.BalanceAfter, WalletRef: l.WalletEntryRef, Note: l.Note,
		Message: RenderWith(cal, l, camp.Name, repeatMs),
	}
	out.StatusLabel = out.Message.StatusLabel
	if l.IssuedAt != nil && !l.ThresholdReachedAt.IsZero() {
		out.DelayMs = l.IssuedAt.Sub(l.ThresholdReachedAt).Milliseconds()
	}
	return out
}

// DayGroup is one business day in the history: rewards with the verified
// live time of that same day beside them.
type DayGroup struct {
	Day       string          `json:"day"`
	Label     string          `json:"label"` // Today / Yesterday / Mon 02 Jan
	LiveMs    int64           `json:"live_ms"`
	AudioMs   int64           `json:"audio_ms"`
	VideoMs   int64           `json:"video_ms"`
	Totals    map[string]int64 `json:"totals"` // asset → issued+claimed
	Rewards   []LedgerView    `json:"rewards"`
}

// Summary is the Today / Week / Month / All header.
type Summary struct {
	Range     string           `json:"range"`
	From      string           `json:"from"`
	To        string           `json:"to"`
	LiveMs    int64            `json:"live_ms"`
	Earned    map[string]int64 `json:"earned"`
	Added     map[string]int64 `json:"added"`
	Claimable map[string]int64 `json:"claimable"`
	Pending   map[string]int64 `json:"pending"`
	Count     int              `json:"count"`
	Days      []DaySummary     `json:"days"`
}

type DaySummary struct {
	Day     string           `json:"day"`
	Label   string           `json:"label"`
	LiveMs  int64            `json:"live_ms"`
	Added   map[string]int64 `json:"added"`
	Count   int              `json:"count"`
}

func dayLabel(cal livetime.Calendar, d, today livetime.Day) string {
	switch d {
	case today:
		return "Today"
	case today.Prev():
		return "Yesterday"
	}
	return d.Date().Format("Mon 02 Jan")
}

// HistoryMaxDays is how far back a user's own rewards pages reach
// (settings `reward.history_max_days`, 40 by default; admin pages are not
// bounded by it). Storage keeps everything; this bounds the user read.
func (s *Service) HistoryMaxDays() int {
	n := s.settings.Int(KeyHistoryMaxDays, 40)
	if n < 1 {
		n = 1
	}
	if n > 400 {
		n = 400
	}
	return n
}

// HistoryFloor is the earliest instant a user's own history may start.
func (s *Service) HistoryFloor(now time.Time) time.Time {
	cal := s.Calendar()
	return cal.Start(cal.DayOf(now).AddDays(-(s.HistoryMaxDays() - 1)))
}

// rangeFor maps a range word to business days [from, to], never earlier
// than maxDays back.
func rangeFor(cal livetime.Calendar, now time.Time, rng string, from, to string, maxDays int) (livetime.Day, livetime.Day, string) {
	today := cal.DayOf(now)
	floor := today.AddDays(-(maxDays - 1))
	clamp := func(f, t livetime.Day, label string) (livetime.Day, livetime.Day, string) {
		if f.Before(floor) {
			f = floor
		}
		return f, t, label
	}
	switch rng {
	case "week":
		return clamp(cal.WeekOf(today), today, "week")
	case "month":
		return clamp(livetime.MonthOf(today), today, "month")
	case "all":
		return clamp(today.AddDays(-365), today, "all")
	case "custom":
		f, err1 := livetime.ParseDay(from)
		t, err2 := livetime.ParseDay(to)
		if err1 == nil && err2 == nil && !t.Before(f) && t.AddDays(-366).Before(f) {
			return clamp(f, t, "custom")
		}
		return today, today, "today"
	}
	return today, today, "today"
}

// UserSummary builds the header + per-day rows for one range.
func (s *Service) UserSummary(ctx context.Context, userID int64, now time.Time, rng, from, to string) (Summary, error) {
	cal := s.Calendar()
	f, t, label := rangeFor(cal, now, rng, from, to, s.HistoryMaxDays())
	today := cal.DayOf(now)
	out := Summary{Range: label, From: f.String(), To: t.String(),
		Earned: map[string]int64{}, Added: map[string]int64{}, Claimable: map[string]int64{}, Pending: map[string]int64{}}
	daily, err := s.st.RewardDailyBetween(ctx, userID, f.Date(), t.Date())
	if err != nil {
		return out, err
	}
	days, err := s.st.LiveTimeDaysBetween(ctx, userID, f.Date(), t.Date(), 400)
	if err != nil {
		return out, err
	}
	liveBy := map[livetime.Day]int64{}
	for _, d := range days {
		liveBy[livetime.DayFromDate(d.Day)] = d.HostVideoMs + d.HostAudioMs + d.CohostVideoMs + d.CohostAudioMs
	}
	// Time not yet in live_time_daily (the open session plus closed segments
	// the aggregator has not folded in) lands on the business day it belongs
	// to — never lumped into today — so the by-day rows stay correct even
	// when the aggregator is behind.
	if un, err := s.time.UserNow(ctx, userID, now); err == nil {
		for key, ms := range un.ByDay {
			d, perr := livetime.ParseDay(key)
			if perr != nil || ms <= 0 || d.Before(f) || t.Before(d) {
				continue
			}
			liveBy[d] += ms
		}
	}
	byDay := map[livetime.Day]*DaySummary{}
	for _, r := range daily {
		d := livetime.DayFromDate(r.Day)
		ds := byDay[d]
		if ds == nil {
			ds = &DaySummary{Day: d.String(), Label: dayLabel(cal, d, today), LiveMs: liveBy[d], Added: map[string]int64{}}
			byDay[d] = ds
		}
		added := r.Issued + r.Claimed
		ds.Added[r.Asset] += added
		ds.Count += r.Count
		out.Earned[r.Asset] += r.Earned
		out.Added[r.Asset] += added
		out.Claimable[r.Asset] += r.Claimable
		if p := r.Earned - r.Issued - r.Claimed - r.Claimable + r.Reversed; p > 0 {
			out.Pending[r.Asset] += p
		}
		out.Count += r.Count
	}
	for d, ms := range liveBy {
		if _, ok := byDay[d]; !ok && ms > 0 && !d.Before(f) && !t.Before(d) {
			byDay[d] = &DaySummary{Day: d.String(), Label: dayLabel(cal, d, today), LiveMs: ms, Added: map[string]int64{}}
		}
		out.LiveMs += ms
	}
	for _, ds := range byDay {
		out.Days = append(out.Days, *ds)
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Day > out.Days[j].Day })
	return out, nil
}

// HistoryPage is keyset-paged, grouped by business day.
type HistoryPage struct {
	Days   []DayGroup `json:"days"`
	Cursor string     `json:"cursor,omitempty"`
}

func (s *Service) UserHistory(ctx context.Context, userID int64, now time.Time, f store.RewardLedgerFilter) (HistoryPage, error) {
	cal := s.Calendar()
	today := cal.DayOf(now)
	f.UserID = userID
	rows, err := s.st.RewardLedgerPage(ctx, f)
	if err != nil {
		return HistoryPage{}, err
	}
	var page HistoryPage
	if len(rows) > 0 && f.Limit > 0 && len(rows) >= f.Limit {
		last := rows[len(rows)-1]
		page.Cursor = last.EarnedAt.UTC().Format(time.RFC3339Nano) + "|" + fmtID(last.ID)
	}
	groups := map[string]*DayGroup{}
	var order []string
	for _, r := range rows {
		d := livetime.DayFromDate(r.RewardDay)
		g := groups[d.String()]
		if g == nil {
			g = &DayGroup{Day: d.String(), Label: dayLabel(cal, d, today), Totals: map[string]int64{}}
			groups[d.String()] = g
			order = append(order, d.String())
		}
		v := s.view(r)
		if v.Status == "added" || v.Status == "claimed" {
			g.Totals[r.Asset] += r.Amount
		}
		g.Rewards = append(g.Rewards, v)
	}
	if len(order) > 0 {
		from, _ := livetime.ParseDay(order[len(order)-1])
		to, _ := livetime.ParseDay(order[0])
		days, err := s.st.LiveTimeDaysBetween(ctx, userID, from.Date(), to.Date(), 400)
		if err == nil {
			for _, d := range days {
				if g := groups[livetime.DayFromDate(d.Day).String()]; g != nil {
					g.AudioMs = d.HostAudioMs + d.CohostAudioMs
					g.VideoMs = d.HostVideoMs + d.CohostVideoMs
					g.LiveMs = g.AudioMs + g.VideoMs
				}
			}
		}
		// Unaggregated time (open session + pending segments) on its own day.
		if un, err := s.time.UserNow(ctx, userID, now); err == nil {
			for key, ms := range un.ByDay {
				if g := groups[key]; g != nil && ms > 0 {
					g.LiveMs += ms
				}
			}
		}
	}
	for _, k := range order {
		page.Days = append(page.Days, *groups[k])
	}
	return page, nil
}

// Detail is the full story of one reward.
type Detail struct {
	LedgerView
	Timeline  []TimelineStep        `json:"timeline"`
	Threshold *store.RewardThreshold `json:"threshold,omitempty"`
	Evidence  any                   `json:"evidence"`
	Trail     any                   `json:"conditions"`
	Calendar  CalendarInfo          `json:"calendar"`
}

type TimelineStep struct {
	At    time.Time `json:"at"`
	Local string    `json:"local"`
	What  string    `json:"what"`
}

func (s *Service) RewardDetail(ctx context.Context, id int64, now time.Time) (Detail, error) {
	l, err := s.st.RewardLedgerByID(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	cal := s.Calendar()
	d := Detail{LedgerView: s.view(l), Evidence: l.Evidence, Trail: l.ConditionsSnapshot, Calendar: s.CalendarInfo(now)}
	step := func(t time.Time, what string) {
		if !t.IsZero() {
			d.Timeline = append(d.Timeline, TimelineStep{At: t, Local: local(cal, t), What: what})
		}
	}
	step(l.ThresholdReachedAt, "Required time completed ("+fmtDur(l.RequiredMs)+")")
	step(l.EvaluatedAt, "Verified by "+l.Source)
	if l.IssuedAt != nil {
		if l.ClaimedAt != nil {
			step(*l.ClaimedAt, "Claimed")
		}
		what := fmtAmount(l.Asset, l.Amount) + " added to balance"
		if l.BalanceBefore != nil && l.BalanceAfter != nil {
			what += " (" + fmtID(*l.BalanceBefore) + " → " + fmtID(*l.BalanceAfter) + ")"
		}
		step(*l.IssuedAt, what)
	} else if l.ClaimableFrom != nil {
		step(*l.ClaimableFrom, "Claim window opens")
		if l.ClaimableUntil != nil {
			step(*l.ClaimableUntil, "Claim window closes")
		}
	}
	sort.SliceStable(d.Timeline, func(i, j int) bool { return d.Timeline[i].At.Before(d.Timeline[j].At) })
	if l.ThresholdID != nil {
		if rows, err := s.st.RewardThresholdsIn(ctx, l.CampaignID, l.UserID, l.PeriodKey); err == nil {
			for i := range rows {
				if rows[i].ID == *l.ThresholdID {
					d.Threshold = &rows[i]
				}
			}
		}
	}
	return d, nil
}

// Eligibility is the pre-live sheet and the HUD chip: for each active
// campaign, is this person eligible right now and what is the next payout.
type Eligibility struct {
	Live      bool              `json:"live"`
	Counting  bool              `json:"counting"`
	Campaigns []CampaignStatus  `json:"campaigns"`
	Calendar  CalendarInfo      `json:"calendar"`
	Claimable []ClaimableSummary `json:"claimable"`
}

type CampaignStatus struct {
	CampaignID  int64       `json:"campaign_id,string"`
	Campaign    string      `json:"campaign"`
	PeriodKind  string      `json:"period_kind"`
	PeriodKey   string      `json:"period_key"`
	Eligible    bool        `json:"eligible"`
	Reason      string      `json:"reason,omitempty"`
	VerifiedMs  int64       `json:"verified_ms"`
	NextMs      int64       `json:"next_threshold_ms"`
	RemainingMs int64       `json:"remaining_ms"`
	NextAmount  int64       `json:"next_amount"`
	NextAsset   string      `json:"next_asset"`
	NextDueAt   *time.Time  `json:"next_due_at,omitempty"`
	Count       int         `json:"rewards_in_period"`
	MaxTotal    int         `json:"max_total"`
	// DayCount / MaxPerDay: rewards already paid today (business day) and
	// the version's daily cap (0 = none) — so the app can show "2/2 today ·
	// resumes tomorrow" instead of a generic limit line, and the snapshot
	// clamp below can refuse a same-day tease without re-evaluating.
	DayCount  int `json:"rewards_today"`
	MaxPerDay int `json:"max_per_day,omitempty"`
	Levels      []LevelView `json:"levels"`
	Roles       []string    `json:"roles"`
	ModeRule    string      `json:"mode_rule"`
	Delivery    string      `json:"delivery"`
	Conditions  []LeafState   `json:"conditions"`
	Pending     []PendingView `json:"pending"`
	// TodayMs: today's business-day live time toward the daily target (set
	// only for campaigns with a QUALIFIED_DAYS condition — levels[0]'s
	// threshold_ms is that target). A progress line instead of a flat
	// "not eligible" while the cycle is still open.
	TodayMs int64 `json:"today_ms,omitempty"`
	// Ladder: gift-level ladder state (nil when the campaign has none).
	Ladder *LadderStatus `json:"ladder,omitempty"`
	// Display: the server-rendered member-facing wording (criteria rows,
	// status line, ladder level line, progress bar) — see display.go. Part
	// of this struct so the stored reward_progress snapshot round-trips it;
	// absent from snapshots written by older builds (the app falls back to
	// its own wording).
	Display *CampaignDisplay `json:"display,omitempty"`
	// Snapshot bookkeeping: when this status was computed, its revision,
	// and whether it is older than reward.progress_stale_sec (a refresh
	// has been queued; the numbers shown are the last verified ones).
	ComputedAt time.Time `json:"computed_at"`
	Revision   int64     `json:"revision,omitempty"`
	Stale      bool      `json:"stale,omitempty"`
}

// LadderStatus is the host's position on a gift-level ladder: the level
// pricing the next hour, the one after it, and the day cap.
type LadderStatus struct {
	TierKey       string `json:"tier_key,omitempty"`
	TierName      string `json:"tier_name,omitempty"`
	TierKind      string `json:"tier_kind,omitempty"`
	Rate          int64  `json:"rate"` // per paid hour, for the current role
	Asset         string `json:"asset,omitempty"`
	// ReceivedDiamonds: what the host was credited this period, as of
	// computed_at — the thresholds' unit (the sender pays coins, the host
	// sees diamonds).
	ReceivedDiamonds  int64  `json:"received_diamonds"`
	NextTierName      string `json:"next_tier_name,omitempty"`
	NextTierMin       int64  `json:"next_tier_min,omitempty"`
	NextTierRate      int64  `json:"next_tier_rate,omitempty"`
	RemainingDiamonds int64  `json:"remaining_diamonds"` // to the next level (0 = top)
	HoursPaidToday int   `json:"hours_paid_today"`
	CapHoursToday  int   `json:"cap_hours_today"` // 0 = no cap
	TodayTotal     int64 `json:"today_total"`      // exact amount paid today in this campaign (progress counter)
	NewHost        bool  `json:"new_host"`
	NewHostDaysLeft int  `json:"new_host_days_left,omitempty"`
	Unlocked       bool  `json:"unlocked"` // false = no level reached yet (RATE_NOT_UNLOCKED / LADDER_OFF)
	// Milestone: the ladder prices one fixed-level payout per period, not
	// each hour (absent on repeating campaigns).
	Milestone bool `json:"milestone,omitempty"`
	// Group switches (migration 00072), flippable on the active version.
	WeeklyOn  bool       `json:"weekly_on"`
	NewHostOn bool       `json:"new_host_on"`
	Tiers     []TierView `json:"tiers"`
}

// TierView is one ladder step as the HUD and the admin page list them.
type TierView struct {
	Key            string `json:"key"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	MinReceived    int64  `json:"min_received"`
	NewHostDays    int    `json:"new_host_days,omitempty"`
	Amount         int64  `json:"amount"`
	AmountCohost   *int64 `json:"amount_cohost,omitempty"`
	Asset          string `json:"asset"`
	MaxHoursPerDay int    `json:"max_hours_per_day"`
	Current        bool   `json:"current"`
	Reached        bool   `json:"reached"`
}

type LevelView struct {
	ThresholdMs  int64  `json:"threshold_ms"`
	Asset        string `json:"asset"`
	Amount       int64  `json:"amount"`
	AmountCohost *int64 `json:"amount_cohost,omitempty"`
	Label        string `json:"label,omitempty"`
	Reached      bool   `json:"reached"`
	Paid         bool   `json:"paid"`
	// Skipped: below the resume level for this period (reset_to_level_no);
	// never pays, not owed.
	Skipped bool `json:"skipped,omitempty"`
	// HasRules: the level carries its own conditions / schedule / caps.
	HasRules bool `json:"has_rules,omitempty"`
}

type PendingView struct {
	ThresholdMs int64      `json:"threshold_ms"`
	Status      string     `json:"status"`
	Reason      string     `json:"reason,omitempty"`
	ReachedAt   time.Time  `json:"reached_at"`
	NextEvalAt  *time.Time `json:"next_eval_at,omitempty"`
	Deadline    *time.Time `json:"deadline,omitempty"`
}

func (s *Service) UserEligibility(ctx context.Context, userID int64, now time.Time) (Eligibility, error) {
	return s.UserEligibilityAs(ctx, userID, now, 0, 0)
}

// UserEligibilityAs presumes role/mode for a user who is not live (see EvaluateUserAs).
func (s *Service) UserEligibilityAs(ctx context.Context, userID int64, now time.Time, assumeRole, assumeMode int16) (Eligibility, error) {
	res, err := s.EvaluateUserAs(ctx, userID, SrcAPI, true, assumeRole, assumeMode)
	if err != nil {
		return Eligibility{}, err
	}
	out := Eligibility{Live: res.Live, Counting: res.Counting, Calendar: s.CalendarInfo(res.At), Campaigns: []CampaignStatus{}, Claimable: []ClaimableSummary{}}
	for _, c := range res.Campaigns {
		if c.Version == nil || !c.Version.campaignLive() {
			continue
		}
		out.Campaigns = append(out.Campaigns, s.campaignStatus(c, res.At))
	}
	sort.Slice(out.Campaigns, func(i, j int) bool { return out.Campaigns[i].CampaignID < out.Campaigns[j].CampaignID })
	out.Claimable, _ = s.ClaimableNow(ctx, userID, res.At)
	if out.Claimable == nil {
		out.Claimable = []ClaimableSummary{}
	}
	return out, nil
}

// UserProgress is the HUD read. For a live user it returns the stored
// snapshots — one primary-key probe per active campaign on reward_progress,
// written by the last evaluation — and does not re-evaluate on the hot
// path. A snapshot older than reward.progress_stale_sec, missing, or
// corrupt falls back to the dry-run (UserEligibilityAs) so the chip
// matches the dashboard while a coalesced dirty refresh is queued. A user
// who is not live (pre-live sheet) always dry-runs.
//
// The client advances verified_ms / remaining_ms locally from computed_at
// while `counting`; nothing time-only is a reason to re-evaluate.
func (s *Service) UserProgress(ctx context.Context, userID int64, now time.Time, assumeRole, assumeMode int16) (Eligibility, error) {
	open, live, err := s.st.LiveTimeOpenByUser(ctx, s.st.Pool(), userID)
	if err != nil || !live {
		if err == nil {
			s.m.ProgressSnapshotMiss.Add(1)
		}
		return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
	}
	cal := s.Calendar()
	type want struct {
		p   *Policy
		per Period
	}
	var (
		ids  []int64
		keys []string
		ws   []want
	)
	actives := s.set.ActiveCampaigns(now)
	// Per-host cycles key the snapshot row by the host's own week: one
	// primary-key read for the signup day, only when such a campaign exists.
	var created time.Time
	for _, cid := range actives {
		if p := s.set.Current(cid, now); p != nil && p.CyclePerHost {
			c, err := s.st.UserCreatedAt(ctx, userID)
			if err != nil {
				return Eligibility{}, err
			}
			created = c
			break
		}
	}
	for _, cid := range actives {
		p := s.set.Current(cid, now)
		if p == nil || !p.campaignLive() {
			continue
		}
		if p.PeriodKind == PeriodSession {
			// Session periods are keyed by the open seat; the dry-run knows it.
			s.m.ProgressSnapshotMiss.Add(1)
			return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
		}
		per := periodForPolicy(cal, p, now, created)
		ids, keys, ws = append(ids, cid), append(keys, per.Key), append(ws, want{p, per})
	}
	views, err := s.st.RewardProgressViews(ctx, userID, ids, keys)
	if err != nil {
		return Eligibility{}, err
	}
	byKey := make(map[int64]store.RewardProgressView, len(views))
	for _, v := range views {
		byKey[v.CampaignID] = v
	}
	stale := time.Duration(s.settings.Int(KeyProgressStaleSec, 900)) * time.Second
	deb := time.Duration(s.settings.Int(KeyDirtyDebounceMs, 2000)) * time.Millisecond
	end := open.LastSeenAt.Add(time.Duration(open.AllowanceMs) * time.Millisecond)
	out := Eligibility{Live: true, Counting: !end.Before(now), Calendar: s.CalendarInfo(now), Campaigns: make([]CampaignStatus, 0, len(ws)), Claimable: []ClaimableSummary{}}
	for _, w := range ws {
		v, ok := byKey[w.p.CampaignID]
		if !ok || len(v.View) <= 2 || v.LastEvaluatedAt == nil {
			// No snapshot yet (first pass after going live is in flight).
			s.m.ProgressSnapshotMiss.Add(1)
			_ = store.MarkRewardDirty(ctx, s.st.Pool(), userID, DirtyTime, deb)
			return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
		}
		// Stale projection must not disagree with the dashboard while a
		// refresh is in flight (role grant, policy flip, …). One dry-run
		// for the whole response — never mix fresh and stale campaigns.
		if now.Sub(*v.LastEvaluatedAt) > stale {
			s.m.ProgressSnapshotMiss.Add(1)
			_ = store.MarkRewardDirty(ctx, s.st.Pool(), userID, DirtyTime, deb)
			return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
		}
		// A new live seat after the snapshot was written (host ended 40m,
		// then came back): the stored remaining still reflects the prior
		// seat's start. Dry-run so closed time from earlier today is in
		// verified_ms / remaining_ms again — My Live already shows it.
		if open.StartedAt.After(*v.LastEvaluatedAt) {
			s.m.ProgressSnapshotMiss.Add(1)
			_ = store.MarkRewardDirty(ctx, s.st.Pool(), userID, DirtyTime, deb)
			return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
		}
		var cs CampaignStatus
		if err := json.Unmarshal(v.View, &cs); err != nil {
			s.m.ProgressSnapshotMiss.Add(1)
			return s.UserEligibilityAs(ctx, userID, now, assumeRole, assumeMode)
		}
		cs.Revision = v.Revision
		// Belt: older snapshots may still say eligible at a used-up
		// max_total; clamp without a re-eval so the chip never teases.
		clampCampaignCap(&cs)
		// Same belt for the daily cap: a snapshot written just before
		// today's last allowed reward landed may still say eligible. Only
		// meaningful while the snapshot's business day is still today —
		// yesterday's used-up count must not block a fresh day.
		clampDayCap(&cs, cal.DayOf(cs.ComputedAt) == cal.DayOf(now))
		out.Campaigns = append(out.Campaigns, cs)
	}
	s.m.ProgressSnapshotHit.Add(1)
	sort.Slice(out.Campaigns, func(i, j int) bool { return out.Campaigns[i].CampaignID < out.Campaigns[j].CampaignID })
	// Same claimable totals as the full path (one indexed read).
	out.Claimable, _ = s.ClaimableNow(ctx, userID, now)
	if out.Claimable == nil {
		out.Claimable = []ClaimableSummary{}
	}
	return out, nil
}

// clampCampaignCap forces a used-up period cap onto a stored CampaignStatus
// without re-evaluating. Cheap PK-path safety for snapshots written before
// applyVersionLimits existed.
func clampCampaignCap(cs *CampaignStatus) {
	if cs == nil || cs.MaxTotal <= 0 || cs.Count < cs.MaxTotal {
		return
	}
	if cs.Eligible {
		cs.Eligible = false
		cs.Reason = ReasonMaxTotal
	}
	cs.NextMs, cs.RemainingMs, cs.NextAmount = 0, 0, 0
	cs.NextAsset = ""
	cs.NextDueAt = nil
	// The stored display was worded before the clamp: regenerate it so a
	// stale snapshot never shows a "Next: …" tease the cap already refused.
	cs.Display = newCampaignDisplay(cs)
}

// clampDayCap is clampCampaignCap for the daily cap, applied only while the
// snapshot's business day is still the current one. Mirrors
// applyVersionLimits: the next amount/threshold stay (they resume tomorrow),
// only the eligibility and the due time go, so nothing ever counts down to a
// reward today's cap already refused.
func clampDayCap(cs *CampaignStatus, sameDay bool) {
	if cs == nil || !sameDay || cs.MaxPerDay <= 0 || cs.DayCount < cs.MaxPerDay {
		return
	}
	if cs.Eligible {
		cs.Eligible = false
		cs.Reason = ReasonMaxPerDay
	}
	cs.NextDueAt = nil
	// Same belt for the wording: the snapshot's status line may still tease
	// a payout today's cap already refused.
	cs.Display = newCampaignDisplay(cs)
}

// MemberFacingCampaigns drops campaigns this account's platform role cannot
// enter (USER_ROLE fail). The member app must not mix another role's
// campaign into "not eligible" noise. Admin Explain keeps the full list.
func MemberFacingCampaigns(in []CampaignStatus) []CampaignStatus {
	if len(in) == 0 {
		return in
	}
	out := make([]CampaignStatus, 0, len(in))
	for _, c := range in {
		if campaignUserRoleMismatch(c) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// campaignUserRoleMismatch: the account lacks the required platform role.
// LIVE_ROLE (host/cohost seat) is left alone — that is the live presumption,
// not a different campaign's audience.
func campaignUserRoleMismatch(c CampaignStatus) bool {
	if c.Reason == ReasonUserRole {
		return true
	}
	for _, leaf := range c.Conditions {
		if !leaf.Pass && leaf.Type == CondUserRole {
			return true
		}
	}
	return false
}

// LevelBrief is the roster / search column for one host on one campaign:
// the stored snapshot's headline numbers, no evaluation.
type LevelBrief struct {
	CampaignID     int64     `json:"campaign_id,string"`
	Campaign       string    `json:"campaign"`
	PeriodKey      string    `json:"period_key"`
	Eligible       bool      `json:"eligible"`
	Reason         string    `json:"reason,omitempty"`
	NextAmount     int64     `json:"next_amount"`
	NextAsset      string    `json:"next_asset,omitempty"`
	RemainingMs    int64     `json:"remaining_ms"`
	Count          int       `json:"rewards_in_period"`
	Ladder         *LadderStatus `json:"ladder,omitempty"`
	ComputedAt     time.Time `json:"computed_at"`
	Revision       int64     `json:"revision"`
	Stale          bool      `json:"stale,omitempty"`
	// VerifiedMs: the host's counted live time in this campaign's period, as
	// of the snapshot — so the roster shows how far along the person is.
	VerifiedMs int64 `json:"verified_ms"`
	// Roles: the live roles this campaign pays (host / cohost).
	Roles []string `json:"roles,omitempty"`
	// Conditions: the policy's condition checks (platform role, face
	// verification, gifts, …) with each one's pass state for this user, from
	// the stored snapshot — what "eligible / not eligible" is made of.
	Conditions []LeafState `json:"conditions,omitempty"`
}

// LevelBriefs reads the current-period snapshot of every active campaign
// for a list of users: one primary-key batch per campaign — or, for a
// per-host cycle, one batch per distinct cycle-start label among the page's
// users (at most 7 for a weekly cycle), after a single batched signup-day
// read. Users with no snapshot yet are simply absent.
func (s *Service) LevelBriefs(ctx context.Context, userIDs []int64, now time.Time) (map[int64][]LevelBrief, error) {
	out := make(map[int64][]LevelBrief, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	cal := s.Calendar()
	stale := time.Duration(s.settings.Int(KeyProgressStaleSec, 900)) * time.Second
	var createdAts map[int64]time.Time // lazy: only per-host cycles need it
	for _, cid := range s.set.ActiveCampaigns(now) {
		p := s.set.Current(cid, now)
		if p == nil || !p.campaignLive() || p.PeriodKind == PeriodSession {
			continue
		}
		// Group the page by period key: one group for a shared period,
		// one group per distinct host-week start for per-host cycles.
		groups := map[string][]int64{}
		perByKey := map[string]Period{}
		if p.CyclePerHost {
			if createdAts == nil {
				var err error
				if createdAts, err = s.st.UsersCreatedAt(ctx, userIDs); err != nil {
					return nil, err
				}
			}
			for _, uid := range userIDs {
				per := periodForPolicy(cal, p, now, createdAts[uid])
				groups[per.Key] = append(groups[per.Key], uid)
				perByKey[per.Key] = per
			}
		} else {
			per := periodForPolicy(cal, p, now, time.Time{})
			groups[per.Key] = userIDs
			perByKey[per.Key] = per
		}
		camp, _ := s.campaign(cid)
		for key, group := range groups {
			views, err := s.st.RewardProgressViewsForUsers(ctx, cid, key, group)
			if err != nil {
				return nil, err
			}
			for uid, v := range views {
				if len(v.View) <= 2 {
					continue
				}
				var cs CampaignStatus
				if json.Unmarshal(v.View, &cs) != nil {
					continue
				}
				b := LevelBrief{CampaignID: cid, Campaign: camp.Name, PeriodKey: key, Eligible: cs.Eligible, Reason: cs.Reason,
					NextAmount: cs.NextAmount, NextAsset: cs.NextAsset, RemainingMs: cs.RemainingMs, Count: cs.Count, Ladder: cs.Ladder,
					ComputedAt: cs.ComputedAt, Revision: v.Revision,
					VerifiedMs: cs.VerifiedMs, Roles: cs.Roles, Conditions: cs.Conditions}
				if v.LastEvaluatedAt != nil && now.Sub(*v.LastEvaluatedAt) > stale {
					b.Stale = true
				}
				out[uid] = append(out[uid], b)
			}
		}
	}
	return out, nil
}

// campaignStatus renders one evaluated campaign for the HUD, the pre-live
// sheet, the admin host page and the stored progress snapshot. Pure: every
// input is already in the CampaignView, so the snapshot written at
// evaluation time and the dry-run answer are the same function of the
// same numbers.
func (s *Service) campaignStatus(c CampaignView, at time.Time) CampaignStatus {
	cs := CampaignStatus{CampaignID: c.Campaign.ID, Campaign: c.Campaign.Name, PeriodKind: c.Period.Kind, PeriodKey: c.Period.Key,
		Eligible: c.Eligible, Reason: c.Reason, VerifiedMs: c.Verified.Ms, NextMs: c.NextMs, RemainingMs: c.RemainingMs,
		NextAmount: c.NextAmount, NextAsset: c.NextAsset, Count: c.Count, MaxTotal: c.MaxTotal,
		DayCount: c.DayCount, MaxPerDay: c.Version.MaxPerDay, ModeRule: c.Version.ModeRule,
		Delivery: c.Version.Delivery, Conditions: c.Trail, Roles: []string{}, Levels: []LevelView{}, Pending: []PendingView{},
		TodayMs: c.TodayMs, ComputedAt: at}
	if cs.Conditions == nil {
		cs.Conditions = []LeafState{}
	}
	if !c.NextDueAt.IsZero() {
		t := c.NextDueAt
		cs.NextDueAt = &t
	}
	for _, r := range c.Version.EligibleRoles {
		cs.Roles = append(cs.Roles, roleName(r))
	}
	consumed := c.Consumed
	if c.Version.RewardMode == RewardFixedLevels {
		for _, l := range c.Version.Levels {
			skipped := c.Floor > 0 && l.ThresholdMs <= c.Floor && consumed < l.ThresholdMs
			asset, amount, cohost := l.Asset, l.Amount, l.AmountCohost
			if c.Ladder != nil && c.Ladder.OK {
				// Milestone priced by the gift ladder: show the level the host holds now.
				asset, amount, cohost = c.Ladder.Tier.Asset, c.Ladder.Tier.Amount, c.Ladder.Tier.AmountCohost
			}
			cs.Levels = append(cs.Levels, LevelView{ThresholdMs: l.ThresholdMs, Asset: asset, Amount: amount, AmountCohost: cohost,
				Label: l.Label, Reached: c.Verified.Ms >= l.ThresholdMs, Paid: consumed >= l.ThresholdMs, Skipped: skipped,
				HasRules: c.Version.LevelCond(l.ThresholdMs) != nil || levelHasSchedule(l) || levelHasCaps(l) || l.RequiresPrevious})
		}
	} else {
		// Show the next repeating steps, priced at the current rate — but
		// never more than the limits still allow (max per day, max per
		// cycle, the tier's own daily hour cap). A policy paying at most 2
		// a day must preview 2, not promise a third that will be blocked.
		asset, amount, cohost := c.Version.RepeatAsset, c.Version.RepeatAmount, c.Version.RepeatAmountCohost
		steps := 3
		allow := func(allowed, used int) {
			if allowed <= 0 { // 0 = no cap
				return
			}
			left := allowed - used
			if left < 0 {
				left = 0
			}
			if left < steps {
				steps = left
			}
		}
		allow(c.Version.MaxPerDay, c.DayCount)
		allow(c.MaxTotal, c.Count)
		if c.Ladder != nil && c.Ladder.OK {
			asset, amount, cohost = c.Ladder.Tier.Asset, c.Ladder.Tier.Amount, c.Ladder.Tier.AmountCohost
			allow(c.Ladder.Tier.MaxHoursPerDay, c.DayCount)
		}
		start := consumed
		for i := 0; i < steps; i++ {
			th := c.Version.NextThreshold(start)
			if th == 0 {
				break
			}
			cs.Levels = append(cs.Levels, LevelView{ThresholdMs: th, Asset: asset, Amount: amount, AmountCohost: cohost, Reached: c.Verified.Ms >= th})
			start = th
		}
	}
	for _, p := range c.Pending {
		cs.Pending = append(cs.Pending, PendingView{ThresholdMs: p.ThresholdMs, Status: p.Status, Reason: p.ReasonCode,
			ReachedAt: p.FirstReachedAt, NextEvalAt: p.NextEvalAt, Deadline: p.QualificationDeadline})
	}
	if c.Ladder != nil {
		cs.Ladder = ladderStatus(c)
	}
	// Member-facing wording, rendered last so it reads the final numbers
	// (ladder, levels, limits) — one source for the API answer and the
	// stored snapshot alike.
	cs.Display = newCampaignDisplay(&cs)
	return cs
}

// ladderStatus folds the resolved tier into the display shape.
func ladderStatus(c CampaignView) *LadderStatus {
	tr := c.Ladder
	ls := &LadderStatus{ReceivedDiamonds: c.Received, HoursPaidToday: c.DayCount, TodayTotal: c.DayAmount, Unlocked: tr.OK,
		Milestone: c.Version.RewardMode == RewardFixedLevels,
		WeeklyOn:  c.Version.TiersWeeklyOn, NewHostOn: c.Version.TiersNewHostOn, Tiers: []TierView{}}
	if tr.OK {
		ls.TierKey, ls.TierName, ls.TierKind, ls.Asset = tr.Tier.Key, tr.Tier.Name, tr.Tier.Kind, tr.Tier.Asset
		ls.Rate = c.NextAmount
		ls.CapHoursToday = tr.Tier.MaxHoursPerDay
		ls.NewHost = tr.NewHost
		if tr.NewHost && c.AccountAge >= 0 {
			left := tr.Tier.NewHostDays - int(c.AccountAge.Hours()/24)
			if left < 0 {
				left = 0
			}
			ls.NewHostDaysLeft = left
		}
	}
	if tr.Next != nil {
		ls.NextTierName, ls.NextTierMin, ls.NextTierRate, ls.RemainingDiamonds = tr.Next.Name, tr.Next.MinReceived, tr.Next.Amount, tr.Remaining
	}
	for _, t := range c.Version.RateTiers() {
		ls.Tiers = append(ls.Tiers, TierView{Key: t.Key, Name: t.Name, Kind: t.Kind, MinReceived: t.MinReceived, NewHostDays: t.NewHostDays,
			Amount: t.Amount, AmountCohost: t.AmountCohost, Asset: t.Asset, MaxHoursPerDay: t.MaxHoursPerDay,
			Current: tr.OK && t.Key == tr.Tier.Key, Reached: t.Kind == TierWeekly && c.Received >= t.MinReceived})
	}
	return ls
}

// Explain is the admin debugger: the eligibility view plus raw snapshot
// numbers, progress hints, threshold rows and recent ledger of one user.
type Explain struct {
	Eligibility
	At         time.Time               `json:"at"`
	Snapshot   SnapshotView            `json:"snapshot"`
	Progress   []store.RewardProgress  `json:"progress"`
	Thresholds []store.RewardThreshold `json:"thresholds"`
	Recent     []LedgerView            `json:"recent"`
	// Sessions: one record per live session in the last 7 days — what it
	// counted for, and why not, per active campaign. Newest first.
	Sessions []SessionRecord `json:"sessions"`
}

// SessionRecord is the debugger's answer to "the host just ended a live:
// did that time count, and for which reward?".
type SessionRecord struct {
	Key        string            `json:"key"`
	RoomID     int64             `json:"room_id,string"`
	Role       string            `json:"role"`
	Mode       string            `json:"mode"` // audio | video | mixed
	Day        string            `json:"day"`
	Start      time.Time         `json:"start"`
	End        time.Time         `json:"end"`
	Open       bool              `json:"open"`
	Historical bool              `json:"historical"`
	LiveMs     int64             `json:"live_ms"`      // verified time as the ledger recorded it
	ResetMs    int64             `json:"reset_ms"`     // removed by an operator reset
	Campaigns  []SessionCampaign `json:"campaigns"`
}

// SessionCampaign: how one campaign saw this session.
type SessionCampaign struct {
	CampaignID int64   `json:"campaign_id,string"`
	Campaign   string  `json:"campaign"`
	PeriodKind string  `json:"period_kind"`
	Counts     bool    `json:"counts"`
	Why        string  `json:"why,omitempty"` // reason code when it does not count
	CountedMs  int64   `json:"counted_ms"`
	// Reached: levels this session alone completed — filled when the
	// campaign judges one session at a time (session period or single-session
	// time rule). For accumulating campaigns the session adds CountedMs to
	// the period total shown in the eligibility card.
	PerSession bool    `json:"per_session"`
	Reached    []int64 `json:"reached_ms"`
	NextMs     int64   `json:"next_threshold_ms"`
}

func (s *Service) sessionRecords(snap *TimeSnapshot, cal livetime.Calendar, at time.Time) []SessionRecord {
	type acc struct {
		rec    SessionRecord
		pieces []piece
		modes  map[int16]bool
	}
	byKey := map[string]*acc{}
	var order []string
	for _, p := range snap.Pieces {
		a, ok := byKey[p.SessionKey]
		if !ok {
			a = &acc{rec: SessionRecord{Key: p.SessionKey, RoomID: p.RoomID, Role: roleName(p.Role), Start: snap.SessionStart[p.SessionKey], End: snap.SessionEnd[p.SessionKey], Historical: p.Historical}, modes: map[int16]bool{}}
			a.rec.Day = cal.DayOf(a.rec.Start).String()
			byKey[p.SessionKey] = a
			order = append(order, p.SessionKey)
		}
		a.pieces = append(a.pieces, p)
		a.modes[p.Mode] = true
		a.rec.LiveMs += p.Ms
		a.rec.Open = a.rec.Open || p.Open
	}
	// Sessions wholly removed by a reset still deserve a row.
	for k := range snap.ResetBySession {
		if _, ok := byKey[k]; ok {
			continue
		}
		a := &acc{rec: SessionRecord{Key: k, Start: snap.SessionStart[k], End: snap.SessionEnd[k]}, modes: map[int16]bool{}}
		a.rec.Day = cal.DayOf(a.rec.Start).String()
		byKey[k] = a
		order = append(order, k)
	}
	active := s.set.ActiveCampaigns(at)
	out := make([]SessionRecord, 0, len(order))
	for _, k := range order {
		a := byKey[k]
		a.rec.ResetMs = snap.ResetBySession[k]
		switch {
		case len(a.modes) > 1:
			a.rec.Mode = "mixed"
		case a.modes[ModeAudio]:
			a.rec.Mode = "audio"
		case a.modes[ModeVideo]:
			a.rec.Mode = "video"
		}
		a.rec.Campaigns = make([]SessionCampaign, 0, len(active))
		for _, cid := range active {
			v := s.set.Current(cid, at)
			if v == nil {
				continue
			}
			sc := SessionCampaign{CampaignID: cid, Campaign: v.Campaign.Name, PeriodKind: v.PeriodKind,
				PerSession: v.PeriodKind == PeriodSession || v.TimeRequirement == TimeSingleSession}
			for _, p := range a.pieces {
				if qualifies(v, p) {
					sc.CountedMs += p.Ms
				}
			}
			switch {
			case sc.CountedMs > 0 && (v.TimeRequirement != TimeAccumulatedMinSes || v.MinSessionMs <= 0 || sc.CountedMs >= v.MinSessionMs):
				sc.Counts = true
			case len(a.pieces) == 0:
				sc.Why = "TIME_RESET"
			case a.pieces[0].Historical && !v.IncludeHistorical:
				sc.Why = ReasonHistoricalExcluded
			case !v.roleAllowed(a.pieces[0].Role):
				sc.Why = ReasonRoleNotAllowed
			case sc.CountedMs == 0:
				sc.Why = ReasonModeNotAllowed
			default:
				sc.Why = ReasonMinSessionNotMet
				sc.CountedMs = 0
			}
			if sc.Counts && sc.PerSession {
				sc.Reached = v.ReachedThresholds(0, sc.CountedMs)
				sc.NextMs = v.NextThreshold(sc.CountedMs)
			}
			if sc.Reached == nil {
				sc.Reached = []int64{}
			}
			a.rec.Campaigns = append(a.rec.Campaigns, sc)
		}
		out = append(out, a.rec)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.After(out[j].Start) })
	return out
}

type SnapshotView struct {
	Pieces     int               `json:"pieces"`
	Overlaps   int               `json:"overlap_clips"`
	ResetMs    int64             `json:"reset_ms"`      // time removed by operator resets in the last 7 days
	ResetCount int               `json:"reset_windows"` // active reset windows applied
	OpenRoom   int64             `json:"open_room,string"`
	OpenSince  *time.Time        `json:"open_since,omitempty"`
	OpenEnd    *time.Time        `json:"open_counted_until,omitempty"`
	Sessions   map[string]string `json:"sessions"` // key → "start → end"
}

func (s *Service) ExplainUser(ctx context.Context, userID int64, now time.Time) (Explain, error) {
	el, err := s.UserEligibility(ctx, userID, now)
	if err != nil {
		return Explain{}, err
	}
	cal := s.Calendar()
	at, _ := s.st.DBNow(ctx)
	ex := Explain{Eligibility: el, At: at}
	snap, err := buildSnapshot(ctx, s.st, cal, userID, cal.Start(cal.DayOf(at).AddDays(-7)), at, at, s.time.CountableSince(ctx))
	if err == nil {
		ex.Snapshot = SnapshotView{Pieces: len(snap.Pieces), Overlaps: snap.Overlaps, ResetMs: snap.ResetMs, ResetCount: len(snap.Resets), Sessions: map[string]string{}}
		if snap.Open != nil {
			ex.Snapshot.OpenRoom = snap.Open.RoomID
			st := snap.Open.StartedAt
			ex.Snapshot.OpenSince = &st
			oe := snap.OpenEnd
			ex.Snapshot.OpenEnd = &oe
		}
		for k, st := range snap.SessionStart {
			ex.Snapshot.Sessions[k] = local(cal, st) + " → " + local(cal, snap.SessionEnd[k])
		}
		ex.Sessions = s.sessionRecords(snap, cal, at)
	}
	if ex.Sessions == nil {
		ex.Sessions = []SessionRecord{}
	}
	if ex.Snapshot.Sessions == nil {
		ex.Snapshot.Sessions = map[string]string{}
	}
	ex.Progress, _ = s.st.RewardProgressForUser(ctx, userID)
	if ex.Progress == nil {
		ex.Progress = []store.RewardProgress{}
	}
	ex.Thresholds, _ = s.st.RewardThresholdsForUser(ctx, userID, at.AddDate(0, 0, -30), at, 200)
	if ex.Thresholds == nil {
		ex.Thresholds = []store.RewardThreshold{}
	}
	ex.Recent = []LedgerView{}
	rows, _ := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{UserID: userID, Limit: 50})
	for _, r := range rows {
		ex.Recent = append(ex.Recent, s.view(r))
	}
	return ex, nil
}

// Health is the dashboard's first screen.
type Health struct {
	Enabled     bool                   `json:"enabled"`
	Score       int                    `json:"score"` // 0..100
	Status      string                 `json:"status"`
	Counts      store.RewardHealthCounts `json:"counts_24h"`
	Findings    map[string]int         `json:"open_findings"`
	DirtyQueue  int                    `json:"dirty_backlog"`
	RepairQueue int                    `json:"repair_backlog"`
	StuckOutbox int                    `json:"stuck_outbox"`
	EventLagMs  int64                  `json:"event_lag_ms"`
	Scheduler   int                    `json:"scheduler_size"`
	Process     map[string]int64       `json:"process"`
	Campaigns   int                    `json:"active_campaigns"`
	Calendar    CalendarInfo           `json:"calendar"`
	Uptime      string                 `json:"uptime"`
}

func (s *Service) Health(ctx context.Context, now time.Time) (Health, error) {
	h := Health{Enabled: s.Enabled(), Calendar: s.CalendarInfo(now), Uptime: time.Since(s.startedAt).Truncate(time.Second).String()}
	var err error
	h.Counts, err = s.st.RewardHealthCounts(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return h, err
	}
	h.Findings, _ = s.st.OpenRewardFindingCounts(ctx)
	h.DirtyQueue, _ = s.st.RewardDirtyBacklog(ctx)
	h.RepairQueue, _ = s.st.RewardRepairBacklog(ctx)
	h.StuckOutbox, _ = s.st.StuckRewardOutbox(ctx)
	h.EventLagMs = s.m.LastEventLagMs.Load()
	h.Scheduler = s.sched.size()
	h.Campaigns = len(s.set.ActiveCampaigns(now))
	h.Process = map[string]int64{
		"evaluations": s.m.Evaluations.Load(), "eval_errors": s.m.EvalErrors.Load(), "issued": s.m.Issued.Load(),
		"blocked": s.m.Blocked.Load(), "reached": s.m.Reached.Load(), "duplicates_prevented": s.m.Duplicates.Load(),
		"hints_dropped": s.m.HintsDropped.Load(), "sweeper_runs": s.m.SweeperRuns.Load(), "sweeper_due": s.m.SweeperDue.Load(),
		"events_seen": s.m.EventsSeen.Load(), "events_failed": s.m.EventsFail.Load(), "late_issues": s.m.LateIssues.Load(),
		"worst_issue_delay_ms": s.m.WorstIssueDelayMs.Load(), "outbox_sent": s.m.OutboxSent.Load(), "outbox_failed": s.m.OutboxFail.Load(),
		"repairs": s.m.Repairs.Load(), "last_sweep_ms": s.m.LastSweepMs.Load(),
	}
	// Score: start at 100, subtract for the things a user would feel.
	score := 100
	for kind, n := range h.Findings {
		switch kind {
		case FindTimePassNoThreshold, FindEligibleNotIssued, FindLedgerNoWallet:
			score -= min(40, n*5)
		default:
			score -= min(10, n)
		}
	}
	if h.Counts.IssueDelayP95Ms > WorstCaseSLAms {
		score -= 20
	} else if h.Counts.IssueDelayP95Ms > RealtimeSLAms {
		score -= 5
	}
	if h.EventLagMs > 120_000 {
		score -= 10
	}
	if h.StuckOutbox > 0 {
		score -= 5
	}
	if h.RepairQueue > 100 {
		score -= 10
	}
	if score < 0 {
		score = 0
	}
	h.Score = score
	switch {
	case !h.Enabled:
		h.Status = "disabled"
	case score >= 90:
		h.Status = "healthy"
	case score >= 60:
		h.Status = "degraded"
	default:
		h.Status = "unhealthy"
	}
	return h, nil
}

// PlatformDaily is the admin Daily / Weekly / Monthly table: per business
// day (or bucket) the issued amounts per asset beside platform live time.
type PlatformBucket struct {
	Key      string           `json:"key"` // day / week start / month
	Label    string           `json:"label"`
	Earned   map[string]int64 `json:"earned"`
	Issued   map[string]int64 `json:"issued"`
	Claimed  map[string]int64 `json:"claimed"`
	Reversed map[string]int64 `json:"reversed"`
	Count    int              `json:"count"`
	Users    int              `json:"users"`
	Reached  int              `json:"thresholds_reached"`
	Blocked  int              `json:"blocked"`
}

func (s *Service) PlatformStats(ctx context.Context, now time.Time, bucket string, from, to string, campaignID int64) ([]PlatformBucket, error) {
	cal := s.Calendar()
	f, t, _ := rangeFor(cal, now, "custom", from, to, 400) // admin: not bounded by the user history limit
	if from == "" || to == "" {
		today := cal.DayOf(now)
		switch bucket {
		case "week":
			f, t = today.AddDays(-7*12), today
		case "month":
			f, t = livetime.MonthOf(today.AddDays(-365)), today
		default:
			f, t = today.AddDays(-30), today
		}
	}
	rows, err := s.st.RewardPlatformDailyBetween(ctx, f.Date(), t.Date(), campaignID)
	if err != nil {
		return nil, err
	}
	by := map[string]*PlatformBucket{}
	var order []string
	for _, r := range rows {
		d := livetime.DayFromDate(r.Day)
		var key, label string
		switch bucket {
		case "week":
			w := cal.WeekOf(d)
			key, label = w.String(), "Week of "+w.Date().Format("02 Jan")
		case "month":
			m := livetime.MonthOf(d)
			key, label = m.String()[:7], m.Date().Format("January 2006")
		default:
			key, label = d.String(), dayLabel(cal, d, cal.DayOf(now))
		}
		b := by[key]
		if b == nil {
			b = &PlatformBucket{Key: key, Label: label, Earned: map[string]int64{}, Issued: map[string]int64{}, Claimed: map[string]int64{}, Reversed: map[string]int64{}}
			by[key] = b
			order = append(order, key)
		}
		b.Earned[r.Asset] += r.Earned
		b.Issued[r.Asset] += r.Issued
		b.Claimed[r.Asset] += r.Claimed
		b.Reversed[r.Asset] += r.Reversed
		b.Count += r.Count
		b.Users += r.Users
		b.Reached += r.Reached
		b.Blocked += r.Blocked
	}
	out := make([]PlatformBucket, 0, len(order))
	for _, k := range order {
		out = append(out, *by[k])
	}
	return out, nil
}
