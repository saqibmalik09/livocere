package paidcontact

import (
	"context"
	"errors"

	"xani.dev/identity/internal/store"
)

// ErrNothingToClaim: no open claimable earnings.
var ErrNothingToClaim = errors.New("nothing to claim")

// ErrBadRequest wraps a client mistake (missing idempotency key).
var ErrBadRequest = errors.New("bad request")

// ClaimResult is what one claim produced.
type ClaimResult struct {
	Amount        int64         `json:"amount"`
	Currency      string        `json:"currency"`
	Count         int           `json:"count"`
	More          bool          `json:"more"` // further claimables remain: claim again
	BalanceBefore int64         `json:"balance_before"`
	BalanceAfter  int64         `json:"balance_after"`
	Balance       store.Balance `json:"balance"`
	Duplicate     bool          `json:"duplicate"`
}

// claimBatch bounds one claim so a popular receiver with thousands of
// per-message earnings claims in a few quick rounds, never one huge lock.
const claimBatch = 2000

// Claim credits the user's open claimable earnings atomically: rows lock
// FOR UPDATE, one wallet entry is written, rows flip to claimed. idem is
// the client's key; the wallet ref derives from it, so a retry credits
// nothing twice and answers duplicate=true.
func (s *Service) Claim(ctx context.Context, userID int64, idem string) (ClaimResult, error) {
	if idem == "" || len(idem) > 64 {
		return ClaimResult{}, ErrBadRequest
	}
	cfg := s.Config()
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	rows, err := s.st.ClaimablePaidCharges(ctx, tx, userID, now, cfg.PendingClaimDeadline, claimBatch)
	if err != nil {
		return ClaimResult{}, err
	}
	ref := "pcclaim:" + fmtID(userID) + ":" + idem
	if len(rows) == 0 {
		if exists, err := s.st.WalletRefExists(ctx, ref); err != nil {
			return ClaimResult{}, err
		} else if exists {
			b, _ := s.st.GetBalance(ctx, userID)
			return ClaimResult{Balance: b, Duplicate: true}, nil
		}
		return ClaimResult{}, ErrNothingToClaim
	}
	// One currency per claim: rows priced in another currency (after a
	// console change) wait for the next round.
	currency := rows[0].CreditCurrency
	var total int64
	ids := make([]int64, 0, len(rows))
	more := len(rows) == claimBatch
	for _, r := range rows {
		if r.CreditCurrency != currency {
			more = true
			continue
		}
		total += r.Net
		ids = append(ids, r.ID)
	}
	cc, cd := delta(currency, total)
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
		ID: s.ids(), UserID: userID, Kind: store.WalletPaidContactEarn,
		Coins: cc, Diamonds: cd, Ref: ref, Note: "Paid chat & calls claim",
	})
	if err != nil {
		return ClaimResult{}, err
	}
	if !applied {
		return ClaimResult{Balance: bal, Duplicate: true}, nil
	}
	after := pick(currency, bal)
	before := after - total
	if _, err := s.st.SetPaidChargesClaimed(ctx, tx, ids, ref, now, before, after); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, bal)
	}
	return ClaimResult{
		Amount: total, Currency: currency, Count: len(ids), More: more,
		BalanceBefore: before, BalanceAfter: after, Balance: bal,
	}, nil
}

// expireTick sweeps lapsed claimables in bounded batches.
func (s *Service) expireTick(ctx context.Context) {
	cfg := s.Config()
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	for {
		n, err := s.st.ExpirePaidCharges(ctx, now, cfg.PendingClaimDeadline, 1000)
		if err != nil {
			logErr("expire", err)
			return
		}
		if n < 1000 || ctx.Err() != nil {
			return
		}
	}
}
