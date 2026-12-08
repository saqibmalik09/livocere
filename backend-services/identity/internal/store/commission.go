package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Role commission: admin-configured programs pay users holding selected
// roles a tiered percentage of the gift diamonds their downline hosts
// receive each period. Finalized periods are immutable snapshots — program
// edits only shape periods that close later.

// CommissionTier is one rate band; bounds are inclusive, MaxDiamonds 0 = ∞.
type CommissionTier struct {
	ID          int64 `json:"id,string"`
	MinDiamonds int64 `json:"min_diamonds"`
	MaxDiamonds int64 `json:"max_diamonds"`
	RateBps     int   `json:"rate_bps"`
	// MinMembers is how many active downline members this level needs,
	// read only when the program's target is on. 0 = no member condition.
	MinMembers int `json:"min_members"`
}

// CommissionProgram is one labelled upline scheme.
type CommissionProgram struct {
	ID              int64   `json:"id,string"`
	Label           string  `json:"label"`
	Enabled         bool    `json:"enabled"`
	RoleIDs         []int16 `json:"role_ids"`
	CountedRoleIDs  []int16 `json:"counted_role_ids"`
	MaxDepth        int16   `json:"max_depth"`
	PeriodKind      string  `json:"period_kind"`
	ClaimRequired   bool    `json:"claim_required"`
	AutoClaimDay    int16   `json:"auto_claim_day"`
	ClaimExpiryDays int     `json:"claim_expiry_days"`
	// Source is what the downline's base is counted from: gifts (received
	// gift diamonds), paid_contact (paid chat & call earnings) or both.
	Source string `json:"source"`
	// RateBasis is how a percentage is picked: host = each member's own
	// diamonds (legacy); team = the earner's team total picks ONE rate for
	// every member (Agency: same % on every host).
	RateBasis string `json:"rate_basis"`
	// IncludeSelf counts sending that lands on the earner's own id
	// (Agency ID) alongside their downline.
	IncludeSelf bool `json:"include_self"`
	// PayoutKind is when money moves: period = when the level window
	// closes; daily = each live-time day at the current level rate.
	PayoutKind string `json:"payout_kind"`
	// LevelLock (team only) holds last window's level for the whole next
	// window. Missing the target drops the level next window, not mid-way.
	LevelLock bool `json:"level_lock"`
	// TargetEnabled turns on the active-team condition: a level is reached
	// only when the earner also has its tier's MinMembers active members.
	// Off (the default) ignores MinMembers entirely and costs no query.
	TargetEnabled bool `json:"target_enabled"`
	// TargetRoleIDs are the downline roles counted toward the target.
	// Empty = every downline role counts.
	TargetRoleIDs []int16 `json:"target_role_ids"`
	// TargetMinDiamonds is what a member must RECEIVE over the period to
	// count as active. 0 = every live member counts, for roles whose
	// activity is not judged by receiving.
	TargetMinDiamonds int64            `json:"target_min_diamonds"`
	ArchivedAt        *time.Time       `json:"archived_at,omitempty"`
	CreatedAt         time.Time        `json:"created_at"`
	UpdatedAt         time.Time        `json:"updated_at"`
	Tiers             []CommissionTier `json:"tiers"`
}

// Commission base sources.
const (
	CommissionSourceGifts       = "gifts"
	CommissionSourcePaidContact = "paid_contact"
	CommissionSourceBoth        = "both"
	CommissionRateHost          = "host"
	CommissionRateTeam          = "team"
	CommissionPayoutPeriod      = "period"
	CommissionPayoutDaily       = "daily"
)

const commissionProgramCols = `id, label, enabled, role_ids, counted_role_ids, max_depth, period_kind,
	claim_required, auto_claim_day, claim_expiry_days, source, rate_basis, include_self, payout_kind,
	level_lock, target_enabled, target_role_ids, target_min_diamonds, archived_at, created_at, updated_at`

func scanCommissionProgram(row pgx.Row) (CommissionProgram, error) {
	var p CommissionProgram
	err := row.Scan(&p.ID, &p.Label, &p.Enabled, &p.RoleIDs, &p.CountedRoleIDs, &p.MaxDepth, &p.PeriodKind,
		&p.ClaimRequired, &p.AutoClaimDay, &p.ClaimExpiryDays, &p.Source, &p.RateBasis, &p.IncludeSelf,
		&p.PayoutKind, &p.LevelLock, &p.TargetEnabled, &p.TargetRoleIDs, &p.TargetMinDiamonds,
		&p.ArchivedAt, &p.CreatedAt, &p.UpdatedAt)
	if noRows(err) {
		return CommissionProgram{}, ErrNotFound
	}
	return p, err
}

// ListCommissionPrograms returns programs with their tiers, newest first.
func (s *Store) ListCommissionPrograms(ctx context.Context, includeArchived bool) ([]CommissionProgram, error) {
	sql := `SELECT ` + commissionProgramCols + ` FROM commission_programs`
	if !includeArchived {
		sql += ` WHERE archived_at IS NULL`
	}
	sql += ` ORDER BY id DESC LIMIT 200`
	rows, err := s.pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionProgram, 0, 8)
	for rows.Next() {
		p, err := scanCommissionProgram(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].Tiers, err = s.commissionTiers(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// GetCommissionProgram loads one program with tiers.
func (s *Store) GetCommissionProgram(ctx context.Context, id int64) (CommissionProgram, error) {
	p, err := scanCommissionProgram(s.pool.QueryRow(ctx,
		`SELECT `+commissionProgramCols+` FROM commission_programs WHERE id = $1`, id))
	if err != nil {
		return CommissionProgram{}, err
	}
	p.Tiers, err = s.commissionTiers(ctx, id)
	return p, err
}

func (s *Store) commissionTiers(ctx context.Context, programID int64) ([]CommissionTier, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, min_diamonds, max_diamonds, rate_bps, min_members FROM commission_tiers
		 WHERE program_id = $1 ORDER BY min_diamonds`, programID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionTier, 0, 4)
	for rows.Next() {
		var t CommissionTier
		if err := rows.Scan(&t.ID, &t.MinDiamonds, &t.MaxDiamonds, &t.RateBps, &t.MinMembers); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateCommissionProgram inserts a program and its tiers in one transaction.
// Tier IDs must be pre-assigned by the caller.
func (s *Store) CreateCommissionProgram(ctx context.Context, p CommissionProgram) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO commission_programs (id, label, enabled, role_ids, counted_role_ids, max_depth,
		   period_kind, claim_required, auto_claim_day, claim_expiry_days, source,
		   rate_basis, include_self, payout_kind, level_lock,
		   target_enabled, target_role_ids, target_min_diamonds)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		p.ID, p.Label, p.Enabled, p.RoleIDs, p.CountedRoleIDs, p.MaxDepth,
		p.PeriodKind, p.ClaimRequired, p.AutoClaimDay, p.ClaimExpiryDays, commissionSource(p.Source),
		commissionRateBasis(p.RateBasis), p.IncludeSelf, commissionPayoutKind(p.PayoutKind), p.LevelLock,
		p.TargetEnabled, commissionRoleIDs(p.TargetRoleIDs), commissionTargetMin(p.TargetMinDiamonds),
	); err != nil {
		return err
	}
	if err := insertCommissionTiers(ctx, tx, p.ID, p.Tiers); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UpdateCommissionProgram rewrites the program row and replaces its tier
// table. Already-finalized periods are untouched by design.
func (s *Store) UpdateCommissionProgram(ctx context.Context, p CommissionProgram) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx,
		`UPDATE commission_programs SET label = $2, enabled = $3, role_ids = $4, counted_role_ids = $5,
		   max_depth = $6, period_kind = $7, claim_required = $8, auto_claim_day = $9,
		   claim_expiry_days = $10, source = $11, rate_basis = $12, include_self = $13,
		   payout_kind = $14, level_lock = $15, target_enabled = $16, target_role_ids = $17,
		   target_min_diamonds = $18, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`,
		p.ID, p.Label, p.Enabled, p.RoleIDs, p.CountedRoleIDs,
		p.MaxDepth, p.PeriodKind, p.ClaimRequired, p.AutoClaimDay, p.ClaimExpiryDays, commissionSource(p.Source),
		commissionRateBasis(p.RateBasis), p.IncludeSelf, commissionPayoutKind(p.PayoutKind), p.LevelLock,
		p.TargetEnabled, commissionRoleIDs(p.TargetRoleIDs), commissionTargetMin(p.TargetMinDiamonds),
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `DELETE FROM commission_tiers WHERE program_id = $1`, p.ID); err != nil {
		return err
	}
	if err := insertCommissionTiers(ctx, tx, p.ID, p.Tiers); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertCommissionTiers(ctx context.Context, db DB, programID int64, tiers []CommissionTier) error {
	for _, t := range tiers {
		if t.MinMembers < 0 {
			t.MinMembers = 0
		}
		if _, err := db.Exec(ctx,
			`INSERT INTO commission_tiers (id, program_id, min_diamonds, max_diamonds, rate_bps, min_members)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			t.ID, programID, t.MinDiamonds, t.MaxDiamonds, t.RateBps, t.MinMembers,
		); err != nil {
			return err
		}
	}
	return nil
}

// commissionRoleIDs keeps a role filter non-NULL: the columns are
// NOT NULL DEFAULT '{}' and an empty set means "every role".
func commissionRoleIDs(ids []int16) []int16 {
	if ids == nil {
		return []int16{}
	}
	return ids
}

func commissionTargetMin(n int64) int64 {
	if n < 0 {
		return 0
	}
	return n
}

// ArchiveCommissionProgram soft-deletes: the program stops being evaluated
// and shown, finalized history stays readable.
func (s *Store) ArchiveCommissionProgram(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE commission_programs SET archived_at = now(), enabled = FALSE, updated_at = now()
		 WHERE id = $1 AND archived_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListCommissionBeneficiaries pages the distinct users who earn a program:
// anyone holding any of the who-earns role ids as a live membership or as a
// non-default user_roles grant (same set UserCommissionRoleIDs uses). Keyset
// on user id, ascending. The default role is omitted from user_roles: every
// account has it, and it is not how organisation roles are held.
func (s *Store) ListCommissionBeneficiaries(ctx context.Context, roleIDs []int16, afterUserID int64, limit int) ([]int64, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM (
		    SELECT m.user_id FROM memberships m
		     WHERE m.role_id = ANY($1) AND m.status IN (2, 3)
		    UNION
		    SELECT ur.user_id FROM user_roles ur
		     WHERE ur.role_id = ANY($1) AND ur.role_id <> $4
		       AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 ) r WHERE user_id > $2
		 ORDER BY user_id LIMIT $3`, roleIDs, afterUserID, limit, DefaultRoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// UserCommissionRoleIDs returns the live role ids a user holds, for matching
// against program who-earns sets. Same sources the app uses to show that
// the account has a role: live memberships (active + suspended, as My Roles
// and public role titles) plus non-default user_roles (session grants).
func (s *Store) UserCommissionRoleIDs(ctx context.Context, userID int64) ([]int16, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT role_id FROM (
		    SELECT m.role_id FROM memberships m
		     WHERE m.user_id = $1 AND m.status IN (2, 3)
		    UNION
		    SELECT ur.role_id FROM user_roles ur
		     WHERE ur.user_id = $1 AND ur.role_id <> $2
		       AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 ) r`, userID, DefaultRoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int16, 0, 4)
	for rows.Next() {
		var id int16
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CommissionRoleIDsFor is UserCommissionRoleIDs for a page of users in one
// query (console live list).
func (s *Store) CommissionRoleIDsFor(ctx context.Context, userIDs []int64) (map[int64][]int16, error) {
	out := make(map[int64][]int16, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id, role_id FROM (
		    SELECT m.user_id, m.role_id FROM memberships m
		     WHERE m.user_id = ANY($1) AND m.status IN (2, 3)
		    UNION
		    SELECT ur.user_id, ur.role_id FROM user_roles ur
		     WHERE ur.user_id = ANY($1) AND ur.role_id <> $2
		       AND (ur.expires_at IS NULL OR ur.expires_at > now())
		 ) r`, userIDs, DefaultRoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var rid int16
		if err := rows.Scan(&uid, &rid); err != nil {
			return nil, err
		}
		out[uid] = append(out[uid], rid)
	}
	return out, rows.Err()
}

// CommissionDownlineCap bounds the member count a downline check reports;
// a larger tree reports the cap (shown as "at least").
const CommissionDownlineCap = 5000

// CommissionDownline is the tree shape behind a beneficiary with no counted
// downline: whether they hold a who-earns role as an organisation
// membership, and how many live members sit beneath it within depth.
type CommissionDownline struct {
	HasMembership bool
	Members       int64
}

// CommissionDownlineCheck reads the tree shape for one beneficiary. Only
// the program's who-earns roles anchor the tree: a user holding A, B and C
// with a program on C is checked under C alone.
func (s *Store) CommissionDownlineCheck(ctx context.Context, userID int64, roleIDs []int16, maxDepth int16) (CommissionDownline, error) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	var out CommissionDownline
	err := s.pool.QueryRow(ctx,
		`WITH am AS (
		    SELECT id FROM memberships
		     WHERE user_id = $1 AND status IN (2, 3) AND role_id = ANY($2)
		 ), dl AS (
		    SELECT DISTINCT m.user_id FROM am
		      JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth BETWEEN 1 AND $3
		      JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		     LIMIT $4
		 )
		 SELECT EXISTS (SELECT 1 FROM am), (SELECT count(*) FROM dl)`,
		userID, roleIDs, maxDepth, CommissionDownlineCap,
	).Scan(&out.HasMembership, &out.Members)
	return out, err
}

// CommissionActiveMembersCap bounds the active-team count. A target asking
// for more members than this is unreachable by design; the cap exists so one
// enormous tree cannot make the count unbounded.
const CommissionActiveMembersCap = 100_000

// CommissionActiveMembers counts the distinct downline members of one
// beneficiary that the program's active-team target recognises: live
// memberships at depth 1..maxDepth whose role is in targetRoleIDs (empty =
// every role) and whose received base over [fromDay, toDay] reaches
// minDiamonds. minDiamonds <= 0 counts every live member, for roles whose
// activity is not judged by receiving.
//
// The earner's own id is never counted: the target is about the team.
func (s *Store) CommissionActiveMembers(ctx context.Context, userID int64, roleIDs, targetRoleIDs []int16, maxDepth int16, fromDay, toDay, source string, minDiamonds int64) (int64, error) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	args := []any{userID, roleIDs, maxDepth, fromDay, toDay}
	where := commissionDownlineWhere(false, targetRoleIDs, len(args)+1)
	if len(targetRoleIDs) > 0 {
		args = append(args, targetRoleIDs)
	}
	if minDiamonds > 0 {
		args = append(args, minDiamonds)
		where += fmt.Sprintf(` AND (%s) >= $%d`, commissionBaseExpr(source), len(args))
	}
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM (
		    SELECT m.user_id
		    `+commissionDownlineFrom(false)+`
		    `+where+`
		     GROUP BY m.user_id
		     LIMIT `+strconv.Itoa(CommissionActiveMembersCap)+`
		 ) q`, args...).Scan(&n)
	return n, err
}

// CommissionHostTotalsCap is the per-beneficiary row cap of
// CommissionHostTotals.
const CommissionHostTotalsCap = 1000

// CommissionHostTotal is one downline member's received diamonds over a
// window, with identity for display.
type CommissionHostTotal struct {
	HostUserID int64  `json:"user_id,string"`
	Username   string `json:"username"`
	FullName   string `json:"full_name"`
	AvatarURL  string `json:"avatar_url,omitempty"`
	Diamonds   int64  `json:"diamonds"`
}

// CommissionHostTotals sums gifting.user_daily received diamonds per
// downline member of one beneficiary over [fromDay, toDay] (business-day
// labels, inclusive). countedRoleIDs empty = every downline role counts.
// includeSelf adds the earner's own id (Agency ID sending). Hosts with zero
// diamonds in the window are included so the app can show the full roster.
func (s *Store) CommissionHostTotals(ctx context.Context, userID int64, roleIDs, countedRoleIDs []int16, maxDepth int16, fromDay, toDay, source string, includeSelf bool) ([]CommissionHostTotal, error) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	args := []any{userID, roleIDs, maxDepth, fromDay, toDay}
	countedArg := 6
	if len(countedRoleIDs) > 0 {
		args = append(args, countedRoleIDs)
	}
	// The base is a scalar per downline member so adding a second source
	// never multiplies rows. includeSelf adds depth 0 (the earner's own id).
	sql := `SELECT m.user_id, u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
	           (` + commissionBaseExpr(source) + `) AS d
	        ` + commissionDownlineFrom(includeSelf) + `
	        JOIN users u ON u.id = m.user_id
	        LEFT JOIN profiles p ON p.user_id = m.user_id
	        ` + commissionDownlineWhere(includeSelf, countedRoleIDs, countedArg) + `
	        GROUP BY m.user_id, u.username, p.full_name, p.avatar_url
	         ORDER BY d DESC, m.user_id LIMIT ` + strconv.Itoa(CommissionHostTotalsCap)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionHostTotal, 0, 16)
	for rows.Next() {
		var h CommissionHostTotal
		if err := rows.Scan(&h.HostUserID, &h.Username, &h.FullName, &h.AvatarURL, &h.Diamonds); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// commissionSource normalises a program source (empty = gifts, the
// pre-paid-contact behaviour).
func commissionSource(s string) string {
	switch s {
	case CommissionSourcePaidContact, CommissionSourceBoth:
		return s
	}
	return CommissionSourceGifts
}

func commissionRateBasis(s string) string {
	if s == CommissionRateTeam {
		return s
	}
	return CommissionRateHost
}

func commissionPayoutKind(s string) string {
	if s == CommissionPayoutDaily {
		return s
	}
	return CommissionPayoutPeriod
}

// commissionDownlineFrom yields downline memberships `m` of beneficiary $1
// ($2 who-earns roles, $3 max depth). includeSelf adds depth 0 (own id).
func commissionDownlineFrom(includeSelf bool) string {
	minDepth := 1
	if includeSelf {
		minDepth = 0
	}
	return fmt.Sprintf(`FROM memberships am
	        JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth BETWEEN %d AND $3
	        JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)`, minDepth)
}

func commissionDownlineWhere(includeSelf bool, countedRoleIDs []int16, countedArg int) string {
	sql := `WHERE am.user_id = $1 AND am.status IN (2, 3) AND am.role_id = ANY($2)`
	if len(countedRoleIDs) == 0 {
		return sql
	}
	if includeSelf {
		return sql + fmt.Sprintf(` AND (tp.depth = 0 OR m.role_id = ANY($%d))`, countedArg)
	}
	return sql + fmt.Sprintf(` AND m.role_id = ANY($%d)`, countedArg)
}

// commissionBaseExpr is the per-member base for one source, as a scalar over
// the surrounding query's `m` (memberships) row and $4/$5 day bounds.
func commissionBaseExpr(source string) string {
	gifts := `COALESCE((SELECT sum(ud.diamonds) FROM gifting.user_daily ud
	            WHERE ud.user_id = m.user_id AND ud.direction = 1 AND ud.day >= $4::date AND ud.day <= $5::date), 0)`
	paid := `COALESCE((SELECT sum(pd.amount) FROM paid_contact_daily pd
	            WHERE pd.user_id = m.user_id AND pd.day >= $4::date AND pd.day <= $5::date), 0)`
	switch commissionSource(source) {
	case CommissionSourcePaidContact:
		return paid
	case CommissionSourceBoth:
		return gifts + ` + ` + paid
	default:
		return gifts
	}
}

// CommissionDailyBase sums the beneficiary's downline received diamonds per
// business day over [fromDay, toDay] — the series behind daily/weekly/monthly
// history charts.
type CommissionDayTotal struct {
	Day      string `json:"day"`
	Diamonds int64  `json:"diamonds"`
}

func (s *Store) CommissionDailyBase(ctx context.Context, userID int64, roleIDs, countedRoleIDs []int16, maxDepth int16, fromDay, toDay, source string, includeSelf bool) ([]CommissionDayTotal, error) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	args := []any{userID, roleIDs, maxDepth, fromDay, toDay}
	countedArg := 6
	if len(countedRoleIDs) > 0 {
		args = append(args, countedRoleIDs)
	}
	downline := `SELECT m.user_id ` + commissionDownlineFrom(includeSelf) + ` ` + commissionDownlineWhere(includeSelf, countedRoleIDs, countedArg)
	gifts := `SELECT ud.day AS day, ud.diamonds AS v FROM gifting.user_daily ud
	          WHERE ud.user_id IN (SELECT user_id FROM dl) AND ud.direction = 1 AND ud.day >= $4::date AND ud.day <= $5::date`
	paid := `SELECT pd.day AS day, pd.amount AS v FROM paid_contact_daily pd
	         WHERE pd.user_id IN (SELECT user_id FROM dl) AND pd.day >= $4::date AND pd.day <= $5::date`
	var union string
	switch commissionSource(source) {
	case CommissionSourcePaidContact:
		union = paid
	case CommissionSourceBoth:
		union = gifts + ` UNION ALL ` + paid
	default:
		union = gifts
	}
	sql := `WITH dl AS (` + downline + `)
	        SELECT to_char(t.day, 'YYYY-MM-DD'), COALESCE(sum(t.v), 0)
	        FROM (` + union + `) t GROUP BY t.day ORDER BY t.day`
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionDayTotal, 0, 31)
	for rows.Next() {
		var d CommissionDayTotal
		if err := rows.Scan(&d.Day, &d.Diamonds); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// CommissionPeriod is one finalized snapshot for one beneficiary.
type CommissionPeriod struct {
	ID                 int64      `json:"id,string"`
	ProgramID          int64      `json:"program_id,string"`
	UserID             int64      `json:"user_id,string"`
	PeriodKey          string     `json:"period_key"`
	Label              string     `json:"label"`
	BaseDiamonds       int64      `json:"base_diamonds"`
	CommissionDiamonds int64      `json:"commission_diamonds"`
	HostCount          int        `json:"host_count"`
	Status             string     `json:"status"`
	FinalizedAt        time.Time  `json:"finalized_at"`
	ExpiresAt          *time.Time `json:"expires_at,omitempty"`
	ClaimedAt          *time.Time `json:"claimed_at,omitempty"`
	ClaimRef           string     `json:"claim_ref,omitempty"`
}

const commissionPeriodCols = `id, program_id, user_id, period_key, label, base_diamonds,
	commission_diamonds, host_count, status, finalized_at, expires_at, claimed_at, COALESCE(claim_ref, '')`

func scanCommissionPeriod(row pgx.Row) (CommissionPeriod, error) {
	var p CommissionPeriod
	err := row.Scan(&p.ID, &p.ProgramID, &p.UserID, &p.PeriodKey, &p.Label, &p.BaseDiamonds,
		&p.CommissionDiamonds, &p.HostCount, &p.Status, &p.FinalizedAt, &p.ExpiresAt, &p.ClaimedAt, &p.ClaimRef)
	if noRows(err) {
		return CommissionPeriod{}, ErrNotFound
	}
	return p, err
}

// CommissionPeriodHost is one row of a finalized period's breakdown.
type CommissionPeriodHost struct {
	HostUserID         int64  `json:"user_id,string"`
	Diamonds           int64  `json:"diamonds"`
	RateBps            int    `json:"rate_bps"`
	CommissionDiamonds int64  `json:"commission_diamonds"`
	Username           string `json:"username"`
	FullName           string `json:"full_name"`
	AvatarURL          string `json:"avatar_url,omitempty"`
}

// InsertCommissionPeriod writes one finalized period and its host breakdown
// in the caller's transaction. A re-run of the same (program, user, period)
// inserts nothing and reports inserted=false — snapshots are never rewritten.
func (s *Store) InsertCommissionPeriod(ctx context.Context, db DB, p CommissionPeriod, hosts []CommissionPeriodHost) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO commission_periods (id, program_id, user_id, period_key, label, base_diamonds,
		   commission_diamonds, host_count, status, expires_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		 ON CONFLICT (program_id, user_id, period_key) DO NOTHING`,
		p.ID, p.ProgramID, p.UserID, p.PeriodKey, p.Label, p.BaseDiamonds,
		p.CommissionDiamonds, p.HostCount, p.Status, p.ExpiresAt,
	)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	for _, h := range hosts {
		if _, err := db.Exec(ctx,
			`INSERT INTO commission_period_hosts (period_id, host_user_id, diamonds, rate_bps, commission_diamonds)
			 VALUES ($1, $2, $3, $4, $5)`,
			p.ID, h.HostUserID, h.Diamonds, h.RateBps, h.CommissionDiamonds,
		); err != nil {
			return false, err
		}
	}
	return true, nil
}

// CommissionPeriodFinalized reports whether the finalizer already completed
// this (program, period); MarkCommissionFinalized records completion.
func (s *Store) CommissionPeriodFinalized(ctx context.Context, programID int64, periodKey string) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM commission_finalized WHERE program_id = $1 AND period_key = $2`,
		programID, periodKey).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) MarkCommissionFinalized(ctx context.Context, programID int64, periodKey string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO commission_finalized (program_id, period_key) VALUES ($1, $2)
		 ON CONFLICT DO NOTHING`, programID, periodKey)
	return err
}

// ClaimableCommissionPeriods locks the user's open claimables FOR UPDATE in
// the caller's transaction. ids narrows to specific periods (nil = all);
// expired-but-unswept rows are excluded by the expires_at guard.
func (s *Store) ClaimableCommissionPeriods(ctx context.Context, db DB, userID int64, ids []int64, at time.Time) ([]CommissionPeriod, error) {
	args := []any{userID, at}
	sql := `SELECT ` + commissionPeriodCols + ` FROM commission_periods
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
	out := make([]CommissionPeriod, 0, 4)
	for rows.Next() {
		p, err := scanCommissionPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetCommissionPeriodsClaimed flips locked rows to claimed/paid with the
// wallet ref that moved the diamonds.
func (s *Store) SetCommissionPeriodsClaimed(ctx context.Context, db DB, ids []int64, status, ref string, at time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE commission_periods SET status = $2, claim_ref = $3, claimed_at = $4
		 WHERE id = ANY($1) AND status = 'claimable'`, ids, status, ref, at)
	return tag.RowsAffected(), err
}

// ExpireCommissionPeriods sweeps lapsed claimables, bounded per call.
func (s *Store) ExpireCommissionPeriods(ctx context.Context, at time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE commission_periods SET status = 'expired'
		 WHERE id IN (
		   SELECT id FROM commission_periods
		   WHERE status = 'claimable' AND expires_at IS NOT NULL AND expires_at <= $1
		   LIMIT $2)`, at, limit)
	return tag.RowsAffected(), err
}

// AutoClaimCommissionPeriods pages claimables of one program for the
// auto-claim worker (keyset on period id).
func (s *Store) AutoClaimCommissionPeriods(ctx context.Context, programID int64, afterID int64, limit int) ([]CommissionPeriod, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+commissionPeriodCols+` FROM commission_periods
		 WHERE program_id = $1 AND status = 'claimable' AND id > $2
		 ORDER BY id LIMIT $3`, programID, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionPeriod, 0, limit)
	for rows.Next() {
		p, err := scanCommissionPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CommissionPeriodQuery pages periods for user history and the console.
type CommissionPeriodQuery struct {
	UserID    int64 // 0 = any (console)
	ProgramID int64 // 0 = any
	Status    string
	BeforeID  int64
	Limit     int
}

func (s *Store) ListCommissionPeriods(ctx context.Context, q CommissionPeriodQuery) ([]CommissionPeriod, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	sql := `SELECT ` + commissionPeriodCols + ` FROM commission_periods WHERE TRUE`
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
	args = append(args, q.Limit)
	sql += ` ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionPeriod, 0, q.Limit)
	for rows.Next() {
		p, err := scanCommissionPeriod(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// GetCommissionPeriod loads one period (owner checks are the caller's).
func (s *Store) GetCommissionPeriod(ctx context.Context, id int64) (CommissionPeriod, error) {
	return scanCommissionPeriod(s.pool.QueryRow(ctx,
		`SELECT `+commissionPeriodCols+` FROM commission_periods WHERE id = $1`, id))
}

// CommissionPeriodHosts returns a finalized period's breakdown with identity.
func (s *Store) CommissionPeriodHosts(ctx context.Context, periodID int64) ([]CommissionPeriodHost, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT h.host_user_id, h.diamonds, h.rate_bps, h.commission_diamonds,
		        u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, '')
		 FROM commission_period_hosts h
		 JOIN users u ON u.id = h.host_user_id
		 LEFT JOIN profiles p ON p.user_id = h.host_user_id
		 WHERE h.period_id = $1
		 ORDER BY h.commission_diamonds DESC, h.host_user_id`, periodID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommissionPeriodHost, 0, 16)
	for rows.Next() {
		var h CommissionPeriodHost
		if err := rows.Scan(&h.HostUserID, &h.Diamonds, &h.RateBps, &h.CommissionDiamonds,
			&h.Username, &h.FullName, &h.AvatarURL); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// WalletRefExists reports whether a ledger entry with this idempotency ref
// was ever committed (claim-retry detection).
func (s *Store) WalletRefExists(ctx context.Context, ref string) (bool, error) {
	var one int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM wallet_entries WHERE ref = $1`, ref).Scan(&one)
	if noRows(err) {
		return false, nil
	}
	return err == nil, err
}

// CommissionClaimedTotal is the user's lifetime claimed/paid commission.
func (s *Store) CommissionClaimedTotal(ctx context.Context, userID int64) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx,
		`SELECT COALESCE(sum(commission_diamonds), 0) FROM commission_periods
		 WHERE user_id = $1 AND status IN ('claimed', 'paid')`, userID).Scan(&total)
	return total, err
}

// CommissionHolding is the level locked onto one beneficiary for one
// level-window (the period_key of that window, not a daily payout key).
type CommissionHolding struct {
	ProgramID          int64  `json:"program_id,string"`
	UserID             int64  `json:"user_id,string"`
	PeriodKey          string `json:"period_key"`
	LevelNo            int    `json:"level_no"`
	RateBps            int    `json:"rate_bps"`
	QualifyingDiamonds int64  `json:"qualifying_diamonds"`
}

func scanCommissionHolding(row pgx.Row) (CommissionHolding, error) {
	var h CommissionHolding
	err := row.Scan(&h.ProgramID, &h.UserID, &h.PeriodKey, &h.LevelNo, &h.RateBps, &h.QualifyingDiamonds)
	if noRows(err) {
		return CommissionHolding{}, ErrNotFound
	}
	return h, err
}

const commissionHoldingCols = `program_id, user_id, period_key, level_no, rate_bps, qualifying_diamonds`

// GetCommissionHolding loads the lock for one window. ErrNotFound = none.
func (s *Store) GetCommissionHolding(ctx context.Context, programID, userID int64, periodKey string) (CommissionHolding, error) {
	return scanCommissionHolding(s.pool.QueryRow(ctx,
		`SELECT `+commissionHoldingCols+` FROM commission_holdings
		 WHERE program_id = $1 AND user_id = $2 AND period_key = $3`,
		programID, userID, periodKey))
}

// LatestCommissionHolding is the most recently written lock for this
// earner — used to carry last window's rate into the next one until that
// window's own row is written at close.
func (s *Store) LatestCommissionHolding(ctx context.Context, programID, userID int64) (CommissionHolding, error) {
	return scanCommissionHolding(s.pool.QueryRow(ctx,
		`SELECT `+commissionHoldingCols+` FROM commission_holdings
		 WHERE program_id = $1 AND user_id = $2
		 ORDER BY updated_at DESC LIMIT 1`, programID, userID))
}

// UpsertCommissionHolding writes the lock for one window. Re-runs of the
// closer replace the row with the same numbers (idempotent).
func (s *Store) UpsertCommissionHolding(ctx context.Context, h CommissionHolding) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO commission_holdings (program_id, user_id, period_key, level_no, rate_bps, qualifying_diamonds, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now())
		 ON CONFLICT (program_id, user_id, period_key) DO UPDATE SET
		   level_no = EXCLUDED.level_no, rate_bps = EXCLUDED.rate_bps,
		   qualifying_diamonds = EXCLUDED.qualifying_diamonds, updated_at = now()`,
		h.ProgramID, h.UserID, h.PeriodKey, h.LevelNo, h.RateBps, h.QualifyingDiamonds)
	return err
}
