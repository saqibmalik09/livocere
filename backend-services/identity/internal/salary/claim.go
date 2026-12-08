package salary

import (
	"context"
	"errors"

	"xani.dev/identity/internal/store"
)

var ErrNothingToClaim = errors.New("nothing to claim")
var ErrBadRequest = errors.New("bad request")

type ClaimResult struct {
	Amount    int64                `json:"amount"`
	Periods   []store.SalaryPeriod `json:"periods"`
	Balance   store.Balance        `json:"balance"`
	Duplicate bool                 `json:"duplicate"`
}

func (s *Service) Claim(ctx context.Context, userID int64, periodIDs []int64, idem string) (ClaimResult, error) {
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
	rows, err := s.st.ClaimableSalaryPeriods(ctx, tx, userID, periodIDs, now)
	if err != nil {
		return ClaimResult{}, err
	}
	ref := "salclaim:" + fmtID(userID) + ":" + idem
	if len(rows) == 0 {
		if exists, err := s.st.WalletRefExists(ctx, ref); err != nil {
			return ClaimResult{}, err
		} else if exists {
			b, _ := s.st.GetBalance(ctx, userID)
			return ClaimResult{Balance: b, Duplicate: true}, nil
		}
		return ClaimResult{}, ErrNothingToClaim
	}
	var total int64
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		total += r.Amount
		ids = append(ids, r.ID)
	}
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
		ID: s.ids(), UserID: userID, Kind: store.WalletSalary,
		Diamonds: total, Ref: ref, Note: rows[0].Label,
	})
	if err != nil {
		return ClaimResult{}, err
	}
	if !applied {
		return ClaimResult{Balance: bal, Duplicate: true}, nil
	}
	if _, err := s.st.SetSalaryPeriodsClaimed(ctx, tx, ids, "claimed", ref, now); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, bal)
	}
	return ClaimResult{Amount: total, Periods: rows, Balance: bal}, nil
}
