package rewards

import (
	"context"
	"sort"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// TimeSnapshot is the only time source money is decided from. It is built
// once per evaluation from the time ledger (closed segments, any agg_state)
// plus the open segment, read through the business calendar, clipped per
// day. live_time_daily is never used here: it is an aggregate that cannot
// tell open from closed time.
//
// Invariant: LiveTime verified time is the only reward time. Scheduler
// wake times, projections and reward_progress never cause a reward.
type TimeSnapshot struct {
	UserID   int64
	At       time.Time
	Pieces   []piece // sorted by Start
	Open     *store.LiveTimeOpen
	OpenEnd  time.Time
	Counting bool
	// SessionStart is MIN(started_at) over every segment of a session key,
	// closed and open: the anchor new_sessions version resolution uses.
	SessionStart map[string]time.Time
	SessionEnd   map[string]time.Time
	Overlaps     int // defensive clips applied (each is a finding)
	// Resets are the operator-cleared windows subtracted from Pieces
	// (reward_time_resets); ResetMs is how much verified time they removed.
	Resets  []store.RewardTimeReset
	ResetMs int64
	// ResetBySession: ms removed per session key (debugger per-session records).
	ResetBySession map[string]int64
}

// piece is the part of one segment that falls inside one business day.
type piece struct {
	SegmentID  int64
	RoomID     int64
	SessionKey string
	Role       int16
	Mode       int16
	Day        livetime.Day
	Start, End time.Time
	Ms         int64
	Historical bool
	Open       bool
}

// buildSnapshot reads the ledger for [spanStart, spanEnd) as of `at`.
// countableSince (calendar activated_at) marks earlier live time historical so
// a timezone change cannot remap old sessions into the new "today".
func buildSnapshot(ctx context.Context, st *store.Store, cal livetime.Calendar, userID int64, spanStart, spanEnd, at, countableSince time.Time) (*TimeSnapshot, error) {
	if spanEnd.After(at) {
		spanEnd = at
	}
	snap := &TimeSnapshot{UserID: userID, At: at, SessionStart: map[string]time.Time{}, SessionEnd: map[string]time.Time{}}
	segs, err := st.LiveTimeSegmentsForRewards(ctx, st.Pool(), userID, spanStart, spanEnd)
	if err != nil {
		return nil, err
	}
	for _, g := range segs {
		key := SessionKey(g.Role, g.RoomID, 0)
		snap.noteSession(key, g.StartedAt, g.EndedAt)
		snap.addPieces(cal, g.ID, g.RoomID, key, g.Role, g.Mode, g.StartedAt, g.EndedAt, spanStart, spanEnd, g.Source == livetime.SourceBackfill || g.CalcVersion == 0, false)
	}
	open, ok, err := st.LiveTimeOpenByUser(ctx, st.Pool(), userID)
	if err != nil {
		return nil, err
	}
	if ok {
		snap.Open = &open
		// openStart = started_at; openEnd = min(at, last_seen + allowance);
		// an inverted interval counts as zero, never as negative time.
		end := open.LastSeenAt.Add(time.Duration(open.AllowanceMs) * time.Millisecond)
		if end.After(at) {
			end = at
		}
		snap.Counting = !end.Before(at)
		snap.OpenEnd = end
		key := SessionKey(open.Role, open.RoomID, open.SeatRow)
		snap.noteSession(key, open.StartedAt, end)
		if end.After(open.StartedAt) {
			snap.addPieces(cal, open.SegmentID, open.RoomID, key, open.Role, open.Mode, open.StartedAt, end, spanStart, spanEnd, open.CalcVersion == 0, true)
		}
	}
	sort.SliceStable(snap.Pieces, func(i, j int) bool { return snap.Pieces[i].Start.Before(snap.Pieces[j].Start) })
	snap.clipOverlaps()
	snap.applyCountableSince(cal, countableSince)
	resets, err := st.ActiveRewardTimeResets(ctx, userID, spanStart, at)
	if err != nil {
		return nil, err
	}
	snap.applyResets(resets)
	return snap, nil
}

// applyCountableSince marks (or splits) live time before the current calendar
// took effect as Historical. Changing day_tz / day_start remaps which
// business-day label a UTC instant falls on; without this floor, sessions
// already paid under the old calendar get counted again under a new period
// key and hosts who never went live "today" are auto-paid.
func (s *TimeSnapshot) applyCountableSince(cal livetime.Calendar, since time.Time) {
	if since.IsZero() || len(s.Pieces) == 0 {
		return
	}
	out := make([]piece, 0, len(s.Pieces)+1)
	for _, p := range s.Pieces {
		if !p.End.After(since) {
			p.Historical = true
			out = append(out, p)
			continue
		}
		if p.Start.Before(since) {
			hist := p
			hist.End = since
			hist.Ms = hist.End.Sub(hist.Start).Milliseconds()
			hist.Historical = true
			if hist.Ms > 0 {
				hist.Day = cal.DayOf(hist.Start)
				out = append(out, hist)
			}
			p.Start = since
			p.Ms = p.End.Sub(p.Start).Milliseconds()
			if p.Ms <= 0 {
				continue
			}
			p.Day = cal.DayOf(p.Start)
		}
		out = append(out, p)
	}
	s.Pieces = out
}

// applyResets subtracts operator-cleared windows: a piece inside a window
// is dropped, one straddling it is cut to the part outside. Sessions keep
// their anchors (the host was on air; only the reward count changes).
func (s *TimeSnapshot) applyResets(resets []store.RewardTimeReset) {
	if len(resets) == 0 {
		return
	}
	s.Resets = resets
	s.ResetBySession = map[string]int64{}
	out := make([]piece, 0, len(s.Pieces)+len(resets)) // a split yields two pieces; never write over unread input
	for _, p := range s.Pieces {
		parts := []piece{p}
		var removed int64
		for _, r := range resets {
			var next []piece
			for _, q := range parts {
				next = append(next, cutPiece(q, r.FromAt, r.ToAt, &removed)...)
			}
			parts = next
		}
		if removed > 0 {
			s.ResetMs += removed
			s.ResetBySession[p.SessionKey] += removed
		}
		out = append(out, parts...)
	}
	s.Pieces = out
}

// cutPiece removes [from, to) from q, returning what is left (0, 1 or 2 pieces).
func cutPiece(q piece, from, to time.Time, removed *int64) []piece {
	if !q.End.After(from) || !q.Start.Before(to) {
		return []piece{q}
	}
	var keep []piece
	if q.Start.Before(from) {
		a := q
		a.End = from
		a.Ms = a.End.Sub(a.Start).Milliseconds()
		if a.Ms > 0 {
			keep = append(keep, a)
		}
	}
	if q.End.After(to) {
		b := q
		b.Start = to
		b.Ms = b.End.Sub(b.Start).Milliseconds()
		if b.Ms > 0 {
			keep = append(keep, b)
		}
	}
	var kept int64
	for _, k := range keep {
		kept += k.Ms
	}
	*removed += q.Ms - kept
	return keep
}

func (s *TimeSnapshot) noteSession(key string, start, end time.Time) {
	if cur, ok := s.SessionStart[key]; !ok || start.Before(cur) {
		s.SessionStart[key] = start
	}
	if cur, ok := s.SessionEnd[key]; !ok || end.After(cur) {
		s.SessionEnd[key] = end
	}
}

func (s *TimeSnapshot) addPieces(cal livetime.Calendar, segID, roomID int64, key string, role, mode int16, start, end, spanStart, spanEnd time.Time, hist, open bool) {
	if start.Before(spanStart) {
		start = spanStart
	}
	if end.After(spanEnd) {
		end = spanEnd
	}
	for _, sl := range cal.DaySlices(start, end) {
		if sl.Ms <= 0 {
			continue
		}
		s.Pieces = append(s.Pieces, piece{SegmentID: segID, RoomID: roomID, SessionKey: key, Role: role, Mode: mode, Day: sl.Day, Start: sl.From, End: sl.To, Ms: sl.Ms, Historical: hist, Open: open})
	}
}

// clipOverlaps enforces "open and closed time never overlap" defensively.
// The time service guarantees it at every committed state; if a corrupted
// row ever breaks that, we count each instant once and raise a finding.
func (s *TimeSnapshot) clipOverlaps() {
	var last time.Time
	out := s.Pieces[:0]
	for _, p := range s.Pieces {
		if !last.IsZero() && p.Start.Before(last) {
			s.Overlaps++
			if !p.End.After(last) {
				continue
			}
			p.Start = last
			p.Ms = p.End.Sub(p.Start).Milliseconds()
		}
		if p.End.After(last) {
			last = p.End
		}
		out = append(out, p)
	}
	s.Pieces = out
}

// Verified is what a version sees in a period.
type Verified struct {
	Ms       int64 // the scalar compared with thresholds (per mode rule / time requirement)
	AudioMs  int64
	VideoMs  int64
	HostMs   int64
	CohostMs int64
	HistMs   int64            // excluded historical time (shown, never paid)
	Sessions map[string]int64 // qualifying ms per session key
	Session  string           // the session the scalar came from (single_session)
}

// qualifies reports whether a piece counts for this version.
func qualifies(v *Policy, p piece) bool {
	if p.Historical && !v.IncludeHistorical {
		return false
	}
	if !v.roleAllowed(p.Role) {
		return false
	}
	switch v.ModeRule {
	case ModeRuleAudio:
		return p.Mode == ModeAudio
	case ModeRuleVideo:
		return p.Mode == ModeVideo
	}
	return true
}

func (v *Policy) scalar(audio, video int64) int64 {
	switch v.ModeRule {
	case ModeRuleAudio:
		return audio
	case ModeRuleVideo:
		return video
	case ModeRuleEither:
		if audio > video {
			return audio
		}
		return video
	case ModeRuleEach:
		if audio < video {
			return audio
		}
		return video
	}
	return audio + video
}

// effectiveMinSessionMs is the session floor used when counting time.
// Explicit min_session_ms always wins. For repeating rewards left at 0,
// the repeat interval itself is the floor so a 24s reconnect cannot tip
// the next paid hour.
func effectiveMinSessionMs(v *Policy) int64 {
	if v == nil {
		return 0
	}
	if v.MinSessionMs > 0 {
		return v.MinSessionMs
	}
	if v.RewardMode == RewardRepeating && v.RepeatIntervalMs > 0 {
		return v.RepeatIntervalMs
	}
	return 0
}

// piecesFor returns the qualifying pieces of a period, applying the time
// requirement's session filter. Pieces that straddle the period window are
// clipped so only the overlap counts (never the full segment ms).
func (s *TimeSnapshot) piecesFor(v *Policy, per Period) ([]piece, map[string]int64) {
	totals := map[string]int64{}
	var raw []piece
	for _, p := range s.Pieces {
		if !p.Start.Before(per.End) || !p.End.After(per.Start) {
			continue
		}
		if per.Kind == PeriodSession && p.SessionKey != per.SessionKey {
			continue
		}
		if !qualifies(v, p) {
			continue
		}
		q := p
		if q.Start.Before(per.Start) {
			q.Start = per.Start
		}
		if q.End.After(per.End) {
			q.End = per.End
		}
		q.Ms = q.End.Sub(q.Start).Milliseconds()
		if q.Ms <= 0 {
			continue
		}
		raw = append(raw, q)
		totals[q.SessionKey] += q.Ms
	}
	minSes := effectiveMinSessionMs(v)
	if minSes > 0 {
		out := raw[:0]
		for _, p := range raw {
			if totals[p.SessionKey] >= minSes {
				out = append(out, p)
			}
		}
		for k, ms := range totals {
			if ms < minSes {
				delete(totals, k)
			}
		}
		raw = out
	}
	return raw, totals
}

// Verified computes the period figure for a version.
func (s *TimeSnapshot) Verified(v *Policy, per Period) Verified {
	out := Verified{Sessions: map[string]int64{}}
	ps, totals := s.piecesFor(v, per)
	for k, ms := range totals {
		out.Sessions[k] = ms
	}
	for _, p := range s.Pieces {
		if p.Historical && !v.IncludeHistorical && p.Start.Before(per.End) && p.End.After(per.Start) {
			out.HistMs += p.Ms
		}
	}
	if v.TimeRequirement == TimeSingleSession {
		// The scalar is the best single session; audio/video split reported
		// for that session only.
		var best string
		var bestMs int64 = -1
		perSession := map[string][2]int64{}
		for _, p := range ps {
			av := perSession[p.SessionKey]
			if p.Mode == ModeAudio {
				av[0] += p.Ms
			} else {
				av[1] += p.Ms
			}
			perSession[p.SessionKey] = av
		}
		for k, av := range perSession {
			if sc := v.scalar(av[0], av[1]); sc > bestMs || (sc == bestMs && k < best) {
				best, bestMs = k, sc
			}
		}
		if bestMs < 0 {
			bestMs = 0
		}
		out.Ms, out.Session = bestMs, best
		av := perSession[best]
		out.AudioMs, out.VideoMs = av[0], av[1]
		for _, p := range ps {
			if p.SessionKey != best {
				continue
			}
			if p.Role == RoleHost {
				out.HostMs += p.Ms
			} else {
				out.CohostMs += p.Ms
			}
		}
		return out
	}
	for _, p := range ps {
		if p.Mode == ModeAudio {
			out.AudioMs += p.Ms
		} else {
			out.VideoMs += p.Ms
		}
		if p.Role == RoleHost {
			out.HostMs += p.Ms
		} else {
			out.CohostMs += p.Ms
		}
	}
	out.Ms = v.scalar(out.AudioMs, out.VideoMs)
	return out
}

// Reach is the instant a threshold was crossed, and the piece it happened in.
type Reach struct {
	At   time.Time
	Role int16
	Mode int16
	OK   bool
}

// ReachedAt walks the qualifying timeline and finds the first instant the
// scalar crosses threshold. For single_session it is the earliest session
// to cross. The crossing is interpolated inside the piece, so the recorded
// time is the real minute, not the evaluation time.
func (s *TimeSnapshot) ReachedAt(v *Policy, per Period, threshold int64) Reach {
	ps, _ := s.piecesFor(v, per)
	if v.TimeRequirement == TimeSingleSession {
		bySession := map[string][]piece{}
		var order []string
		for _, p := range ps {
			if _, ok := bySession[p.SessionKey]; !ok {
				order = append(order, p.SessionKey)
			}
			bySession[p.SessionKey] = append(bySession[p.SessionKey], p)
		}
		var best Reach
		for _, k := range order {
			r := reachWalk(v, bySession[k], threshold)
			if r.OK && (!best.OK || r.At.Before(best.At)) {
				best = r
			}
		}
		return best
	}
	return reachWalk(v, ps, threshold)
}

func reachWalk(v *Policy, ps []piece, threshold int64) Reach {
	var audio, video int64
	for _, p := range ps {
		before := v.scalar(audio, video)
		a, vd := audio, video
		if p.Mode == ModeAudio {
			a += p.Ms
		} else {
			vd += p.Ms
		}
		after := v.scalar(a, vd)
		if before < threshold && after >= threshold {
			// Linear inside the piece: x ms of this piece were needed.
			base := audio
			if p.Mode != ModeAudio {
				base = video
			}
			if v.ModeRule == ModeRuleCombined {
				base = audio + video
			}
			x := threshold - base
			if x < 0 {
				x = 0
			}
			if x > p.Ms {
				x = p.Ms
			}
			return Reach{At: p.Start.Add(time.Duration(x) * time.Millisecond), Role: p.Role, Mode: p.Mode, OK: true}
		}
		audio, video = a, vd
	}
	return Reach{}
}

// DayMs sums one business day's live time (combined per the version's mode
// rule) within the period — "how much of today has counted toward the daily
// target" for a client display. Independent of QualifiedDays' day-count:
// that answers "how many days passed the minimum"; this answers "where is
// today, right now".
func (s *TimeSnapshot) DayMs(v *Policy, per Period, day livetime.Day) int64 {
	ps, _ := s.piecesFor(v, per)
	var audio, video int64
	for _, p := range ps {
		if p.Day != day {
			continue
		}
		if p.Mode == ModeAudio {
			audio += p.Ms
		} else {
			video += p.Ms
		}
	}
	return v.scalar(audio, video)
}

// QualifiedDays counts business days in the period with verified >= minMs.
func (s *TimeSnapshot) QualifiedDays(v *Policy, per Period, minMs int64) int {
	ps, _ := s.piecesFor(v, per)
	byDay := map[livetime.Day][2]int64{}
	for _, p := range ps {
		av := byDay[p.Day]
		if p.Mode == ModeAudio {
			av[0] += p.Ms
		} else {
			av[1] += p.Ms
		}
		byDay[p.Day] = av
	}
	n := 0
	for _, av := range byDay {
		if v.scalar(av[0], av[1]) >= minMs {
			n++
		}
	}
	return n
}

// Sessions lists the distinct session keys touching a period, oldest first.
func (s *TimeSnapshot) Sessions(per Period) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range s.Pieces {
		if !p.Start.Before(per.End) || !p.End.After(per.Start) || seen[p.SessionKey] {
			continue
		}
		seen[p.SessionKey] = true
		out = append(out, p.SessionKey)
	}
	return out
}

// SegmentIDs for evidence: compact, the debugger fetches details.
func (s *TimeSnapshot) SegmentIDs(per Period) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, p := range s.Pieces {
		if !p.Start.Before(per.End) || !p.End.After(per.Start) || seen[p.SegmentID] {
			continue
		}
		seen[p.SegmentID] = true
		out = append(out, p.SegmentID)
	}
	return out
}

// CurrentRoleMode is the open segment's role/mode (for eligibility display only).
func (s *TimeSnapshot) CurrentRoleMode() (int16, int16, bool) {
	if s.Open == nil {
		return 0, 0, false
	}
	return s.Open.Role, s.Open.Mode, true
}
