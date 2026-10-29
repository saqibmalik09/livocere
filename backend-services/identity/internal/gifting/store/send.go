package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	idstore "xani.dev/identity/internal/store"
)

// Fact is one committed gift: the immutable record every surface reads.
type Fact struct {
	ID                    int64     `json:"id,string"`
	CreatedAt             time.Time `json:"created_at"`
	Day                   time.Time `json:"day"`
	RoomID                int64     `json:"room_id,string,omitempty"`
	// PostID is set when the gift was sent on a feed post (creator rewards);
	// live gifts keep 0. Never overloaded onto RoomID: the room projections
	// must not mix contexts.
	PostID                int64     `json:"post_id,string,omitempty"`
	SenderID              int64     `json:"sender_id,string"`
	ReceiverID            int64     `json:"receiver_id,string"`
	GiftID                int64     `json:"gift_id,string"`
	GiftTitle             string    `json:"gift_title"`
	UnitCoins             int64     `json:"unit_coins"`
	Count                 int       `json:"count"`
	TotalCoins            int64     `json:"total_coins"`
	Combo                 int       `json:"combo"`
	IdemKey               string    `json:"idem_key"`
	ReceiverDiamonds      int64     `json:"receiver_diamonds"`
	PlatformDiamonds      int64     `json:"platform_diamonds"`
	ShareDiamonds         int64     `json:"share_diamonds"`
	CashbackCoins         int64     `json:"cashback_coins"`
	RandomWinCoins        int64     `json:"random_win_coins,omitempty"`
	Status                int16     `json:"status"`
	ReversedBy            int64     `json:"reversed_by,string,omitempty"`
	ReversedAt            *time.Time `json:"reversed_at,omitempty"`
	ReverseReason         string    `json:"reverse_reason,omitempty"`
	SenderRoleID          int16     `json:"sender_role_id"`
	ReceiverRoleID        int16     `json:"receiver_role_id"`
	LiveRole              int16     `json:"live_role"`
	LiveMode              int16     `json:"live_mode"`
	PkMatchID             int64     `json:"pk_match_id,string,omitempty"`
	PkSide                int16     `json:"pk_side,omitempty"`
	CatalogVersion        int64     `json:"catalog_version"`
	ConversionVersion     int       `json:"conversion_version"`
	DistributableValue    int64     `json:"distributable_value"`
	EligibilityVersionID  int64     `json:"eligibility_version_id,string,omitempty"`
	DistributionVersionID int64     `json:"distribution_version_id,string,omitempty"`
	ProgramVersionIDs     []int64   `json:"program_version_ids,omitempty"`
	AnalyticsExcluded     bool      `json:"analytics_excluded,omitempty"`
}

const factCols = `id, created_at, day, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo,
	idem_key, receiver_diamonds, platform_diamonds, share_diamonds, cashback_coins, random_win_coins, status, COALESCE(reversed_by, 0), reversed_at, reverse_reason,
	sender_role_id, receiver_role_id, live_role, live_mode, pk_match_id, pk_side, catalog_version, conversion_version, distributable_value,
	eligibility_version_id, distribution_version_id, program_version_ids, analytics_excluded, post_id`

func scanFact(row pgx.Row) (Fact, error) {
	var f Fact
	err := row.Scan(&f.ID, &f.CreatedAt, &f.Day, &f.RoomID, &f.SenderID, &f.ReceiverID, &f.GiftID, &f.GiftTitle, &f.UnitCoins, &f.Count, &f.TotalCoins, &f.Combo,
		&f.IdemKey, &f.ReceiverDiamonds, &f.PlatformDiamonds, &f.ShareDiamonds, &f.CashbackCoins, &f.RandomWinCoins, &f.Status, &f.ReversedBy, &f.ReversedAt, &f.ReverseReason,
		&f.SenderRoleID, &f.ReceiverRoleID, &f.LiveRole, &f.LiveMode, &f.PkMatchID, &f.PkSide, &f.CatalogVersion, &f.ConversionVersion, &f.DistributableValue,
		&f.EligibilityVersionID, &f.DistributionVersionID, &f.ProgramVersionIDs, &f.AnalyticsExcluded, &f.PostID)
	if noRows(err) {
		return Fact{}, ErrNotFound
	}
	return f, err
}

// Participant is one node of a chain snapshot (depth 0 = the party).
type Participant struct {
	Side         int16 `json:"side"`
	Depth        int16 `json:"depth"`
	UserID       int64 `json:"user_id,string"`
	RoleID       int16 `json:"role_id"`
	MembershipID int64 `json:"membership_id,string,omitempty"`
}

// Allocation is one planned distribution row. Inline rows move money inside
// the gift transaction (receiver, sender cashback, platform append); the
// rest are written pending and settled by the worker.
type Allocation struct {
	ID                int64           `json:"id,string"`
	Target            string          `json:"target"`
	Relation          string          `json:"relation"`
	Depth             int16           `json:"depth"`
	BeneficiaryID     int64           `json:"beneficiary_id,string"`
	BeneficiaryRoleID int16           `json:"beneficiary_role_id"`
	Bps               int             `json:"bps"`
	Fixed             int64           `json:"fixed"`
	Value             int64           `json:"value"`
	Diamonds          int64           `json:"diamonds"`
	Coins             int64           `json:"coins"`
	Beans             int64           `json:"beans,omitempty"`
	Idem              string          `json:"idem"`
	Inline            bool            `json:"inline"`
	// Held parks the row for a creator claim (settle_state 6): no wallet move
	// now, never picked by the settler; a creator_rewards row is the ticket
	// and the money lands on claim under this row's Idem key.
	Held bool `json:"held,omitempty"`
	// Skipped allocations are recorded (settle_state 5) with the reason in
	// Calc so the ledger explains every zero.
	Skipped bool            `json:"skipped"`
	Calc    json.RawMessage `json:"calc,omitempty"`
	// WalletKind / Note / LedgerOnly drive the wallet move for inline rows.
	WalletKind int16  `json:"-"`
	Note       string `json:"-"`
	LedgerOnly bool   `json:"-"`
	// Filled after the move.
	WalletEntryID int64 `json:"wallet_entry_id,string,omitempty"`
	SettleState   int16 `json:"settle_state"`
}

// OutboxItem is a notification queued with the gift.
type OutboxItem struct {
	ID      int64
	UserID  int64
	Channel string
	Payload any
}

// TxHook runs inside the gift transaction after the fact is written (levels,
// rewards). A hook error rolls the gift back.
type TxHook func(ctx context.Context, tx pgx.Tx, f Fact) error

// SendInput is the engine's fully planned gift.
type SendInput struct {
	Fact         Fact
	Participants []Participant
	Allocations  []Allocation
	CategoryIDs  []int64
	Outbox       []OutboxItem
	Hooks        []TxHook
	// Entry ids for the sender debit (always needed) and per-allocation
	// wallet entries (Allocation.ID doubles as the ledger row id; the wallet
	// entry id is WalletEntryIDs[i]).
	SenderEntryID  int64
	WalletEntryIDs []int64
	Ledger         WalletLedger
	// RandomRewardDay bumps the sender's day-cap counter inside this same
	// transaction. Nil on every gift that did not draw a win: zero overhead
	// (no query, no row) on the path that existed before this feature.
	RandomRewardDay *RandomRewardDayUpsert
}

// RandomRewardDayUpsert is one gift's effect on a sender's random-reward
// day row: the win to add to their per-business-day total (the per-user
// daily cap probe), and, when the running band is on, the sending and the
// platform share the band measures itself against.
type RandomRewardDayUpsert struct {
	UserID int64
	Day    time.Time
	Coins  int64
	// Band fields, all zero unless the gift's policy turns the running band
	// on. SentCoins/PoolCoins accumulate into the day like Coins does;
	// Bank/Gifts are a running level the newest row carries, so they
	// replace rather than add. Track makes the row happen on a gift that
	// paid nothing, which the band needs and the day cap alone never did.
	SentCoins int64
	PoolCoins int64
	Bank      int64
	Gifts     int
	Track     bool
}

// WalletLedger is the shared double-entry ledger (identity store).
type WalletLedger interface {
	ApplyEntryTx(ctx context.Context, db idstore.DB, e idstore.WalletEntry) (idstore.Balance, bool, error)
}

// SendResult is what the service renders and publishes.
type SendResult struct {
	Fact     Fact
	Applied  bool
	Sender   idstore.Balance
	Receiver idstore.Balance
	// Today is the receiver's business-day totals after this gift
	// (diamonds, count) and the sender's (coins), from the projection upsert.
	ReceiverTodayDiamonds int64
	ReceiverTodayCount    int64
	SenderTodayCoins      int64
	Allocations           []Allocation
}

// ErrInsufficientFunds: the sender's coins did not cover the gift.
var ErrInsufficientFunds = errors.New("gifting: insufficient funds")

// Send writes the gift as one transaction:
//
//  1. idempotency row (a replayed key returns the stored fact, nothing moves),
//  2. the fact, participants, planned ledger rows,
//  3. sender debit (wallets CHECK coins >= 0 is the overdraft rule),
//  4. inline allocations: receiver diamonds, sender cashback, platform
//     append-only ledger row (no wallets row: no hot spot),
//  5. projections: user_daily (RETURNING today), peer_daily, room_contrib,
//     platform_daily shard, progress event, outbox,
//  6. caller hooks (levels, rewards) on the same tx.
func (s *Store) Send(ctx context.Context, in SendInput) (SendResult, error) {
	f := in.Fact
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SendResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// 1. Exactly-once.
	var claimed int64
	err = tx.QueryRow(ctx,
		`INSERT INTO gifting.gift_idem (idem_key, gift_id) VALUES ($1, $2) ON CONFLICT (idem_key) DO NOTHING RETURNING gift_id`,
		f.IdemKey, f.ID).Scan(&claimed)
	if noRows(err) {
		_ = tx.Rollback(ctx)
		return s.replay(ctx, f.IdemKey, f.SenderID)
	}
	if err != nil {
		return SendResult{}, err
	}

	// 2. Fact.
	f, err = scanFact(tx.QueryRow(ctx,
		`INSERT INTO gifting.gifts (id, created_at, day, room_id, sender_id, receiver_id, gift_id, gift_title, unit_coins, count, total_coins, combo,
		   idem_key, receiver_diamonds, platform_diamonds, share_diamonds, cashback_coins, random_win_coins, status,
		   sender_role_id, receiver_role_id, live_role, live_mode, pk_match_id, pk_side, catalog_version, conversion_version, distributable_value,
		   eligibility_version_id, distribution_version_id, program_version_ids, post_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, 1, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31)
		 RETURNING `+factCols,
		f.ID, f.CreatedAt, f.Day, f.RoomID, f.SenderID, f.ReceiverID, f.GiftID, f.GiftTitle, f.UnitCoins, f.Count, f.TotalCoins, f.Combo,
		f.IdemKey, f.ReceiverDiamonds, f.PlatformDiamonds, f.ShareDiamonds, f.CashbackCoins, f.RandomWinCoins,
		f.SenderRoleID, f.ReceiverRoleID, f.LiveRole, f.LiveMode, f.PkMatchID, f.PkSide, f.CatalogVersion, f.ConversionVersion, f.DistributableValue,
		f.EligibilityVersionID, f.DistributionVersionID, nonNil(f.ProgramVersionIDs), f.PostID))
	if err != nil {
		return SendResult{}, err
	}

	if len(in.Participants) > 0 {
		rows := make([][]any, 0, len(in.Participants))
		for _, p := range in.Participants {
			rows = append(rows, []any{f.ID, f.CreatedAt, p.Side, p.Depth, p.UserID, p.RoleID, p.MembershipID})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"gifting", "gift_participants"},
			[]string{"gift_id", "created_at", "side", "depth", "user_id", "role_id", "membership_id"},
			pgx.CopyFromRows(rows)); err != nil {
			return SendResult{}, err
		}
	}

	// 3. Sender debit.
	res := SendResult{Fact: f, Applied: true}
	if f.TotalCoins > 0 {
		bal, _, err := in.Ledger.ApplyEntryTx(ctx, tx, idstore.WalletEntry{
			ID: in.SenderEntryID, UserID: f.SenderID, Kind: idstore.WalletGiftSent, Coins: -f.TotalCoins,
			Ref: "gift:" + f.IdemKey, PeerID: f.ReceiverID, Note: giftNote(f.GiftTitle, f.Count),
		})
		if err != nil {
			if idstore.CheckViolation(err) {
				return SendResult{}, ErrInsufficientFunds
			}
			return SendResult{}, err
		}
		res.Sender = bal
	} else {
		if res.Sender, err = balanceTx(ctx, tx, f.SenderID); err != nil {
			return SendResult{}, err
		}
	}

	// 4. Allocations: inline moves + ledger rows.
	receiverSeen := false
	for i := range in.Allocations {
		a := &in.Allocations[i]
		switch {
		case a.Skipped:
			a.SettleState = 5
		case a.Held:
			// Creator claim flow: recorded, not paid. The settler only picks
			// state 2, so held rows wait for POST /v1/creator/claim.
			a.SettleState = 6
		case a.Inline:
			a.SettleState = 1
			if a.Diamonds == 0 && a.Coins == 0 && a.Beans == 0 {
				break
			}
			eid := int64(0)
			if i < len(in.WalletEntryIDs) {
				eid = in.WalletEntryIDs[i]
			}
			if eid == 0 {
				return SendResult{}, errors.New("gifting: missing wallet entry id")
			}
			a.WalletEntryID = eid
			if a.LedgerOnly {
				// Platform: append only; its balance is a SUM over its ledger.
				if _, err := tx.Exec(ctx,
					`INSERT INTO wallet_entries (id, user_id, kind, coins, diamonds, ref, peer_id, note)
					 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (ref) DO NOTHING`,
					eid, a.BeneficiaryID, a.WalletKind, a.Coins, a.Diamonds, a.Idem, f.SenderID, a.Note); err != nil {
					return SendResult{}, err
				}
				break
			}
			peer := f.SenderID
			if a.BeneficiaryID == f.SenderID {
				peer = f.ReceiverID
			}
			bal, _, err := in.Ledger.ApplyEntryTx(ctx, tx, idstore.WalletEntry{
				ID: eid, UserID: a.BeneficiaryID, Kind: a.WalletKind, Coins: a.Coins, Diamonds: a.Diamonds, Beans: a.Beans,
				Ref: a.Idem, PeerID: peer, Note: a.Note,
			})
			if err != nil {
				return SendResult{}, err
			}
			if a.BeneficiaryID == f.ReceiverID {
				res.Receiver, receiverSeen = bal, true
			}
			if a.BeneficiaryID == f.SenderID {
				res.Sender = bal
			}
		default:
			a.SettleState = 2
		}
	}
	if !receiverSeen {
		if res.Receiver, err = balanceTx(ctx, tx, f.ReceiverID); err != nil {
			return SendResult{}, err
		}
	}
	if len(in.Allocations) > 0 {
		rows := make([][]any, 0, len(in.Allocations))
		for _, a := range in.Allocations {
			var we *int64
			if a.WalletEntryID != 0 {
				v := a.WalletEntryID
				we = &v
			}
			var settledAt *time.Time
			if a.SettleState == 1 || a.SettleState == 5 {
				t := f.CreatedAt
				settledAt = &t
			}
			rows = append(rows, []any{a.ID, f.CreatedAt, f.ID, int16(1), a.Target, a.Relation, a.Depth, a.BeneficiaryID, a.BeneficiaryRoleID,
				a.Bps, a.Fixed, a.Value, a.Diamonds, a.Coins, a.Beans, a.Idem, we, a.SettleState, settledAt, calcOrNil(a.Calc)})
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"gifting", "distribution_ledger"},
			[]string{"id", "created_at", "gift_id", "kind", "target", "relation", "depth", "beneficiary_id", "beneficiary_role_id",
				"bps", "fixed", "value", "diamonds", "coins", "beans", "idem", "wallet_entry_id", "settle_state", "settled_at", "calc"},
			pgx.CopyFromRows(rows)); err != nil {
			return SendResult{}, err
		}
	}
	res.Allocations = in.Allocations

	// 5. Projections.
	if err := tx.QueryRow(ctx,
		`INSERT INTO gifting.user_daily (user_id, day, direction, coins, value, diamonds, count)
		 VALUES ($1, $2, 1, $3, $4, $5, 1)
		 ON CONFLICT (user_id, day, direction) DO UPDATE SET
		   coins = gifting.user_daily.coins + EXCLUDED.coins, value = gifting.user_daily.value + EXCLUDED.value,
		   diamonds = gifting.user_daily.diamonds + EXCLUDED.diamonds, count = gifting.user_daily.count + 1, updated_at = now()
		 RETURNING diamonds, count`,
		f.ReceiverID, f.Day, f.TotalCoins, f.DistributableValue, f.ReceiverDiamonds).Scan(&res.ReceiverTodayDiamonds, &res.ReceiverTodayCount); err != nil {
		return SendResult{}, err
	}
	if err := tx.QueryRow(ctx,
		`INSERT INTO gifting.user_daily (user_id, day, direction, coins, value, cashback_coins, count)
		 VALUES ($1, $2, 2, $3, $4, $5, 1)
		 ON CONFLICT (user_id, day, direction) DO UPDATE SET
		   coins = gifting.user_daily.coins + EXCLUDED.coins, value = gifting.user_daily.value + EXCLUDED.value,
		   cashback_coins = gifting.user_daily.cashback_coins + EXCLUDED.cashback_coins, count = gifting.user_daily.count + 1, updated_at = now()
		 RETURNING coins`,
		f.SenderID, f.Day, f.TotalCoins, f.DistributableValue, f.CashbackCoins).Scan(&res.SenderTodayCoins); err != nil {
		return SendResult{}, err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO gifting.peer_daily (user_id, day, direction, peer_id, gift_id, coins, diamonds, count, last_at, last_gift_id)
		 VALUES ($1, $3, 1, $2, $4, $5, $6, 1, $7, $8), ($2, $3, 2, $1, $4, $5, $6, 1, $7, $8)
		 ON CONFLICT (user_id, day, direction, peer_id, gift_id) DO UPDATE SET
		   coins = gifting.peer_daily.coins + EXCLUDED.coins, diamonds = gifting.peer_daily.diamonds + EXCLUDED.diamonds,
		   count = gifting.peer_daily.count + 1, last_at = EXCLUDED.last_at, last_gift_id = EXCLUDED.last_gift_id`,
		f.ReceiverID, f.SenderID, f.Day, f.GiftID, f.TotalCoins, f.ReceiverDiamonds, f.CreatedAt, f.ID); err != nil {
		return SendResult{}, err
	}
	if f.RoomID > 0 {
		if _, err := tx.Exec(ctx,
			`INSERT INTO gifting.room_contrib (room_id, receiver_id, sender_id, coins, diamonds, count, last_at)
			 VALUES ($1, $2, $3, $4, $5, 1, $6)
			 ON CONFLICT (room_id, receiver_id, sender_id) DO UPDATE SET
			   coins = gifting.room_contrib.coins + EXCLUDED.coins, diamonds = gifting.room_contrib.diamonds + EXCLUDED.diamonds,
			   count = gifting.room_contrib.count + 1, last_at = EXCLUDED.last_at`,
			f.RoomID, f.ReceiverID, f.SenderID, f.TotalCoins, f.ReceiverDiamonds, f.CreatedAt); err != nil {
			return SendResult{}, err
		}
	}
	// Post gift: creator projections + claim tickets, same transaction. The
	// receiver credit rows carry the amount in the configured payout
	// currency; summing them is the "this post earned X" number.
	if f.PostID > 0 {
		var earned int64
		for _, a := range in.Allocations {
			if a.WalletKind != idstore.WalletGiftReceived || a.Skipped {
				continue
			}
			amount := a.Coins + a.Diamonds + a.Beans
			earned += amount
			if a.Held && amount > 0 {
				// The claim ticket. The wallet moves on claim under a.Idem,
				// so a replayed claim can never pay twice.
				if _, err := tx.Exec(ctx,
					`INSERT INTO creator_rewards (id, user_id, post_id, kind, gift_fact_id, amount, currency, status, ledger_idem, note)
					 VALUES ($1, $2, $3, 1, $4, $5, $6, 2, $7, $8)
					 ON CONFLICT (ledger_idem) DO NOTHING`,
					a.ID, f.ReceiverID, f.PostID, f.ID, amount, allocCurrency(a), a.Idem, giftNote(f.GiftTitle, f.Count)); err != nil {
					return SendResult{}, err
				}
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO creator_post_stats (post_id, author_id, gift_count, gift_coins, earned)
			 VALUES ($1, $2, 1, $3, $4)
			 ON CONFLICT (post_id) DO UPDATE SET
			   gift_count = creator_post_stats.gift_count + 1,
			   gift_coins = creator_post_stats.gift_coins + EXCLUDED.gift_coins,
			   earned = creator_post_stats.earned + EXCLUDED.earned, updated_at = now()`,
			f.PostID, f.ReceiverID, f.TotalCoins, earned); err != nil {
			return SendResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO creator_user_daily (user_id, day, gift_count, gift_coins, earned)
			 VALUES ($1, $2, 1, $3, $4)
			 ON CONFLICT (user_id, day) DO UPDATE SET
			   gift_count = creator_user_daily.gift_count + 1,
			   gift_coins = creator_user_daily.gift_coins + EXCLUDED.gift_coins,
			   earned = creator_user_daily.earned + EXCLUDED.earned, updated_at = now()`,
			f.ReceiverID, f.Day, f.TotalCoins, earned); err != nil {
			return SendResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO creator_post_senders (post_id, sender_id, gift_count, gift_coins, last_at)
			 VALUES ($1, $2, 1, $3, $4)
			 ON CONFLICT (post_id, sender_id) DO UPDATE SET
			   gift_count = creator_post_senders.gift_count + 1,
			   gift_coins = creator_post_senders.gift_coins + EXCLUDED.gift_coins,
			   last_at = EXCLUDED.last_at`,
			f.PostID, f.SenderID, f.TotalCoins, f.CreatedAt); err != nil {
			return SendResult{}, err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO gifting.platform_daily (day, shard, coins, value, receiver_diamonds, platform_diamonds, share_diamonds, cashback_coins, count)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1)
		 ON CONFLICT (day, shard) DO UPDATE SET
		   coins = gifting.platform_daily.coins + EXCLUDED.coins, value = gifting.platform_daily.value + EXCLUDED.value,
		   receiver_diamonds = gifting.platform_daily.receiver_diamonds + EXCLUDED.receiver_diamonds,
		   platform_diamonds = gifting.platform_daily.platform_diamonds + EXCLUDED.platform_diamonds,
		   share_diamonds = gifting.platform_daily.share_diamonds + EXCLUDED.share_diamonds,
		   cashback_coins = gifting.platform_daily.cashback_coins + EXCLUDED.cashback_coins,
		   count = gifting.platform_daily.count + 1`,
		f.Day, int16(f.ID%32), f.TotalCoins, f.DistributableValue, f.ReceiverDiamonds, f.PlatformDiamonds, f.ShareDiamonds, f.CashbackCoins); err != nil {
		return SendResult{}, err
	}
	if rr := in.RandomRewardDay; rr != nil && (rr.Coins > 0 || rr.Track) {
		if _, err := tx.Exec(ctx,
			`INSERT INTO gifting.random_reward_day (user_id, day, coins, sent_coins, pool_coins, bank_coins, bank_gifts)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (user_id, day) DO UPDATE SET
			   coins      = gifting.random_reward_day.coins      + EXCLUDED.coins,
			   sent_coins = gifting.random_reward_day.sent_coins + EXCLUDED.sent_coins,
			   pool_coins = gifting.random_reward_day.pool_coins + EXCLUDED.pool_coins,
			   bank_coins = EXCLUDED.bank_coins,
			   bank_gifts = EXCLUDED.bank_gifts`,
			rr.UserID, rr.Day, rr.Coins, rr.SentCoins, rr.PoolCoins, rr.Bank, rr.Gifts); err != nil {
			return SendResult{}, err
		}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO gifting.progress_events (id, created_at, gift_id, kind, sender_id, receiver_id, coins, value, category_ids, live_role, live_mode, pk_match_id, pk_side, room_id, day)
		 VALUES ($1, $2, $1, 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		f.ID, f.CreatedAt, f.SenderID, f.ReceiverID, f.TotalCoins, f.DistributableValue, nonNil(in.CategoryIDs), f.LiveRole, f.LiveMode, f.PkMatchID, f.PkSide, f.RoomID, f.Day); err != nil {
		return SendResult{}, err
	}
	for _, o := range in.Outbox {
		raw, err := json.Marshal(o.Payload)
		if err != nil {
			return SendResult{}, err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO gifting.outbox (id, gift_id, user_id, channel, payload) VALUES ($1, $2, $3, $4, $5)`,
			o.ID, f.ID, o.UserID, o.Channel, raw); err != nil {
			return SendResult{}, err
		}
	}

	// 6. Hooks.
	for _, h := range in.Hooks {
		if err := h(ctx, tx, f); err != nil {
			return SendResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return SendResult{}, err
	}
	return res, nil
}

func (s *Store) replay(ctx context.Context, idem string, sender int64) (SendResult, error) {
	f, err := s.FactByIdem(ctx, idem)
	if err != nil {
		return SendResult{}, err
	}
	bal, err := balanceTx(ctx, s.pool, sender)
	if err != nil {
		return SendResult{}, err
	}
	var today int64
	var cnt int64
	_ = s.pool.QueryRow(ctx,
		`SELECT diamonds, count FROM gifting.user_daily WHERE user_id = $1 AND day = $2 AND direction = 1`,
		f.ReceiverID, f.Day).Scan(&today, &cnt)
	return SendResult{Fact: f, Applied: false, Sender: bal, ReceiverTodayDiamonds: today, ReceiverTodayCount: cnt}, nil
}

// FactByIdem reads a gift by its idempotency key (idem table → fact by id;
// the idem row carries no partition hint so the fact probe uses the id
// index on the recent partitions first, falling back to the key).
func (s *Store) FactByIdem(ctx context.Context, idem string) (Fact, error) {
	var id int64
	var at time.Time
	err := s.pool.QueryRow(ctx, `SELECT gift_id, created_at FROM gifting.gift_idem WHERE idem_key = $1`, idem).Scan(&id, &at)
	if noRows(err) {
		// Retention pruned the idem row: the fact still has the key.
		return scanFact(s.pool.QueryRow(ctx,
			`SELECT `+factCols+` FROM gifting.gifts WHERE idem_key = $1 ORDER BY created_at DESC LIMIT 1`, idem))
	}
	if err != nil {
		return Fact{}, err
	}
	return s.FactByID(ctx, id, at)
}

// FactByID reads one gift. hint narrows to the day's partition (±1 day for
// clock skew); zero hint scans the id index across partitions.
func (s *Store) FactByID(ctx context.Context, id int64, hint time.Time) (Fact, error) {
	if hint.IsZero() {
		return scanFact(s.pool.QueryRow(ctx, `SELECT `+factCols+` FROM gifting.gifts WHERE id = $1 LIMIT 1`, id))
	}
	return scanFact(s.pool.QueryRow(ctx,
		`SELECT `+factCols+` FROM gifting.gifts WHERE id = $1 AND created_at >= $2 AND created_at < $3 LIMIT 1`,
		id, hint.Add(-24*time.Hour), hint.Add(24*time.Hour)))
}

func balanceTx(ctx context.Context, db DB, userID int64) (idstore.Balance, error) {
	var b idstore.Balance
	err := db.QueryRow(ctx,
		`SELECT coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0), coalesce(w.rev,0)
		 FROM users u LEFT JOIN wallets w ON w.user_id = u.id WHERE u.id = $1`, userID,
	).Scan(&b.Coins, &b.Diamonds, &b.Beans, &b.Rev)
	if noRows(err) {
		return idstore.Balance{}, ErrNotFound
	}
	return b, err
}

// allocCurrency names the one asset an allocation pays (post-gift receiver
// rows may pay coins or beans instead of diamonds).
func allocCurrency(a Allocation) string {
	switch {
	case a.Coins > 0:
		return "coins"
	case a.Beans > 0:
		return "beans"
	default:
		return "diamonds"
	}
}

func giftNote(title string, count int) string {
	if count <= 1 {
		return title
	}
	return title + " ×" + itoa(int64(count))
}

func nonNil(v []int64) []int64 {
	if v == nil {
		return []int64{}
	}
	return v
}

func calcOrNil(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}
