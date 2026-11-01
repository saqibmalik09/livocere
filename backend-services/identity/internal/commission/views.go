package commission

import (
	"context"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// HostView is one downline member in the live current-period list: what
// they earned so far, the level that puts the beneficiary in for them, and
// only the next level floor the progress bar climbs to.
type HostView struct {
	UserID             int64  `json:"user_id,string"`
	Username           string `json:"username"`
	FullName           string `json:"full_name"`
	AvatarURL          string `json:"avatar_url,omitempty"`
	Diamonds           int64  `json:"diamonds"` // campaign-period sending (level / remaining / commission)
	RateBps            int    `json:"rate_bps"`
	CommissionDiamonds int64  `json:"commission_diamonds"`
	Level              int    `json:"level"`          // 1-based; 0 = below the first level
	CurrentMin         int64  `json:"current_min"`    // floor of the current level
	NextTierMin        int64  `json:"next_tier_min"`  // 0 = top level reached (or none)
	Remaining          int64  `json:"remaining"`      // diamonds still needed for the next level only
	RangeDiamonds      int64  `json:"range_diamonds"` // sending in the requested window; equals diamonds for period
}

// HostsPage is GET /v1/me/commission/hosts. `hosts` keeps the old shape;
// the other fields are additive totals for the Team sending header.
type HostsPage struct {
	Hosts            []HostView `json:"hosts"`
	Bucket           string     `json:"bucket,omitempty"`
	From             string     `json:"from,omitempty"`
	To               string     `json:"to,omitempty"`
	TeamDiamonds     int64      `json:"team_diamonds"`     // sum of range_diamonds (visible window)
	PeriodDiamonds   int64      `json:"period_diamonds"`   // campaign-period team sending
	EstimateDiamonds int64      `json:"estimate_diamonds"` // campaign-period commission (per-host rates)
	HostCount        int        `json:"host_count,omitempty"`
}

// LevelStat is one campaign level as the earner sees it: the band, the rate,
// and how many of their downline sit in it this period. Counts come from the
// same totals as Estimate — never recomputed on the phone.
type LevelStat struct {
	Level              int   `json:"level"`
	MinDiamonds        int64 `json:"min_diamonds"`
	MaxDiamonds        int64 `json:"max_diamonds"`
	RateBps            int   `json:"rate_bps"`
	Hosts              int   `json:"hosts"`
	Diamonds           int64 `json:"diamonds"`
	CommissionDiamonds int64 `json:"commission_diamonds"`
}

// ClaimableView is one open claim the app offers.
type ClaimableView struct {
	PeriodID  int64      `json:"period_id,string"`
	PeriodKey string     `json:"period_key"`
	Label     string     `json:"label"`
	Amount    int64      `json:"amount"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// ProgramView is one commission program as the app shows it: live progress
// for the running period plus everything waiting to be claimed.
type ProgramView struct {
	ProgramID     int64                  `json:"program_id,string"`
	Label         string                 `json:"label"`
	PeriodKind    string                 `json:"period_kind"`
	PeriodKey     string                 `json:"period_key"`
	PeriodEndsAt  time.Time              `json:"period_ends_at"`
	ClaimRequired bool                   `json:"claim_required"`
	AutoClaimDay  int16                  `json:"auto_claim_day,omitempty"`
	Source        string                 `json:"source,omitempty"`
	MaxDepth      int16                  `json:"max_depth,omitempty"`
	Tiers         []store.CommissionTier `json:"tiers"`
	Levels        []LevelStat            `json:"levels"`
	BaseDiamonds  int64                  `json:"base_diamonds"`     // downline earned so far this period
	Estimate      int64                  `json:"estimate_diamonds"` // commission at today's totals (own total out)
	HostCount     int                    `json:"host_count"`
	// CurrentLevel is the earner's displayed standing from TEAM TOTAL
	// (base_diamonds) against the campaign bands. Payment stays per-host
	// (HostView.rate_bps); this is the one progress card, not a second policy.
	CurrentLevel   int             `json:"current_level"`
	CurrentMin     int64           `json:"current_min"`
	NextTierMin    int64           `json:"next_tier_min"`
	Remaining      int64           `json:"remaining"`
	CurrentRateBps int             `json:"current_rate_bps"`
	TopHosts       []HostView      `json:"top_hosts"`
	Claimables     []ClaimableView `json:"claimables"`
	ClaimableSum   int64           `json:"claimable_sum"`
}

// Overview is GET /v1/me/commission: one section per program the user's
// live roles qualify for, plus lifetime totals. Programs empty = the app
// hides the drawer row.
type Overview struct {
	Programs     []ProgramView `json:"programs"`
	TotalClaimed int64         `json:"total_claimed"`
}

// UserOverview assembles the app's commission page.
func (s *Service) UserOverview(ctx context.Context, userID int64) (Overview, error) {
	programs, err := s.matchedPrograms(ctx, userID)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Programs: make([]ProgramView, 0, len(programs))}
	if len(programs) == 0 {
		return out, nil
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return Overview{}, err
	}
	today := s.Calendar().DayOf(now)
	claimables, err := s.st.ListCommissionPeriods(ctx, store.CommissionPeriodQuery{
		UserID: userID, Status: "claimable", Limit: 100,
	})
	if err != nil {
		return Overview{}, err
	}
	for _, p := range programs {
		view, err := s.programView(ctx, p, userID, today, now, claimables)
		if err != nil {
			// A totals read must not hide a campaign the user's roles already
			// qualified for: empty programs is how the app hides the entry.
			logErr("program view", err)
			cur := s.currentPeriod(p.PeriodKind, today)
			view = ProgramView{
				ProgramID: p.ID, Label: p.Label, PeriodKind: p.PeriodKind, PeriodKey: cur.Key,
				PeriodEndsAt:  s.Calendar().End(s.currentPeriodEnd(p.PeriodKind, today)),
				ClaimRequired: p.ClaimRequired, AutoClaimDay: p.AutoClaimDay,
				Source: p.Source, MaxDepth: p.MaxDepth, Tiers: p.Tiers, Levels: levelStats(p.Tiers),
				Claimables: []ClaimableView{}, TopHosts: []HostView{},
			}
			applyTeamStanding(&view, p.Tiers)
		}
		out.Programs = append(out.Programs, view)
	}
	out.TotalClaimed, err = s.st.CommissionClaimedTotal(ctx, userID)
	return out, err
}

// programAdmits is whether any one of the user's live role ids sits in the
// program's who-earns set. Extra roles the user holds do not hide it; the
// sets need not be equal.
func programAdmits(programRoleIDs, userRoleIDs []int16) bool {
	if len(programRoleIDs) == 0 || len(userRoleIDs) == 0 {
		return false
	}
	mine := make(map[int16]struct{}, len(userRoleIDs))
	for _, id := range userRoleIDs {
		if id != 0 {
			mine[id] = struct{}{}
		}
	}
	for _, id := range programRoleIDs {
		if _, ok := mine[id]; ok {
			return true
		}
	}
	return false
}

// matchedPrograms returns the enabled programs whose who-earns role ids
// intersect the user's live roles (any one overlapping id is enough).
func (s *Service) matchedPrograms(ctx context.Context, userID int64) ([]store.CommissionProgram, error) {
	roleIDs, err := s.st.UserCommissionRoleIDs(ctx, userID)
	if err != nil || len(roleIDs) == 0 {
		return nil, err
	}
	programs, err := s.st.ListCommissionPrograms(ctx, false)
	if err != nil {
		return nil, err
	}
	out := programs[:0]
	for _, p := range programs {
		if !p.Enabled || !programAdmits(p.RoleIDs, roleIDs) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// matchedProgram is the enabled program `programID` only when the user's
// live roles qualify. Anyone else, or a disabled/unknown id, is not found
// so a guessed id never leaks another campaign's numbers.
func (s *Service) matchedProgram(ctx context.Context, userID, programID int64) (store.CommissionProgram, error) {
	if programID < 1 {
		return store.CommissionProgram{}, store.ErrNotFound
	}
	programs, err := s.matchedPrograms(ctx, userID)
	if err != nil {
		return store.CommissionProgram{}, err
	}
	for _, p := range programs {
		if p.ID == programID {
			return p, nil
		}
	}
	return store.CommissionProgram{}, store.ErrNotFound
}

func hostFromTotal(h store.CommissionHostTotal, tiers []store.CommissionTier) HostView {
	bps := rateFor(tiers, h.Diamonds)
	lv := levelOf(tiers, h.Diamonds)
	return HostView{
		UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
		Diamonds: h.Diamonds, RateBps: bps, CommissionDiamonds: commissionOf(h.Diamonds, bps),
		Level: lv.No, CurrentMin: lv.CurrentMin, NextTierMin: lv.NextMin, Remaining: lv.Remaining,
		RangeDiamonds: h.Diamonds,
	}
}

func hostFromPeriod(h store.CommissionPeriodHost, tiers []store.CommissionTier) HostView {
	lv := levelOf(tiers, h.Diamonds)
	return HostView{
		UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
		Diamonds: h.Diamonds, RateBps: h.RateBps, CommissionDiamonds: h.CommissionDiamonds,
		Level: lv.No, CurrentMin: lv.CurrentMin, NextTierMin: lv.NextMin, Remaining: lv.Remaining,
		RangeDiamonds: h.Diamonds,
	}
}

// applyTeamStanding fills the one progress card from TEAM TOTAL sending.
// Rates stay per-host; this is display-only so the earner sees one climb.
func applyTeamStanding(view *ProgramView, tiers []store.CommissionTier) {
	lv := levelOf(tiers, view.BaseDiamonds)
	view.CurrentLevel = lv.No
	view.CurrentMin = lv.CurrentMin
	view.NextTierMin = lv.NextMin
	view.Remaining = lv.Remaining
	view.CurrentRateBps = rateFor(tiers, view.BaseDiamonds)
}

func levelStats(tiers []store.CommissionTier) []LevelStat {
	out := make([]LevelStat, len(tiers))
	for i, t := range tiers {
		out[i] = LevelStat{
			Level: i + 1, MinDiamonds: t.MinDiamonds, MaxDiamonds: t.MaxDiamonds, RateBps: t.RateBps,
		}
	}
	return out
}

func (s *Service) programView(ctx context.Context, p store.CommissionProgram, userID int64, today livetime.Day, now time.Time, claimables []store.CommissionPeriod) (ProgramView, error) {
	cur := s.currentPeriod(p.PeriodKind, today)
	view := ProgramView{
		ProgramID: p.ID, Label: p.Label, PeriodKind: p.PeriodKind, PeriodKey: cur.Key,
		PeriodEndsAt:  s.Calendar().End(s.currentPeriodEnd(p.PeriodKind, today)),
		ClaimRequired: p.ClaimRequired, AutoClaimDay: p.AutoClaimDay,
		Source: p.Source, MaxDepth: p.MaxDepth, Tiers: p.Tiers, Levels: levelStats(p.Tiers),
		Claimables: []ClaimableView{}, TopHosts: []HostView{},
	}
	totals, err := s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, cur.From.String(), cur.To.String(), p.Source)
	if err != nil {
		return ProgramView{}, err
	}
	for _, h := range totals {
		row := hostFromTotal(h, p.Tiers)
		view.BaseDiamonds += row.Diamonds
		view.Estimate += row.CommissionDiamonds
		view.HostCount++
		if row.Level >= 1 && row.Level <= len(view.Levels) {
			i := row.Level - 1
			view.Levels[i].Hosts++
			view.Levels[i].Diamonds += row.Diamonds
			view.Levels[i].CommissionDiamonds += row.CommissionDiamonds
		}
		if len(view.TopHosts) < 20 {
			view.TopHosts = append(view.TopHosts, row)
		}
	}
	for _, c := range claimables {
		if c.ProgramID != p.ID || (c.ExpiresAt != nil && !c.ExpiresAt.After(now)) {
			continue
		}
		view.Claimables = append(view.Claimables, ClaimableView{
			PeriodID: c.ID, PeriodKey: c.PeriodKey, Label: c.Label, Amount: c.CommissionDiamonds, ExpiresAt: c.ExpiresAt,
		})
		view.ClaimableSum += c.CommissionDiamonds
	}
	applyTeamStanding(&view, p.Tiers)
	return view, nil
}

// Hosts answers the Team sending screen. periodID 0 = the running period
// (live numbers); otherwise the immutable snapshot of that finalized period.
// bucket day|week|month|period (default period) changes range_diamonds only;
// level / remaining / commission stay on the campaign period so monthly
// bands are never applied to a day's total.
func (s *Service) Hosts(ctx context.Context, userID, programID, periodID int64, bucket string) (HostsPage, error) {
	if periodID > 0 {
		return s.hostsSnapshot(ctx, userID, periodID)
	}
	p, err := s.matchedProgram(ctx, userID, programID)
	if err != nil {
		return HostsPage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return HostsPage{}, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	periodFrom, periodTo, _ := hostRangeWindow(cal, today, "period", p.PeriodKind)
	rangeFrom, rangeTo, bucketName := hostRangeWindow(cal, today, bucket, p.PeriodKind)
	periodTotals, err := s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, periodFrom.String(), periodTo.String(), p.Source)
	if err != nil {
		return HostsPage{}, err
	}
	window := periodTotals
	if rangeFrom != periodFrom || rangeTo != periodTo {
		window, err = s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, rangeFrom.String(), rangeTo.String(), p.Source)
		if err != nil {
			return HostsPage{}, err
		}
	}
	return assembleHostsPage(periodTotals, window, p.Tiers, bucketName, rangeFrom.String(), rangeTo.String()), nil
}

func (s *Service) hostsSnapshot(ctx context.Context, userID, periodID int64) (HostsPage, error) {
	row, err := s.st.GetCommissionPeriod(ctx, periodID)
	if err != nil {
		return HostsPage{}, err
	}
	if row.UserID != userID {
		return HostsPage{}, store.ErrNotFound
	}
	hosts, err := s.st.CommissionPeriodHosts(ctx, periodID)
	if err != nil {
		return HostsPage{}, err
	}
	var tiers []store.CommissionTier
	if p, err := s.st.GetCommissionProgram(ctx, row.ProgramID); err == nil {
		tiers = p.Tiers
	}
	out := make([]HostView, 0, len(hosts))
	var team, est int64
	for _, h := range hosts {
		row := hostFromPeriod(h, tiers)
		out = append(out, row)
		team += row.RangeDiamonds
		est += row.CommissionDiamonds
	}
	return HostsPage{
		Hosts: out, Bucket: "period",
		TeamDiamonds: team, PeriodDiamonds: team, EstimateDiamonds: est, HostCount: len(out),
	}, nil
}

func assembleHostsPage(period, window []store.CommissionHostTotal, tiers []store.CommissionTier, bucket, from, to string) HostsPage {
	byID := make(map[int64]HostView, len(period))
	var periodDiamonds, estimate int64
	for _, h := range period {
		row := hostFromTotal(h, tiers)
		byID[h.HostUserID] = row
		periodDiamonds += row.Diamonds
		estimate += row.CommissionDiamonds
	}
	out := make([]HostView, 0, len(window))
	var team int64
	for _, h := range window {
		row, ok := byID[h.HostUserID]
		if !ok {
			row = hostFromTotal(store.CommissionHostTotal{
				HostUserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
			}, tiers)
		}
		row.RangeDiamonds = h.Diamonds
		team += row.RangeDiamonds
		out = append(out, row)
	}
	return HostsPage{
		Hosts: out, Bucket: bucket, From: from, To: to,
		TeamDiamonds: team, PeriodDiamonds: periodDiamonds, EstimateDiamonds: estimate, HostCount: len(out),
	}
}

// History pages the user's finalized periods, newest first.
func (s *Service) History(ctx context.Context, userID, programID, beforeID int64, limit int) ([]store.CommissionPeriod, error) {
	return s.st.ListCommissionPeriods(ctx, store.CommissionPeriodQuery{
		UserID: userID, ProgramID: programID, BeforeID: beforeID, Limit: limit,
	})
}

// SeriesPoint is one bucket of the daily/weekly/monthly earnings chart —
// the downline base diamonds the commission grows from.
type SeriesPoint struct {
	Key      string `json:"key"` // bucket's first business day (YYYY-MM-DD)
	Diamonds int64  `json:"diamonds"`
}

// Series buckets the user's downline received diamonds for the app chart.
// bucket: day | week | month; n capped so a request stays bounded.
func (s *Service) Series(ctx context.Context, userID, programID int64, bucket string, n int) ([]SeriesPoint, error) {
	if n <= 0 {
		n = 30
	}
	days := n
	switch bucket {
	case "week":
		if n > 26 {
			n = 26
		}
		days = n * 7
	case "month":
		if n > 12 {
			n = 12
		}
		days = n * 31
	default:
		bucket = "day"
		if n > 90 {
			n = 90
		}
		days = n
	}
	p, err := s.matchedProgram(ctx, userID, programID)
	if err != nil {
		return nil, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return nil, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	from := today.AddDays(-(days - 1))
	rows, err := s.st.CommissionDailyBase(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, from.String(), today.String(), p.Source)
	if err != nil {
		return nil, err
	}
	byDay := make(map[string]int64, len(rows))
	for _, r := range rows {
		byDay[r.Day] = r.Diamonds
	}
	out := make([]SeriesPoint, 0, n)
	switch bucket {
	case "day":
		for d := today.AddDays(-(n - 1)); !today.Before(d); d = d.Next() {
			out = append(out, SeriesPoint{Key: d.String(), Diamonds: byDay[d.String()]})
		}
	case "week":
		start := cal.WeekOf(today).AddDays(-7 * (n - 1))
		for i := 0; i < n; i++ {
			w := start.AddDays(7 * i)
			var sum int64
			for j := 0; j < 7; j++ {
				sum += byDay[w.AddDays(j).String()]
			}
			out = append(out, SeriesPoint{Key: w.String(), Diamonds: sum})
		}
	case "month":
		m := livetime.MonthOf(today)
		starts := make([]livetime.Day, 0, n)
		for i := 0; i < n; i++ {
			starts = append(starts, m)
			m = livetime.MonthOf(m.Prev())
		}
		for i := len(starts) - 1; i >= 0; i-- {
			ms := starts[i]
			end := livetime.NextMonth(ms).Prev()
			var sum int64
			for d := ms; !end.Before(d); d = d.Next() {
				sum += byDay[d.String()]
			}
			out = append(out, SeriesPoint{Key: ms.String(), Diamonds: sum})
		}
	}
	return out, nil
}
