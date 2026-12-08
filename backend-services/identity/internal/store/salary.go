package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Salary is a fixed diamond amount when a downline hits a simple bar:
// "in one team (e.g. Agency), X members (e.g. Hosts) received Y together".
// Roles are always picked from the existing list — never hardcoded.

type SalaryTier struct {
	ID        int64 `json:"id,string"`
	MinUnits  int   `json:"min_units"`
	MinActive int   `json:"min_active"`
	Amount    int64 `json:"amount"`
}

type SalaryProgram struct {
	ID              int64         `json:"id,string"`
	Label           string        `json:"label"`
	Enabled         bool          `json:"enabled"`
	RoleIDs         []int16       `json:"role_ids"`
	UnitRoleIDs     []int16       `json:"unit_role_ids"`
	MemberRoleIDs   []int16       `json:"member_role_ids"`
	UnitDepth       int16         `json:"unit_depth"`
	MemberDepth     int16         `json:"member_depth"`
	MinMembers      int           `json:"min_members"`
	MinDiamonds     int64         `json:"min_diamonds"`
	PeriodKind      string        `json:"period_kind"`
	Source          string        `json:"source"`
	ClaimRequired   bool          `json:"claim_required"`
	AutoClaimDay    int16         `json:"auto_claim_day"`
	ClaimExpiryDays int           `json:"claim_expiry_days"`
	ArchivedAt      *time.Time    `json:"archived_at,omitempty"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedAt       time.Time     `json:"updated_at"`
	Tiers           []SalaryTier  `json:"tiers"`
}

const salaryProgramCols = `id, label, enabled, role_ids, unit_role_ids, member_role_ids,
	unit_depth, member_depth, min_members, min_diamonds, period_kind, source,
	claim_required, auto_claim_day, claim_expiry_days, archived_at, created_at, updated_at`

func scanSalaryProgram(row pgx.Row) (SalaryProgram, error) {
	var p SalaryProgram
	err := row.Scan(&p.ID, &p.Label, &p.Enabled, &p.RoleIDs, &p.UnitRoleIDs, &p.MemberRoleIDs,
		&p.UnitDepth, &p.MemberDepth, &p.MinMembers, &p.MinDiamonds, &p.PeriodKind, &p.Source,
		&p.ClaimRequired, &p.AutoClaimDay, &p.ClaimExpiryDays, &p.ArchivedAt, &p.CreatedAt, &p.UpdatedAt)
	if noRows(err) {
		return SalaryProgram{}, ErrNotFound
	}
	return p, err
}

func (s *Store) ListSalaryPrograms(ctx context.Context, includeArchived bool) ([]SalaryProgram, error) {
	q := `SELECT ` + salaryProgramCols + ` FROM salary_programs`
	if !includeArchived {
		q += ` WHERE archived_at IS NULL`
	}
	q += ` ORDER BY created_at DESC LIMIT 200`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryProgram, 0, 8)
	for rows.Next() {
		p, err := scanSalaryProgram(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		tiers, err := s.salaryTiers(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Tiers = tiers
	}
	return out, nil
}

func (s *Store) GetSalaryProgram(ctx context.Context, id int64) (SalaryProgram, error) {
	p, err := scanSalaryProgram(s.pool.QueryRow(ctx,
		`SELECT `+salaryProgramCols+` FROM salary_programs WHERE id = $1`, id))
	if err != nil {
		return SalaryProgram{}, err
	}
	p.Tiers, err = s.salaryTiers(ctx, id)
	return p, err
}

func (s *Store) salaryTiers(ctx context.Context, programID int64) ([]SalaryTier, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, min_units, min_active, amount FROM salary_tiers
		 WHERE program_id = $1 ORDER BY amount, min_active, min_units`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryTier, 0, 4)
	for rows.Next() {
		var t SalaryTier
		if err := rows.Scan(&t.ID, &t.MinUnits, &t.MinActive, &t.Amount); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) CreateSalaryProgram(ctx context.Context, p SalaryProgram) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO salary_programs (id, label, enabled, role_ids, unit_role_ids, member_role_ids,
		   unit_depth, member_depth, min_members, min_diamonds, period_kind, source,
		   claim_required, auto_claim_day, claim_expiry_days)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		p.ID, p.Label, p.Enabled, commissionRoleIDs(p.RoleIDs), commissionRoleIDs(p.UnitRoleIDs),
		commissionRoleIDs(p.MemberRoleIDs), p.UnitDepth, p.MemberDepth, p.MinMembers, p.MinDiamonds,
		p.PeriodKind, commissionSource(p.Source), p.ClaimRequired, p.AutoClaimDay, p.ClaimExpiryDays,
	); err != nil {
		return err
	}
	if err := insertSalaryTiers(ctx, tx, p.ID, p.Tiers); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UpdateSalaryProgram(ctx context.Context, p SalaryProgram) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx,
		`UPDATE salary_programs SET label = $2, enabled = $3, role_ids = $4, unit_role_ids = $5,
		   member_role_ids = $6, unit_depth = $7, member_depth = $8, min_members = $9,
		   min_diamonds = $10, period_kind = $11, source = $12, claim_required = $13,
		   auto_claim_day = $14, claim_expiry_days = $15, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`,
		p.ID, p.Label, p.Enabled, commissionRoleIDs(p.RoleIDs), commissionRoleIDs(p.UnitRoleIDs),
		commissionRoleIDs(p.MemberRoleIDs), p.UnitDepth, p.MemberDepth, p.MinMembers, p.MinDiamonds,
		p.PeriodKind, commissionSource(p.Source), p.ClaimRequired, p.AutoClaimDay, p.ClaimExpiryDays,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM salary_tiers WHERE program_id = $1`, p.ID); err != nil {
		return err
	}
	if err := insertSalaryTiers(ctx, tx, p.ID, p.Tiers); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertSalaryTiers(ctx context.Context, db DB, programID int64, tiers []SalaryTier) error {
	for _, t := range tiers {
		if t.MinUnits < 0 {
			t.MinUnits = 0
		}
		if t.MinActive < 0 {
			t.MinActive = 0
		}
		if t.Amount < 0 {
			t.Amount = 0
		}
		if _, err := db.Exec(ctx,
			`INSERT INTO salary_tiers (id, program_id, min_units, min_active, amount)
			 VALUES ($1,$2,$3,$4,$5)`,
			t.ID, programID, t.MinUnits, t.MinActive, t.Amount,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ArchiveSalaryProgram(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE salary_programs SET archived_at = now(), enabled = FALSE, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SalaryUnitsCap bounds how many teams one earner can report.
const SalaryUnitsCap = 5000

// SalaryUnit is one team in the earner's downline for the running window:
// how many counted members sit in it, how many diamonds they received
// together, and whether that meets the program's X-hosts / Y-diamonds bar.
type SalaryUnit struct {
	UserID    int64  `json:"user_id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	Members   int64  `json:"members"`
	Diamonds  int64  `json:"diamonds"`
	Active    bool   `json:"active"`
}

// SalaryUnits lists the earner's teams and scores each one. unitRoleIDs
// empty = every downline seat is a team. memberRoleIDs empty = everyone
// inside the team counts. Diamonds are the members' received base over
// [fromDay, toDay] (the same rollups commission uses).
func (s *Store) SalaryUnits(ctx context.Context, userID int64, roleIDs, unitRoleIDs, memberRoleIDs []int16, unitDepth, memberDepth int16, fromDay, toDay, source string, minMembers int, minDiamonds int64) ([]SalaryUnit, error) {
	if unitDepth <= 0 {
		unitDepth = 1
	}
	if memberDepth < 0 {
		memberDepth = 0
	}
	args := []any{userID, roleIDs, unitDepth, memberDepth, fromDay, toDay}
	unitFilter := ""
	if len(unitRoleIDs) > 0 {
		args = append(args, unitRoleIDs)
		unitFilter = fmt.Sprintf(` AND m.role_id = ANY($%d)`, len(args))
	}
	memberFilter := ""
	if len(memberRoleIDs) > 0 {
		args = append(args, memberRoleIDs)
		memberFilter = fmt.Sprintf(` AND mem.role_id = ANY($%d)`, len(args))
	}
	base := salaryMemberBaseExpr(source)
	sql := `
		WITH am AS (
		    SELECT id FROM memberships
		     WHERE user_id = $1 AND status IN (2, 3) AND role_id = ANY($2)
		),
		units AS (
		    SELECT DISTINCT ON (m.user_id) m.id, m.user_id
		    FROM am
		    JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth BETWEEN 1 AND $3
		    JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		    WHERE TRUE` + unitFilter + `
		    ORDER BY m.user_id, m.id
		    LIMIT ` + strconv.Itoa(SalaryUnitsCap) + `
		),
		members AS (
		    SELECT DISTINCT u.user_id AS unit_user_id, mem.user_id AS member_id
		    FROM units u
		    JOIN membership_paths mp ON mp.ancestor_id = u.id AND mp.depth BETWEEN 0 AND $4
		    JOIN memberships mem ON mem.id = mp.descendant_id AND mem.status IN (2, 3)
		    WHERE TRUE` + memberFilter + `
		)
		SELECT u.user_id, usr.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
		       COUNT(DISTINCT m.member_id),
		       COALESCE(SUM(` + base + `), 0)
		FROM units u
		JOIN users usr ON usr.id = u.user_id
		LEFT JOIN profiles p ON p.user_id = u.user_id
		LEFT JOIN members m ON m.unit_user_id = u.user_id
		GROUP BY u.user_id, usr.username, p.full_name, p.avatar_url
		ORDER BY 6 DESC, u.user_id`
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryUnit, 0, 16)
	for rows.Next() {
		var u SalaryUnit
		if err := rows.Scan(&u.UserID, &u.Username, &u.FullName, &u.AvatarURL, &u.Members, &u.Diamonds); err != nil {
			return nil, err
		}
		u.Active = (minMembers <= 0 || u.Members >= int64(minMembers)) && u.Diamonds >= minDiamonds
		if minMembers <= 0 && minDiamonds <= 0 {
			u.Active = u.Members > 0 || u.Diamonds > 0
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// salaryMemberBaseExpr is one member's received amount over $5/$6 days.
func salaryMemberBaseExpr(source string) string {
	gifts := `COALESCE((SELECT sum(ud.diamonds) FROM gifting.user_daily ud
	            WHERE ud.user_id = m.member_id AND ud.direction = 1 AND ud.day >= $5::date AND ud.day <= $6::date), 0)`
	paid := `COALESCE((SELECT sum(pd.amount) FROM paid_contact_daily pd
	            WHERE pd.user_id = m.member_id AND pd.day >= $5::date AND pd.day <= $6::date), 0)`
	switch commissionSource(source) {
	case CommissionSourcePaidContact:
		return paid
	case CommissionSourceBoth:
		return gifts + ` + ` + paid
	default:
		return gifts
	}
}

type SalaryPeriod struct {
	ID          int64      `json:"id,string"`
	ProgramID   int64      `json:"program_id,string"`
	UserID      int64      `json:"user_id,string"`
	PeriodKey   string     `json:"period_key"`
	Label       string     `json:"label"`
	UnitCount   int        `json:"unit_count"`
	ActiveCount int        `json:"active_count"`
	Diamonds    int64      `json:"diamonds"`
	Amount      int64      `json:"amount"`
	Status      string     `json:"status"`
	FinalizedAt time.Time  `json:"finalized_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	ClaimedAt   *time.Time `json:"claimed_at,omitempty"`
	ClaimRef    string     `json:"claim_ref,omitempty"`
}

const salaryPeriodCols = `id, program_id, user_id, period_key, label, unit_count, active_count,
	diamonds, amount, status, finalized_at, expires_at, claimed_at, COALESCE(claim_ref, '')`

func scanSalaryPeriod(row pgx.Row) (SalaryPeriod, error) {
	var p SalaryPeriod
	err := row.Scan(&p.ID, &p.ProgramID, &p.UserID, &p.PeriodKey, &p.Label, &p.UnitCount, &p.ActiveCount,
		&p.Diamonds, &p.Amount, &p.Status, &p.FinalizedAt, &p.ExpiresAt, &p.ClaimedAt, &p.ClaimRef)
	if noRows(err) {
		return SalaryPeriod{}, ErrNotFound
	}
	return p, err
}

func (s *Store) InsertSalaryPeriod(ctx context.Context, db DB, p SalaryPeriod, units []SalaryUnit) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO salary_periods (id, program_id, user_id, period_key, label, unit_count,
		   active_count, diamonds, amount, status, expires_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT (program_id, user_id, period_key) DO NOTHING`,
		p.ID, p.ProgramID, p.UserID, p.PeriodKey, p.Label, p.UnitCount,
		p.ActiveCount, p.Diamonds, p.Amount, p.Status, p.ExpiresAt,
	)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	const cap = 1000
	n := len(units)
	if n > cap {
		n = cap
	}
	for _, u := range units[:n] {
		if _, err := db.Exec(ctx,
			`INSERT INTO salary_period_units (period_id, unit_user_id, members, diamonds, active)
			 VALUES ($1,$2,$3,$4,$5)`,
			p.ID, u.UserID, u.Members, u.Diamonds, u.Active,
		); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *Store) SalaryPeriodFinalized(ctx context.Context, programID int64, periodKey string) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM salary_finalized WHERE program_id = $1 AND period_key = $2`,
		programID, periodKey).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) MarkSalaryFinalized(ctx context.Context, programID int64, periodKey string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO salary_finalized (program_id, period_key) VALUES ($1, $2)
		 ON CONFLICT DO NOTHING`, programID, periodKey)
	return err
}

func (s *Store) ClaimableSalaryPeriods(ctx context.Context, db DB, userID int64, ids []int64, at time.Time) ([]SalaryPeriod, error) {
	args := []any{userID, at}
	sql := `SELECT ` + salaryPeriodCols + ` FROM salary_periods
	        WHERE user_id = $1 AND status = 'claimable'
	          AND (expires_at IS NULL OR expires_at > $2)`
	if len(ids) > 0 {
		args = append(args, ids)
		sql += ` AND id = ANY($3)`
	}
	sql += ` ORDER BY id FOR UPDATE`
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryPeriod, 0, 4)
	for rows.Next() {
		p, err := scanSalaryPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SetSalaryPeriodsClaimed(ctx context.Context, db DB, ids []int64, status, ref string, at time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE salary_periods SET status = $2, claim_ref = $3, claimed_at = $4
		 WHERE id = ANY($1) AND status = 'claimable'`, ids, status, ref, at)
	return tag.RowsAffected(), err
}

func (s *Store) ExpireSalaryPeriods(ctx context.Context, at time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE salary_periods SET status = 'expired'
		 WHERE id IN (
		   SELECT id FROM salary_periods
		   WHERE status = 'claimable' AND expires_at IS NOT NULL AND expires_at <= $1
		   LIMIT $2)`, at, limit)
	return tag.RowsAffected(), err
}

func (s *Store) AutoClaimSalaryPeriods(ctx context.Context, programID int64, afterID int64, limit int) ([]SalaryPeriod, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+salaryPeriodCols+` FROM salary_periods
		 WHERE program_id = $1 AND status = 'claimable' AND id > $2
		 ORDER BY id LIMIT $3`, programID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryPeriod, 0, limit)
	for rows.Next() {
		p, err := scanSalaryPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type SalaryPeriodQuery struct {
	UserID    int64
	ProgramID int64
	Status    string
	BeforeID  int64
	Limit     int
}

func (s *Store) ListSalaryPeriods(ctx context.Context, q SalaryPeriodQuery) ([]SalaryPeriod, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	sql := `SELECT ` + salaryPeriodCols + ` FROM salary_periods WHERE TRUE`
	args := []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		sql += cond + strconv.Itoa(len(args))
	}
	if q.UserID > 0 {
		add(` AND user_id = $`, q.UserID)
	}
	if q.ProgramID > 0 {
		add(` AND program_id = $`, q.ProgramID)
	}
	if q.Status != "" {
		add(` AND status = $`, q.Status)
	}
	if q.BeforeID > 0 {
		add(` AND id < $`, q.BeforeID)
	}
	sql += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args)+1)
	args = append(args, q.Limit)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryPeriod, 0, q.Limit)
	for rows.Next() {
		p, err := scanSalaryPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) SalaryPeriodUnits(ctx context.Context, periodID int64) ([]SalaryUnit, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT u.unit_user_id, usr.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
		        u.members, u.diamonds, u.active
		 FROM salary_period_units u
		 JOIN users usr ON usr.id = u.unit_user_id
		 LEFT JOIN profiles p ON p.user_id = u.unit_user_id
		 WHERE u.period_id = $1
		 ORDER BY u.diamonds DESC, u.unit_user_id`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SalaryUnit, 0, 16)
	for rows.Next() {
		var u SalaryUnit
		if err := rows.Scan(&u.UserID, &u.Username, &u.FullName, &u.AvatarURL, &u.Members, &u.Diamonds, &u.Active); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) SalaryClaimedTotal(ctx context.Context, userID int64) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(amount), 0) FROM salary_periods
		 WHERE user_id = $1 AND status IN ('claimed', 'paid')`, userID).Scan(&total)
	return total, err
}

func (s *Store) GetSalaryPeriod(ctx context.Context, id int64) (SalaryPeriod, error) {
	return scanSalaryPeriod(s.pool.QueryRow(ctx,
		`SELECT `+salaryPeriodCols+` FROM salary_periods WHERE id = $1`, id))
}
