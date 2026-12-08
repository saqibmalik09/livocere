package salary

import (
	"context"
	"time"

	"xani.dev/identity/internal/store"
)

const closeLag = 15 * time.Minute

func (s *Service) finalizeTick(ctx context.Context) {
	programs, err := s.st.ListSalaryPrograms(ctx, false)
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
		prev := s.prevPeriod(p.PeriodKind, today)
		if now.Before(cal.End(prev.To).Add(closeLag)) {
			continue
		}
		if cal.End(prev.To).Before(p.CreatedAt) {
			continue
		}
		prev = s.programPeriod(p, prev)
		if prev.To.Before(prev.From) {
			continue
		}
		done, err := s.st.SalaryPeriodFinalized(ctx, p.ID, prev.Key)
		if err != nil {
			logErr("finalized check", err)
			continue
		}
		if done {
			continue
		}
		if err := s.finalizeProgramPeriod(ctx, p, prev, now); err != nil {
			logErr("finalize "+prev.Key, err)
			continue
		}
		logErr("mark finalized", s.st.MarkSalaryFinalized(ctx, p.ID, prev.Key))
	}
}

func (s *Service) finalizeProgramPeriod(ctx context.Context, p store.SalaryProgram, pd period, now time.Time) error {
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

func (s *Service) finalizeUser(ctx context.Context, p store.SalaryProgram, pd period, userID int64, now time.Time) error {
	units, err := s.units(ctx, p, userID, pd.From, pd.To)
	if err != nil {
		return err
	}
	n, active, diamonds := tally(units)
	amount, _ := salaryOf(p.Tiers, int64(n), int64(active))
	if amount <= 0 {
		return nil
	}
	row := store.SalaryPeriod{
		ID: s.ids(), ProgramID: p.ID, UserID: userID, PeriodKey: pd.Key, Label: p.Label,
		UnitCount: n, ActiveCount: active, Diamonds: diamonds, Amount: amount,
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
	inserted, err := s.st.InsertSalaryPeriod(ctx, tx, row, units)
	if err != nil {
		return err
	}
	if !inserted {
		return nil
	}
	var bal store.Balance
	if !p.ClaimRequired {
		bal, _, err = s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
			ID: s.ids(), UserID: userID, Kind: store.WalletSalary,
			Diamonds: amount, Ref: "sal:" + fmtID(row.ID), Note: p.Label,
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

func (s *Service) notifyFinalized(ctx context.Context, p store.SalaryProgram, row store.SalaryPeriod) {
	if s.notifier == nil {
		return
	}
	amount := fmtID(row.Amount)
	title := p.Label
	body := amount + " diamonds salary credited to your wallet"
	if p.ClaimRequired {
		body = amount + " diamonds salary is ready to claim"
	}
	logErr("notify push", s.notifier.Push(ctx, row.UserID, title, body,
		map[string]string{"type": "salary", "period_id": fmtID(row.ID)}, "salary"))
	logErr("notify notice", s.notifier.Notice(ctx, row.UserID, s.ids(), title, body, row.ID))
}

func (s *Service) autoClaimTick(ctx context.Context) {
	programs, err := s.st.ListSalaryPrograms(ctx, false)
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
			rows, err := s.st.AutoClaimSalaryPeriods(ctx, p.ID, after, 200)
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

func (s *Service) payPeriod(ctx context.Context, row store.SalaryPeriod, now time.Time) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	locked, err := s.st.ClaimableSalaryPeriods(ctx, tx, row.UserID, []int64{row.ID}, now)
	if err != nil || len(locked) == 0 {
		return err
	}
	ref := "sal:" + fmtID(row.ID)
	bal, _, err := s.st.ApplyEntryTx(ctx, tx, store.WalletEntry{
		ID: s.ids(), UserID: row.UserID, Kind: store.WalletSalary,
		Diamonds: row.Amount, Ref: ref, Note: row.Label,
	})
	if err != nil {
		return err
	}
	if _, err := s.st.SetSalaryPeriodsClaimed(ctx, tx, []int64{row.ID}, "paid", ref, now); err != nil {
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

func (s *Service) expireTick(ctx context.Context) {
	now, err := s.st.DBNow(ctx)
	if err != nil {
		logErr("db now", err)
		return
	}
	for {
		n, err := s.st.ExpireSalaryPeriods(ctx, now, 500)
		if err != nil {
			logErr("expire", err)
			return
		}
		if n < 500 {
			return
		}
	}
}
