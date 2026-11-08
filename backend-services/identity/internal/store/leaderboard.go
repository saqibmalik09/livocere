package store

import (
	"context"
	"time"
)

// Live leaderboards. Gift boards read gifting.user_daily (one small row per
// user per day per direction) — never the gift fact table. Top Gamers reads
// game_user_daily the same way, never wallet_entries. Even the all-time board
// is a projection scan. The API layer caches each board for 15 minutes, so
// each query runs at most four times an hour regardless of traffic.

// LeaderboardRow is one ranked user (or agency owner).
type LeaderboardRow struct {
	Rank      int    `json:"rank"`
	UserID    int64  `json:"user_id,string"`
	Username  string `json:"username"`
	FullName  string `json:"full_name"`
	AvatarURL string `json:"avatar_url,omitempty"`
	// Total is coins for senders and gamers, diamonds for hosts and agencies,
	// and the creator's post-gift earnings (in the program currency) for creators.
	Total int64 `json:"total"`
	// Creators only: lifetime views across their live posts.
	Views int64 `json:"views,omitempty"`
	// Gamers only: lifetime game winnings (the metric the winning-ranking
	// ladder is keyed on) and the reward value the ladder has granted them.
	// Level / LevelTitle are filled by the API layer from the live ladder,
	// never recomputed on a client.
	Winnings     int64  `json:"winnings,omitempty"`
	RewardsTotal int64  `json:"rewards_total,omitempty"`
	Level        int    `json:"level,omitempty"`
	LevelTitle   string `json:"level_title,omitempty"`
	// Agencies only.
	Members  int64  `json:"members,omitempty"`
	JoinCode string `json:"join_code,omitempty"`
	JoinRole string `json:"join_role,omitempty"`
}

// LeaderboardFrom maps a period name to the day the board starts on.
// Zero time = all time (no day filter).
func LeaderboardFrom(period string, now time.Time) time.Time {
	switch period {
	case "daily":
		return now.Truncate(24 * time.Hour)
	case "weekly":
		// ISO week start (Monday), matching Postgres date_trunc('week').
		d := now.Truncate(24 * time.Hour)
		wd := (int(d.Weekday()) + 6) % 7
		return d.AddDate(0, 0, -wd)
	case "monthly":
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	default: // total
		return time.Time{}
	}
}

// topGiftUsers ranks users by one summed user_daily column for a direction.
// direction 1 = received (diamonds), 2 = sent (coins).
func (s *Store) topGiftUsers(ctx context.Context, direction int16, sumCol string, from time.Time, limit int) ([]LeaderboardRow, error) {
	dayCond := ""
	args := []any{direction, limit}
	if !from.IsZero() {
		dayCond = " AND g.day >= $3"
		args = append(args, from)
	}
	rows, err := s.pool.Query(ctx, `
		WITH top AS (
		    SELECT g.user_id, sum(g.`+sumCol+`) AS total
		    FROM gifting.user_daily g
		    WHERE g.direction = $1`+dayCond+`
		    GROUP BY 1
		    HAVING sum(g.`+sumCol+`) > 0
		    ORDER BY 2 DESC
		    LIMIT $2
		)
		SELECT t.user_id, t.total, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,'')
		FROM top t
		JOIN users u ON u.id = t.user_id
		LEFT JOIN profiles p ON p.user_id = t.user_id
		ORDER BY t.total DESC, t.user_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeaderboardRow, 0, limit)
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(&r.UserID, &r.Total, &r.Username, &r.FullName, &r.AvatarURL); err != nil {
			return nil, err
		}
		r.Rank = len(out) + 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// TopGiftSenders ranks users by coins spent on gifts in the period.
func (s *Store) TopGiftSenders(ctx context.Context, from time.Time, limit int) ([]LeaderboardRow, error) {
	return s.topGiftUsers(ctx, 2, "coins", from, limit)
}

// TopGiftReceivers ranks users (hosts) by diamonds earned from gifts.
func (s *Store) TopGiftReceivers(ctx context.Context, from time.Time, limit int) ([]LeaderboardRow, error) {
	return s.topGiftUsers(ctx, 1, "diamonds", from, limit)
}

// TopCreators ranks creators by post-gift earnings (gifts + bonuses) in the
// period, from the creator_user_daily projection — never gifting facts. Each
// row also carries the creator's total post views, read in one grouped
// aggregate over at most 15 authors after the board is cut.
func (s *Store) TopCreators(ctx context.Context, from time.Time, limit int) ([]LeaderboardRow, error) {
	dayCond := ""
	args := []any{limit}
	if !from.IsZero() {
		dayCond = " AND d.day >= $2"
		args = append(args, from)
	}
	rows, err := s.pool.Query(ctx, `
		WITH top AS (
		    SELECT d.user_id, sum(d.earned + d.bonus) AS total
		    FROM creator_user_daily d
		    WHERE TRUE`+dayCond+`
		    GROUP BY 1
		    HAVING sum(d.earned + d.bonus) > 0
		    ORDER BY 2 DESC
		    LIMIT $1
		)
		SELECT t.user_id, t.total, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		       coalesce(v.views, 0)
		FROM top t
		JOIN users u ON u.id = t.user_id
		LEFT JOIN profiles p ON p.user_id = t.user_id
		LEFT JOIN LATERAL (
		    SELECT sum(view_count) AS views FROM posts WHERE author_id = t.user_id AND state = 2
		) v ON TRUE
		ORDER BY t.total DESC, t.user_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeaderboardRow, 0, limit)
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(&r.UserID, &r.Total, &r.Username, &r.FullName, &r.AvatarURL, &r.Views); err != nil {
			return nil, err
		}
		r.Rank = len(out) + 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// TopAgencies ranks agency owners by the diamonds their whole downline earned
// from gifts in the period. Distinct (agency, member) pairs first so a member
// holding two seats under the same agency counts once; the closure table
// makes the downline walk one indexed join. Each row carries the agency's
// referral code (preferring a host-target code) so the app can offer Join.
func (s *Store) TopAgencies(ctx context.Context, from time.Time, limit int) ([]LeaderboardRow, error) {
	dayCond := ""
	args := []any{limit}
	if !from.IsZero() {
		dayCond = " AND g.day >= $2"
		args = append(args, from)
	}
	rows, err := s.pool.Query(ctx, `
		WITH recv AS (
		    SELECT g.user_id, sum(g.diamonds) AS total
		    FROM gifting.user_daily g
		    WHERE g.direction = 1`+dayCond+`
		    GROUP BY 1
		    HAVING sum(g.diamonds) > 0
		),
		pairs AS (
		    SELECT DISTINCT a.user_id AS agency_id, m.user_id AS member_id
		    FROM recv
		    JOIN memberships m ON m.user_id = recv.user_id AND m.status = 2
		    JOIN membership_paths pt ON pt.descendant_id = m.id AND pt.depth > 0
		    JOIN memberships a ON a.id = pt.ancestor_id AND a.status = 2
		                      AND a.role_id = (SELECT id FROM roles WHERE slug = 'agency')
		),
		top AS (
		    SELECT pr.agency_id, sum(recv.total) AS total, count(*) AS members
		    FROM pairs pr
		    JOIN recv ON recv.user_id = pr.member_id
		    GROUP BY 1
		    ORDER BY 2 DESC
		    LIMIT $1
		)
		SELECT t.agency_id, t.total, t.members,
		       u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		       coalesce(rc.code,''), coalesce(rr.slug,'')
		FROM top t
		JOIN users u ON u.id = t.agency_id
		LEFT JOIN profiles p ON p.user_id = t.agency_id
		LEFT JOIN LATERAL (
		    SELECT c.code, c.role_id
		    FROM referral_codes c
		    WHERE c.user_id = t.agency_id
		    ORDER BY (c.role_id = (SELECT id FROM roles WHERE slug = 'host')) DESC, c.id
		    LIMIT 1
		) rc ON TRUE
		LEFT JOIN roles rr ON rr.id = rc.role_id
		ORDER BY t.total DESC, t.agency_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeaderboardRow, 0, limit)
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(&r.UserID, &r.Total, &r.Members, &r.Username, &r.FullName, &r.AvatarURL,
			&r.JoinCode, &r.JoinRole); err != nil {
			return nil, err
		}
		r.Rank = len(out) + 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// TopGamers ranks users by coins credited as game wins (wallet kind 7) in
// the period, from game_user_daily — never wallet_entries. Same 15-row cap
// and period windows as the gift boards. Each row also carries the player's
// lifetime winnings and granted reward value from game_rank_progress, read
// as one indexed lookup per row after the board is already cut to 15, so the
// winning-ranking level can be shown without a second request.
func (s *Store) TopGamers(ctx context.Context, from time.Time, limit int) ([]LeaderboardRow, error) {
	dayCond := ""
	args := []any{limit}
	if !from.IsZero() {
		dayCond = " AND d.day >= $2"
		args = append(args, from)
	}
	rows, err := s.pool.Query(ctx, `
		WITH top AS (
		    SELECT d.user_id, sum(d.coins) AS total
		    FROM game_user_daily d
		    WHERE TRUE`+dayCond+`
		    GROUP BY 1
		    HAVING sum(d.coins) > 0
		    ORDER BY 2 DESC
		    LIMIT $1
		)
		SELECT t.user_id, t.total, u.username, coalesce(p.full_name,''), coalesce(p.avatar_url,''),
		       coalesce(g.winnings, 0), coalesce(g.rewards_total, 0)
		FROM top t
		JOIN users u ON u.id = t.user_id
		LEFT JOIN profiles p ON p.user_id = t.user_id
		LEFT JOIN game_rank_progress g ON g.user_id = t.user_id
		ORDER BY t.total DESC, t.user_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]LeaderboardRow, 0, limit)
	for rows.Next() {
		var r LeaderboardRow
		if err := rows.Scan(&r.UserID, &r.Total, &r.Username, &r.FullName, &r.AvatarURL,
			&r.Winnings, &r.RewardsTotal); err != nil {
			return nil, err
		}
		r.Rank = len(out) + 1
		out = append(out, r)
	}
	return out, rows.Err()
}
