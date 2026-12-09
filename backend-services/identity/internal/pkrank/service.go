// Package pkrank runs the PK winning ranking: admin-configured stages on
// how many eligible Random-PK wins a host has stacked up, and a snap-style
// daily streak surfaced on the profile. The engine is modelled on
// internal/gamerank: one ledger entry per rung with an idempotency ref, two
// grading paths (on-demand from an API read, and a bounded sweeper) that
// collide safely in the database, and a daily (or N-day) cycle projection.
//
// Only Random PK counts. broadcast/pk.go marks a battle as random = true
// when it was paired by PairRandomPk; a friend-PK finish flows through the
// sink too but is dropped by evaluate.go, so friend PK sees no behaviour
// change. Every Random PK finish is written to pk_wins (win, loss, draw,
// cancelled) with a skip_reason when it did not move the ladder.
//
// Cost at 2B-user scale: the hot path is one insert per counted win (idempotent
// on (pk_id, round, user_id)) plus one upsert into pk_streaks. No per-gift
// lookup; the fighting-time counters live as atomics on pkBattle and travel
// to the sink in the finish event. The ladder is cached in process for a
// minute (same as gamerank), bounded at maxLevels.
package pkrank

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
)

// Wallets receives balance changes after commit so open surfaces update
// without a refresh (the profile hub's wallet frame).
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Notifier tells a host a reward landed (best effort, post-commit).
type Notifier interface {
	Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error
	Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Time     *livetime.Service
	Settings *settings.Cache
	Wallets  Wallets
	Notifier Notifier
}

// Service is the PK winning ranking engine.
type Service struct {
	st       *store.Store
	ids      func() int64
	time     *livetime.Service
	cache    *settings.Cache
	wallets  Wallets
	notifier Notifier

	mu       sync.Mutex
	ladder   []store.PkRankLevel // enabled only, lowest rung first
	ladderAt time.Time

	evalMu   sync.Mutex
	lastEval map[int64]time.Time
}

// Setting keys. Kept in sync with the defaults seeded by 00104_pk_rank.sql.
const (
	keyEnabled        = "pk.rank.enabled"
	keyRewardCurrency = "pk.rank.reward_currency"
	keyRandomDur      = "pk.random.duration_sec"
	keyRandomTO       = "pk.random.pair_timeout_sec"
	keyRandomPool     = "pk.random.pool_size"
	keyRandomCandTO   = "pk.random.candidate_ttl_sec"
	keyCycleDays      = "pk.rank.cycle_days"
	keyCycleAnchor    = "pk.rank.cycle_anchor"
)

const (
	ladderTTL    = time.Minute
	evalThrottle = 2 * time.Minute
	sweepEvery   = 10 * time.Minute
	// sweepWindow is how far back a host still counts as active; past this
	// they are graded only when they open the dashboard themselves.
	sweepWindow = 30 * 24 * time.Hour
	// streakSweepEvery: how often the idle-day sweeper runs. The sweep is
	// idempotent and bounded (SweepPkStreakIdle), so an extra pass is cheap.
	streakSweepEvery = 30 * time.Minute
	evalMapCap       = 100_000
	maxLevels        = 50
	// RandomDurationSecDefault is the exact duration a Random PK must run
	// for a win to count. 5 min per the product spec.
	RandomDurationSecDefault = 300
	// MinRandomDurationGrace is the wobble allowed on duration_sec. A PK ends
	// via timer most of the time but can end 1-2 s early on /pk/end; we
	// refuse anything shorter than (RandomDurationSecDefault - grace).
	MinRandomDurationGrace = 2
	// LevelsMaxExpiryDays caps the per-level claim-expiry setting.
	LevelsMaxExpiryDays = 3650
	// CycleDaysDefault is the length of one ranking cycle. 1 = a daily
	// ladder: hosts climb stages during the day, are paid once for the
	// highest stage they reached, then start again at Stage 1 tomorrow.
	CycleDaysDefault = 1
	// CycleDaysMax bounds the setting so a typo cannot park every host on a
	// cycle that never ends.
	CycleDaysMax = 366
	// cycleAnchorDefault is the date cycle 1 begins on (accounting-day
	// label). Must match the seed in 00105_pk_rank_cycle.sql.
	cycleAnchorDefault = "2026-01-01"
	// settleEvery is how often the settlement sweeper looks for hosts still
	// parked on a finished cycle. Settlement is idempotent, so a short period
	// only costs one bounded keyset query when there is nothing to do.
	settleEvery = 5 * time.Minute
)

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		st: d.Store, ids: d.IDs, time: d.Time, cache: d.Settings,
		wallets: d.Wallets, notifier: d.Notifier,
		lastEval: make(map[int64]time.Time),
	}
}

// Enabled reports the kill-switch (default on if unset).
func (s *Service) Enabled() bool {
	if s.cache == nil {
		return true
	}
	return s.cache.Bool(keyEnabled, true)
}

// RewardCurrencyPolicy is the dashboard payout policy: "stage" (each stage
// uses its own wallet) or coins / diamonds / beans (every stage grant uses
// that wallet). Invalid / empty reads as "stage".
func (s *Service) RewardCurrencyPolicy() string {
	if s.cache == nil {
		return "stage"
	}
	c := strings.ToLower(strings.TrimSpace(s.cache.String(keyRewardCurrency, "stage")))
	if c == "stage" || validCurrency(c) {
		return c
	}
	return "stage"
}

// PayCurrency is the wallet a grant actually credits. A coins/diamonds/beans
// policy wins; "stage" (or empty) uses [levelCurrency], then coins.
func (s *Service) PayCurrency(levelCurrency string) string {
	pol := s.RewardCurrencyPolicy()
	if validCurrency(pol) {
		return pol
	}
	if validCurrency(levelCurrency) {
		return levelCurrency
	}
	return "coins"
}

// RandomDurationSec is the exact duration Random PK must run, from settings.
func (s *Service) RandomDurationSec() int {
	if s.cache == nil {
		return RandomDurationSecDefault
	}
	v := s.cache.Int(keyRandomDur, RandomDurationSecDefault)
	if v <= 0 || v > 3600 {
		return RandomDurationSecDefault
	}
	return v
}

// RandomPairTimeoutSec is how long PairRandomPk waits for someone to accept.
func (s *Service) RandomPairTimeoutSec() int {
	if s.cache == nil {
		return 60
	}
	v := s.cache.Int(keyRandomTO, 60)
	if v <= 0 || v > 300 {
		return 60
	}
	return v
}

// RandomPoolSize is how many candidate hosts PairRandomPk considers.
func (s *Service) RandomPoolSize() int {
	if s.cache == nil {
		return 20
	}
	v := s.cache.Int(keyRandomPool, 20)
	if v <= 0 || v > 200 {
		return 20
	}
	return v
}

// RandomCandidateTTLSec is how long an offer waits on one candidate.
func (s *Service) RandomCandidateTTLSec() int {
	if s.cache == nil {
		return 3
	}
	v := s.cache.Int(keyRandomCandTO, 3)
	if v <= 0 || v > 30 {
		return 3
	}
	return v
}

// CycleDays is the configured cycle length, clamped to something sane.
func (s *Service) CycleDays() int {
	if s.cache == nil {
		return CycleDaysDefault
	}
	v := s.cache.Int(keyCycleDays, CycleDaysDefault)
	if v < 1 || v > CycleDaysMax {
		return CycleDaysDefault
	}
	return v
}

// cycleAnchor is the UTC midnight cycle 1 starts from. A bad or missing
// setting falls back to the seeded default rather than to "now", which would
// silently re-cut every cycle boundary on each restart.
func (s *Service) cycleAnchor() time.Time {
	raw := cycleAnchorDefault
	if s.cache != nil {
		if v := strings.TrimSpace(s.cache.String(keyCycleAnchor, cycleAnchorDefault)); v != "" {
			raw = v
		}
	}
	t, err := time.ParseInLocation("2006-01-02", raw, time.UTC)
	if err != nil {
		t, _ = time.ParseInLocation("2006-01-02", cycleAnchorDefault, time.UTC)
	}
	return t
}

// calendar is the live-time accounting day (IANA tz + day_start). "Today"
// for the ladder is the same day hosts already see on live-time rewards.
func (s *Service) calendar() livetime.Calendar {
	if s.time != nil {
		return s.time.Calendar()
	}
	return livetime.DefaultCalendar()
}

func (s *Service) cycleAnchorDay() livetime.Day {
	t := s.cycleAnchor()
	y, m, d := t.Date()
	return livetime.Day{Y: y, M: int(m), D: d}
}

// daysBetween is the number of calendar labels from `from` to `to`. Labels
// are compared as UTC midnights so DST does not stretch a day.
func daysBetween(from, to livetime.Day) int {
	a := time.Date(from.Y, time.Month(from.M), from.D, 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Y, time.Month(to.M), to.D, 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

// CycleNoAt is the cycle number covering `at`. Cycles are derived
// arithmetically from the anchor's accounting day instead of being
// scheduled, so there is no timer state to drift, a restart resumes on
// exactly the same boundary, and every node agrees on the current cycle
// without coordination.
//
// With cycle_days = 1 this is just "which live-time day is it": hosts
// climb stages during that day, settlement pays the highest stage once,
// and the next day is Stage 1 again.
//
// Cycle 1 is the first window at or after the anchor; anything before the
// anchor is cycle 0 and is never settled (it predates the feature).
func (s *Service) CycleNoAt(at time.Time) int {
	anchor := s.cycleAnchorDay()
	atDay := s.calendar().DayOf(at)
	if atDay.Before(anchor) {
		return 0
	}
	days := daysBetween(anchor, atDay)
	if days < 0 {
		return 0
	}
	return days/s.CycleDays() + 1
}

// CurrentCycle is the cycle number right now.
func (s *Service) CurrentCycle() int { return s.CycleNoAt(time.Now()) }

// CycleWindow is the start (inclusive) and end (exclusive) of a cycle in
// the live-time calendar, so a daily ladder closes at day_start, not UTC
// midnight.
func (s *Service) CycleWindow(cycle int) (time.Time, time.Time) {
	cal := s.calendar()
	anchor := s.cycleAnchorDay()
	if cycle < 1 {
		return time.Time{}, cal.Start(anchor)
	}
	days := s.CycleDays()
	startDay := anchor.AddDays((cycle - 1) * days)
	return cal.Start(startDay), cal.Start(startDay.AddDays(days))
}

// Ladder returns enabled levels, lowest rung first, cached for a minute.
// Stale copy survives a read error: the dashboard must still draw.
func (s *Service) Ladder(ctx context.Context) ([]store.PkRankLevel, error) {
	s.mu.Lock()
	if time.Since(s.ladderAt) < ladderTTL {
		l := s.ladder
		s.mu.Unlock()
		return l, nil
	}
	stale := s.ladder
	s.mu.Unlock()

	all, err := s.st.ListPkRankLevels(ctx, false)
	if err != nil {
		if stale != nil {
			return stale, nil
		}
		return nil, err
	}
	live := make([]store.PkRankLevel, 0, len(all))
	for _, l := range all {
		if l.Enabled {
			live = append(live, l)
		}
		if len(live) == maxLevels {
			break
		}
	}
	s.mu.Lock()
	s.ladder, s.ladderAt = live, time.Now()
	s.mu.Unlock()
	return live, nil
}

// InvalidateLadder drops the cache after an admin write.
func (s *Service) InvalidateLadder() {
	s.mu.Lock()
	s.ladderAt = time.Time{}
	s.mu.Unlock()
}

// Standing is where a host sits on the ladder, derived from their lifetime
// counted wins against the live ladder.
type Standing struct {
	Level   int    `json:"level"`
	LevelID int64  `json:"level_id,string"`
	Title   string `json:"title,omitempty"`
	// CurrentWins / NextWins are the ladder thresholds either side of this
	// host's lifetime wins, so the progress bar has a start and an end
	// without a second lookup. NextWins == 0 means the top is reached.
	CurrentWins int    `json:"current_wins"`
	NextLevel   int    `json:"next_level,omitempty"`
	NextTitle   string `json:"next_title,omitempty"`
	NextWins    int    `json:"next_wins"`
	Remaining   int    `json:"remaining"`
}

// StandingOf is the highest rung `wins` has cleared, plus the next one.
// The ladder must be ascending by wins_at_least (the store orders it).
func StandingOf(ladder []store.PkRankLevel, wins int) Standing {
	var out Standing
	for i, l := range ladder {
		if wins >= l.WinsAtLeast {
			out.Level, out.LevelID, out.Title, out.CurrentWins = i+1, l.ID, l.Title, l.WinsAtLeast
			continue
		}
		out.NextLevel, out.NextTitle, out.NextWins = i+1, l.Title, l.WinsAtLeast
		out.Remaining = l.WinsAtLeast - wins
		break
	}
	return out
}

// Run starts the background workers and blocks until ctx is done. Every
// worker is idempotent: grants collide on idem_key, wallet credits collide
// on the ref, so a crash anywhere re-runs safely.
func (s *Service) Run(ctx context.Context) {
	var wg sync.WaitGroup
	run := func(every time.Duration, fn func(context.Context)) {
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
	}
	run(sweepEvery, s.sweepTick)
	run(streakSweepEvery, s.streakSweepTick)
	run(10*time.Minute, s.expireTick)
	run(settleEvery, s.settleTick)
	wg.Wait()
}

// settleTick pays out every host still parked on a finished cycle and resets
// them onto the current one. Runs in bounded keyset pages.
//
// Settlement is also triggered inline by the win path (a host who fights
// again before this tick runs must not lose last cycle's reward), so this
// worker exists for hosts who simply stop playing. Both paths call
// SettleUser, whose grant is keyed per cycle — whoever gets there first
// pays, the other inserts nothing.
func (s *Service) settleTick(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	cycle := s.CurrentCycle()
	if cycle < 1 {
		return
	}
	var after int64
	for {
		rows, err := s.st.PkStreaksToSettle(ctx, cycle, after, 200)
		if err != nil {
			logErr("settle page", err)
			return
		}
		if len(rows) == 0 {
			return
		}
		for _, r := range rows {
			if ctx.Err() != nil {
				return
			}
			if err := s.SettleUser(ctx, r.UserID, cycle); err != nil {
				logErr("settle "+fmtID(r.UserID), err)
			}
		}
		after = rows[len(rows)-1].UserID
	}
}

// SettleUser closes out whatever cycle one host is parked on: it pays a
// single reward for the stage they actually reached, then zeroes their
// progress onto `cycle`.
//
// Only one reward is granted — the stage reached, not every stage below it.
// A host who ends a cycle on Stage 6 is paid Stage 6's reward once.
//
// Safe to run twice and safe to race: the grant carries a per-cycle
// idempotency key, and the reset is conditional on the row still being on an
// older cycle, so a concurrent win cannot have its counters wiped.
func (s *Service) SettleUser(ctx context.Context, userID int64, cycle int) error {
	cur, err := s.st.GetPkStreak(ctx, userID)
	if err != nil {
		return err
	}
	if cur.CycleNo >= cycle {
		return nil // already settled onto this cycle (or newer)
	}
	// cycle_no = 0 is a host whose progress predates cycles. Under the old
	// rules every stage they cleared was already paid the moment they
	// cleared it, so settling them would pay the top stage a second time.
	// They reset onto the current cycle with no grant and climb from there.
	// A host with no wins has nothing to settle either way.
	if cur.LifetimeWins > 0 && cur.CycleNo > 0 {
		ladder, err := s.Ladder(ctx)
		if err != nil {
			return err
		}
		standing := StandingOf(ladder, cur.LifetimeWins)
		if standing.Level > 0 {
			now, err := s.st.DBNow(ctx)
			if err != nil {
				return err
			}
			level := ladder[standing.Level-1]
			if err := s.grantLevel(ctx, level, standing.Level, userID,
				cur.LifetimeWins, cur.CycleNo, now); err != nil {
				// Leave the row on the old cycle so the next pass retries the
				// payout instead of resetting an unpaid host to zero.
				return err
			}
		}
	}
	return s.st.ResetPkStreakCycle(ctx, s.st.Pool(), userID, cycle)
}

// MaybeEvaluate grades one host at most once per throttle window. Called when
// a host opens their rank surface; best effort â€” misses are caught by the
// sweeper.
func (s *Service) MaybeEvaluate(ctx context.Context, userID int64) {
	now := time.Now()
	s.evalMu.Lock()
	if t, ok := s.lastEval[userID]; ok && now.Sub(t) < evalThrottle {
		s.evalMu.Unlock()
		return
	}
	if len(s.lastEval) >= evalMapCap {
		s.lastEval = make(map[int64]time.Time)
	}
	s.lastEval[userID] = now
	s.evalMu.Unlock()

	if err := s.Grade(ctx, userID); err != nil {
		logErr("grade "+fmtID(userID), err)
	}
}

// sweepTick grades hosts who won a Random PK recently, in bounded keyset
// pages, so rungs land for hosts who never open the dashboard.
func (s *Service) sweepTick(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return
	}
	since := time.Now().UTC().Add(-sweepWindow)
	var after int64
	for {
		users, err := s.st.PkRankActiveSince(ctx, since, after, 200)
		if err != nil {
			logErr("sweep page", err)
			return
		}
		if len(users) == 0 {
			return
		}
		for _, id := range users {
			if ctx.Err() != nil {
				return
			}
			if err := s.Grade(ctx, id); err != nil {
				logErr("sweep grade "+fmtID(id), err)
			}
		}
		after = users[len(users)-1]
	}
}

// streakSweepTick breaks streaks for hosts whose last counted win is older
// than yesterday (UTC). Idempotent, bounded per call.
func (s *Service) streakSweepTick(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	today := time.Now().UTC()
	for {
		n, err := s.st.SweepPkStreakIdle(ctx, today, 1000)
		if err != nil {
			logErr("streak sweep", err)
			return
		}
		if n < 1000 {
			return
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// expireTick sweeps lapsed claimables in bounded batches.
func (s *Service) expireTick(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	for {
		n, err := s.st.ExpirePkRankRewards(ctx, now, 500)
		if err != nil {
			logErr("expire", err)
			return
		}
		if n < 500 {
			return
		}
	}
}

func fmtID(id int64) string { return strconv.FormatInt(id, 10) }

func logErr(what string, err error) {
	if err != nil {
		slog.Error("pkrank: "+what, "err", err)
	}
}
