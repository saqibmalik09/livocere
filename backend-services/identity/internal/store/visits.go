package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// VisitWindow is how long one person's visit counts for. Inside it, the same
// viewer re-opening the profile keeps the row fresh but does not move the
// counter: the number is "people who came by", not "times a screen was opened",
// which is the only version of it that cannot be farmed by pull-to-refresh.
const VisitWindow = 12 * time.Hour

// VisitEdge is one row of the "who viewed your profile" list.
type VisitEdge struct {
	Author Author
	Visits int32
	LastAt time.Time
}

// RecordVisit notes that viewerID opened ownerID's profile.
//
// The pair row is always touched (so the list order is the truth) while the
// owner's counter only moves when this viewer has been away longer than
// [VisitWindow]. counted says which of the two happened, so the caller knows
// whether there is anything to publish.
func (s *Store) RecordVisit(ctx context.Context, ownerID, viewerID int64) (views int64, counted bool, err error) {
	if ownerID == viewerID || ownerID <= 0 || viewerID <= 0 {
		return 0, false, nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// One statement, and the CTE reads the row as it was before the upsert: the
	// previous visit time is what decides whether this one counts.
	var previous *time.Time
	if err := tx.QueryRow(ctx,
		`WITH prev AS (
		     SELECT last_at FROM profile_visits WHERE owner_id = $1 AND viewer_id = $2
		 ), up AS (
		     INSERT INTO profile_visits (owner_id, viewer_id) VALUES ($1, $2)
		     ON CONFLICT (owner_id, viewer_id) DO UPDATE
		        SET last_at = now(), visits = profile_visits.visits + 1
		     RETURNING 1
		 )
		 SELECT (SELECT last_at FROM prev) FROM up`,
		ownerID, viewerID).Scan(&previous); err != nil {
		if noRows(err) {
			return 0, false, ErrNotFound
		}
		return 0, false, err
	}
	counted = previous == nil || time.Since(*previous) >= VisitWindow
	if !counted {
		return 0, false, tx.Commit(ctx)
	}
	if err := tx.QueryRow(ctx,
		`UPDATE users SET profile_views = profile_views + 1 WHERE id = $1 RETURNING profile_views`,
		ownerID).Scan(&views); err != nil {
		if noRows(err) {
			return 0, false, ErrNotFound
		}
		return 0, false, err
	}
	return views, true, tx.Commit(ctx)
}

// visitCursor encodes the keyset position as "<unix-nanos>_<viewer-id>".
func visitCursor(e VisitEdge) string {
	return strconv.FormatInt(e.LastAt.UnixNano(), 10) + "_" + strconv.FormatInt(e.Author.ID, 10)
}

// ListVisitors pages ownerID's visitors from `since` onward, newest first.
func (s *Store) ListVisitors(ctx context.Context, ownerID int64, since time.Time, cursor string, limit int) ([]VisitEdge, string, error) {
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
		`SELECT `+authorCols+`, v.visits, v.last_at
		 FROM profile_visits v
		 JOIN users u ON u.id = v.viewer_id
		 LEFT JOIN profiles p ON p.user_id = u.id
		 WHERE v.owner_id = $1 AND v.last_at >= $2 AND (v.last_at, v.viewer_id) < ($3, $4)
		 ORDER BY v.last_at DESC, v.viewer_id DESC
		 LIMIT $5`, ownerID, since, at, id, limit)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := make([]VisitEdge, 0, limit)
	for rows.Next() {
		var e VisitEdge
		if err := rows.Scan(&e.Author.ID, &e.Author.Username, &e.Author.FullName, &e.Author.AvatarURL,
			&e.Author.Verified, &e.Author.FollowerCount, &e.Author.Status,
			&e.Author.FrameKey, &e.Author.FrameMime, &e.Author.BadgeKey, &e.Author.BadgeMime,
			&e.Author.SentCoins, &e.Author.ReceivedCoins, &e.Visits, &e.LastAt); err != nil {
			return nil, "", err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		next = visitCursor(out[len(out)-1])
	}
	return out, next, nil
}
