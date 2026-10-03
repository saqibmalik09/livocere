// Package rewards pays people for verified live time. It reads the Live
// Time ledger (segments + open rows) and never writes to it; every amount
// it pays is a reward_ledger row with an idempotency key, a wallet entry
// and a full evidence trail, decided in one place (issue).
//
// Drivers (hint scheduler, due-sweeper, event worker, dirty worker,
// reconciler, delivery) only pick *who* to look at and *when*. Money is
// decided by the one evaluation path against the database clock.
package rewards

import (
	"context"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Settings is the read side of the settings cache the service needs.
type Settings interface {
	Int(key string, def int) int
	String(key, def string) string
	Bool(key string, def bool) bool
}

// Wallets receives balance changes after commit so every open surface
// updates at once.
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Notifier delivers the three outbox channels. Each call must be
// idempotent on (ledgerID, channel) because the outbox retries.
type Notifier interface {
	Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error
	Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error
	Toast(ctx context.Context, userID int64, payload map[string]any) error
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Settings Settings
	Time     *livetime.Service
	Wallets  Wallets
	Notifier Notifier
	// Instance identifies this process in worker claims.
	Instance string
}

// Metrics are process counters exposed on /metrics and the health page.
type Metrics struct {
	Evaluations, EvalErrors, Issued, Blocked, Reached, Duplicates atomic.Int64
	HintsDropped, SweeperRuns, SweeperDue, EventsSeen, EventsFail  atomic.Int64
	DirtyRuns, ReconcileRuns, Repairs, OutboxSent, OutboxFail      atomic.Int64
	LateIssues                                                      atomic.Int64 // issue delay > RealtimeSLAms
	WorstIssueDelayMs, LastSweepMs, LastEventLagMs                  atomic.Int64
	LastEventID                                                     atomic.Int64
	ByState                                                         sync.Map // state → *atomic.Int64
	BySource                                                        sync.Map // source|asset → *atomic.Int64
}

func (m *Metrics) count(mp *sync.Map, k string) {
	v, _ := mp.LoadOrStore(k, new(atomic.Int64))
	v.(*atomic.Int64).Add(1)
}

// metricSink is the narrow surface evaluate.go uses.
type metricSink struct{ m *Metrics }

type labelled struct {
	m   *Metrics
	mp  *sync.Map
	key string
}

func (l labelled) Inc() { l.m.count(l.mp, l.key) }

type stateVec struct{ m *Metrics }

func (v stateVec) WithLabelValues(state string) labelled {
	return labelled{m: v.m, mp: &v.m.ByState, key: state}
}

type sourceVec struct{ m *Metrics }

func (v sourceVec) WithLabelValues(source, asset string) labelled {
	return labelled{m: v.m, mp: &v.m.BySource, key: source + "|" + asset}
}

type delayObs struct{ m *Metrics }

func (d delayObs) Observe(sec float64) {
	ms := int64(sec * 1000)
	if ms > RealtimeSLAms {
		d.m.LateIssues.Add(1)
	}
	for {
		cur := d.m.WorstIssueDelayMs.Load()
		if ms <= cur || d.m.WorstIssueDelayMs.CompareAndSwap(cur, ms) {
			return
		}
	}
}

type counter struct{ a *atomic.Int64 }

func (c counter) Inc() { c.a.Add(1) }

type metricsView struct {
	thresholds stateVec
	issued     sourceVec
	issueDelay delayObs
	duplicates counter
}

// Service is the reward engine.
type Service struct {
	st       *store.Store
	ids      func() int64
	settings Settings
	time     *livetime.Service
	wallets  Wallets
	notifier Notifier
	instance string

	set *Set

	hints chan int64
	sched *scheduler

	m       Metrics
	metrics metricsView

	startedAt time.Time
}

// New builds the service and loads policies once; Run starts the workers.
func New(ctx context.Context, d Deps) (*Service, error) {
	s := &Service{
		st: d.Store, ids: d.IDs, settings: d.Settings, time: d.Time, wallets: d.Wallets, notifier: d.Notifier,
		instance: d.Instance, startedAt: time.Now(), set: &Set{},
	}
	s.metrics = metricsView{
		thresholds: stateVec{&s.m}, issued: sourceVec{&s.m}, issueDelay: delayObs{&s.m}, duplicates: counter{&s.m.Duplicates},
	}
	size := d.Settings.Int(KeyHintChannelSize, 10000)
	if size < 256 {
		size = 256
	}
	s.hints = make(chan int64, size)
	s.sched = newScheduler()
	if err := s.Reload(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Metrics exposes the counters.
func (s *Service) Metrics() *Metrics { return &s.m }

// Enabled is the global switch (settings `reward.enabled`).
func (s *Service) Enabled() bool { return s.settings.Bool(KeyEnabled, false) }

// Reload re-reads campaigns and versions. Called after every admin write
// and periodically by Run.
func (s *Service) Reload(ctx context.Context) error { return s.set.load(ctx, s.st) }

// Policies is the live policy set.
func (s *Service) Policies() *Set { return s.set }

func (s *Service) campaign(id int64) (store.RewardCampaign, bool) {
	for _, c := range s.set.Campaigns() {
		if c.ID == id {
			return c, true
		}
	}
	return store.RewardCampaign{}, false
}

// Hint tells the engine something about this user changed (went live,
// sat down, left, gift). Never blocks the caller; a full channel is a
// dropped hint, which the due-sweeper covers within its interval.
func (s *Service) Hint(userID int64) {
	if s == nil || userID == 0 {
		return
	}
	select {
	case s.hints <- userID:
	default:
		s.m.HintsDropped.Add(1)
	}
}

// GiftTx gives the gift transaction its reward inputs: the business day
// the gift belongs to and the dirty mask / debounce. A zero day means the
// engine is off or no active campaign has gift conditions, so the gift
// path writes nothing extra.
func (s *Service) GiftTx(now time.Time) (time.Time, int, time.Duration) {
	if s == nil || !s.Enabled() {
		return time.Time{}, 0, 0
	}
	mask := 0
	for _, cid := range s.set.ActiveCampaigns(now) {
		if p := s.set.Current(cid, now); p != nil && p.Cond != nil {
			mask |= p.Cond.dirtyMask()
		}
	}
	// Metrics are kept even without conditions so a campaign added later
	// has history; the dirty marker is only worth writing when a condition
	// can actually change.
	deb := time.Duration(s.settings.Int(KeyDirtyDebounceMs, 2000)) * time.Millisecond
	return s.Calendar().DayOf(now).Date(), mask, deb
}

// Calendar is the Live Time business calendar (tz + day start): every
// reward day, week, month and displayed timestamp follows it.
func (s *Service) Calendar() livetime.Calendar { return s.time.Calendar() }

// Run starts every worker and blocks until ctx is done.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	run := func(name string, fn func(context.Context)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					slog.Error("rewards: worker panic", "worker", name, "panic", r)
				}
			}()
			fn(ctx)
		}()
	}
	run("hints", s.runHints)
	run("scheduler", s.runScheduler)
	run("sweeper", s.runSweeper)
	run("events", s.runEvents)
	run("dirty", s.runDirty)
	run("deliver", s.runDeliver)
	run("outbox", s.runOutbox)
	run("reconcile", s.runReconcile)
	run("repair", s.runRepair)
	run("reload", s.runReload)
	wg.Wait()
}

func (s *Service) runReload(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Reload(ctx); err != nil {
				slog.Warn("rewards: reload", "err", err)
			}
		}
	}
}

// evaluate is the worker-side wrapper: enabled check, metrics, scheduling
// of the next wake from the result, errors logged (never fatal).
func (s *Service) evaluate(ctx context.Context, userID int64, source string) {
	if !s.Enabled() {
		return
	}
	s.m.Evaluations.Add(1)
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := s.EvaluateUser(cctx, userID, source, false)
	if err != nil {
		s.m.EvalErrors.Add(1)
		slog.Warn("rewards: evaluate", "user", userID, "source", source, "err", err)
		s.sched.schedule(userID, time.Now().Add(time.Duration(s.settings.Int(KeySchedulerBackoff, 20))*time.Second))
		return
	}
	s.m.Issued.Add(int64(len(res.Issued)))
	s.m.Blocked.Add(int64(res.Blocked))
	s.m.Reached.Add(int64(res.Reached))
	for _, l := range res.Issued {
		s.afterIssue(l)
	}
	if !res.NextDue.IsZero() && res.Live {
		s.sched.schedule(userID, res.NextDue)
	} else {
		s.sched.cancel(userID)
	}
}

// afterIssue runs after the commit: wallet fan-out to every open surface.
func (s *Service) afterIssue(l store.RewardLedgerRow) {
	if l.Status != LedIssued || s.wallets == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	bal, err := s.st.GetBalance(ctx, l.UserID)
	if err != nil {
		return
	}
	s.wallets.BalanceMoved(l.UserID, bal)
}

func (s *Service) finding(ctx context.Context, f store.RewardFinding) {
	f.ID = s.ids()
	if _, err := s.st.InsertRewardFinding(ctx, f); err != nil {
		slog.Warn("rewards: finding", "kind", f.Kind, "err", err)
	}
}

// setting helpers
func (s *Service) dur(key string, defSec int) time.Duration {
	v := s.settings.Int(key, defSec)
	if v < 1 {
		v = defSec
	}
	return time.Duration(v) * time.Second
}
