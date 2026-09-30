package store

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// AdminBanRow is one active ban on the Restrictions dashboard.
type AdminBanRow struct {
	ID              int64
	SubjectType     int16
	SubjectKey      string
	Reason          string
	Until           *time.Time // nil = permanent
	CreatedAt       time.Time
	CreatedBy       int64
	CreatorUsername string
	// User bans
	UserID       int64
	Username     string
	FullName     string
	AvatarURL    string
	// Device bans
	DeviceID     int64
	Platform     int16
	DeviceModel  string
	KeyHashPref  string
	AccountCount int32
}

// AdminHostBlockRow is one active host-scoped live ban.
type AdminHostBlockRow struct {
	HostID          int64
	HostUsername    string
	HostName        string
	UserID          int64
	Username        string
	FullName        string
	AvatarURL       string
	ByUserID        int64
	ByUsername      string
	UntilAt         time.Time
	CreatedAt       time.Time
}

func banCursor(at time.Time, id int64) string {
	return strconv.FormatInt(at.UnixNano(), 10) + "_" + strconv.FormatInt(id, 10)
}

func parseBanCursor(c string) (time.Time, int64, bool) {
	if c == "" {
		return time.Unix(0, 1<<62), 1<<63 - 1, true
	}
	i := strings.IndexByte(c, '_')
	if i <= 0 {
		return time.Time{}, 0, false
	}
	ns, err1 := strconv.ParseInt(c[:i], 10, 64)
	id, err2 := strconv.ParseInt(c[i+1:], 10, 64)
	if err1 != nil || err2 != nil {
		return time.Time{}, 0, false
	}
	return time.Unix(0, ns), id, true
}

// ListActiveUserBans pages admin account bans that are still in force.
func (s *Store) ListActiveUserBans(ctx context.Context, cursor string, limit int) ([]AdminBanRow, string, error) {
	return s.ListActiveTypedBans(ctx, BanUser, cursor, limit)
}

// ListActiveTypedBans pages active bans of one subject type (account / go-live / join / post).
func (s *Store) ListActiveTypedBans(ctx context.Context, subjectType int16, cursor string, limit int) ([]AdminBanRow, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	at, id, ok := parseBanCursor(cursor)
	if !ok {
		return nil, "", ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		`SELECT b.id, b.subject_key, b.reason, b."until", b.created_at, coalesce(b.created_by,0),
		        coalesce(cu.username,''),
		        u.id, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')
		 FROM bans b
		 JOIN users u ON u.id = b.subject_key::bigint
		 LEFT JOIN profiles p ON p.user_id = u.id
		 LEFT JOIN users cu ON cu.id = b.created_by
		 WHERE b.subject_type = $1 AND b.lifted_at IS NULL
		   AND (b."until" IS NULL OR b."until" > now())
		   AND (b.created_at, b.id) < ($2, $3)
		 ORDER BY b.created_at DESC, b.id DESC
		 LIMIT $4`,
		subjectType, at, id, limit,
	)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]AdminBanRow, 0, limit)
	for rows.Next() {
		var r AdminBanRow
		var until *time.Time
		if err := rows.Scan(&r.ID, &r.SubjectKey, &r.Reason, &until, &r.CreatedAt, &r.CreatedBy,
			&r.CreatorUsername, &r.UserID, &r.Username, &r.FullName, &r.AvatarURL); err != nil {
			return nil, "", err
		}
		r.SubjectType = subjectType
		r.Until = until
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		next = banCursor(out[len(out)-1].CreatedAt, out[len(out)-1].ID)
	}
	return out, next, nil
}

// ListActiveDeviceBans pages admin device bans that are still in force.
func (s *Store) ListActiveDeviceBans(ctx context.Context, cursor string, limit int) ([]AdminBanRow, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	at, id, ok := parseBanCursor(cursor)
	if !ok {
		return nil, "", ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		`SELECT b.id, b.subject_key, b.reason, b."until", b.created_at, coalesce(b.created_by,0),
		        coalesce(cu.username,''),
		        coalesce(d.id,0), coalesce(d.platform,0), coalesce(d.model,''),
		        (SELECT count(*)::int FROM user_devices x WHERE x.device_id = d.id)
		 FROM bans b
		 LEFT JOIN devices d ON d.device_key = b.subject_key
		 LEFT JOIN users cu ON cu.id = b.created_by
		 WHERE b.subject_type = $1 AND b.lifted_at IS NULL
		   AND (b."until" IS NULL OR b."until" > now())
		   AND (b.created_at, b.id) < ($2, $3)
		 ORDER BY b.created_at DESC, b.id DESC
		 LIMIT $4`,
		BanDevice, at, id, limit,
	)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]AdminBanRow, 0, limit)
	for rows.Next() {
		var r AdminBanRow
		var until *time.Time
		var key string
		if err := rows.Scan(&r.ID, &key, &r.Reason, &until, &r.CreatedAt, &r.CreatedBy,
			&r.CreatorUsername, &r.DeviceID, &r.Platform, &r.DeviceModel, &r.AccountCount); err != nil {
			return nil, "", err
		}
		r.SubjectType = BanDevice
		r.SubjectKey = key
		r.Until = until
		if len(key) > 12 {
			r.KeyHashPref = key[:12]
		} else {
			r.KeyHashPref = key
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		next = banCursor(out[len(out)-1].CreatedAt, out[len(out)-1].ID)
	}
	return out, next, nil
}

func hostBlockCursor(at time.Time, hostID, userID int64) string {
	return strconv.FormatInt(at.UnixNano(), 10) + "_" + strconv.FormatInt(hostID, 10) + "_" + strconv.FormatInt(userID, 10)
}

func parseHostBlockCursor(c string) (time.Time, int64, int64, bool) {
	if c == "" {
		return time.Unix(0, 1<<62), 1<<63 - 1, 1<<63 - 1, true
	}
	parts := strings.Split(c, "_")
	if len(parts) != 3 {
		return time.Time{}, 0, 0, false
	}
	ns, err1 := strconv.ParseInt(parts[0], 10, 64)
	host, err2 := strconv.ParseInt(parts[1], 10, 64)
	user, err3 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return time.Time{}, 0, 0, false
	}
	return time.Unix(0, ns), host, user, true
}

// ListActiveHostBlocks pages live_bans still in force across all hosts.
// Optional hostID / userID narrow the scan (0 = any).
func (s *Store) ListActiveHostBlocks(ctx context.Context, hostID, userID int64, cursor string, limit int) ([]AdminHostBlockRow, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	at, cHost, cUser, ok := parseHostBlockCursor(cursor)
	if !ok {
		return nil, "", ErrNotFound
	}
	rows, err := s.pool.Query(ctx,
		`SELECT lb.host_id, coalesce(hp.full_name,''), hu.username,
		        lb.user_id, coalesce(tp.full_name,''), tu.username, coalesce(tp.avatar_url,''),
		        lb.by_user_id, coalesce(bu.username,''),
		        lb.until_at, lb.created_at
		 FROM live_bans lb
		 JOIN users hu ON hu.id = lb.host_id
		 LEFT JOIN profiles hp ON hp.user_id = lb.host_id
		 JOIN users tu ON tu.id = lb.user_id
		 LEFT JOIN profiles tp ON tp.user_id = lb.user_id
		 LEFT JOIN users bu ON bu.id = lb.by_user_id
		 WHERE lb.until_at > now()
		   AND ($1 = 0 OR lb.host_id = $1)
		   AND ($2 = 0 OR lb.user_id = $2)
		   AND (lb.created_at, lb.host_id, lb.user_id) < ($3, $4, $5)
		 ORDER BY lb.created_at DESC, lb.host_id DESC, lb.user_id DESC
		 LIMIT $6`,
		hostID, userID, at, cHost, cUser, limit,
	)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]AdminHostBlockRow, 0, limit)
	for rows.Next() {
		var r AdminHostBlockRow
		if err := rows.Scan(&r.HostID, &r.HostName, &r.HostUsername,
			&r.UserID, &r.FullName, &r.Username, &r.AvatarURL,
			&r.ByUserID, &r.ByUsername, &r.UntilAt, &r.CreatedAt); err != nil {
			return nil, "", err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		last := out[len(out)-1]
		next = hostBlockCursor(last.CreatedAt, last.HostID, last.UserID)
	}
	return out, next, nil
}

// ActiveUserBan returns the current account ban for userID, if any.
func (s *Store) ActiveUserBan(ctx context.Context, userID int64) (AdminBanRow, bool, error) {
	var r AdminBanRow
	var until *time.Time
	var createdBy *int64
	var creator *string
	err := s.pool.QueryRow(ctx,
		`SELECT b.id, b.reason, b."until", b.created_at, b.created_by, cu.username
		 FROM bans b
		 LEFT JOIN users cu ON cu.id = b.created_by
		 WHERE b.subject_type = $1 AND b.subject_key = $2 AND b.lifted_at IS NULL
		   AND (b."until" IS NULL OR b."until" > now())
		 LIMIT 1`,
		BanUser, UserBanKey(userID),
	).Scan(&r.ID, &r.Reason, &until, &r.CreatedAt, &createdBy, &creator)
	if noRows(err) {
		return AdminBanRow{}, false, nil
	}
	if err != nil {
		return AdminBanRow{}, false, err
	}
	r.SubjectType = BanUser
	r.UserID = userID
	r.Until = until
	if createdBy != nil {
		r.CreatedBy = *createdBy
	}
	if creator != nil {
		r.CreatorUsername = *creator
	}
	return r, true, nil
}
