package pkrank

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// maxGrantAmount bounds a single console grant so a typo cannot move a
// fortune. Level rewards price themselves from their row and skip this.
const maxGrantAmount int64 = 1_000_000_000_000

// grantLevel writes one level's grant + wallet credit in the same
// transaction. The direct-credit path is always paid immediately (rewards
// default to direct for PK rank â€” the product spec says "auto-credit"); a
// claim-required rung lands as claimable and the normal claim path moves
// the money later.
// Called once per host per cycle, at settlement, for the single stage they
// reached. cycleNo scopes the idempotency key so the same stage can pay again
// in the next cycle instead of colliding with the last one.
func (s *Service) grantLevel(ctx context.Context, level store.PkRankLevel, levelNo int, userID int64, winsAtGrant, cycleNo int, now time.Time) error {
	amount := level.RewardCoins
	if amount <= 0 {
		return nil
	}
	currency := level.RewardCurrency
	if !validCurrency(currency) {
		// Row written before per-stage currency existed, or edited out of
		// band. Coins is what every stage paid before, so it is the safe read.
		currency = "coins"
	}
	row := store.PkRankReward{
		ID: s.ids(), UserID: userID, LevelID: level.ID, LevelNo: levelNo,
		Title: level.Title, Source: store.PkRankSourceLevel,
		WinsAtGrant: winsAtGrant, CycleNo: cycleNo,
		Amount: amount, Currency: currency,
		IdemKey: store.PkRankLevelIdem(userID, cycleNo, level.ID),
	}
	if level.ClaimRequired {
		row.Status = store.PkRankClaimable
		if level.ClaimExpiryDays > 0 {
			exp := now.Add(time.Duration(level.ClaimExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	} else {
		row.Status = store.PkRankPaid
	}
	bal, inserted, err := s.insertAndMaybePay(ctx, row)
	if err != nil || !inserted {
		return err
	}
	if !level.ClaimRequired {
		s.balanceMoved(userID, bal)
	}
	s.notifyGranted(ctx, row, level.ClaimRequired)
	return nil
}

// insertAndMaybePay is the one write path every grant takes. The reward row
// and (for a direct credit) the ledger entry land in a single transaction.
func (s *Service) insertAndMaybePay(ctx context.Context, row store.PkRankReward) (store.Balance, bool, error) {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.Balance{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	inserted, err := s.st.InsertPkRankReward(ctx, tx, row)
	if err != nil || !inserted {
		return store.Balance{}, false, err
	}
	var bal store.Balance
	if row.Status == store.PkRankPaid {
		bal, _, err = s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), row, row.IdemKey))
		if err != nil {
			return store.Balance{}, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return store.Balance{}, false, err
	}
	return bal, true, nil
}

// walletEntry turns one reward into its ledger row. Reused across the
// level, admin, and claim paths so one WalletReward kind backs everything.
func walletEntry(id int64, row store.PkRankReward, ref string) store.WalletEntry {
	e := store.WalletEntry{
		ID: id, UserID: row.UserID, Kind: store.WalletReward,
		Ref: ref, Note: row.Title, ActorID: row.GrantedBy,
	}
	switch row.Currency {
	case "diamonds":
		e.Diamonds = row.Amount
	case "beans":
		e.Beans = row.Amount
	default:
		e.Coins = row.Amount
	}
	return e
}

func (s *Service) balanceMoved(userID int64, b store.Balance) {
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, b)
	}
}

func (s *Service) notifyGranted(ctx context.Context, row store.PkRankReward, claimRequired bool) {
	if s.notifier == nil {
		return
	}
	amount := fmtID(row.Amount) + " " + row.Currency
	body := "PK " + row.Title + ": " + amount + " credited to your wallet"
	if claimRequired {
		body = "PK " + row.Title + ": " + amount + " is ready to claim"
	}
	logErr("notify push", s.notifier.Push(ctx, row.UserID, row.Title, body,
		map[string]string{"type": "pk_rank", "reward_id": fmtID(row.ID)}, "pk_rank"))
	logErr("notify notice", s.notifier.Notice(ctx, row.UserID, s.ids(), row.Title, body, row.ID))
}

// â”€â”€â”€ console grant â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// AdminGrantInput is an operator-issued reward. Paid through the same reward
// row, ledger kind and idempotency rules a level grant uses.
type AdminGrantInput struct {
	UserID     int64
	Amount     int64
	Currency   string
	Delivery   string // claim | direct (default direct â€” matches the PK auto-credit shape)
	ExpiryDays int
	Title      string
	Note       string
	ClientID   string
}

// AdminGrant records (and, for direct delivery, pays) one manual reward.
func (s *Service) AdminGrant(ctx context.Context, adminID int64, in AdminGrantInput) (store.PkRankReward, error) {
	in.Currency = strings.TrimSpace(in.Currency)
	in.Delivery = strings.TrimSpace(in.Delivery)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case in.UserID < 1:
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_user", "Pick the account to reward.")
	case in.ClientID == "" || len(in.ClientID) > 64:
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required.")
	case in.Amount <= 0 || in.Amount > maxGrantAmount:
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_amount", "Enter a reward amount above zero.")
	case in.ExpiryDays < 0 || in.ExpiryDays > LevelsMaxExpiryDays:
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_expiry", "Expiry must be 0 (never) to 3650 days.")
	case len(in.Title) > 80 || len(in.Note) > 160:
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_note", "Keep the title under 80 and the note under 160 characters.")
	}
	if !validCurrency(in.Currency) {
		return store.PkRankReward{}, httpx.E(http.StatusBadRequest, "invalid_currency", "Currency must be coins, diamonds or beans.")
	}
	if in.Title == "" {
		in.Title = "PK ranking reward"
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return store.PkRankReward{}, err
	}
	row := store.PkRankReward{
		ID: s.ids(), UserID: in.UserID, Source: store.PkRankSourceAdmin,
		Title: in.Title, Amount: in.Amount, Currency: in.Currency,
		IdemKey:   store.PkRankAdminIdem(adminID, in.ClientID),
		GrantedBy: adminID, Note: in.Note,
	}
	if in.Delivery == "claim" {
		row.Status = store.PkRankClaimable
		if in.ExpiryDays > 0 {
			exp := now.Add(time.Duration(in.ExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	} else {
		row.Status = store.PkRankPaid
	}
	bal, inserted, err := s.insertAndMaybePay(ctx, row)
	if err != nil {
		return store.PkRankReward{}, err
	}
	if !inserted {
		return store.PkRankReward{}, ErrDuplicateGrant
	}
	if row.Status == store.PkRankPaid {
		s.balanceMoved(row.UserID, bal)
	}
	s.notifyGranted(ctx, row, row.Status == store.PkRankClaimable)
	return row, nil
}
// ErrDuplicateGrant: this admin already used that client_id.
var ErrDuplicateGrant = errors.New("pkrank: duplicate grant")

func validCurrency(c string) bool {
	return c == "coins" || c == "diamonds" || c == "beans"
}
