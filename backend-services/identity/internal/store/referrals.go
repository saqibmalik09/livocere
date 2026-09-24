package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReferralCode is one invite code owned by a user for a specific role.
type ReferralCode struct {
	ID        int64     `json:"id,string"`
	UserID    int64     `json:"user_id,string"`
	RoleID    int16     `json:"role_id"`
	Code      string    `json:"code"`
	CreatedAt time.Time `json:"created_at"`
}

// DownlineMember is someone who joined under an upline via referral.
type DownlineMember struct {
	UserID    int64     `json:"user_id,string"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email,omitempty"`
	RoleID    int16     `json:"role_id"`
	RoleSlug  string    `json:"role_slug"`
	RoleName  string    `json:"role_name"`
	JoinedAt  time.Time `json:"joined_at"`
}

// RoleMember is a user who holds a given role (global scope).
type RoleMember struct {
	UserID   int64  `json:"user_id,string"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Email    string `json:"email,omitempty"`
	Code     string `json:"referral_code,omitempty"`
}

// UpsertReferral links (or re-links) a user under an upline for a role.
func (s *Store) UpsertReferral(ctx context.Context, userID, referredBy int64, roleID int16, codeUsed string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_referrals (user_id, referred_by, role_id, code_used)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id) DO UPDATE
		 SET referred_by = EXCLUDED.referred_by,
		     role_id = EXCLUDED.role_id,
		     code_used = EXCLUDED.code_used,
		     created_at = CASE
		       WHEN user_referrals.referred_by IS DISTINCT FROM EXCLUDED.referred_by
		         OR user_referrals.role_id IS DISTINCT FROM EXCLUDED.role_id
		       THEN now()
		       ELSE user_referrals.created_at
		     END`,
		userID, referredBy, roleID, codeUsed,
	)
	return err
}

// UserHoldsRole reports whether the account currently holds the role (global).
func (s *Store) UserHoldsRole(ctx context.Context, userID int64, roleID int16) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT 1 FROM user_roles
		 WHERE user_id = $1 AND role_id = $2 AND scope_type = $3 AND scope_id = 0
		   AND (expires_at IS NULL OR expires_at > now())
		 LIMIT 1`,
		userID, roleID, ScopeGlobal,
	).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListRoleMembers returns users holding a role (global scope), with optional referral code.
func (s *Store) ListRoleMembers(ctx context.Context, roleID int16, limit int) ([]RoleMember, error) {
	return s.SearchRoleMembers(ctx, roleID, "", limit)
}

// SearchRoleMembers lists / searches holders of a role by username prefix, email, id, or name.
func (s *Store) SearchRoleMembers(ctx context.Context, roleID int16, q string, limit int) ([]RoleMember, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	base := `SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''), COALESCE(rc.code, '')
		 FROM user_roles ur
		 JOIN users u ON u.id = ur.user_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN referral_codes rc ON rc.user_id = u.id AND rc.role_id = ur.role_id
		 WHERE ur.role_id = $1 AND ur.scope_type = $2 AND ur.scope_id = 0
		   AND (ur.expires_at IS NULL OR ur.expires_at > now())`

	var rows pgx.Rows
	var err error
	if q == "" {
		rows, err = s.pool.Query(ctx, base+`
			 ORDER BY ur.granted_at DESC
			 LIMIT $3`, roleID, ScopeGlobal, limit)
	} else if id, perr := strconv.ParseInt(q, 10, 64); perr == nil && id > 0 {
		rows, err = s.pool.Query(ctx, base+`
			 AND u.id = $3
			 ORDER BY ur.granted_at DESC
			 LIMIT $4`, roleID, ScopeGlobal, id, limit)
	} else {
		lower := strings.ToLower(q)
		rows, err = s.pool.Query(ctx, base+`
			 AND (
			   (lower(u.username) >= $3 AND lower(u.username) < $4)
			   OR lower(u.email::text) = $3
			   OR to_tsvector('simple', coalesce(p.full_name,'')) @@ plainto_tsquery('simple', $5)
			 )
			 ORDER BY ur.granted_at DESC
			 LIMIT $6`,
			roleID, ScopeGlobal, lower, lower+"~", q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleMember, 0, limit)
	for rows.Next() {
		var m RoleMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.FullName, &m.Email, &m.Code); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
func (s *Store) GetReferralCode(ctx context.Context, userID int64, roleID int16) (ReferralCode, error) {
	var c ReferralCode
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, role_id, code, created_at
		 FROM referral_codes WHERE user_id = $1 AND role_id = $2`,
		userID, roleID,
	).Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReferralCode{}, ErrNotFound
	}
	return c, err
}

// UpsertReferralCode inserts a code for (user, role); keeps existing on conflict.
func (s *Store) UpsertReferralCode(ctx context.Context, id, userID int64, roleID int16, code string) (ReferralCode, error) {
	var c ReferralCode
	err := s.pool.QueryRow(ctx,
		`INSERT INTO referral_codes (id, user_id, role_id, code)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id, role_id) DO UPDATE SET code = referral_codes.code
		 RETURNING id, user_id, role_id, code, created_at`,
		id, userID, roleID, code,
	).Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt)
	return c, err
}

// ReferralCodeExists checks uniqueness of a generated code.
func (s *Store) ReferralCodeExists(ctx context.Context, code string) (bool, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM referral_codes WHERE code = $1`, code).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ListReferralCodesForUser returns every code the account holds.
func (s *Store) ListReferralCodesForUser(ctx context.Context, userID int64) ([]ReferralCode, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, role_id, code, created_at
		 FROM referral_codes WHERE user_id = $1 ORDER BY role_id`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ReferralCode, 0, 4)
	for rows.Next() {
		var c ReferralCode
		if err := rows.Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// FindReferralCode looks up a code by its public string.
func (s *Store) FindReferralCode(ctx context.Context, code string) (ReferralCode, error) {
	var c ReferralCode
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, role_id, code, created_at FROM referral_codes WHERE code = $1`,
		code,
	).Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReferralCode{}, ErrNotFound
	}
	return c, err
}

// RecordReferral links a new user under an upline. Idempotent on user_id.
func (s *Store) RecordReferral(ctx context.Context, userID, referredBy int64, roleID int16, codeUsed string) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO user_referrals (user_id, referred_by, role_id, code_used)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (user_id) DO NOTHING`,
		userID, referredBy, roleID, codeUsed,
	)
	return err
}

// ListDownline returns direct referrals under an upline (keyset by joined_at, user_id).
func (s *Store) ListDownline(ctx context.Context, uplineID int64, afterAt *time.Time, afterID int64, limit int) ([]DownlineMember, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows pgx.Rows
	var err error
	if afterAt == nil {
		rows, err = s.pool.Query(ctx,
			`SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''),
			        rf.role_id, r.slug, r.name, rf.created_at
			 FROM user_referrals rf
			 JOIN users u ON u.id = rf.user_id
			 LEFT JOIN profiles p ON p.user_id = u.id
			 JOIN roles r ON r.id = rf.role_id
			 WHERE rf.referred_by = $1
			 ORDER BY rf.created_at DESC, rf.user_id DESC
			 LIMIT $2`,
			uplineID, limit,
		)
	} else {
		rows, err = s.pool.Query(ctx,
			`SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''),
			        rf.role_id, r.slug, r.name, rf.created_at
			 FROM user_referrals rf
			 JOIN users u ON u.id = rf.user_id
			 LEFT JOIN profiles p ON p.user_id = u.id
			 JOIN roles r ON r.id = rf.role_id
			 WHERE rf.referred_by = $1
			   AND (rf.created_at, rf.user_id) < ($2, $3)
			 ORDER BY rf.created_at DESC, rf.user_id DESC
			 LIMIT $4`,
			uplineID, *afterAt, afterID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DownlineMember, 0, limit)
	for rows.Next() {
		var m DownlineMember
		if err := rows.Scan(&m.UserID, &m.Username, &m.FullName, &m.Email, &m.RoleID, &m.RoleSlug, &m.RoleName, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// CountDownline returns how many people report directly under this upline.
func (s *Store) CountDownline(ctx context.Context, uplineID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)::int FROM user_referrals WHERE referred_by = $1`, uplineID,
	).Scan(&n)
	return n, err
}

// TransferAllDownlines moves every direct downline from fromID to toID with a new referral code.
// Each downline keeps their own role_id; only the upline link changes.
func (s *Store) TransferAllDownlines(ctx context.Context, fromID, toID int64, newCode string) (int64, error) {
	if fromID == toID {
		return 0, errors.New("from and to must differ")
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE user_referrals
		 SET referred_by = $2, code_used = $3, created_at = now()
		 WHERE referred_by = $1`,
		fromID, toID, newCode,
	)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// UserBrief is a small public profile for admin previews.
type UserBrief struct {
	ID       int64  `json:"id,string"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Email    string `json:"email,omitempty"`
}

// GetUserBrief loads username / name / email for one account.
func (s *Store) GetUserBrief(ctx context.Context, userID int64) (UserBrief, error) {
	var b UserBrief
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, '')
		 FROM users u LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE u.id = $1`, userID,
	).Scan(&b.ID, &b.Username, &b.FullName, &b.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserBrief{}, ErrNotFound
	}
	return b, err
}
