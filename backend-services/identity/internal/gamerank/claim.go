package gamerank

import (
	"context"
	"errors"

	"xani.dev/identity/internal/store"
)

// ErrNothingToClaim: no open rewards matched the request.
var ErrNothingToClaim = errors.New("gamerank: nothing to claim")

// ErrBadRequest wraps a client mistake (missing idempotency key).
var ErrBadRequest = errors.New("gamerank: bad request")

// ClaimResult is what one claim request produced.
type ClaimResult struct {
	// Amount is the total moved in this claim; Currency the asset it moved
	// in. A claim only ever settles rewards of one currency at a time (the
	// first open reward's), so the number and the unit always agree.
	Amount    int64                  `json:"amount"`
	Currency  string                 `json:"currency"`
	Rewards   []store.GameRankReward `json:"rewards"`
	Balance   store.Balance          `json:"-"`
	Duplicate bool                   `json:"duplicate"`
}

// Claim pays the player's open rewards (all of one currency, or just the ids
// given), atomically: rows are locked FOR UPDATE, one wallet entry is
// written, the rows flip to claimed. idem is the client's idempotency key;
// the wallet ref derives from it, so a retry credits nothing twice — the
// retry sees applied=false and reports the claim as a duplicate.
//
// This is commission.Claim with a different row type; the shape is
// deliberately identical so one client-side claim button serves both.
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
	open, err := s.st.ClaimableGameRankRewards(ctx, tx, userID, rewardIDs, now)
	if err != nil {
		return ClaimResult{}, err
	}
	ref := "grclaim:" + fmtID(userID) + ":" + idem
	if len(open) == 0 {
		// Nothing open — but a retry of an already-paid claim must still
		// answer success, so look for the ref before refusing.
		if exists, err := s.st.WalletRefExists(ctx, ref); err != nil {
			return ClaimResult{}, err
		} else if exists {
			b, _ := s.st.GetBalance(ctx, userID)
			return ClaimResult{Balance: b, Duplicate: true}, nil
		}
		return ClaimResult{}, ErrNothingToClaim
	}
	// One ledger entry moves one asset. Settle the first open reward's
	// currency in this claim and leave the rest open for the next tap.
	currency := open[0].Currency
	rows := make([]store.GameRankReward, 0, len(open))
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
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), store.GameRankReward{
		UserID: userID, Amount: total, Currency: currency, Title: rows[0].Title,
	}, ref))
	if err != nil {
		return ClaimResult{}, err
	}
	if !applied {
		// Same idempotency key as an earlier committed claim: return that
		// outcome, leave today's still-open rows untouched.
		return ClaimResult{Balance: bal, Duplicate: true}, nil
	}
	if _, err := s.st.SetGameRankRewardsClaimed(ctx, tx, ids, store.GameRankClaimed, ref, now); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	s.balanceMoved(userID, bal)
	for i := range rows {
		rows[i].Status = store.GameRankClaimed
		rows[i].ClaimRef = ref
	}
	return ClaimResult{Amount: total, Currency: currency, Rewards: rows, Balance: bal}, nil
}
