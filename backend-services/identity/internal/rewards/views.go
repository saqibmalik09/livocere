package rewards

import (
	"context"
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
	Day            string     `json:"day"`
	PeriodKind     string     `json:"period_kind"`
	PeriodKey      string     `json:"period_key"`
	Role           string     `json:"role"`
	ModeRule       string     `json:"mode_rule"`
	RequiredMs     int64      `json:"required_ms"`
	VerifiedMs     int64      `json:"verified_ms"`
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
	if v := s.set.Version(l.VersionID); v != nil {
		verNo = v.VersionNo
	}
	out := LedgerView{
		ID: l.ID, Kind: l.EntryKind, CampaignID: l.CampaignID, Campaign: camp.Name, VersionNo: verNo, UserID: l.UserID,
		Day: livetime.DayFromDate(l.RewardDay).String(), PeriodKind: l.PeriodKind, PeriodKey: l.PeriodKey,
		Role: roleName(l.Role), ModeRule: l.Mode, RequiredMs: l.RequiredMs, VerifiedMs: l.VerifiedMs, Asset: l.Asset, Amount: l.Amount,
		Status: userStatus(l.Status), Delivery: l.Delivery, Source: l.Source, ReachedAt: l.ThresholdReachedAt, EvaluatedAt: l.EvaluatedAt,
		EarnedAt: l.EarnedAt, IssuedAt: l.IssuedAt, ClaimableFrom: l.ClaimableFrom, ClaimableUntil: l.ClaimableUntil, ClaimedAt: l.ClaimedAt,
		BalanceBefore: l.BalanceBefore, BalanceAfter: l.BalanceAfter, WalletRef: l.WalletEntryRef, Note: l.Note,
		Message: Render(cal, l, camp.Name),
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

// rangeFor maps a range word to business days [from, to].
func rangeFor(cal livetime.Calendar, now time.Time, rng string, from, to string) (livetime.Day, livetime.Day, string) {
	today := cal.DayOf(now)
	switch rng {
	case "week":
		w := cal.WeekOf(today)
		return w, today, "week"
	case "month":
		return livetime.MonthOf(today), today, "month"
	case "all":
		return today.AddDays(-365), today, "all"
	case "custom":
		f, err1 := livetime.ParseDay(from)
		t, err2 := livetime.ParseDay(to)
		if err1 == nil && err2 == nil && !t.Before(f) && t.AddDays(-366).Before(f) {
			return f, t, "custom"
		}
		return today, today, "today"
	}
	return today, today, "today"
}

// UserSummary builds the header + per-day rows for one range.
func (s *Service) UserSummary(ctx context.Context, userID int64, now time.Time, rng, from, to string) (Summary, error) {
	cal := s.Calendar()
	f, t, label := rangeFor(cal, now, rng, from, to)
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
	// Today's open session is not yet in live_time_daily; add the running total.
	if un, err := s.time.UserNow(ctx, userID, now); err == nil && un.Live {
		liveBy[today] += un.RunningMs + un.Pending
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
		if g := groups[today.String()]; g != nil {
			if un, err := s.time.UserNow(ctx, userID, now); err == nil && un.Live {
				g.LiveMs += un.RunningMs + un.Pending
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
	Levels      []LevelView `json:"levels"`
	Roles       []string    `json:"roles"`
	ModeRule    string      `json:"mode_rule"`
	Delivery    string      `json:"delivery"`
	Conditions  []LeafState   `json:"conditions"`
	Pending     []PendingView `json:"pending"`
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
	paid := map[int64]map[string]int64{}
	for _, c := range res.Campaigns {
		if c.Version == nil || !c.Version.campaignLive() {
			continue
		}
		cs := CampaignStatus{CampaignID: c.Campaign.ID, Campaign: c.Campaign.Name, PeriodKind: c.Period.Kind, PeriodKey: c.Period.Key,
			Eligible: c.Eligible, Reason: c.Reason, VerifiedMs: c.Verified.Ms, NextMs: c.NextMs, RemainingMs: c.RemainingMs,
			NextAmount: c.NextAmount, NextAsset: c.NextAsset, Count: c.Count, MaxTotal: c.MaxTotal, ModeRule: c.Version.ModeRule,
			Delivery: c.Version.Delivery, Conditions: c.Trail, Roles: []string{}, Levels: []LevelView{}, Pending: []PendingView{}}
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
		if paid[c.Campaign.ID] == nil {
			paid[c.Campaign.ID] = map[string]int64{}
		}
		consumed, _ := s.st.ConsumedMaxThreshold(ctx, s.st.Pool(), c.Campaign.ID, userID, c.Period.Key)
		if c.Version.RewardMode == RewardFixedLevels {
			for _, l := range c.Version.Levels {
				skipped := c.Floor > 0 && l.ThresholdMs <= c.Floor && consumed < l.ThresholdMs
				cs.Levels = append(cs.Levels, LevelView{ThresholdMs: l.ThresholdMs, Asset: l.Asset, Amount: l.Amount, AmountCohost: l.AmountCohost,
					Label: l.Label, Reached: c.Verified.Ms >= l.ThresholdMs, Paid: consumed >= l.ThresholdMs, Skipped: skipped,
					HasRules: c.Version.LevelCond(l.ThresholdMs) != nil || levelHasSchedule(l) || levelHasCaps(l) || l.RequiresPrevious})
			}
		} else {
			// Show the next three repeating steps.
			start := consumed
			for i := 0; i < 3; i++ {
				th := c.Version.NextThreshold(start)
				if th == 0 {
					break
				}
				cs.Levels = append(cs.Levels, LevelView{ThresholdMs: th, Asset: c.Version.RepeatAsset, Amount: c.Version.RepeatAmount,
					AmountCohost: c.Version.RepeatAmountCohost, Reached: c.Verified.Ms >= th})
				start = th
			}
		}
		for _, p := range c.Pending {
			cs.Pending = append(cs.Pending, PendingView{ThresholdMs: p.ThresholdMs, Status: p.Status, Reason: p.ReasonCode,
				ReachedAt: p.FirstReachedAt, NextEvalAt: p.NextEvalAt, Deadline: p.QualificationDeadline})
		}
		out.Campaigns = append(out.Campaigns, cs)
	}
	sort.Slice(out.Campaigns, func(i, j int) bool { return out.Campaigns[i].CampaignID < out.Campaigns[j].CampaignID })
	out.Claimable, _ = s.ClaimableNow(ctx, userID, res.At)
	if out.Claimable == nil {
		out.Claimable = []ClaimableSummary{}
	}
	return out, nil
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
	snap, err := buildSnapshot(ctx, s.st, cal, userID, cal.Start(cal.DayOf(at).AddDays(-7)), at, at)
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
	f, t, _ := rangeFor(cal, now, "custom", from, to)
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
