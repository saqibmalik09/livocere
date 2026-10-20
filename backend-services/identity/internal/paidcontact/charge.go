package paidcontact

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// KindCharge is the hub event both sides receive after a charge commits.
const KindCharge = "paid_charge"

// ErrInsufficient is the payer's wallet refusing the charge (wrapped in the
// user-facing httpx error ChargeTx returns).
var ErrInsufficient = errors.New("paidcontact: insufficient funds")

// ChargeInput is one unit to bill.
type ChargeInput struct {
	Channel        string
	ConversationID int64
	CallID         int64
	MessageID      int64
	Minute         int // per-minute calls: 1-based minute index
	PayerID        int64
	EarnerID       int64
	Price          Price
	IdemKey        string
}

// ChargeResult is what one ChargeTx produced; Publish it after commit.
type ChargeResult struct {
	Charge        store.PaidCharge
	Applied       bool // false: idempotent replay, nothing moved
	PayerBalance  store.Balance
	EarnerBalance store.Balance
	EarnerMoved   bool
	FeeAccount    int64
	FeeBalance    store.Balance
	Notify        string
}

// ChargeTx bills one unit inside the caller's transaction: promo unit first
// (nothing moves), else debit payer, credit fee account, credit earner (or
// leave the row claimable), record the charge and the earner's daily total.
// An overdraft comes back as a 409 insufficient_funds httpx error with a
// sentence the app can show as is.
func (s *Service) ChargeTx(ctx context.Context, db store.DB, in ChargeInput) (ChargeResult, error) {
	cfg := s.Config()
	now := time.Now()
	res := ChargeResult{Notify: cfg.Notify}
	row := store.PaidCharge{
		ID: s.ids(), Channel: in.Channel, Unit: in.Price.Unit, ConversationID: in.ConversationID,
		CallID: in.CallID, MessageID: in.MessageID, Minute: in.Minute, PayerID: in.PayerID, EarnerID: in.EarnerID,
		DebitCurrency: cfg.DebitCurrency, CreditCurrency: cfg.CreditCurrency, IdemKey: in.IdemKey,
		CreatedAt: now,
	}
	// Promotional unit: per-message and per-minute prices only.
	if cfg.PromoActive(now) {
		kind, quota := "", 0
		switch in.Price.Unit {
		case "message":
			kind, quota = "messages", cfg.PromoFreeMessages
		case "minute":
			kind, quota = "minutes", cfg.PromoFreeMinutes
		}
		if quota > 0 {
			key, _ := s.promoPeriod(cfg, now)
			used, err := s.st.ConsumePromoUnit(ctx, db, in.PayerID, key, kind, quota)
			if err != nil {
				return res, err
			}
			if used {
				row.Promo, row.Status = true, "paid"
				inserted, err := s.st.InsertPaidCharge(ctx, db, row)
				if err != nil {
					return res, err
				}
				res.Charge, res.Applied = row, inserted
				return res, nil
			}
		}
	}
	row.Amount = in.Price.Amount
	row.Fee = cfg.Fee(row.Amount)
	row.Net = row.Amount - row.Fee
	if cfg.ClaimRequired {
		row.Status = "claimable"
		if cfg.ClaimExpiryDays > 0 {
			exp := now.Add(time.Duration(cfg.ClaimExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	} else {
		row.Status = "paid"
	}
	inserted, err := s.st.InsertPaidCharge(ctx, db, row)
	if err != nil {
		return res, err
	}
	if !inserted {
		// Same idempotency key already committed: report it, move nothing.
		prev, err := s.st.PaidChargeByIdem(ctx, in.IdemKey)
		if err != nil {
			return res, err
		}
		res.Charge = prev
		return res, nil
	}
	ref := fmtID(row.ID)
	dc, dd := delta(cfg.DebitCurrency, -row.Amount)
	res.PayerBalance, _, err = s.st.ApplyEntryTx(ctx, db, store.WalletEntry{
		ID: s.ids(), UserID: in.PayerID, Kind: store.WalletPaidContactPay,
		Coins: dc, Diamonds: dd, Ref: "pcpay:" + ref, PeerID: in.EarnerID, Note: payNote(in),
	})
	if err != nil {
		if store.CheckViolation(err) {
			return res, s.insufficient(ctx, cfg, in)
		}
		return res, err
	}
	if row.Fee > 0 {
		if acct := s.feeAccount(ctx, cfg); acct > 0 && acct != in.EarnerID && acct != in.PayerID {
			cc, cd := delta(cfg.CreditCurrency, row.Fee)
			res.FeeBalance, _, err = s.st.ApplyEntryTx(ctx, db, store.WalletEntry{
				ID: s.ids(), UserID: acct, Kind: store.WalletPaidContactFee,
				Coins: cc, Diamonds: cd, Ref: "pcfee:" + ref, PeerID: in.PayerID, Note: "Paid contact fee",
			})
			if err != nil {
				return res, err
			}
			res.FeeAccount = acct
		}
	}
	if !cfg.ClaimRequired && row.Net > 0 {
		cc, cd := delta(cfg.CreditCurrency, row.Net)
		res.EarnerBalance, _, err = s.st.ApplyEntryTx(ctx, db, store.WalletEntry{
			ID: s.ids(), UserID: in.EarnerID, Kind: store.WalletPaidContactEarn,
			Coins: cc, Diamonds: cd, Ref: "pcearn:" + ref, PeerID: in.PayerID, Note: earnNote(in),
		})
		if err != nil {
			return res, err
		}
		res.EarnerMoved = true
		after := pick(cfg.CreditCurrency, res.EarnerBalance)
		before := after - row.Net
		row.BalanceBefore, row.BalanceAfter = &before, &after
		if err := s.st.SetPaidChargeBalances(ctx, db, row.ID, before, after); err != nil {
			return res, err
		}
	}
	if row.Net > 0 {
		if err := s.st.AddPaidDaily(ctx, db, in.EarnerID, s.Calendar().DayOf(now).String(), row.Net); err != nil {
			return res, err
		}
	}
	res.Charge, res.Applied = row, true
	return res, nil
}

// Publish fans the committed charge out: wallet refresh for everyone whose
// balance moved, one paid_charge event per side, and (notify=notice, not
// per-minute) an inbox notice for both.
func (s *Service) Publish(ctx context.Context, r ChargeResult) {
	if !r.Applied {
		return
	}
	c := r.Charge
	if s.wallets != nil && !c.Promo {
		s.wallets.BalanceMoved(c.PayerID, r.PayerBalance)
		if r.EarnerMoved {
			s.wallets.BalanceMoved(c.EarnerID, r.EarnerBalance)
		}
		if r.FeeAccount > 0 {
			s.wallets.BalanceMoved(r.FeeAccount, r.FeeBalance)
		}
	}
	if r.Notify == "off" {
		return
	}
	if s.hub != nil {
		s.hub.Publish(c.PayerID, live.Event{Kind: KindCharge, Rev: c.ID, Data: ChargeEventFor(c, "paid")})
		s.hub.Publish(c.EarnerID, live.Event{Kind: KindCharge, Rev: c.ID, Data: ChargeEventFor(c, "earned")})
	}
	if r.Notify != "notice" || s.notifier == nil || c.Promo || c.Unit == "minute" {
		return
	}
	go s.noticeFor(c)
}

func (s *Service) noticeFor(c store.PaidCharge) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	names, _ := s.st.AuthorsByIDs(ctx, []int64{c.PayerID, c.EarnerID})
	payer, earner := handle(names[c.PayerID]), handle(names[c.EarnerID])
	what := unitLabel(c)
	payTitle := "Paid " + strconv.FormatInt(c.Amount, 10) + " " + c.DebitCurrency
	payBody := what + " to " + earner + "."
	earnTitle := "Earned " + strconv.FormatInt(c.Net, 10) + " " + c.CreditCurrency
	earnBody := what + " from " + payer + "."
	if c.Status == "claimable" {
		earnBody += " Ready to claim."
	}
	params := map[string]string{"type": "paid_contact", "charge_id": fmtID(c.ID), "conversation_id": fmtID(c.ConversationID)}
	logErr("notice payer", s.notifier.Notice(ctx, c.PayerID, s.ids(), payTitle, payBody, c.ID))
	logErr("notice earner", s.notifier.Notice(ctx, c.EarnerID, s.ids(), earnTitle, earnBody, c.ID))
	logErr("push earner", s.notifier.Push(ctx, c.EarnerID, earnTitle, earnBody, params, "paid_contact"))
}

// CallEnded writes the end-of-call summary notice (notify=notice) once the
// call is over, so per-minute billing never produces a notice per minute.
func (s *Service) CallEnded(callID, payerID, earnerID int64, video bool) {
	cfg := s.Config()
	if cfg.Notify != "notice" || s.notifier == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		amount, net, units, err := s.st.PaidCallTotal(ctx, callID)
		if err != nil || units == 0 || (amount == 0 && net == 0) {
			return
		}
		names, _ := s.st.AuthorsByIDs(ctx, []int64{payerID, earnerID})
		kind := "audio call"
		if video {
			kind = "video call"
		}
		dur := strconv.Itoa(units) + " min "
		if units == 1 {
			dur = ""
		}
		payTitle := "Paid " + strconv.FormatInt(amount, 10) + " " + cfg.DebitCurrency
		earnTitle := "Earned " + strconv.FormatInt(net, 10) + " " + cfg.CreditCurrency
		logErr("call notice payer", s.notifier.Notice(ctx, payerID, s.ids(), payTitle,
			dur+kind+" with "+handle(names[earnerID])+".", callID))
		body := dur + kind + " with " + handle(names[payerID]) + "."
		if cfg.ClaimRequired {
			body += " Ready to claim."
		}
		logErr("call notice earner", s.notifier.Notice(ctx, earnerID, s.ids(), earnTitle, body, callID))
	}()
}

// ChargeEvent is the paid_charge payload.
type ChargeEvent struct {
	ChargeID       string `json:"charge_id"`
	Direction      string `json:"direction"` // paid | earned
	Channel        string `json:"channel"`
	Unit           string `json:"unit"`
	ConversationID string `json:"conversation_id"`
	CallID         string `json:"call_id,omitempty"`
	MessageID      string `json:"message_id,omitempty"`
	Minute         int    `json:"minute,omitempty"`
	PeerID         string `json:"peer_id"`
	Amount         int64  `json:"amount"`   // what moved for this side
	Currency       string `json:"currency"` // in this side's currency
	Promo          bool   `json:"promo"`
	Status         string `json:"status"`
	At             string `json:"at"`
}

func ChargeEventFor(c store.PaidCharge, direction string) ChargeEvent {
	ev := ChargeEvent{
		ChargeID: fmtID(c.ID), Direction: direction, Channel: c.Channel, Unit: c.Unit,
		ConversationID: fmtID(c.ConversationID), Minute: c.Minute, Promo: c.Promo, Status: c.Status,
		At: c.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if c.CallID != 0 {
		ev.CallID = fmtID(c.CallID)
	}
	if c.MessageID != 0 {
		ev.MessageID = fmtID(c.MessageID)
	}
	if direction == "paid" {
		ev.PeerID, ev.Amount, ev.Currency = fmtID(c.EarnerID), c.Amount, c.DebitCurrency
	} else {
		ev.PeerID, ev.Amount, ev.Currency = fmtID(c.PayerID), c.Net, c.CreditCurrency
	}
	return ev
}

// insufficient builds the user-facing refusal: what it costs, what they have.
func (s *Service) insufficient(ctx context.Context, cfg Config, in ChargeInput) error {
	have := int64(0)
	if b, err := s.st.GetBalance(ctx, in.PayerID); err == nil {
		have = pick(cfg.DebitCurrency, b)
	}
	who := "this account"
	if names, err := s.st.AuthorsByIDs(ctx, []int64{in.EarnerID}); err == nil {
		if a, ok := names[in.EarnerID]; ok && a.Username != "" {
			who = "@" + a.Username
		}
	}
	return InsufficientError(cfg.DebitCurrency, who, in.Price, in.Channel, have)
}

// InsufficientError is the 409 the app shows verbatim.
func InsufficientError(currency, who string, p Price, channel string, have int64) error {
	cost := strconv.FormatInt(p.Amount, 10) + " " + currency
	var msg string
	switch {
	case channel == ChannelMessage && p.Unit == "conversation":
		msg = "Starting a chat with " + who + " costs " + cost + "."
	case channel == ChannelMessage:
		msg = "Sending a message to " + who + " costs " + cost + "."
	case p.Unit == "minute":
		msg = "Calling " + who + " costs " + cost + " per minute."
	default:
		msg = "Calling " + who + " costs " + cost + " per call."
	}
	msg += " You have " + strconv.FormatInt(have, 10) + " " + currency + "."
	return httpx.E(http.StatusConflict, "insufficient_funds", msg)
}

// IsInsufficient reports whether err is the insufficient_funds refusal.
func IsInsufficient(err error) bool {
	var he *httpx.Error
	return errors.As(err, &he) && he.Code == "insufficient_funds"
}

func delta(cur string, n int64) (coins, diamonds int64) {
	if cur == "diamonds" {
		return 0, n
	}
	return n, 0
}

func pick(cur string, b store.Balance) int64 {
	if cur == "diamonds" {
		return b.Diamonds
	}
	return b.Coins
}

func payNote(in ChargeInput) string {
	switch {
	case in.Channel == ChannelMessage && in.Price.Unit == "conversation":
		return "Paid chat unlock"
	case in.Channel == ChannelMessage:
		return "Paid message"
	case in.Channel == ChannelVideo:
		return "Paid video call"
	default:
		return "Paid audio call"
	}
}

func earnNote(in ChargeInput) string {
	switch {
	case in.Channel == ChannelMessage:
		return "Message earning"
	case in.Channel == ChannelVideo:
		return "Video call earning"
	default:
		return "Audio call earning"
	}
}

func unitLabel(c store.PaidCharge) string {
	switch {
	case c.Channel == ChannelMessage && c.Unit == "conversation":
		return "Chat unlock"
	case c.Channel == ChannelMessage:
		return "Message"
	case c.Channel == ChannelVideo:
		return "Video call"
	default:
		return "Audio call"
	}
}

func handle(a store.Author) string {
	if a.Username != "" {
		return "@" + a.Username
	}
	if a.FullName != "" {
		return a.FullName
	}
	return "someone"
}
