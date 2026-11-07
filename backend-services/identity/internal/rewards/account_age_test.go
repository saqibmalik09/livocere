package rewards

import (
	"testing"
	"time"

	"xani.dev/identity/internal/livetime"
)

// New Signup (age <= 7) and Weekly (age >= 7) are separate campaigns gated
// by ACCOUNT_AGE on the same boundary number. A backlog hour reached while
// still inside the signup window, but only paid (evaluated) days later,
// must keep reading as inside that window — not as whatever the account's
// age happens to be at the moment the sweeper finally gets to it.
func TestAccountAgeJudgedAtReachNotNow(t *testing.T) {
	cal := karachi(t)
	created := cal.Start(livetime.Day{Y: 2026, M: 3, D: 1}) // signs up at day start
	reachedDay6 := created.Add(6*24*time.Hour + time.Hour)  // inside the first 7 days
	evaluatedDay10 := created.Add(10 * 24 * time.Hour)      // a backlog sweep, days later

	cs := &ConditionSnapshot{cal: cal, asOf: evaluatedDay10, created: created, hasUser: true}
	newSignup := &condNode{Type: CondAccountAge, Op: OpLte, Num: 7}
	weekly := &condNode{Type: CondAccountAge, Op: OpGte, Num: 7}

	// Without reachAt (the old behaviour: judged "now"), the backlog hour
	// would read as 10 days old — New Signup would wrongly refuse it and
	// Weekly would wrongly accept it. With reachAt it must judge as of the
	// day the hour was actually reached.
	in := evalInput{cs: cs, reachAt: reachedDay6}
	st, err := evalLeaf(in, newSignup)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Pass {
		t.Fatalf("New Signup must still accept an hour reached inside its own window: %+v", st)
	}
	st, err = evalLeaf(in, weekly)
	if err != nil {
		t.Fatal(err)
	}
	if st.Pass {
		t.Fatalf("Weekly must not pay an hour reached inside the New Signup window: %+v", st)
	}

	// Sanity: without reachAt (HUD/pre-live projection), the leaf falls
	// back to "now" exactly like before this change.
	now := evalInput{cs: cs}
	st, err = evalLeaf(now, newSignup)
	if err != nil {
		t.Fatal(err)
	}
	if st.Pass {
		t.Fatalf("a live projection 10 days after signup must fail New Signup's <=7 rule: %+v", st)
	}
}

// Both campaigns configured at the same boundary (7) can only ever overlap
// at a single instant, never for the whole business day the old
// whole-day-truncated age gave them both.
func TestAccountAgeBoundaryIsAnInstantNotAWholeDay(t *testing.T) {
	cal := karachi(t)
	created := cal.Start(livetime.Day{Y: 2026, M: 3, D: 1})
	newSignup := &condNode{Type: CondAccountAge, Op: OpLte, Num: 7}
	weekly := &condNode{Type: CondAccountAge, Op: OpGte, Num: 7}

	pass := func(reach time.Time, n *condNode) bool {
		cs := &ConditionSnapshot{cal: cal, asOf: reach, created: created, hasUser: true}
		st, err := evalLeaf(evalInput{cs: cs, reachAt: reach}, n)
		if err != nil {
			t.Fatal(err)
		}
		return st.Pass
	}

	cut := created.Add(7 * 24 * time.Hour)
	justBefore := cut.Add(-time.Millisecond)
	justAfter := cut.Add(time.Millisecond)

	if !pass(justBefore, newSignup) || pass(justBefore, weekly) {
		t.Fatalf("just before the cut: only New Signup should pay")
	}
	if pass(justAfter, newSignup) || !pass(justAfter, weekly) {
		t.Fatalf("just after the cut: only Weekly should pay")
	}
	// Even an hour reached much earlier in business day 6 (not just the
	// final millisecond) must still fail Weekly's >=7 — the old
	// int64(days) truncation gave the ENTIRE 7th business day to both
	// campaigns; the exact-day comparison does not.
	midDay6 := created.Add(6*24*time.Hour + 12*time.Hour)
	if !pass(midDay6, newSignup) || pass(midDay6, weekly) {
		t.Fatalf("mid business-day 6 must belong to New Signup only")
	}
}
