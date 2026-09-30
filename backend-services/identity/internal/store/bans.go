package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"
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
	BanPost     int16 = 8 // subject_key = user id — cannot create posts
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

// RestrictionMessage is the sentence shown in the app when an action is blocked.
// Times are human-readable (no RFC3339 / trailing Z).
func RestrictionMessage(action, reason string, until *time.Time) string {
	action = strings.TrimSpace(action)
	if action == "" {
		action = "do that"
	}
	reason = strings.TrimSpace(reason)
	var b strings.Builder
	b.WriteString("You are restricted from ")
	b.WriteString(action)
	if until != nil && !until.IsZero() {
		left := time.Until(*until)
		if left > 0 {
			b.WriteString(". Try again ")
			b.WriteString(spanLeftPhrase(left))
			b.WriteString(" (until ")
			b.WriteString(FormatUntilLocal(*until))
			b.WriteByte(')')
		} else {
			b.WriteString(". This restriction has expired — pull to refresh and try again")
		}
	} else {
		b.WriteString(" permanently")
	}
	if reason != "" {
		b.WriteString(". Reason: ")
		b.WriteString(reason)
	} else {
		b.WriteByte('.')
	}
	return b.String()
}

// FormatUntilLocal renders an expiry for people, e.g. "30 Sep 2026, 9:15 PM UTC".
func FormatUntilLocal(until time.Time) string {
	return until.UTC().Format("2 Jan 2006, 3:04 PM") + " UTC"
}

func spanLeftPhrase(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "in under a minute"
	case d < time.Hour:
		return fmt.Sprintf("in %d min", int(d.Minutes()+0.5))
	case d < 48*time.Hour:
		return fmt.Sprintf("in %d h", int(d.Hours()+0.5))
	default:
		return fmt.Sprintf("in %d days", int(d.Hours()/24+0.5))
	}
}

// UserIDByUsername resolves @name → id. Empty / unknown → 0, nil error.
func (s *Store) UserIDByUsername(ctx context.Context, username string) (int64, error) {
	username = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(username, "@")))
	if username == "" {
		return 0, nil
	}
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT id FROM users WHERE username = $1`, username).Scan(&id)
	if noRows(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

// SpanLeft is a short remaining-time phrase for UI chips.
func SpanLeft(until *time.Time) string {
	if until == nil {
		return "permanent"
	}
	d := time.Until(*until)
	if d <= 0 {
		return "expired"
	}
	switch {
	case d < time.Minute:
		return "under a minute left"
	case d < time.Hour:
		return fmt.Sprintf("%d min left", int(d.Minutes()+0.5))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h left", int(d.Hours()+0.5))
	default:
		return fmt.Sprintf("%d days left", int(d.Hours()/24+0.5))
	}
}
