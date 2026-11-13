package rewards

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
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
	// Notice + push so the host sees the reverse and the ops reason.
	if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), id, ChanNotic); err != nil {
		return LedgerView{}, err
	}
	if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), id, ChanPush); err != nil {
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

// ReverseFilter selects non-reversed earn/manual payouts for one campaign
// in an earned_at window (optional user ids).
type ReverseFilter struct {
	CampaignID int64
	From, To   time.Time
	UserIDs    []int64
	Limit      int
}

// ReversePreview lists matching payouts that can still be reversed (dry-run).
func (s *Service) ReversePreview(ctx context.Context, f ReverseFilter) ([]LedgerView, map[string]int64, error) {
	if f.CampaignID == 0 {
		return nil, nil, verr("campaign_id", "pick one campaign")
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	rows, err := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{
		CampaignID: f.CampaignID, EntryKind: EntryEarn, Status: LedIssued, From: f.From, To: f.To, Limit: f.Limit,
	})
	if err != nil {
		return nil, nil, err
	}
	// Also claimed (money already in wallet under claimed status).
	claimed, err := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{
		CampaignID: f.CampaignID, EntryKind: EntryEarn, Status: LedClaimed, From: f.From, To: f.To, Limit: f.Limit,
	})
	if err != nil {
		return nil, nil, err
	}
	rows = append(rows, claimed...)
	allow := map[int64]bool{}
	for _, id := range f.UserIDs {
		allow[id] = true
	}
	totals := map[string]int64{}
	out := make([]LedgerView, 0, len(rows))
	seen := map[int64]bool{}
	for _, row := range rows {
		if seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		if len(allow) > 0 && !allow[row.UserID] {
			continue
		}
		n, err := s.st.ReversalCount(ctx, s.st.Pool(), row.ID)
		if err != nil {
			return nil, nil, err
		}
		if n > 0 {
			continue
		}
		totals[row.Asset] += row.Amount
		out = append(out, s.view(row))
	}
	return out, totals, nil
}

// ReverseBulk reverses every matching payout; each host gets notice+push with note.
func (s *Service) ReverseBulk(ctx context.Context, actor int64, f ReverseFilter, note string) (reversed int, skipped int, errs []string, err error) {
	note = strings.TrimSpace(note)
	if len(note) < 3 {
		return 0, 0, nil, verr("note", "a reason of 3..500 characters is required")
	}
	items, _, err := s.ReversePreview(ctx, f)
	if err != nil {
		return 0, 0, nil, err
	}
	for _, v := range items {
		if v.ID == 0 {
			skipped++
			continue
		}
		if _, err := s.Reverse(ctx, actor, v.ID, note); err != nil {
			skipped++
			errs = append(errs, fmt.Sprintf("%d: %v", v.ID, err))
			continue
		}
		reversed++
	}
	return reversed, skipped, errs, nil
}

// ResolveFinding closes a finding by hand (with the actor recorded).
func (s *Service) ResolveFinding(ctx context.Context, actor, id int64) error {
	return s.st.ResolveRewardFinding(ctx, id, actor)
}

// ResetUserTime clears what a host's live time counts for rewards on one
// business day. The window is [day start, now) for today — the host keeps
// going and earns again from this instant — and the whole day for a past
// day. Unpaid threshold rows reached inside the window are removed so the
// ladder restarts; paid rewards are untouched (reverse them separately).
// The live-time ledger is never written.
func (s *Service) ResetUserTime(ctx context.Context, actor, userID int64, day string, reason string) (store.RewardTimeReset, error) {
	if userID == 0 {
		return store.RewardTimeReset{}, verr("user_id", "a user is required")
	}
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 {
		return store.RewardTimeReset{}, verr("reason", "say why (at least 3 characters); it is shown to support beside every reward")
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		return store.RewardTimeReset{}, err
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	d := today
	if strings.TrimSpace(day) != "" {
		if d, err = livetime.ParseDay(day); err != nil {
			return store.RewardTimeReset{}, verr("day", "use YYYY-MM-DD")
		}
	}
	if today.Before(d) {
		return store.RewardTimeReset{}, verr("day", "that day has not started yet")
	}
	from, to := cal.Start(d), cal.End(d)
	if d == today {
		to = now
	}
	if !to.After(from) {
		return store.RewardTimeReset{}, verr("day", "nothing to clear yet on this day")
	}
	r := store.RewardTimeReset{ID: s.ids(), UserID: userID, Day: d.Date(), FromAt: from, ToAt: to, Reason: reason, CreatedBy: actor}

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.RewardTimeReset{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	removed, err := s.st.DeleteUnpaidRewardThresholdsReachedBetween(ctx, tx, userID, from, to)
	if err != nil {
		return store.RewardTimeReset{}, err
	}
	r.RemovedPending = len(removed)
	if err := s.st.InsertRewardTimeReset(ctx, tx, r); err != nil {
		return store.RewardTimeReset{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, 0, 0, "user.time_reset",
		map[string]any{"user_id": userID, "removed_pending": removed},
		map[string]any{"reset_id": r.ID, "day": d.String(), "from": from, "to": to, "reason": reason}); err != nil {
		return store.RewardTimeReset{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return store.RewardTimeReset{}, err
	}
	// Re-judge now so the HUD and the debugger show the new count at once.
	s.Hint(userID)
	return r, nil
}

// RevokeUserTimeReset puts the cleared window back; the next evaluation
// re-counts it (already-paid rows still never pay twice).
func (s *Service) RevokeUserTimeReset(ctx context.Context, actor, id int64) error {
	r, err := s.st.GetRewardTimeReset(ctx, id)
	if err != nil {
		return err
	}
	if err := s.st.RevokeRewardTimeReset(ctx, id, actor); err != nil {
		return err
	}
	s.audit(ctx, actor, 0, 0, "user.time_reset_revoke", r, nil)
	s.Hint(r.UserID)
	return nil
}

// UserTimeResets lists a user's resets (newest first) for the debugger.
func (s *Service) UserTimeResets(ctx context.Context, userID int64) ([]store.RewardTimeReset, error) {
	return s.st.RewardTimeResetsForUser(ctx, userID, 50)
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
