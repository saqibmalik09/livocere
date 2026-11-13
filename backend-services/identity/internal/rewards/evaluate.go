package rewards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// EvalResult is what one evaluation of one user produced.
type EvalResult struct {
	At        time.Time
	Live      bool
	Counting  bool
	NextDue   time.Time // earliest projected threshold across campaigns (zero = none)
	Issued    []store.RewardLedgerRow
	Blocked   int
	Reached   int
	Campaigns []CampaignView

	// Role/mode to presume for a user who is not live right now (the
	// pre-live sheet asks "if I go live as audio host, am I eligible?").
	// Zero = host/video.
	assumeRole, assumeMode int16
}

// CampaignView is the per-campaign outcome, reused by progress / explain / debugger.
type CampaignView struct {
	Campaign    store.RewardCampaign
	Version     *Policy
	Period      Period
	Verified    Verified
	NextMs      int64
	RemainingMs int64
	NextAmount  int64
	NextAsset   string
	NextDueAt   time.Time
	Eligible    bool   // role/mode/conditions pass right now
	Reason      string // why not, when !Eligible
	Trail       []LeafState
	Pending     []store.RewardThreshold
	Count       int
	MaxTotal    int
	// Floor is the threshold treated as already consumed in this period by
	// reset_to_level_no (0 = none): levels at or below it are skipped, not owed.
	Floor int64
	// Consumed is the highest threshold already paid in this period (incl. Floor).
	Consumed int64
	// DayCount is the locked per-day issue counter (paid hours today for a
	// repeating reward); CapToday the tier's cap when a ladder applies.
	DayCount  int
	DayAmount int64
	// WeekCount / MonthCount / LastRewardAt: progress counters the HUD needs
	// so version caps (max per week/month, min interval) show the same
	// "not eligible" the issue path would refuse — never a teaser payout
	// that cannot pay.
	WeekCount    int
	MonthCount   int
	LastRewardAt *time.Time
	// Ladder is the resolved gift-level tier for the next hour (nil = no ladder).
	Ladder *TierResolution
	// Received coins in the period and account age, the ladder's inputs.
	Received   int64
	AccountAge time.Duration
	// TodayMs is today's business-day live time toward a daily target (set
	// only when the version has a QUALIFIED_DAYS condition — the "valid day"
	// style campaigns): how far today is, for a progress display instead of
	// a plain "not eligible" while the cycle is still running.
	TodayMs int64
}

type target struct {
	campaignID int64
	per        Period
	// current marks a period the ACTIVE policy generates right now (or a
	// live session of a session campaign). A target reconstructed only from
	// pending rows is a legacy period: its unresolved rows are still judged,
	// paid or expired, but no NEW thresholds mint there. Normally this is a
	// no-op (an ended period's verified time is frozen) — it matters when a
	// version changes the period shape (e.g. per-host cycle → calendar week)
	// and an old-shape period is still open: without the guard the same live
	// hour would mint in both the old and the new period and pay twice.
	current bool
}

// targetSet collects the periods one evaluation pass will judge, deduped by
// (campaign, period key). A key added both as the policy's current period
// and from a pending row stays current — current wins whatever the order —
// so a legacy period can never shadow the one that mints. spanStart tracks
// the earliest period start so the snapshot covers every target.
type targetSet struct {
	m         map[string]target
	spanStart time.Time
}

func newTargetSet(at time.Time) *targetSet {
	return &targetSet{m: map[string]target{}, spanStart: at}
}

func (ts *targetSet) add(cid int64, per Period, current bool) {
	k := fmt.Sprintf("%d|%s", cid, per.Key)
	if t, ok := ts.m[k]; ok {
		if current && !t.current {
			t.current = true
			ts.m[k] = t
		}
		return
	}
	ts.m[k] = target{campaignID: cid, per: per, current: current}
	ts.extendSpan(per.Start)
}

func (ts *targetSet) extendSpan(t time.Time) {
	if t.Before(ts.spanStart) {
		ts.spanStart = t
	}
}

// EvaluateUser is the single evaluation path for every driver. One
// authoritative `at` (database clock), one TimeSnapshot, one
// ConditionSnapshot; every campaign and pending threshold of the user is
// judged against the same numbers. dryRun computes views without writing.
func (s *Service) EvaluateUser(ctx context.Context, userID int64, source string, dryRun bool) (*EvalResult, error) {
	return s.evaluateUser(ctx, userID, source, dryRun, 0, 0)
}

// EvaluateUserAs is EvaluateUser for a user who is not live yet: the view
// presumes they go live with assumeRole/assumeMode (0 = host/video). Live
// users ignore the presumption; the open segment decides.
func (s *Service) EvaluateUserAs(ctx context.Context, userID int64, source string, dryRun bool, assumeRole, assumeMode int16) (*EvalResult, error) {
	return s.evaluateUser(ctx, userID, source, dryRun, assumeRole, assumeMode)
}

func (s *Service) evaluateUser(ctx context.Context, userID int64, source string, dryRun bool, assumeRole, assumeMode int16) (*EvalResult, error) {
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return nil, err
	}
	cal := s.time.Calendar()
	res := &EvalResult{At: at, assumeRole: assumeRole, assumeMode: assumeMode}

	pending, err := s.st.UserPendingThresholds(ctx, userID)
	if err != nil {
		return nil, err
	}
	// Targets: the current period of every active campaign plus every
	// period that still holds an unresolved row. Session campaigns get one
	// target per session touching today.
	ts := newTargetSet(at)
	addTarget := ts.add
	active := s.set.ActiveCampaigns(at)
	// Per-host cycles anchor at the user's signup day: one primary-key read,
	// and only when such a campaign is active. Accuracy over convenience —
	// a failed read must not write a wrong period key.
	var created time.Time
	for _, cid := range active {
		if cur := s.set.Current(cid, at); cur != nil && cur.CyclePerHost {
			c, err := s.st.UserCreatedAt(ctx, userID)
			if err != nil {
				return nil, err
			}
			created = c
			break
		}
	}
	// curPeriodKey is the campaign's own current period (non-session) by
	// campaign id: a legacy target paying a backlog hour shares its
	// day/week/month counters with this row, so the daily cap is one number
	// per campaign, never reset by crossing a cycle boundary.
	curPeriodKey := map[int64]string{}
	needSessions := false
	for _, cid := range active {
		cur := s.set.Current(cid, at)
		if cur == nil {
			continue
		}
		if cur.PeriodKind == PeriodSession {
			needSessions = true
			ts.extendSpan(cal.Start(cal.DayOf(at).Prev()))
			continue
		}
		per := periodForPolicy(cal, cur, at, created)
		curPeriodKey[cid] = per.Key
		addTarget(cid, per, true)
	}
	for _, row := range pending {
		per, err := ParsePeriodKey(cal, row.PeriodKey)
		if err != nil {
			continue
		}
		if per.Kind == PeriodSession {
			needSessions = true
			continue
		}
		addTarget(row.CampaignID, per, false)
	}
	// Lifetime periods read the whole ledger; everything else is bounded.
	// CountableSince = when the current calendar identity activated: live
	// before that is historical so a TZ change cannot remap old sessions
	// into today's period and pay hosts who never went live under it.
	snap, err := buildSnapshot(ctx, s.st, cal, userID, ts.spanStart, at, at, s.time.CountableSince(ctx))
	if err != nil {
		return nil, err
	}
	if snap.Overlaps > 0 && !dryRun {
		s.finding(ctx, store.RewardFinding{Kind: FindSegmentOverlap, Severity: 2, UserID: userID,
			Detail: jsonb(map[string]any{"clips": snap.Overlaps, "at": at})})
	}
	if needSessions {
		for _, cid := range active {
			cur := s.set.Current(cid, at)
			if cur == nil || cur.PeriodKind != PeriodSession {
				continue
			}
			for key, start := range snap.SessionStart {
				end := snap.SessionEnd[key]
				if end.Before(cal.Start(cal.DayOf(at).Prev())) {
					continue
				}
				addTarget(cid, sessionPeriod(cal, key, start, end), true)
			}
		}
		for _, row := range pending {
			if per, err := ParsePeriodKey(cal, row.PeriodKey); err == nil && per.Kind == PeriodSession {
				start, ok := snap.SessionStart[per.SessionKey]
				if !ok {
					continue
				}
				addTarget(row.CampaignID, sessionPeriod(cal, per.SessionKey, start, snap.SessionEnd[per.SessionKey]), false)
			}
		}
	}
	res.Live, res.Counting = snap.Open != nil, snap.Counting
	cs := newConditionSnapshot(s.st, cal, userID, at, s.diamondsSince())
	cs.hostLimitOpen = func(ctx context.Context) (bool, error) {
		hit, err := s.hostRewardLimitReachedForUser(ctx, userID, at)
		if err != nil {
			return false, err
		}
		return !hit, nil
	}

	var liveKey string
	var liveStart time.Time
	if snap.Open != nil {
		liveKey = SessionKey(snap.Open.Role, snap.Open.RoomID, snap.Open.SeatRow)
		liveStart = snap.SessionStart[liveKey]
	}

	for _, t := range ts.m {
		sessionStart := liveStart
		if t.per.Kind == PeriodSession {
			sessionStart = snap.SessionStart[t.per.SessionKey]
		}
		v := s.set.Resolve(t.campaignID, t.per.Start, sessionStart, at)
		view, err := s.evaluateTarget(ctx, snap, cs, t, v, at, source, dryRun, res, curPeriodKey[t.campaignID])
		if err != nil {
			return nil, err
		}
		if view != nil {
			res.Campaigns = append(res.Campaigns, *view)
			if !view.NextDueAt.IsZero() && (res.NextDue.IsZero() || view.NextDueAt.Before(res.NextDue)) {
				res.NextDue = view.NextDueAt
			}
		}
	}
	return res, nil
}

// evaluateTarget judges one campaign in one period. curPeriodKey is the
// campaign's own current (non-session) period key, when one exists — used
// only when t is a legacy period (t.current == false) so a backlog hour
// paid from an old cycle counts against the same day/week/month cap as the
// current cycle, instead of a fresh counter per cycle.
func (s *Service) evaluateTarget(ctx context.Context, snap *TimeSnapshot, cs *ConditionSnapshot, t target, v *Policy, at time.Time, source string, dryRun bool, res *EvalResult, curPeriodKey string) (*CampaignView, error) {
	cal := cs.cal
	userID := snap.UserID
	camp, _ := s.campaign(t.campaignID)
	view := &CampaignView{Campaign: camp, Version: v, Period: t.per}
	if v == nil {
		// No version can decide now: park pending rows with a reason so
		// nothing is silent, then stop.
		view.Reason = ReasonPolicyDisabled
		if dryRun {
			return view, nil
		}
		return view, s.blockPending(ctx, userID, t, ReasonPolicyDisabled, at)
	}
	ver := snap.Verified(v, t.per)
	view.Verified = ver
	view.MaxTotal = v.MaxTotal
	if contains(v.ConditionTypes, CondQualifiedDays) {
		view.TodayMs = snap.DayMs(v, t.per, cal.DayOf(at))
	}

	// Role / mode of the current moment (display + conditions on the open piece).
	role, mode, live := snap.CurrentRoleMode()
	if !live {
		role, mode = RoleHost, ModeVideo
		if res.assumeRole == RoleHost || res.assumeRole == RoleCohost {
			role = res.assumeRole
		} else if !v.roleAllowed(role) && len(v.EligibleRoles) > 0 {
			// No caller presumption and this campaign never pays hosts
			// (cohost-only): presume the role it does pay. Role and mode at
			// go-live are the user's own choice, so a not-live standing must
			// show the campaign's real criteria — not ROLE_NOT_ALLOWED,
			// which My Rewards renders as "your role is wrong" to a person
			// who holds exactly the right role.
			role = v.EligibleRoles[0]
		}
		if res.assumeMode == ModeAudio || res.assumeMode == ModeVideo {
			mode = res.assumeMode
		} else if v.ModeRule == ModeRuleAudio {
			// Same for audio-only campaigns: the blanket video presumption
			// read as MODE_NOT_ALLOWED on every audio campaign. Payouts are
			// untouched — issue() judges reach.Role / reach.Mode, and live
			// users never enter this branch (the open segment decides).
			mode = ModeAudio
		}
	}

	// Resume level: a returning person's new period starts with the levels
	// below reset_to_level_no already consumed.
	floor, err := s.resumeFloor(ctx, v, userID, t.per)
	if err != nil {
		return nil, err
	}
	view.Floor = floor

	// Host seat wins while live as host; optional PEER_HOST_LIMIT_OPEN blocks
	// cohost once a host-paying campaign has hit its day/total cap.
	if gate, err := s.seatGateReason(ctx, v, userID, role, live, at); err != nil {
		return nil, err
	} else if gate != "" {
		view.Reason = gate
		if dryRun {
			return view, nil
		}
		return view, s.blockPending(ctx, userID, t, gate, at)
	}

	if dryRun {
		return s.dryRunView(ctx, snap, cs, v, t.per, ver, role, mode, view, at)
	}

	tx, err := s.st.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	prog, err := s.st.LockRewardProgress(ctx, tx, t.campaignID, userID, t.per.Key)
	if err != nil {
		return nil, err
	}
	// capProg holds the day/week/month/min-interval counters that issue()
	// must enforce. For the current period it is the same row; for a
	// legacy period still paying backlog hours, it is the campaign's
	// current-period row, locked second (old row first, current row
	// second — always this order, so this can never deadlock against the
	// current target's own transaction, which only ever locks one row).
	capProg := &prog
	if !t.current && curPeriodKey != "" && curPeriodKey != t.per.Key {
		cp, err := s.st.LockRewardProgress(ctx, tx, t.campaignID, userID, curPeriodKey)
		if err != nil {
			return nil, err
		}
		capProg = &cp
	}
	consumed, err := s.st.ConsumedMaxThreshold(ctx, tx, t.campaignID, userID, t.per.Key)
	if err != nil {
		return nil, err
	}
	if floor > consumed {
		consumed = floor
	}
	// paidMax follows issues made in this pass so a level that requires
	// the one below sees it the moment it pays.
	paidMax := consumed

	// 1. Project reached thresholds into state rows (version-owned).
	// Legacy periods (kept alive only by their unresolved rows, see
	// target.current) never mint: their rows are decided in step 2, but new
	// live time belongs to the active policy's current period only.
	deadline := s.deadline(cal, v, t.per, snap)
	var reachable []int64
	if t.current {
		reachable = v.ReachedThresholds(consumed, ver.Ms)
	}
	for _, th := range reachable {
		reach := snap.ReachedAt(v, t.per, th)
		if !reach.OK {
			continue
		}
		ins, err := s.st.InsertRewardThreshold(ctx, tx, store.RewardThreshold{
			ID: s.ids(), CampaignID: t.campaignID, VersionID: v.ID, UserID: userID, PeriodKey: t.per.Key, ThresholdMs: th,
			LevelNo: v.LevelNo(th), SessionKey: t.per.SessionKey, Status: StReached, FirstReachedAt: reach.At, LastEvaluatedAt: at,
			VerifiedMsAtReach: ver.Ms, QualificationDeadline: deadline,
		})
		if err != nil {
			return nil, err
		}
		if ins {
			res.Reached++
			s.metrics.thresholds.WithLabelValues(StReached).Inc()
		}
	}

	// 2. Decide every pending row of this period (any version).
	rows, err := s.st.PendingRewardThresholds(ctx, tx, t.campaignID, userID, t.per.Key)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.NextEvalAt != nil && row.NextEvalAt.After(at) && (row.QualificationDeadline == nil || row.QualificationDeadline.After(at)) {
			view.Pending = append(view.Pending, row)
			continue
		}
		pv := s.set.Version(row.VersionID)
		if pv == nil || (pv.ID != v.ID && v.ChangeBehavior == BehaviorImmediate) {
			if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StSuperseded, ReasonVersionSuperseded, nil, nil, nil, at); err != nil {
				return nil, err
			}
			s.metrics.thresholds.WithLabelValues(StSuperseded).Inc()
			continue
		}
		reach := snap.ReachedAt(pv, t.per, row.ThresholdMs)
		if !reach.OK {
			// Verified time shrank below the threshold (a corrected
			// segment). Leave the row pending; the reconciler reports it.
			view.Pending = append(view.Pending, row)
			continue
		}
		condCS := cs
		asOf := at
		if row.QualificationDeadline != nil && at.After(*row.QualificationDeadline) {
			// Final judgement "as of the deadline": conditions may not use
			// anything newer than the deadline.
			asOf = *row.QualificationDeadline
			condCS = newConditionSnapshot(s.st, cal, userID, asOf, s.diamondsSince())
			condCS.hostLimitOpen = cs.hostLimitOpen
		}
		// While the user is live as host, cohost-only campaigns do not issue
		// even if earlier cohost pieces would otherwise qualify.
		if gate, err := s.seatGateReason(ctx, pv, userID, role, live, at); err != nil {
			return nil, err
		} else if gate != "" {
			if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StBlocked, gate, row.QualificationDeadline, nil, nil, at); err != nil {
				return nil, err
			}
			res.Blocked++
			s.metrics.thresholds.WithLabelValues(StBlocked).Inc()
			view.Pending = append(view.Pending, row)
			continue
		}
		pass, trail, reason, err := pv.evaluateFor(evalInput{ctx: ctx, snap: snap, cs: condCS, pol: pv, per: t.per, ver: ver, role: reach.Role, mode: reach.Mode, reachAt: reach.At}, row.ThresholdMs)
		if err != nil {
			return nil, err
		}
		state := jsonb(trail)
		if !pass {
			if asOf != at {
				if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StExpired, ReasonConditionExpired, nil, state, nil, at); err != nil {
					return nil, err
				}
				s.metrics.thresholds.WithLabelValues(StExpired).Inc()
				continue
			}
			if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StBlocked, reason, row.QualificationDeadline, state, nil, at); err != nil {
				return nil, err
			}
			res.Blocked++
			s.metrics.thresholds.WithLabelValues(StBlocked).Inc()
			view.Pending = append(view.Pending, row)
			continue
		}
		out, err := s.issue(ctx, tx, &prog, capProg, row, pv, t.per, ver, reach, state, at, source, cal, paidMax, asOf, condCS)
		if err != nil {
			return nil, err
		}
		switch out.kind {
		case outBlocked:
			res.Blocked++
			view.Pending = append(view.Pending, row)
		case outIssued:
			res.Issued = append(res.Issued, out.ledger)
			if row.ThresholdMs > paidMax {
				paidMax = row.ThresholdMs
			}
		case outDuplicate:
			if row.ThresholdMs > paidMax {
				paidMax = row.ThresholdMs
			}
		}
	}
	if err := s.st.SaveRewardProgressCounters(ctx, tx, prog); err != nil {
		return nil, err
	}
	if capProg != &prog {
		if err := s.st.SaveRewardProgressCounters(ctx, tx, *capProg); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	// 3. Realtime hint (outside the lock; never evidence).
	consumedNow := consumed
	for _, l := range res.Issued {
		if l.CampaignID == t.campaignID && l.PeriodKey == t.per.Key && l.RequiredMs > consumedNow {
			consumedNow = l.RequiredMs
		}
	}
	above := ver.Ms
	if consumedNow > above {
		above = consumedNow
	}
	view.Count = prog.TotalCount
	view.Consumed = consumedNow
	view.LastRewardAt = capProg.LastRewardAt
	// Day/week/month counters as the HUD will see them: only today's
	// (this week's / month's) figures count — a stale key means zero, same
	// as the roll under the issue lock. Read from capProg so a legacy
	// period's view shows the same shared counter issue() just enforced.
	today := cal.DayOf(at)
	if capProg.DayKey != nil && livetime.DayFromDate(*capProg.DayKey) == today {
		view.DayCount, view.DayAmount = capProg.DayCount, capProg.DayAmount
	}
	if capProg.WeekKey != nil && livetime.DayFromDate(*capProg.WeekKey) == cal.WeekOf(today) {
		view.WeekCount = capProg.WeekCount
	}
	if capProg.MonthKey != nil && livetime.DayFromDate(*capProg.MonthKey) == livetime.MonthOf(today) {
		view.MonthCount = capProg.MonthCount
	}
	// Legacy periods have no "next" reward: nothing new mints there, so
	// projecting a next threshold would schedule wake-ups that can never pay.
	if t.current {
		view.NextMs = v.NextThreshold(above)
	}
	if view.NextMs > 0 {
		view.RemainingMs = view.NextMs - ver.Ms
		if view.RemainingMs < 0 {
			view.RemainingMs = 0
		}
		view.NextAsset, view.NextAmount, _ = v.Amount(view.NextMs, role)
		// Only schedule a wake when there is still live time to go — RemainingMs
		// 0 with a day-cap block must not wake every sweeper tick (and must not
		// fire "now" at midnight before fresh live time).
		if live && snap.Counting && view.RemainingMs > 0 && qualifies(v, piece{Role: role, Mode: mode}) && (v.MaxTotal == 0 || prog.TotalCount < v.MaxTotal) {
			view.NextDueAt = at.Add(time.Duration(view.RemainingMs) * time.Millisecond)
		}
	}
	view.Eligible, view.Reason, view.Trail = s.eligibleNow(ctx, snap, cs, v, t.per, ver, role, mode, live, view.NextMs, at)
	s.applyLadder(ctx, cs, v, t.per, role, at, view)
	dayByMode := 0
	if modeDayCap(v, mode) > 0 {
		if n, err := s.st.CountRewardPaidByModeToday(ctx, s.st.Pool(), v.CampaignID, snap.UserID, modeName(mode), cal.Start(today)); err == nil {
			dayByMode = n
		}
	}
	applyVersionLimits(v, view, at, mode, dayByMode)
	if !view.Eligible {
		view.NextDueAt = time.Time{}
	}
	var due *time.Time
	if !view.NextDueAt.IsZero() {
		d := view.NextDueAt
		due = &d
	}
	var sessStart *time.Time
	if sessionStart, ok := snap.SessionStart[t.per.SessionKey]; ok {
		sessStart = &sessionStart
	}
	// The display snapshot rides on the same statement as the hint: one
	// write per evaluation, read by primary key by the HUD and the roster.
	status := s.campaignStatus(*view, at)
	rev, err := s.st.UpsertRewardProgressHint(ctx, t.campaignID, userID, t.per.Key, v.ID, t.per.SessionKey, sessStart, view.NextMs, due, at, jsonb(status))
	if err != nil {
		slog.Warn("rewards: progress hint", "user", userID, "err", err)
	} else if live {
		status.Revision = rev
		s.pushProgress(userID, status)
	}
	return view, nil
}

// applyLadder resolves the gift-level tier for the next hour and folds it
// into the view: amount of the next hour, the reason it would not pay, and
// the inputs the HUD shows (diamonds received, hours today / cap). Inputs
// are the cached snapshot reads; nothing is queried again.
func (s *Service) applyLadder(ctx context.Context, cs *ConditionSnapshot, v *Policy, per Period, role int16, at time.Time, view *CampaignView) {
	if v == nil || !v.HasLadder() {
		return
	}
	received, age, err := cs.ladderInputs(ctx, per, at)
	if err != nil {
		return
	}
	tr := v.resolveRateTier(received, age)
	view.Ladder, view.Received, view.AccountAge = &tr, received, age
	if !tr.OK {
		if view.Eligible {
			view.Eligible, view.Reason = false, ReasonRateNotUnlocked
			if tr.Off {
				view.Reason = ReasonLadderOff
			}
		}
		view.NextAmount, view.NextAsset = 0, ""
		return
	}
	view.NextAsset, view.NextAmount = tr.Tier.Asset, tierAmount(tr.Tier, role)
	if tr.Tier.MaxHoursPerDay > 0 && view.DayCount >= tr.Tier.MaxHoursPerDay && view.Eligible {
		view.Eligible, view.Reason = false, ReasonTierMaxHours
		view.NextDueAt = time.Time{}
	}
}

// resumeFloor applies reset_to_level_no: for a person the campaign has paid
// before this period opened, the levels below X count as consumed. The
// first period anyone has in a campaign always starts at level 1. One
// EXISTS over the person's own ledger rows, and only for versions that
// use the rule.
func (s *Service) resumeFloor(ctx context.Context, v *Policy, userID int64, per Period) (int64, error) {
	floor := v.ResumeFloor()
	if floor == 0 || per.Kind == PeriodSession || per.Kind == PeriodLifetime || per.Start.IsZero() {
		return 0, nil
	}
	seen, err := s.st.HasRewardEarnBefore(ctx, v.CampaignID, userID, per.Start)
	if err != nil {
		return 0, err
	}
	if !seen {
		return 0, nil
	}
	return floor, nil
}

// deadline is the instant after which a blocked threshold gets its final
// judgement: period end + the version's qualification extension. Open
// sessions have none yet.
func (s *Service) deadline(cal livetime.Calendar, v *Policy, per Period, snap *TimeSnapshot) *time.Time {
	var end time.Time
	switch per.Kind {
	case PeriodSession:
		if snap.Open != nil && SessionKey(snap.Open.Role, snap.Open.RoomID, snap.Open.SeatRow) == per.SessionKey {
			return nil
		}
		end = snap.SessionEnd[per.SessionKey]
	case PeriodLifetime:
		return nil
	default:
		end = per.End
	}
	if end.IsZero() {
		return nil
	}
	d := end.Add(time.Duration(v.QualificationExtensionMs) * time.Millisecond)
	return &d
}

func (s *Service) blockPending(ctx context.Context, userID int64, t target, reason string, at time.Time) error {
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	rows, err := s.st.PendingRewardThresholds(ctx, tx, t.campaignID, userID, t.per.Key)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StBlocked, reason, nil, nil, nil, at); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// eligibleNow answers "if this person keeps going as they are, will the
// next threshold pay?" for the HUD and the pre-live sheet. nextMs is the
// level being worked toward (0 = none left): its own conditions and day
// schedule are judged too, so the chip says why before the time is spent.
// Repeat caps need a ledger count and are left to the issue path, like the
// version-wide limits.
func (s *Service) eligibleNow(ctx context.Context, snap *TimeSnapshot, cs *ConditionSnapshot, v *Policy, per Period, ver Verified, role, mode int16, live bool, nextMs int64, at time.Time) (bool, string, []LeafState) {
	if !v.roleAllowed(role) {
		return false, ReasonRoleNotAllowed, nil
	}
	if !qualifies(v, piece{Role: role, Mode: mode}) {
		return false, ReasonModeNotAllowed, nil
	}
	if gate, err := s.seatGateReason(ctx, v, snap.UserID, role, live, at); err != nil {
		return false, "", nil
	} else if gate != "" {
		return false, gate, nil
	}
	pass, trail, reason, err := v.evaluateFor(evalInput{ctx: ctx, snap: snap, cs: cs, pol: v, per: per, ver: ver, role: role, mode: mode}, nextMs)
	if err != nil {
		return false, "", nil
	}
	if pass && nextMs > 0 {
		if l, ok := v.Level(nextMs); ok {
			if open, _ := levelScheduleOpen(l, cs.cal.DayOf(at)); !open {
				return false, ReasonLevelSchedule, trail
			}
		}
	}
	return pass, reason, trail
}

func (s *Service) dryRunView(ctx context.Context, snap *TimeSnapshot, cs *ConditionSnapshot, v *Policy, per Period, ver Verified, role, mode int16, view *CampaignView, at time.Time) (*CampaignView, error) {
	consumed, err := s.st.ConsumedMaxThreshold(ctx, s.st.Pool(), v.CampaignID, snap.UserID, per.Key)
	if err != nil {
		return nil, err
	}
	if view.Floor > consumed {
		consumed = view.Floor
	}
	view.Consumed = consumed
	above := ver.Ms
	if consumed > above {
		above = consumed
	}
	view.NextMs = v.NextThreshold(above)
	if view.NextMs > 0 {
		view.RemainingMs = view.NextMs - ver.Ms
		if view.RemainingMs < 0 {
			view.RemainingMs = 0
		}
		view.NextAsset, view.NextAmount, _ = v.Amount(view.NextMs, role)
	}
	rows, err := s.st.RewardThresholdsIn(ctx, v.CampaignID, snap.UserID, per.Key)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !terminal(r.Status) && r.Status != StIssued && r.Status != StClaimed && r.Status != StClaimable {
			view.Pending = append(view.Pending, r)
		}
	}
	if ps, err := s.st.RewardProgressForUser(ctx, snap.UserID); err == nil {
		today := cs.cal.DayOf(at)
		week, month := cs.cal.WeekOf(today), livetime.MonthOf(today)
		for _, p := range ps {
			if p.CampaignID == v.CampaignID && p.PeriodKey == per.Key {
				view.Count = p.TotalCount
				view.LastRewardAt = p.LastRewardAt
				if p.DayKey != nil && livetime.DayFromDate(*p.DayKey) == today {
					view.DayCount, view.DayAmount = p.DayCount, p.DayAmount
				}
				if p.WeekKey != nil && livetime.DayFromDate(*p.WeekKey) == week {
					view.WeekCount = p.WeekCount
				}
				if p.MonthKey != nil && livetime.DayFromDate(*p.MonthKey) == month {
					view.MonthCount = p.MonthCount
				}
			}
		}
	}
	live := snap.Open != nil
	view.Eligible, view.Reason, view.Trail = s.eligibleNow(ctx, snap, cs, v, per, ver, role, mode, live, view.NextMs, at)
	s.applyLadder(ctx, cs, v, per, role, at, view)
	dayByMode := 0
	if modeDayCap(v, mode) > 0 {
		n, err := s.st.CountRewardPaidByModeToday(ctx, s.st.Pool(), v.CampaignID, snap.UserID, modeName(mode), cs.cal.Start(cs.cal.DayOf(at)))
		if err != nil {
			return nil, err
		}
		dayByMode = n
	}
	applyVersionLimits(v, view, at, mode, dayByMode)
	return view, nil
}

// hasDayHourCap is true when a version limits how many rewards (or ladder
// hours) may pay on one business day — the day-rollover early-pay gate.
func hasDayHourCap(v *Policy) bool {
	if v == nil {
		return false
	}
	if v.MaxPerDay > 0 || v.MaxPerDayAudio > 0 || v.MaxPerDayVideo > 0 {
		return true
	}
	if v.HasLadder() {
		for _, t := range v.weeklyTiers {
			if t.MaxHoursPerDay > 0 {
				return true
			}
		}
		if v.newHost != nil && v.newHost.MaxHoursPerDay > 0 {
			return true
		}
	}
	return false
}

// modeDayCap is the audio- or video-only daily limit for the mode being
// judged (0 = no separate mode cap).
func modeDayCap(v *Policy, mode int16) int {
	if v == nil {
		return 0
	}
	switch mode {
	case ModeAudio:
		return v.MaxPerDayAudio
	case ModeVideo:
		return v.MaxPerDayVideo
	}
	return 0
}

func modeDayReason(mode int16) string {
	if mode == ModeAudio {
		return ReasonMaxPerDayAudio
	}
	return ReasonMaxPerDayVideo
}

// applyVersionLimits mirrors the version-wide cap checks in issue() for the
// HUD and pre-live sheet. Caps refuse money only in issue(); this makes the
// projection say the same thing first so the app never teases a payout that
// will be blocked. dayByMode is paid rewards today in the current live mode
// (only needed when a per-mode cap is set).
func applyVersionLimits(v *Policy, view *CampaignView, at time.Time, mode int16, dayByMode int) {
	if v == nil || !view.Eligible {
		return
	}
	switch {
	case v.MaxTotal > 0 && view.Count >= v.MaxTotal:
		view.Eligible, view.Reason = false, ReasonMaxTotal
		clearNextPayout(view)
	case v.MaxPerDay > 0 && view.DayCount >= v.MaxPerDay:
		view.Eligible, view.Reason = false, ReasonMaxPerDay
		view.NextDueAt = time.Time{}
	case modeDayCap(v, mode) > 0 && dayByMode >= modeDayCap(v, mode):
		view.Eligible, view.Reason = false, modeDayReason(mode)
		view.NextDueAt = time.Time{}
	case v.MaxPerWeek > 0 && view.WeekCount >= v.MaxPerWeek:
		view.Eligible, view.Reason = false, ReasonMaxPerWeek
		view.NextDueAt = time.Time{}
	case v.MaxPerMonth > 0 && view.MonthCount >= v.MaxPerMonth:
		view.Eligible, view.Reason = false, ReasonMaxPerMonth
		view.NextDueAt = time.Time{}
	case v.MinIntervalMs > 0 && view.LastRewardAt != nil:
		if nxt := view.LastRewardAt.Add(time.Duration(v.MinIntervalMs) * time.Millisecond); nxt.After(at) {
			view.Eligible, view.Reason = false, ReasonMinInterval
			view.NextDueAt = time.Time{}
		}
	}
}

// clearNextPayout drops the "next reward" tease when the period cap is used
// up — nothing left to earn until the next period.
func clearNextPayout(view *CampaignView) {
	view.NextMs, view.RemainingMs, view.NextAmount = 0, 0, 0
	view.NextAsset = ""
	view.NextDueAt = time.Time{}
}

type outcomeKind int

const (
	outBlocked outcomeKind = iota
	outIssued
	outDuplicate
)

type outcome struct {
	kind   outcomeKind
	ledger store.RewardLedgerRow
}

// issue is the only place money is decided. Two valid committed outcomes:
// the BLOCKED state persisted, or the financial write (ledger + wallet +
// projections + outbox) persisted. The caller holds the progress row FOR
// UPDATE; the threshold row is locked here. prog tracks this period's own
// TotalCount (the per-cycle cap); capProg tracks day/week/month/min-interval
// — the campaign's single current-period row, shared by every period paying
// in this pass, so a backlog hour from an old cycle counts against the same
// daily cap as today's hours instead of a fresh counter per cycle. capProg
// equals prog for the current period. paidMax is the highest threshold
// already paid in this period (including skipped levels); asOf is the
// instant the row is judged at (the deadline for a late decision).
func (s *Service) issue(ctx context.Context, tx store.DB, prog, capProg *store.RewardProgress, row store.RewardThreshold, v *Policy, per Period, ver Verified, reach Reach, condState json.RawMessage, at time.Time, source string, cal livetime.Calendar, paidMax int64, asOf time.Time, cs *ConditionSnapshot) (outcome, error) {
	// Counters roll over under the lock: no midnight worker.
	today := cal.DayOf(at)
	week := cal.WeekOf(today)
	month := livetime.MonthOf(today)
	if capProg.DayKey == nil || livetime.DayFromDate(*capProg.DayKey) != today {
		d := today.Date()
		capProg.DayKey, capProg.DayCount, capProg.DayAmount = &d, 0, 0
	}
	if capProg.WeekKey == nil || livetime.DayFromDate(*capProg.WeekKey) != week {
		w := week.Date()
		capProg.WeekKey, capProg.WeekCount = &w, 0
	}
	if capProg.MonthKey == nil || livetime.DayFromDate(*capProg.MonthKey) != month {
		m := month.Date()
		capProg.MonthKey, capProg.MonthCount = &m, 0
	}

	block := func(reason string, next time.Time) (outcome, error) {
		var np *time.Time
		if !next.IsZero() {
			np = &next
		}
		if row.QualificationDeadline != nil && (np == nil || np.After(*row.QualificationDeadline)) {
			np = row.QualificationDeadline
		}
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StBlocked, reason, np, condState, nil, at); err != nil {
			return outcome{}, err
		}
		s.metrics.thresholds.WithLabelValues(StBlocked).Inc()
		return outcome{kind: outBlocked}, nil
	}
	if v.MaxTotal > 0 && prog.TotalCount >= v.MaxTotal {
		return block(ReasonMaxTotal, time.Time{})
	}
	if v.MaxPerDay > 0 && capProg.DayCount >= v.MaxPerDay {
		return block(ReasonMaxPerDay, cal.End(today))
	}
	if cap := modeDayCap(v, reach.Mode); cap > 0 {
		n, err := s.st.CountRewardPaidByModeToday(ctx, tx, v.CampaignID, row.UserID, modeName(reach.Mode), cal.Start(today))
		if err != nil {
			return outcome{}, err
		}
		if n >= cap {
			return block(modeDayReason(reach.Mode), cal.End(today))
		}
	}
	if v.MaxPerWeek > 0 && capProg.WeekCount >= v.MaxPerWeek {
		return block(ReasonMaxPerWeek, cal.Start(week.AddDays(7)))
	}
	if v.MaxPerMonth > 0 && capProg.MonthCount >= v.MaxPerMonth {
		return block(ReasonMaxPerMonth, cal.Start(livetime.NextMonth(month)))
	}
	if v.MinIntervalMs > 0 && capProg.LastRewardAt != nil {
		if nxt := capProg.LastRewardAt.Add(time.Duration(v.MinIntervalMs) * time.Millisecond); nxt.After(at) {
			return block(ReasonMinInterval, nxt)
		}
	}
	// Defense: never issue when no qualifying session meets the session floor
	// (piecesFor already drops short sessions; this catches edge races).
	if minSes := effectiveMinSessionMs(v); minSes > 0 {
		var best int64
		for _, ms := range ver.Sessions {
			if ms > best {
				best = ms
			}
		}
		if best < minSes {
			return block(ReasonMinSessionNotMet, time.Time{})
		}
	}
	// Day-cap / ladder hour-cap: do not pay at day rollover for an hour that
	// was completed on a prior business day (felt as "early reward when the
	// timezone day changes"). Expire the row so consumed advances and the
	// host must live another interval for the next paid hour.
	if hasDayHourCap(v) && !reach.At.IsZero() && cal.DayOf(reach.At) != today {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StExpired, ReasonReachPriorDay, nil, condState, nil, at); err != nil {
			return outcome{}, err
		}
		s.metrics.thresholds.WithLabelValues(StExpired).Inc()
		return outcome{kind: outDuplicate}, nil // advances paidMax in caller without paying
	}

	// Per-level rules (fixed levels only): chain, day schedule, repeat caps.
	if lv, ok := v.Level(row.ThresholdMs); ok && v.RewardMode == RewardFixedLevels {
		if lv.RequiresPrevious {
			if prev := v.PreviousThreshold(row.ThresholdMs); prev > 0 && paidMax < prev {
				// Re-judged when the level below resolves (same pass or a
				// later one); the deadline expires it otherwise.
				return block(ReasonLevelPreviousUnpaid, time.Time{})
			}
		}
		if levelHasSchedule(lv) {
			judged := cal.DayOf(asOf)
			if open, next := levelScheduleOpen(lv, judged); !open {
				var wake time.Time
				if !next.IsZero() {
					wake = cal.Start(next)
				}
				return block(ReasonLevelSchedule, wake)
			}
		}
		if levelHasCaps(lv) {
			n, err := s.st.CountRewardLevelPaid(ctx, tx, v.CampaignID, row.UserID, lv.LevelNo, cal.Start(today), cal.Start(week), cal.Start(month))
			if err != nil {
				return outcome{}, err
			}
			switch {
			case lv.MaxTotal > 0 && n.Total >= lv.MaxTotal:
				// Final unless a past payment is reversed; look again daily
				// rather than on every pass (the deadline clamps this).
				return block(ReasonLevelMaxTotal, at.Add(24*time.Hour))
			case lv.MaxPerDay > 0 && n.Day >= lv.MaxPerDay:
				return block(ReasonLevelMaxPerDay, cal.End(today))
			case lv.MaxPerWeek > 0 && n.Week >= lv.MaxPerWeek:
				return block(ReasonLevelMaxPerWeek, cal.Start(week.AddDays(7)))
			case lv.MaxPerMonth > 0 && n.Month >= lv.MaxPerMonth:
				return block(ReasonLevelMaxPerMonth, cal.Start(livetime.NextMonth(month)))
			}
		}
	}

	asset, amount, _ := v.Amount(row.ThresholdMs, reach.Role)
	ev := map[string]any{
		"verified_ms": ver.Ms, "required_ms": row.ThresholdMs, "audio_ms": ver.AudioMs, "video_ms": ver.VideoMs,
		"host_ms": ver.HostMs, "cohost_ms": ver.CohostMs, "historical_ms": ver.HistMs, "session": ver.Session,
		"reached_at": reach.At.UTC().Format(time.RFC3339Nano), "role": roleName(reach.Role), "mode": modeName(reach.Mode),
		"mode_rule": v.ModeRule, "time_requirement": v.TimeRequirement, "version_no": v.VersionNo, "period": per.Key,
		"source": source, "evaluated_at": at.UTC().Format(time.RFC3339Nano),
	}
	if v.HasLadder() {
		// Gift-level ladder: the tier prices this hour and caps the day. The
		// inputs come from the same cached snapshot the conditions used;
		// everything needed to replay the decision goes into the evidence.
		received, age, err := cs.ladderInputs(ctx, per, reach.At)
		if err != nil {
			return outcome{}, err
		}
		tr := v.resolveRateTier(received, age)
		if !tr.OK {
			// Nothing unlocked yet — or the group that would pay is switched
			// off: judged again on the next pass (next hour, sweeper or
			// hint), so a switch turned back on resumes the blocked hours;
			// the deadline expires them otherwise.
			reason := ReasonRateNotUnlocked
			if tr.Off {
				reason = ReasonLadderOff
			}
			s.metrics.tierBlocked.WithLabelValues(reason).Inc()
			return block(reason, time.Time{})
		}
		hourly := v.RewardMode == RewardRepeating
		if hourly && tr.Tier.MaxHoursPerDay > 0 && capProg.DayCount >= tr.Tier.MaxHoursPerDay {
			s.metrics.tierBlocked.WithLabelValues(ReasonTierMaxHours).Inc()
			return block(ReasonTierMaxHours, cal.End(today))
		}
		asset, amount = tr.Tier.Asset, tierAmount(tr.Tier, reach.Role)
		ev["tier_key"], ev["tier_name"], ev["tier_kind"] = tr.Tier.Key, tr.Tier.Name, tr.Tier.Kind
		ev["rate"], ev["received_diamonds"] = amount, received
		if hourly {
			ev["max_hours_per_day"], ev["hour_no_today"] = tr.Tier.MaxHoursPerDay, capProg.DayCount+1
		} else {
			// Fixed level priced by the ladder: one milestone payout at the
			// level the host held when the time completed.
			ev["milestone"] = true
		}
		// Switch state at pay time, recorded only when off, so the auditor
		// replays the decision that was actually in force.
		if !v.TiersWeeklyOn {
			ev["weekly_off"] = true
		}
		if !v.TiersNewHostOn {
			ev["new_host_off"] = true
		}
		if age >= 0 {
			ev["account_age_days"] = int64(age.Hours() / 24)
		}
		if !per.Start.IsZero() {
			ev["period_start"], ev["period_end"] = per.Start.UTC().Format(time.RFC3339), per.End.UTC().Format(time.RFC3339)
		}
		s.metrics.tierResolved.WithLabelValues(tr.Tier.Kind).Inc()
	}
	if amount <= 0 || !validAsset(asset) {
		return block(ReasonRoleNotAllowed, time.Time{})
	}

	// reached/blocked → eligible → issued: both steps in this transaction.
	if row.Status != StEligible {
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, pendingStates, StEligible, "", nil, condState, nil, at); err != nil {
			return outcome{}, err
		}
	}

	evidence := jsonb(ev)
	var periodStart, periodEnd *time.Time
	if !per.Start.IsZero() {
		ps := per.Start
		periodStart = &ps
	}
	if !per.End.IsZero() {
		pe := per.End
		periodEnd = &pe
	}
	ledger := store.RewardLedgerRow{
		ID: s.ids(), EntryKind: EntryEarn, CampaignID: v.CampaignID, VersionID: v.ID, UserID: row.UserID, ThresholdID: &row.ID,
		PeriodKind: per.Kind, PeriodKey: per.Key, PeriodStart: periodStart, PeriodEnd: periodEnd, RewardDay: cal.DayOf(reach.At).Date(),
		SessionKey: per.SessionKey, LevelNo: v.LevelNo(row.ThresholdMs), OccurrenceNo: prog.TotalCount + 1, Role: reach.Role, Mode: modeName(reach.Mode),
		RequiredMs: row.ThresholdMs, VerifiedMs: ver.Ms, Asset: asset, Amount: amount, Delivery: v.Delivery, Status: LedEarned,
		IdemKey: IdemKey(v.CampaignID, row.UserID, per.Key, row.ThresholdMs), Evidence: evidence, ConditionsSnapshot: condState,
		Source: source, EvaluatedAt: at, ThresholdReachedAt: reach.At, EarnedAt: at,
	}
	inserted, existing, err := s.st.InsertRewardLedger(ctx, tx, ledger)
	if err != nil {
		return outcome{}, err
	}
	if !inserted {
		// Paid under another version or by a racing worker: align the
		// state row with the money and stop. Never a second credit.
		s.metrics.duplicates.Inc()
		to := ledgerToThreshold(existing.Status)
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, []string{StEligible}, to, ReasonDuplicatePrevented, nil, nil, &existing.ID, at); err != nil {
			return outcome{}, err
		}
		return outcome{kind: outDuplicate, ledger: existing}, nil
	}

	if v.Delivery == DeliveryDirect {
		bal, applied, err := s.st.ApplyEntryTx(ctx, tx, walletEntry(s.ids(), ledger, "reward:"+fmtID(ledger.ID), store.WalletReward, amount))
		if err != nil {
			return outcome{}, err
		}
		after := assetBalance(bal, asset)
		before := after - amount
		if !applied {
			before = after
		}
		if _, err := s.st.MarkRewardIssued(ctx, tx, ledger.ID, "reward:"+fmtID(ledger.ID), before, after, at); err != nil {
			return outcome{}, err
		}
		ledger.Status, ledger.IssuedAt, ledger.BalanceBefore, ledger.BalanceAfter = LedIssued, &at, &before, &after
		ref := "reward:" + fmtID(ledger.ID)
		ledger.WalletEntryRef = &ref
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, []string{StEligible}, StIssued, "", nil, nil, &ledger.ID, at); err != nil {
			return outcome{}, err
		}
		s.metrics.thresholds.WithLabelValues(StIssued).Inc()
		if err := s.st.BumpRewardDaily(ctx, tx, row.UserID, ledger.RewardDay, asset, store.RewardDailyDelta{Earned: amount, Issued: amount, Count: 1}); err != nil {
			return outcome{}, err
		}
		if err := s.st.BumpRewardPlatformDaily(ctx, tx, ledger.RewardDay, v.CampaignID, asset, store.RewardDailyDelta{Earned: amount, Issued: amount, Count: 1}, 1, 0); err != nil {
			return outcome{}, err
		}
		s.metrics.issueDelay.Observe(at.Sub(reach.At).Seconds())
	} else {
		from, until := claimWindow(v, cal, at)
		if err := s.st.MarkRewardClaimable(ctx, tx, ledger.ID, from, until); err != nil {
			return outcome{}, err
		}
		ledger.Status, ledger.ClaimableFrom, ledger.ClaimableUntil = LedClaimable, from, until
		if _, err := s.st.TransitionRewardThreshold(ctx, tx, row.ID, []string{StEligible}, StClaimable, "", nil, nil, &ledger.ID, at); err != nil {
			return outcome{}, err
		}
		s.metrics.thresholds.WithLabelValues(StClaimable).Inc()
		if err := s.st.BumpRewardDaily(ctx, tx, row.UserID, ledger.RewardDay, asset, store.RewardDailyDelta{Earned: amount, Claimable: amount, Count: 1}); err != nil {
			return outcome{}, err
		}
		if err := s.st.BumpRewardPlatformDaily(ctx, tx, ledger.RewardDay, v.CampaignID, asset, store.RewardDailyDelta{Earned: amount, Claimable: amount, Count: 1}, 1, 0); err != nil {
			return outcome{}, err
		}
	}
	for _, ch := range channelsFor(v) {
		if err := s.st.InsertRewardOutbox(ctx, tx, s.ids(), ledger.ID, ch); err != nil {
			return outcome{}, err
		}
	}
	prog.TotalCount++
	capProg.DayCount++
	capProg.DayAmount += amount
	capProg.WeekCount++
	capProg.MonthCount++
	capProg.LastRewardAt = &at
	s.metrics.issued.WithLabelValues(source, asset).Inc()
	return outcome{kind: outIssued, ledger: ledger}, nil
}

func ledgerToThreshold(ledgerStatus string) string {
	switch ledgerStatus {
	case LedIssued:
		return StIssued
	case LedClaimable:
		return StClaimable
	case LedClaimed:
		return StClaimed
	case LedExpired:
		return StExpired
	case LedCancelled:
		return StCancelled
	}
	return StIssued
}

func walletEntry(id int64, l store.RewardLedgerRow, ref string, kind int16, amount int64) store.WalletEntry {
	e := store.WalletEntry{ID: id, UserID: l.UserID, Kind: kind, Ref: ref, Note: "Live reward"}
	switch l.Asset {
	case AssetCoins:
		e.Coins = amount
	case AssetDiamonds:
		e.Diamonds = amount
	case AssetBeans:
		e.Beans = amount
	}
	return e
}

func assetBalance(b store.Balance, asset string) int64 {
	switch asset {
	case AssetCoins:
		return b.Coins
	case AssetDiamonds:
		return b.Diamonds
	case AssetBeans:
		return b.Beans
	}
	return 0
}

func channelsFor(v *Policy) []string {
	var out []string
	if v.NotifyPush {
		out = append(out, ChanPush)
	}
	if v.NotifyNotice {
		out = append(out, ChanNotic)
	}
	if v.NotifyLiveToast {
		out = append(out, ChanToast)
	}
	return out
}

// claimWindow computes [from, until) in the business calendar.
func claimWindow(v *Policy, cal livetime.Calendar, at time.Time) (*time.Time, *time.Time) {
	var from, until time.Time
	switch v.ClaimRule {
	case ClaimRelative:
		from = at.Add(time.Duration(v.ClaimAfterMs) * time.Millisecond)
	case ClaimCalendarDays:
		d := cal.DayOf(at)
		for i := 0; i < 62; i++ {
			if containsDay(v.ClaimDaysOfMonth, int16(d.D)) {
				break
			}
			d = d.Next()
		}
		from = cal.Start(d)
		if from.Before(at) {
			from = at
		}
		until = cal.End(d)
	case ClaimFixedDates:
		if v.ClaimFrom != nil {
			from = *v.ClaimFrom
		} else {
			from = at
		}
		if v.ClaimUntil != nil {
			until = *v.ClaimUntil
		}
	default:
		from = at
	}
	if v.ClaimExpiresMs > 0 && until.IsZero() {
		until = from.Add(time.Duration(v.ClaimExpiresMs) * time.Millisecond)
	}
	var u *time.Time
	if !until.IsZero() {
		u = &until
	}
	return &from, u
}

func containsDay(days []int16, d int16) bool {
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}

func jsonb(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 {
		return json.RawMessage(`{}`)
	}
	return b
}

func fmtID(id int64) string { return fmt.Sprintf("%d", id) }

var errNotLive = errors.New("rewards: not live")
