package rewards

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// condNode is a validated ALL/ANY tree of registry leaves. Depth, group and
// leaf counts are capped: this is a campaign editor, not a language.
type condNode struct {
	Group    string // "all" | "any" | "" for a leaf
	Children []*condNode
	Type     string
	Op       string
	Window   string
	WindowN  int
	Num      float64
	Values   []string
	Roles    []string // roleList leaves (USER_ROLE_DAYS): the grants the number is judged against
}

type condJSON struct {
	All     []json.RawMessage `json:"all,omitempty"`
	Any     []json.RawMessage `json:"any,omitempty"`
	Type    string            `json:"type,omitempty"`
	Op      string            `json:"op,omitempty"`
	Window  string            `json:"window,omitempty"`
	WindowN int               `json:"window_n,omitempty"`
	Value   json.RawMessage   `json:"value,omitempty"`
	Roles   []string          `json:"roles,omitempty"`
}

// parseConditions validates against the registry. Empty / "{}" = none.
func parseConditions(raw json.RawMessage) (*condNode, error) {
	if len(strings.TrimSpace(string(raw))) == 0 || string(raw) == "{}" || string(raw) == "null" {
		return nil, nil
	}
	groups, leaves := 0, 0
	n, err := parseCondNode(raw, 1, &groups, &leaves)
	if err != nil {
		return nil, err
	}
	return n, nil
}

func parseCondNode(raw json.RawMessage, depth int, groups, leaves *int) (*condNode, error) {
	if depth > maxCondDepth {
		return nil, fmt.Errorf("conditions nest deeper than %d levels", maxCondDepth)
	}
	var j condJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("conditions are not valid JSON")
	}
	if len(j.All) > 0 || len(j.Any) > 0 {
		if len(j.All) > 0 && len(j.Any) > 0 {
			return nil, fmt.Errorf("a group is either all or any, not both")
		}
		*groups++
		if *groups > maxCondGroups {
			return nil, fmt.Errorf("more than %d condition groups", maxCondGroups)
		}
		n := &condNode{Group: "all"}
		kids := j.All
		if len(j.Any) > 0 {
			n.Group, kids = "any", j.Any
		}
		for _, k := range kids {
			c, err := parseCondNode(k, depth+1, groups, leaves)
			if err != nil {
				return nil, err
			}
			n.Children = append(n.Children, c)
		}
		return n, nil
	}
	spec, ok := condRegistry[j.Type]
	if !ok {
		return nil, fmt.Errorf("unknown condition type %q", j.Type)
	}
	*leaves++
	if *leaves > maxCondLeaves {
		return nil, fmt.Errorf("more than %d conditions", maxCondLeaves)
	}
	if !contains(spec.ops, j.Op) {
		return nil, fmt.Errorf("%s does not support operator %q", j.Type, j.Op)
	}
	win := j.Window
	if win == "" {
		win = WinPeriod
	}
	if !contains(spec.windows, win) {
		return nil, fmt.Errorf("%s does not support window %q", j.Type, win)
	}
	if (win == WinRollingHours || win == WinRollingDays) && j.WindowN <= 0 {
		return nil, fmt.Errorf("%s needs window_n for a rolling window", j.Type)
	}
	n := &condNode{Type: j.Type, Op: j.Op, Window: win, WindowN: j.WindowN}
	if spec.flag {
		// A yes/no rule: the only meaningful value is true ("must have it").
		// Accepted as JSON true or the string "true" so a hand-written policy
		// and the editor's output both parse.
		var b bool
		var s string
		if err := json.Unmarshal(j.Value, &b); err != nil {
			if err := json.Unmarshal(j.Value, &s); err != nil || s != "true" {
				return nil, fmt.Errorf("%s needs the value true", j.Type)
			}
			b = true
		}
		if !b {
			return nil, fmt.Errorf("%s needs the value true", j.Type)
		}
		n.Values = []string{"true"}
		return n, nil
	}
	if spec.roleList {
		// The number is judged against named grants: without roles the leaf
		// has nothing to measure.
		seen := map[string]bool{}
		for _, r := range j.Roles {
			r = strings.TrimSpace(r)
			if r != "" && !seen[r] {
				seen[r] = true
				n.Roles = append(n.Roles, r)
			}
		}
		if len(n.Roles) == 0 {
			return nil, fmt.Errorf("%s needs at least one role", j.Type)
		}
	}
	if spec.numeric {
		var f float64
		if err := json.Unmarshal(j.Value, &f); err != nil || f < 0 {
			return nil, fmt.Errorf("%s needs a non-negative number", j.Type)
		}
		n.Num = f
	} else {
		var one string
		if err := json.Unmarshal(j.Value, &one); err == nil {
			n.Values = []string{one}
		} else if err := json.Unmarshal(j.Value, &n.Values); err != nil || len(n.Values) == 0 {
			return nil, fmt.Errorf("%s needs a value or a list", j.Type)
		}
	}
	return n, nil
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// typesIn flattens the leaf types (stored as condition_types for dirty routing).
func (n *condNode) typesIn(out map[string]bool) {
	if n == nil {
		return
	}
	if n.Group == "" {
		out[n.Type] = true
		return
	}
	for _, c := range n.Children {
		c.typesIn(out)
	}
}

func (n *condNode) dirtyMask() int {
	types := map[string]bool{}
	n.typesIn(types)
	m := 0
	for t := range types {
		m |= condRegistry[t].dirty
	}
	return m
}

// LeafState is the explainable outcome of one leaf.
type LeafState struct {
	Type     string   `json:"type"`
	Op       string   `json:"op"`
	Window   string   `json:"window"`
	WindowN  int      `json:"window_n,omitempty"`
	Required any      `json:"required"`
	Actual   any      `json:"actual"`
	Pass     bool     `json:"pass"`
	Reason   string   `json:"reason,omitempty"`
	Remain   float64  `json:"remaining,omitempty"`
	LevelNo  int      `json:"level_no,omitempty"` // set when the leaf belongs to one level's rules
	Roles    []string `json:"roles,omitempty"`    // roleList leaves: which grants the number was judged against
}

// evaluateFor judges the version tree and then the per-level tree of the
// threshold being decided. Trails concatenate (level leaves tagged with
// their level number); the first failing reason wins; a nil tree passes.
func (p *Policy) evaluateFor(in evalInput, thresholdMs int64) (bool, []LeafState, string, error) {
	pass, trail, reason, err := p.Cond.evaluate(in)
	if err != nil {
		return false, nil, "", err
	}
	lc := p.LevelCond(thresholdMs)
	if lc == nil {
		return pass, trail, reason, nil
	}
	lpass, ltrail, lreason, err := lc.evaluate(in)
	if err != nil {
		return false, nil, "", err
	}
	levelNo := p.LevelNo(thresholdMs)
	for i := range ltrail {
		ltrail[i].LevelNo = levelNo
	}
	trail = append(trail, ltrail...)
	if !lpass {
		if reason == "" {
			reason = lreason
		}
		pass = false
	}
	return pass, trail, reason, nil
}

// levelScheduleOpen reports whether a level may pay on business day d, and
// when it is closed, the first later label on which it opens (zero when no
// such day exists within a year — the row then simply expires at its
// deadline).
func levelScheduleOpen(l store.RewardLevel, d livetime.Day) (bool, livetime.Day) {
	if !levelHasSchedule(l) {
		return true, livetime.Day{}
	}
	open := func(x livetime.Day) bool {
		if l.ActiveFrom != nil && x.Before(livetime.DayFromDate(*l.ActiveFrom)) {
			return false
		}
		if l.ActiveUntil != nil && livetime.DayFromDate(*l.ActiveUntil).Before(x) {
			return false
		}
		if len(l.DaysOfWeek) > 0 && !containsDay(l.DaysOfWeek, int16(x.Weekday())) {
			return false
		}
		if len(l.DaysOfMonth) > 0 && !dayOfMonthMatches(l.DaysOfMonth, x) {
			return false
		}
		return true
	}
	if open(d) {
		return true, livetime.Day{}
	}
	if l.ActiveUntil != nil && livetime.DayFromDate(*l.ActiveUntil).Before(d) {
		return false, livetime.Day{} // closed for good
	}
	next := d.Next()
	for i := 0; i < 366; i++ {
		if open(next) {
			return false, next
		}
		next = next.Next()
	}
	return false, livetime.Day{}
}

// ConditionSnapshot answers gift/role/account questions for one user at
// `as_of`, caching each window so every campaign evaluates the same numbers
// with a bounded number of indexed queries.
type ConditionSnapshot struct {
	st      *store.Store
	cal     livetime.Calendar
	userID  int64
	asOf    time.Time
	windows map[string]giftWindow
	// diamonds caches the ladder's received-diamonds read per window: it
	// needs only that sum, never the distinct-peer counts a full window costs.
	diamonds map[string]int64
	// diamondsSince: when the daily cache started carrying diamonds
	// (reward.ladder_diamonds_since). Windows starting earlier read the
	// gift ledger instead — exact, and moot after one full cycle.
	diamondsSince time.Time
	roles         []string
	rolesOK       bool
	// roleSince caches, per set of slugs, the earliest instant the account
	// gained any of those roles (zero = holds none), for USER_ROLE_DAYS.
	roleSince map[string]time.Time
	created   time.Time
	hasUser   bool
	// face: the account's face-identity status (store.FaceVerifiedS = approved),
	// read once per evaluation and only when a FACE_VERIFIED rule asks.
	face   int16
	faceOK bool
	// purchased: lifetime coins bought (system top-up + seller receive).
	purchased   int64
	purchasedOK bool
	// hostLimitOpen: optional peer check for PEER_HOST_LIMIT_OPEN (set by Service).
	// true = host-paying campaigns still have capacity; false = capped.
	hostLimitOpen func(ctx context.Context) (bool, error)
}

type giftWindow struct {
	recvCoins, recvCount, sentCoins, sentCount int64
	uniqueGifters, uniqueRecips                int64
}

func newConditionSnapshot(st *store.Store, cal livetime.Calendar, userID int64, asOf, diamondsSince time.Time) *ConditionSnapshot {
	return &ConditionSnapshot{st: st, cal: cal, userID: userID, asOf: asOf, diamondsSince: diamondsSince, windows: map[string]giftWindow{}}
}

// window resolves a leaf's window into [from, to) bounded by as_of so a
// deadline evaluation never sees data newer than the deadline.
func (c *ConditionSnapshot) window(n *condNode, per Period) (time.Time, time.Time, bool) {
	to := c.asOf
	switch n.Window {
	case WinPeriod:
		if per.End.Before(to) {
			to = per.End
		}
		return per.Start, to, false
	case WinCurrentDay:
		d := c.cal.DayOf(c.asOf)
		return c.cal.Start(d), to, false
	case WinCalendarWeek:
		w := c.cal.WeekOf(c.cal.DayOf(c.asOf))
		return c.cal.Start(w), to, false
	case WinCalendarMonth:
		m := livetime.MonthOf(c.cal.DayOf(c.asOf))
		return c.cal.Start(m), to, false
	case WinLifetime:
		return lifetimeStart, to, false
	case WinRollingHours:
		return to.Add(-time.Duration(n.WindowN) * time.Hour), to, true
	case WinRollingDays:
		return to.Add(-time.Duration(n.WindowN) * 24 * time.Hour), to, true
	}
	return per.Start, to, false
}

func (c *ConditionSnapshot) gifts(ctx context.Context, n *condNode, per Period) (giftWindow, error) {
	from, to, rolling := c.window(n, per)
	key := from.Format(time.RFC3339Nano) + "|" + to.Format(time.RFC3339Nano)
	if w, ok := c.windows[key]; ok {
		return w, nil
	}
	var w giftWindow
	if rolling || !c.alignedToDays(from, to) {
		// Arbitrary bounds: the raw gift ledger answers exactly. Daily
		// aggregates cannot answer a rolling window.
		r, err := c.st.RewardGiftsRolling(ctx, c.userID, from, to, true)
		if err != nil {
			return w, err
		}
		s, err := c.st.RewardGiftsRolling(ctx, c.userID, from, to, false)
		if err != nil {
			return w, err
		}
		w = giftWindow{recvCoins: r.Coins, recvCount: r.Count, uniqueGifters: r.UniquePeers, sentCoins: s.Coins, sentCount: s.Count, uniqueRecips: s.UniquePeers}
	} else {
		fromD, toD := c.cal.DayOf(from), c.cal.DayOf(to.Add(-time.Millisecond))
		rows, err := c.st.RewardMetricsBetween(ctx, c.userID, fromD.Date(), toD.Date())
		if err != nil {
			return w, err
		}
		for _, r := range rows {
			w.recvCoins += r.ReceivedCoins
			w.recvCount += int64(r.ReceivedCount)
			w.sentCoins += r.SentCoins
			w.sentCount += int64(r.SentCount)
		}
		// Distinct peers across days: COUNT(DISTINCT), never a sum of dailies.
		ug, err := c.st.RewardUniquePeers(ctx, c.userID, fromD.Date(), toD.Date(), true)
		if err != nil {
			return w, err
		}
		ur, err := c.st.RewardUniquePeers(ctx, c.userID, fromD.Date(), toD.Date(), false)
		if err != nil {
			return w, err
		}
		w.uniqueGifters, w.uniqueRecips = int64(ug), int64(ur)
	}
	c.windows[key] = w
	return w, nil
}

// alignedToDays: both bounds fall on business-day boundaries (or `to` is
// as_of inside today, which the daily cache covers up to now).
func (c *ConditionSnapshot) alignedToDays(from, to time.Time) bool {
	if !c.cal.Start(c.cal.DayOf(from)).Equal(from) {
		return false
	}
	return to.Equal(c.asOf) || c.cal.Start(c.cal.DayOf(to)).Equal(to)
}

func (c *ConditionSnapshot) userRoles(ctx context.Context) ([]string, error) {
	if c.rolesOK {
		return c.roles, nil
	}
	roles, err := c.st.UserRoleSlugs(ctx, c.userID)
	if err != nil {
		return nil, err
	}
	c.roles, c.rolesOK = roles, true
	return roles, nil
}

// roleHeldSince is the earliest instant the account gained any of the given
// live roles (zero time = holds none of them), cached per slug set. One
// indexed read per distinct leaf, shared by every campaign this evaluation.
func (c *ConditionSnapshot) roleHeldSince(ctx context.Context, slugs []string) (time.Time, error) {
	key := strings.Join(slugs, "|")
	if t, ok := c.roleSince[key]; ok {
		return t, nil
	}
	t, err := c.st.RoleHeldSince(ctx, c.userID, slugs)
	if err != nil {
		return time.Time{}, err
	}
	if c.roleSince == nil {
		c.roleSince = map[string]time.Time{}
	}
	c.roleSince[key] = t
	return t, nil
}

var periodLeaf = &condNode{Window: WinPeriod}

// ladderInputs are the two numbers the gift-level ladder needs for one
// hour: diamonds received in the period (what the host was credited — the
// sender pays coins, the receiver sees diamonds, and the level thresholds
// are in the number the host sees) and the account age at `at`. One cached
// aggregate read + one cached user read per evaluation.
func (c *ConditionSnapshot) ladderInputs(ctx context.Context, per Period, at time.Time) (received int64, age time.Duration, err error) {
	received, err = c.receivedDiamonds(ctx, per)
	if err != nil {
		return 0, 0, err
	}
	created, err := c.accountCreated(ctx)
	if err != nil {
		return 0, 0, err
	}
	age = -1
	if !created.IsZero() {
		age = at.Sub(created)
	}
	return received, age, nil
}

// receivedDiamonds is the diamond sum of the period window: the daily cache
// when the bounds are day-aligned and the whole window postdates the cache
// carrying diamonds, else one indexed aggregate over the gift ledger
// (exact per-gift rounding). Cached per window.
func (c *ConditionSnapshot) receivedDiamonds(ctx context.Context, per Period) (int64, error) {
	from, to, rolling := c.window(periodLeaf, per)
	key := from.Format(time.RFC3339Nano) + "|" + to.Format(time.RFC3339Nano)
	if n, ok := c.diamonds[key]; ok {
		return n, nil
	}
	preCache := !c.diamondsSince.IsZero() && from.Before(c.diamondsSince)
	var n int64
	if rolling || preCache || !c.alignedToDays(from, to) {
		d, err := c.st.RewardDiamondsRolling(ctx, c.userID, from, to)
		if err != nil {
			return 0, err
		}
		n = d
	} else {
		fromD, toD := c.cal.DayOf(from), c.cal.DayOf(to.Add(-time.Millisecond))
		rows, err := c.st.RewardMetricsBetween(ctx, c.userID, fromD.Date(), toD.Date())
		if err != nil {
			return 0, err
		}
		for _, r := range rows {
			n += r.ReceivedDiamonds
		}
	}
	if c.diamonds == nil {
		c.diamonds = map[string]int64{}
	}
	c.diamonds[key] = n
	return n, nil
}

// faceVerified reports whether the account's face identity is approved —
// the same account-level status the face dashboard and the client's
// "face_verified" flag read (face_identities.status). One primary-key read,
// cached for the evaluation. Pending, in-review, duplicate, rejected and
// never-submitted all count as not verified.
func (c *ConditionSnapshot) faceVerified(ctx context.Context) (bool, error) {
	if !c.faceOK {
		st, err := c.st.FaceStatus(ctx, c.userID)
		if err != nil {
			return false, err
		}
		c.face, c.faceOK = st, true
	}
	return c.face == store.FaceVerifiedS, nil
}

// purchasedCoins is the lifetime sum of coins this account bought (system
// recharge + seller recharge). Cached once per evaluation.
func (c *ConditionSnapshot) purchasedCoins(ctx context.Context) (int64, error) {
	if c.purchasedOK {
		return c.purchased, nil
	}
	n, err := c.st.PurchasedCoinsLifetime(ctx, c.userID)
	if err != nil {
		return 0, err
	}
	c.purchased, c.purchasedOK = n, true
	return n, nil
}

func (c *ConditionSnapshot) accountCreated(ctx context.Context) (time.Time, error) {
	if c.hasUser {
		return c.created, nil
	}
	t, err := c.st.UserCreatedAt(ctx, c.userID)
	if err != nil {
		return time.Time{}, err
	}
	c.created, c.hasUser = t, true
	return t, nil
}

// evalInput is everything a leaf may look at. reachAt is the instant the
// threshold being judged was reached (zero in the HUD / pre-live sheet,
// where there is no threshold yet — those paths judge "as of now").
type evalInput struct {
	ctx     context.Context
	snap    *TimeSnapshot
	cs      *ConditionSnapshot
	pol     *Policy
	per     Period
	ver     Verified
	role    int16
	mode    int16
	reachAt time.Time
}

// evaluate walks the tree. Returns pass, the per-leaf trail and the first
// failing leaf's reason code.
func (n *condNode) evaluate(in evalInput) (bool, []LeafState, string, error) {
	if n == nil {
		return true, nil, "", nil
	}
	if n.Group == "" {
		st, err := evalLeaf(in, n)
		if err != nil {
			return false, nil, "", err
		}
		return st.Pass, []LeafState{st}, st.Reason, nil
	}
	var trail []LeafState
	pass := n.Group == "all"
	reason := ""
	for _, c := range n.Children {
		ok, t, r, err := c.evaluate(in)
		if err != nil {
			return false, nil, "", err
		}
		trail = append(trail, t...)
		if n.Group == "all" {
			if !ok {
				pass = false
				if reason == "" {
					reason = r
				}
			}
		} else if ok {
			pass = true
		} else if reason == "" {
			reason = r
		}
	}
	if pass {
		reason = ""
	}
	return pass, trail, reason, nil
}

func evalLeaf(in evalInput, n *condNode) (LeafState, error) {
	spec := condRegistry[n.Type]
	st := LeafState{Type: n.Type, Op: n.Op, Window: n.Window, WindowN: n.WindowN}
	num := func(actual float64) {
		st.Required, st.Actual = n.Num, actual
		switch n.Op {
		case OpGte:
			st.Pass = actual >= n.Num
			if !st.Pass {
				st.Remain = n.Num - actual
			}
		case OpLte:
			st.Pass = actual <= n.Num
		case OpEq:
			st.Pass = actual == n.Num
		}
	}
	set := func(actual string) {
		st.Required, st.Actual = n.Values, actual
		st.Pass = contains(n.Values, actual)
	}
	switch n.Type {
	case CondSessionTime:
		var best int64
		for _, ms := range in.ver.Sessions {
			if ms > best {
				best = ms
			}
		}
		num(float64(best))
	case CondLiveRole:
		set(roleName(in.role))
	case CondLiveMode:
		set(modeName(in.mode))
	case CondUserRole:
		roles, err := in.cs.userRoles(in.ctx)
		if err != nil {
			return st, err
		}
		st.Required, st.Actual = n.Values, roles
		for _, r := range roles {
			if contains(n.Values, r) {
				st.Pass = true
			}
		}
	case CondRoleDays:
		// Days the account has held any of the leaf's roles. Not holding the
		// role fails both directions: a tenure window is about having it.
		since, err := in.cs.roleHeldSince(in.ctx, n.Roles)
		if err != nil {
			return st, err
		}
		st.Roles = n.Roles
		if since.IsZero() {
			st.Required, st.Actual, st.Pass = n.Num, nil, false
		} else {
			days := in.cs.asOf.Sub(since).Hours() / 24
			num(float64(int64(days)))
		}
	case CondAccountAge:
		// Judged as of the hour being decided (reachAt), not whenever the
		// evaluation pass happens to run — a backlog hour reached inside the
		// new-signup window still reads as inside it, even if it is only
		// paid days later. Exact (unrounded) days from the business-day
		// start of signup: two campaigns gated at the same boundary number
		// (e.g. one "<= 7", one ">= 7") then split at that single instant,
		// not over the whole business day the old whole-day truncation gave
		// both campaigns at once.
		created, err := in.cs.accountCreated(in.ctx)
		if err != nil {
			return st, err
		}
		at := in.cs.asOf
		if !in.reachAt.IsZero() {
			at = in.reachAt
		}
		start := in.cs.cal.Start(in.cs.cal.DayOf(created))
		days := at.Sub(start).Hours() / 24
		num(days)
	case CondFaceVerified:
		ok, err := in.cs.faceVerified(in.ctx)
		if err != nil {
			return st, err
		}
		st.Required, st.Actual, st.Pass = true, ok, ok
	case CondPeerHostLimitOpen:
		ok := true
		if in.cs.hostLimitOpen != nil {
			var err error
			ok, err = in.cs.hostLimitOpen(in.ctx)
			if err != nil {
				return st, err
			}
		}
		st.Required, st.Actual, st.Pass = true, ok, ok
	case CondPurchasedCoins:
		n, err := in.cs.purchasedCoins(in.ctx)
		if err != nil {
			return st, err
		}
		num(float64(n))
	case CondQualifiedDays:
		per := in.per
		switch n.Window {
		case WinCalendarWeek:
			per = weekPeriod(in.cs.cal, in.cs.cal.DayOf(in.cs.asOf))
		case WinCalendarMonth:
			per = monthPeriod(in.cs.cal, in.cs.cal.DayOf(in.cs.asOf))
		}
		// The per-day minimum is the campaign's first threshold (or the
		// repeat interval): "at least X minutes on N days".
		minMs := in.pol.NextThreshold(0)
		num(float64(in.snap.QualifiedDays(in.pol, per, minMs)))
	default:
		if spec.needsGifts {
			w, err := in.cs.gifts(in.ctx, n, in.per)
			if err != nil {
				return st, err
			}
			switch n.Type {
			case CondReceivedValue:
				num(float64(w.recvCoins))
			case CondReceivedCount:
				num(float64(w.recvCount))
			case CondUniqueGifters:
				num(float64(w.uniqueGifters))
			case CondSentValue:
				num(float64(w.sentCoins))
			case CondSentCount:
				num(float64(w.sentCount))
			case CondUniqueRecipients:
				num(float64(w.uniqueRecips))
			}
		}
	}
	if !st.Pass {
		st.Reason = spec.reason
	}
	return st, nil
}

func roleName(r int16) string {
	switch r {
	case RoleHost:
		return "host"
	case RoleCohost:
		return "cohost"
	}
	return strconv.Itoa(int(r))
}

func modeName(m int16) string {
	switch m {
	case ModeAudio:
		return "audio"
	case ModeVideo:
		return "video"
	}
	return strconv.Itoa(int(m))
}
