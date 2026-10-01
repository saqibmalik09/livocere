package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReferralCode is one invite code owned by a membership. A code is how a
// prospective member finds their upline; redeeming it only opens a Pending
// request under that membership — it never grants anything by itself.
type ReferralCode struct {
	ID           int64     `json:"id,string"`
	UserID       int64     `json:"user_id,string"`
	RoleID       int16     `json:"role_id"`
	Code         string    `json:"code"`
	CreatedAt    time.Time `json:"created_at"`
	MembershipID int64     `json:"membership_id,string,omitempty"`
}

// RoleMember is a user who holds a given role (live membership).
type RoleMember struct {
	UserID       int64  `json:"user_id,string"`
	MembershipID int64  `json:"membership_id,string"`
	Username     string `json:"username"`
	FullName     string `json:"full_name"`
	Email        string `json:"email,omitempty"`
	Code         string `json:"referral_code,omitempty"`
	Status       int16  `json:"status"`
}

const referralCols = `id, user_id, role_id, code, created_at, COALESCE(membership_id, 0)`

func scanReferral(row pgx.Row) (ReferralCode, error) {
	var c ReferralCode
	err := row.Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt, &c.MembershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReferralCode{}, ErrNotFound
	}
	return c, err
}

// ListRoleMembers returns users holding a role, with optional referral code.
func (s *Store) ListRoleMembers(ctx context.Context, roleID int16, limit int) ([]RoleMember, error) {
	return s.SearchRoleMembers(ctx, roleID, "", limit)
}

// SearchRoleMembers lists / searches live holders of a role by username
// prefix, email, id, or name.
func (s *Store) SearchRoleMembers(ctx context.Context, roleID int16, q string, limit int) ([]RoleMember, error) {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	base := `SELECT u.id, m.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''), COALESCE(rc.code, ''), m.status
		 FROM memberships m
		 JOIN users u ON u.id = m.user_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN referral_codes rc ON rc.membership_id = m.id
		 WHERE m.role_id = $1 AND m.status IN (2, 3)`

	var rows pgx.Rows
	var err error
	if q == "" {
		rows, err = s.pool.Query(ctx, base+` ORDER BY m.id DESC LIMIT $2`, roleID, limit)
	} else if id, perr := strconv.ParseInt(q, 10, 64); perr == nil && id > 0 {
		rows, err = s.pool.Query(ctx, base+` AND (u.id = $2 OR m.id = $2) ORDER BY m.id DESC LIMIT $3`, roleID, id, limit)
	} else {
		lower := strings.ToLower(q)
		rows, err = s.pool.Query(ctx, base+`
			 AND (
			   (lower(u.username) >= $2 AND lower(u.username) < $3)
			   OR lower(u.email::text) = $2
			   OR to_tsvector('simple', coalesce(p.full_name,'')) @@ plainto_tsquery('simple', $4)
			 )
			 ORDER BY m.id DESC
			 LIMIT $5`,
			roleID, lower, lower+"~", q, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RoleMember, 0, limit)
	for rows.Next() {
		var m RoleMember
		if err := rows.Scan(&m.UserID, &m.MembershipID, &m.Username, &m.FullName, &m.Email, &m.Code, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetReferralCode returns the code for (user, role).
func (s *Store) GetReferralCode(ctx context.Context, userID int64, roleID int16) (ReferralCode, error) {
	return scanReferral(s.pool.QueryRow(ctx,
		`SELECT `+referralCols+` FROM referral_codes WHERE user_id = $1 AND role_id = $2`, userID, roleID))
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
		`SELECT `+referralCols+` FROM referral_codes WHERE user_id = $1 ORDER BY role_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ReferralCode, 0, 4)
	for rows.Next() {
		var c ReferralCode
		if err := rows.Scan(&c.ID, &c.UserID, &c.RoleID, &c.Code, &c.CreatedAt, &c.MembershipID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetReferralCodesByIDs maps code ids → code strings in one query.
func (s *Store) GetReferralCodesByIDs(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, code FROM referral_codes WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			return nil, err
		}
		out[id] = code
	}
	return out, rows.Err()
}

// FindReferralCode looks a code up by its public string (case-insensitive).
func (s *Store) FindReferralCode(ctx context.Context, code string) (ReferralCode, error) {
	return scanReferral(s.pool.QueryRow(ctx,
		`SELECT `+referralCols+` FROM referral_codes WHERE code = $1`, strings.ToUpper(strings.TrimSpace(code))))
}

// UserBrief is a small public profile for admin previews.
type UserBrief struct {
	ID        int64  `json:"id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	Email     string `json:"email,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
	State     int16  `json:"state"`
}

// GetUserBrief loads username / name / email for one account.
func (s *Store) GetUserBrief(ctx context.Context, userID int64) (UserBrief, error) {
	var b UserBrief
	err := s.pool.QueryRow(ctx,
		`SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''), COALESCE(p.avatar_url, ''), u.state
		 FROM users u LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE u.id = $1`, userID,
	).Scan(&b.ID, &b.Username, &b.FullName, &b.Email, &b.AvatarURL, &b.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserBrief{}, ErrNotFound
	}
	return b, err
}

// GetUserBriefs loads several accounts in one query (request lists).
func (s *Store) GetUserBriefs(ctx context.Context, ids []int64) (map[int64]UserBrief, error) {
	out := make(map[int64]UserBrief, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, COALESCE(p.full_name, ''), COALESCE(u.email::text, ''), COALESCE(p.avatar_url, ''), u.state
		 FROM users u LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE u.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var b UserBrief
		if err := rows.Scan(&b.ID, &b.Username, &b.FullName, &b.Email, &b.AvatarURL, &b.State); err != nil {
			return nil, err
		}
		out[b.ID] = b
	}
	return out, rows.Err()
}
