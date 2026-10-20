package commission

import (
	"context"
	"errors"

	"xani.dev/identity/internal/store"
)

// ErrNothingToClaim: no open claimable periods matched the request.
var ErrNothingToClaim = errors.New("nothing to claim")

// ErrBadRequest wraps a client mistake (missing idempotency key).
var ErrBadRequest = errors.New("bad request")

// ClaimResult is what one claim request produced.
type ClaimResult struct {
	Amount    int64                    `json:"amount"`
	Periods   []store.CommissionPeriod `json:"periods"`
	Balance   store.Balance            `json:"balance"`
	Duplicate bool                     `json:"duplicate"`
}

// Claim pays the user's open claimable periods (all of them, or just the
// ids given), atomically: rows are locked FOR UPDATE, one wallet entry is
// written, the rows flip to claimed. idem is the client's idempotency key;
// the wallet ref derives from it, so a retry credits nothing twice — the
// retry sees applied=false and reports the claim as a duplicate.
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
	rows, err := s.st.ClaimableCommissionPeriods(ctx, tx, userID, periodIDs, now)
	if err != nil {
		return ClaimResult{}, err
	}
	ref := "commclaim:" + fmtID(userID) + ":" + idem
	if len(rows) == 0 {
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
	var total int64
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		total += r.CommissionDiamonds
		ids = append(ids, r.ID)
	}
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
		ID: s.ids(), UserID: userID, Kind: store.WalletCommission,
		Diamonds: total, Ref: ref, Note: rows[0].Label,
	})
	if err != nil {
		return ClaimResult{}, err
	}
	if !applied {
		// Same idempotency key as an earlier committed claim: return that
		// outcome, leave today's still-open rows untouched.
		return ClaimResult{Balance: bal, Duplicate: true}, nil
	}
	if _, err := s.st.SetCommissionPeriodsClaimed(ctx, tx, ids, "claimed", ref, now); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, bal)
	}
	for i := range rows {
		rows[i].Status = "claimed"
		rows[i].ClaimRef = ref
	}
	return ClaimResult{Amount: total, Periods: rows, Balance: bal}, nil
}
