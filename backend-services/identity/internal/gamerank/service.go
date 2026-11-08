// Package gamerank runs the game winning ranking: admin-configured levels on
// how much a player has WON in games, where reaching a level grants one
// reward.
//
// It is the role-commission engine applied to a different metric. The money
// moves exactly as commission's does — claim in the app, auto-claim on a
// business-calendar day of the month, or a direct credit at grant time —
// always as one wallet_entries row with an idempotency ref, and every grant
// is an immutable record that later config edits never rewrite.
//
// Cost at 2B-user scale: the winnings total is maintained in the same
// statement as the wallet credit (store.applyGameWinSQL), so no game request
// pays for ranking. The ladder is cached in process for a minute. Grading
// runs on demand when a player opens their rank surface (throttled, the way
// creator milestones are) and from a bounded sweeper over recent winners, so
// a level lands even for someone who never opens the screen. The database
// unique key on game_rank_rewards.idem_key makes the two paths overlap
// safely: a level can never be paid twice.
package gamerank

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Wallets receives balance changes after commit so open surfaces update
// without a refresh (the profile hub's wallet frame).
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Notifier tells a player a reward landed (best effort, post-commit).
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

// Service is the game winning ranking engine.
type Service struct {
	st       *store.Store
	ids      func() int64
	time     *livetime.Service
	wallets  Wallets
	notifier Notifier

	mu       sync.Mutex
	ladder   []store.GameRankLevel // enabled only, lowest rung first
	ladderAt time.Time

	evalMu   sync.Mutex
	lastEval map[int64]time.Time
}

const (
	ladderTTL    = time.Minute
	evalThrottle = 2 * time.Minute
	sweepEvery   = 10 * time.Minute
	// sweepWindow is how far back a winner still counts as active. Anyone who
	// won earlier is graded the moment they open their rank surface.
	sweepWindow = 30 * 24 * time.Hour
	// lastEval is a working set, not a registry: past this size, forget and
	// let the throttle warm up again rather than grow without bound.
	evalMapCap = 100_000
	// maxLevels bounds one ladder so grading a player is a fixed cost.
	maxLevels = 50
)

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		st: d.Store, ids: d.IDs, time: d.Time, wallets: d.Wallets, notifier: d.Notifier,
		lastEval: make(map[int64]time.Time),
	}
}

// Ladder returns the enabled levels, lowest rung first, cached for a minute.
// Admin writes call InvalidateLadder, so the console sees its own edit at
// once. A read error serves the stale copy rather than an error wall: a
// progress card must still draw.
func (s *Service) Ladder(ctx context.Context) ([]store.GameRankLevel, error) {
	s.mu.Lock()
	if time.Since(s.ladderAt) < ladderTTL {
		l := s.ladder
		s.mu.Unlock()
		return l, nil
	}
	stale := s.ladder
	s.mu.Unlock()

	all, err := s.st.ListGameRankLevels(ctx, false)
	if err != nil {
		if stale != nil {
			return stale, nil
		}
		return nil, err
	}
	live := make([]store.GameRankLevel, 0, len(all))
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

// Standing is where a player sits on the ladder, derived from their winnings
// against the live ladder. The phone never computes this.
type Standing struct {
	// Level is the rung number, 1 = the lowest; 0 = below the first rung.
	Level      int    `json:"level"`
	LevelID    int64  `json:"level_id,string"`
	Title      string `json:"title,omitempty"`
	CurrentMin int64  `json:"current_min"`
	// NextLevel / NextMin describe the only rung the progress bar climbs to;
	// NextMin 0 means the top of the ladder is reached (or none configured).
	NextLevel int    `json:"next_level,omitempty"`
	NextTitle string `json:"next_title,omitempty"`
	NextMin   int64  `json:"next_min"`
	Remaining int64  `json:"remaining"`
}

// StandingOf is the highest rung `winnings` has cleared, plus the next one.
// The ladder must be ascending by MinWinnings (the store orders it).
func StandingOf(ladder []store.GameRankLevel, winnings int64) Standing {
	var out Standing
	for i, l := range ladder {
		if winnings >= l.MinWinnings {
			out.Level, out.LevelID, out.Title, out.CurrentMin = i+1, l.ID, l.Title, l.MinWinnings
			continue
		}
		out.NextLevel, out.NextTitle, out.NextMin = i+1, l.Title, l.MinWinnings
		out.Remaining = l.MinWinnings - winnings
		break
	}
	return out
}

// Run starts the workers and blocks until ctx is done. Every worker is
// idempotent: grants collide on idem_key, credits collide on the wallet ref,
// so a crash anywhere re-runs safely.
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
	run(time.Hour, s.autoClaimTick)
	run(10*time.Minute, s.expireTick)
	wg.Wait()
}

// MaybeEvaluate grades one player, at most once per throttle window. Called
// when a player opens a surface that shows their rank; best effort — a miss
// is caught by the next call or by the sweeper.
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

// sweepTick walks players who won recently in bounded keyset slices and
// grades each, so levels land for people who never open the screen.
func (s *Service) sweepTick(ctx context.Context) {
	ladder, err := s.Ladder(ctx)
	if err != nil || len(ladder) == 0 {
		return
	}
	since := time.Now().UTC().Add(-sweepWindow)
	var after int64
	for {
		users, err := s.st.GameRankActiveSince(ctx, since, after, 200)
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

func fmtID(id int64) string { return strconv.FormatInt(id, 10) }

func logErr(what string, err error) {
	if err != nil {
		slog.Error("gamerank: "+what, "err", err)
	}
}
