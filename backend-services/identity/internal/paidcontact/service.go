// Package paidcontact charges a sender for messaging or calling a receiver.
// Rates come from admin role-to-role rules or, when the console allows it,
// the receiver's own price card. Every charge is one row plus wallet ledger
// entries written in the same transaction as the message (or the call
// minute), so money and record commit or roll back together. Free roles,
// promotional allowances, platform fee, direct-credit vs claim payout and
// notifications are all console settings (see Controls).
package paidcontact

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/settings"
	"xani.dev/identity/internal/store"
)

// Channel is what the sender is doing.
const (
	ChannelMessage = "message"
	ChannelAudio   = "audio"
	ChannelVideo   = "video"
)

// Price sources.
const (
	SourceNone     = "none"      // nothing applies: free
	SourceFreeRole = "free_role" // sender holds a free role
	SourceUser     = "user"      // receiver's own price card
	SourceAdmin    = "admin"     // console rule
)

// Wallets receives balance changes after commit so open surfaces update.
type Wallets interface {
	BalanceMoved(userID int64, b store.Balance)
}

// Notifier writes the optional inbox notice + push (best effort, post-commit).
type Notifier interface {
	Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error
	Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error
}

// Deps wires the service.
type Deps struct {
	Store    *store.Store
	IDs      func() int64
	Settings *settings.Cache
	Time     *livetime.Service
	Hub      *live.Hub
	Wallets  Wallets
	Notifier Notifier
}

// Service is the paid contact engine.
type Service struct {
	st       *store.Store
	ids      func() int64
	settings *settings.Cache
	time     *livetime.Service
	hub      *live.Hub
	wallets  Wallets
	notifier Notifier

	rules     cached[[]store.PaidRate]
	roles     *ttlMap[[]int16]
	userRates *ttlMap[userRateEntry]
	feeAcct   cached[int64]
}

type userRateEntry struct {
	rates store.PaidChannelRates
	ok    bool
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{
		st: d.Store, ids: d.IDs, settings: d.Settings, time: d.Time, hub: d.Hub,
		wallets: d.Wallets, notifier: d.Notifier,
		roles:     newTTLMap[[]int16](60*time.Second, 200_000),
		userRates: newTTLMap[userRateEntry](60*time.Second, 200_000),
	}
}

// Config is the live control panel.
func (s *Service) Config() Config { return Load(s.settings) }

// Enabled is the master switch (zero DB cost).
func (s *Service) Enabled() bool { return s.settings.Bool("paid_contact.enabled", false) }

// Calendar is the business calendar every window and promo period follows.
func (s *Service) Calendar() livetime.Calendar { return s.time.Calendar() }

// Run drives the expiry sweeper until ctx ends.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	s.expireTick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.expireTick(ctx)
		}
	}
}

// Invalidate drops cached rules after a console edit.
func (s *Service) Invalidate() { s.rules.reset() }

// InvalidateUser drops one user's cached roles and price card.
func (s *Service) InvalidateUser(userID int64) {
	s.roles.drop(userID)
	s.userRates.drop(userID)
}

// ─── pricing ─────────────────────────────────────────────────────────────────

// Price is what one unit of a channel costs the sender.
type Price struct {
	Amount int64  `json:"amount"`
	Unit   string `json:"unit"`   // message | conversation | call | minute
	Source string `json:"source"` // none | free_role | user | admin
	RuleID int64  `json:"rule_id,string,omitempty"`
	Label  string `json:"label,omitempty"`
}

// Free is whether nothing is charged.
func (p Price) Free() bool { return p.Amount <= 0 }

// Resolve decides what payer pays earner for one unit of channel. Order:
// master switch → payer's free role → receiver's own card (when allowed) →
// highest-priority matching admin rule → free. Groups (earner 0) are free.
func (s *Service) Resolve(ctx context.Context, payer, earner int64, channel string) (Price, error) {
	cfg := s.Config()
	return s.resolve(ctx, cfg, payer, earner, channel)
}

func (s *Service) resolve(ctx context.Context, cfg Config, payer, earner int64, channel string) (Price, error) {
	none := Price{Unit: defaultUnit(channel), Source: SourceNone}
	if !cfg.Enabled || payer <= 0 || earner <= 0 || payer == earner {
		return none, nil
	}
	payerRoles, err := s.rolesOf(ctx, payer)
	if err != nil {
		return none, err
	}
	if intersects(payerRoles, cfg.FreeRoleIDs) {
		return Price{Unit: defaultUnit(channel), Source: SourceFreeRole}, nil
	}
	var earnerRoles []int16
	loadedEarner := false
	if cfg.UserRatesEnabled {
		allowed := len(cfg.UserRateRoleIDs) == 0
		if !allowed {
			if earnerRoles, err = s.rolesOf(ctx, earner); err != nil {
				return none, err
			}
			loadedEarner = true
			allowed = intersects(earnerRoles, cfg.UserRateRoleIDs)
		}
		if allowed {
			ur, err := s.userRate(ctx, earner)
			if err != nil {
				return none, err
			}
			if ur.ok {
				return priceOf(ur.rates, channel, SourceUser, 0, ""), nil
			}
		}
	}
	rules, err := s.ruleList(ctx)
	if err != nil || len(rules) == 0 {
		return none, err
	}
	if !loadedEarner {
		if earnerRoles, err = s.rolesOf(ctx, earner); err != nil {
			return none, err
		}
	}
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		if (len(r.FromRoleIDs) == 0 || intersects(payerRoles, r.FromRoleIDs)) &&
			(len(r.ToRoleIDs) == 0 || intersects(earnerRoles, r.ToRoleIDs)) {
			return priceOf(r.PaidChannelRates, channel, SourceAdmin, r.ID, r.Label), nil
		}
	}
	return none, nil
}

func priceOf(c store.PaidChannelRates, channel, source string, ruleID int64, label string) Price {
	p := Price{Source: source, RuleID: ruleID, Label: label}
	switch channel {
	case ChannelAudio:
		p.Amount, p.Unit = c.AudioPrice, c.AudioUnit
	case ChannelVideo:
		p.Amount, p.Unit = c.VideoPrice, c.VideoUnit
	default:
		p.Amount, p.Unit = c.MessagePrice, c.MessageUnit
	}
	if p.Unit == "" {
		p.Unit = defaultUnit(channel)
	}
	return p
}

func defaultUnit(channel string) string {
	if channel == ChannelMessage {
		return "message"
	}
	return "minute"
}

func intersects(a, b []int16) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// HasAnyRole is whether the user holds any of the roles (cached).
func (s *Service) HasAnyRole(ctx context.Context, userID int64, roleIDs []int16) (bool, error) {
	if len(roleIDs) == 0 {
		return false, nil
	}
	mine, err := s.rolesOf(ctx, userID)
	if err != nil {
		return false, err
	}
	return intersects(mine, roleIDs), nil
}

func (s *Service) rolesOf(ctx context.Context, userID int64) ([]int16, error) {
	if v, ok := s.roles.get(userID); ok {
		return v, nil
	}
	v, err := s.st.UserCommissionRoleIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	s.roles.put(userID, v)
	return v, nil
}

func (s *Service) userRate(ctx context.Context, userID int64) (userRateEntry, error) {
	if v, ok := s.userRates.get(userID); ok {
		return v, nil
	}
	r, err := s.st.GetPaidUserRate(ctx, userID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		e := userRateEntry{}
		s.userRates.put(userID, e)
		return e, nil
	case err != nil:
		return userRateEntry{}, err
	}
	e := userRateEntry{rates: r.PaidChannelRates, ok: true}
	s.userRates.put(userID, e)
	return e, nil
}

func (s *Service) ruleList(ctx context.Context) ([]store.PaidRate, error) {
	return s.rules.get(30*time.Second, func() ([]store.PaidRate, error) {
		return s.st.ListPaidRates(ctx, false)
	})
}

func (s *Service) feeAccount(ctx context.Context, cfg Config) int64 {
	id, err := s.feeAcct.get(60*time.Second, func() (int64, error) {
		if u := cfg.FeeReceiver; u != "" {
			if id, err := s.st.UserIDByUsername(ctx, u); err == nil && id > 0 {
				return id, nil
			}
		}
		return s.st.FirstUserWithRole(ctx, "administrator")
	})
	if err != nil {
		return 0
	}
	return id
}

// ─── promo ───────────────────────────────────────────────────────────────────

// PromoLeft is the payer's remaining free units this period.
type PromoLeft struct {
	MessagesLeft int       `json:"messages_left"`
	MinutesLeft  int       `json:"minutes_left"`
	Period       string    `json:"period"`
	ResetsAt     time.Time `json:"resets_at"`
	EndsAt       string    `json:"ends_at,omitempty"`
}

func (s *Service) promoPeriod(cfg Config, now time.Time) (key string, resetsAt time.Time) {
	cal := s.Calendar()
	day := cal.DayOf(now)
	switch cfg.PromoPeriod {
	case "week":
		w := cal.WeekOf(day)
		return "w:" + w.String(), cal.End(w.AddDays(6))
	case "month":
		m := livetime.MonthOf(day)
		return "m:" + strconv.Itoa(m.Y) + "-" + pad2(m.M), cal.Start(livetime.NextMonth(m))
	default:
		return "d:" + day.String(), cal.End(day)
	}
}

// PromoFor reports the payer's remaining allowance (nil when no promotion
// is running).
func (s *Service) PromoFor(ctx context.Context, cfg Config, userID int64, now time.Time) (*PromoLeft, error) {
	if !cfg.PromoActive(now) {
		return nil, nil
	}
	key, resets := s.promoPeriod(cfg, now)
	msgs, mins, err := s.st.PromoUsage(ctx, userID, key)
	if err != nil {
		return nil, err
	}
	out := &PromoLeft{
		MessagesLeft: max(cfg.PromoFreeMessages-msgs, 0),
		MinutesLeft:  max(cfg.PromoFreeMinutes-mins, 0),
		Period:       cfg.PromoPeriod, ResetsAt: resets,
	}
	if !cfg.PromoEndsAt.IsZero() {
		out.EndsAt = cfg.PromoEndsAt.UTC().Format(time.RFC3339)
	}
	return out, nil
}

// ─── small caches ────────────────────────────────────────────────────────────

// cached is one value refreshed lazily after a TTL (singleflight-ish: a
// refresh error returns the stale value when there is one).
type cached[T any] struct {
	mu  sync.Mutex
	v   T
	at  time.Time
	set bool
}

func (c *cached[T]) get(ttl time.Duration, load func() (T, error)) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.set && time.Since(c.at) < ttl {
		return c.v, nil
	}
	v, err := load()
	if err != nil {
		if c.set {
			return c.v, nil
		}
		return v, err
	}
	c.v, c.at, c.set = v, time.Now(), true
	return v, nil
}

func (c *cached[T]) reset() {
	c.mu.Lock()
	c.set = false
	c.mu.Unlock()
}

// ttlMap is a bounded per-user cache: entries expire after ttl and the whole
// map is dropped when it outgrows max, so memory stays flat in a long run.
type ttlMap[T any] struct {
	mu  sync.Mutex
	ttl time.Duration
	max int
	m   map[int64]ttlEntry[T]
}

type ttlEntry[T any] struct {
	v  T
	at time.Time
}

func newTTLMap[T any](ttl time.Duration, max int) *ttlMap[T] {
	return &ttlMap[T]{ttl: ttl, max: max, m: make(map[int64]ttlEntry[T], 1024)}
}

func (t *ttlMap[T]) get(k int64) (T, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.m[k]
	if !ok || time.Since(e.at) > t.ttl {
		var zero T
		return zero, false
	}
	return e.v, true
}

func (t *ttlMap[T]) put(k int64, v T) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.m) >= t.max {
		t.m = make(map[int64]ttlEntry[T], 1024)
	}
	t.m[k] = ttlEntry[T]{v: v, at: time.Now()}
}

func (t *ttlMap[T]) drop(k int64) {
	t.mu.Lock()
	delete(t.m, k)
	t.mu.Unlock()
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
		slog.Error("paidcontact: "+what, "err", err)
	}
}
