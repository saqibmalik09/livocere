package rewards

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// tick runs fn on an interval read from settings each round, so an admin
// can tune cadence without a restart.
func (s *Service) tick(ctx context.Context, key string, defSec int, fn func(context.Context)) {
	for {
		d := s.dur(key, defSec)
		select {
		case <-ctx.Done():
			return
		case <-time.After(d):
		}
		if !s.Enabled() {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, d*2)
		fn(cctx)
		cancel()
	}
}

// runSweeper is the durable half of the timing promise: every interval it
// evaluates every user whose projected threshold instant has passed and
// seeds a hint row for any live user the hint path missed. Worst case a
// reward lands one sweep late, never never.
func (s *Service) runSweeper(ctx context.Context) {
	s.tick(ctx, KeySweeperIntervalSec, 20, func(ctx context.Context) {
		started := time.Now()
		s.m.SweeperRuns.Add(1)
		due, err := s.st.DueRewardUsers(ctx, time.Now(), 2000)
		if err != nil {
			slog.Warn("rewards: sweeper due", "err", err)
			return
		}
		s.m.SweeperDue.Add(int64(len(due)))
		for _, u := range due {
			s.evaluate(ctx, u, SrcSweeper)
			if ctx.Err() != nil {
				return
			}
		}
		missing, err := s.st.LiveUsersWithoutRewardHint(ctx, 2000)
		if err != nil {
			slog.Warn("rewards: sweeper seed", "err", err)
			return
		}
		for _, u := range missing {
			s.evaluate(ctx, u, SrcSweeper)
			if ctx.Err() != nil {
				return
			}
		}
		s.m.LastSweepMs.Store(time.Since(started).Milliseconds())
	})
}

// runEvents follows live_time_events (append-only, snowflake id order)
// behind a small lag so a closed segment is re-judged with its final
// value. Failed users go to reward_failed_events with backoff; the cursor
// always advances.
func (s *Service) runEvents(ctx context.Context) {
	const cursor = "live_time_events"
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		if !s.Enabled() {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		s.eventsRound(cctx, cursor)
		cancel()
	}
}

func (s *Service) eventsRound(ctx context.Context, cursor string) {
	_, afterID, err := s.st.RewardCursor(ctx, cursor)
	if err != nil {
		slog.Warn("rewards: cursor", "err", err)
		return
	}
	lag := time.Duration(s.settings.Int(KeyEventLagSec, 3)) * time.Second
	for rounds := 0; rounds < 10; rounds++ {
		evs, err := s.st.LiveTimeEventsAfter(ctx, afterID, time.Now().Add(-lag), 500)
		if err != nil {
			slog.Warn("rewards: events read", "err", err)
			return
		}
		if len(evs) == 0 {
			break
		}
		users := map[int64]int64{}
		for _, e := range evs {
			users[e.UserID] = e.ID
			afterID = e.ID
		}
		s.m.EventsSeen.Add(int64(len(evs)))
		for u, id := range users {
			res, err := s.EvaluateUser(ctx, u, SrcEvent, false)
			if err != nil {
				s.m.EventsFail.Add(1)
				if rerr := s.st.RecordRewardFailedEvent(ctx, id, u, err.Error(), 30*time.Second); rerr != nil {
					slog.Warn("rewards: failed event", "err", rerr)
				}
				continue
			}
			s.m.Issued.Add(int64(len(res.Issued)))
			for _, l := range res.Issued {
				s.afterIssue(l)
			}
			if !res.NextDue.IsZero() && res.Live {
				s.sched.schedule(u, res.NextDue)
			}
		}
		if err := s.st.SaveRewardCursor(ctx, cursor, time.Now(), afterID); err != nil {
			slog.Warn("rewards: cursor save", "err", err)
			return
		}
		s.m.LastEventID.Store(afterID)
		if len(evs) < 500 {
			break
		}
	}
	if n, err := s.st.LiveTimeEventLag(ctx, afterID); err == nil {
		s.m.LastEventLagMs.Store(n)
	}
	// Retry failed events.
	ids, pairs, err := s.st.DueRewardFailedEvents(ctx, time.Now(), 200)
	if err != nil {
		return
	}
	for i, eventID := range ids {
		user := pairs[i][0]
		attempts := pairs[i][1]
		if _, err := s.EvaluateUser(ctx, user, SrcEvent, false); err != nil {
			back := time.Duration(30*(attempts+1)) * time.Second
			if back > 30*time.Minute {
				back = 30 * time.Minute
			}
			_ = s.st.RecordRewardFailedEvent(ctx, eventID, user, err.Error(), back)
			continue
		}
		_ = s.st.DeleteRewardFailedEvent(ctx, eventID)
	}
}

// runDirty evaluates users whose conditions changed (gifts). Debounced by
// the marker row itself (next_eval_at = LEAST).
func (s *Service) runDirty(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if !s.Enabled() {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		s.m.DirtyRuns.Add(1)
		rows, err := s.st.ClaimRewardDirty(cctx, time.Now(), 500)
		if err != nil {
			slog.Warn("rewards: dirty claim", "err", err)
			cancel()
			continue
		}
		for _, d := range rows {
			if _, err := s.EvaluateUser(cctx, d.UserID, SrcDirty, false); err != nil {
				back := time.Duration(5*(d.Attempts+1)) * time.Second
				if back > 10*time.Minute {
					back = 10 * time.Minute
				}
				if d.Attempts < 20 {
					_ = s.st.RequeueRewardDirty(cctx, d, back)
				}
			}
		}
		cancel()
	}
}

// runDeliver is the safety net for earned-but-not-paid rows (a crash
// between ledger insert and wallet write cannot happen — same tx — but
// a row stuck in 'earned' by a future bug must still be paid) and expires
// claimables past their window.
func (s *Service) runDeliver(ctx context.Context) {
	s.tick(ctx, KeySweeperIntervalSec, 20, func(ctx context.Context) {
		rows, err := s.st.UndeliveredRewards(ctx, time.Now().Add(-time.Minute), 200)
		if err != nil {
			return
		}
		for _, r := range rows {
			if err := s.deliver(ctx, r); err != nil {
				slog.Warn("rewards: deliver", "ledger", r.ID, "err", err)
				s.finding(ctx, store.RewardFinding{Kind: FindLedgerNoWallet, Severity: 3, UserID: r.UserID, CampaignID: r.CampaignID,
					PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID, Detail: jsonb(map[string]any{"err": err.Error()})})
			}
		}
		exp, err := s.st.ExpiredClaimables(ctx, time.Now(), 500)
		if err != nil {
			return
		}
		for _, r := range exp {
			s.expireClaimable(ctx, r)
		}
	})
}

// deliver pays an 'earned' ledger row whose wallet write is missing, in
// one transaction, idempotent on the wallet ref.
func (s *Service) deliver(ctx context.Context, r store.RewardLedgerRow) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	row, err := s.st.RewardLedgerByIDTx(ctx, tx, r.ID)
	if err != nil {
		return err
	}
	if row.Status != LedEarned {
		return tx.Commit(ctx)
	}
	ref := "reward:" + fmtID(row.ID)
	bal, applied, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), row, ref, store.WalletReward, row.Amount))
	if err != nil {
		return err
	}
	after := assetBalance(bal, row.Asset)
	before := after - row.Amount
	if !applied {
		before = after
	}
	now := time.Now()
	if _, err := s.st.MarkRewardIssued(ctx, tx, row.ID, ref, before, after, now); err != nil {
		return err
	}
	if row.ThresholdID != nil {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, *row.ThresholdID, []string{StEligible}, StIssued, "", nil, nil, &row.ID, now); err != nil {
			return err
		}
	}
	if err := s.st.BumpRewardDaily(ctx, tx, row.UserID, row.RewardDay, row.Asset, store.RewardDailyDelta{Issued: row.Amount}); err != nil {
		return err
	}
	if err := s.st.BumpRewardPlatformDaily(ctx, tx, row.RewardDay, row.CampaignID, row.Asset, store.RewardDailyDelta{Issued: row.Amount}, 0, 0); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	row.Status = LedIssued
	s.afterIssue(row)
	return nil
}

func (s *Service) expireClaimable(ctx context.Context, r store.RewardLedgerRow) {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	ok, err := s.st.SetRewardLedgerStatus(ctx, tx, r.ID, []string{LedClaimable}, LedExpired)
	if err != nil || !ok {
		return
	}
	now := time.Now()
	if r.ThresholdID != nil {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, *r.ThresholdID, []string{StClaimable}, StExpired, ReasonClaimExpired, nil, nil, &r.ID, now); err != nil {
			return
		}
	}
	if err := s.st.BumpRewardDaily(ctx, tx, r.UserID, r.RewardDay, r.Asset, store.RewardDailyDelta{Claimable: -r.Amount}); err != nil {
		return
	}
	if err := s.st.BumpRewardPlatformDaily(ctx, tx, r.RewardDay, r.CampaignID, r.Asset, store.RewardDailyDelta{Claimable: -r.Amount}, 0, 0); err != nil {
		return
	}
	if err := tx.Commit(ctx); err != nil {
		slog.Warn("rewards: expire claimable", "ledger", r.ID, "err", err)
	}
}

// runOutbox delivers notifications: pending → processing → sent/failed,
// each channel idempotent on (ledger, channel).
func (s *Service) runOutbox(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if s.notifier == nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		rows, err := s.st.ClaimRewardOutbox(cctx, time.Now(), 200)
		if err != nil {
			cancel()
			continue
		}
		for _, o := range rows {
			err := s.notify(cctx, o)
			if err != nil {
				s.m.OutboxFail.Add(1)
				back := time.Duration(10*(o.Attempts+1)) * time.Second
				if back > time.Hour {
					back = time.Hour
				}
				_ = s.st.FinishRewardOutbox(cctx, o.ID, false, err.Error(), back)
				continue
			}
			s.m.OutboxSent.Add(1)
			_ = s.st.FinishRewardOutbox(cctx, o.ID, true, "", 0)
		}
		cancel()
	}
}

// runReconcile re-derives recent periods from the ledger: reached but
// unpaid (missing), paid without time (ghost), wallet drift, stuck rows.
// Findings are facts; repairs go through the rate-limited queue and the
// same evaluation path.
func (s *Service) runReconcile(ctx context.Context) {
	s.tick(ctx, KeyReconcileIntervalSec, 300, func(ctx context.Context) {
		s.m.ReconcileRuns.Add(1)
		cal := s.Calendar()
		now := time.Now()
		today := cal.DayOf(now)
		recent := s.settings.Int(KeyReconcileRecent, 2)
		from := cal.Start(today.AddDays(-recent))
		to := cal.End(today)
		interval := s.dur(KeyReconcileIntervalSec, 300)
		pace := s.pacer(KeyReconcilePerSec, 20)
		defer pace.Stop()

		// Every interval: only people the realtime path may have left
		// behind — a due hint older than one interval, or live without a
		// fresh evaluation. At 100K live hosts that is a handful, not 100K.
		limit := int(interval.Seconds()) * s.settings.Int(KeyReconcilePerSec, 20)
		if limit < 100 {
			limit = 100
		}
		users, err := s.st.RewardReconcileCandidates(ctx, now, interval, limit)
		if err == nil {
			s.m.ReconcileCandidates.Add(int64(len(users)))
			for _, u := range users {
				if !pace.wait(ctx) {
					return
				}
				s.reconcileUser(ctx, u, from, to)
			}
		}

		// Once per business day: the deep pass over everyone who was live
		// in the window (missing hours) and every ledger row of the window
		// (wallet drift, ladder replay, period and day-cap checks).
		if s.lastDeepDay.Load() == int64(today.Date().Unix()) {
			return
		}
		var after int64
		for {
			users, err := s.st.LiveTimeUsersOnDays(ctx, from, to, after, 1000)
			if err != nil || len(users) == 0 {
				break
			}
			for _, u := range users {
				after = u
				if !pace.wait(ctx) {
					return
				}
				s.reconcileUser(ctx, u, from, to)
			}
			if len(users) < 1000 {
				break
			}
		}
		after = 0
		for {
			users, err := s.st.RewardLedgerUsersBetween(ctx, from, to, after, 1000)
			if err != nil || len(users) == 0 {
				break
			}
			for _, u := range users {
				after = u
				if !pace.wait(ctx) {
					return
				}
				s.auditLedger(ctx, u, from, to)
			}
			if len(users) < 1000 {
				break
			}
		}
		s.lastDeepDay.Store(int64(today.Date().Unix()))
	})
}

// pacer bounds a worker to N operations per second (settings-driven),
// so an audit pass never competes with payouts for the database.
type pacer struct{ t *time.Ticker }

func (s *Service) pacer(key string, def int) pacer {
	per := s.settings.Int(key, def)
	if per < 1 {
		per = 1
	}
	if per > 1000 {
		per = 1000
	}
	return pacer{t: time.NewTicker(time.Second / time.Duration(per))}
}

func (p pacer) wait(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-p.t.C:
		return true
	}
}

func (p pacer) Stop() { p.t.Stop() }

// runPurge trims the operational tables on a bounded schedule: sent
// outbox rows, resolved findings, finished repairs and abandoned dirty
// markers past their retention. The ledger, thresholds and daily
// aggregates are never purged here (history is kept; the user read is
// bounded by reward.history_max_days instead).
func (s *Service) runPurge(ctx context.Context) {
	s.tick(ctx, KeyPurgeIntervalSec, 600, func(ctx context.Context) {
		now := time.Now()
		days := func(key string, def int) time.Time {
			d := s.settings.Int(key, def)
			if d < 1 {
				d = def
			}
			return now.Add(-time.Duration(d) * 24 * time.Hour)
		}
		const batch = 5000
		steps := []func() (int64, error){
			func() (int64, error) { return s.st.PurgeRewardOutbox(ctx, days(KeyRetentionOutboxDays, 7), batch) },
			func() (int64, error) { return s.st.PurgeRewardFindings(ctx, days(KeyRetentionFindingsDays, 90), batch) },
			func() (int64, error) { return s.st.PurgeRewardRepairs(ctx, days(KeyRetentionFindingsDays, 90), batch) },
			func() (int64, error) { return s.st.PurgeRewardDirty(ctx, days(KeyRetentionDirtyDays, 7), batch) },
		}
		for _, step := range steps {
			n, err := step()
			if err != nil {
				slog.Warn("rewards: purge", "err", err)
				continue
			}
			s.m.Purged.Add(n)
			if ctx.Err() != nil {
				return
			}
		}
	})
}

// auditLedger replays every reward of one user in the window against the
// rules that produced it, from the evidence the issue path recorded:
//   - LEDGER_NO_WALLET: an added reward without its wallet entry;
//   - WRONG_TIER / AMOUNT_MISMATCH: the ladder tier or amount for the
//     recorded inputs (diamonds received, account age) is not what was paid;
//   - PERIOD_MISMATCH: the row's period is not the period containing the
//     moment the hour was completed;
//   - OVER_LIMIT: more paid hours on one day than the tier's cap.
//
// One ledger read per user (≤500 rows); no re-evaluation.
func (s *Service) auditLedger(ctx context.Context, userID int64, from, to time.Time) {
	rows, err := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{UserID: userID, From: from, To: to, Limit: 500})
	if err != nil {
		return
	}
	cal := s.Calendar()
	// Per-host cycles anchor at the signup day; one read per audited user.
	created, _ := s.st.UserCreatedAt(ctx, userID)
	type dayKey struct {
		campaign int64
		day      string
	}
	hours := map[dayKey]int{}
	caps := map[dayKey]int{}
	for _, r := range rows {
		if r.EntryKind != EntryEarn || r.Status == LedCancelled {
			continue
		}
		if r.WalletEntryRef != nil && (r.Status == LedIssued || r.Status == LedClaimed) {
			if ok, err := s.st.WalletEntryExists(ctx, *r.WalletEntryRef); err == nil && !ok {
				s.finding(ctx, store.RewardFinding{Kind: FindLedgerNoWallet, Severity: 4, UserID: userID, CampaignID: r.CampaignID,
					PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID, Detail: jsonb(map[string]any{"ref": *r.WalletEntryRef})})
			}
		}
		v := s.set.Version(r.VersionID)
		if v == nil {
			continue
		}
		if v.PeriodKind != PeriodSession && v.PeriodKind != PeriodLifetime && !r.ThresholdReachedAt.IsZero() {
			if want := periodForPolicy(cal, v, r.ThresholdReachedAt, created).Key; want != r.PeriodKey {
				s.finding(ctx, store.RewardFinding{Kind: FindPeriodMismatch, Severity: 3, UserID: userID, CampaignID: r.CampaignID,
					PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID,
					Detail: jsonb(map[string]any{"expected_period": want, "reached_at": r.ThresholdReachedAt})})
			}
		}
		if !v.HasLadder() {
			continue
		}
		tierKey := evidenceString(r.Evidence, "tier_key")
		if tierKey == "" {
			continue // paid before the ladder existed on this version: plain repeating amount
		}
		received := evidenceInt(r.Evidence, "received_diamonds")
		age := time.Duration(-1)
		if d := evidenceInt(r.Evidence, "account_age_days"); d >= 0 && hasEvidence(r.Evidence, "account_age_days") {
			age = time.Duration(d) * 24 * time.Hour
		}
		// Replay under the switch state recorded at pay time (absent =
		// on), not today's — flipping a switch must not flag history.
		tr := v.resolveRateTierState(received, age,
			!hasEvidence(r.Evidence, "weekly_off"), !hasEvidence(r.Evidence, "new_host_off"))
		switch {
		case !tr.OK:
			s.finding(ctx, store.RewardFinding{Kind: FindWrongTier, Severity: 4, UserID: userID, CampaignID: r.CampaignID,
				PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID,
				Detail: jsonb(map[string]any{"paid_tier": tierKey, "expected_tier": "", "received_diamonds": received, "amount": r.Amount})})
		case tr.Tier.Key != tierKey:
			s.finding(ctx, store.RewardFinding{Kind: FindWrongTier, Severity: 4, UserID: userID, CampaignID: r.CampaignID,
				PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID,
				Detail: jsonb(map[string]any{"paid_tier": tierKey, "expected_tier": tr.Tier.Key, "received_diamonds": received,
					"amount": r.Amount, "expected_amount": tierAmount(tr.Tier, r.Role)})})
		case tierAmount(tr.Tier, r.Role) != r.Amount || tr.Tier.Asset != r.Asset:
			s.finding(ctx, store.RewardFinding{Kind: FindAmountMismatch, Severity: 4, UserID: userID, CampaignID: r.CampaignID,
				PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID,
				Detail: jsonb(map[string]any{"tier": tierKey, "expected_amount": tierAmount(tr.Tier, r.Role), "amount": r.Amount,
					"expected_asset": tr.Tier.Asset, "asset": r.Asset})})
		}
		if tr.OK && tr.Tier.MaxHoursPerDay > 0 {
			k := dayKey{r.CampaignID, livetime.DayFromDate(r.RewardDay).String()}
			hours[k]++
			if tr.Tier.MaxHoursPerDay > caps[k] {
				caps[k] = tr.Tier.MaxHoursPerDay
			}
		}
	}
	for k, n := range hours {
		if c := caps[k]; c > 0 && n > c {
			s.finding(ctx, store.RewardFinding{Kind: FindOverLimit, Severity: 4, UserID: userID, CampaignID: k.campaign,
				PeriodKey: "d:" + k.day, Detail: jsonb(map[string]any{"paid_hours": n, "max_hours_per_day": c, "day": k.day})})
		}
	}
}

// hasEvidence reports whether a key is present in the evidence blob.
func hasEvidence(raw []byte, key string) bool {
	if len(raw) == 0 {
		return false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	_, ok := m[key]
	return ok
}

// reconcileUser: a dry evaluation; any reached-but-unpaid threshold whose
// row is missing or stale becomes a finding + repair job.
func (s *Service) reconcileUser(ctx context.Context, userID int64, from, to time.Time) {
	res, err := s.EvaluateUser(ctx, userID, SrcReconcile, true)
	if err != nil {
		return
	}
	for _, c := range res.Campaigns {
		if c.Version == nil {
			continue
		}
		consumed, err := s.st.ConsumedMaxThreshold(ctx, s.st.Pool(), c.Campaign.ID, userID, c.Period.Key)
		if err != nil {
			continue
		}
		if c.Floor > consumed {
			consumed = c.Floor // levels skipped by reset_to_level_no are not owed
		}
		for _, th := range c.Version.ReachedThresholds(consumed, c.Verified.Ms) {
			known := false
			for _, p := range c.Pending {
				if p.ThresholdMs == th {
					known = true
					break
				}
			}
			if known {
				// Pending and past its deadline → stuck.
				continue
			}
			if res.Live && c.Period.Kind == PeriodSession {
				continue // still open, the realtime path owns it
			}
			lid := int64(0)
			f := store.RewardFinding{Kind: FindTimePassNoThreshold, Severity: 3, UserID: userID, CampaignID: c.Campaign.ID,
				PeriodKey: c.Period.Key, ThresholdMs: th, Detail: jsonb(map[string]any{"verified_ms": c.Verified.Ms, "at": res.At})}
			f.ID = s.ids()
			if ins, err := s.st.InsertRewardFinding(ctx, f); err == nil && ins {
				lid = f.ID
			}
			var fid *int64
			if lid != 0 {
				fid = &lid
			}
			_ = s.st.EnqueueRewardRepair(ctx, store.RewardRepair{ID: s.ids(), Kind: FindTimePassNoThreshold, UserID: userID,
				CampaignID: c.Campaign.ID, PeriodKey: c.Period.Key, ThresholdMs: th, FindingID: fid})
		}
	}
}

func (s *Service) checkWalletDrift(ctx context.Context, userID int64, from, to time.Time) {
	rows, err := s.st.RewardLedgerPage(ctx, store.RewardLedgerFilter{UserID: userID, From: from, To: to, Limit: 500})
	if err != nil {
		return
	}
	for _, r := range rows {
		if r.WalletEntryRef == nil || (r.Status != LedIssued && r.Status != LedClaimed) {
			continue
		}
		ok, err := s.st.WalletEntryExists(ctx, *r.WalletEntryRef)
		if err != nil || ok {
			continue
		}
		s.finding(ctx, store.RewardFinding{Kind: FindLedgerNoWallet, Severity: 4, UserID: userID, CampaignID: r.CampaignID,
			PeriodKey: r.PeriodKey, ThresholdMs: r.RequiredMs, LedgerID: &r.ID, Detail: jsonb(map[string]any{"ref": *r.WalletEntryRef})})
	}
}

// runRepair drains the repair queue at a bounded rate. A repair is just
// an evaluation through the normal path; if the money then exists the
// finding is marked repaired.
func (s *Service) runRepair(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if !s.Enabled() {
			continue
		}
		per := s.settings.Int(KeyRepairPerSec, 50)
		if per < 1 {
			per = 1
		}
		max := s.settings.Int(KeyRepairMaxBatch, 500)
		if per > max {
			per = max
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		jobs, err := s.st.ClaimRewardRepairs(cctx, time.Now(), per)
		if err != nil {
			cancel()
			continue
		}
		for _, j := range jobs {
			res, err := s.EvaluateUser(cctx, j.UserID, SrcRepair, false)
			if err != nil {
				_ = s.st.FinishRewardRepair(cctx, j.ID, false, err.Error(), time.Duration(30*(j.Attempts+1))*time.Second)
				continue
			}
			for _, l := range res.Issued {
				s.afterIssue(l)
			}
			consumed, _ := s.st.ConsumedMaxThreshold(cctx, s.st.Pool(), j.CampaignID, j.UserID, j.PeriodKey)
			if consumed >= j.ThresholdMs {
				s.m.Repairs.Add(1)
				_ = s.st.MarkRewardFindingRepaired(cctx, j.Kind, j.UserID, j.CampaignID, j.PeriodKey, j.ThresholdMs)
				_ = s.st.FinishRewardRepair(cctx, j.ID, true, "", 0)
			} else {
				_ = s.st.FinishRewardRepair(cctx, j.ID, false, "still unpaid (blocked or conditions)", 10*time.Minute)
			}
		}
		cancel()
	}
}
