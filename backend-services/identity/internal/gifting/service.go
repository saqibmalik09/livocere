package gifting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"

	gstore "xani.dev/identity/internal/gifting/store"
	idstore "xani.dev/identity/internal/store"
)

// Settings is the dashboard-editable configuration surface (settings.Cache).
type Settings interface {
	String(key, def string) string
	Int(key string, def int) int
	Bool(key string, def bool) bool
	JSON(key string, v any) bool
}

// RelationProvider answers "who is this person in the organisation": roles,
// the upline chain, blocks. Implemented over the identity store (relations.go)
// and by fakes in tests. Gifting never imports the roles package.
type RelationProvider interface {
	// Facts returns roles, chain membership and lifetime gifting for ids.
	Facts(ctx context.Context, ids []int64, chainDepth int) (map[int64]Party, error)
	// Blocked reports whether receiver has blocked sender (or vice versa).
	Blocked(ctx context.Context, receiver, sender int64) (bool, error)
	// PlatformAccount is the account the platform share is booked to
	// (settings override, then the first holder of gift.platform_fallback).
	PlatformAccount(ctx context.Context) int64
}

// LevelProvider maps lifetime coins to level numbers (the levels service).
type LevelProvider interface {
	Levels(ctx context.Context, sentCoins, receivedCoins int64) (senderLevel, receiverLevel int)
}

// Publisher fans a per-user event out to that person's open streams.
type Publisher interface {
	PublishUser(userID int64, kind string, rev int64, data any)
}

// Calendar is the live-time business day (read-only; UTC when absent).
type Calendar interface {
	Day(t time.Time) time.Time
}

// Deps wires the engine.
type Deps struct {
	Store     *gstore.Store
	Ledger    gstore.WalletLedger
	Relations RelationProvider
	Levels    LevelProvider
	Settings  Settings
	Roles     RoleNamer
	Calendar  Calendar
	Publisher Publisher
	IDs       func() int64
	// Hooks run inside every gift transaction (levels, rewards). Supplied by
	// the composition root so gifting never imports those packages.
	Hooks []gstore.TxHook
	// MediaBase builds absolute URLs for catalog media keys.
	MediaBase string
}

// Service is the gifting engine.
type Service struct {
	st        *gstore.Store
	ledger    gstore.WalletLedger
	rel       RelationProvider
	levels    LevelProvider
	settings  Settings
	roles     RoleNamer
	cal       Calendar
	pub       Publisher
	ids       func() int64
	hooks     []gstore.TxHook
	mediaBase string
	briefs    BriefProvider
	rules     *rules
	flight    singleflight.Group
	// enabled mirrors gift.enabled for a lock-free read on the send path.
	enabled atomic.Bool
}

// New builds the engine. Store, Ledger, Relations, Settings and IDs are
// required; the rest degrade gracefully (no levels → level 0, no publisher →
// no per-user events).
func New(d Deps) (*Service, error) {
	if d.Store == nil || d.Ledger == nil || d.Relations == nil || d.Settings == nil || d.IDs == nil {
		return nil, errors.New("gifting: Store, Ledger, Relations, Settings and IDs are required")
	}
	s := &Service{
		st: d.Store, ledger: d.Ledger, rel: d.Relations, levels: d.Levels, settings: d.Settings, roles: d.Roles,
		cal: d.Calendar, pub: d.Publisher, ids: d.IDs, hooks: d.Hooks, mediaBase: strings.TrimRight(d.MediaBase, "/"),
	}
	s.rules = newRules(d.Store, func() time.Duration {
		sec := d.Settings.Int(KeyRulesRefreshSec, 30)
		if sec < 5 {
			sec = 5
		}
		return time.Duration(sec) * time.Second
	})
	s.enabled.Store(d.Settings.Bool(KeyEnabled, true))
	return s, nil
}

// Enabled is the kill switch (gift.enabled), re-read from settings on each
// call (settings cache is in-memory).
func (s *Service) Enabled() bool {
	v := s.settings.Bool(KeyEnabled, true)
	s.enabled.Store(v)
	return v
}

// Invalidate drops the rules cache after an admin write in this process.
func (s *Service) Invalidate() { s.rules.Invalidate() }

// Store exposes the gifting store for the admin handlers (policies, records).
func (s *Service) Store() *gstore.Store { return s.st }

// Warm loads the rules once at start so the first gift pays nothing.
func (s *Service) Warm(ctx context.Context) error {
	_, err := s.rules.get(ctx)
	return err
}

func (s *Service) defaults() Defaults {
	d := Defaults{MaxCount: s.settings.Int(KeyMaxCount, 1_000), ReceiverBps: s.settings.Int(KeyLegacyReceiverBps, 9000),
		Notify: NotifyResolved{Chat: true}}
	{
		var n Notify
		if s.settings.JSON(KeyDefaultNotify, &n) {
			if n.Chat != nil {
				d.Notify.Chat = *n.Chat
			}
			if n.System != nil {
				d.Notify.System = *n.System
			}
			if n.PushSender != nil {
				d.Notify.PushSender = *n.PushSender
			}
			if n.PushReceiver != nil {
				d.Notify.PushReceiver = *n.PushReceiver
			}
		}
	}
	return d
}

func (s *Service) day(t time.Time) time.Time {
	if s.cal != nil {
		d := s.cal.Day(t)
		y, m, dd := d.Date()
		return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
	}
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) chainDepth() int {
	d := s.settings.Int(KeyChainDepth, 8)
	if d < 0 {
		d = 0
	}
	if d > 32 {
		d = 32
	}
	return d
}

// ─── errors ──────────────────────────────────────────────────────────────────

// Denied is a refusal with a structured reason the client renders.
type Denied struct {
	Code string
	Text string
}

func (d *Denied) Error() string { return "gifting: " + d.Code }

// ErrInsufficientFunds re-exports the store error.
var ErrInsufficientFunds = gstore.ErrInsufficientFunds

// ErrGiftUnavailable: unknown or inactive gift.
var ErrGiftUnavailable = errors.New("gifting: gift unavailable")

// ─── send ────────────────────────────────────────────────────────────────────

// SendRequest is a gift as the room service hands it over, already checked
// for presence (sender in room, receiver on stage / host / PK opponent).
type SendRequest struct {
	SenderID   int64
	ReceiverID int64
	RoomID     int64
	GiftID     int64
	Count      int
	Combo      int
	// ClientKey is the idempotency key (room:sender:client_id).
	ClientKey string
	LiveRole  int16
	LiveMode  int16
	InPk      bool
	PkMatch   int64
	PkSide    int16
	// BlockChecked: the caller already verified the pair is not blocked.
	BlockChecked bool
	// Post gifts (creator rewards). PostID stamps the fact and routes the
	// receiver credit through the creator projections; HoldReceiver parks the
	// credit for an explicit claim; ReceiveCurrency/ReceiveRateBps pay the
	// creator in coins or beans instead of diamonds (rate 10000 = 1:1).
	// All zero on live gifts, which therefore behave exactly as before.
	PostID          int64
	HoldReceiver    bool
	ReceiveCurrency string
	ReceiveRateBps  int
}

// SendOutcome is what the caller renders and publishes.
type SendOutcome struct {
	Fact     gstore.Fact
	Gift     gstore.Gift
	Applied  bool
	Sender   idstore.Balance
	Receiver idstore.Balance
	// Receiver's business-day totals after this gift; sender's coins today.
	ReceiverTodayDiamonds int64
	ReceiverTodayCount    int64
	SenderTodayCoins      int64
	Notify                NotifyResolved
	Rows                  []gstore.Allocation
	// RandomWinCoins/RandomWinMessage: the random-reward draw's result, 0/""
	// on every gift that did not win (the overwhelming majority, and every
	// gift until an admin turns the feature on for its scope).
	RandomWinCoins   int64
	RandomWinMessage string
	// RandomWinBanner is the absolute URL of the styled toast frame when the
	// winning policy has an active banner; empty keeps the plain toast.
	RandomWinBanner string
	// Levels after the gift (0 when no provider).
	SenderLevel, ReceiverLevel int
}

// Send runs the whole engine for one gift: context → eligibility →
// distribution plan → one transaction. Idempotent on ClientKey.
func (s *Service) Send(ctx context.Context, in SendRequest) (SendOutcome, error) {
	if !s.Enabled() {
		return SendOutcome{}, &Denied{ReasonDisabled, Describe(ReasonDisabled)}
	}
	rs, err := s.rules.get(ctx)
	if err != nil {
		return SendOutcome{}, err
	}
	g, ok := rs.cat.gifts[in.GiftID]
	if !ok || g.Status != 1 {
		return SendOutcome{}, ErrGiftUnavailable
	}
	if in.Count <= 0 {
		in.Count = 1
	}
	if in.Combo <= 0 {
		in.Combo = 1
	}
	now := time.Now()
	c, chainFacts, err := s.buildContext(ctx, rs, in, g, now)
	if err != nil {
		return SendOutcome{}, err
	}
	d := s.defaults()
	elig := rs.resolveEligibility(g.ID, d)
	if elig.DailyCapCoins > 0 {
		c.SenderGiftTodayCoins, err = s.st.SenderDailyCoins(ctx, in.SenderID, g.ID, c.Day)
		if err != nil {
			return SendOutcome{}, err
		}
	}
	if st := Evaluate(c, elig, rs.cat); !st.Allowed {
		return SendOutcome{}, &Denied{st.Reason, st.Text}
	}
	dist := rs.resolveDistribution(g.ID, d)
	platformID := s.rel.PlatformAccount(ctx)
	plan := BuildPlan(c, dist, rs.conv, platformID, in.ClientKey, chainFacts)

	// Random-reward draw: an optional, admin-configured weighted chance that
	// pays part of the gift's value back to the sender, on top of the normal
	// split. Paid only out of the platform's own share (never the receiver's
	// or an upline's), clamped to a guard floor and an optional per-sender
	// daily cap — and, where a policy sets a running band, measured across
	// the sender's window rather than this one gift. Live gifts only — a
	// post gift (PostID > 0) never enters this branch. No active policy for
	// this gift's scope chain leaves Tiers empty, so this whole block is a
	// no-op: the send is exactly what it was before this feature existed.
	var winCoins int64
	var winMessage string
	var winBanner string
	var rrDay *gstore.RandomRewardDayUpsert
	if in.PostID == 0 {
		rr := rs.resolveRandomReward(g.ID)
		if len(rr.Tiers) > 0 {
			winCoins, rrDay, err = s.drawRandomReward(ctx, rs, rr, plan, in, c)
			if err != nil {
				return SendOutcome{}, err
			}
			if winCoins > 0 {
				plan.Rows = append(plan.Rows, gstore.Allocation{
					Target: TargetSender, Relation: RelationSelf, BeneficiaryID: in.SenderID, BeneficiaryRoleID: c.Sender.PrimaryRole,
					Value: coinsToValue(winCoins, rs.conv), Coins: winCoins, Idem: fmt.Sprintf("giftw:%s", in.ClientKey),
					Inline: true, WalletKind: WalletGiftRandomWin, Note: "Random reward win", Calc: calc(calcNote{Rule: KindRandomReward}),
				})
				if rr.Notify {
					winMessage = renderWinMessage(rr.Message, winCoins)
				}
				if rr.BannerActive && rr.BannerKey != "" {
					winBanner = s.mediaURL(rr.BannerKey)
				}
			}
		}
	}

	// Post gifts: only the receiver credit rows change — payout currency and
	// an optional claim hold. Cashback, platform and upline shares are
	// untouched, and live gifts (PostID 0) never enter this branch.
	if in.PostID > 0 {
		rate := int64(in.ReceiveRateBps)
		if rate <= 0 {
			rate = 10_000
		}
		for i := range plan.Rows {
			a := &plan.Rows[i]
			if a.WalletKind != idstore.WalletGiftReceived || a.Skipped {
				continue
			}
			switch in.ReceiveCurrency {
			case "coins":
				a.Coins, a.Diamonds = a.Diamonds*rate/10_000, 0
			case "beans":
				a.Beans, a.Diamonds = a.Diamonds*rate/10_000, 0
			default: // diamonds
				a.Diamonds = a.Diamonds * rate / 10_000
			}
			if in.HoldReceiver {
				a.Inline, a.Held = false, true
			}
		}
	}

	fact := gstore.Fact{
		ID: s.ids(), CreatedAt: now.UTC(), Day: c.Day, RoomID: in.RoomID, PostID: in.PostID, SenderID: in.SenderID, ReceiverID: in.ReceiverID,
		GiftID: g.ID, GiftTitle: g.Title, UnitCoins: g.CoinPrice, Count: in.Count, TotalCoins: c.Coins, Combo: in.Combo,
		IdemKey: in.ClientKey, ReceiverDiamonds: plan.ReceiverDiamonds, PlatformDiamonds: plan.PlatformDiamonds,
		ShareDiamonds: plan.ShareDiamonds, CashbackCoins: plan.CashbackCoins, RandomWinCoins: winCoins, Status: FactCommitted,
		SenderRoleID: c.Sender.PrimaryRole, ReceiverRoleID: c.Receiver.PrimaryRole, LiveRole: in.LiveRole, LiveMode: in.LiveMode,
		PkMatchID: in.PkMatch, PkSide: in.PkSide, CatalogVersion: rs.cat.version, ConversionVersion: rs.conv.Version,
		DistributableValue: plan.Value, EligibilityVersionID: elig.VersionID, DistributionVersionID: dist.VersionID,
	}
	entryIDs := make([]int64, len(plan.Rows))
	for i := range plan.Rows {
		plan.Rows[i].ID = s.ids()
		entryIDs[i] = s.ids()
	}
	var outbox []gstore.OutboxItem
	if elig.Notify.System {
		outbox = append(outbox, gstore.OutboxItem{ID: s.ids(), UserID: in.ReceiverID, Channel: "notice", Payload: noticePayload(fact, g)})
	}
	if elig.Notify.PushReceiver {
		outbox = append(outbox, gstore.OutboxItem{ID: s.ids(), UserID: in.ReceiverID, Channel: "push", Payload: noticePayload(fact, g)})
	}
	if elig.Notify.PushSender && in.SenderID != in.ReceiverID {
		outbox = append(outbox, gstore.OutboxItem{ID: s.ids(), UserID: in.SenderID, Channel: "push", Payload: sentPayload(fact, g)})
	}
	res, err := s.st.Send(ctx, gstore.SendInput{
		Fact: fact, Participants: plan.Participants, Allocations: plan.Rows, CategoryIDs: rs.cat.categoryPath(g.ID),
		Outbox: outbox, Hooks: s.hooks, SenderEntryID: s.ids(), WalletEntryIDs: entryIDs, Ledger: s.ledger, RandomRewardDay: rrDay,
	})
	if err != nil {
		return SendOutcome{}, err
	}
	out := SendOutcome{
		Fact: res.Fact, Gift: g, Applied: res.Applied, Sender: res.Sender, Receiver: res.Receiver,
		ReceiverTodayDiamonds: res.ReceiverTodayDiamonds, ReceiverTodayCount: res.ReceiverTodayCount,
		SenderTodayCoins: res.SenderTodayCoins, Notify: elig.Notify, Rows: res.Allocations,
		RandomWinCoins: res.Fact.RandomWinCoins,
	}
	// res.Fact.RandomWinCoins is the persisted truth (correct on both a fresh
	// apply and an idempotent replay). winMessage/banner are only set when
	// this call actually drew the win; a retried ClientKey still shows the
	// right coin amount even on the rare case its own (discarded) re-draw
	// differs. On replay we re-read the active banner so the room still
	// gets the styled frame without re-drawing the win.
	if out.RandomWinCoins > 0 {
		out.RandomWinMessage = winMessage
		out.RandomWinBanner = winBanner
		if out.RandomWinBanner == "" && in.PostID == 0 {
			rr := rs.resolveRandomReward(g.ID)
			if rr.BannerActive && rr.BannerKey != "" {
				out.RandomWinBanner = s.mediaURL(rr.BannerKey)
			}
			if out.RandomWinMessage == "" && rr.Notify {
				out.RandomWinMessage = renderWinMessage(rr.Message, out.RandomWinCoins)
			}
		}
	}
	if s.levels != nil && res.Applied {
		out.SenderLevel, _ = s.levels.Levels(ctx, c.Sender.SentCoins+c.Coins, c.Sender.ReceivedCoins)
		_, out.ReceiverLevel = s.levels.Levels(ctx, c.Receiver.SentCoins, c.Receiver.ReceivedCoins+c.Coins)
	}
	if res.Applied && s.pub != nil {
		rev := res.Fact.CreatedAt.UnixMilli()
		s.pub.PublishUser(in.ReceiverID, "gift_received", rev, receivedEvent(res, g))
		if in.SenderID != in.ReceiverID {
			s.pub.PublishUser(in.SenderID, "gift_sent", rev, sentEvent(res, g, out.RandomWinMessage, out.RandomWinBanner))
		}
	}
	return out, nil
}

// buildContext gathers both parties' facts in bounded reads: one relation
// lookup per party (memberships + upline), one lifetime-totals probe, one
// day-totals probe, one block check.
// drawRandomReward runs one gift's random-reward draw and reports what to
// pay the sender now plus the day-row write that records it. (0, nil, nil)
// whenever nothing is paid, which is the usual outcome.
//
// Two paths, and which one a gift takes is decided entirely by its policy.
// Without a running band it is the original one, untouched: draw a tier,
// clamp it to this gift's own platform share above the guard, apply the
// per-day cap, pay — one extra read only when a day cap is configured, and
// a row written only on a win. With a band the same money rule holds but is
// measured across the sender's window (see planBandDraw), which costs one
// indexed read and one row per covered gift, winner or not: the band is a
// ratio and the sending is half of it.
func (s *Service) drawRandomReward(ctx context.Context, rs *ruleSet, rr ResolvedRandomReward, plan Plan, in SendRequest, c Context) (int64, *gstore.RandomRewardDayUpsert, error) {
	bps, ok := DrawTier(rr.Tiers)
	if !ok {
		return 0, nil, nil
	}
	if bps > rr.MaxBps {
		bps = rr.MaxBps
	}

	if !rr.Running() {
		if bps <= 0 {
			return 0, nil, nil
		}
		var cand int64
		if rr.HouseFunded {
			cand = c.Coins * int64(bps) / 10_000
		} else {
			drawnValue := clampWinValue(plan.Value, int64(bps), plan.PlatformValue, int64(rr.PlatformGuardBps))
			cand = valueToCoins(drawnValue, rs.conv)
		}
		if cand <= 0 {
			return 0, nil, nil
		}
		if rr.PerUserDayCoins > 0 {
			won, err := s.st.RandomRewardDayCoins(ctx, in.SenderID, c.Day)
			if err != nil {
				return 0, nil, err
			}
			cand = clampDayCap(cand, won, rr.PerUserDayCoins)
		}
		if cand <= 0 {
			return 0, nil, nil
		}
		return cand, &gstore.RandomRewardDayUpsert{UserID: in.SenderID, Day: c.Day, Coins: cand}, nil
	}

	// A losing draw still runs the whole band: it records the sending, and
	// it is the gift that can release a bank or close a loss floor.
	w, err := s.st.RandomRewardWindow(ctx, in.SenderID, c.Day, rr.Window())
	if err != nil {
		return 0, nil, err
	}
	poolCoins := valueToCoins(plan.PlatformValue, rs.conv)
	drawnCoins := valueToCoins(plan.Value*int64(bps)/10_000, rs.conv)
	if rr.HouseFunded {
		drawnCoins = c.Coins * int64(bps) / 10_000
	}
	d := planBandDraw(BandInput{
		Band:            RunningBand{Sent: w.Sent, Pool: w.Pool, Won: w.Won, TodayWon: w.TodayWon, Bank: w.Bank, Gifts: w.Gifts},
		SentCoins:       c.Coins,
		PoolCoins:       poolCoins,
		DrawnCoins:      drawnCoins,
		MaxReturnBps:    rr.MaxReturnBps,
		MaxLossBps:      rr.MaxLossBps,
		GuardBps:        rr.PlatformGuardBps,
		PerUserDayCoins: rr.PerUserDayCoins,
		AccumCoins:      rr.AccumulateMinCoins,
		AccumGifts:      rr.AccumulateMinGifts,
		HouseFunded:     rr.HouseFunded,
	})
	return d.Release, &gstore.RandomRewardDayUpsert{
		UserID: in.SenderID, Day: c.Day, Coins: d.Release,
		SentCoins: c.Coins, PoolCoins: poolCoins,
		Bank: d.Bank, Gifts: d.Gifts, Track: true,
	}, nil
}

func (s *Service) buildContext(ctx context.Context, rs *ruleSet, in SendRequest, g gstore.Gift, now time.Time) (Context, map[int64]Party, error) {
	facts, err := s.rel.Facts(ctx, []int64{in.SenderID, in.ReceiverID}, s.chainDepth())
	if err != nil {
		return Context{}, nil, err
	}
	sender, receiver := facts[in.SenderID], facts[in.ReceiverID]
	sender.ID, receiver.ID = in.SenderID, in.ReceiverID
	if s.levels != nil {
		sender.Level, _ = s.levels.Levels(ctx, sender.SentCoins, sender.ReceivedCoins)
		_, receiver.Level = s.levels.Levels(ctx, receiver.SentCoins, receiver.ReceivedCoins)
	}
	c := Context{
		Now: now, Day: s.day(now), Sender: sender, Receiver: receiver, RoomID: in.RoomID, GiftID: g.ID,
		Count: in.Count, Combo: in.Combo, Coins: g.CoinPrice * int64(in.Count),
		LiveRole: in.LiveRole, LiveMode: in.LiveMode, InPk: in.InPk, PkMatch: in.PkMatch, PkSide: in.PkSide,
	}
	if !in.BlockChecked && in.SenderID != in.ReceiverID {
		blocked, err := s.rel.Blocked(ctx, in.ReceiverID, in.SenderID)
		if err != nil {
			return Context{}, nil, err
		}
		c.Blocked = blocked
	}
	c.SenderSentToday, c.ReceiverReceivedToday, err = s.st.TodayPair(ctx, in.SenderID, in.ReceiverID, c.Day)
	if err != nil {
		return Context{}, nil, err
	}
	// Upline facts only when a distribution row qualifies on them (cheap
	// check: any allocation with Qualify on an upline target).
	chainFacts := map[int64]Party{}
	dist := rs.resolveDistribution(g.ID, s.defaults())
	needs := false
	for _, a := range dist.Allocations {
		if len(a.Qualify) > 0 && a.Target != TargetReceiver && a.Target != TargetSender && a.Target != TargetPlatform {
			needs = true
			break
		}
	}
	if needs && len(receiver.Chain) > 0 {
		ids := make([]int64, 0, len(receiver.Chain))
		for _, n := range receiver.Chain {
			ids = append(ids, n.UserID)
		}
		cf, err := s.rel.Facts(ctx, ids, 0)
		if err != nil {
			return Context{}, nil, err
		}
		for id, p := range cf {
			p.ID = id
			if s.levels != nil {
				p.Level, _ = s.levels.Levels(ctx, p.SentCoins, p.ReceivedCoins)
			}
			chainFacts[id] = p
		}
	}
	return c, chainFacts, nil
}

// ─── events / payloads ───────────────────────────────────────────────────────

// ReceivedEvent is the per-user realtime frame for the receiver.
type ReceivedEvent struct {
	GiftID        string `json:"id"`
	SenderID      string `json:"sender_id"`
	CatalogGiftID string `json:"gift_id"`
	Title         string `json:"title"`
	Count         int    `json:"count"`
	Coins         int64  `json:"coins"`
	Diamonds      int64  `json:"diamonds"`
	TodayDiamonds int64  `json:"today_diamonds"`
	TodayCount    int64  `json:"today_count"`
	RoomID        string `json:"room_id,omitempty"`
	PostID        string `json:"post_id,omitempty"`
	AtMs          int64  `json:"at_ms"`
}

// SentEvent is the per-user realtime frame for the sender.
type SentEvent struct {
	GiftID        string `json:"id"`
	ReceiverID    string `json:"receiver_id"`
	CatalogGiftID string `json:"gift_id"`
	Title         string `json:"title"`
	Count         int    `json:"count"`
	Coins         int64  `json:"coins"`
	CashbackCoins int64  `json:"cashback_coins"`
	// RandomWinCoins/RandomWinMessage: set only on a gift that actually won
	// the random-reward draw; omitted (0/"") on every other gift.
	RandomWinCoins   int64  `json:"random_win_coins,omitempty"`
	RandomWinMessage string `json:"random_win_message,omitempty"`
	// RandomWinBanner: absolute URL of the styled toast frame when active.
	RandomWinBanner string `json:"random_win_banner,omitempty"`
	TodayCoins      int64  `json:"today_coins"`
	RoomID          string `json:"room_id,omitempty"`
	PostID          string `json:"post_id,omitempty"`
	AtMs            int64  `json:"at_ms"`
}

func receivedEvent(r gstore.SendResult, g gstore.Gift) ReceivedEvent {
	f := r.Fact
	return ReceivedEvent{GiftID: id64(f.ID), SenderID: id64(f.SenderID), CatalogGiftID: id64(g.ID), Title: f.GiftTitle,
		Count: f.Count, Coins: f.TotalCoins, Diamonds: f.ReceiverDiamonds, TodayDiamonds: r.ReceiverTodayDiamonds,
		TodayCount: r.ReceiverTodayCount, RoomID: optID(f.RoomID), PostID: optID(f.PostID), AtMs: f.CreatedAt.UnixMilli()}
}

func sentEvent(r gstore.SendResult, g gstore.Gift, winMessage, winBanner string) SentEvent {
	f := r.Fact
	return SentEvent{GiftID: id64(f.ID), ReceiverID: id64(f.ReceiverID), CatalogGiftID: id64(g.ID), Title: f.GiftTitle,
		Count: f.Count, Coins: f.TotalCoins, CashbackCoins: f.CashbackCoins, RandomWinCoins: f.RandomWinCoins,
		RandomWinMessage: winMessage, RandomWinBanner: winBanner,
		TodayCoins: r.SenderTodayCoins, RoomID: optID(f.RoomID), PostID: optID(f.PostID), AtMs: f.CreatedAt.UnixMilli()}
}

// NoticePayload is what the outbox worker turns into a notice / push.
type NoticePayload struct {
	Kind     string `json:"kind"` // gift_received · gift_sent
	GiftID   string `json:"gift_id"`
	PeerID   string `json:"peer_id"`
	Title    string `json:"title"`
	Count    int    `json:"count"`
	Coins    int64  `json:"coins"`
	Diamonds int64  `json:"diamonds"`
	RoomID   string `json:"room_id,omitempty"`
	AtMs     int64  `json:"at_ms"`
}

func noticePayload(f gstore.Fact, g gstore.Gift) NoticePayload {
	return NoticePayload{Kind: "gift_received", GiftID: id64(f.ID), PeerID: id64(f.SenderID), Title: g.Title, Count: f.Count,
		Coins: f.TotalCoins, Diamonds: f.ReceiverDiamonds, RoomID: optID(f.RoomID), AtMs: f.CreatedAt.UnixMilli()}
}

func sentPayload(f gstore.Fact, g gstore.Gift) NoticePayload {
	return NoticePayload{Kind: "gift_sent", GiftID: id64(f.ID), PeerID: id64(f.ReceiverID), Title: g.Title, Count: f.Count,
		Coins: f.TotalCoins, RoomID: optID(f.RoomID), AtMs: f.CreatedAt.UnixMilli()}
}

func id64(v int64) string { return fmt.Sprintf("%d", v) }

func optID(v int64) string {
	if v <= 0 {
		return ""
	}
	return id64(v)
}

// ─── catalog for a sender ────────────────────────────────────────────────────

// GiftLeaf is one gift as the sheet renders it, with its lock state.
type GiftLeaf struct {
	ID            string    `json:"id"`
	CategoryID    string    `json:"category_id"`
	CategoryIDs   []string  `json:"category_ids,omitempty"`
	Title         string    `json:"title"`
	CoinPrice     int64     `json:"coin_price"`
	ListingURL    string    `json:"listing_url,omitempty"`
	AnimationURL  string    `json:"animation_url,omitempty"`
	AnimationMime string    `json:"animation_mime,omitempty"`
	SoundURL      string    `json:"sound_url,omitempty"`
	SoundMime     string    `json:"sound_mime,omitempty"`
	DurationMs    int       `json:"duration_ms"`
	Lucky         bool      `json:"lucky"`
	State         LeafState `json:"state"`
}

// CategoryNode is one tab / sub-tab with its gifts and children.
type CategoryNode struct {
	ID       string         `json:"id"`
	ParentID string         `json:"parent_id,omitempty"`
	Title    string         `json:"title"`
	Lucky    bool           `json:"lucky"`
	Gifts    []GiftLeaf     `json:"gifts"`
	Children []CategoryNode `json:"children,omitempty"`
}

// CatalogTree is the sheet: a tree of categories, each gift carrying whether
// this sender may send it to this receiver right now and why not.
type CatalogTree struct {
	Categories []CategoryNode `json:"categories"`
	Rev        int64          `json:"rev"`
	Version    int64          `json:"version"`
}

// CatalogContext is the viewer's situation when opening the sheet. Zero
// values = no live context (profile gifting): only role/level rules apply.
type CatalogContext struct {
	SenderID   int64
	ReceiverID int64
	RoomID     int64
	LiveRole   int16
	LiveMode   int16
	InPk       bool
}

// CatalogFor renders the tree for one sender → receiver. Party facts are
// read once; each gift is then decided in memory.
func (s *Service) CatalogFor(ctx context.Context, cc CatalogContext) (CatalogTree, error) {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return CatalogTree{}, err
	}
	var c Context
	haveCtx := cc.SenderID > 0
	if haveCtx {
		ids := []int64{cc.SenderID}
		if cc.ReceiverID > 0 && cc.ReceiverID != cc.SenderID {
			ids = append(ids, cc.ReceiverID)
		}
		facts, err := s.rel.Facts(ctx, ids, s.chainDepth())
		if err != nil {
			return CatalogTree{}, err
		}
		now := time.Now()
		c = Context{Now: now, Day: s.day(now), Sender: facts[cc.SenderID], Receiver: facts[cc.ReceiverID], RoomID: cc.RoomID,
			LiveRole: cc.LiveRole, LiveMode: cc.LiveMode, InPk: cc.InPk, Count: 1}
		c.Sender.ID, c.Receiver.ID = cc.SenderID, cc.ReceiverID
		if s.levels != nil {
			c.Sender.Level, _ = s.levels.Levels(ctx, c.Sender.SentCoins, c.Sender.ReceivedCoins)
			_, c.Receiver.Level = s.levels.Levels(ctx, c.Receiver.SentCoins, c.Receiver.ReceivedCoins)
		}
	}
	d := s.defaults()
	enabled := s.Enabled()
	leafOf := func(g gstore.Gift, lucky bool) (GiftLeaf, bool) {
		leaf := GiftLeaf{
			ID: id64(g.ID), CategoryID: id64(g.CategoryID), Title: g.Title, CoinPrice: g.CoinPrice,
			ListingURL: s.mediaURL(g.ListingKey), AnimationURL: s.mediaURL(g.AnimationKey), AnimationMime: g.AnimationMime,
			SoundURL: s.mediaURL(g.SoundKey), SoundMime: g.SoundMime, DurationMs: g.DurationMs, Lucky: lucky,
			State: LeafState{Allowed: true},
		}
		if len(g.CategoryIDs) > 1 {
			for _, cid := range g.CategoryIDs {
				leaf.CategoryIDs = append(leaf.CategoryIDs, id64(cid))
			}
		}
		if !enabled {
			leaf.State = deny(ReasonDisabled)
			return leaf, true
		}
		if haveCtx {
			c.GiftID, c.Coins = g.ID, g.CoinPrice
			elig := rs.resolveEligibility(g.ID, d)
			leaf.State = Evaluate(c, elig, rs.cat)
			if leaf.State.Hidden && !leaf.State.Allowed {
				return leaf, false
			}
		}
		return leaf, true
	}
	var build func(parent int64) []CategoryNode
	build = func(parent int64) []CategoryNode {
		var out []CategoryNode
		for _, cat := range rs.cat.cats {
			if cat.ParentID != parent || cat.Status != 1 {
				continue
			}
			node := CategoryNode{ID: id64(cat.ID), ParentID: optID(cat.ParentID), Title: cat.Title, Lucky: cat.Lucky, Gifts: []GiftLeaf{}}
			for _, gid := range rs.cat.byCat[cat.ID] {
				g := rs.cat.gifts[gid]
				if g.Status != 1 {
					continue
				}
				if leaf, show := leafOf(g, cat.Lucky); show {
					node.Gifts = append(node.Gifts, leaf)
				}
			}
			node.Children = build(cat.ID)
			if len(node.Gifts) == 0 && len(node.Children) == 0 {
				continue
			}
			out = append(out, node)
		}
		sortNodes(out, rs.cat)
		return out
	}
	tree := CatalogTree{Categories: build(0), Rev: rs.cat.rev, Version: rs.cat.version}
	if tree.Categories == nil {
		tree.Categories = []CategoryNode{}
	}
	return tree, nil
}

func sortNodes(nodes []CategoryNode, idx *catalogIndex) {
	order := func(n CategoryNode) (int, int64) {
		var id int64
		fmt.Sscan(n.ID, &id)
		c := idx.cats[id]
		return c.SortOrder, id
	}
	for i := 1; i < len(nodes); i++ {
		for j := i; j > 0; j-- {
			a1, a2 := order(nodes[j-1])
			b1, b2 := order(nodes[j])
			if a1 < b1 || (a1 == b1 && a2 <= b2) {
				break
			}
			nodes[j-1], nodes[j] = nodes[j], nodes[j-1]
		}
	}
}

// GiftByID answers from the cached catalog (active gifts only).
func (s *Service) GiftByID(ctx context.Context, id int64) (gstore.Gift, bool) {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return gstore.Gift{}, false
	}
	g, ok := rs.cat.gifts[id]
	return g, ok && g.Status == 1
}

// Lucky reports whether a gift's primary category is lucky.
func (s *Service) Lucky(ctx context.Context, g gstore.Gift) bool {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return false
	}
	return rs.cat.cats[g.CategoryID].Lucky
}

// MediaURL builds an absolute URL for a catalog media key.
func (s *Service) MediaURL(key string) string { return s.mediaURL(key) }

func (s *Service) mediaURL(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return key
	}
	if s.mediaBase == "" {
		return key
	}
	return s.mediaBase + "/" + strings.TrimLeft(key, "/")
}

// ExplainGift is the admin debugger: effective rules for a gift (and, with a
// sender/receiver, the decision and the plan without sending).
func (s *Service) ExplainGift(ctx context.Context, giftID int64) (Explain, error) {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return Explain{}, err
	}
	d := s.defaults()
	chain := rs.cat.scopeChain(giftID)
	scopes := make([]string, 0, len(chain)+len(rs.distExcept))
	for _, k := range chain {
		if k.kind == ScopeGlobal {
			for _, ru := range rs.distExcept {
				if !rs.cat.underCategory(giftID, ru.Scope.id) {
					scopes = append(scopes, ScopeCategoryExcept+":"+id64(ru.Scope.id))
				}
			}
			scopes = append(scopes, "global")
			continue
		}
		scopes = append(scopes, k.kind+":"+id64(k.id))
	}
	return Explain{GiftID: giftID, Scopes: scopes, Eligibility: rs.resolveEligibility(giftID, d),
		Distribution: rs.resolveDistribution(giftID, d), RandomReward: rs.resolveRandomReward(giftID),
		Conversion: rs.conv, CatalogRev: rs.cat.rev}, nil
}

// Simulation is a dry run of a gift: the decision and the money, no writes.
type Simulation struct {
	State        LeafState            `json:"state"`
	Value        int64                `json:"value"`
	Receiver     int64                `json:"receiver_diamonds"`
	Platform     int64                `json:"platform_diamonds"`
	Shares       int64                `json:"share_diamonds"`
	Cashback     int64                `json:"cashback_coins"`
	Rows         []gstore.Allocation  `json:"rows"`
	Eligibility  ResolvedEligibility  `json:"eligibility"`
	Distribution ResolvedDistribution `json:"distribution"`
	RandomReward ResolvedRandomReward `json:"random_reward"`
	Chain        []ChainNode          `json:"chain"`
}

// Simulate runs the engine for a hypothetical gift. Optional body overrides
// let the builder preview an unsaved version.
func (s *Service) Simulate(ctx context.Context, in SendRequest, eligOverride *EligibilityBody, distOverride *DistributionBody) (Simulation, error) {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return Simulation{}, err
	}
	g, ok := rs.cat.gifts[in.GiftID]
	if !ok {
		return Simulation{}, ErrGiftUnavailable
	}
	if in.Count <= 0 {
		in.Count = 1
	}
	c, chainFacts, err := s.buildContext(ctx, rs, in, g, time.Now())
	if err != nil {
		return Simulation{}, err
	}
	d := s.defaults()
	elig := rs.resolveEligibility(g.ID, d)
	if eligOverride != nil {
		applyEligOverride(&elig, *eligOverride)
	}
	dist := rs.resolveDistribution(g.ID, d)
	if distOverride != nil {
		if distOverride.Allocations != nil {
			dist.Allocations = *distOverride.Allocations
		}
		if distOverride.Remainder != nil {
			dist.Remainder = *distOverride.Remainder
		}
	}
	sim := Simulation{State: Evaluate(c, elig, rs.cat), Eligibility: elig, Distribution: dist, RandomReward: rs.resolveRandomReward(g.ID), Chain: c.Receiver.Chain}
	plan := BuildPlan(c, dist, rs.conv, s.rel.PlatformAccount(ctx), "simulate", chainFacts)
	sim.Value, sim.Receiver, sim.Platform, sim.Shares, sim.Cashback = plan.Value, plan.ReceiverDiamonds, plan.PlatformDiamonds, plan.ShareDiamonds, plan.CashbackCoins
	sim.Rows = plan.Rows
	if sim.Rows == nil {
		sim.Rows = []gstore.Allocation{}
	}
	if sim.Chain == nil {
		sim.Chain = []ChainNode{}
	}
	return sim, nil
}

func applyEligOverride(e *ResolvedEligibility, b EligibilityBody) {
	if b.Pairs != nil {
		e.Pairs = *b.Pairs
	}
	if b.AllowSelf != nil {
		e.AllowSelf = *b.AllowSelf
	}
	if b.LiveModes != nil {
		e.LiveModes = *b.LiveModes
	}
	if b.LiveRoles != nil {
		e.LiveRoles = *b.LiveRoles
	}
	if b.RoomTypes != nil {
		e.RoomTypes = *b.RoomTypes
	}
	if b.Conditions != nil {
		e.Conditions = *b.Conditions
	}
	if b.MaxCount != nil {
		e.MaxCount = *b.MaxCount
	}
	if b.DailyCapCoins != nil {
		e.DailyCapCoins = *b.DailyCapCoins
	}
	if b.HideWhenLocked != nil {
		e.HideWhenLocked = *b.HideWhenLocked
	}
}

// CategoryTitle / GiftTitle / RoleTitle satisfy the namers for summaries.
func (s *Service) CategoryTitle(id int64) string {
	rs := s.rules.cur.Load()
	if rs == nil {
		return ""
	}
	return rs.cat.cats[id].Title
}

// GiftTitle resolves a catalog gift title from the cache.
func (s *Service) GiftTitle(id int64) string {
	rs := s.rules.cur.Load()
	if rs == nil {
		return ""
	}
	return rs.cat.gifts[id].Title
}

// RoleTitle resolves via the configured namer.
func (s *Service) RoleTitle(id int16) string {
	if s.roles == nil {
		return ""
	}
	return s.roles.RoleTitle(id)
}

// Summary renders a body as English using this service's namers.
func (s *Service) Summary(kind string, body json.RawMessage) (string, error) {
	return Summarize(kind, body, s, s)
}

// IsUnder reports whether a category is cat or a descendant of it (cycle
// checks for SetCategoryParent).
func (s *Service) IsUnder(ctx context.Context, id, cat int64) bool {
	rs, err := s.rules.get(ctx)
	if err != nil {
		return false
	}
	return rs.cat.isUnder(id, cat)
}

// logErr is the one place non-fatal background errors are reported.
func logErr(what string, err error, kv ...any) {
	if err == nil {
		return
	}
	slog.Error("gifting: "+what, append([]any{"err", err}, kv...)...)
}
