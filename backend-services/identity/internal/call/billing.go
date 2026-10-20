package call

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"xani.dev/identity/internal/paidcontact"
)

// Paid calls: the caller pays the callee per call or per minute, priced by
// the paid-contact service. The first unit is charged when the call becomes
// active; further minutes are charged by the sweeper as they begin. A charge
// the caller's wallet cannot cover ends the call with reason no_funds.

// callBill is the price attached to a direct call. Guarded by Call.mu.
type callBill struct {
	Payer  int64
	Earner int64
	Price  paidcontact.Price
	Billed int   // units charged so far (1 for per-call; minutes otherwise)
	Total  int64 // amount the payer has been charged
	Busy   bool  // a charge is in flight (sweeper guard)
}

// BillView is the price card riding on start/accept answers and the
// per-minute progress on paid_charge events.
type BillView struct {
	Amount   int64  `json:"amount"`
	Unit     string `json:"unit"` // call | minute
	Currency string `json:"currency"`
	Payer    string `json:"payer_id"`
}

// priceCall decides whether this direct call is paid. Free when paid
// contact is off, the caller holds a free role, or no rule applies.
func (s *Service) priceCall(ctx context.Context, caller, callee int64, kind Kind) (*callBill, error) {
	if s.paid == nil || !s.paid.Enabled() {
		return nil, nil
	}
	channel := paidcontact.ChannelAudio
	if kind == KindVideo {
		channel = paidcontact.ChannelVideo
	}
	price, err := s.paid.Resolve(ctx, caller, callee, channel)
	if err != nil {
		return nil, mapErr(err)
	}
	if price.Free() {
		return nil, nil
	}
	return &callBill{Payer: caller, Earner: callee, Price: price}, nil
}

// precheck refuses to ring when the caller cannot pay the first unit (a
// promotional free minute counts as paid).
func (s *Service) precheck(ctx context.Context, b *callBill) error {
	cfg := s.paid.Config()
	if b.Price.Unit == "minute" {
		if left, err := s.paid.PromoFor(ctx, cfg, b.Payer, time.Now()); err == nil && left != nil && left.MinutesLeft > 0 {
			return nil
		}
	}
	bal, err := s.st.GetBalance(ctx, b.Payer)
	if err != nil {
		return mapErr(err)
	}
	have := bal.Coins
	if cfg.DebitCurrency == "diamonds" {
		have = bal.Diamonds
	}
	if have >= b.Price.Amount {
		return nil
	}
	who := "this account"
	if authors, err := s.st.AuthorsByIDs(ctx, []int64{b.Earner}); err == nil {
		if a, ok := authors[b.Earner]; ok && a.Username != "" {
			who = "@" + a.Username
		}
	}
	channel := paidcontact.ChannelAudio
	return paidcontact.InsufficientError(cfg.DebitCurrency, who, b.Price, channel, have)
}

func (s *Service) billView(c *Call) *BillView {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bill == nil {
		return nil
	}
	return &BillView{
		Amount: c.bill.Price.Amount, Unit: c.bill.Price.Unit,
		Currency: s.paid.Config().DebitCurrency, Payer: id64(c.bill.Payer),
	}
}

// chargeUnit bills one unit (the call, or minute n). It returns false when
// the payer could not cover it; the caller ends the call.
func (s *Service) chargeUnit(ctx context.Context, c *Call, b callBill, minute int) (bool, error) {
	channel := paidcontact.ChannelAudio
	if c.Kind == KindVideo {
		channel = paidcontact.ChannelVideo
	}
	idem := "call:" + id64(c.ID)
	if b.Price.Unit == "minute" {
		idem += ":" + strconv.Itoa(minute)
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	res, err := s.paid.ChargeTx(ctx, tx, paidcontact.ChargeInput{
		Channel: channel, ConversationID: c.ConvID, CallID: c.ID, Minute: minute,
		PayerID: b.Payer, EarnerID: b.Earner, Price: b.Price, IdemKey: idem,
	})
	if err != nil {
		if paidcontact.IsInsufficient(err) {
			return false, nil
		}
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	s.paid.Publish(ctx, res)
	c.mu.Lock()
	if c.bill != nil {
		c.bill.Billed = max(c.bill.Billed, minute)
		if b.Price.Unit != "minute" {
			c.bill.Billed = 1
		}
		c.bill.Total += res.Charge.Amount
	}
	c.mu.Unlock()
	return true, nil
}

// billOnAccept charges the first unit when the call becomes active.
func (s *Service) billOnAccept(ctx context.Context, c *Call) bool {
	c.mu.Lock()
	if c.bill == nil || c.bill.Billed > 0 {
		c.mu.Unlock()
		return true
	}
	b := *c.bill
	c.mu.Unlock()
	ok, err := s.chargeUnit(ctx, c, b, 1)
	if err != nil {
		slog.Error("call: first charge", "call", c.ID, "err", err)
		// A store hiccup must not strand a ringing call in limbo: let it
		// proceed; the sweeper retries the same idempotent unit next tick.
		return true
	}
	return ok
}

// billTick is the sweeper's per-minute pass: charge every minute that has
// begun and is not yet paid, ending the call on the first refusal.
func (s *Service) billTick(ctx context.Context, c *Call, now time.Time) {
	c.mu.Lock()
	if c.bill == nil || c.State != StateActive || c.AnsweredAt.IsZero() || c.bill.Busy {
		c.mu.Unlock()
		return
	}
	b := *c.bill
	due := 1
	if b.Price.Unit == "minute" {
		due = int(now.Sub(c.AnsweredAt)/time.Minute) + 1
	}
	if b.Billed >= due {
		c.mu.Unlock()
		return
	}
	c.bill.Busy = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.bill != nil {
			c.bill.Busy = false
		}
		c.mu.Unlock()
	}()
	for n := b.Billed + 1; n <= due; n++ {
		ok, err := s.chargeUnit(ctx, c, b, n)
		if err != nil {
			slog.Error("call: minute charge", "call", c.ID, "minute", n, "err", err)
			return // retried next tick (idempotent key)
		}
		if !ok {
			s.end(c, EndNoFunds, 0)
			return
		}
	}
}

// billEnded tells the paid-contact service the call is over (summary notice).
func (s *Service) billEnded(c *Call) {
	c.mu.Lock()
	b := c.bill
	var copyB callBill
	if b != nil {
		copyB = *b
	}
	video := c.Kind == KindVideo
	c.mu.Unlock()
	if b == nil || copyB.Billed == 0 || s.paid == nil {
		return
	}
	s.paid.CallEnded(c.ID, copyB.Payer, copyB.Earner, video)
}
