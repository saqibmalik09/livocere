package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
)

// Team gift windows are clipped to today / this week / this month on the
// accounting calendar. Wider asks are ignored so a client cannot scan
// gifting.user_daily unbounded.
const (
	TeamPeriodToday = "today"
	TeamPeriodWeek  = "week"
	TeamPeriodMonth = "month"
)

const teamMembersMax = 50

// TeamPeriodWindow maps a period token to inclusive DATE labels (YYYY-MM-DD)
// on UTC midnight / Monday weeks — the default accounting calendar. Unknown
// or empty → today. Lives here (not livetime) so store does not import
// livetime, which already imports store.
func TeamPeriodWindow(period string, now time.Time) (kind, from, to string) {
	now = now.UTC()
	today := now.Format("2006-01-02")
	switch strings.ToLower(strings.TrimSpace(period)) {
	case TeamPeriodWeek:
		wd := int(now.Weekday())
		if wd == 0 {
			wd = 7
		}
		monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -(wd - 1))
		return TeamPeriodWeek, monday.Format("2006-01-02"), today
	case TeamPeriodMonth:
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		return TeamPeriodMonth, first.Format("2006-01-02"), today
	default:
		return TeamPeriodToday, today, today
	}
}

// HasTeamSeat is true when the user holds any non-default role the same
// way commission and My Roles do: a live membership (active/suspended) or
// a non-default user_roles grant. The drawer uses this so opening profile
// does not walk the downline.
func (s *Store) HasTeamSeat(ctx context.Context, userID int64) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM memberships
			 WHERE user_id = $1 AND status IN (2, 3) AND role_id <> $2
			UNION ALL
			SELECT 1 FROM user_roles
			 WHERE user_id = $1 AND role_id <> $2
			   AND (expires_at IS NULL OR expires_at > now())
		)`, userID, DefaultRoleID).Scan(&ok)
	return ok, err
}

// TeamRoleTotal is one downline role's unique-person count and gift sums
// over a clipped window. RoleID 0 is the headline across every role
// (unique people, so a person holding two seats is counted once).
type TeamRoleTotal struct {
	RoleID           int16  `json:"role_id"`
	RoleTitle        string `json:"role_title"`
	RoleSlug         string `json:"role_slug"`
	RoleCode         string `json:"role_code"`
	People           int64  `json:"people"`
	SentCoins        int64  `json:"sent_coins"`
	ReceivedDiamonds int64  `json:"received_diamonds"`
	// Creatable: the viewer may place people in this role (referral target,
	// declared child, or same-role child). Zero-count cards still show.
	Creatable bool `json:"creatable,omitempty"`
}

// TeamCreatableRoles is the set of roles this user may put under their
// live non-user seats — the same child set My Roles uses to offer assign /
// join codes. Counts are left at zero; the handler overlays downline totals.
func (s *Store) TeamCreatableRoles(ctx context.Context, userID int64) ([]TeamRoleTotal, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT r.id, r.title, r.slug, r.code
		FROM memberships am
		JOIN roles mine ON mine.id = am.role_id
		JOIN roles r ON r.status = 2 AND r.id <> $2 AND (
			EXISTS (
				SELECT 1 FROM role_referral_targets t
				WHERE t.role_id = am.role_id AND t.target_role_id = r.id
			)
			OR r.parent_role_id = am.role_id
			OR (mine.allow_same_role_child AND r.id = am.role_id)
		)
		WHERE am.user_id = $1 AND am.status IN (2, 3) AND am.role_id <> $2
		ORDER BY r.id`, userID, DefaultRoleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TeamRoleTotal, 0, 8)
	for rows.Next() {
		var t TeamRoleTotal
		if err := rows.Scan(&t.RoleID, &t.RoleTitle, &t.RoleSlug, &t.RoleCode); err != nil {
			return nil, err
		}
		t.Creatable = true
		out = append(out, t)
	}
	return out, rows.Err()
}

// teamDownlineCTE is the shared WITH-body for overview: distinct (user, role)
// pairs under the caller's non-user seats, plus per-user sent/received sums
// for the DATE window. $1 user_id, $2 from, $3 to.
const teamDownlineCTE = `
	dl AS (
		SELECT DISTINCT m.user_id, m.role_id
		FROM memberships am
		JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth >= 1
		JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		WHERE am.user_id = $1 AND am.status IN (2, 3) AND am.role_id <> 1
	),
	sent AS (
		SELECT ud.user_id, sum(ud.coins) AS coins
		FROM gifting.user_daily ud
		WHERE ud.direction = 2 AND ud.day >= $2::date AND ud.day <= $3::date
		  AND ud.user_id IN (SELECT user_id FROM dl)
		GROUP BY 1
	),
	recv AS (
		SELECT ud.user_id, sum(ud.diamonds) AS diamonds
		FROM gifting.user_daily ud
		WHERE ud.direction = 1 AND ud.day >= $2::date AND ud.day <= $3::date
		  AND ud.user_id IN (SELECT user_id FROM dl)
		GROUP BY 1
	)`

// TeamOverview returns the headline (unique people across every downline
// role) plus one row per role. RoleID 0 is the headline; callers should
// strip it from the roles list.
func (s *Store) TeamOverview(ctx context.Context, userID int64, fromDay, toDay string) ([]TeamRoleTotal, error) {
	rows, err := s.pool.Query(ctx, `
		WITH `+teamDownlineCTE+`
		SELECT role_id, role_title, role_slug, role_code, people, sent_coins, received_diamonds
		FROM (
			SELECT 0::smallint AS role_id, '' AS role_title, '' AS role_slug, '' AS role_code,
			       count(*)::bigint AS people,
			       COALESCE(sum(s.coins), 0) AS sent_coins,
			       COALESCE(sum(r.diamonds), 0) AS received_diamonds
			FROM (SELECT DISTINCT user_id FROM dl) u
			LEFT JOIN sent s ON s.user_id = u.user_id
			LEFT JOIN recv r ON r.user_id = u.user_id
			UNION ALL
			SELECT dl.role_id, ro.title, ro.slug, ro.code,
			       count(*)::bigint,
			       COALESCE(sum(s.coins), 0),
			       COALESCE(sum(r.diamonds), 0)
			FROM dl
			JOIN roles ro ON ro.id = dl.role_id
			LEFT JOIN sent s ON s.user_id = dl.user_id
			LEFT JOIN recv r ON r.user_id = dl.user_id
			GROUP BY dl.role_id, ro.title, ro.slug, ro.code
		) x
		ORDER BY role_id`, userID, fromDay, toDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TeamRoleTotal, 0, 8)
	for rows.Next() {
		var t TeamRoleTotal
		if err := rows.Scan(&t.RoleID, &t.RoleTitle, &t.RoleSlug, &t.RoleCode, &t.People, &t.SentCoins, &t.ReceivedDiamonds); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TeamMember is one downline seat plus that person's gift totals in the
// window. Sending is per user_id (a person with two seats shows the same
// totals on each row).
type TeamMember struct {
	MembershipID     int64  `json:"membership_id,string"`
	UserID           int64  `json:"user_id,string"`
	Username         string `json:"username"`
	FullName         string `json:"full_name"`
	AvatarURL        string `json:"avatar_url,omitempty"`
	RoleID           int16  `json:"role_id"`
	RoleTitle        string `json:"role_title"`
	RoleSlug         string `json:"role_slug"`
	Depth            int16  `json:"depth"`
	DirectChildren   int64  `json:"direct_children"`
	SentCoins        int64  `json:"sent_coins"`
	ReceivedDiamonds int64  `json:"received_diamonds"`
}

// TeamMembers pages unique downline seats under the viewer's non-user
// memberships, newest membership id first. roleID 0 = every role. Keyset on
// membership id; gift sums are correlated only for the page (≤50).
func (s *Store) TeamMembers(ctx context.Context, viewerID int64, roleID int16, fromDay, toDay string, beforeID int64, limit int) ([]TeamMember, error) {
	if limit <= 0 || limit > teamMembersMax {
		limit = 30
	}
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (m.id)
		       m.id, m.user_id, u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
		       m.role_id, ro.title, ro.slug, tp.depth,
		       (SELECT count(*) FROM memberships c WHERE c.parent_id = m.id AND c.status IN (2, 3)),
		       COALESCE((SELECT sum(ud.coins) FROM gifting.user_daily ud
		                 WHERE ud.user_id = m.user_id AND ud.direction = 2
		                   AND ud.day >= $3::date AND ud.day <= $4::date), 0),
		       COALESCE((SELECT sum(ud.diamonds) FROM gifting.user_daily ud
		                 WHERE ud.user_id = m.user_id AND ud.direction = 1
		                   AND ud.day >= $3::date AND ud.day <= $4::date), 0)
		FROM memberships am
		JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth >= 1
		JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		JOIN users u ON u.id = m.user_id
		LEFT JOIN profiles p ON p.user_id = m.user_id
		JOIN roles ro ON ro.id = m.role_id
		WHERE am.user_id = $1 AND am.status IN (2, 3) AND am.role_id <> 1
		  AND ($2 = 0 OR m.role_id = $2)
		  AND ($5 = 0 OR m.id < $5)
		ORDER BY m.id DESC, tp.depth ASC
		LIMIT $6`, viewerID, roleID, fromDay, toDay, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TeamMember, 0, limit)
	for rows.Next() {
		var m TeamMember
		if err := rows.Scan(&m.MembershipID, &m.UserID, &m.Username, &m.FullName, &m.AvatarURL,
			&m.RoleID, &m.RoleTitle, &m.RoleSlug, &m.Depth, &m.DirectChildren,
			&m.SentCoins, &m.ReceivedDiamonds); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// TeamMemberInDownline returns the seat if it sits under the viewer's
// non-user memberships (depth ≥ 1). ErrNotFound otherwise — never a row
// outside the tree.
func (s *Store) TeamMemberInDownline(ctx context.Context, viewerID, membershipID int64) (TeamMember, error) {
	var m TeamMember
	err := s.pool.QueryRow(ctx, `
		SELECT DISTINCT ON (m.id)
		       m.id, m.user_id, u.username, COALESCE(p.full_name, ''), COALESCE(p.avatar_url, ''),
		       m.role_id, ro.title, ro.slug, tp.depth,
		       (SELECT count(*) FROM memberships c WHERE c.parent_id = m.id AND c.status IN (2, 3)),
		       0, 0
		FROM memberships am
		JOIN membership_paths tp ON tp.ancestor_id = am.id AND tp.depth >= 1
		JOIN memberships m ON m.id = tp.descendant_id AND m.status IN (2, 3)
		JOIN users u ON u.id = m.user_id
		LEFT JOIN profiles p ON p.user_id = m.user_id
		JOIN roles ro ON ro.id = m.role_id
		WHERE am.user_id = $1 AND am.status IN (2, 3) AND am.role_id <> 1
		  AND m.id = $2
		ORDER BY m.id, tp.depth ASC`, viewerID, membershipID).Scan(
		&m.MembershipID, &m.UserID, &m.Username, &m.FullName, &m.AvatarURL,
		&m.RoleID, &m.RoleTitle, &m.RoleSlug, &m.Depth, &m.DirectChildren,
		&m.SentCoins, &m.ReceivedDiamonds)
	if err != nil {
		if noRows(err) || errors.Is(err, ErrNotFound) {
			return TeamMember{}, ErrNotFound
		}
		return TeamMember{}, err
	}
	return m, nil
}

// TeamDayTotal is one accounting day's sent coins and received diamonds
// for a single person.
type TeamDayTotal struct {
	Day              string `json:"day"`
	SentCoins        int64  `json:"sent_coins"`
	ReceivedDiamonds int64  `json:"received_diamonds"`
}

// TeamMemberDays sums both gift directions per day for one user over an
// inclusive DATE window. Empty days are omitted (the app paints the range
// it asked for). Bounded by the caller to today/week/month.
func (s *Store) TeamMemberDays(ctx context.Context, userID int64, fromDay, toDay string) ([]TeamDayTotal, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT to_char(day, 'YYYY-MM-DD'),
		       COALESCE(sum(coins) FILTER (WHERE direction = 2), 0),
		       COALESCE(sum(diamonds) FILTER (WHERE direction = 1), 0)
		FROM gifting.user_daily
		WHERE user_id = $1 AND day >= $2::date AND day <= $3::date
		GROUP BY day
		ORDER BY day`, userID, fromDay, toDay)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TeamDayTotal, 0, 31)
	for rows.Next() {
		var d TeamDayTotal
		if err := rows.Scan(&d.Day, &d.SentCoins, &d.ReceivedDiamonds); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// TeamMemberCursor encodes the next keyset position (membership id).
func TeamMemberCursor(members []TeamMember, limit int) string {
	if len(members) < limit || len(members) == 0 {
		return ""
	}
	return strconv.FormatInt(members[len(members)-1].MembershipID, 10)
}
