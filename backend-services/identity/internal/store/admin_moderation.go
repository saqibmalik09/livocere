package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// AdminSearchHit is one row on the Accounts search page.
type AdminSearchHit struct {
	ID                int64     `json:"id,string"`
	Username          string    `json:"username"`
	FullName          string    `json:"full_name"`
	AvatarURL         string    `json:"avatar_url"`
	Email             string    `json:"email"`
	Phone             string    `json:"phone"`
	Gender            int16     `json:"gender"`
	State             int16     `json:"state"` // 1 active · 2 banned · 3 deleted
	Banned            bool      `json:"banned"`
	BanReason         string    `json:"ban_reason,omitempty"`
	FollowerCount     int32     `json:"follower_count"`
	FollowingCount    int32     `json:"following_count"`
	Coins             int64     `json:"coins"`
	Diamonds          int64     `json:"diamonds"`
	Beans             int64     `json:"beans"`
	AllowScreenshots  bool      `json:"allow_screenshots"`
	VideoCount        int64     `json:"video_count"`
	PostCount         int64     `json:"post_count"`
	RoleSlugs         []string  `json:"role_slugs"`
	RoleNames         []string  `json:"role_names"`
	ReferralCodes     []string  `json:"referral_codes"`
	ReferredByID      *int64    `json:"referred_by_id,omitempty,string"`
	ReferredByName    string    `json:"referred_by_name,omitempty"`
	ReferredByUsername string   `json:"referred_by_username,omitempty"`
	CodeUsed            string    `json:"code_used,omitempty"`
	DeviceCount         int       `json:"device_count"`
	MaxDeviceAccounts   int       `json:"max_device_accounts"`
	PasswordLoginActive bool      `json:"password_login_active"`
	// Ghost: console-granted invisible viewing (00063_ghost_mode.sql).
	Ghost     bool      `json:"ghost"`
	CreatedAt time.Time `json:"created_at"`
}

// AdminDeviceRow is one device linked to an account.
type AdminDeviceRow struct {
	DeviceID     int64     `json:"device_id,string"`
	Platform     int16     `json:"platform"`
	Model        string    `json:"model"`
	KeyHashPref  string    `json:"key_hash_prefix"` // first 12 of hash for display
	DeviceKey    string    `json:"-"`               // full hash for ban ops
	AccountCount int       `json:"account_count"`
	Banned       bool      `json:"banned"`
	LastSeen     time.Time `json:"last_seen"`
}

// AdminDeviceUser is an account sharing a device.
type AdminDeviceUser struct {
	ID        int64  `json:"id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url"`
	State     int16  `json:"state"`
}

// SearchAdminAccounts finds accounts by username prefix, exact email, or name FTS.
// Never uses LIKE. Limit capped at 40.
func (s *Store) SearchAdminAccounts(ctx context.Context, q string, limit int) ([]int64, error) {
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	if q == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 40 {
		limit = 30
	}
	seen := map[int64]struct{}{}
	out := make([]int64, 0, limit)
	add := func(rows pgx.Rows, err error) error {
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
			if len(out) >= limit {
				return nil
			}
		}
		return rows.Err()
	}

	// Exact user id
	if id, err := strconv.ParseInt(q, 10, 64); err == nil && id > 0 {
		var one int64
		err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE id = $1`, id).Scan(&one)
		if err == nil {
			out = append(out, one)
			seen[one] = struct{}{}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if len(out) >= limit {
		return out, nil
	}

	// Exact email
	if strings.ContainsRune(q, '@') {
		if err := add(s.pool.Query(ctx, `SELECT id FROM users WHERE email = $1`, strings.ToLower(q))); err != nil {
			return nil, err
		}
	}
	if len(out) >= limit {
		return out, nil
	}
	// Exact phone digits
	digits := onlyDigits(q)
	if len(digits) >= 8 {
		if err := add(s.pool.Query(ctx, `SELECT id FROM users WHERE phone = $1`, digits)); err != nil {
			return nil, err
		}
	}
	if len(out) >= limit {
		return out, nil
	}
	// Username prefix
	lower := strings.ToLower(q)
	remain := limit - len(out)
	if err := add(s.pool.Query(ctx,
		`SELECT id FROM users WHERE username >= $1 AND username < $2
		 ORDER BY follower_count DESC LIMIT $3`,
		lower, lower+"~", remain,
	)); err != nil {
		return nil, err
	}
	if len(out) >= limit {
		return out, nil
	}
	// Full-name FTS (same pattern as SearchUsers)
	words := strings.Fields(strings.ToLower(q))
	if len(words) > 0 {
		ts := strings.Join(words, " & ")
		remain = limit - len(out)
		if err := add(s.pool.Query(ctx,
			`SELECT u.id FROM users u
			 JOIN profiles p ON p.user_id = u.id
			 WHERE to_tsvector('simple', coalesce(p.full_name,'')) @@ to_tsquery('simple', $1)
			 ORDER BY u.follower_count DESC LIMIT $2`,
			ts, remain,
		)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LoadAdminSearchHits enriches a set of user ids for the Accounts table (bounded IN).
func (s *Store) LoadAdminSearchHits(ctx context.Context, ids []int64) ([]AdminSearchHit, error) {
	if len(ids) == 0 {
		return []AdminSearchHit{}, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		        coalesce(u.email::text,''), coalesce(u.phone,''), coalesce(p.gender,0), u.state,
		        u.follower_count, u.following_count,
		        coalesce(w.coins,0), coalesce(w.diamonds,0), coalesce(w.beans,0),
		        coalesce(p.allow_screenshots, false),
		        EXISTS(SELECT 1 FROM credentials c WHERE c.user_id = u.id),
		        u.ghost,
		        u.created_at
		 FROM users u
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN wallets w ON w.user_id = u.id
		 WHERE u.id = ANY($1)`,
		ids,
	)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*AdminSearchHit, len(ids))
	for rows.Next() {
		var h AdminSearchHit
		if err := rows.Scan(&h.ID, &h.Username, &h.FullName, &h.AvatarURL, &h.Email, &h.Phone,
			&h.Gender, &h.State, &h.FollowerCount, &h.FollowingCount,
			&h.Coins, &h.Diamonds, &h.Beans, &h.AllowScreenshots, &h.PasswordLoginActive, &h.Ghost, &h.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		h.RoleSlugs = []string{}
		h.RoleNames = []string{}
		h.ReferralCodes = []string{}
		byID[h.ID] = &h
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Roles
	rrows, err := s.pool.Query(ctx,
		`SELECT ur.user_id, r.slug, r.name FROM user_roles ur
		 JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = ANY($1) AND (ur.expires_at IS NULL OR ur.expires_at > now())`,
		ids,
	)
	if err != nil {
		return nil, err
	}
	for rrows.Next() {
		var uid int64
		var slug, name string
		if err := rrows.Scan(&uid, &slug, &name); err != nil {
			rrows.Close()
			return nil, err
		}
		if h := byID[uid]; h != nil {
			h.RoleSlugs = append(h.RoleSlugs, slug)
			h.RoleNames = append(h.RoleNames, name)
		}
	}
	rrows.Close()

	// Referral codes owned
	crows, err := s.pool.Query(ctx,
		`SELECT user_id, code FROM referral_codes WHERE user_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for crows.Next() {
		var uid int64
		var code string
		if err := crows.Scan(&uid, &code); err != nil {
			crows.Close()
			return nil, err
		}
		if h := byID[uid]; h != nil {
			h.ReferralCodes = append(h.ReferralCodes, code)
		}
	}
	crows.Close()

	// Upline (who referred them)
	urow, err := s.pool.Query(ctx,
		`SELECT rf.user_id, rf.referred_by, rf.code_used, u.username, coalesce(p.full_name,'')
		 FROM user_referrals rf
		 JOIN users u ON u.id = rf.referred_by
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE rf.user_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	for urow.Next() {
		var uid, by int64
		var code, uname, fname string
		if err := urow.Scan(&uid, &by, &code, &uname, &fname); err != nil {
			urow.Close()
			return nil, err
		}
		if h := byID[uid]; h != nil {
			h.ReferredByID = &by
			h.ReferredByUsername = uname
			h.ReferredByName = fname
			h.CodeUsed = code
		}
	}
	urow.Close()

	// Active user bans
	brows, err := s.pool.Query(ctx,
		`SELECT subject_key, reason FROM bans
		 WHERE subject_type = $1 AND lifted_at IS NULL AND ("until" IS NULL OR "until" > now())
		   AND subject_key = ANY($2)`,
		BanUser, int64Keys(ids),
	)
	if err != nil {
		return nil, err
	}
	for brows.Next() {
		var key, reason string
		if err := brows.Scan(&key, &reason); err != nil {
			brows.Close()
			return nil, err
		}
		for _, id := range ids {
			if UserBanKey(id) == key {
				if h := byID[id]; h != nil {
					h.Banned = true
					h.BanReason = reason
					if h.State == UserActive {
						h.State = UserBanned
					}
				}
			}
		}
	}
	brows.Close()

	// Post / video counts
	prows, err := s.pool.Query(ctx,
		`SELECT author_id,
		        count(*) FILTER (WHERE kind = 1),
		        count(*)
		 FROM posts
		 WHERE author_id = ANY($1) AND state <> 5
		 GROUP BY author_id`, ids)
	if err != nil {
		return nil, err
	}
	for prows.Next() {
		var uid, videos, posts int64
		if err := prows.Scan(&uid, &videos, &posts); err != nil {
			prows.Close()
			return nil, err
		}
		if h := byID[uid]; h != nil {
			h.VideoCount = videos
			h.PostCount = posts
		}
	}
	prows.Close()

	// Device stats: count devices + max peer accounts on any of their devices
	drows, err := s.pool.Query(ctx,
		`SELECT ud.user_id,
		        count(DISTINCT ud.device_id),
		        coalesce(max(peer.cnt), 0)
		 FROM user_devices ud
		 LEFT JOIN LATERAL (
		     SELECT count(*)::int AS cnt FROM user_devices x WHERE x.device_id = ud.device_id
		 ) peer ON true
		 WHERE ud.user_id = ANY($1)
		 GROUP BY ud.user_id`, ids)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var uid int64
		var devices, maxPeers int
		if err := drows.Scan(&uid, &devices, &maxPeers); err != nil {
			drows.Close()
			return nil, err
		}
		if h := byID[uid]; h != nil {
			h.DeviceCount = devices
			h.MaxDeviceAccounts = maxPeers
		}
	}
	drows.Close()

	// Preserve search order
	out := make([]AdminSearchHit, 0, len(ids))
	for _, id := range ids {
		if h, ok := byID[id]; ok {
			out = append(out, *h)
		}
	}
	return out, nil
}

func int64Keys(ids []int64) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = UserBanKey(id)
	}
	return out
}

// CreateBan writes an active ban for subjectType+subjectKey.
// If one is already active it is updated in place (avoids the partial unique
// index on (subject_type, subject_key) WHERE lifted_at IS NULL). Otherwise a
// new row is inserted. Expired-but-unlifted rows are cleared first.
func (s *Store) CreateBan(ctx context.Context, id int64, subjectType int16, subjectKey, reason string, until *time.Time, createdBy int64) error {
	if id == 0 {
		return fmt.Errorf("create ban: empty id")
	}
	if subjectKey == "" {
		return fmt.Errorf("create ban: empty subject")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Banned by admin"
	}
	if len(reason) > 500 {
		reason = reason[:500]
	}

	var untilArg any
	if until != nil && !until.IsZero() {
		untilArg = until.UTC()
	}
	var createdByArg any
	if createdBy != 0 {
		createdByArg = createdBy
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin ban tx: %w", err)
	}
	defer tx.Rollback(ctx)

	// Drop expired-but-unlifted rows so they cannot occupy the active unique index.
	if _, err := tx.Exec(ctx,
		`DELETE FROM bans
		 WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL
		   AND "until" IS NOT NULL AND "until" <= now()`,
		subjectType, subjectKey,
	); err != nil {
		return fmt.Errorf("clear expired ban: %w", err)
	}

	// Prefer updating the active row — no unique-index collision possible.
	tag, err := tx.Exec(ctx,
		`UPDATE bans
		    SET reason = $3,
		        "until" = $4,
		        created_by = $5,
		        created_at = now(),
		        lifted_at = NULL
		  WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL`,
		subjectType, subjectKey, reason, untilArg, createdByArg,
	)
	if err != nil {
		return fmt.Errorf("update ban: %w", err)
	}
	if tag.RowsAffected() > 0 {
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit ban update: %w", err)
		}
		return nil
	}

	// No active row: lift any stale unlifted rows (defensive) then insert.
	if _, err := tx.Exec(ctx,
		`UPDATE bans SET lifted_at = now()
		 WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL`,
		subjectType, subjectKey,
	); err != nil {
		return fmt.Errorf("lift prior ban: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO bans (id, subject_type, subject_key, reason, "until", created_by)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		id, subjectType, subjectKey, reason, untilArg, createdByArg,
	); err != nil {
		return fmt.Errorf("insert ban: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit ban insert: %w", err)
	}
	return nil
}

// LiftBan marks the active ban lifted.
func (s *Store) LiftBan(ctx context.Context, subjectType int16, subjectKey string) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bans SET lifted_at = now()
		 WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL`,
		subjectType, subjectKey,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetUserState sets users.state (1 active · 2 banned · 3 deleted).
func (s *Store) SetUserState(ctx context.Context, userID int64, state int16) error {
	tag, err := s.pool.Exec(ctx, `UPDATE users SET state = $2 WHERE id = $1`, userID, state)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetAllowScreenshots toggles the per-account screenshot gate.
func (s *Store) SetAllowScreenshots(ctx context.Context, userID int64, allow bool) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE profiles SET allow_screenshots = $2, updated_at = now() WHERE user_id = $1`,
		userID, allow,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListUserDevices returns devices used by an account with peer counts.
func (s *Store) ListUserDevices(ctx context.Context, userID int64) ([]AdminDeviceRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT d.id, d.platform, coalesce(d.model,''), d.device_key, ud.last_seen,
		        (SELECT count(*)::int FROM user_devices x WHERE x.device_id = d.id)
		 FROM user_devices ud
		 JOIN devices d ON d.id = ud.device_id
		 WHERE ud.user_id = $1
		 ORDER BY ud.last_seen DESC
		 LIMIT 50`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AdminDeviceRow, 0, 8)
	keys := make([]string, 0, 8)
	for rows.Next() {
		var r AdminDeviceRow
		var key string
		if err := rows.Scan(&r.DeviceID, &r.Platform, &r.Model, &key, &r.LastSeen, &r.AccountCount); err != nil {
			return nil, err
		}
		r.DeviceKey = key
		if len(key) > 12 {
			r.KeyHashPref = key[:12]
		} else {
			r.KeyHashPref = key
		}
		out = append(out, r)
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return out, nil
	}
	brows, err := s.pool.Query(ctx,
		`SELECT subject_key FROM bans
		 WHERE subject_type = $1 AND lifted_at IS NULL AND ("until" IS NULL OR "until" > now())
		   AND subject_key = ANY($2)`,
		BanDevice, keys,
	)
	if err != nil {
		return nil, err
	}
	banned := map[string]struct{}{}
	for brows.Next() {
		var k string
		if err := brows.Scan(&k); err != nil {
			brows.Close()
			return nil, err
		}
		banned[k] = struct{}{}
	}
	brows.Close()
	for i := range out {
		if _, ok := banned[out[i].DeviceKey]; ok {
			out[i].Banned = true
		}
	}
	return out, nil
}

// ListDeviceUsers returns accounts linked to a device.
func (s *Store) ListDeviceUsers(ctx context.Context, deviceID int64) ([]AdminDeviceUser, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''), u.state
		 FROM user_devices ud
		 JOIN users u ON u.id = ud.user_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE ud.device_id = $1
		 ORDER BY ud.last_seen DESC
		 LIMIT 100`,
		deviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AdminDeviceUser, 0, 8)
	for rows.Next() {
		var u AdminDeviceUser
		if err := rows.Scan(&u.ID, &u.Username, &u.FullName, &u.AvatarURL, &u.State); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// GetDeviceKey returns the hashed device key for ban ops.
func (s *Store) GetDeviceKey(ctx context.Context, deviceID int64) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, `SELECT device_key FROM devices WHERE id = $1`, deviceID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}
