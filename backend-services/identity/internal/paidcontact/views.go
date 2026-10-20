package paidcontact

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// RoleRef names one role in a policy line.
type RoleRef struct {
	ID    int16  `json:"id"`
	Title string `json:"title"`
}

// RuleView is one admin rule as the app explains it to a user: whether it
// makes them pay, earn, or both.
type RuleView struct {
	ID        int64     `json:"id,string"`
	Label     string    `json:"label"`
	Direction string    `json:"direction"`  // pay | earn | both
	FromRoles []RoleRef `json:"from_roles"` // empty = anyone
	ToRoles   []RoleRef `json:"to_roles"`   // empty = anyone
	store.PaidChannelRates
}

// Overview is GET /v1/me/paid-contact.
type Overview struct {
	Enabled        bool   `json:"enabled"`
	DebitCurrency  string `json:"debit_currency"`
	CreditCurrency string `json:"credit_currency"`
	FeeText        string `json:"fee_text,omitempty"`
	ClaimRequired  bool   `json:"claim_required"`
	ClaimExpiry    int    `json:"claim_expiry_days"`
	ShowRateBanner bool   `json:"show_rate_banner"`

	IsFreeRole  bool                    `json:"is_free_role"`
	CanSetOwn   bool                    `json:"can_set_own"`
	UserRateMax int64                   `json:"user_rate_max"`
	OwnRates    *store.PaidChannelRates `json:"own_rates,omitempty"`

	Rules   []RuleView        `json:"rules"`
	Promo   *PromoLeft        `json:"promo,omitempty"`
	Summary store.PaidSummary `json:"summary"`
}

// UserOverview assembles the app's paid chat & calls page.
func (s *Service) UserOverview(ctx context.Context, userID int64) (Overview, error) {
	cfg := s.Config()
	out := Overview{
		Enabled: cfg.Enabled, DebitCurrency: cfg.DebitCurrency, CreditCurrency: cfg.CreditCurrency,
		FeeText: cfg.FeeText(), ClaimRequired: cfg.ClaimRequired, ClaimExpiry: cfg.ClaimExpiryDays,
		ShowRateBanner: cfg.ShowRateBanner, UserRateMax: cfg.UserRateMax, Rules: []RuleView{},
	}
	if !cfg.Enabled {
		return out, nil
	}
	mine, err := s.rolesOf(ctx, userID)
	if err != nil {
		return out, err
	}
	out.IsFreeRole = intersects(mine, cfg.FreeRoleIDs)
	out.CanSetOwn = cfg.UserRatesEnabled && (len(cfg.UserRateRoleIDs) == 0 || intersects(mine, cfg.UserRateRoleIDs))
	if out.CanSetOwn {
		if ur, err := s.userRate(ctx, userID); err == nil && ur.ok {
			rates := ur.rates
			out.OwnRates = &rates
		}
	}
	rules, err := s.ruleList(ctx)
	if err != nil {
		return out, err
	}
	out.Rules, err = s.ruleViews(ctx, rules, mine)
	if err != nil {
		return out, err
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return out, err
	}
	if out.Promo, err = s.PromoFor(ctx, cfg, userID, now); err != nil {
		return out, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	out.Summary, err = s.st.PaidSummaryFor(ctx, userID,
		cal.Start(today), cal.Start(cal.WeekOf(today)), cal.Start(livetime.MonthOf(today)), now)
	return out, err
}

// ruleViews keeps the rules that touch the user (as payer, earner or both)
// and names their roles.
func (s *Service) ruleViews(ctx context.Context, rules []store.PaidRate, mine []int16) ([]RuleView, error) {
	ids := make([]int16, 0, 8)
	out := make([]RuleView, 0, len(rules))
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		pay := len(r.FromRoleIDs) == 0 || intersects(mine, r.FromRoleIDs)
		earn := len(r.ToRoleIDs) == 0 || intersects(mine, r.ToRoleIDs)
		if !pay && !earn {
			continue
		}
		dir := "both"
		if !earn {
			dir = "pay"
		} else if !pay {
			dir = "earn"
		}
		out = append(out, RuleView{ID: r.ID, Label: r.Label, Direction: dir, PaidChannelRates: r.PaidChannelRates,
			FromRoles: refs(r.FromRoleIDs), ToRoles: refs(r.ToRoleIDs)})
		ids = append(ids, r.FromRoleIDs...)
		ids = append(ids, r.ToRoleIDs...)
	}
	if len(ids) == 0 {
		return out, nil
	}
	titles, err := s.st.RoleTitles(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		name(out[i].FromRoles, titles)
		name(out[i].ToRoles, titles)
	}
	return out, nil
}

func refs(ids []int16) []RoleRef {
	out := make([]RoleRef, 0, len(ids))
	for _, id := range ids {
		out = append(out, RoleRef{ID: id})
	}
	return out
}

func name(rs []RoleRef, titles map[int16]string) {
	for i := range rs {
		if t, ok := titles[rs[i].ID]; ok {
			rs[i].Title = t
		} else {
			rs[i].Title = "Role " + strconv.Itoa(int(rs[i].ID))
		}
	}
}

// SetOwnRates saves the user's price card (only while the console allows it
// and the user holds an allowed role). Prices are capped by user_rate_max.
func (s *Service) SetOwnRates(ctx context.Context, userID int64, in store.PaidChannelRates) (store.PaidChannelRates, error) {
	cfg := s.Config()
	if !cfg.Enabled || !cfg.UserRatesEnabled {
		return in, httpx.E(http.StatusForbidden, "rate_not_allowed", "Setting your own rates is not enabled right now.")
	}
	if len(cfg.UserRateRoleIDs) > 0 {
		ok, err := s.HasAnyRole(ctx, userID, cfg.UserRateRoleIDs)
		if err != nil {
			return in, err
		}
		if !ok {
			return in, httpx.E(http.StatusForbidden, "rate_not_allowed", "Your role cannot set its own rates.")
		}
	}
	if err := ValidateRates(&in, cfg.UserRateMax); err != nil {
		return in, err
	}
	if err := s.st.UpsertPaidUserRate(ctx, store.PaidUserRate{UserID: userID, PaidChannelRates: in}); err != nil {
		return in, err
	}
	s.userRates.drop(userID)
	return in, nil
}

// ClearOwnRates removes the user's card (admin rules apply again).
func (s *Service) ClearOwnRates(ctx context.Context, userID int64) error {
	if err := s.st.DeletePaidUserRate(ctx, userID); err != nil {
		return err
	}
	s.userRates.drop(userID)
	return nil
}

// ValidateRates normalises units and bounds prices (max 0 = no cap).
func ValidateRates(r *store.PaidChannelRates, maxPrice int64) error {
	if r.MessageUnit == "" {
		r.MessageUnit = "message"
	}
	if r.AudioUnit == "" {
		r.AudioUnit = "minute"
	}
	if r.VideoUnit == "" {
		r.VideoUnit = "minute"
	}
	if r.MessageUnit != "message" && r.MessageUnit != "conversation" {
		return httpx.E(http.StatusBadRequest, "invalid_unit", "Message price must be per message or per conversation.")
	}
	if (r.AudioUnit != "call" && r.AudioUnit != "minute") || (r.VideoUnit != "call" && r.VideoUnit != "minute") {
		return httpx.E(http.StatusBadRequest, "invalid_unit", "Call price must be per call or per minute.")
	}
	for _, p := range []int64{r.MessagePrice, r.AudioPrice, r.VideoPrice} {
		if p < 0 {
			return httpx.E(http.StatusBadRequest, "invalid_price", "Prices cannot be negative.")
		}
		if maxPrice > 0 && p > maxPrice {
			return httpx.E(http.StatusBadRequest, "price_too_high",
				"The highest price allowed is "+strconv.FormatInt(maxPrice, 10)+".")
		}
		if p > 1_000_000_000 {
			return httpx.E(http.StatusBadRequest, "invalid_price", "That price is too large.")
		}
	}
	return nil
}

// ─── conversation quote ──────────────────────────────────────────────────────

// Side is one direction of a conversation's price card.
type Side struct {
	Message  Price  `json:"message"`
	Audio    Price  `json:"audio"`
	Video    Price  `json:"video"`
	Currency string `json:"currency"`
	// Unlocked: the per-conversation message price was already paid.
	Unlocked bool `json:"unlocked"`
}

// Quote is what the thread header shows: what I pay to contact the peer
// and what I earn when they contact me. Nil sides mean free.
type Quote struct {
	Pay   *Side      `json:"pay,omitempty"`
	Earn  *Side      `json:"earn,omitempty"`
	Promo *PromoLeft `json:"promo,omitempty"`
	// FreeReason explains a free Pay side: free_role when the caller's role
	// is exempt (shown as "Free for you").
	FreeReason string `json:"free_reason,omitempty"`
}

// QuoteFor prices a direct conversation for the caller. Returns nil when the
// feature is off or nothing applies in either direction.
func (s *Service) QuoteFor(ctx context.Context, me, peer, convID int64) (*Quote, error) {
	cfg := s.Config()
	if !cfg.Enabled || !cfg.ShowRateBanner || peer <= 0 || me == peer {
		return nil, nil
	}
	pay, err := s.side(ctx, cfg, me, peer, cfg.DebitCurrency)
	if err != nil {
		return nil, err
	}
	earn, err := s.side(ctx, cfg, peer, me, cfg.CreditCurrency)
	if err != nil {
		return nil, err
	}
	q := &Quote{}
	if pay != nil {
		q.Pay = pay
		if pay.Message.Unit == "conversation" && pay.Message.Amount > 0 {
			if q.Pay.Unlocked, err = s.st.PaidConversationUnlocked(ctx, s.st.Pool(), convID, me); err != nil {
				return nil, err
			}
		}
		if q.Promo, err = s.PromoFor(ctx, cfg, me, time.Now()); err != nil {
			return nil, err
		}
	} else {
		p, err := s.resolve(ctx, cfg, me, peer, ChannelMessage)
		if err == nil && p.Source == SourceFreeRole {
			q.FreeReason = SourceFreeRole
		}
	}
	if earn != nil {
		earn.Currency = cfg.CreditCurrency
		for _, p := range []*Price{&earn.Message, &earn.Audio, &earn.Video} {
			p.Amount -= cfg.Fee(p.Amount)
		}
		q.Earn = earn
	}
	if q.Pay == nil && q.Earn == nil && q.FreeReason == "" {
		return nil, nil
	}
	return q, nil
}

func (s *Service) side(ctx context.Context, cfg Config, payer, earner int64, currency string) (*Side, error) {
	var out Side
	any := false
	for _, ch := range []string{ChannelMessage, ChannelAudio, ChannelVideo} {
		p, err := s.resolve(ctx, cfg, payer, earner, ch)
		if err != nil {
			return nil, err
		}
		if !p.Free() {
			any = true
		}
		switch ch {
		case ChannelMessage:
			out.Message = p
		case ChannelAudio:
			out.Audio = p
		default:
			out.Video = p
		}
	}
	if !any {
		return nil, nil
	}
	out.Currency = currency
	return &out, nil
}

// ─── history ─────────────────────────────────────────────────────────────────

// Range turns today|week|month|all into a [from, to) window on the business
// calendar (zero from = all time).
func (s *Service) Range(key string, now time.Time) (from, to time.Time) {
	cal := s.Calendar()
	today := cal.DayOf(now)
	to = cal.End(today)
	switch key {
	case "today":
		return cal.Start(today), to
	case "week":
		return cal.Start(cal.WeekOf(today)), to
	case "month":
		return cal.Start(livetime.MonthOf(today)), to
	default:
		return time.Time{}, to
	}
}

// History pages the user's charges (earned, paid or both) in a range.
func (s *Service) History(ctx context.Context, userID int64, side, status, rangeKey string, convID, beforeID int64, limit int) ([]store.PaidCharge, error) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return nil, err
	}
	from, to := s.Range(rangeKey, now)
	return s.st.ListPaidCharges(ctx, store.PaidChargeQuery{
		UserID: userID, Side: side, Status: status, ConversationID: convID, From: from, To: to, BeforeID: beforeID, Limit: limit,
	})
}

// EarnedByPeerDay groups the user's earnings per chat per day in a range
// ("received from @x on <date>"). All-time is capped at 90 days.
func (s *Service) EarnedByPeerDay(ctx context.Context, userID int64, rangeKey, tz string) ([]store.PaidPeerDay, error) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return nil, err
	}
	from, to := s.Range(rangeKey, now)
	if from.IsZero() {
		from = to.Add(-90 * 24 * time.Hour)
	}
	if _, err := time.LoadLocation(tz); err != nil || tz == "" {
		tz = s.Calendar().Loc.String()
	}
	return s.st.PaidEarnedByPeerDay(ctx, userID, from, to, tz, 200)
}

// NotFound reports a store miss for handlers.
func NotFound(err error) bool { return errors.Is(err, store.ErrNotFound) }
