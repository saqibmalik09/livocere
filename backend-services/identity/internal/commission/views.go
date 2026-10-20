package commission

import (
	"context"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// HostView is one downline member in the live current-period list: what
// they earned so far, the tier that puts the beneficiary in for them, and
// the next tier floor the progress bar climbs to.
type HostView struct {
	UserID             int64  `json:"user_id,string"`
	Username           string `json:"username"`
	FullName           string `json:"full_name"`
	AvatarURL          string `json:"avatar_url,omitempty"`
	Diamonds           int64  `json:"diamonds"`
	RateBps            int    `json:"rate_bps"`
	CommissionDiamonds int64  `json:"commission_diamonds"`
	NextTierMin        int64  `json:"next_tier_min"` // 0 = top tier reached (or none)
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
	Tiers         []store.CommissionTier `json:"tiers"`
	BaseDiamonds  int64                  `json:"base_diamonds"`     // downline earned so far this period
	Estimate      int64                  `json:"estimate_diamonds"` // commission at today's totals
	HostCount     int                    `json:"host_count"`
	TopHosts      []HostView             `json:"top_hosts"`
	Claimables    []ClaimableView        `json:"claimables"`
	ClaimableSum  int64                  `json:"claimable_sum"`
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
			return Overview{}, err
		}
		out.Programs = append(out.Programs, view)
	}
	out.TotalClaimed, err = s.st.CommissionClaimedTotal(ctx, userID)
	return out, err
}

// matchedPrograms returns the enabled programs whose role set intersects
// the user's live roles.
func (s *Service) matchedPrograms(ctx context.Context, userID int64) ([]store.CommissionProgram, error) {
	roleIDs, err := s.st.UserCommissionRoleIDs(ctx, userID)
	if err != nil || len(roleIDs) == 0 {
		return nil, err
	}
	mine := make(map[int16]bool, len(roleIDs))
	for _, id := range roleIDs {
		mine[id] = true
	}
	programs, err := s.st.ListCommissionPrograms(ctx, false)
	if err != nil {
		return nil, err
	}
	out := programs[:0]
	for _, p := range programs {
		if !p.Enabled {
			continue
		}
		for _, id := range p.RoleIDs {
			if mine[id] {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}

func (s *Service) programView(ctx context.Context, p store.CommissionProgram, userID int64, today livetime.Day, now time.Time, claimables []store.CommissionPeriod) (ProgramView, error) {
	cur := s.currentPeriod(p.PeriodKind, today)
	view := ProgramView{
		ProgramID: p.ID, Label: p.Label, PeriodKind: p.PeriodKind, PeriodKey: cur.Key,
		PeriodEndsAt:  s.Calendar().End(s.currentPeriodEnd(p.PeriodKind, today)),
		ClaimRequired: p.ClaimRequired, AutoClaimDay: p.AutoClaimDay, Tiers: p.Tiers,
	}
	totals, err := s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, cur.From.String(), cur.To.String(), p.Source)
	if err != nil {
		return ProgramView{}, err
	}
	for _, h := range totals {
		bps := rateFor(p.Tiers, h.Diamonds)
		c := commissionOf(h.Diamonds, bps)
		view.BaseDiamonds += h.Diamonds
		view.Estimate += c
		view.HostCount++
		if len(view.TopHosts) < 20 {
			view.TopHosts = append(view.TopHosts, HostView{
				UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
				Diamonds: h.Diamonds, RateBps: bps, CommissionDiamonds: c,
				NextTierMin: nextTierMin(p.Tiers, h.Diamonds),
			})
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
	return view, nil
}

// Hosts answers the "my hosts" screen. periodID 0 = the running period
// (live numbers); otherwise the immutable snapshot of that finalized period.
func (s *Service) Hosts(ctx context.Context, userID, programID, periodID int64) ([]HostView, error) {
	if periodID > 0 {
		row, err := s.st.GetCommissionPeriod(ctx, periodID)
		if err != nil {
			return nil, err
		}
		if row.UserID != userID {
			return nil, store.ErrNotFound
		}
		hosts, err := s.st.CommissionPeriodHosts(ctx, periodID)
		if err != nil {
			return nil, err
		}
		out := make([]HostView, 0, len(hosts))
		for _, h := range hosts {
			out = append(out, HostView{
				UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
				Diamonds: h.Diamonds, RateBps: h.RateBps, CommissionDiamonds: h.CommissionDiamonds,
			})
		}
		return out, nil
	}
	p, err := s.st.GetCommissionProgram(ctx, programID)
	if err != nil {
		return nil, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return nil, err
	}
	cur := s.currentPeriod(p.PeriodKind, s.Calendar().DayOf(now))
	totals, err := s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, cur.From.String(), cur.To.String(), p.Source)
	if err != nil {
		return nil, err
	}
	out := make([]HostView, 0, len(totals))
	for _, h := range totals {
		bps := rateFor(p.Tiers, h.Diamonds)
		out = append(out, HostView{
			UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
			Diamonds: h.Diamonds, RateBps: bps, CommissionDiamonds: commissionOf(h.Diamonds, bps),
			NextTierMin: nextTierMin(p.Tiers, h.Diamonds),
		})
	}
	return out, nil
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
	p, err := s.st.GetCommissionProgram(ctx, programID)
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
