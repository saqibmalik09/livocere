package rewards

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
)

// Period is one window a campaign is judged over. Keys are canonical and
// frozen: a key never changes once written to a row.
//
//	session   s:r:<room_id> (host)   s:s:<seat_row> (cohost)
//	day       d:2026-10-03
//	week      w:2026-09-29           (first label of the week)
//	month     m:2026-10
//	lifetime  life
//	rolling   r7:2026-10-03          (last N days ending on that label)
//
// Every label is a business-calendar day (livetime.Calendar), the same
// calendar My Live and the Live Time dashboard use, so a reward always lands
// on the day the time shows on.
type Period struct {
	Kind       string
	Key        string
	Start, End time.Time // [Start, End)
	Day        livetime.Day
	SessionKey string // session periods only
}

// SessionKey is the session identity of a piece of time: one broadcast
// for a host (`r:<room>`), one broadcast's stage for a co-host
// (`c:<room>`). Both halves of a session (closed segments and the open
// row) must produce the same key; closed segments carry no seat row, so
// the room is the anchor for everyone. Reconnects and re-sits inside the
// same broadcast are one session, which is what single_session means.
func SessionKey(role int16, roomID, _ int64) string {
	if role == RoleCohost {
		return "c:" + strconv.FormatInt(roomID, 10)
	}
	return "r:" + strconv.FormatInt(roomID, 10)
}

func dayPeriod(cal livetime.Calendar, d livetime.Day) Period {
	return Period{Kind: PeriodDay, Key: "d:" + d.String(), Start: cal.Start(d), End: cal.End(d), Day: d}
}

func weekPeriod(cal livetime.Calendar, d livetime.Day) Period {
	w := cal.WeekOf(d)
	return Period{Kind: PeriodWeek, Key: "w:" + w.String(), Start: cal.Start(w), End: cal.Start(w.AddDays(7)), Day: w}
}

func monthPeriod(cal livetime.Calendar, d livetime.Day) Period {
	m := livetime.MonthOf(d)
	return Period{Kind: PeriodMonth, Key: "m:" + fmt.Sprintf("%04d-%02d", m.Y, m.M), Start: cal.Start(m), End: cal.Start(livetime.NextMonth(m)), Day: m}
}

var lifetimeStart = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

func lifetimePeriod(cal livetime.Calendar, d livetime.Day) Period {
	// End is the end of the current day: the snapshot clips the open
	// segment at `at` anyway, and a closed end keeps DaySlices finite.
	return Period{Kind: PeriodLifetime, Key: "life", Start: lifetimeStart, End: cal.End(d), Day: d}
}

func rollingPeriod(cal livetime.Calendar, d livetime.Day, n int) Period {
	if n < 1 {
		n = 1
	}
	from := d.AddDays(-(n - 1))
	return Period{Kind: PeriodRolling, Key: fmt.Sprintf("r%d:%s", n, d.String()), Start: cal.Start(from), End: cal.End(d), Day: d}
}

func sessionPeriod(cal livetime.Calendar, key string, start, end time.Time) Period {
	return Period{Kind: PeriodSession, Key: "s:" + key, Start: start, End: end, Day: cal.DayOf(start), SessionKey: key}
}

// periodFor builds the period containing `at` for a version. Session
// periods are built per session by the caller (one period per session key).
func periodFor(cal livetime.Calendar, kind string, rollingDays int, at time.Time) Period {
	d := cal.DayOf(at)
	switch kind {
	case PeriodWeek:
		return weekPeriod(cal, d)
	case PeriodMonth:
		return monthPeriod(cal, d)
	case PeriodLifetime:
		return lifetimePeriod(cal, d)
	case PeriodRolling:
		return rollingPeriod(cal, d, rollingDays)
	default:
		return dayPeriod(cal, d)
	}
}

// ParsePeriodKey rebuilds a Period from its key (for the debugger and the
// reconciler, which revisit stored keys). Session keys need the session's
// own bounds, so they come back with zero Start/End.
func ParsePeriodKey(cal livetime.Calendar, key string) (Period, error) {
	switch {
	case key == "life":
		return Period{Kind: PeriodLifetime, Key: key, Start: lifetimeStart, End: time.Now().Add(24 * time.Hour)}, nil
	case strings.HasPrefix(key, "d:"):
		d, err := livetime.ParseDay(key[2:])
		if err != nil {
			return Period{}, err
		}
		return dayPeriod(cal, d), nil
	case strings.HasPrefix(key, "w:"):
		d, err := livetime.ParseDay(key[2:])
		if err != nil {
			return Period{}, err
		}
		return weekPeriod(cal, d), nil
	case strings.HasPrefix(key, "m:"):
		d, err := livetime.ParseDay(key[2:] + "-01")
		if err != nil {
			return Period{}, err
		}
		return monthPeriod(cal, d), nil
	case strings.HasPrefix(key, "r"):
		rest := key[1:]
		i := strings.IndexByte(rest, ':')
		if i <= 0 {
			return Period{}, fmt.Errorf("bad rolling key %q", key)
		}
		n, err := strconv.Atoi(rest[:i])
		if err != nil {
			return Period{}, fmt.Errorf("bad rolling key %q", key)
		}
		d, err := livetime.ParseDay(rest[i+1:])
		if err != nil {
			return Period{}, err
		}
		return rollingPeriod(cal, d, n), nil
	case strings.HasPrefix(key, "s:"):
		return Period{Kind: PeriodSession, Key: key, SessionKey: key[2:]}, nil
	}
	return Period{}, fmt.Errorf("unknown period key %q", key)
}

// IdemKey is the payment identity: no version, so one threshold in one
// period can never pay twice across versions.
func IdemKey(campaignID, userID int64, periodKey string, thresholdMs int64) string {
	return "rw:" + strconv.FormatInt(campaignID, 10) + ":" + strconv.FormatInt(userID, 10) + ":" + periodKey + ":" + strconv.FormatInt(thresholdMs, 10)
}
