package commission

import (
	"context"
	"strconv"
	"time"
)

// LiveRow is one beneficiary of a program in the running period, as the
// console sees it: the same numbers and criteria the app shows that user.
type LiveRow struct {
	UserID         int64   `json:"user_id,string"`
	Username       string  `json:"username"`
	FullName       string  `json:"full_name"`
	AvatarURL      string  `json:"avatar_url,omitempty"`
	MatchedRoleIDs []int16 `json:"matched_role_ids"`
	HostCount      int     `json:"host_count"`
	BaseDiamonds   int64   `json:"base_diamonds"`
	Estimate       int64   `json:"estimate_diamonds"`
	CurrentLevel   int     `json:"current_level"`
	CurrentRateBps int     `json:"current_rate_bps"`
	CurrentMin     int64   `json:"current_min"`
	NextTierMin    int64   `json:"next_tier_min"`
	NextRateBps    int     `json:"next_rate_bps"`
	Remaining      int64   `json:"remaining"`
	ActiveMembers  int64   `json:"active_members,omitempty"`
	TargetMembers  int64   `json:"target_members,omitempty"`
	Checks         []Check `json:"checks"`
	Reason         string  `json:"reason,omitempty"`
}

// LivePage is GET /v1/admin/commission/programs/{id}/live. Next is the
// keyset cursor ("" = last page); rows may be fewer than the page size when
// only_missing filters some out.
type LivePage struct {
	ProgramID  int64     `json:"program_id,string"`
	PeriodKey  string    `json:"period_key"`
	CountsFrom string    `json:"counts_from"`
	SettlesAt  time.Time `json:"settles_at"`
	Rows       []LiveRow `json:"rows"`
	Next       string    `json:"next,omitempty"`
}

const liveMaxPage = 50

// AdminLive pages a program's beneficiaries by user id with their live
// standing. Reads only: nothing is written for a beneficiary who views or
// is viewed. Per page: one roles read, one identity read, then one totals
// read per beneficiary (plus one tree-shape read only for those with no
// counted downline).
func (s *Service) AdminLive(ctx context.Context, programID, afterUserID int64, limit int, onlyMissing bool) (LivePage, error) {
	if limit <= 0 || limit > liveMaxPage {
		limit = liveMaxPage
	}
	p, err := s.st.GetCommissionProgram(ctx, programID)
	if err != nil {
		return LivePage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return LivePage{}, err
	}
	today := s.Calendar().DayOf(now)
	shell := s.programShell(p, nil, today)
	page := LivePage{
		ProgramID: p.ID, PeriodKey: shell.PeriodKey, CountsFrom: shell.CountsFrom,
		SettlesAt: shell.SettlesAt, Rows: []LiveRow{},
	}
	if len(p.RoleIDs) == 0 {
		return page, nil
	}
	users, err := s.st.ListCommissionBeneficiaries(ctx, p.RoleIDs, afterUserID, limit)
	if err != nil || len(users) == 0 {
		return page, err
	}
	roles, err := s.st.CommissionRoleIDsFor(ctx, users)
	if err != nil {
		return LivePage{}, err
	}
	briefs, err := s.st.GetUserBriefs(ctx, users)
	if err != nil {
		return LivePage{}, err
	}
	for _, userID := range users {
		if err := ctx.Err(); err != nil {
			return LivePage{}, err
		}
		view, err := s.programView(ctx, p, userID, roles[userID], today, now, nil)
		if err != nil {
			return LivePage{}, err
		}
		if onlyMissing && view.Reason == "" {
			continue
		}
		b := briefs[userID]
		page.Rows = append(page.Rows, LiveRow{
			UserID: userID, Username: b.Username, FullName: b.FullName, AvatarURL: b.AvatarURL,
			MatchedRoleIDs: view.MatchedRoleIDs, HostCount: view.HostCount,
			BaseDiamonds: view.BaseDiamonds, Estimate: view.Estimate,
			CurrentLevel: view.CurrentLevel, CurrentRateBps: view.CurrentRateBps,
			CurrentMin: view.CurrentMin, NextTierMin: view.NextTierMin, NextRateBps: view.NextRateBps,
			Remaining: view.Remaining, ActiveMembers: view.ActiveMembers, TargetMembers: view.TargetMembers,
			Checks: view.Checks, Reason: view.Reason,
		})
	}
	if len(users) == limit {
		page.Next = strconv.FormatInt(users[len(users)-1], 10)
	}
	return page, nil
}

// AdminLiveHosts is one beneficiary's running-period downline for the
// console: each host's diamonds, level, rate, commission and remaining to
// the next level. Same window and math as the app's team list.
func (s *Service) AdminLiveHosts(ctx context.Context, programID, userID int64) (HostsPage, error) {
	p, err := s.st.GetCommissionProgram(ctx, programID)
	if err != nil {
		return HostsPage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return HostsPage{}, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	from, to, _ := hostRangeWindow(cal, today, "period", p.PeriodKind)
	from = s.clipFrom(p, from)
	totals, err := s.hostTotals(ctx, p, userID, from, to)
	if err != nil {
		return HostsPage{}, err
	}
	// Graded like the pay path so admins preview what will actually settle.
	graded := p
	graded.Tiers, _, err = s.tiersFor(ctx, p, userID, from, to)
	if err != nil {
		return HostsPage{}, err
	}
	plan := s.payPlanFor(ctx, graded, userID, s.currentPeriod(p.PeriodKind, today).Key, sumHostDiamonds(totals))
	return assembleHostsPage(totals, totals, graded.Tiers, plan, "period", from.String(), to.String()), nil
}
