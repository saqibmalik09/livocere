package rewards

import (
	"context"
	"errors"
	"strings"

	"xani.dev/identity/internal/store"
)

// ManualInput is an operator-issued reward. It is paid through the same
// ledger + wallet path, is never counted as a consumed threshold, and
// ignores policy limits by design (the audit row carries the actor).
type ManualInput struct {
	UserID     int64  `json:"user_id,string"`
	CampaignID int64  `json:"campaign_id,string"`
	Asset      string `json:"asset"`
	Amount     int64  `json:"amount"`
	Note       string `json:"note"`
	IdemKey    string `json:"idem_key"`
}

var ErrOverdraft = errors.New("reversal exceeds balance")

// IssueManual pays a manual reward in one transaction.
func (s *Service) IssueManual(ctx context.Context, actor int64, in ManualInput) (LedgerView, error) {
	if !validAsset(in.Asset) {
		return LedgerView{}, verr("asset", "unknown asset %q", in.Asset)
	}
	if in.Amount <= 0 || in.Amount > 10_000_000 {
		return LedgerView{}, verr("amount", "1..10,000,000")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) < 3 || len(in.Note) > 500 {
		return LedgerView{}, verr("note", "a reason of 3..500 characters is required")
	}
	if in.IdemKey == "" || len(in.IdemKey) > 64 {
		return LedgerView{}, verr("idem_key", "required")
	}
	if _, err := s.st.GetRewardCampaign(ctx, in.CampaignID); err != nil {
		return LedgerView{}, verr("campaign_id", "unknown campaign")
	}
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return LedgerView{}, err
	}
	cal := s.Calendar()
	day := cal.DayOf(at)
	id := s.ids()
	ref := "reward:" + fmtID(id)
	row := store.RewardLedgerRow{
		ID: id, EntryKind: EntryManual, CampaignID: in.CampaignID, UserID: in.UserID, PeriodKind: PeriodDay, PeriodKey: dayPeriod(cal, day).Key,
		RewardDay: day.Date(), Role: RoleHost, Mode: ModeRuleCombined, Asset: in.Asset, Amount: in.Amount, Delivery: DeliveryDirect, Status: LedEarned,
		IdemKey: "manual:" + fmtID(actor) + ":" + in.IdemKey, Evidence: jsonb(map[string]any{"actor": actor, "note": in.Note}),
		Source: SrcManual, EvaluatedAt: at, ThresholdReachedAt: at, EarnedAt: at, ActorID: &actor, Note: in.Note,
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return LedgerView{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	inserted, existing, err := s.st.InsertRewardLedger(ctx, tx, row)
	if err != nil {
		return LedgerView{}, err
	}
	if !inserted {
		return s.view(existing), nil
	}
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), row, ref, store.WalletReward, in.Amount))
	if err != nil {
		return LedgerView{}, err
	}
	after := assetBalance(bal, in.Asset)
	before := after - in.Amount
	if !applied {
		before = after
	}
	if _, err := s.st.MarkRewardIssued(ctx, tx, id, ref, before, after, at); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.BumpRewardDaily(ctx, tx, in.UserID, row.RewardDay, in.Asset, store.RewardDailyDelta{Earned: in.Amount, Issued: in.Amount, Count: 1}); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.BumpRewardPlatformDaily(ctx, tx, row.RewardDay, in.CampaignID, in.Asset, store.RewardDailyDelta{Earned: in.Amount, Issued: in.Amount, Count: 1}, 0, 0); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), id, ChanNotic); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), id, ChanPush); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, in.CampaignID, 0, "reward.manual", nil, in); err != nil {
		return LedgerView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return LedgerView{}, err
	}
	row.Status, row.IssuedAt, row.BalanceBefore, row.BalanceAfter, row.WalletEntryRef = LedIssued, &at, &before, &after, &ref
	if s.wallets != nil {
		s.wallets.BalanceMoved(in.UserID, bal)
	}
	s.metrics.issued.WithLabelValues(SrcManual, in.Asset).Inc()
	return s.view(row), nil
}

// Reverse takes an issued/claimed reward back: a negative ledger row
// linked by reversal_of, a negative wallet entry, the threshold row moved
// to reversed. The original row keeps its status (history is immutable);
// the reversal is its own line. Fails closed if the balance cannot cover it.
func (s *Service) Reverse(ctx context.Context, actor, ledgerID int64, note string) (LedgerView, error) {
	note = strings.TrimSpace(note)
	if len(note) < 3 || len(note) > 500 {
		return LedgerView{}, verr("note", "a reason of 3..500 characters is required")
	}
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return LedgerView{}, err
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return LedgerView{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	orig, err := s.st.RewardLedgerByIDTx(ctx, tx, ledgerID)
	if err != nil {
		return LedgerView{}, err
	}
	if orig.EntryKind == EntryReversal {
		return LedgerView{}, verr("ledger_id", "cannot reverse a reversal")
	}
	if orig.Status != LedIssued && orig.Status != LedClaimed {
		return LedgerView{}, verr("ledger_id", "only added or claimed rewards can be reversed")
	}
	if n, err := s.st.ReversalCount(ctx, tx, ledgerID); err != nil {
		return LedgerView{}, err
	} else if n > 0 {
		return LedgerView{}, verr("ledger_id", "already reversed")
	}
	id := s.ids()
	ref := "reward:" + fmtID(id)
	rev := orig
	rev.ID, rev.EntryKind, rev.Amount, rev.Status, rev.Source = id, EntryReversal, -orig.Amount, LedEarned, SrcManual
	rev.IdemKey = "rev:" + fmtID(ledgerID)
	rev.ReversalOf, rev.ActorID, rev.Note = &ledgerID, &actor, note
	rev.EvaluatedAt, rev.EarnedAt = at, at
	rev.IssuedAt, rev.WalletEntryRef, rev.BalanceBefore, rev.BalanceAfter = nil, nil, nil, nil
	rev.ClaimableFrom, rev.ClaimableUntil, rev.ClaimedAt, rev.ClaimID = nil, nil, nil, nil
	rev.Evidence = jsonb(map[string]any{"reversal_of": ledgerID, "actor": actor, "note": note})
	inserted, existing, err := s.st.InsertRewardLedger(ctx, tx, rev)
	if err != nil {
		return LedgerView{}, err
	}
	if !inserted {
		return s.view(existing), nil
	}
	bal, _, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), rev, ref, store.WalletRewardReversal, -orig.Amount))
	if err != nil {
		if store.CheckViolation(err) {
			return LedgerView{}, ErrOverdraft
		}
		return LedgerView{}, err
	}
	after := assetBalance(bal, orig.Asset)
	before := after + orig.Amount
	// The reversal line is itself "issued" (money moved); entry_kind tells
	// the reader it is a reversal of reversal_of.
	if _, err := s.st.MarkRewardIssued(ctx, tx, id, ref, before, after, at); err != nil {
		return LedgerView{}, err
	}
	if orig.ThresholdID != nil {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, *orig.ThresholdID, []string{StIssued, StClaimed}, StReversed, "", nil, nil, &id, at); err != nil {
			return LedgerView{}, err
		}
	}
	if err := s.st.BumpRewardDaily(ctx, tx, orig.UserID, orig.RewardDay, orig.Asset, store.RewardDailyDelta{Reversed: orig.Amount}); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.BumpRewardPlatformDaily(ctx, tx, orig.RewardDay, orig.CampaignID, orig.Asset, store.RewardDailyDelta{Reversed: orig.Amount}, 0, 0); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), id, ChanNotic); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, orig.CampaignID, orig.VersionID, "reward.reverse", orig.ID, map[string]any{"reversal": id, "note": note}); err != nil {
		return LedgerView{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return LedgerView{}, err
	}
	rev.Status, rev.IssuedAt, rev.BalanceBefore, rev.BalanceAfter, rev.WalletEntryRef = LedIssued, &at, &before, &after, &ref
	if s.wallets != nil {
		s.wallets.BalanceMoved(orig.UserID, bal)
	}
	return s.view(rev), nil
}

// ResolveFinding closes a finding by hand (with the actor recorded).
func (s *Service) ResolveFinding(ctx context.Context, actor, id int64) error {
	return s.st.ResolveRewardFinding(ctx, id, actor)
}

// Reevaluate forces a full evaluation of a user (debugger "Re-run").
func (s *Service) Reevaluate(ctx context.Context, userID int64) (*EvalResult, error) {
	res, err := s.EvaluateUser(ctx, userID, SrcAPI, false)
	if err != nil {
		return nil, err
	}
	for _, l := range res.Issued {
		s.afterIssue(l)
	}
	if !res.NextDue.IsZero() && res.Live {
		s.sched.schedule(userID, res.NextDue)
	}
	return res, nil
}

// RebuildProjections recomputes reward_daily / reward_platform_daily from
// the ledger for a day range (admin repair button).
func (s *Service) RebuildProjections(ctx context.Context) error {
	return s.st.RebuildRewardProjections(ctx)
}
