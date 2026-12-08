// Package commission pays users holding admin-selected roles a tiered
// percentage of the gift diamonds their downline hosts receive each period.
// The money is platform-funded extra: the host's own earnings are never
// touched. Amounts are decided once, when a period closes, against the
// program's tiers as they stand at that moment; the finalized snapshot is
// immutable, so later policy edits never rewrite history.
package commission

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Wallets receives balance changes after commit so open surfaces update.
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Notifier tells a user their commission is ready (best effort, post-commit).
type Notifier interface {
	Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error
	Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Time     *livetime.Service
	Wallets  Wallets
	Notifier Notifier
}

// Service is the commission engine.
type Service struct {
	st       *store.Store
	ids      func() int64
	time     *livetime.Service
	wallets  Wallets
	notifier Notifier
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{st: d.Store, ids: d.IDs, time: d.Time, wallets: d.Wallets, notifier: d.Notifier}
}

// Calendar is the Live Time business calendar; commission periods follow the
// same day labels gifting facts are written on.
func (s *Service) Calendar() livetime.Calendar { return s.time.Calendar() }

// Run starts the workers and blocks until ctx is done. The finalizer is
// idempotent (snapshots insert ON CONFLICT DO NOTHING, the program-period
// marker is written last), so a crash anywhere re-runs safely.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	run := func(name string, every time.Duration, fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(every)
			defer t.Stop()
			fn(ctx) // once at boot: catch up anything missed while down
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					fn(ctx)
				}
			}
		}()
		_ = name
	}
	run("finalize", 15*time.Minute, s.finalizeTick)
	run("autoclaim", time.Hour, s.autoClaimTick)
	run("expire", 10*time.Minute, s.expireTick)
	wg.Wait()
}

// period is one commission window in business-day labels (inclusive bounds).
type period struct {
	Key      string
	From, To livetime.Day
}

func monthKey(d livetime.Day) string {
	m := livetime.MonthOf(d)
	return "m:" + strconv.Itoa(m.Y) + "-" + pad2(m.M)
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// currentPeriod is the window containing `day`, clipped at `day` on the
// right so live estimates sum only what already happened.
func (s *Service) currentPeriod(kind string, day livetime.Day) period {
	cal := s.Calendar()
	switch kind {
	case "day":
		return period{Key: "d:" + day.String(), From: day, To: day}
	case "week":
		w := cal.WeekOf(day)
		return period{Key: "w:" + w.String(), From: w, To: day}
	default: // month
		return period{Key: monthKey(day), From: livetime.MonthOf(day), To: day}
	}
}

// normalizeHostBucket maps the hosts query to day | week | month | period.
// Empty, "all", and anything unknown are the running program period so an
// old client that omits bucket still gets the same list as before.
func normalizeHostBucket(bucket string) string {
	switch strings.ToLower(strings.TrimSpace(bucket)) {
	case "day", "week", "month", "period":
		return strings.ToLower(strings.TrimSpace(bucket))
	default:
		return "period"
	}
}

// hostRangeWindow is the inclusive business-day span for a Team sending
// chip. day / week / month follow the Live Time calendar (same labels as
// Series); period is the running campaign window (same as currentPeriod).
func hostRangeWindow(cal livetime.Calendar, today livetime.Day, bucket, periodKind string) (from, to livetime.Day, name string) {
	switch normalizeHostBucket(bucket) {
	case "day":
		return today, today, "day"
	case "week":
		return cal.WeekOf(today), today, "week"
	case "month":
		return livetime.MonthOf(today), today, "month"
	default:
		switch periodKind {
		case "day":
			return today, today, "period"
		case "week":
			return cal.WeekOf(today), today, "period"
		default:
			return livetime.MonthOf(today), today, "period"
		}
	}
}

// currentPeriodEnd is the last label of the window containing `day`.
func (s *Service) currentPeriodEnd(kind string, day livetime.Day) livetime.Day {
	cal := s.Calendar()
	switch kind {
	case "day":
		return day
	case "week":
		return cal.WeekOf(day).AddDays(6)
	default:
		return livetime.NextMonth(livetime.MonthOf(day)).Prev()
	}
}

// prevPeriod is the most recently closed window before the one containing
// `day` — the one the finalizer settles.
func (s *Service) prevPeriod(kind string, day livetime.Day) period {
	cal := s.Calendar()
	switch kind {
	case "day":
		d := day.Prev()
		return period{Key: "d:" + d.String(), From: d, To: d}
	case "week":
		w := cal.WeekOf(day).AddDays(-7)
		return period{Key: "w:" + w.String(), From: w, To: w.AddDays(6)}
	default:
		prev := livetime.MonthOf(day).Prev() // last day of previous month
		return period{Key: monthKey(prev), From: livetime.MonthOf(prev), To: prev}
	}
}

// countsFrom is the first business day a program counts: the day it was
// created. Days before a campaign existed never earn under it.
func (s *Service) countsFrom(p store.CommissionProgram) livetime.Day {
	return s.Calendar().DayOf(p.CreatedAt)
}

// programPeriod clips a window's left edge to the program's first counted
// day. Keys and right edges are unchanged, so snapshots and claims keep
// their identity; only the first period of a new program is shorter.
func (s *Service) programPeriod(p store.CommissionProgram, pd period) period {
	if start := s.countsFrom(p); pd.From.Before(start) {
		pd.From = start
	}
	return pd
}

// clipFrom is programPeriod for a bare window start.
func (s *Service) clipFrom(p store.CommissionProgram, from livetime.Day) livetime.Day {
	if start := s.countsFrom(p); from.Before(start) {
		return start
	}
	return from
}

// rateFor picks the level a host's period diamonds fall in. Bounds are
// inclusive; MaxDiamonds 0 is open-ended; below every level pays nothing.
func rateFor(tiers []store.CommissionTier, diamonds int64) int {
	for _, t := range tiers {
		if diamonds >= t.MinDiamonds && (t.MaxDiamonds == 0 || diamonds <= t.MaxDiamonds) {
			return t.RateBps
		}
	}
	return 0
}

// nextTierMin is the smallest level floor above `diamonds` (0 = already at
// the top, or no levels) — the target the app's progress bar climbs to.
func nextTierMin(tiers []store.CommissionTier, diamonds int64) int64 {
	for _, t := range tiers {
		if t.MinDiamonds > diamonds {
			return t.MinDiamonds
		}
	}
	return 0
}

// reachableTiers applies a program's active-team target to its levels.
//
// Targets are a ladder: levels are climbed in order, so the first level whose
// MinMembers the earner has not met stops the climb. Everything above it is
// out of reach this period and the highest reachable band is opened at the
// top, so an earner whose diamonds land in level 3 while their team only
// meets level 2's target is graded at level 2 — never dropped out of the
// bands and paid nothing. Meeting no target at all pays nothing.
//
// Tiers with no member condition (every program before the target existed,
// and every program with the target off) come back unchanged.
func reachableTiers(tiers []store.CommissionTier, members int64) []store.CommissionTier {
	reached := 0
	for _, t := range tiers {
		if t.MinMembers > 0 && members < int64(t.MinMembers) {
			break
		}
		reached++
	}
	if reached == len(tiers) {
		return tiers
	}
	if reached == 0 {
		return nil
	}
	out := append(make([]store.CommissionTier, 0, reached), tiers[:reached]...)
	out[reached-1].MaxDiamonds = 0
	return out
}

// tiersFor grades one beneficiary's levels for a window, counting their
// active team only when the program asks for a target. Programs without one
// run no extra query and get their tiers back untouched.
func (s *Service) tiersFor(ctx context.Context, p store.CommissionProgram, userID int64, from, to livetime.Day) ([]store.CommissionTier, int64, error) {
	if !p.TargetEnabled || len(p.Tiers) == 0 {
		return p.Tiers, 0, nil
	}
	members, err := s.st.CommissionActiveMembers(ctx, userID, p.RoleIDs, p.TargetRoleIDs, p.MaxDepth,
		from.String(), to.String(), p.Source, p.TargetMinDiamonds)
	if err != nil {
		return nil, 0, err
	}
	return reachableTiers(p.Tiers, members), members, nil
}

// memberTarget is the active-member count the next level asks for, and the
// count the earner has — the two numbers behind the app's progress bar.
// Zero target = no further level to climb, or no target at all.
func memberTarget(tiers []store.CommissionTier, reached int) int64 {
	if reached < 0 || reached >= len(tiers) {
		return 0
	}
	return int64(tiers[reached].MinMembers)
}

// hostLevel is where one downline member sits on the program's levels.
// No 0 = below the first level (rate 0). Remaining is only to the next
// level, never skipped ahead.
type hostLevel struct {
	No          int
	CurrentMin  int64
	NextMin     int64
	NextRateBps int
	Remaining   int64
}

func levelOf(tiers []store.CommissionTier, diamonds int64) hostLevel {
	out := hostLevel{NextMin: nextTierMin(tiers, diamonds)}
	if out.NextMin > diamonds {
		out.Remaining = out.NextMin - diamonds
		out.NextRateBps = rateFor(tiers, out.NextMin)
	}
	for i, t := range tiers {
		if diamonds >= t.MinDiamonds && (t.MaxDiamonds == 0 || diamonds <= t.MaxDiamonds) {
			out.No = i + 1
			out.CurrentMin = t.MinDiamonds
			return out
		}
	}
	return out
}

func commissionOf(diamonds int64, bps int) int64 {
	return diamonds * int64(bps) / 10_000
}

func sumHostDiamonds(totals []store.CommissionHostTotal) int64 {
	var n int64
	for _, h := range totals {
		n += h.Diamonds
	}
	return n
}

func (s *Service) hostTotals(ctx context.Context, p store.CommissionProgram, userID int64, from, to livetime.Day) ([]store.CommissionHostTotal, error) {
	return s.st.CommissionHostTotals(ctx, userID, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth, from.String(), to.String(), p.Source, p.IncludeSelf)
}

// payPlan is how one program prices a host: per-host bands, or one team
// rate applied to every member (optionally locked for the level window).
type payPlan struct {
	team bool
	bps  int
	lv   hostLevel
}

func teamPayPlan(tiers []store.CommissionTier, teamDiamonds int64, held store.CommissionHolding, lock bool) payPlan {
	plan := payPlan{team: true, bps: rateFor(tiers, teamDiamonds), lv: levelOf(tiers, teamDiamonds)}
	if !lock || held.LevelNo <= 0 {
		return plan
	}
	plan.bps = held.RateBps
	plan.lv = levelFromHolding(tiers, held, teamDiamonds)
	return plan
}

func levelFromHolding(tiers []store.CommissionTier, held store.CommissionHolding, teamDiamonds int64) hostLevel {
	lv := hostLevel{No: held.LevelNo}
	if held.LevelNo >= 1 && held.LevelNo <= len(tiers) {
		lv.CurrentMin = tiers[held.LevelNo-1].MinDiamonds
	}
	live := levelOf(tiers, teamDiamonds)
	if teamDiamonds < lv.CurrentMin && lv.CurrentMin > 0 {
		lv.NextMin = lv.CurrentMin
		lv.NextRateBps = rateFor(tiers, lv.CurrentMin)
		lv.Remaining = lv.CurrentMin - teamDiamonds
		return lv
	}
	lv.NextMin = live.NextMin
	lv.NextRateBps = live.NextRateBps
	lv.Remaining = live.Remaining
	return lv
}

func (s *Service) holdingFor(ctx context.Context, programID, userID int64, periodKey string) store.CommissionHolding {
	if h, err := s.st.GetCommissionHolding(ctx, programID, userID, periodKey); err == nil {
		return h
	}
	if h, err := s.st.LatestCommissionHolding(ctx, programID, userID); err == nil {
		return h
	}
	return store.CommissionHolding{}
}

func (s *Service) payPlanFor(ctx context.Context, p store.CommissionProgram, userID int64, levelKey string, teamDiamonds int64) payPlan {
	if p.RateBasis != store.CommissionRateTeam {
		return payPlan{}
	}
	var held store.CommissionHolding
	if p.LevelLock {
		held = s.holdingFor(ctx, p.ID, userID, levelKey)
	}
	return teamPayPlan(p.Tiers, teamDiamonds, held, p.LevelLock)
}

func fmtID(id int64) string { return strconv.FormatInt(id, 10) }

func logErr(what string, err error) {
	if err != nil {
		slog.Error("commission: "+what, "err", err)
	}
}
