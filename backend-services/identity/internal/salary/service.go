// Package salary pays a fixed diamond amount when a downline of admin-picked
// roles hits a simple bar: in one team (e.g. Agency), X members (e.g. Hosts)
// received Y diamonds together this period. Separate from role commission
// (that stays a percentage). Roles are never hardcoded.
package salary

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

type Notifier interface {
	Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error
	Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error
}

type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Time     *livetime.Service
	Wallets  Wallets
	Notifier Notifier
}

type Service struct {
	st       *store.Store
	ids      func() int64
	time     *livetime.Service
	wallets  Wallets
	notifier Notifier
}

func New(d Deps) *Service {
	return &Service{st: d.Store, ids: d.IDs, time: d.Time, wallets: d.Wallets, notifier: d.Notifier}
}

func (s *Service) Calendar() livetime.Calendar { return s.time.Calendar() }

func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	run := func(every time.Duration, fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			t := time.NewTicker(every)
			defer t.Stop()
			fn(ctx)
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					fn(ctx)
				}
			}
		}()
	}
	run(15*time.Minute, s.finalizeTick)
	run(time.Hour, s.autoClaimTick)
	run(10*time.Minute, s.expireTick)
	wg.Wait()
}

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

func fmtID(id int64) string { return strconv.FormatInt(id, 10) }

func logErr(what string, err error) {
	if err != nil {
		slog.Error("salary: "+what, "err", err)
	}
}

func (s *Service) currentPeriod(kind string, day livetime.Day) period {
	cal := s.Calendar()
	switch kind {
	case "day":
		return period{Key: "d:" + day.String(), From: day, To: day}
	case "week":
		w := cal.WeekOf(day)
		return period{Key: "w:" + w.String(), From: w, To: day}
	default:
		return period{Key: monthKey(day), From: livetime.MonthOf(day), To: day}
	}
}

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
		prev := livetime.MonthOf(day).Prev()
		return period{Key: monthKey(prev), From: livetime.MonthOf(prev), To: prev}
	}
}

func (s *Service) countsFrom(p store.SalaryProgram) livetime.Day {
	return s.Calendar().DayOf(p.CreatedAt)
}

func (s *Service) programPeriod(p store.SalaryProgram, pd period) period {
	if start := s.countsFrom(p); pd.From.Before(start) {
		pd.From = start
	}
	return pd
}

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

func (s *Service) units(ctx context.Context, p store.SalaryProgram, userID int64, from, to livetime.Day) ([]store.SalaryUnit, error) {
	return s.st.SalaryUnits(ctx, userID, p.RoleIDs, p.UnitRoleIDs, p.MemberRoleIDs,
		p.UnitDepth, p.MemberDepth, from.String(), to.String(), p.Source, p.MinMembers, p.MinDiamonds)
}

// salaryOf picks the highest amount whose min teams and min Active the
// earner has met. No match = 0.
func salaryOf(tiers []store.SalaryTier, units, active int64) (amount int64, level int) {
	for i, t := range tiers {
		if units >= int64(t.MinUnits) && active >= int64(t.MinActive) {
			if t.Amount >= amount {
				amount = t.Amount
				level = i + 1
			}
		}
	}
	return amount, level
}

func tally(units []store.SalaryUnit) (n, active int, diamonds int64) {
	n = len(units)
	for _, u := range units {
		diamonds += u.Diamonds
		if u.Active {
			active++
		}
	}
	return n, active, diamonds
}

func nextNeed(tiers []store.SalaryTier, units, active int64) (needUnits, needActive int, nextAmount int64) {
	cur, _ := salaryOf(tiers, units, active)
	var best *store.SalaryTier
	for i := range tiers {
		t := &tiers[i]
		if t.Amount > cur && (best == nil || t.Amount < best.Amount) {
			best = t
		}
	}
	if best == nil {
		return 0, 0, 0
	}
	nu, na := 0, 0
	if int64(best.MinUnits) > units {
		nu = best.MinUnits - int(units)
	}
	if int64(best.MinActive) > active {
		na = best.MinActive - int(active)
	}
	return nu, na, best.Amount
}
