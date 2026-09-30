package store

import (
	"context"
	"strconv"
	"time"
)

// Ban subject types.
const (
	BanUser     int16 = 1
	BanDevice   int16 = 2
	BanEmail    int16 = 3
	BanIP       int16 = 4
	BanCountry  int16 = 5
	BanGoLive   int16 = 6 // subject_key = user id — cannot start a live
	BanJoinLive int16 = 7 // subject_key = user id — cannot join others' lives
)

// ActiveBan returns the ban reason if the subject is currently banned.
// Single partial-unique-index lookup; expired timed bans are filtered inline.
func (s *Store) ActiveBan(ctx context.Context, subjectType int16, subjectKey string) (string, bool, error) {
	var reason string
	err := s.pool.QueryRow(ctx,
		`SELECT reason FROM bans
		 WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL
		   AND ("until" IS NULL OR "until" > now())`,
		subjectType, subjectKey,
	).Scan(&reason)
	if noRows(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return reason, true, nil
}

// ActiveBanOfType returns the active ban of a given type for a user id key.
func (s *Store) ActiveBanOfType(ctx context.Context, subjectType int16, userID int64) (reason string, until *time.Time, ok bool, err error) {
	var r string
	var u *time.Time
	err = s.pool.QueryRow(ctx,
		`SELECT reason, "until" FROM bans
		 WHERE subject_type = $1 AND subject_key = $2 AND lifted_at IS NULL
		   AND ("until" IS NULL OR "until" > now())
		 LIMIT 1`,
		subjectType, UserBanKey(userID),
	).Scan(&r, &u)
	if noRows(err) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	return r, u, true, nil
}

// UserBanKey renders a user id as a ban subject key.
func UserBanKey(userID int64) string { return strconv.FormatInt(userID, 10) }
