package salary

import (
	"context"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

type ClaimableView struct {
	PeriodID  int64      `json:"period_id,string"`
	PeriodKey string     `json:"period_key"`
	Label     string     `json:"label"`
	Amount    int64      `json:"amount"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type ProgramView struct {
	ProgramID     int64              `json:"program_id,string"`
	Label         string             `json:"label"`
	PeriodKind    string             `json:"period_kind"`
	PeriodKey     string             `json:"period_key"`
	PeriodEndsAt  time.Time          `json:"period_ends_at"`
	ClaimRequired bool               `json:"claim_required"`
	AutoClaimDay  int16              `json:"auto_claim_day,omitempty"`
	MinMembers    int                `json:"min_members"`
	MinDiamonds   int64              `json:"min_diamonds"`
	UnitRoleIDs   []int16            `json:"unit_role_ids"`
	MemberRoleIDs []int16            `json:"member_role_ids"`
	Tiers         []store.SalaryTier `json:"tiers"`
	UnitCount     int                `json:"unit_count"`
	ActiveCount   int                `json:"active_count"`
	Diamonds      int64              `json:"diamonds"`
	Amount        int64              `json:"amount"`
	CurrentLevel  int                `json:"current_level"`
	NeedUnits     int                `json:"need_units"`
	NeedActive    int                `json:"need_active"`
	NextAmount    int64              `json:"next_amount"`
	TargetUnits   int                `json:"target_units"`
	TargetActive  int                `json:"target_active"`
	TopUnits      []store.SalaryUnit `json:"top_units"`
	Claimables    []ClaimableView    `json:"claimables"`
	ClaimableSum  int64              `json:"claimable_sum"`
	MatchedRoleIDs []int16           `json:"matched_role_ids"`
	CountsFrom    string             `json:"counts_from,omitempty"`
}

type Overview struct {
	Programs     []ProgramView `json:"programs"`
	TotalClaimed int64         `json:"total_claimed"`
}

type UnitsPage struct {
	Units       []store.SalaryUnit `json:"units"`
	UnitCount   int                `json:"unit_count"`
	ActiveCount int                `json:"active_count"`
	Diamonds    int64              `json:"diamonds"`
	Amount      int64              `json:"amount"`
}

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

func matchedRoleIDs(programRoleIDs, userRoleIDs []int16) []int16 {
	out := make([]int16, 0, len(programRoleIDs))
	for _, id := range programRoleIDs {
		for _, mine := range userRoleIDs {
			if id != 0 && id == mine {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

func (s *Service) matchedProgramsAndRoles(ctx context.Context, userID int64) ([]store.SalaryProgram, []int16, error) {
	roleIDs, err := s.st.UserCommissionRoleIDs(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	all, err := s.st.ListSalaryPrograms(ctx, false)
	if err != nil {
		return nil, nil, err
	}
	out := make([]store.SalaryProgram, 0, 2)
	for _, p := range all {
		if !p.Enabled || len(p.Tiers) == 0 {
			continue
		}
		if programAdmits(p.RoleIDs, roleIDs) {
			out = append(out, p)
		}
	}
	return out, roleIDs, nil
}

func firstTargets(tiers []store.SalaryTier) (units, active int) {
	if len(tiers) == 0 {
		return 0, 0
	}
	best := tiers[0]
	for _, t := range tiers[1:] {
		if t.Amount < best.Amount || (t.Amount == best.Amount && t.MinActive < best.MinActive) {
			best = t
		}
	}
	return best.MinUnits, best.MinActive
}

func (s *Service) UserOverview(ctx context.Context, userID int64) (Overview, error) {
	programs, roleIDs, err := s.matchedProgramsAndRoles(ctx, userID)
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
	claimables, err := s.st.ListSalaryPeriods(ctx, store.SalaryPeriodQuery{
		UserID: userID, Status: "claimable", Limit: 100,
	})
	if err != nil {
		return Overview{}, err
	}
	for _, p := range programs {
		view, err := s.programView(ctx, p, userID, roleIDs, today, now, claimables)
		if err != nil {
			logErr("program view", err)
			view = s.programShell(p, roleIDs, today)
		}
		out.Programs = append(out.Programs, view)
	}
	out.TotalClaimed, err = s.st.SalaryClaimedTotal(ctx, userID)
	return out, err
}

func (s *Service) programShell(p store.SalaryProgram, userRoleIDs []int16, today livetime.Day) ProgramView {
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	ends := s.Calendar().End(s.currentPeriodEnd(p.PeriodKind, today))
	tu, ta := firstTargets(p.Tiers)
	return ProgramView{
		ProgramID: p.ID, Label: p.Label, PeriodKind: p.PeriodKind, PeriodKey: cur.Key,
		PeriodEndsAt: ends, ClaimRequired: p.ClaimRequired, AutoClaimDay: p.AutoClaimDay,
		MinMembers: p.MinMembers, MinDiamonds: p.MinDiamonds,
		UnitRoleIDs: p.UnitRoleIDs, MemberRoleIDs: p.MemberRoleIDs,
		Tiers: p.Tiers, TargetUnits: tu, TargetActive: ta,
		Claimables: []ClaimableView{}, TopUnits: []store.SalaryUnit{},
		CountsFrom: cur.From.String(), MatchedRoleIDs: matchedRoleIDs(p.RoleIDs, userRoleIDs),
	}
}

func (s *Service) programView(ctx context.Context, p store.SalaryProgram, userID int64, userRoleIDs []int16, today livetime.Day, now time.Time, claimables []store.SalaryPeriod) (ProgramView, error) {
	view := s.programShell(p, userRoleIDs, today)
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	units, err := s.units(ctx, p, userID, cur.From, cur.To)
	if err != nil {
		return ProgramView{}, err
	}
	n, active, diamonds := tally(units)
	amount, level := salaryOf(p.Tiers, int64(n), int64(active))
	needU, needA, nextAmt := nextNeed(p.Tiers, int64(n), int64(active))
	view.UnitCount, view.ActiveCount, view.Diamonds = n, active, diamonds
	view.Amount, view.CurrentLevel = amount, level
	view.NeedUnits, view.NeedActive, view.NextAmount = needU, needA, nextAmt
	const top = 40
	if len(units) > top {
		view.TopUnits = units[:top]
	} else {
		view.TopUnits = units
	}
	for _, c := range claimables {
		if c.ProgramID != p.ID || (c.ExpiresAt != nil && !c.ExpiresAt.After(now)) {
			continue
		}
		view.Claimables = append(view.Claimables, ClaimableView{
			PeriodID: c.ID, PeriodKey: c.PeriodKey, Label: c.Label, Amount: c.Amount, ExpiresAt: c.ExpiresAt,
		})
		view.ClaimableSum += c.Amount
	}
	return view, nil
}

func (s *Service) Units(ctx context.Context, userID, programID, periodID int64) (UnitsPage, error) {
	if periodID > 0 {
		row, err := s.st.GetSalaryPeriod(ctx, periodID)
		if err != nil {
			return UnitsPage{}, err
		}
		if row.UserID != userID {
			return UnitsPage{}, store.ErrNotFound
		}
		units, err := s.st.SalaryPeriodUnits(ctx, periodID)
		if err != nil {
			return UnitsPage{}, err
		}
		return UnitsPage{Units: units, UnitCount: row.UnitCount, ActiveCount: row.ActiveCount, Diamonds: row.Diamonds, Amount: row.Amount}, nil
	}
	p, err := s.matchedProgram(ctx, userID, programID)
	if err != nil {
		return UnitsPage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return UnitsPage{}, err
	}
	today := s.Calendar().DayOf(now)
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	units, err := s.units(ctx, p, userID, cur.From, cur.To)
	if err != nil {
		return UnitsPage{}, err
	}
	n, active, diamonds := tally(units)
	amount, _ := salaryOf(p.Tiers, int64(n), int64(active))
	return UnitsPage{Units: units, UnitCount: n, ActiveCount: active, Diamonds: diamonds, Amount: amount}, nil
}

func (s *Service) matchedProgram(ctx context.Context, userID, programID int64) (store.SalaryProgram, error) {
	programs, _, err := s.matchedProgramsAndRoles(ctx, userID)
	if err != nil {
		return store.SalaryProgram{}, err
	}
	for _, p := range programs {
		if p.ID == programID {
			return p, nil
		}
	}
	return store.SalaryProgram{}, store.ErrNotFound
}

func (s *Service) History(ctx context.Context, userID, programID, beforeID int64, limit int) ([]store.SalaryPeriod, error) {
	return s.st.ListSalaryPeriods(ctx, store.SalaryPeriodQuery{
		UserID: userID, ProgramID: programID, BeforeID: beforeID, Limit: limit,
	})
}

type LiveRow struct {
	UserID         int64   `json:"user_id,string"`
	Username       string  `json:"username"`
	FullName       string  `json:"full_name"`
	AvatarURL      string  `json:"avatar_url,omitempty"`
	MatchedRoleIDs []int16 `json:"matched_role_ids"`
	UnitCount      int     `json:"unit_count"`
	ActiveCount    int     `json:"active_count"`
	Diamonds       int64   `json:"diamonds"`
	Amount         int64   `json:"amount"`
	CurrentLevel   int     `json:"current_level"`
	NeedActive     int     `json:"need_active"`
}

type LivePage struct {
	ProgramID  int64     `json:"program_id,string"`
	PeriodKey  string    `json:"period_key"`
	CountsFrom string    `json:"counts_from"`
	Rows       []LiveRow `json:"rows"`
	Next       string    `json:"next,omitempty"`
}

const liveMaxPage = 50

func (s *Service) AdminLive(ctx context.Context, programID, afterUserID int64, limit int) (LivePage, error) {
	if limit <= 0 || limit > liveMaxPage {
		limit = liveMaxPage
	}
	p, err := s.st.GetSalaryProgram(ctx, programID)
	if err != nil {
		return LivePage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return LivePage{}, err
	}
	today := s.Calendar().DayOf(now)
	shell := s.programShell(p, nil, today)
	page := LivePage{ProgramID: p.ID, PeriodKey: shell.PeriodKey, CountsFrom: shell.CountsFrom, Rows: []LiveRow{}}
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
		b := briefs[userID]
		page.Rows = append(page.Rows, LiveRow{
			UserID: userID, Username: b.Username, FullName: b.FullName, AvatarURL: b.AvatarURL,
			MatchedRoleIDs: view.MatchedRoleIDs, UnitCount: view.UnitCount, ActiveCount: view.ActiveCount,
			Diamonds: view.Diamonds, Amount: view.Amount, CurrentLevel: view.CurrentLevel, NeedActive: view.NeedActive,
		})
	}
	if len(users) == limit {
		page.Next = fmtID(users[len(users)-1])
	}
	return page, nil
}

func (s *Service) AdminLiveUnits(ctx context.Context, programID, userID int64) (UnitsPage, error) {
	p, err := s.st.GetSalaryProgram(ctx, programID)
	if err != nil {
		return UnitsPage{}, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return UnitsPage{}, err
	}
	today := s.Calendar().DayOf(now)
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	units, err := s.units(ctx, p, userID, cur.From, cur.To)
	if err != nil {
		return UnitsPage{}, err
	}
	n, active, diamonds := tally(units)
	amount, _ := salaryOf(p.Tiers, int64(n), int64(active))
	return UnitsPage{Units: units, UnitCount: n, ActiveCount: active, Diamonds: diamonds, Amount: amount}, nil
}
