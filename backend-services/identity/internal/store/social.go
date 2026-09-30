package store

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrSelfFollow is returned when an account tries to follow itself.
var ErrSelfFollow = errors.New("cannot follow yourself")

// FollowCounts are the two counters a follow toggle moves, returned from the
// same transaction so both profiles can be answered without a re-read.
type FollowCounts struct {
	// FolloweeFollowers is the target's follower count after the change.
	FolloweeFollowers int32
	// FollowerFollowing is the caller's following count after the change.
	FollowerFollowing int32
}

// SetFollow makes follower follow (on) or unfollow (off) followee. Idempotent:
// a repeated call changes nothing and answers with the current counters. The
// follow row and both counters move in one transaction.
func (s *Store) SetFollow(ctx context.Context, followerID, followeeID int64, on bool) (FollowCounts, error) {
	if followerID == followeeID {
		return FollowCounts{}, ErrSelfFollow
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return FollowCounts{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock both user rows in a fixed order so two devices toggling at once
	// cannot deadlock.
	lo, hi := followerID, followeeID
	if lo > hi {
		lo, hi = hi, lo
	}
	rows, err := tx.Query(ctx, `SELECT id FROM users WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, lo, hi)
	if err != nil {
		return FollowCounts{}, err
	}
	n := 0
	for rows.Next() {
		n++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return FollowCounts{}, err
	}
	if n != 2 {
		return FollowCounts{}, ErrNotFound
	}

	var changed int64
	if on {
		tag, err := tx.Exec(ctx,
			`INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, followerID, followeeID)
		if err != nil {
			return FollowCounts{}, err
		}
		changed = tag.RowsAffected()
	} else {
		tag, err := tx.Exec(ctx, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, followerID, followeeID)
		if err != nil {
			return FollowCounts{}, err
		}
		changed = -tag.RowsAffected()
	}
	var out FollowCounts
	if changed != 0 {
		if err := tx.QueryRow(ctx,
			`UPDATE users SET follower_count = GREATEST(0, follower_count + $2) WHERE id = $1 RETURNING follower_count`,
			followeeID, changed).Scan(&out.FolloweeFollowers); err != nil {
			return FollowCounts{}, err
		}
		if err := tx.QueryRow(ctx,
			`UPDATE users SET following_count = GREATEST(0, following_count + $2) WHERE id = $1 RETURNING following_count`,
			followerID, changed).Scan(&out.FollowerFollowing); err != nil {
			return FollowCounts{}, err
		}
	} else {
		if err := tx.QueryRow(ctx, `SELECT follower_count FROM users WHERE id = $1`, followeeID).Scan(&out.FolloweeFollowers); err != nil {
			return FollowCounts{}, err
		}
		if err := tx.QueryRow(ctx, `SELECT following_count FROM users WHERE id = $1`, followerID).Scan(&out.FollowerFollowing); err != nil {
			return FollowCounts{}, err
		}
	}
	return out, tx.Commit(ctx)
}

// FollowingFlags answers "which of these do I follow" in one primary-key probe.
func (s *Store) FollowingFlags(ctx context.Context, viewerID int64, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if viewerID == 0 || len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT followee_id FROM follows WHERE follower_id = $1 AND followee_id = ANY($2)`, viewerID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// FollowersOf answers "which of these follow me" in one probe (the mutual hint).
func (s *Store) FollowersOf(ctx context.Context, viewerID int64, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if viewerID == 0 || len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT follower_id FROM follows WHERE followee_id = $1 AND follower_id = ANY($2)`, viewerID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// FollowEdge is one row of a followers / following list.
type FollowEdge struct {
	Author    Author
	CreatedAt time.Time
}

// followCursor encodes the keyset position as "<unix-nanos>_<id>".
func followCursor(e FollowEdge) string {
	return strconv.FormatInt(e.CreatedAt.UnixNano(), 10) + "_" + strconv.FormatInt(e.Author.ID, 10)
}

func parseFollowCursor(c string) (time.Time, int64, bool) {
	if c == "" {
		return time.Time{}, 0, true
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

// ListFollowers pages who follows userID, newest first.
func (s *Store) ListFollowers(ctx context.Context, userID int64, cursor string, limit int) ([]FollowEdge, string, error) {
	return s.listEdges(ctx, `follows`, `f.followee_id = $1`, `f.follower_id`, userID, cursor, limit)
}

// ListFollowing pages who userID follows, newest first.
func (s *Store) ListFollowing(ctx context.Context, userID int64, cursor string, limit int) ([]FollowEdge, string, error) {
	return s.listEdges(ctx, `follows`, `f.follower_id = $1`, `f.followee_id`, userID, cursor, limit)
}

// ListBlocked pages who userID has blocked, newest first (PK range scan).
func (s *Store) ListBlocked(ctx context.Context, userID int64, cursor string, limit int) ([]FollowEdge, string, error) {
	return s.listEdges(ctx, `user_blocks`, `f.blocker_id = $1`, `f.blocked_id`, userID, cursor, limit)
}

// ListLiveBans pages who hostID keeps out of their lives right now, newest
// first; expired rows are skipped without being read past the PK prefix.
func (s *Store) ListLiveBans(ctx context.Context, hostID int64, cursor string, limit int) ([]FollowEdge, string, error) {
	return s.listEdges(ctx, `live_bans`, `f.host_id = $1 AND f.until_at > now()`, `f.user_id`, hostID, cursor, limit)
}

func (s *Store) listEdges(ctx context.Context, table, where, other string, userID int64, cursor string, limit int) ([]FollowEdge, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	at, id, ok := parseFollowCursor(cursor)
	if !ok {
		return nil, "", ErrNotFound
	}
	if at.IsZero() {
		at = time.Unix(1<<40, 0) // far future: first page
		id = 1<<63 - 1
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+authorCols+`, f.created_at
		 FROM `+table+` f
		 JOIN users u ON u.id = `+other+`
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE `+where+` AND (f.created_at, `+other+`) < ($2, $3)
		 ORDER BY f.created_at DESC, `+other+` DESC
		 LIMIT $4`, userID, at, id, limit)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]FollowEdge, 0, limit)
	for rows.Next() {
		var e FollowEdge
		if err := rows.Scan(&e.Author.ID, &e.Author.Username, &e.Author.FullName, &e.Author.AvatarURL,
			&e.Author.Verified, &e.Author.FollowerCount, &e.Author.Status,
			&e.Author.FrameKey, &e.Author.FrameMime, &e.Author.BadgeKey, &e.Author.BadgeMime,
			&e.Author.SentCoins, &e.Author.ReceivedCoins, &e.CreatedAt); err != nil {
			return nil, "", err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		next = followCursor(out[len(out)-1])
	}
	return out, next, nil
}

// SearchUsers finds people by username prefix, exact email, or full-name word
// prefix. Three index probes merged in memory — never a LIKE scan. Results are
// ordered by follower count so the account people are looking for comes first.
func (s *Store) SearchUsers(ctx context.Context, q string, limit int) ([]Author, error) {
	q = strings.TrimSpace(strings.TrimPrefix(q, "@"))
	if q == "" {
		return []Author{}, nil
	}
	if limit <= 0 || limit > 30 {
		limit = 20
	}
	seen := map[int64]bool{}
	out := make([]Author, 0, limit)
	add := func(rows pgx.Rows, err error) error {
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAuthor(rows)
			if err != nil {
				return err
			}
			if !seen[a.ID] {
				seen[a.ID] = true
				out = append(out, a)
			}
		}
		return rows.Err()
	}
	const from = ` FROM users u LEFT JOIN profiles p ON p.user_id = u.id `

	// Exact email: only when it looks like one; the unique index answers it.
	if strings.ContainsRune(q, '@') {
		if err := add(s.pool.Query(ctx, `SELECT `+authorCols+from+`WHERE u.email = $1`, q)); err != nil {
			return nil, err
		}
	}
	// Username prefix as a btree range on the citext unique index. Usernames are
	// [a-z0-9._], all below '~', so q..q~ is exactly "starts with q".
	lower := strings.ToLower(q)
	if err := add(s.pool.Query(ctx,
		`SELECT `+authorCols+from+`WHERE u.username >= $1 AND u.username < $2
		 ORDER BY u.follower_count DESC LIMIT $3`, lower, lower+"~", limit)); err != nil {
		return nil, err
	}
	// Full-name word prefixes through the GIN tsvector: "sa ma" → sa:* & ma:*.
	words := strings.Fields(lower)
	if len(words) > 0 && len(out) < limit {
		terms := make([]string, 0, len(words))
		for _, w := range words {
			w = strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
					return r
				}
				return -1
			}, w)
			if w != "" {
				terms = append(terms, w+":*")
			}
		}
		if len(terms) > 0 {
			if err := add(s.pool.Query(ctx,
				`SELECT `+authorCols+from+`WHERE to_tsvector('simple', coalesce(p.full_name,'')) @@ to_tsquery('simple', $1)
				 ORDER BY u.follower_count DESC LIMIT $2`, strings.Join(terms, " & "), limit)); err != nil {
				return nil, err
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
