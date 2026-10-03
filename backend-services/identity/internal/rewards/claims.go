package rewards

import (
	"context"
	"errors"
	"time"

	"xani.dev/identity/internal/store"
)

// ClaimResult is the outcome of one claim request.
type ClaimResult struct {
	ClaimID   int64                  `json:"claim_id,string"`
	Asset     string                 `json:"asset"`
	Amount    int64                  `json:"amount"`
	Count     int                    `json:"count"`
	Balance   store.Balance          `json:"balance"`
	Claimed   []store.RewardLedgerRow `json:"-"`
	Duplicate bool                   `json:"duplicate"`
}

var (
	ErrNothingToClaim = errors.New("nothing to claim")
	ErrClaimLimit     = errors.New("claim limit reached")
)

// Claim pays every claimable reward of one asset whose window is open,
// atomically: rows are locked FOR UPDATE, flipped to claimed, one wallet
// entry is written with ref claim:{id}, and the claim row is inserted —
// all in one transaction. idem is the client's idempotency key: a retry
// with the same key returns the first result.
func (s *Service) Claim(ctx context.Context, userID int64, asset, idem string) (ClaimResult, error) {
	if !validAsset(asset) {
		return ClaimResult{}, verr("asset", "unknown asset %q", asset)
	}
	if idem == "" || len(idem) > 64 {
		return ClaimResult{}, verr("idem", "idempotency key required")
	}
	idem = fmtID(userID) + ":" + idem // table-wide unique, scoped per user
	if prev, ok, err := s.st.RewardClaimByIdem(ctx, userID, idem); err != nil {
		return ClaimResult{}, err
	} else if ok {
		bal, _ := s.st.GetBalance(ctx, userID)
		return ClaimResult{ClaimID: prev.ID, Asset: prev.Asset, Amount: prev.Amount, Count: len(prev.LedgerIDs), Balance: bal, Duplicate: true}, nil
	}
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	cal := s.Calendar()
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return ClaimResult{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	rows, err := s.st.ClaimableRewards(ctx, tx, userID, asset, at)
	if err != nil {
		return ClaimResult{}, err
	}
	if len(rows) == 0 {
		return ClaimResult{}, ErrNothingToClaim
	}
	// Per-version claim caps: the strictest claim_max_per_day across the
	// rows being claimed applies to today's count.
	maxPerDay := 0
	for _, r := range rows {
		if v := s.set.Version(r.VersionID); v != nil && v.ClaimMaxPerDay > 0 && (maxPerDay == 0 || v.ClaimMaxPerDay < maxPerDay) {
			maxPerDay = v.ClaimMaxPerDay
		}
	}
	if maxPerDay > 0 {
		today := cal.DayOf(at)
		n, err := s.st.RewardClaimsToday(ctx, tx, userID, cal.Start(today), cal.End(today))
		if err != nil {
			return ClaimResult{}, err
		}
		if n >= maxPerDay {
			return ClaimResult{}, ErrClaimLimit
		}
	}
	var total int64
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		total += r.Amount
		ids = append(ids, r.ID)
	}
	claimID := s.ids()
	n, err := s.st.ClaimRewards(ctx, tx, ids, claimID, at)
	if err != nil {
		return ClaimResult{}, err
	}
	if n != int64(len(ids)) {
		return ClaimResult{}, store.ErrRewardConflict
	}
	ref := "claim:" + fmtID(claimID)
	entry := store.WalletEntry{ID: s.ids(), UserID: userID, Kind: store.WalletReward, Ref: ref, Note: "Live reward claim"}
	switch asset {
	case AssetCoins:
		entry.Coins = total
	case AssetDiamonds:
		entry.Diamonds = total
	case AssetBeans:
		entry.Beans = total
	}
	bal, _, err := s.st.ApplyEntryTx(ctx, tx, entry)
	if err != nil {
		return ClaimResult{}, err
	}
	after := assetBalance(bal, asset)
	before := after - total
	if err := s.st.InsertRewardClaim(ctx, tx, claimID, userID, idem, asset, total, ids, ref); err != nil {
		if _, dup := store.UniqueViolation(err); dup {
			return ClaimResult{}, store.ErrRewardConflict
		}
		return ClaimResult{}, err
	}
	// Each row records its own share of the balance movement so the
	// detail page shows before → after per reward.
	running := before
	for _, r := range rows {
		if _, err := s.st.MarkRewardIssued(ctx, tx, r.ID, ref, running, running+r.Amount, at); err != nil {
			return ClaimResult{}, err
		}
		running += r.Amount
		if r.ThresholdID != nil {
			if _, err := s.st.TransitionRewardThreshold(ctx, tx, *r.ThresholdID, []string{StClaimable}, StClaimed, "", nil, nil, &r.ID, at); err != nil {
				return ClaimResult{}, err
			}
		}
		if err := s.st.BumpRewardDaily(ctx, tx, userID, r.RewardDay, asset, store.RewardDailyDelta{Claimable: -r.Amount, Claimed: r.Amount}); err != nil {
			return ClaimResult{}, err
		}
		if err := s.st.BumpRewardPlatformDaily(ctx, tx, r.RewardDay, r.CampaignID, asset, store.RewardDailyDelta{Claimable: -r.Amount, Claimed: r.Amount}, 0, 0); err != nil {
			return ClaimResult{}, err
		}
	}
	// MarkRewardIssued sets status=issued; claims are 'claimed'. Restore.
	if _, err := tx.Exec(ctx, `UPDATE reward_ledger SET status = 'claimed' WHERE id = ANY($1)`, ids); err != nil {
		return ClaimResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ClaimResult{}, err
	}
	if s.wallets != nil {
		s.wallets.BalanceMoved(userID, bal)
	}
	s.metrics.issued.WithLabelValues(SrcClaim, asset).Inc()
	return ClaimResult{ClaimID: claimID, Asset: asset, Amount: total, Count: len(rows), Balance: bal, Claimed: rows}, nil
}

// ClaimableNow summarises what a user can claim per asset right now and
// what is waiting for its window.
type ClaimableSummary struct {
	Asset     string     `json:"asset"`
	Amount    int64      `json:"amount"`
	Count     int        `json:"count"`
	Waiting   int64      `json:"waiting_amount"`
	NextOpens *time.Time `json:"next_opens_at,omitempty"`
}

func (s *Service) ClaimableNow(ctx context.Context, userID int64, at time.Time) ([]ClaimableSummary, error) {
	rows, err := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{UserID: userID, Status: LedClaimable, Limit: 500})
	if err != nil {
		return nil, err
	}
	by := map[string]*ClaimableSummary{}
	for _, r := range rows {
		c := by[r.Asset]
		if c == nil {
			c = &ClaimableSummary{Asset: r.Asset}
			by[r.Asset] = c
		}
		open := (r.ClaimableFrom == nil || !r.ClaimableFrom.After(at)) && (r.ClaimableUntil == nil || r.ClaimableUntil.After(at))
		if open {
			c.Amount += r.Amount
			c.Count++
			continue
		}
		c.Waiting += r.Amount
		if r.ClaimableFrom != nil && r.ClaimableFrom.After(at) && (c.NextOpens == nil || r.ClaimableFrom.Before(*c.NextOpens)) {
			t := *r.ClaimableFrom
			c.NextOpens = &t
		}
	}
	out := make([]ClaimableSummary, 0, len(by))
	for _, a := range []string{AssetCoins, AssetDiamonds, AssetBeans} {
		if c, ok := by[a]; ok {
			out = append(out, *c)
		}
	}
	return out, nil
}
