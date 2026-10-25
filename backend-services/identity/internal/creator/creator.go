// Package creator runs the creator rewards program: viewers gift feed posts
// (through the gifting engine, which writes the projections), and this
// service grants milestone bonuses — "reach X views / likes / comments /
// shares / gift value / followers → Y" — defined by admins as data in
// creator_reward_rules.
//
// Evaluation is deliberately cheap at 2B-user scale: rules are cached in
// process for a minute; a per-user throttle means opening the creator screen
// evaluates at most once every two minutes however often it is tapped; the
// store pass itself is bounded (indexed account sums plus the latest 200
// posts); and a background sweeper catches creators who never open the
// screen, walking recent earners in keyset slices every ten minutes. Granting
// is idempotent in the database, so overlap between the on-demand path and
// the sweeper can never double-pay.
package creator

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
)

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	Settings *settings.Cache
	IDs      func() int64
}

// Service evaluates milestone rules and owns their in-process cache.
type Service struct {
	st       *store.Store
	settings *settings.Cache
	ids      func() int64

	mu      sync.Mutex
	rules   []store.CreatorRule // enabled only
	rulesAt time.Time

	evalMu   sync.Mutex
	lastEval map[int64]time.Time
}

const (
	rulesTTL     = time.Minute
	evalThrottle = 2 * time.Minute
	sweepEvery   = 10 * time.Minute
	sweepWindow  = 30 * 24 * time.Hour // creators with gifts in the last 30 days
	// lastEval is a working set, not a registry: past this size, forget and
	// let the throttle warm up again rather than grow without bound.
	evalMapCap = 100_000
)

// New builds the service.
func New(d Deps) *Service {
	return &Service{st: d.Store, settings: d.Settings, ids: d.IDs, lastEval: make(map[int64]time.Time)}
}

// Enabled is the program's master switch (creator.enabled).
func (s *Service) Enabled() bool { return s.settings.Bool("creator.enabled", false) }

// Rules returns the enabled rules, cached for a minute. Admin edits call
// InvalidateRules, so the console sees its own change immediately.
func (s *Service) Rules(ctx context.Context) ([]store.CreatorRule, error) {
	s.mu.Lock()
	if time.Since(s.rulesAt) < rulesTTL {
		r := s.rules
		s.mu.Unlock()
		return r, nil
	}
	s.mu.Unlock()
	all, err := s.st.CreatorRules(ctx)
	if err != nil {
		return nil, err
	}
	enabled := make([]store.CreatorRule, 0, len(all))
	for _, r := range all {
		if r.Enabled {
			enabled = append(enabled, r)
		}
	}
	s.mu.Lock()
	s.rules, s.rulesAt = enabled, time.Now()
	s.mu.Unlock()
	return enabled, nil
}

// InvalidateRules drops the cache after an admin edit.
func (s *Service) InvalidateRules() {
	s.mu.Lock()
	s.rulesAt = time.Time{}
	s.mu.Unlock()
}

// MaybeEvaluate grants any newly-reached milestones for one creator, at most
// once per throttle window. Called when a creator opens their rewards
// surfaces; best effort — a miss is caught by the next call or the sweeper.
func (s *Service) MaybeEvaluate(ctx context.Context, userID int64) {
	if !s.Enabled() {
		return
	}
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

	if err := s.evaluate(ctx, userID); err != nil {
		slog.Error("creator: evaluate", "user", userID, "err", err)
	}
}

func (s *Service) evaluate(ctx context.Context, userID int64) error {
	rules, err := s.Rules(ctx)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	_, err = s.st.EvaluateCreator(ctx, userID, rules, time.Now().UTC(), s.ids)
	return err
}

// Run is the sweeper: every ten minutes it walks creators with recent gift
// activity in bounded slices and evaluates each, so milestones land even for
// creators who never open the app. Blocks until ctx is done.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(sweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.sweep(ctx)
		}
	}
}

func (s *Service) sweep(ctx context.Context) {
	if !s.Enabled() {
		return
	}
	rules, err := s.Rules(ctx)
	if err != nil || len(rules) == 0 {
		return
	}
	since := time.Now().UTC().Add(-sweepWindow)
	var after int64
	for {
		users, err := s.st.CreatorActiveSince(ctx, since, after, 200)
		if err != nil {
			slog.Error("creator: sweep page", "err", err)
			return
		}
		for _, id := range users {
			if ctx.Err() != nil {
				return
			}
			if _, err := s.st.EvaluateCreator(ctx, id, rules, time.Now().UTC(), s.ids); err != nil {
				slog.Error("creator: sweep evaluate", "user", id, "err", err)
			}
		}
		if len(users) < 200 {
			return
		}
		after = users[len(users)-1]
	}
}

// RuleLine renders one rule as the plain sentence creators read on the
// rewards screen ("Reach 10,000 views on a video → 500 coins").
func RuleLine(r store.CreatorRule) string {
	metric := map[string]string{
		"views": "views", "likes": "likes", "comments": "comments",
		"shares": "shares", "gift_value": "gift earnings", "followers": "followers",
	}[r.Metric]
	if metric == "" {
		metric = r.Metric
	}
	where := ""
	if r.Scope == 1 {
		switch r.PostKind {
		case 1:
			where = " on a video"
		case 2:
			where = " on a photo post"
		default:
			where = " on a post"
		}
	}
	var reward string
	if r.RewardKind == "percent_of_gifts" {
		reward = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(r.Amount)/100), "0"), ".") + "% of its gift earnings"
	} else {
		reward = fmt.Sprintf("%s %s", groupDigits(r.Amount), r.Currency)
	}
	line := fmt.Sprintf("Reach %s %s%s and earn %s.", groupDigits(r.Threshold), metric, where, reward)
	if r.Delivery == "claim" {
		line += " Claim it from your rewards."
	}
	return line
}

// groupDigits formats 1234567 as "1,234,567".
func groupDigits(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead > 0 {
		b.WriteString(s[:lead])
	}
	for i := lead; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
