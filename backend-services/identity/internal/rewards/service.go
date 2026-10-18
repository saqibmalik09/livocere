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
	"fmt"
	"hash/fnv"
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
	// Gift-level ladder, snapshot path and audit (migration 00069).
	ProgressSnapshotHit, ProgressSnapshotMiss, ProgressPushes atomic.Int64
	ReconcileCandidates, Purged                                atomic.Int64
	ByState                                                    sync.Map // state → *atomic.Int64
	BySource                                                   sync.Map // source|asset → *atomic.Int64
	ByTier                                                     sync.Map // tier kind | block reason → *atomic.Int64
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

type tierVec struct{ m *Metrics }

func (v tierVec) WithLabelValues(k string) labelled { return labelled{m: v.m, mp: &v.m.ByTier, key: k} }

type metricsView struct {
	thresholds   stateVec
	issued       sourceVec
	issueDelay   delayObs
	duplicates   counter
	tierResolved tierVec // key: tier kind
	tierBlocked  tierVec // key: block reason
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

	// Realtime progress dedupe: last pushed snapshot hash per (user, campaign).
	lastProgress  sync.Map
	lastProgressN atomic.Int64
	// lastDeepDay: business day (unix of its date) of the last deep reconcile.
	lastDeepDay atomic.Int64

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
		tierResolved: tierVec{&s.m}, tierBlocked: tierVec{&s.m},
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

// FaceVerified wakes one user's evaluation after their face identity is
// approved (auto-approve or an operator's decision): a reached hour that a
// FACE_VERIFIED rule left blocked is re-judged within the dirty debounce
// instead of waiting for the next sweep. Writes nothing when no active
// campaign carries the rule. Never fails the caller.
func (s *Service) FaceVerified(ctx context.Context, userID int64) {
	if s == nil || userID == 0 || !s.Enabled() {
		return
	}
	now := time.Now()
	need := false
	for _, cid := range s.set.ActiveCampaigns(now) {
		if p := s.set.Current(cid, now); p != nil && p.dirtyMask()&DirtyFace != 0 {
			need = true
			break
		}
	}
	if !need {
		return
	}
	deb := time.Duration(s.settings.Int(KeyDirtyDebounceMs, 2000)) * time.Millisecond
	if err := store.MarkRewardDirty(ctx, s.st.Pool(), userID, DirtyFace, deb); err != nil {
		slog.Warn("rewards: face dirty mark", "user", userID, "err", err)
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
		if p := s.set.Current(cid, now); p != nil {
			mask |= p.dirtyMask()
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

// progressPusher is the optional realtime side of a Notifier (HubNotifier
// has it; tests and headless deployments need not).
type progressPusher interface {
	Progress(userID int64, revision int64, status any)
}

// pushProgress sends a changed campaign snapshot to a live user's hub
// stream. The snapshot is hashed without its timestamps so a pass that
// changed nothing visible (same level, same hour, same reason) is not
// pushed; the per-user last hash lives in a bounded map (hosts live now).
func (s *Service) pushProgress(userID int64, st CampaignStatus) {
	p, ok := s.notifier.(progressPusher)
	if !ok {
		return
	}
	key := progressKey{userID, st.CampaignID}
	h := progressHash(st)
	if prev, seen := s.lastProgress.Load(key); seen && prev.(uint64) == h {
		return
	}
	s.lastProgress.Store(key, h)
	if n := s.lastProgressN.Add(1); n > progressHashCap {
		// Bounded: drop the whole map rather than grow. The only cost is one
		// extra push per live host after the reset.
		s.lastProgress.Range(func(k, _ any) bool { s.lastProgress.Delete(k); return true })
		s.lastProgressN.Store(0)
	}
	s.m.ProgressPushes.Add(1)
	p.Progress(userID, st.Revision, st)
}

type progressKey struct{ user, campaign int64 }

// progressHashCap bounds the dedupe map (~32 B per entry).
const progressHashCap = 1 << 20

// progressHash covers what the HUD renders; computed_at / revision /
// next_due_at are excluded so time passing alone does not push.
func progressHash(st CampaignStatus) uint64 {
	h := fnv.New64a()
	w := func(parts ...any) {
		for _, p := range parts {
			fmt.Fprint(h, p, '|')
		}
	}
	w(st.Eligible, st.Reason, st.NextMs, st.NextAmount, st.NextAsset, st.Count, len(st.Pending), st.Stale)
	for _, p := range st.Pending {
		w(p.ThresholdMs, p.Status, p.Reason)
	}
	if l := st.Ladder; l != nil {
		w(l.TierKey, l.Rate, l.ReceivedDiamonds, l.RemainingDiamonds, l.HoursPaidToday, l.TodayTotal, l.Unlocked, l.NewHost)
	}
	return h.Sum64()
}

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
	run("purge", s.runPurge)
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

// diamondsSince is when the daily gift cache started carrying the
// receiver's diamonds (reward.ladder_diamonds_since, written by migration
// 00071). Ladder windows starting earlier read the gift ledger instead.
// Zero (missing or unparsable) = trust the cache.
func (s *Service) diamondsSince() time.Time {
	v := s.settings.String(KeyLadderDiamondsSince, "")
	if v == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}
	}
	return t
}
