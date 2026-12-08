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
	NextRateBps        int    `json:"next_rate_bps"`  // rate of the next level; 0 at the top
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
	EstimateDiamonds int64      `json:"estimate_diamonds"` // campaign-period commission (team or per-host)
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
	MinMembers         int   `json:"min_members,omitempty"`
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
	RateBasis     string                 `json:"rate_basis,omitempty"`
	IncludeSelf   bool                   `json:"include_self,omitempty"`
	PayoutKind    string                 `json:"payout_kind,omitempty"`
	LevelLock     bool                   `json:"level_lock,omitempty"`
	Tiers         []store.CommissionTier `json:"tiers"`
	Levels        []LevelStat            `json:"levels"`
	BaseDiamonds  int64                  `json:"base_diamonds"`     // downline earned so far this period
	Estimate      int64                  `json:"estimate_diamonds"` // commission at today's totals (own total out)
	HostCount     int                    `json:"host_count"`
	// CurrentLevel is the earner's standing from TEAM TOTAL against the
	// campaign bands. When rate_basis=team, payment uses this same rate on
	// every host (and on own-id sending if include_self). When rate_basis=host,
	// payment stays per-host and this card is display-only.
	CurrentLevel   int   `json:"current_level"`
	CurrentMin     int64 `json:"current_min"`
	NextTierMin    int64 `json:"next_tier_min"`
	NextRateBps    int   `json:"next_rate_bps"`
	Remaining      int64 `json:"remaining"`
	CurrentRateBps int   `json:"current_rate_bps"`
	// TargetEnabled means levels also need an active team. ActiveMembers is
	// how many downline members qualify right now and TargetMembers is what
	// the next level asks for (0 = nothing further to reach) — the two
	// numbers behind the app's progress bar. A member counts when their
	// role is in TargetRoleIDs (empty = any) and they received at least
	// TargetMinDiamonds this period (0 = receiving is not required).
	TargetEnabled     bool    `json:"target_enabled,omitempty"`
	ActiveMembers     int64   `json:"active_members,omitempty"`
	TargetMembers     int64   `json:"target_members,omitempty"`
	TargetRoleIDs     []int16 `json:"target_role_ids,omitempty"`
	TargetMinDiamonds int64   `json:"target_min_diamonds,omitempty"`

	TopHosts     []HostView      `json:"top_hosts"`
	Claimables   []ClaimableView `json:"claimables"`
	ClaimableSum int64           `json:"claimable_sum"`
	// CountsFrom is the first counted day of this period (the program's
	// creation day for its first period); SettlesAt is when it locks.
	CountsFrom     string    `json:"counts_from,omitempty"`
	SettlesAt      time.Time `json:"settles_at"`
	MatchedRoleIDs []int16   `json:"matched_role_ids"`
	// Checks is every eligibility criterion, matched or missing, with the
	// measured value; Reason is the first missing one ("" = all matched).
	Checks []Check `json:"checks"`
	Reason string  `json:"reason,omitempty"`
}

// Eligibility criteria, in the order they are evaluated.
const (
	CheckProgramRunning = "program_running"
	CheckRoleMatched    = "role_matched"
	CheckOrgMembership  = "org_membership"
	CheckDownline       = "downline_in_depth"
	CheckCountedRoles   = "counted_roles"
	CheckReceived       = "received_since_start"
	// CheckActiveTeam is listed only by programs with an active-team
	// target: how many members qualify against what level 1 asks for.
	CheckActiveTeam   = "active_team"
	CheckLevelReached = "level_reached"
)

// Check is one criterion: OK, the measured Value, the Need to pass (when
// numeric), and AtLeast when Value is a capped lower bound.
type Check struct {
	Code    string `json:"code"`
	OK      bool   `json:"ok"`
	Value   int64  `json:"value"`
	Need    int64  `json:"need,omitempty"`
	AtLeast bool   `json:"at_least,omitempty"`
}

// checkFacts is what the criteria are judged on; every field is already
// loaded by the live view except the tree shape, read only when no counted
// member came back.
type checkFacts struct {
	Running         bool
	MatchedRoles    int
	HasMembership   bool
	Downline        int64
	DownlineAtLeast bool
	CountedFilter   bool
	Counted         int64
	CountedAtLeast  bool
	Received        int64
	PayingHosts     int64
	FirstLevelMin   int64
	TargetOn        bool
	ActiveMembers   int64
	ActiveAtLeast   bool
	FirstLevelTeam  int64
}

func boolVal(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func buildChecks(f checkFacts) ([]Check, string) {
	checks := []Check{
		{Code: CheckProgramRunning, OK: f.Running, Value: boolVal(f.Running), Need: 1},
		{Code: CheckRoleMatched, OK: f.MatchedRoles > 0, Value: int64(f.MatchedRoles), Need: 1},
		{Code: CheckOrgMembership, OK: f.HasMembership, Value: boolVal(f.HasMembership), Need: 1},
		{Code: CheckDownline, OK: f.Downline > 0, Value: f.Downline, Need: 1, AtLeast: f.DownlineAtLeast},
		{Code: CheckCountedRoles, OK: f.Counted > 0, Value: f.Counted, Need: 1, AtLeast: f.CountedAtLeast},
		{Code: CheckReceived, OK: f.Received > 0, Value: f.Received, Need: 1},
	}
	if f.TargetOn {
		checks = append(checks, Check{
			Code: CheckActiveTeam, OK: f.ActiveMembers >= f.FirstLevelTeam,
			Value: f.ActiveMembers, Need: f.FirstLevelTeam, AtLeast: f.ActiveAtLeast,
		})
	}
	checks = append(checks, Check{
		Code: CheckLevelReached, OK: f.PayingHosts > 0, Value: f.PayingHosts, Need: f.FirstLevelMin,
	})
	for _, c := range checks {
		if !c.OK {
			return checks, c.Code
		}
	}
	return checks, ""
}

func firstLevelMin(tiers []store.CommissionTier) int64 {
	if len(tiers) == 0 {
		return 0
	}
	return tiers[0].MinDiamonds
}

// firstLevelMembers is the active team level 1 asks for — the entry bar of a
// targeted program, below which nothing is earned.
func firstLevelMembers(tiers []store.CommissionTier) int64 {
	if len(tiers) == 0 {
		return 0
	}
	return int64(tiers[0].MinMembers)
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

// Overview is GET /v1/me/commission: one section per program the user's
// live roles qualify for, plus lifetime totals. Programs empty = the app
// hides the drawer row.
type Overview struct {
	Programs     []ProgramView `json:"programs"`
	TotalClaimed int64         `json:"total_claimed"`
}

// UserOverview assembles the app's commission page.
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
	claimables, err := s.st.ListCommissionPeriods(ctx, store.CommissionPeriodQuery{
		UserID: userID, Status: "claimable", Limit: 100,
	})
	if err != nil {
		return Overview{}, err
	}
	for _, p := range programs {
		view, err := s.programView(ctx, p, userID, roleIDs, today, now, claimables)
		if err != nil {
			// A totals read must not hide a campaign the user's roles already
			// qualified for: empty programs is how the app hides the entry.
			logErr("program view", err)
			view = s.programShell(p, roleIDs, today)
			applyTeamStanding(&view, p.Tiers, payPlan{})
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
	programs, _, err := s.matchedProgramsAndRoles(ctx, userID)
	return programs, err
}

// matchedProgramsAndRoles is matchedPrograms plus the user's live role ids,
// so the overview can say which of them matched without a second read.
func (s *Service) matchedProgramsAndRoles(ctx context.Context, userID int64) ([]store.CommissionProgram, []int16, error) {
	roleIDs, err := s.st.UserCommissionRoleIDs(ctx, userID)
	if err != nil || len(roleIDs) == 0 {
		return nil, roleIDs, err
	}
	programs, err := s.st.ListCommissionPrograms(ctx, false)
	if err != nil {
		return nil, roleIDs, err
	}
	out := programs[:0]
	for _, p := range programs {
		if !p.Enabled || !programAdmits(p.RoleIDs, roleIDs) {
			continue
		}
		out = append(out, p)
	}
	return out, roleIDs, nil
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

func hostFromTotal(h store.CommissionHostTotal, tiers []store.CommissionTier, plan payPlan) HostView {
	bps := rateFor(tiers, h.Diamonds)
	lv := levelOf(tiers, h.Diamonds)
	if plan.team {
		bps = plan.bps
		lv = plan.lv
	}
	return HostView{
		UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
		Diamonds: h.Diamonds, RateBps: bps, CommissionDiamonds: commissionOf(h.Diamonds, bps),
		Level: lv.No, CurrentMin: lv.CurrentMin, NextTierMin: lv.NextMin, NextRateBps: lv.NextRateBps,
		Remaining: lv.Remaining, RangeDiamonds: h.Diamonds,
	}
}

func hostFromPeriod(h store.CommissionPeriodHost, tiers []store.CommissionTier) HostView {
	lv := levelOf(tiers, h.Diamonds)
	return HostView{
		UserID: h.HostUserID, Username: h.Username, FullName: h.FullName, AvatarURL: h.AvatarURL,
		Diamonds: h.Diamonds, RateBps: h.RateBps, CommissionDiamonds: h.CommissionDiamonds,
		Level: lv.No, CurrentMin: lv.CurrentMin, NextTierMin: lv.NextMin, NextRateBps: lv.NextRateBps,
		Remaining: lv.Remaining, RangeDiamonds: h.Diamonds,
	}
}

// applyTeamStanding fills the one progress card from TEAM TOTAL sending.
// When plan.team is set, the card matches the rate every host is paid.
func applyTeamStanding(view *ProgramView, tiers []store.CommissionTier, plan payPlan) {
	lv := levelOf(tiers, view.BaseDiamonds)
	bps := rateFor(tiers, view.BaseDiamonds)
	if plan.team {
		lv = plan.lv
		bps = plan.bps
	}
	view.CurrentLevel = lv.No
	view.CurrentMin = lv.CurrentMin
	view.NextTierMin = lv.NextMin
	view.NextRateBps = lv.NextRateBps
	view.Remaining = lv.Remaining
	view.CurrentRateBps = bps
}

func levelStats(tiers []store.CommissionTier) []LevelStat {
	out := make([]LevelStat, len(tiers))
	for i, t := range tiers {
		out[i] = LevelStat{
			Level: i + 1, MinDiamonds: t.MinDiamonds, MaxDiamonds: t.MaxDiamonds,
			RateBps: t.RateBps, MinMembers: t.MinMembers,
		}
	}
	return out
}

// programShell is a program's view with no totals loaded yet: identity,
// the running window (clipped to the creation day) and matched roles.
func (s *Service) programShell(p store.CommissionProgram, userRoleIDs []int16, today livetime.Day) ProgramView {
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	ends := s.Calendar().End(s.currentPeriodEnd(p.PeriodKind, today))
	return ProgramView{
		ProgramID: p.ID, Label: p.Label, PeriodKind: p.PeriodKind, PeriodKey: cur.Key,
		PeriodEndsAt:  ends,
		ClaimRequired: p.ClaimRequired, AutoClaimDay: p.AutoClaimDay,
		Source: p.Source, MaxDepth: p.MaxDepth,
		RateBasis: p.RateBasis, IncludeSelf: p.IncludeSelf, PayoutKind: p.PayoutKind, LevelLock: p.LevelLock,
		Tiers: p.Tiers, Levels: levelStats(p.Tiers),
		Claimables: []ClaimableView{}, TopHosts: []HostView{},
		CountsFrom: cur.From.String(), SettlesAt: ends.Add(closeLag),
		MatchedRoleIDs: matchedRoleIDs(p.RoleIDs, userRoleIDs), Checks: []Check{},
	}
}

func (s *Service) programView(ctx context.Context, p store.CommissionProgram, userID int64, userRoleIDs []int16, today livetime.Day, now time.Time, claimables []store.CommissionPeriod) (ProgramView, error) {
	view := s.programShell(p, userRoleIDs, today)
	cur := s.programPeriod(p, s.currentPeriod(p.PeriodKind, today))
	totals, err := s.hostTotals(ctx, p, userID, cur.From, cur.To)
	if err != nil {
		return ProgramView{}, err
	}
	// graded holds only the levels the active-team target lets this earner
	// reach; p keeps the full ladder so the app can draw every level and
	// its member requirement, including the ones still ahead of them.
	graded := p
	graded.Tiers, view.ActiveMembers, err = s.tiersFor(ctx, p, userID, cur.From, cur.To)
	if err != nil {
		return ProgramView{}, err
	}
	team := sumHostDiamonds(totals)
	plan := s.payPlanFor(ctx, graded, userID, cur.Key, team)
	var paying int64
	for _, h := range totals {
		row := hostFromTotal(h, graded.Tiers, plan)
		view.BaseDiamonds += row.Diamonds
		view.Estimate += row.CommissionDiamonds
		view.HostCount++
		if row.Diamonds > 0 && row.RateBps > 0 {
			paying++
		}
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
	applyTeamStanding(&view, graded.Tiers, plan)
	if plan.team && view.BaseDiamonds > 0 && view.CurrentRateBps > 0 {
		paying = 1
	}
	if p.TargetEnabled {
		view.TargetEnabled = true
		view.TargetRoleIDs = p.TargetRoleIDs
		view.TargetMinDiamonds = p.TargetMinDiamonds
		view.TargetMembers = memberTarget(p.Tiers, view.CurrentLevel)
	}
	facts, err := s.checkFacts(ctx, p, userID, today, len(view.MatchedRoleIDs), totals, view.BaseDiamonds, paying, view.ActiveMembers)
	if err != nil {
		return ProgramView{}, err
	}
	view.Checks, view.Reason = buildChecks(facts)
	return view, nil
}

// checkFacts derives the criteria from totals the view already loaded. The
// tree-shape read runs only when no counted member came back, so anyone
// with a counted downline costs nothing extra.
func (s *Service) checkFacts(ctx context.Context, p store.CommissionProgram, userID int64, today livetime.Day, matched int, totals []store.CommissionHostTotal, received, paying, members int64) (checkFacts, error) {
	f := checkFacts{
		Running:        p.Enabled && !today.Before(s.countsFrom(p)),
		MatchedRoles:   matched,
		CountedFilter:  len(p.CountedRoleIDs) > 0,
		Received:       received,
		PayingHosts:    paying,
		FirstLevelMin:  firstLevelMin(p.Tiers),
		TargetOn:       p.TargetEnabled,
		ActiveMembers:  members,
		ActiveAtLeast:  members >= store.CommissionActiveMembersCap,
		FirstLevelTeam: firstLevelMembers(p.Tiers),
	}
	if n := int64(len(totals)); n > 0 {
		capped := n >= store.CommissionHostTotalsCap
		f.HasMembership = true
		f.Counted, f.CountedAtLeast = n, capped
		// With a counted-roles filter the full downline is larger than the
		// counted rows; report the lower bound rather than read it.
		f.Downline, f.DownlineAtLeast = n, capped || f.CountedFilter
		return f, nil
	}
	if matched == 0 {
		return f, nil
	}
	shape, err := s.st.CommissionDownlineCheck(ctx, userID, p.RoleIDs, p.MaxDepth)
	if err != nil {
		return f, err
	}
	f.HasMembership = shape.HasMembership
	f.Downline, f.DownlineAtLeast = shape.Members, shape.Members >= store.CommissionDownlineCap
	return f, nil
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
	periodFrom, rangeFrom = s.clipFrom(p, periodFrom), s.clipFrom(p, rangeFrom)
	periodTotals, err := s.hostTotals(ctx, p, userID, periodFrom, periodTo)
	if err != nil {
		return HostsPage{}, err
	}
	window := periodTotals
	if rangeFrom != periodFrom || rangeTo != periodTo {
		window, err = s.hostTotals(ctx, p, userID, rangeFrom, rangeTo)
		if err != nil {
			return HostsPage{}, err
		}
	}
	// Same grading as the pay path, so the team screen never shows a level
	// the active-team target has not unlocked.
	graded := p
	graded.Tiers, _, err = s.tiersFor(ctx, p, userID, periodFrom, periodTo)
	if err != nil {
		return HostsPage{}, err
	}
	plan := s.payPlanFor(ctx, graded, userID, s.currentPeriod(p.PeriodKind, today).Key, sumHostDiamonds(periodTotals))
	return assembleHostsPage(periodTotals, window, graded.Tiers, plan, bucketName, rangeFrom.String(), rangeTo.String()), nil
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

func assembleHostsPage(period, window []store.CommissionHostTotal, tiers []store.CommissionTier, plan payPlan, bucket, from, to string) HostsPage {
	byID := make(map[int64]HostView, len(period))
	var periodDiamonds, estimate int64
	for _, h := range period {
		row := hostFromTotal(h, tiers, plan)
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
			}, tiers, plan)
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
	// Days before the program existed stay zero buckets, never counted.
	from := s.clipFrom(p, today.AddDays(-(days - 1)))
	rows, err := s.st.CommissionDailyBase(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, from.String(), today.String(), p.Source, p.IncludeSelf)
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
