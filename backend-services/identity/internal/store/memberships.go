package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Membership lifecycle. Independent from users.state and roles.status.
const (
	MembershipActive    int16 = 2
	MembershipSuspended int16 = 3
	MembershipRevoked   int16 = 4
	MembershipBlocked   int16 = 5
)

// Membership is one person holding one role at one place in the tree.
type Membership struct {
	ID          int64      `json:"id,string"`
	Code        string     `json:"code"`
	UserID      int64      `json:"user_id,string"`
	RoleID      int16      `json:"role_id"`
	ParentID    int64      `json:"parent_id,string,omitempty"`
	RootID      int64      `json:"root_id,string"`
	Depth       int16      `json:"depth"`
	ScopeType   int16      `json:"scope_type"`
	ScopeID     int64      `json:"scope_id,string"`
	Status      int16      `json:"status"`
	RequestID   int64      `json:"request_id,string,omitempty"`
	ApprovedBy  int64      `json:"approved_by,string,omitempty"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	EndedReason string     `json:"ended_reason,omitempty"`
	// ReferralCodeID is the upline's code this member joined with (0 = placed
	// directly, no code).
	ReferralCodeID int64     `json:"referral_code_id,string,omitempty"`
	Version        int       `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// MembershipRow is a membership joined to the person, for lists.
type MembershipRow struct {
	Membership
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	UserState int16  `json:"user_state"`
	// ReferralCode is this member's own code (others join under them with it).
	ReferralCode string `json:"referral_code,omitempty"`
	// JoinedCode is the upline's code this member joined with.
	JoinedCode string `json:"joined_code,omitempty"`
	// TreeDepth is the distance from the queried ancestor (downline lists).
	TreeDepth int16 `json:"tree_depth,omitempty"`
	// DirectChildren is the live count directly under this membership.
	DirectChildren int64 `json:"direct_children"`
}

const membershipCols = `m.id, m.code, m.user_id, m.role_id, COALESCE(m.parent_id, 0), m.root_id, m.depth,
	m.scope_type, m.scope_id, m.status, COALESCE(m.request_id, 0), COALESCE(m.approved_by, 0), m.approved_at,
	m.ended_at, m.ended_reason, COALESCE(m.referral_code_id, 0), m.version, m.created_at, m.updated_at`

const membershipColsBare = `id, code, user_id, role_id, COALESCE(parent_id, 0), root_id, depth,
	scope_type, scope_id, status, COALESCE(request_id, 0), COALESCE(approved_by, 0), approved_at,
	ended_at, ended_reason, COALESCE(referral_code_id, 0), version, created_at, updated_at`

func scanMembership(row pgx.Row) (Membership, error) {
	var m Membership
	err := row.Scan(&m.ID, &m.Code, &m.UserID, &m.RoleID, &m.ParentID, &m.RootID, &m.Depth,
		&m.ScopeType, &m.ScopeID, &m.Status, &m.RequestID, &m.ApprovedBy, &m.ApprovedAt,
		&m.EndedAt, &m.EndedReason, &m.ReferralCodeID, &m.Version, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Membership{}, ErrNotFound
	}
	return m, err
}

const membershipRowCols = membershipCols + `,
	u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''), u.state, COALESCE(rc.code, ''), COALESCE(jc.code, ''),
	(SELECT count(*) FROM memberships c WHERE c.parent_id = m.id AND c.status IN (2, 3))`

const membershipRowJoins = ` FROM memberships m
	JOIN users u ON u.id = m.user_id
	LEFT JOIN profiles p ON p.user_id = m.user_id
	LEFT JOIN referral_codes rc ON rc.membership_id = m.id
	LEFT JOIN referral_codes jc ON jc.id = m.referral_code_id`

func scanMembershipRow(rows pgx.Rows, withTreeDepth bool) (MembershipRow, error) {
	var r MembershipRow
	dest := []any{&r.ID, &r.Code, &r.UserID, &r.RoleID, &r.ParentID, &r.RootID, &r.Depth,
		&r.ScopeType, &r.ScopeID, &r.Status, &r.RequestID, &r.ApprovedBy, &r.ApprovedAt,
		&r.EndedAt, &r.EndedReason, &r.ReferralCodeID, &r.Version, &r.CreatedAt, &r.UpdatedAt,
		&r.Username, &r.FullName, &r.AvatarURL, &r.UserState, &r.ReferralCode, &r.JoinedCode, &r.DirectChildren}
	if withTreeDepth {
		dest = append(dest, &r.TreeDepth)
	}
	return r, rows.Scan(dest...)
}

// GetMembership loads one membership by id.
func (s *Store) GetMembership(ctx context.Context, id int64) (Membership, error) {
	return scanMembership(s.pool.QueryRow(ctx, `SELECT `+membershipCols+` FROM memberships m WHERE m.id = $1`, id))
}

// GetMembershipRow loads one membership with the person attached.
func (s *Store) GetMembershipRow(ctx context.Context, id int64) (MembershipRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+membershipRowCols+membershipRowJoins+` WHERE m.id = $1`, id)
	if err != nil {
		return MembershipRow{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return MembershipRow{}, err
		}
		return MembershipRow{}, ErrNotFound
	}
	return scanMembershipRow(rows, false)
}

// GetMembershipByCode resolves the human-readable code.
func (s *Store) GetMembershipByCode(ctx context.Context, code string) (Membership, error) {
	return scanMembership(s.pool.QueryRow(ctx, `SELECT `+membershipCols+` FROM memberships m WHERE m.code = $1`, strings.ToUpper(strings.TrimSpace(code))))
}

// LiveMembership finds the active/suspended membership of a user in a role+scope.
func (s *Store) LiveMembership(ctx context.Context, userID int64, roleID, scopeType int16, scopeID int64) (Membership, error) {
	return scanMembership(s.pool.QueryRow(ctx,
		`SELECT `+membershipCols+` FROM memberships m
		 WHERE m.user_id = $1 AND m.role_id = $2 AND m.scope_type = $3 AND m.scope_id = $4 AND m.status IN (2, 3)`,
		userID, roleID, scopeType, scopeID))
}

// BlockedMembership reports whether the user is blocked from a role (any tree).
func (s *Store) BlockedMembership(ctx context.Context, userID int64, roleID int16) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM memberships WHERE user_id = $1 AND role_id = $2 AND status = $3 LIMIT 1`,
		userID, roleID, MembershipBlocked).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// GetMembershipRows loads several nodes (with person + role + codes) in one
// query, for embedding uplines without an N+1.
func (s *Store) GetMembershipRows(ctx context.Context, ids []int64) ([]MembershipRow, error) {
	if len(ids) == 0 {
		return []MembershipRow{}, nil
	}
	if len(ids) > 100 {
		ids = ids[:100]
	}
	rows, err := s.pool.Query(ctx, `SELECT `+membershipRowCols+membershipRowJoins+` WHERE m.id = ANY($1::bigint[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MembershipRow, 0, len(ids))
	for rows.Next() {
		r, err := scanMembershipRow(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListUserMemberships returns every membership a person has (live and ended),
// newest first, bounded.
func (s *Store) ListUserMemberships(ctx context.Context, userID int64, liveOnly bool) ([]MembershipRow, error) {
	q := `SELECT ` + membershipRowCols + membershipRowJoins + ` WHERE m.user_id = $1`
	if liveOnly {
		q += ` AND m.status IN (2, 3)`
	}
	q += ` ORDER BY m.status, m.id DESC LIMIT 100`
	rows, err := s.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MembershipRow, 0, 4)
	for rows.Next() {
		r, err := scanMembershipRow(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UserLiveRoleTitles is the public role names a person currently holds
// (active or suspended). Newest membership first, duplicates dropped,
// bounded so a profile card never ships an unbounded list.
func (s *Store) UserLiveRoleTitles(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.title
		FROM memberships m
		JOIN roles r ON r.id = m.role_id
		WHERE m.user_id = $1 AND m.status IN (2, 3) AND r.title <> ''
		ORDER BY m.id DESC
		LIMIT 24`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0, 4)
	seen := make(map[string]struct{}, 4)
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		if _, ok := seen[title]; ok {
			continue
		}
		seen[title] = struct{}{}
		out = append(out, title)
	}
	return out, rows.Err()
}

// CreateMembershipInput is the approved placement of a person in a role.
type CreateMembershipInput struct {
	ID         int64
	UserID     int64
	RoleID     int16
	ParentID   int64 // 0 = top level
	ScopeType  int16
	ScopeID    int64
	RequestID  int64
	ApprovedBy int64
	// ReferralCodeID is the upline's code used to join (0 = none).
	ReferralCodeID int64
}

// CreateMembershipTx inserts the membership and its closure rows (self +
// every ancestor of the parent) in the caller's transaction. Parent must be
// live: a suspended or revoked node cannot receive new children.
func (s *Store) CreateMembershipTx(ctx context.Context, tx pgx.Tx, in CreateMembershipInput) (Membership, error) {
	var parentRoot, parentDepth = in.ID, int16(-1)
	if in.ParentID != 0 {
		var status int16
		err := tx.QueryRow(ctx,
			`SELECT root_id, depth, status FROM memberships WHERE id = $1 FOR SHARE`, in.ParentID,
		).Scan(&parentRoot, &parentDepth, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return Membership{}, ErrNotFound
		}
		if err != nil {
			return Membership{}, err
		}
		if status != MembershipActive {
			return Membership{}, ErrParentNotActive
		}
	}
	scopeType := in.ScopeType
	if scopeType == 0 {
		scopeType = ScopeGlobal
	}
	var parent *int64
	if in.ParentID != 0 {
		parent = &in.ParentID
	}
	var m Membership
	err := tx.QueryRow(ctx,
		`INSERT INTO memberships (id, code, user_id, role_id, parent_id, root_id, depth, scope_type, scope_id, status,
		                          request_id, approved_by, approved_at, referral_code_id)
		 VALUES ($1, 'MBR-' || lpad(nextval('membership_code_seq')::text, 7, '0'), $2, $3, $4, $5, $6, $7, $8, $9,
		         NULLIF($10::bigint, 0), NULLIF($11::bigint, 0), now(), NULLIF($12::bigint, 0))
		 RETURNING `+membershipColsBare,
		in.ID, in.UserID, in.RoleID, parent, parentRoot, parentDepth+1, scopeType, in.ScopeID, MembershipActive,
		in.RequestID, in.ApprovedBy, in.ReferralCodeID,
	).Scan(&m.ID, &m.Code, &m.UserID, &m.RoleID, &m.ParentID, &m.RootID, &m.Depth,
		&m.ScopeType, &m.ScopeID, &m.Status, &m.RequestID, &m.ApprovedBy, &m.ApprovedAt,
		&m.EndedAt, &m.EndedReason, &m.ReferralCodeID, &m.Version, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return Membership{}, err
	}
	// Self row, then one row per ancestor of the parent (their depth + 1).
	if _, err := tx.Exec(ctx,
		`INSERT INTO membership_paths (ancestor_id, descendant_id, depth) VALUES ($1, $1, 0)`, m.ID); err != nil {
		return Membership{}, err
	}
	if in.ParentID != 0 {
		if _, err := tx.Exec(ctx,
			`INSERT INTO membership_paths (ancestor_id, descendant_id, depth)
			 SELECT p.ancestor_id, $1, p.depth + 1 FROM membership_paths p WHERE p.descendant_id = $2`,
			m.ID, in.ParentID); err != nil {
			return Membership{}, err
		}
	}
	// The account just gained a role: wake its reward evaluation so
	// USER_ROLE campaign messages follow immediately (same tx as the grant).
	if err := MarkRewardDirty(ctx, tx, m.UserID, RewardDirtyRole, RewardRoleDebounce); err != nil {
		return Membership{}, err
	}
	return m, nil
}

// ErrParentNotActive is returned when placing a member under a node that is
// not active.
var ErrParentNotActive = errors.New("store: parent membership is not active")

// SetMembershipStatusTx moves a membership between live states or ends it.
// Optimistic: fails with ErrNotFound if the row changed underneath.
func (s *Store) SetMembershipStatusTx(ctx context.Context, tx pgx.Tx, id int64, from []int16, to int16, reason string) (Membership, error) {
	ended := to == MembershipRevoked || to == MembershipBlocked
	row := tx.QueryRow(ctx,
		`UPDATE memberships m SET status = $2, version = version + 1, updated_at = now(),
		        ended_at = CASE WHEN $3 THEN now() ELSE NULL END,
		        ended_reason = CASE WHEN $3 THEN $4 ELSE '' END
		 WHERE m.id = $1 AND m.status = ANY($5)
		 RETURNING `+membershipCols,
		id, to, ended, reason, from)
	m, err := scanMembership(row)
	if err != nil {
		return m, err
	}
	// Any status move can gain or lose the role slug (active ↔ suspended /
	// revoked / blocked): wake the account's reward evaluation in the same tx.
	if err := MarkRewardDirty(ctx, tx, m.UserID, RewardDirtyRole, RewardRoleDebounce); err != nil {
		return Membership{}, err
	}
	return m, nil
}

// SetMembershipStatus is the single-statement form.
func (s *Store) SetMembershipStatus(ctx context.Context, id int64, from []int16, to int16, reason string) (Membership, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Membership{}, err
	}
	defer tx.Rollback(ctx)
	m, err := s.SetMembershipStatusTx(ctx, tx, id, from, to, reason)
	if err != nil {
		return Membership{}, err
	}
	return m, tx.Commit(ctx)
}

// SubtreeSize counts live + ended nodes strictly below a membership.
func (s *Store) SubtreeSize(ctx context.Context, id int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM membership_paths WHERE ancestor_id = $1 AND depth > 0`, id).Scan(&n)
	return n, err
}

// IsAncestor reports whether a is an ancestor of (or equal to) d within maxDepth
// hops. maxDepth 0 = self only, 1 = direct child, large = whole subtree.
func (s *Store) IsAncestor(ctx context.Context, ancestorIDs []int64, descendantID int64, maxDepth int16) (bool, error) {
	if len(ancestorIDs) == 0 {
		return false, nil
	}
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM membership_paths WHERE descendant_id = $1 AND ancestor_id = ANY($2) AND depth <= $3 LIMIT 1`,
		descendantID, ancestorIDs, maxDepth).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// MoveSubtreeTx re-parents membership `id` (with its whole subtree) under
// newParent (0 = top level). Standard closure-table move: drop the paths from
// the node's old ancestors to its subtree, then splice in the new ancestors.
func (s *Store) MoveSubtreeTx(ctx context.Context, tx pgx.Tx, id, newParent int64) error {
	if id == newParent {
		return errors.New("cannot move a membership under itself")
	}
	if newParent != 0 {
		// Destination must be live and must not be inside the moving subtree.
		var status int16
		var inside bool
		err := tx.QueryRow(ctx,
			`SELECT m.status, EXISTS (SELECT 1 FROM membership_paths p WHERE p.ancestor_id = $1 AND p.descendant_id = $2)
			 FROM memberships m WHERE m.id = $2 FOR SHARE`, id, newParent).Scan(&status, &inside)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != MembershipActive {
			return ErrParentNotActive
		}
		if inside {
			return ErrCycle
		}
	}
	// 1. Remove old ancestor → subtree paths (strict ancestors only).
	if _, err := tx.Exec(ctx,
		`DELETE FROM membership_paths p
		 USING membership_paths a, membership_paths d
		 WHERE a.descendant_id = $1 AND a.depth > 0
		   AND d.ancestor_id = $1
		   AND p.ancestor_id = a.ancestor_id AND p.descendant_id = d.descendant_id`, id); err != nil {
		return err
	}
	// 2. Add new ancestor → subtree paths.
	if newParent != 0 {
		if _, err := tx.Exec(ctx,
			`INSERT INTO membership_paths (ancestor_id, descendant_id, depth)
			 SELECT a.ancestor_id, d.descendant_id, a.depth + d.depth + 1
			 FROM membership_paths a, membership_paths d
			 WHERE a.descendant_id = $2 AND d.ancestor_id = $1`, id, newParent); err != nil {
			return err
		}
	}
	// 3. Parent pointer on the moved node, then depth/root on the whole subtree
	//    from the rebuilt closure (max depth = distance to root).
	var parent *int64
	if newParent != 0 {
		parent = &newParent
	}
	if _, err := tx.Exec(ctx,
		`UPDATE memberships SET parent_id = $2, version = version + 1, updated_at = now() WHERE id = $1`, id, parent); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`UPDATE memberships m SET depth = sub.depth, root_id = sub.root_id
		 FROM (
		   SELECT p.descendant_id, MAX(p.depth) AS depth,
		          (ARRAY_AGG(p.ancestor_id ORDER BY p.depth DESC))[1] AS root_id
		   FROM membership_paths p
		   WHERE p.descendant_id IN (SELECT descendant_id FROM membership_paths WHERE ancestor_id = $1)
		   GROUP BY p.descendant_id
		 ) sub WHERE sub.descendant_id = m.id`, id)
	return err
}

// ErrCycle is returned when a move would place a node under its own subtree.
var ErrCycle = errors.New("store: move would create a cycle")

// DirectChildren lists live children of a membership (ids), bounded.
func (s *Store) DirectChildren(ctx context.Context, parentID int64, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id FROM memberships WHERE parent_id = $1 AND status IN (2, 3) ORDER BY id DESC LIMIT $2`, parentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, 16)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CountDirectChildren counts live children (transfer/revoke previews).
func (s *Store) CountDirectChildren(ctx context.Context, parentID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM memberships WHERE parent_id = $1 AND status IN (2, 3)`, parentID).Scan(&n)
	return n, err
}

// SuspendChildrenTx suspends every live direct child (revoke disposition 3).
// Each affected account is marked reward-dirty in the same statement
// (mirrors MarkRewardDirty) so their campaign messages follow the change.
func (s *Store) SuspendChildrenTx(ctx context.Context, tx pgx.Tx, parentID int64, reason string) (int64, error) {
	var n int64
	err := tx.QueryRow(ctx,
		`WITH ended AS (
		    UPDATE memberships SET status = $2, version = version + 1, updated_at = now(), ended_reason = $3
		     WHERE parent_id = $1 AND status = $4
		     RETURNING user_id
		 ), marked AS (
		    INSERT INTO reward_dirty (user_id, mask, first_dirty_at, next_eval_at)
		    SELECT DISTINCT user_id, $5, now(), now() + $6::interval FROM ended
		    ON CONFLICT (user_id) DO UPDATE SET mask = reward_dirty.mask | EXCLUDED.mask,
		      next_eval_at = LEAST(reward_dirty.next_eval_at, EXCLUDED.next_eval_at), updated_at = now()
		 )
		 SELECT count(*) FROM ended`,
		parentID, MembershipSuspended, reason, MembershipActive, RewardDirtyRole, RewardRoleDebounce).Scan(&n)
	if err != nil {
		return 0, err
	}
	return n, nil
}

// DownlineQuery is a scoped, paginated read of a subtree.
type DownlineQuery struct {
	AncestorID int64
	MaxDepth   int16 // 1 = direct only
	RoleID     int16 // 0 = any
	Status     int16 // 0 = live (2,3); otherwise exact
	Q          string
	BeforeID   int64 // keyset cursor on membership id (0 = first page)
	Limit      int
}

// ListDownline pages a subtree newest first. The closure PK (ancestor_id,
// descendant_id) is the access path; descendant_id == membership id so the
// cursor is a PK range scan whatever the tree size.
func (s *Store) ListDownline(ctx context.Context, q DownlineQuery) ([]MembershipRow, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	if q.MaxDepth <= 0 {
		q.MaxDepth = 1
	}
	args := []any{q.AncestorID, q.MaxDepth}
	sql := `SELECT ` + membershipRowCols + `, tp.depth` + membershipRowJoins + `
		JOIN membership_paths tp ON tp.descendant_id = m.id
		WHERE tp.ancestor_id = $1 AND tp.depth BETWEEN 1 AND $2`
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		sql += ` AND tp.descendant_id < $` + strconv.Itoa(len(args))
	}
	if q.RoleID > 0 {
		args = append(args, q.RoleID)
		sql += ` AND m.role_id = $` + strconv.Itoa(len(args))
	}
	if q.Status > 0 {
		args = append(args, q.Status)
		sql += ` AND m.status = $` + strconv.Itoa(len(args))
	} else {
		sql += ` AND m.status IN (2, 3)`
	}
	sql, args = memberSearchClause(sql, args, q.Q)
	args = append(args, q.Limit)
	sql += ` ORDER BY tp.descendant_id DESC LIMIT $` + strconv.Itoa(len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MembershipRow, 0, q.Limit)
	for rows.Next() {
		r, err := scanMembershipRow(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListUpline returns the ancestor chain of a membership, nearest first.
func (s *Store) ListUpline(ctx context.Context, id int64) ([]MembershipRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+membershipRowCols+`, tp.depth`+membershipRowJoins+`
		 JOIN membership_paths tp ON tp.ancestor_id = m.id
		 WHERE tp.descendant_id = $1 AND tp.depth > 0
		 ORDER BY tp.depth ASC LIMIT 64`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MembershipRow, 0, 8)
	for rows.Next() {
		r, err := scanMembershipRow(rows, true)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RoleCount is one row of a downline summary.
type RoleCount struct {
	RoleID int16 `json:"role_id"`
	Status int16 `json:"status"`
	Count  int64 `json:"count"`
}

// RoleRevenue is one line of the downline-revenue panel: gifting diamonds
// received and live-reward diamonds earned by everyone holding one role in a
// subtree, over a day window.
type RoleRevenue struct {
	RoleID         int16
	GiftDiamonds   int64
	RewardDiamonds int64
}

// DownlineRevenue sums, per role in the subtree under ancestorID, the gifting
// diamonds received and live-reward diamonds earned over [fromDay, toDay]. It
// reads the daily rollups (gifting.user_daily, reward_daily) the commission
// engine already uses, joined through membership_paths, so it is one bounded
// query — never a scan of raw gifts or the reward ledger. A user holding two
// seats in the subtree is counted under each of those roles (same per-seat
// basis as DownlineSummary's counts); the grand total is summed client-side
// from these rows, which is why callers treat it as a per-role attribution.
func (s *Store) DownlineRevenue(ctx context.Context, ancestorID int64, maxDepth int16, fromDay, toDay string) ([]RoleRevenue, error) {
	if maxDepth <= 0 {
		maxDepth = 64
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.role_id,
		        COALESCE(SUM(g.d), 0) AS gift_diamonds,
		        COALESCE(SUM(r.e), 0) AS reward_diamonds
		 FROM membership_paths tp
		 JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		 LEFT JOIN LATERAL (
		     SELECT sum(ud.diamonds) AS d FROM gifting.user_daily ud
		      WHERE ud.user_id = m.user_id AND ud.direction = 1
		        AND ud.day >= $3::date AND ud.day <= $4::date
		 ) g ON TRUE
		 LEFT JOIN LATERAL (
		     SELECT GREATEST(sum(rd.earned_amt) - sum(rd.reversed_amt), 0) AS e FROM reward_daily rd
		      WHERE rd.user_id = m.user_id AND rd.asset = 'diamonds'
		        AND rd.day >= $3::date AND rd.day <= $4::date
		 ) r ON TRUE
		 WHERE tp.ancestor_id = $1 AND tp.depth BETWEEN 1 AND $2
		 GROUP BY m.role_id ORDER BY m.role_id`, ancestorID, maxDepth, fromDay, toDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleRevenue, 0, 8)
	for rows.Next() {
		var rr RoleRevenue
		if err := rows.Scan(&rr.RoleID, &rr.GiftDiamonds, &rr.RewardDiamonds); err != nil {
			return nil, err
		}
		out = append(out, rr)
	}
	return out, rows.Err()
}

// DownlineSummary groups the whole subtree by role and status in one query.
func (s *Store) DownlineSummary(ctx context.Context, ancestorID int64, maxDepth int16) ([]RoleCount, error) {
	if maxDepth <= 0 {
		maxDepth = 64
	}
	rows, err := s.pool.Query(ctx,
		`SELECT m.role_id, m.status, count(*)
		 FROM membership_paths tp JOIN memberships m ON m.id = tp.descendant_id
		 WHERE tp.ancestor_id = $1 AND tp.depth BETWEEN 1 AND $2
		 GROUP BY m.role_id, m.status ORDER BY m.role_id, m.status`, ancestorID, maxDepth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleCount, 0, 8)
	for rows.Next() {
		var c RoleCount
		if err := rows.Scan(&c.RoleID, &c.Status, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MembershipQuery is the platform-wide (or ancestor-bounded) members list.
type MembershipQuery struct {
	AncestorIDs []int64 // empty = platform; otherwise only inside these subtrees
	RoleID      int16   // single role filter (legacy)
	RoleIDs     []int16 // OR filter; wins over RoleID when non-empty
	Status      int16   // 0 = live
	Q           string
	BeforeID    int64
	Limit       int
}

// ListMemberships pages members by role/status, optionally bounded to the
// caller's subtrees. Cursor on m.id via memberships_by_role / by_parent.
func (s *Store) ListMemberships(ctx context.Context, q MembershipQuery) ([]MembershipRow, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	args := []any{}
	sql := `SELECT ` + membershipRowCols + membershipRowJoins + ` WHERE TRUE`
	if len(q.AncestorIDs) > 0 {
		args = append(args, q.AncestorIDs)
		sql += ` AND EXISTS (SELECT 1 FROM membership_paths tp WHERE tp.descendant_id = m.id AND tp.ancestor_id = ANY($` + strconv.Itoa(len(args)) + `))`
	}
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		sql += ` AND m.id < $` + strconv.Itoa(len(args))
	}
	if len(q.RoleIDs) > 0 {
		args = append(args, q.RoleIDs)
		sql += ` AND m.role_id = ANY($` + strconv.Itoa(len(args)) + `)`
	} else if q.RoleID > 0 {
		args = append(args, q.RoleID)
		sql += ` AND m.role_id = $` + strconv.Itoa(len(args))
	}
	if q.Status > 0 {
		args = append(args, q.Status)
		sql += ` AND m.status = $` + strconv.Itoa(len(args))
	} else {
		sql += ` AND m.status IN (2, 3)`
	}
	sql, args = memberSearchClause(sql, args, q.Q)
	args = append(args, q.Limit)
	sql += ` ORDER BY m.id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MembershipRow, 0, q.Limit)
	for rows.Next() {
		r, err := scanMembershipRow(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// memberSearchClause appends the free-text filter shared by member lists:
// a number matches the person's id, the membership id or their referral
// code (codes are numeric); MBR- matches the membership code; anything else
// is a username prefix on the index.
func memberSearchClause(sql string, args []any, q string) (string, []any) {
	term := strings.TrimSpace(strings.TrimPrefix(q, "@"))
	if term == "" {
		return sql, args
	}
	if id, err := strconv.ParseInt(term, 10, 64); err == nil && id > 0 {
		args = append(args, id, term)
		n := len(args)
		sql += ` AND (m.user_id = $` + strconv.Itoa(n-1) + ` OR m.id = $` + strconv.Itoa(n-1) + ` OR rc.code = $` + strconv.Itoa(n) + `)`
		return sql, args
	}
	if strings.HasPrefix(strings.ToUpper(term), "MBR-") {
		args = append(args, strings.ToUpper(term))
		sql += ` AND m.code = $` + strconv.Itoa(len(args))
		return sql, args
	}
	lower := strings.ToLower(term)
	args = append(args, lower, lower+"~")
	n := len(args)
	sql += ` AND (lower(u.username) >= $` + strconv.Itoa(n-1) + ` AND lower(u.username) < $` + strconv.Itoa(n) + `)`
	return sql, args
}

// AttachReferralCodeTx binds a code to a membership (one per membership).
func (s *Store) AttachReferralCodeTx(ctx context.Context, tx pgx.Tx, id, userID int64, roleID int16, membershipID int64, code string) (ReferralCode, error) {
	var c ReferralCode
	err := tx.QueryRow(ctx,
		`INSERT INTO referral_codes (id, user_id, role_id, code, membership_id)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (user_id, role_id) DO UPDATE SET membership_id = EXCLUDED.membership_id
		 RETURNING id, user_id, role_id, code, created_at, COALESCE(membership_id, 0)`,
		id, userID, roleID, code, membershipID,
	).Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt, &c.MembershipID)
	return c, err
}

// ReferralCodeByMembership returns the code bound to a membership.
func (s *Store) ReferralCodeByMembership(ctx context.Context, membershipID int64) (ReferralCode, error) {
	var c ReferralCode
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, role_id, code, created_at, COALESCE(membership_id, 0)
		 FROM referral_codes WHERE membership_id = $1`, membershipID,
	).Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt, &c.MembershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReferralCode{}, ErrNotFound
	}
	return c, err
}
