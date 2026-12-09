package broadcast

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"xani.dev/identity/internal/gifting"
	gstore "xani.dev/identity/internal/gifting/store"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// The gifting engine owns eligibility, distribution and the gift record.
// The room layer stays what it is: presence, seats, PK score, the room
// stream. When Deps.Gifting is set every send goes through the engine;
// when nil the legacy fixed split in SendGift stays in force.

func (s *Service) giftViewFromEngine(ctx context.Context, g gstore.Gift) GiftView {
	return GiftView{
		ID: id64(g.ID), CategoryID: id64(g.CategoryID), Title: g.Title, CoinPrice: g.CoinPrice,
		ListingURL: s.mediaURL(g.ListingKey), AnimationURL: s.mediaURL(g.AnimationKey), AnimationMime: g.AnimationMime,
		SoundURL: s.mediaURL(g.SoundKey), SoundMime: g.SoundMime, DurationMs: g.DurationMs, Lucky: s.gifting.Lucky(ctx, g),
	}
}

func liveRoleCode(role string) int16 {
	switch role {
	case "host":
		return gifting.LiveRoleHost
	case "guest":
		return gifting.LiveRoleGuest
	case "viewer":
		return gifting.LiveRoleViewer
	}
	return gifting.LiveRoleNone
}

func liveModeCode(kind string) int16 {
	if kind == "audio" {
		return gifting.ModeAudio
	}
	return gifting.ModeVideo
}

// pkContext is the receiver's PK position, if a battle is fighting.
func pkContext(r *room, receiver int64) (inPk bool, match int64, side int16) {
	b := r.pk.Load()
	if b == nil {
		return false, 0, 0
	}
	b.mu.Lock()
	fighting := b.phase == pkFighting
	b.mu.Unlock()
	if !fighting {
		return false, 0, 0
	}
	switch receiver {
	case b.leftHost:
		return true, b.id, 1
	case b.rightHost:
		return true, b.id, 2
	}
	return true, b.id, 0
}

// sendEngine is SendGift's body once the room checks have passed. The
// engine decides and commits; sendEngineOne turns the outcome into the room
// frame, the seat / PK counters and the balance pushes, and this wrapper
// publishes it — the multi path holds the publish back and sends one frame
// for the whole bundle instead.
func (s *Service) sendEngine(ctx context.Context, r *room, roomID, sender, receiver, giftID int64, count, combo int, clientID string) (SendGiftResult, error) {
	idem := id64(roomID) + ":" + id64(sender) + ":" + clientID
	res, notify, err := s.sendEngineOne(ctx, r, roomID, sender, receiver, giftID, count, combo, clientID, idem)
	if err != nil {
		return SendGiftResult{}, err
	}
	if !res.Replayed && notify {
		s.publishGift(r, &res.Gift)
	}
	return res, nil
}

// sendEngineMulti lands one gift on several receivers through the engine: the
// bundle is priced at the door, then each receiver is their own engine send —
// their own eligibility, their own distribution policy, their own ledger row,
// idempotent on clientID+receiver. A pairing a rule refuses is skipped rather
// than sinking everyone else's copy; a sender who runs dry stops the row where
// it stopped. ONE frame is published at the end, so the room plays a single
// animation for the whole bundle.
func (s *Service) sendEngineMulti(ctx context.Context, r *room, roomID, sender int64, receivers []int64, giftID int64, count, combo int, clientID string) (SendGiftResult, error) {
	g, ok := s.gifting.GiftByID(ctx, giftID)
	if !ok {
		return SendGiftResult{}, httpx.E(http.StatusNotFound, "gift_unavailable", "That gift is not available right now.")
	}
	if err := s.requireCoins(ctx, sender, g.CoinPrice*int64(count)*int64(len(receivers)), len(receivers)); err != nil {
		return SendGiftResult{}, err
	}
	base := id64(roomID) + ":" + id64(sender) + ":" + clientID
	var out SendGiftResult
	var firstErr error
	applied, notifyAny := 0, false
	for _, receiver := range receivers {
		res, notify, err := s.sendEngineOne(ctx, r, roomID, sender, receiver, giftID, count, combo, clientID, base+":"+id64(receiver))
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			var he *httpx.Error
			if errors.As(err, &he) && he.Code == "insufficient_funds" && len(out.Gift.Receivers) > 0 {
				// Ran dry mid-bundle (a race past the door check): what has
				// landed, landed; the receivers list is the truth.
				slog.Error("live: multi gift stopped short", "room", roomID, "sender", sender, "receiver", receiver)
				break
			}
			// One refused pairing (a rule, a leave race) must not sink the
			// rest of the bundle.
			continue
		}
		if !res.Replayed {
			applied++
			notifyAny = notifyAny || notify
		}
		if len(out.Gift.Receivers) == 0 {
			first := res.Gift
			first.Receivers = []Person{first.Receiver}
			// Per-receiver extras make no sense summed across people.
			first.ReceiverTodayDiamonds, first.ReceiverLiveCoins = 0, 0
			out = SendGiftResult{Gift: first, Balance: res.Balance}
			continue
		}
		out.Balance = res.Balance
		out.Gift.TotalCoins += res.Gift.TotalCoins
		out.Gift.ReceiverDiamonds += res.Gift.ReceiverDiamonds
		out.Gift.CashbackCoins += res.Gift.CashbackCoins
		// The draw runs per receiver, so a bundle can win more than once;
		// the room hears one strip for what the whole bundle paid back.
		out.Gift.RandomWinCoins += res.Gift.RandomWinCoins
		if out.Gift.RandomWinBanner == "" {
			out.Gift.RandomWinBanner = res.Gift.RandomWinBanner
		}
		if out.Gift.RandomWinSound == "" {
			out.Gift.RandomWinSound = res.Gift.RandomWinSound
		}
		out.Gift.RoomCoins = res.Gift.RoomCoins
		out.Gift.RoomDiamonds = res.Gift.RoomDiamonds
		out.Gift.Receivers = append(out.Gift.Receivers, res.Gift.Receiver)
	}
	if len(out.Gift.Receivers) == 0 {
		if firstErr != nil {
			return SendGiftResult{}, firstErr
		}
		return SendGiftResult{}, httpx.E(http.StatusBadGateway, "gift_failed", "The gift could not be sent right now.")
	}
	out.Gift.Receiver = out.Gift.Receivers[0]
	out.Replayed = applied == 0
	if applied > 0 && notifyAny {
		s.publishGift(r, &out.Gift)
	}
	return out, nil
}

// sendEngineOne executes one sender → receiver copy and applies every side
// effect except the room publish, which the caller owns. notify reports
// whether the engine wants this landing announced in the room.
func (s *Service) sendEngineOne(ctx context.Context, r *room, roomID, sender, receiver, giftID int64, count, combo int, clientID, idem string) (_ SendGiftResult, notify bool, _ error) {
	g, ok := s.gifting.GiftByID(ctx, giftID)
	if !ok {
		return SendGiftResult{}, false, httpx.E(http.StatusNotFound, "gift_unavailable", "That gift is not available right now.")
	}
	gift := s.giftViewFromEngine(ctx, g)

	// Briefs before the money moves: the frame must be complete the instant
	// the transaction commits.
	people, err := s.peopleBriefs(ctx, r, []int64{sender, receiver})
	if err != nil {
		return SendGiftResult{}, false, mapErr(err)
	}
	from, to := people[sender], people[receiver]
	from.Role, to.Role = r.roleOf(sender), r.roleOf(receiver)
	inPk, match, side := pkContext(r, receiver)

	out, err := s.gifting.Send(ctx, gifting.SendRequest{
		SenderID: sender, ReceiverID: receiver, RoomID: roomID, GiftID: g.ID, Count: count, Combo: combo, ClientKey: idem,
		LiveRole: liveRoleCode(to.Role), LiveMode: liveModeCode(r.kind), InPk: inPk, PkMatch: match, PkSide: side,
		// The door checked the host; a viewer-to-viewer pair was checked by
		// SendGift before reaching here.
		BlockChecked: true,
	})
	if err != nil {
		var denied *gifting.Denied
		switch {
		case errors.As(err, &denied):
			return SendGiftResult{}, false, httpx.E(http.StatusForbidden, "gift_"+denied.Code, denied.Text)
		case errors.Is(err, gifting.ErrInsufficientFunds):
			return SendGiftResult{}, false, httpx.E(http.StatusConflict, "insufficient_funds", gifting.Describe(gifting.ReasonInsufficient))
		case errors.Is(err, gifting.ErrGiftUnavailable):
			return SendGiftResult{}, false, httpx.E(http.StatusNotFound, "gift_unavailable", "That gift is not available right now.")
		}
		slog.Error("live: send gift (engine)", "room", roomID, "sender", sender, "err", err)
		return SendGiftResult{}, false, mapErr(err)
	}
	f := out.Fact

	if out.Applied && s.levels != nil {
		// Lifetime totals moved inside the gift transaction (levels hook);
		// one primary-key probe places both sides on the ladders.
		if totals, err := s.st.GiftTotalsByIDs(ctx, []int64{sender, receiver}); err == nil {
			s.levelsMoved(ctx, r, totals)
			if t, ok := totals[sender]; ok {
				from.SenderLevel, from.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
			}
			if t, ok := totals[receiver]; ok {
				to.SenderLevel, to.ReceiverLevel = s.levelsOf(ctx, t.SentCoins, t.ReceivedCoins)
			}
		}
	}

	bal := WalletView{Coins: out.Sender.Coins, Diamonds: out.Sender.Diamonds, Beans: out.Sender.Beans, Rev: out.Sender.Rev}
	ev := GiftEvent{
		ID: id64(f.ID), RoomID: id64(roomID), ClientID: clientID, Gift: gift,
		Sender: from, Receiver: to, Count: f.Count, Combo: f.Combo,
		TotalCoins: f.TotalCoins, ReceiverDiamonds: f.ReceiverDiamonds,
		ReceiverTodayDiamonds: out.ReceiverTodayDiamonds, CashbackCoins: f.CashbackCoins,
		RandomWinCoins:  f.RandomWinCoins,
		RandomWinBanner: out.RandomWinBanner,
		AtMs:            f.CreatedAt.UnixMilli(),
	}
	if !out.Applied {
		ev.RoomCoins = r.giftCoins.Load()
		ev.RoomDiamonds = r.giftDiamonds.Load()
		return SendGiftResult{Gift: ev, Balance: bal, Replayed: true}, false, nil
	}

	ev.RoomCoins = r.giftCoins.Add(f.TotalCoins)
	ev.RoomDiamonds = r.giftDiamonds.Add(f.ReceiverDiamonds)
	r.giftCount.Add(1)
	r.dirty.Store(true)
	s.stageCoins(r, receiver, f.TotalCoins, f.ReceiverDiamonds)
	s.pkCoins(r, receiver, f.TotalCoins, f.ReceiverDiamonds)
	s.pkSent(r, sender, f.TotalCoins)
	ev.ReceiverLiveCoins = s.receiverLiveCoins(r, receiver)

	if s.wallets != nil {
		s.wallets.BalanceMoved(sender, out.Sender)
		if receiver != sender {
			s.wallets.BalanceMoved(receiver, out.Receiver)
		}
	}
	return SendGiftResult{Gift: ev, Balance: bal}, out.Notify.Chat, nil
}

// receiverLiveCoins is the receiver's seat total in this live.
func (s *Service) receiverLiveCoins(r *room, receiver int64) int64 {
	if receiver == r.host {
		return r.hostCoins.Load()
	}
	r.pmu.Lock()
	defer r.pmu.Unlock()
	if st, ok := r.guests[receiver]; ok {
		return st.coins
	}
	return 0
}

// GiftCatalogFor is the sheet for one viewer in one room: every gift carries
// whether this sender may send it to this receiver and why not.
func (s *Service) GiftCatalogFor(ctx context.Context, viewer, roomID, receiver int64) (gifting.CatalogTree, error) {
	if s.gifting == nil {
		return gifting.CatalogTree{}, httpx.E(http.StatusNotImplemented, "gifting_off", "Gifting engine is not enabled.")
	}
	cc := gifting.CatalogContext{SenderID: viewer, ReceiverID: receiver}
	if roomID > 0 {
		if r := s.get(roomID); r != nil {
			if receiver <= 0 {
				cc.ReceiverID = r.host
			}
			cc.RoomID = roomID
			cc.LiveMode = liveModeCode(r.kind)
			cc.LiveRole = liveRoleCode(r.roleOf(cc.ReceiverID))
			cc.InPk, _, _ = pkContext(r, cc.ReceiverID)
		}
	}
	t, err := s.gifting.CatalogFor(ctx, cc)
	if err != nil {
		return gifting.CatalogTree{}, mapErr(err)
	}
	return t, nil
}

// Gifting exposes the engine to the API layer (nil when off).
func (s *Service) Gifting() *gifting.Service { return s.gifting }

// LiveRoleOf reports a user's seat in a room ("" when not open).
func (s *Service) LiveRoleOf(roomID, user int64) string {
	r := s.get(roomID)
	if r == nil {
		return ""
	}
	return r.roleOf(user)
}

// RoomHost is the host of an open room (0 when not open).
func (s *Service) RoomHost(roomID int64) int64 {
	r := s.get(roomID)
	if r == nil {
		return 0
	}
	return r.host
}

// LevelsHook returns the gift-transaction hook that moves lifetime totals
// (the level ladders read them). Supplied to the engine by main.
func LevelsHook() gstore.TxHook {
	return func(ctx context.Context, tx pgx.Tx, f gstore.Fact) error {
		_, err := store.BumpGiftTotals(ctx, tx, f.SenderID, f.ReceiverID, f.TotalCoins, f.CreatedAt)
		return err
	}
}

// RewardsHook returns the gift-transaction hook that feeds the live-reward
// gift conditions (day cache + dirty marker) on the same transaction.
func RewardsHook(rw Rewards) gstore.TxHook {
	return func(ctx context.Context, tx pgx.Tx, f gstore.Fact) error {
		if rw == nil || f.TotalCoins <= 0 {
			return nil
		}
		day, mask, debounce := rw.GiftTx(time.Now())
		if day.IsZero() {
			return nil
		}
		if err := store.BumpRewardGiftMetrics(ctx, tx, f.SenderID, f.ReceiverID, f.TotalCoins, f.ReceiverDiamonds, day); err != nil {
			return err
		}
		if mask == 0 {
			return nil
		}
		for uid, m := range store.RewardDirtyParties(f.ReceiverID, f.SenderID, mask) {
			if err := store.MarkRewardDirty(ctx, tx, uid, m, debounce); err != nil {
				return err
			}
		}
		return nil
	}
}
