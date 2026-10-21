package legacyroles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xani.dev/identity/internal/profile"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Old wallets. One row per old account with something in it; credited
// through the ledger as a single idempotent adjustment per person
// (ref "legacy:bal:<old id>"), so a retried pass can never pay twice.
// Reverting books the opposite entry (ref "legacy:bal-rev:<old id>") and
// fails cleanly when the person has already spent some of it.

// KeyBalancesEnabled is the balances master switch, separate from roles.
const KeyBalancesEnabled = "legacy_balances.enabled"

// Balance states.
const (
	BalWaitingUser int16 = 1
	BalReady       int16 = 2 // account matched; credited on the next pass while the switch is on
	BalCredited    int16 = 3
	BalReverted    int16 = 4
	BalSkipped     int16 = 5
)

var balanceSlugs = map[int16]string{
	BalWaitingUser: "waiting_user", BalReady: "ready", BalCredited: "credited", BalReverted: "reverted", BalSkipped: "skipped",
}

// BalanceStateSlug names a balance state for the API.
func BalanceStateSlug(s int16) string { return balanceSlugs[s] }

// BalancesEnabled reports the balances switch.
func (s *Service) BalancesEnabled() bool { return s.settings.Bool(KeyBalancesEnabled, false) }

// SetBalancesEnabled flips the balances switch.
func (s *Service) SetBalancesEnabled(ctx context.Context, on bool) error {
	return s.putBool(ctx, KeyBalancesEnabled, on)
}

// BalanceSummary is the header of the balances tab.
type BalanceSummary struct {
	Enabled       bool               `json:"enabled"`
	Total         int                `json:"total"`
	ByState       map[string]int     `json:"by_state"`
	Coins         int64              `json:"coins"`          // old coins still to credit (ready)
	Beans         int64              `json:"beans"`          // old beans (-> diamonds) still to credit
	CreditedCoins int64              `json:"credited_coins"` // already credited
	CreditedBeans int64              `json:"credited_beans"`
	ByRole        []BalanceRoleTotal `json:"by_role"`
	States        []map[string]any   `json:"states"`
}

// BalanceRoleTotal is one old role's wallets ("" = people without a role).
type BalanceRoleTotal struct {
	LegacyRole string `json:"legacy_role"`
	Total      int    `json:"total"`
	Ready      int    `json:"ready"`
	Credited   int    `json:"credited"`
	Coins      int64  `json:"coins"`
	Beans      int64  `json:"beans"`
}

func (s *Service) balanceSummary(ctx context.Context) (BalanceSummary, error) {
	out := BalanceSummary{Enabled: s.BalancesEnabled(), ByState: map[string]int{}, ByRole: []BalanceRoleTotal{}}
	for st := BalWaitingUser; st <= BalSkipped; st++ {
		out.ByState[BalanceStateSlug(st)] = 0
		out.States = append(out.States, map[string]any{"id": st, "slug": BalanceStateSlug(st)})
	}
	rows, err := s.st.Pool().Query(ctx,
		`SELECT legacy_role, state, count(*), COALESCE(sum(coins), 0), COALESCE(sum(beans), 0) FROM legacy_balances GROUP BY 1, 2 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("balances summary: %w", err)
	}
	defer rows.Close()
	perRole := map[string]*BalanceRoleTotal{}
	order := []string{}
	for rows.Next() {
		var role string
		var state int16
		var n int
		var coins, beans int64
		if err := rows.Scan(&role, &state, &n, &coins, &beans); err != nil {
			return out, err
		}
		out.Total += n
		out.ByState[BalanceStateSlug(state)] += n
		r := perRole[role]
		if r == nil {
			r = &BalanceRoleTotal{LegacyRole: role}
			perRole[role] = r
			order = append(order, role)
		}
		r.Total += n
		r.Coins += coins
		r.Beans += beans
		switch state {
		case BalReady:
			out.Coins += coins
			out.Beans += beans
			r.Ready += n
		case BalCredited:
			out.CreditedCoins += coins
			out.CreditedBeans += beans
			r.Credited += n
		}
	}
	for _, role := range order {
		out.ByRole = append(out.ByRole, *perRole[role])
	}
	return out, rows.Err()
}

// BalanceResult is what one balances pass did.
type BalanceResult struct {
	Matched  int `json:"matched"`
	Credited int `json:"credited"`
	Reverted int `json:"reverted"`
	Skipped  int `json:"skipped"`
	Errors   int `json:"errors"`
}

// matchBalances fills in user_id for old wallets whose email registered.
func (s *Service) matchBalances(ctx context.Context) error {
	_, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_balances b
		   SET user_id = u.id, state = $1, note = '', updated_at = now()
		  FROM users u
		 WHERE b.state = $2 AND b.user_id IS NULL AND u.email = b.email AND u.state = $3`,
		BalReady, BalWaitingUser, store.UserActive)
	if err != nil {
		return fmt.Errorf("balances match: %w", err)
	}
	return nil
}

// SweepBalances credits the ready rows in scope (one old role, given ids,
// or everything) — only when an operator presses the button. actorID lands
// on the ledger entry as who caused it.
func (s *Service) SweepBalances(ctx context.Context, opt RunOptions, actorID int64) (BalanceResult, error) {
	var res BalanceResult
	if !s.bmu.TryLock() {
		return res, httpx.E(409, "sweep_running", "A balances pass is already running; try again in a moment.")
	}
	defer s.bmu.Unlock()
	pool := s.st.Pool()

	if err := s.matchBalances(ctx); err != nil {
		return res, err
	}
	if !s.BalancesEnabled() {
		return res, nil
	}

	where := []string{"b.state = $1", "b.user_id IS NOT NULL", "NOT b.excluded"}
	args := []any{BalReady}
	if opt.LegacyRole != "" {
		args = append(args, opt.LegacyRole)
		where = append(where, fmt.Sprintf("b.legacy_role = $%d", len(args)))
	}
	if len(opt.IDs) > 0 {
		args = append(args, opt.IDs)
		where = append(where, fmt.Sprintf("b.legacy_user_id = ANY($%d)", len(args)))
	}
	rows, err := pool.Query(ctx, `
		SELECT b.legacy_user_id, b.user_id, b.coins, b.beans FROM legacy_balances b
		 WHERE `+strings.Join(where, " AND ")+` ORDER BY b.updated_at, b.legacy_user_id LIMIT 500`, args...)
	if err != nil {
		return res, fmt.Errorf("balances select: %w", err)
	}
	type row struct {
		legacyID, userID, coins, beans int64
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.legacyID, &x.userID, &x.coins, &x.beans)
		return x, err
	})
	if err != nil {
		return res, fmt.Errorf("balances collect: %w", err)
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if it.coins <= 0 && it.beans <= 0 {
			s.setBalance(ctx, it.legacyID, BalSkipped, "Nothing to credit.", false)
			res.Skipped++
			continue
		}
		_, err := s.profile.Move(ctx, profile.EntryInput{
			UserID: it.userID, Kind: store.WalletAdjust,
			Coins: max(it.coins, 0), Diamonds: max(it.beans, 0),
			Ref: fmt.Sprintf("legacy:bal:%d", it.legacyID), ActorID: actorID,
			Note: "Balance carried over from the previous app",
		})
		if err != nil {
			res.Errors++
			s.setBalance(ctx, it.legacyID, BalReady, "credit: "+err.Error(), false)
			continue
		}
		s.setBalance(ctx, it.legacyID, BalCredited, "", true)
		res.Credited++
	}
	return res, nil
}

// RevertBalances books the opposite entry for credited rows (all, or the
// given ids). A person who already spent part of it keeps what they have and
// the row says so; nothing goes negative.
func (s *Service) RevertBalances(ctx context.Context, opt RunOptions, actorID int64) (BalanceResult, error) {
	var res BalanceResult
	if !s.bmu.TryLock() {
		return res, httpx.E(409, "sweep_running", "A balances pass is already running; try again in a moment.")
	}
	defer s.bmu.Unlock()

	where := []string{"b.state = $1", "b.user_id IS NOT NULL"}
	args := []any{BalCredited}
	if opt.LegacyRole != "" {
		args = append(args, opt.LegacyRole)
		where = append(where, fmt.Sprintf("b.legacy_role = $%d", len(args)))
	}
	if len(opt.IDs) > 0 {
		args = append(args, opt.IDs)
		where = append(where, fmt.Sprintf("b.legacy_user_id = ANY($%d)", len(args)))
	}
	rows, err := s.st.Pool().Query(ctx, `
		SELECT b.legacy_user_id, b.user_id, b.coins, b.beans FROM legacy_balances b
		 WHERE `+strings.Join(where, " AND ")+` ORDER BY b.legacy_user_id LIMIT 2000`, args...)
	if err != nil {
		return res, fmt.Errorf("balances select: %w", err)
	}
	type row struct {
		legacyID, userID, coins, beans int64
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.legacyID, &x.userID, &x.coins, &x.beans)
		return x, err
	})
	if err != nil {
		return res, fmt.Errorf("balances collect: %w", err)
	}
	for _, it := range items {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		_, err := s.profile.Move(ctx, profile.EntryInput{
			UserID: it.userID, Kind: store.WalletAdjust,
			Coins: -max(it.coins, 0), Diamonds: -max(it.beans, 0),
			Ref: fmt.Sprintf("legacy:bal-rev:%d", it.legacyID), ActorID: actorID,
			Note: "Previous-app balance withdrawn",
		})
		if err != nil {
			var he *httpx.Error
			if errors.As(err, &he) && he.Code == "insufficient_funds" {
				s.setBalance(ctx, it.legacyID, BalCredited, "Cannot revert: part of it was already spent.", false)
			} else {
				s.setBalance(ctx, it.legacyID, BalCredited, "revert: "+err.Error(), false)
			}
			res.Errors++
			continue
		}
		s.setBalance(ctx, it.legacyID, BalReverted, "Reverted by an operator.", false)
		res.Reverted++
	}
	return res, nil
}

func (s *Service) setBalance(ctx context.Context, legacyID int64, state int16, note string, credited bool) {
	q := `UPDATE legacy_balances SET state = $2, note = $3, updated_at = now() WHERE legacy_user_id = $1`
	if credited {
		q = `UPDATE legacy_balances SET state = $2, note = $3, credited_at = now(), updated_at = now() WHERE legacy_user_id = $1`
	}
	if _, err := s.st.Pool().Exec(ctx, q, legacyID, state, clip(note, 300)); err != nil {
		slog.Warn("legacyroles: update balance", "legacy_user_id", legacyID, "err", err)
	}
}

// BalanceView is one row on the balances table.
type BalanceView struct {
	LegacyUserID int64      `json:"legacy_user_id"`
	Email        string     `json:"email"`
	FullName     string     `json:"full_name"`
	LegacyRole   string     `json:"legacy_role,omitempty"`
	Coins        int64      `json:"coins"`
	Beans        int64      `json:"beans"`
	UserID       int64      `json:"user_id,string,omitempty"`
	Username     string     `json:"username,omitempty"`
	UserEmail    string     `json:"user_email,omitempty"`
	NowCoins     int64      `json:"now_coins"`    // the account's current coins here
	NowDiamonds  int64      `json:"now_diamonds"` // and diamonds
	State        int16      `json:"state"`
	StateSlug    string     `json:"state_slug"`
	Excluded     bool       `json:"excluded"`
	Note         string     `json:"note"`
	CreditedAt   *time.Time `json:"credited_at,omitempty"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// BalanceFilter narrows the balances table.
type BalanceFilter struct {
	State      int16
	LegacyRole string // old role_type; "-" = people who held no role
	Query      string
	Before     int64 // keyset on legacy_user_id, descending
	Limit      int
}

// ListBalances pages old wallets newest-old-id first, with the matched
// account's current balance so an operator can see before and after.
func (s *Service) ListBalances(ctx context.Context, f BalanceFilter) ([]BalanceView, string, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	q := strings.ToLower(strings.TrimSpace(f.Query))
	role := strings.TrimSpace(f.LegacyRole)
	if role == "-" {
		role = "" // sentinel handled by $5 below
	}
	rows, err := s.st.Pool().Query(ctx, `
		SELECT b.legacy_user_id, b.email, b.full_name, b.legacy_role, b.coins, b.beans,
		       COALESCE(b.user_id, 0), COALESCE(u.username, ''), COALESCE(u.email::text, ''),
		       COALESCE(w.coins, 0), COALESCE(w.diamonds, 0),
		       b.state, b.excluded, b.note, b.credited_at, b.updated_at
		  FROM legacy_balances b
		  LEFT JOIN users u ON u.id = b.user_id
		  LEFT JOIN wallets w ON w.user_id = b.user_id
		 WHERE ($1 = 0 OR b.state = $1)
		   AND ($2 = '' OR lower(b.email) LIKE $2 || '%' OR lower(b.full_name) LIKE $2 || '%' OR b.legacy_user_id::text = $2)
		   AND ($3 = 0 OR b.legacy_user_id < $3)
		   AND ($5 = '' OR b.legacy_role = $5)
		   AND (NOT $6 OR b.legacy_role = '')
		 ORDER BY b.legacy_user_id DESC
		 LIMIT $4`, f.State, q, f.Before, f.Limit+1, role, strings.TrimSpace(f.LegacyRole) == "-")
	if err != nil {
		return nil, "", fmt.Errorf("balances list: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (BalanceView, error) {
		var v BalanceView
		err := r.Scan(&v.LegacyUserID, &v.Email, &v.FullName, &v.LegacyRole, &v.Coins, &v.Beans,
			&v.UserID, &v.Username, &v.UserEmail, &v.NowCoins, &v.NowDiamonds,
			&v.State, &v.Excluded, &v.Note, &v.CreditedAt, &v.UpdatedAt)
		v.StateSlug = BalanceStateSlug(v.State)
		return v, err
	})
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) > f.Limit {
		items = items[:f.Limit]
		next = fmt.Sprint(items[len(items)-1].LegacyUserID)
	}
	if items == nil {
		items = []BalanceView{}
	}
	return items, next, nil
}

// SkipBalance excludes one old wallet from crediting until RetryBalance.
func (s *Service) SkipBalance(ctx context.Context, legacyID int64) error {
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_balances SET state = $2, excluded = TRUE, note = 'Skipped by an operator.', updated_at = now()
		 WHERE legacy_user_id = $1 AND state <> $3`, legacyID, BalSkipped, BalCredited)
	if err != nil {
		return fmt.Errorf("skip balance: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.E(409, "balance_not_skippable", "No such row, or it is credited already — revert it instead.")
	}
	return nil
}

// RetryBalance puts a skipped wallet back in the queue. A reverted one stays
// reverted: its ledger ref is spent, and paying the same person twice from
// one backup is exactly what the ref prevents.
func (s *Service) RetryBalance(ctx context.Context, legacyID int64) error {
	tag, err := s.st.Pool().Exec(ctx, `
		UPDATE legacy_balances
		   SET state = CASE WHEN user_id IS NULL THEN $2 ELSE $3 END, excluded = FALSE, note = '', updated_at = now()
		 WHERE legacy_user_id = $1 AND state NOT IN ($4, $5)`, legacyID, BalWaitingUser, BalReady, BalCredited, BalReverted)
	if err != nil {
		return fmt.Errorf("retry balance: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return httpx.E(409, "balance_not_retryable", "No such row, or it was already credited or reverted.")
	}
	return nil
}
