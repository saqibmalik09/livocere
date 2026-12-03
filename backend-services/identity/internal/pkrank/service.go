// Package pkrank runs the PK winning ranking: admin-configured stages on
// how many eligible Random-PK wins a host has stacked up, and a snap-style
// daily streak surfaced on the profile. The engine is modelled on
// internal/gamerank: one ledger entry per rung with an idempotency ref, two
// grading paths (on-demand from an API read, and a bounded sweeper) that
// collide safely in the database, and a transparent monthly / lifetime
// projection.
//
// Only Random PK counts. broadcast/pk.go marks a battle as random = true
// when it was paired by PairRandomPk; a friend-PK finish flows through the
// sink too but is dropped by evaluate.go, so friend PK sees no behaviour
// change.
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
	keyEnabled      = "pk.rank.enabled"
	keyRandomDur    = "pk.random.duration_sec"
	keyRandomTO     = "pk.random.pair_timeout_sec"
	keyRandomPool   = "pk.random.pool_size"
	keyRandomCandTO = "pk.random.candidate_ttl_sec"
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
	wg.Wait()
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
