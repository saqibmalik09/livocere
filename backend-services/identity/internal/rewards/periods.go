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
//	cycle     c:2026-10-13:2026-10-16 (restart day, next restart day — both
//	          labels, so the key rebuilds its bounds without the version)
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

// cycleRule is a version's restart schedule: exactly one of the three is
// set (Validate enforces it). Restart days are business-calendar labels.
type cycleRule struct {
	Weekdays    []int16      // 0=Sunday..6=Saturday
	DaysOfMonth []int16      // 1..31; a day past the month's end means its last day
	EveryDays   int          // every N days …
	Anchor      livetime.Day // … counted from this label
}

func (r cycleRule) empty() bool {
	return len(r.Weekdays) == 0 && len(r.DaysOfMonth) == 0 && r.EveryDays <= 0
}

// isRestart reports whether label d opens a new cycle.
func (r cycleRule) isRestart(d livetime.Day) bool {
	switch {
	case len(r.Weekdays) > 0:
		return containsDay(r.Weekdays, int16(d.Weekday()))
	case len(r.DaysOfMonth) > 0:
		return dayOfMonthMatches(r.DaysOfMonth, d)
	case r.EveryDays > 0:
		return daysBetween(r.Anchor, d)%r.EveryDays == 0
	}
	return false
}

// dayOfMonthMatches treats a listed day beyond the month's length as the
// month's last day, so "31st" restarts on 30 April and 28/29 February.
func dayOfMonthMatches(days []int16, d livetime.Day) bool {
	if containsDay(days, int16(d.D)) {
		return true
	}
	last := livetime.NextMonth(d).Prev().D
	if d.D != last {
		return false
	}
	for _, x := range days {
		if int(x) > last {
			return true
		}
	}
	return false
}

// daysBetween is b - a in whole labels (negative when b precedes a).
func daysBetween(a, b livetime.Day) int {
	return int(b.Date().Sub(a.Date()).Hours() / 24)
}

// cycleBounds finds the restart label at or before d and the next one
// after it. The scan is bounded: a weekday rule repeats within 7 labels,
// days of month within 31, every-N within N; anything else is a developer
// error that falls back to a single-day cycle rather than spinning.
func (r cycleRule) cycleBounds(d livetime.Day) (start, next livetime.Day) {
	if r.EveryDays > 0 {
		k := floorDiv(daysBetween(r.Anchor, d), r.EveryDays)
		start = r.Anchor.AddDays(k * r.EveryDays)
		return start, start.AddDays(r.EveryDays)
	}
	const scan = 62
	start = d
	for i := 0; i < scan && !r.isRestart(start); i++ {
		start = start.Prev()
	}
	if !r.isRestart(start) {
		return d, d.Next()
	}
	next = d.Next()
	for i := 0; i < scan && !r.isRestart(next); i++ {
		next = next.Next()
	}
	if !r.isRestart(next) {
		return start, d.Next()
	}
	return start, next
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func cyclePeriod(cal livetime.Calendar, d livetime.Day, r cycleRule) Period {
	start, next := r.cycleBounds(d)
	return cycleBoundsPeriod(cal, start, next)
}

func cycleBoundsPeriod(cal livetime.Calendar, start, next livetime.Day) Period {
	return Period{Kind: PeriodCycle, Key: "c:" + start.String() + ":" + next.String(), Start: cal.Start(start), End: cal.Start(next), Day: start}
}

// periodFor builds the period containing `at` for a version. Session
// periods are built per session by the caller (one period per session key).
// Cycle periods need the version's schedule: see periodForPolicy.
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

// periodForPolicy is periodFor with the version's own restart schedule.
// created is the user's signup instant, consulted only for per-host cycles
// (each host's own week, anchored at signup + new-host days); zero degrades
// to a Monday-anchored week. Period keys stay self-describing
// (c:<start>:<next>), so stored keys rebuild without the version or user.
func periodForPolicy(cal livetime.Calendar, p *Policy, at time.Time, created time.Time) Period {
	if p.PeriodKind == PeriodCycle && p.CyclePerHost {
		return cyclePeriod(cal, cal.DayOf(at), cycleRule{EveryDays: p.perHostEvery(), Anchor: p.hostAnchor(cal, created)})
	}
	if p.PeriodKind == PeriodCycle && !p.cycle.empty() {
		return cyclePeriod(cal, cal.DayOf(at), p.cycle)
	}
	return periodFor(cal, p.PeriodKind, p.RollingDays, at)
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
	case strings.HasPrefix(key, "c:"):
		parts := strings.Split(key[2:], ":")
		if len(parts) != 2 {
			return Period{}, fmt.Errorf("bad cycle key %q", key)
		}
		start, err := livetime.ParseDay(parts[0])
		if err != nil {
			return Period{}, err
		}
		next, err := livetime.ParseDay(parts[1])
		if err != nil {
			return Period{}, err
		}
		if !start.Before(next) {
			return Period{}, fmt.Errorf("bad cycle key %q", key)
		}
		return cycleBoundsPeriod(cal, start, next), nil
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
