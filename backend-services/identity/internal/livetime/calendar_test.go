package livetime

import (
	"testing"
	"time"
)

func mustCal(t *testing.T, tz, start, week string) Calendar {
	t.Helper()
	c, err := ParseCalendar(tz, start, week)
	if err != nil {
		t.Fatalf("ParseCalendar(%s,%s,%s): %v", tz, start, week, err)
	}
	return c
}

func sumMs(sl []Slice) int64 {
	var n int64
	for _, s := range sl {
		n += s.Ms
	}
	return n
}

func TestParseCalendar(t *testing.T) {
	if _, err := ParseCalendar("Mars/Olympus", "00:00", "monday"); err == nil {
		t.Fatal("unknown zone accepted")
	}
	for _, bad := range []string{"24:00", "9", "09:60", "ab:cd", "-1:00"} {
		if _, err := ParseDayStart(bad); err == nil {
			t.Fatalf("day start %q accepted", bad)
		}
	}
	if m, _ := ParseDayStart("21:30"); m != 21*60+30 {
		t.Fatalf("21:30 = %d", m)
	}
	if _, err := ParseWeekday("someday"); err == nil {
		t.Fatal("bad weekday accepted")
	}
	c := mustCal(t, "Asia/Karachi", "09:00", "sunday")
	if c.DayStartString() != "09:00" || c.WeekStart != time.Sunday {
		t.Fatalf("round trip: %+v", c)
	}
	if !DefaultCalendar().Same(mustCal(t, "", "", "")) {
		t.Fatal("empty settings must equal the default")
	}
}

func TestDayOfMidnightUTC(t *testing.T) {
	c := DefaultCalendar()
	at := time.Date(2026, 10, 3, 23, 59, 59, 999_000_000, time.UTC)
	if d := c.DayOf(at); d != (Day{2026, 10, 3}) {
		t.Fatalf("23:59:59.999 → %v", d)
	}
	if d := c.DayOf(at.Add(time.Millisecond)); d != (Day{2026, 10, 4}) {
		t.Fatalf("00:00:00.000 → %v", d)
	}
	if s := c.Start(Day{2026, 10, 4}); !s.Equal(time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("start %v", s)
	}
}

func TestDayOfLateStart(t *testing.T) {
	// Day starts at 21:00 Karachi (UTC+5, no DST).
	c := mustCal(t, "Asia/Karachi", "21:00", "monday")
	loc := c.Loc
	cases := []struct {
		at   time.Time
		want Day
	}{
		{time.Date(2026, 10, 3, 20, 59, 59, 0, loc), Day{2026, 10, 2}},
		{time.Date(2026, 10, 3, 21, 0, 0, 0, loc), Day{2026, 10, 3}},
		{time.Date(2026, 10, 4, 3, 0, 0, 0, loc), Day{2026, 10, 3}},
		{time.Date(2026, 10, 4, 20, 59, 59, 0, loc), Day{2026, 10, 3}},
		{time.Date(2026, 10, 4, 21, 0, 0, 0, loc), Day{2026, 10, 4}},
		// Month boundary.
		{time.Date(2026, 11, 1, 1, 0, 0, 0, loc), Day{2026, 10, 31}},
	}
	for _, tc := range cases {
		if got := c.DayOf(tc.at); got != tc.want {
			t.Errorf("DayOf(%v) = %v want %v", tc.at, got, tc.want)
		}
	}
	// A day is exactly 24h here.
	d := Day{2026, 10, 3}
	if got := c.End(d).Sub(c.Start(d)); got != 24*time.Hour {
		t.Fatalf("day length %v", got)
	}
}

func TestDayOfEarlyStartUTCView(t *testing.T) {
	// 09:00 Karachi = 04:00 UTC. A segment at 03:59:59 UTC belongs to the
	// previous label; the same wall instant viewed from UTC must agree.
	c := mustCal(t, "Asia/Karachi", "09:00", "monday")
	at := time.Date(2026, 10, 3, 3, 59, 59, 0, time.UTC)
	if d := c.DayOf(at); d != (Day{2026, 10, 2}) {
		t.Fatalf("03:59:59Z → %v", d)
	}
	if d := c.DayOf(at.Add(time.Second)); d != (Day{2026, 10, 3}) {
		t.Fatalf("04:00:00Z → %v", d)
	}
}

func TestDaySlicesSumExactly(t *testing.T) {
	cals := []Calendar{
		DefaultCalendar(),
		mustCal(t, "Asia/Karachi", "09:00", "monday"),
		mustCal(t, "Asia/Karachi", "21:00", "monday"),
		mustCal(t, "Europe/Berlin", "00:00", "monday"),
		mustCal(t, "America/New_York", "03:30", "sunday"),
	}
	starts := []time.Time{
		time.Date(2026, 10, 3, 22, 17, 5, 123_000_000, time.UTC),
		time.Date(2026, 10, 24, 23, 0, 0, 500_000_000, time.UTC), // across EU DST end (Oct 25 2026 03:00 CEST)
		time.Date(2026, 3, 28, 22, 30, 0, 0, time.UTC),            // across EU DST start (Mar 29 2026)
		time.Date(2026, 11, 1, 4, 0, 0, 7_000_000, time.UTC),       // across US DST end (Nov 1 2026 06:00Z)
		time.Date(2026, 12, 31, 23, 59, 59, 999_000_000, time.UTC),
	}
	durs := []time.Duration{time.Millisecond, 999 * time.Millisecond, 5 * time.Minute, 3*time.Hour + 1, 11*time.Hour + 59*time.Minute + 59*time.Second + 999*time.Millisecond, 12 * time.Hour}
	for _, c := range cals {
		for _, from := range starts {
			for _, d := range durs {
				to := from.Add(d)
				sl := c.DaySlices(from, to)
				if len(sl) == 0 {
					t.Fatalf("%s: no slices for %v+%v", c.Loc, from, d)
				}
				if got, want := sumMs(sl), d.Milliseconds(); got != want {
					t.Fatalf("%s %v+%v: slices sum %d want %d (%+v)", c.Loc, from, d, got, want, sl)
				}
				if !sl[0].From.Equal(from) || !sl[len(sl)-1].To.Equal(to) {
					t.Fatalf("%s: slice bounds %v..%v want %v..%v", c.Loc, sl[0].From, sl[len(sl)-1].To, from, to)
				}
				for i := 1; i < len(sl); i++ {
					if !sl[i].From.Equal(sl[i-1].To) {
						t.Fatalf("%s: slices not contiguous at %d", c.Loc, i)
					}
					if !sl[i-1].Day.Before(sl[i].Day) || sl[i-1].Day.Next() != sl[i].Day {
						t.Fatalf("%s: labels not consecutive: %v → %v", c.Loc, sl[i-1].Day, sl[i].Day)
					}
					if c.DayOf(sl[i].From) != sl[i].Day {
						t.Fatalf("%s: slice %d labelled %v but DayOf(from)=%v", c.Loc, i, sl[i].Day, c.DayOf(sl[i].From))
					}
				}
				for _, s := range sl {
					if s.Ms < 0 || s.To.Before(s.From) {
						t.Fatalf("%s: negative slice %+v", c.Loc, s)
					}
				}
			}
		}
	}
}

func TestDaySlicesSingleDay(t *testing.T) {
	c := DefaultCalendar()
	from := time.Date(2026, 10, 3, 10, 0, 0, 0, time.UTC)
	sl := c.DaySlices(from, from.Add(50*time.Minute))
	if len(sl) != 1 || sl[0].Day != (Day{2026, 10, 3}) || sl[0].Ms != 50*60*1000 {
		t.Fatalf("%+v", sl)
	}
	if c.DaySlices(from, from) != nil || c.DaySlices(from, from.Add(-time.Second)) != nil {
		t.Fatal("empty / inverted ranges must yield nil")
	}
}

func TestDaySlicesSplitsAtExactBoundary(t *testing.T) {
	c := mustCal(t, "Asia/Karachi", "09:00", "monday")
	boundary := c.Start(Day{2026, 10, 3}) // 09:00 PKT = 04:00Z
	sl := c.DaySlices(boundary.Add(-time.Second), boundary.Add(time.Second))
	if len(sl) != 2 || sl[0].Ms != 1000 || sl[1].Ms != 1000 || sl[0].Day != (Day{2026, 10, 2}) || sl[1].Day != (Day{2026, 10, 3}) {
		t.Fatalf("%+v", sl)
	}
	// Ending exactly on the boundary yields one slice, no zero-length tail.
	sl = c.DaySlices(boundary.Add(-time.Second), boundary)
	if len(sl) != 1 || sl[0].Ms != 1000 {
		t.Fatalf("%+v", sl)
	}
}

func TestDSTDayLength(t *testing.T) {
	c := mustCal(t, "Europe/Berlin", "00:00", "monday")
	// 2026-03-29 is 23h long, 2026-10-25 is 25h long in Berlin.
	if got := c.End(Day{2026, 3, 29}).Sub(c.Start(Day{2026, 3, 29})); got != 23*time.Hour {
		t.Fatalf("spring day %v", got)
	}
	if got := c.End(Day{2026, 10, 25}).Sub(c.Start(Day{2026, 10, 25})); got != 25*time.Hour {
		t.Fatalf("autumn day %v", got)
	}
	// A 12h segment across the autumn fold still sums to 12h of slices.
	from := time.Date(2026, 10, 24, 20, 0, 0, 0, c.Loc)
	if got := sumMs(c.DaySlices(from, from.Add(12*time.Hour))); got != 12*3600*1000 {
		t.Fatalf("across fold %d", got)
	}
}

func TestWeekOf(t *testing.T) {
	mon := mustCal(t, "UTC", "00:00", "monday")
	sun := mustCal(t, "UTC", "00:00", "sunday")
	sat := Day{2026, 10, 3} // Saturday
	if w := mon.WeekOf(sat); w != (Day{2026, 9, 28}) {
		t.Fatalf("monday-week of Sat Oct 3 = %v", w)
	}
	if w := sun.WeekOf(sat); w != (Day{2026, 9, 27}) {
		t.Fatalf("sunday-week of Sat Oct 3 = %v", w)
	}
	if w := sun.WeekOf(Day{2026, 10, 4}); w != (Day{2026, 10, 4}) {
		t.Fatalf("sunday-week of Sun Oct 4 = %v", w)
	}
}

func TestDayArithmetic(t *testing.T) {
	d := Day{2026, 12, 31}
	if d.Next() != (Day{2027, 1, 1}) || d.Next().Prev() != d || d.AddDays(31) != (Day{2027, 1, 31}) {
		t.Fatalf("next/prev/add")
	}
	if MonthOf(Day{2026, 2, 17}) != (Day{2026, 2, 1}) || NextMonth(Day{2026, 12, 17}) != (Day{2027, 1, 1}) {
		t.Fatal("month")
	}
	p, err := ParseDay(" 2026-10-03 ")
	if err != nil || p != (Day{2026, 10, 3}) || p.String() != "2026-10-03" {
		t.Fatalf("parse %v %v", p, err)
	}
	if _, err := ParseDay("2026-13-01"); err == nil {
		t.Fatal("bad month accepted")
	}
	if DayFromDate(p.Date()) != p {
		t.Fatal("DATE round trip")
	}
}
