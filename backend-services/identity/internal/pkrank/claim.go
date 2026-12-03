package pkrank

import (
	"context"
	"errors"

	"xani.dev/identity/internal/store"
)

// ErrNothingToClaim: no open rewards matched the request.
var ErrNothingToClaim = errors.New("pkrank: nothing to claim")

// ErrBadRequest wraps a client mistake (missing idempotency key).
var ErrBadRequest = errors.New("pkrank: bad request")

// ClaimResult is what one claim produced; shape identical to gamerank.
type ClaimResult struct {
	Amount    int64                  `json:"amount"`
	Currency  string                 `json:"currency"`
	Rewards   []store.PkRankReward   `json:"rewards"`
	Balance   store.Balance          `json:"-"`
	Duplicate bool                   `json:"duplicate"`
}

// Claim pays the host's open PK rewards (all of one currency, or just the
// ids given), atomically. `idem` is the client's idempotency key; the wallet
// ref derives from it so a retry credits nothing twice.
func (s *Service) Claim(ctx context.Context, userID int64, rewardIDs []int64, idem string) (ClaimResult, error) {
	if idem == "" || len(idem) > 64 {
		return ClaimResult{}, ErrBadRequest
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	open, err := s.st.ClaimablePkRankRewards(ctx, tx, userID, rewardIDs, now)
	if err != nil {
		return ClaimResult{}, err
	}
	ref := "pkrclaim:" + fmtID(userID) + ":" + idem
	if len(open) == 0 {
		if exists, err := s.st.WalletRefExists(ctx, ref); err != nil {
			return ClaimResult{}, err
		} else if exists {
			b, _ := s.st.GetBalance(ctx, userID)
			return ClaimResult{Balance: b, Duplicate: true}, nil
		}
		return ClaimResult{}, ErrNothingToClaim
	}
	currency := open[0].Currency
	rows := make([]store.PkRankReward, 0, len(open))
	ids := make([]int64, 0, len(open))
	var total int64
	for _, r := range open {
		if r.Currency != currency {
			continue
		}
		total += r.Amount
		ids = append(ids, r.ID)
		rows = append(rows, r)
	}
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), store.PkRankReward{
		UserID: userID, Amount: total, Currency: currency, Title: rows[0].Title,
	}, ref))
	if err != nil {
		return ClaimResult{}, err
	}
	if !applied {
		return ClaimResult{Balance: bal, Duplicate: true}, nil
	}
	if _, err := s.st.SetPkRankRewardsClaimed(ctx, tx, ids, store.PkRankClaimed, ref, now); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	s.balanceMoved(userID, bal)
	for i := range rows {
		rows[i].Status = store.PkRankClaimed
		rows[i].ClaimRef = ref
	}
	return ClaimResult{Amount: total, Currency: currency, Rewards: rows, Balance: bal}, nil
}
