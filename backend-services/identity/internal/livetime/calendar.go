package livetime

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	// The accounting calendar must resolve IANA zones on any image, including
	// a scratch container without /usr/share/zoneinfo; a silent fallback to
	// UTC would relabel every host's day.
	_ "time/tzdata"
)

// Calendar is the accounting day: a timezone and the local wall-clock minute
// the day starts at. Accounting day D covers [D day_start, D+1 day_start) in
// Loc. Every daily / weekly / monthly figure in the system goes through this
// type and nothing else — no SQL DATE(), no DATE_TRUNC, one implementation.
type Calendar struct {
	Loc         *time.Location
	DayStartMin int          // minutes after local midnight (0..1439)
	WeekStart   time.Weekday // the first day of a week
}

// DefaultCalendar is UTC, midnight, Monday.
func DefaultCalendar() Calendar { return Calendar{Loc: time.UTC, DayStartMin: 0, WeekStart: time.Monday} }

// ParseCalendar validates the three settings. tz is an IANA name, dayStart
// "HH:MM", weekStart a lowercase English weekday name.
func ParseCalendar(tz, dayStart, weekStart string) (Calendar, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		tz = "UTC"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return Calendar{}, fmt.Errorf("unknown timezone %q", tz)
	}
	mins, err := ParseDayStart(dayStart)
	if err != nil {
		return Calendar{}, err
	}
	wd, err := ParseWeekday(weekStart)
	if err != nil {
		return Calendar{}, err
	}
	return Calendar{Loc: loc, DayStartMin: mins, WeekStart: wd}, nil
}

// ParseDayStart turns "HH:MM" into minutes after midnight.
func ParseDayStart(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, fmt.Errorf("day start must be HH:MM")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("day start must be HH:MM")
	}
	return h*60 + m, nil
}

// ParseWeekday accepts "monday" … "sunday" (case-insensitive); empty = Monday.
func ParseWeekday(s string) (time.Weekday, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "monday", "mon":
		return time.Monday, nil
	case "sunday", "sun":
		return time.Sunday, nil
	case "saturday", "sat":
		return time.Saturday, nil
	case "tuesday", "tue":
		return time.Tuesday, nil
	case "wednesday", "wed":
		return time.Wednesday, nil
	case "thursday", "thu":
		return time.Thursday, nil
	case "friday", "fri":
		return time.Friday, nil
	}
	return 0, fmt.Errorf("unknown week start %q", s)
}

// DayStartString formats the minute back to "HH:MM".
func (c Calendar) DayStartString() string {
	return fmt.Sprintf("%02d:%02d", c.DayStartMin/60, c.DayStartMin%60)
}

// Same reports whether two calendars produce identical day labels.
func (c Calendar) Same(o Calendar) bool {
	return c.Loc.String() == o.Loc.String() && c.DayStartMin == o.DayStartMin && c.WeekStart == o.WeekStart
}

// Day is an accounting-day label: a calendar date, no time. Stored as DATE.
type Day struct{ Y, M, D int }

// DayOf returns the label of the accounting day containing t.
func (c Calendar) DayOf(t time.Time) Day {
	local := t.In(c.Loc)
	// Shift back by the day-start offset in local wall-clock terms: a day
	// starting at 09:00 labels 08:59 with the previous date.
	y, m, d := local.Date()
	start := time.Date(y, m, d, c.DayStartMin/60, c.DayStartMin%60, 0, 0, c.Loc)
	if local.Before(start) {
		y, m, d = start.AddDate(0, 0, -1).Date()
	}
	return Day{y, int(m), d}
}

// Start is the instant accounting day d begins.
func (c Calendar) Start(d Day) time.Time {
	return time.Date(d.Y, time.Month(d.M), d.D, c.DayStartMin/60, c.DayStartMin%60, 0, 0, c.Loc)
}

// End is the instant accounting day d ends (= Start of the next day).
func (c Calendar) End(d Day) time.Time { return c.Start(d.Next()) }

// Next / Prev step one label.
func (d Day) Next() Day { return dayFromTime(d.midnightUTC().AddDate(0, 0, 1)) }
func (d Day) Prev() Day { return dayFromTime(d.midnightUTC().AddDate(0, 0, -1)) }

// AddDays steps n labels.
func (d Day) AddDays(n int) Day { return dayFromTime(d.midnightUTC().AddDate(0, 0, n)) }

// Date is the label as a UTC midnight time, what pgx wants for a DATE column.
func (d Day) Date() time.Time { return d.midnightUTC() }

// String is YYYY-MM-DD.
func (d Day) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Y, d.M, d.D) }

// IsZero reports an unset label.
func (d Day) IsZero() bool { return d.Y == 0 }

// Before orders labels.
func (d Day) Before(o Day) bool {
	if d.Y != o.Y {
		return d.Y < o.Y
	}
	if d.M != o.M {
		return d.M < o.M
	}
	return d.D < o.D
}

// Weekday of the label.
func (d Day) Weekday() time.Weekday { return d.midnightUTC().Weekday() }

func (d Day) midnightUTC() time.Time { return time.Date(d.Y, time.Month(d.M), d.D, 0, 0, 0, 0, time.UTC) }

func dayFromTime(t time.Time) Day {
	y, m, d := t.Date()
	return Day{y, int(m), d}
}

// DayFromDate turns a DATE column value back into a label.
func DayFromDate(t time.Time) Day { return dayFromTime(t.UTC()) }

// ParseDay reads YYYY-MM-DD.
func ParseDay(s string) (Day, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return Day{}, fmt.Errorf("day must be YYYY-MM-DD")
	}
	return dayFromTime(t), nil
}

// MonthOf is the first label of the month d belongs to.
func MonthOf(d Day) Day { return Day{d.Y, d.M, 1} }

// NextMonth is the first label of the following month.
func NextMonth(d Day) Day { return dayFromTime(time.Date(d.Y, time.Month(d.M)+1, 1, 0, 0, 0, 0, time.UTC)) }

// WeekOf is the first label of the week d belongs to under this calendar.
func (c Calendar) WeekOf(d Day) Day {
	back := (int(d.Weekday()) - int(c.WeekStart) + 7) % 7
	return d.AddDays(-back)
}

// Slice is the part of a segment that falls on one accounting day.
type Slice struct {
	Day  Day
	From time.Time
	To   time.Time
	// Ms is the slice's whole milliseconds, measured as offsets from the
	// segment start so the slices of one segment always sum exactly to its
	// duration_ms (floors telescope; nothing is lost at a boundary).
	Ms int64
}

// DaySlices splits [from, to) at accounting-day boundaries. A segment
// entirely inside one day yields one slice. Empty when to <= from.
func (c Calendar) DaySlices(from, to time.Time) []Slice {
	if !to.After(from) {
		return nil
	}
	msAt := func(t time.Time) int64 { return t.Sub(from).Milliseconds() }
	var out []Slice
	cur := from
	for cur.Before(to) {
		d := c.DayOf(cur)
		end := c.End(d)
		if !end.After(cur) {
			// Defensive: a DST fold could make End(d) <= cur for one instant;
			// step to the next label rather than loop forever.
			d = d.Next()
			end = c.End(d)
		}
		if end.After(to) {
			end = to
		}
		out = append(out, Slice{Day: d, From: cur, To: end, Ms: msAt(end) - msAt(cur)})
		cur = end
	}
	return out
}

// Window is [Start(from), End(to)) for a label range.
func (c Calendar) Window(from, to Day) (time.Time, time.Time) { return c.Start(from), c.End(to) }

// Describe is the human line the app and dashboard show: "Day resets at
// 09:00 PKT". Empty for the UTC-midnight default.
func (c Calendar) Describe(now time.Time) string {
	if c.Loc == time.UTC && c.DayStartMin == 0 {
		return ""
	}
	abbr, _ := now.In(c.Loc).Zone()
	return "Day resets at " + c.DayStartString() + " " + abbr
}
