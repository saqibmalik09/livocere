package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AdminUserRow is one row in the console user directory.
type AdminUserRow struct {
	ID        int64     `json:"id,string"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	AvatarURL string    `json:"avatar_url"`
	Coins     int64     `json:"coins"`
	Diamonds  int64     `json:"diamonds"`
	CreatedAt time.Time `json:"created_at"`
}

// AdminUserDetail is the full account card for the console.
type AdminUserDetail struct {
	AdminUserRow
	Email               string         `json:"email"`
	EmailVerified       bool           `json:"email_verified"`
	// CountryID / CountryISO2 / Country: the account's region, resolved for
	// display. CountryID is 0 and the other two are "" when never set.
	CountryID           int16          `json:"country_id"`
	CountryISO2         string         `json:"iso2"`
	Country             string         `json:"country"`
	Bio                 string         `json:"bio"`
	Status              string         `json:"status"`
	Location            string         `json:"location"`
	Birthday            string         `json:"birthday,omitempty"`
	Gender              int16          `json:"gender"`
	Beans               int64          `json:"beans"`
	FollowerCount       int32          `json:"follower_count"`
	FollowingCount      int32          `json:"following_count"`
	ProfileViews        int64          `json:"profile_views"`
	PasswordLoginActive bool           `json:"password_login_active"`
	Ghost               bool           `json:"ghost"`
	Roles               []Grant        `json:"roles"`
	ReferralCodes       []ReferralCode `json:"referral_codes"`
	ReferredBy          *int64         `json:"referred_by,omitempty,string"`
}

// ListAdminUsers returns newest accounts first (keyset on created_at, id).
// Optional q uses username prefix via the unique index (never LIKE).
func (s *Store) ListAdminUsers(ctx context.Context, q string, afterAt *time.Time, afterID int64, limit int) ([]AdminUserRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	lower := strings.ToLower(q)

	const cols = `u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		coalesce(w.coins,0), coalesce(w.diamonds,0), u.created_at`
	const from = ` FROM users u
		LEFT JOIN profiles p ON p.user_id = u.id
		LEFT JOIN wallets w ON w.user_id = u.id `

	var rows pgx.Rows
	var err error
	switch {
	case lower != "" && afterAt == nil:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE u.username >= $1 AND u.username < $2
			 ORDER BY u.created_at DESC, u.id DESC
			 LIMIT $3`,
			lower, lower+"~", limit,
		)
	case lower != "" && afterAt != nil:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE u.username >= $1 AND u.username < $2
			   AND (u.created_at, u.id) < ($3, $4)
			 ORDER BY u.created_at DESC, u.id DESC
			 LIMIT $5`,
			lower, lower+"~", *afterAt, afterID, limit,
		)
	case afterAt == nil:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 ORDER BY u.created_at DESC, u.id DESC
			 LIMIT $1`,
			limit,
		)
	default:
		rows, err = s.pool.Query(ctx,
			`SELECT `+cols+from+`
			 WHERE (u.created_at, u.id) < ($1, $2)
			 ORDER BY u.created_at DESC, u.id DESC
			 LIMIT $3`,
			*afterAt, afterID, limit,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AdminUserRow, 0, limit)
	for rows.Next() {
		var r AdminUserRow
		if err := rows.Scan(&r.ID, &r.Username, &r.FullName, &r.AvatarURL, &r.Coins, &r.Diamonds, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountUsers is the console overview total (every registered account).
func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// GetAdminUserDetail loads one account for the console detail page.
func (s *Store) GetAdminUserDetail(ctx context.Context, userID int64) (AdminUserDetail, error) {
	p, err := s.GetProfile(ctx, userID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	d := AdminUserDetail{
		AdminUserRow: AdminUserRow{
			ID: p.UserID, Username: p.Username, FullName: p.FullName, AvatarURL: p.AvatarURL,
			Coins: p.Coins, Diamonds: p.Diamonds, CreatedAt: p.CreatedAt,
		},
		Email: p.Email, EmailVerified: p.EmailVerified, CountryID: p.CountryID,
		Bio: p.Bio, Status: p.Status,
		Location: p.Location, Birthday: p.Birthday, Gender: p.Gender, Beans: p.Beans,
		FollowerCount: p.FollowerCount, FollowingCount: p.FollowingCount, ProfileViews: p.ProfileViews,
	}
	grants, err := s.UserGrants(ctx, userID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	d.Roles = grants
	codes, err := s.ListReferralCodesForUser(ctx, userID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	d.ReferralCodes = codes

	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM credentials WHERE user_id = $1),
		        COALESCE((SELECT ghost FROM users WHERE id = $1), FALSE)`, userID,
	).Scan(&d.PasswordLoginActive, &d.Ghost); err != nil {
		return AdminUserDetail{}, err
	}

	var referredBy int64
	err = s.pool.QueryRow(ctx,
		`SELECT referred_by FROM user_referrals WHERE user_id = $1`, userID,
	).Scan(&referredBy)
	if err == nil {
		d.ReferredBy = &referredBy
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return AdminUserDetail{}, err
	}
	return d, nil
}

// SetUserCountry is the admin-console write for a target account's region.
// Writes country (the CHAR(2) fast path every login/geo check reads) and
// country_id (the display FK) together, same as the self-service path in
// [Store.UpdateProfile] — the two must never drift apart.
func (s *Store) SetUserCountry(ctx context.Context, userID int64, countryID int16, iso2 string) error {
	ct, err := s.pool.Exec(ctx,
		`UPDATE users SET country = $2, country_id = $3, updated_at = now() WHERE id = $1`,
		userID, iso2, countryID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetUserGhost flips the console-granted ghost flag (00063_ghost_mode.sql).
func (s *Store) SetUserGhost(ctx context.Context, userID int64, on bool) error {
	ct, err := s.pool.Exec(ctx, `UPDATE users SET ghost = $2 WHERE id = $1`, userID, on)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GhostUserIDs lists every account with ghost mode on — a tiny set, served
// by the partial index. The live service loads it once at boot and keeps it
// in memory; no request path ever runs this query.
func (s *Store) GhostUserIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM users WHERE ghost`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
