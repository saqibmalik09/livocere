package store

import (
	"testing"
	"time"
)

func TestTeamPeriodWindow(t *testing.T) {
	// Wednesday 2026-11-04 UTC; default calendar is UTC midnight Monday.
	now := time.Date(2026, 11, 4, 15, 0, 0, 0, time.UTC)
	kind, from, to := TeamPeriodWindow("", now)
	if kind != TeamPeriodToday || from != "2026-11-04" || to != "2026-11-04" {
		t.Fatalf("today: got %s %s %s", kind, from, to)
	}
	kind, from, to = TeamPeriodWindow("week", now)
	if kind != TeamPeriodWeek || from != "2026-11-02" || to != "2026-11-04" {
		t.Fatalf("week: got %s %s %s", kind, from, to)
	}
	kind, from, to = TeamPeriodWindow("month", now)
	if kind != TeamPeriodMonth || from != "2026-11-01" || to != "2026-11-04" {
		t.Fatalf("month: got %s %s %s", kind, from, to)
	}
	kind, from, to = TeamPeriodWindow("YEAR", now)
	if kind != TeamPeriodToday {
		t.Fatalf("unknown period must clip to today, got %s", kind)
	}
}
