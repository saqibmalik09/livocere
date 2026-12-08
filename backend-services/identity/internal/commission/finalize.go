package commission

import (
	"context"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// closeLag is how long after a period closes the finalizer waits before
// settling it, so in-flight gift writes from the last seconds land first.
const closeLag = 15 * time.Minute

// finalizeTick settles the most recently closed period of every enabled
// program that has not been settled yet. Safe to re-run: period snapshots
// insert ON CONFLICT DO NOTHING, direct credits commit atomically with
// their snapshot, and the (program, period) marker is written only after
// every beneficiary has been processed.
func (s *Service) finalizeTick(ctx context.Context) {
	programs, err := s.st.ListCommissionPrograms(ctx, false)
	if err != nil {
		logErr("list programs", err)
		return
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	cal := s.Calendar()
	today := cal.DayOf(now)
	for _, p := range programs {
		if !p.Enabled || len(p.RoleIDs) == 0 || len(p.Tiers) == 0 {
			continue
		}
		if p.PayoutKind == store.CommissionPayoutDaily {
			s.settleDailyIfDue(ctx, p, today, now)
		}
		prev := s.prevPeriod(p.PeriodKind, today)
		// The period closed when its last day ended; give late writes a beat.
		if now.Before(cal.End(prev.To).Add(closeLag)) {
			continue
		}
		// Programs only settle periods that closed after they were created:
		// enabling a program never mints money for months nobody agreed on.
		if cal.End(prev.To).Before(p.CreatedAt) {
			continue
		}
		// The first period counts from the creation day, not the 1st.
		prev = s.programPeriod(p, prev)
		if prev.To.Before(prev.From) {
			continue
		}
		done, err := s.st.CommissionPeriodFinalized(ctx, p.ID, prev.Key)
		if err != nil {
			logErr("finalized check", err)
			continue
		}
		if done {
			continue
		}
		// Daily programs already moved money per day; the window close only
		// re-grades the locked level for the next window.
		if p.PayoutKind != store.CommissionPayoutDaily {
			if err := s.finalizeProgramPeriod(ctx, p, prev, now); err != nil {
				logErr("finalize "+prev.Key, err)
				continue // marker not written; next tick retries
			}
		}
		if p.LevelLock {
			nextKey := s.currentPeriod(p.PeriodKind, today).Key
			if err := s.evaluateHoldings(ctx, p, prev, nextKey); err != nil {
				logErr("holdings "+prev.Key, err)
				continue
			}
		}
		logErr("mark finalized", s.st.MarkCommissionFinalized(ctx, p.ID, prev.Key))
	}
}

// settleDailyIfDue pays yesterday at the current level rate. Idempotent on
// the day key (d:YYYY-MM-DD), same snapshot path as a period close.
func (s *Service) settleDailyIfDue(ctx context.Context, p store.CommissionProgram, today livetime.Day, now time.Time) {
	cal := s.Calendar()
	y := today.Prev()
	if now.Before(cal.End(y).Add(closeLag)) || cal.End(y).Before(p.CreatedAt) {
		return
	}
	if start := s.countsFrom(p); y.Before(start) {
		return
	}
	key := "d:" + y.String()
	done, err := s.st.CommissionPeriodFinalized(ctx, p.ID, key)
	if err != nil {
		logErr("daily finalized check", err)
		return
	}
	if done {
		return
	}
	if err := s.finalizeProgramPeriod(ctx, p, period{Key: key, From: y, To: y}, now); err != nil {
		logErr("daily "+key, err)
		return
	}
	logErr("mark daily finalized", s.st.MarkCommissionFinalized(ctx, p.ID, key))
}

// evaluateHoldings writes next window's locked level from this window's
// TEAM total. Missing the current level's min drops the rate next window;
// beating a higher band promotes. Runs once per window (caller marks).
func (s *Service) evaluateHoldings(ctx context.Context, p store.CommissionProgram, closed period, nextKey string) error {
	after := int64(0)
	for {
		users, err := s.st.ListCommissionBeneficiaries(ctx, p.RoleIDs, after, 200)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return nil
		}
		for _, userID := range users {
			totals, err := s.hostTotals(ctx, p, userID, closed.From, closed.To)
			if err != nil {
				return err
			}
			// The level carried into the next window is graded on the closed
			// window's team as well as its diamonds: missing the active-team
			// target drops the level, exactly like missing the diamond min.
			tiers, _, err := s.tiersFor(ctx, p, userID, closed.From, closed.To)
			if err != nil {
				return err
			}
			base := sumHostDiamonds(totals)
			lv := levelOf(tiers, base)
			if err := s.st.UpsertCommissionHolding(ctx, store.CommissionHolding{
				ProgramID: p.ID, UserID: userID, PeriodKey: nextKey,
				LevelNo: lv.No, RateBps: rateFor(tiers, base), QualifyingDiamonds: base,
			}); err != nil {
				return err
			}
		}
		after = users[len(users)-1]
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

// finalizeProgramPeriod writes one immutable snapshot per beneficiary whose
// downline earned anything in the window, paging beneficiaries by user id.
func (s *Service) finalizeProgramPeriod(ctx context.Context, p store.CommissionProgram, pd period, now time.Time) error {
	after := int64(0)
	for {
		users, err := s.st.ListCommissionBeneficiaries(ctx, p.RoleIDs, after, 200)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return nil
		}
		for _, userID := range users {
			if err := s.finalizeUser(ctx, p, pd, userID, now); err != nil {
				return err
			}
		}
		after = users[len(users)-1]
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

func (s *Service) finalizeUser(ctx context.Context, p store.CommissionProgram, pd period, userID int64, now time.Time) error {
	totals, err := s.hostTotals(ctx, p, userID, pd.From, pd.To)
	if err != nil {
		return err
	}
	team := sumHostDiamonds(totals)
	levelKey := s.currentPeriod(p.PeriodKind, pd.To).Key
	// Grade against the levels this earner can actually reach: a program
	// with an active-team target pays the highest level whose member count
	// they met. The target is measured over the LEVEL window up to the day
	// being settled, not the payout window — a daily program still asks
	// "how many were active this period". For period payouts the two
	// windows are the same. An error here aborts this beneficiary rather
	// than paying the ungated rate; the next tick retries and the period
	// stays unmarked.
	levelFrom := s.programPeriod(p, s.currentPeriod(p.PeriodKind, pd.To)).From
	p.Tiers, _, err = s.tiersFor(ctx, p, userID, levelFrom, pd.To)
	if err != nil {
		return err
	}
	plan := s.payPlanFor(ctx, p, userID, levelKey, team)
	var base, commission int64
	hosts := make([]store.CommissionPeriodHost, 0, len(totals))
	for _, h := range totals {
		if h.Diamonds <= 0 {
			continue
		}
		row := hostFromTotal(h, p.Tiers, plan)
		base += row.Diamonds
		commission += row.CommissionDiamonds
		hosts = append(hosts, store.CommissionPeriodHost{
			HostUserID: h.HostUserID, Diamonds: row.Diamonds, RateBps: row.RateBps, CommissionDiamonds: row.CommissionDiamonds,
		})
	}
	// Nothing earned: no snapshot row — the history list stays meaningful.
	if commission <= 0 {
		return nil
	}
	row := store.CommissionPeriod{
		ID: s.ids(), ProgramID: p.ID, UserID: userID, PeriodKey: pd.Key, Label: p.Label,
		BaseDiamonds: base, CommissionDiamonds: commission, HostCount: len(hosts),
	}
	if p.ClaimRequired {
		row.Status = "claimable"
		if p.ClaimExpiryDays > 0 {
			exp := now.Add(time.Duration(p.ClaimExpiryDays) * 24 * time.Hour)
			row.ExpiresAt = &exp
		}
	} else {
		row.Status = "paid"
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	inserted, err := s.st.InsertCommissionPeriod(ctx, tx, row, hosts)
	if err != nil {
		return err
	}
	if !inserted {
		return nil // already settled by an earlier run — never rewrite
	}
	var bal store.Balance
	if !p.ClaimRequired {
		// Claim is off: credit the wallet in the same transaction as the
		// snapshot, so the money and its record commit or roll back together.
		bal, _, err = s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
			ID: s.ids(), UserID: userID, Kind: store.WalletCommission,
			Diamonds: commission, Ref: "comm:" + fmtID(row.ID), Note: p.Label,
		})
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if !p.ClaimRequired && s.wallets != nil {
		s.wallets.BalanceMoved(userID, bal)
	}
	s.notifyFinalized(ctx, p, row)
	return nil
}

func (s *Service) notifyFinalized(ctx context.Context, p store.CommissionProgram, row store.CommissionPeriod) {
	if s.notifier == nil {
		return
	}
	amount := fmtID(row.CommissionDiamonds)
	title := p.Label
	body := amount + " diamonds commission credited to your wallet"
	if p.ClaimRequired {
		body = amount + " diamonds commission is ready to claim"
	}
	logErr("notify push", s.notifier.Push(ctx, row.UserID, title, body,
		map[string]string{"type": "commission", "period_id": fmtID(row.ID)}, "commission"))
	logErr("notify notice", s.notifier.Notice(ctx, row.UserID, s.ids(), title, body, row.ID))
}

// autoClaimTick credits claimables of programs whose auto-claim day has
// arrived this month (business calendar). Each period is settled in its own
// transaction with a per-period wallet ref, so re-runs and crashes cannot
// pay twice.
func (s *Service) autoClaimTick(ctx context.Context) {
	programs, err := s.st.ListCommissionPrograms(ctx, false)
	if err != nil {
		logErr("list programs", err)
		return
	}
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	today := s.Calendar().DayOf(now)
	for _, p := range programs {
		if !p.Enabled || !p.ClaimRequired || p.AutoClaimDay <= 0 || today.D < int(p.AutoClaimDay) {
			continue
		}
		after := int64(0)
		for {
			rows, err := s.st.AutoClaimCommissionPeriods(ctx, p.ID, after, 200)
			if err != nil {
				logErr("autoclaim page", err)
				break
			}
			if len(rows) == 0 {
				break
			}
			for _, row := range rows {
				logErr("autoclaim pay", s.payPeriod(ctx, row, now))
			}
			after = rows[len(rows)-1].ID
			if ctx.Err() != nil {
				return
			}
		}
	}
}

// payPeriod credits one claimable period and flips it to paid, atomically.
func (s *Service) payPeriod(ctx context.Context, row store.CommissionPeriod, now time.Time) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	locked, err := s.st.ClaimableCommissionPeriods(ctx, tx, row.UserID, []int64{row.ID}, now)
	if err != nil || len(locked) == 0 {
		return err // already claimed, expired, or gone — nothing to do
	}
	ref := "comm:" + fmtID(row.ID)
	bal, _, err := s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
		ID: s.ids(), UserID: row.UserID, Kind: store.WalletCommission,
		Diamonds: row.CommissionDiamonds, Ref: ref, Note: row.Label,
	})
	if err != nil {
		return err
	}
	if _, err := s.st.SetCommissionPeriodsClaimed(ctx, tx, []int64{row.ID}, "paid", ref, now); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if s.wallets != nil {
		s.wallets.BalanceMoved(row.UserID, bal)
	}
	return nil
}

// expireTick sweeps lapsed claimables in bounded batches.
func (s *Service) expireTick(ctx context.Context) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	for {
		n, err := s.st.ExpireCommissionPeriods(ctx, now, 500)
		if err != nil {
			logErr("expire", err)
			return
		}
		if n < 500 {
			return
		}
	}
}
