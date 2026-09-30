package store

import (
	"context"
	"strconv"
)

// Ban subject types.
const (
	BanUser    int16 = 1
	BanDevice  int16 = 2
	BanEmail   int16 = 3
	BanIP      int16 = 4
	BanCountry int16 = 5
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

// UserBanKey renders a user id as a ban subject key.
func UserBanKey(userID int64) string { return strconv.FormatInt(userID, 10) }
