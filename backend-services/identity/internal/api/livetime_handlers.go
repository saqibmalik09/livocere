package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Verified live time: the host's My Live screen, the dashboard's Live time
// pages, and the accounting-day settings. Every figure here comes from the
// ledger (closed segments) plus the registry (the open one); nothing is
// computed from room wall time.

const (
	maxDayRange   = 400 // labels per days query
	maxSessions   = 500
	maxLiveList   = 2000
	defaultMyDays = 31
)

// ─── shared shapes ───────────────────────────────────────────────────────────

func calendarJSON(c livetime.Calendar, now time.Time) map[string]any {
	today := c.DayOf(now)
	week := c.WeekOf(today)
	return map[string]any{
		"tz":          c.Loc.String(),
		"day_start":   c.DayStartString(),
		"week_start":  strings.ToLower(c.WeekStart.String()),
		"today":       today.String(),
		"week_from":   week.String(),
		"month":       livetime.MonthOf(today).String(),
		"describe":    c.Describe(now),
		"today_start": c.Start(today).UTC().Format(time.RFC3339),
		"today_end":   c.End(today).UTC().Format(time.RFC3339),
		"server_now":  now.UTC().Format(time.RFC3339Nano),
	}
}

func userNowJSON(u livetime.UserNow) map[string]any {
	out := map[string]any{
		"today_ms": u.TodayMs, "week_ms": u.WeekMs, "month_ms": u.MonthMs, "lifetime_ms": u.LifetimeMs,
		"historical_ms": u.HistMs, "live": u.Live, "running_ms": u.RunningMs, "counting": u.Counting,
		"paused_ms": u.PausedMs, "pending_ms": u.Pending,
	}
	if u.RoomID != 0 {
		out["room_id"] = strconv.FormatInt(u.RoomID, 10)
	}
	return out
}

func dayRowJSON(d store.LiveTimeDayRow) map[string]any {
	return map[string]any{
		"day":             livetime.DayFromDate(d.Day).String(),
		"total_ms":        d.Total(),
		"host_video_ms":   d.HostVideoMs,
		"host_audio_ms":   d.HostAudioMs,
		"cohost_video_ms": d.CohostVideoMs,
		"cohost_audio_ms": d.CohostAudioMs,
		"historical_ms":   d.HistMs,
	}
}

func sessionJSON(x store.LiveTimeSession) map[string]any {
	out := map[string]any{
		"room_id":     strconv.FormatInt(x.RoomID, 10),
		"user_id":     strconv.FormatInt(x.UserID, 10),
		"role":        roleName(x.Role),
		"kind":        x.Kind,
		"title":       x.Title,
		"started_at":  x.StartedAt.UTC().Format(time.RFC3339),
		"ended_at":    x.EndedAt.UTC().Format(time.RFC3339),
		"verified_ms": x.VerifiedMs,
		"audio_ms":    x.AudioMs,
		"video_ms":    x.VideoMs,
		"paused_ms":   x.PausedMs,
		"segments":    x.Segments,
		"beats":       x.Beats,
		"max_gap_ms":  x.MaxGapMs,
		"end_reason":  x.EndReason,
		"historical":  x.Source == livetime.SourceBackfill,
		"live":        false,
		"room_end":    x.RoomEnd,
	}
	if x.RoomEndedAt != nil {
		out["room_ended_at"] = x.RoomEndedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func segmentJSON(g store.LiveTimeSegment) map[string]any {
	out := map[string]any{
		"id":             strconv.FormatInt(g.ID, 10),
		"user_id":        strconv.FormatInt(g.UserID, 10),
		"role":           roleName(g.Role),
		"mode":           modeName(g.Mode),
		"segment_no":     g.SegmentNo,
		"started_at":     g.StartedAt.UTC().Format(time.RFC3339Nano),
		"ended_at":       g.EndedAt.UTC().Format(time.RFC3339Nano),
		"duration_ms":    g.DurationMs,
		"end_reason":     g.EndReason,
		"last_seen_at":   g.LastSeenAt.UTC().Format(time.RFC3339Nano),
		"beats":          g.Beats,
		"max_gap_ms":     g.MaxBeatGapMs,
		"gap_before_ms":  g.GapBeforeMs,
		"gap_cause":      gapName(g.GapCause),
		"allowance_ms":   g.AllowanceMs,
		"calc_version":   g.CalcVersion,
		"instance_id":    g.InstanceID,
		"historical":     g.Source == livetime.SourceBackfill,
		"aggregated":     g.AggState == 2,
		"proof_quality":  proofQuality(g),
	}
	if g.FirstBeatAt != nil {
		out["first_beat_at"] = g.FirstBeatAt.UTC().Format(time.RFC3339Nano)
	}
	return out
}

func openJSON(o store.LiveTimeOpen, run livetime.Running, lastSeen time.Time, now time.Time) map[string]any {
	return map[string]any{
		"user_id":      strconv.FormatInt(o.UserID, 10),
		"room_id":      strconv.FormatInt(o.RoomID, 10),
		"segment_id":   strconv.FormatInt(o.SegmentID, 10),
		"role":         roleName(o.Role),
		"mode":         modeName(o.Mode),
		"segment_no":   run.SegmentNo,
		"started_at":   o.StartedAt.UTC().Format(time.RFC3339),
		"last_seen_at": lastSeen.UTC().Format(time.RFC3339Nano),
		"silent_ms":    now.Sub(lastSeen).Milliseconds(),
		"allowance_ms": o.AllowanceMs,
		"verified_ms":  run.VerifiedMs,
		"paused_ms":    run.PausedMs,
		"counting":     run.Counting,
		"instance_id":  o.InstanceID,
	}
}

func auditJSON(a store.LiveTimeAudit) map[string]any {
	out := map[string]any{
		"id":          strconv.FormatInt(a.ID, 10),
		"at":          a.At.UTC().Format(time.RFC3339Nano),
		"event":       livetime.EventName(a.Event),
		"instance_id": a.InstanceID,
		"detail":      a.Detail,
	}
	if a.UserID != 0 {
		out["user_id"] = strconv.FormatInt(a.UserID, 10)
	}
	if a.SegmentID != 0 {
		out["segment_id"] = strconv.FormatInt(a.SegmentID, 10)
	}
	if a.RequestID != "" {
		out["request_id"] = a.RequestID
	}
	return out
}

func findingJSON(f store.LiveTimeFinding) map[string]any {
	out := map[string]any{
		"id": strconv.FormatInt(f.ID, 10), "kind": f.Kind, "severity": f.Severity, "detail": f.Detail,
		"found_at": f.FoundAt.UTC().Format(time.RFC3339), "resolved": f.ResolvedAt != nil,
	}
	if f.UserID != 0 {
		out["user_id"] = strconv.FormatInt(f.UserID, 10)
	}
	if f.RoomID != 0 {
		out["room_id"] = strconv.FormatInt(f.RoomID, 10)
	}
	if f.Day != nil {
		out["day"] = livetime.DayFromDate(*f.Day).String()
	}
	if f.ResolvedAt != nil {
		out["resolved_at"] = f.ResolvedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func roleName(r int16) string {
	if r == livetime.RoleCohost {
		return "cohost"
	}
	return "host"
}

func modeName(m int16) string {
	if m == livetime.ModeAudio {
		return "audio"
	}
	return "video"
}

func gapName(g int16) string {
	switch g {
	case livetime.GapClient:
		return "client"
	case livetime.GapPlatform:
		return "platform"
	case livetime.GapMedia:
		return "media"
	}
	return ""
}

// proofQuality grades how well a segment's duration is backed by heartbeats:
// strong (steady beats), thin (long gaps inside the allowance), none (no
// beat at all — the allowance alone), historical (backfilled, no proof).
func proofQuality(g store.LiveTimeSegment) string {
	if g.Source == livetime.SourceBackfill {
		return "historical"
	}
	if g.Beats == 0 {
		return "none"
	}
	if g.AllowanceMs > 0 && g.MaxBeatGapMs > g.AllowanceMs*3/4 {
		return "thin"
	}
	return "strong"
}

// dayRange reads ?from=&to= (YYYY-MM-DD labels, inclusive). Defaults: today.
func dayRange(r *http.Request, cal livetime.Calendar, now time.Time, defaultDays int) (livetime.Day, livetime.Day, error) {
	today := cal.DayOf(now)
	to := today
	from := today.AddDays(-(defaultDays - 1))
	if defaultDays <= 1 {
		from = today
	}
	q := r.URL.Query()
	if s := q.Get("to"); s != "" {
		d, err := livetime.ParseDay(s)
		if err != nil {
			return from, to, httpx.E(http.StatusBadRequest, "invalid_day", "to must be YYYY-MM-DD.")
		}
		to = d
		if q.Get("from") == "" {
			from = to
		}
	}
	if s := q.Get("from"); s != "" {
		d, err := livetime.ParseDay(s)
		if err != nil {
			return from, to, httpx.E(http.StatusBadRequest, "invalid_day", "from must be YYYY-MM-DD.")
		}
		from = d
	}
	if to.Before(from) {
		from, to = to, from
	}
	if from.Before(to.AddDays(-(maxDayRange - 1))) {
		return from, to, httpx.E(http.StatusBadRequest, "range_too_wide", "Pick at most 400 days.")
	}
	return from, to, nil
}

// daysWithLive merges the open segment / un-aggregated closes into the day
// rows so a live host's today is right now, not after the next aggregation.
func (h *handlers) daysWithLive(ctx context.Context, userID int64, cal livetime.Calendar, from, to livetime.Day, now time.Time) ([]map[string]any, livetime.UserNow, error) {
	rows, err := h.store.LiveTimeDaysBetween(ctx, userID, from.Date(), to.Date(), maxDayRange)
	if err != nil {
		return nil, livetime.UserNow{}, err
	}
	un, err := h.live.Time().UserNow(ctx, userID, now)
	if err != nil {
		return nil, un, err
	}
	today := cal.DayOf(now)
	out := make([]map[string]any, 0, len(rows)+1)
	hadToday := false
	liveMs := un.RunningMs + un.Pending
	for _, d := range rows {
		j := dayRowJSON(d)
		if livetime.DayFromDate(d.Day) == today {
			hadToday = true
			if liveMs > 0 {
				j["total_ms"] = d.Total() + liveMs
				j["live_ms"] = liveMs
			}
		}
		out = append(out, j)
	}
	if !hadToday && liveMs > 0 && !today.Before(from) && !to.Before(today) {
		out = append(out, map[string]any{
			"day": today.String(), "total_ms": liveMs, "live_ms": liveMs,
			"host_video_ms": 0, "host_audio_ms": 0, "cohost_video_ms": 0, "cohost_audio_ms": 0, "historical_ms": 0,
		})
		sort.Slice(out, func(i, j int) bool { return out[i]["day"].(string) > out[j]["day"].(string) })
	}
	return out, un, nil
}

// sessionsWithLive lists sessions in a label range, with the open room (if
// any) as a live row at the top.
func (h *handlers) sessionsWithLive(ctx context.Context, userID int64, cal livetime.Calendar, from, to livetime.Day, now time.Time) ([]map[string]any, error) {
	start, end := cal.Window(from, to)
	rows, err := h.store.LiveTimeSessionsBetween(ctx, userID, start, end, maxSessions)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows)+1)
	lt := h.live.Time()
	un, _ := lt.UserNow(ctx, userID, now)
	liveRoom := int64(0)
	if un.Live {
		liveRoom = un.RoomID
	}
	for _, x := range rows {
		j := sessionJSON(x)
		if x.RoomID == liveRoom {
			// Closed segments of the room they are in now + the running one.
			run := lt.Running(userID, x.RoomID, now)
			j["live"] = true
			j["counting"] = run.Counting
			j["verified_ms"] = run.VerifiedMs
			j["paused_ms"] = run.PausedMs
			j["segments"] = run.SegmentNo
			delete(j, "ended_at")
			liveRoom = 0
		}
		out = append(out, j)
	}
	if liveRoom != 0 {
		run := lt.Running(userID, liveRoom, now)
		brief, err := h.store.LiveRoomBrief(ctx, liveRoom)
		row := map[string]any{
			"room_id": strconv.FormatInt(liveRoom, 10), "user_id": strconv.FormatInt(userID, 10),
			"live": true, "counting": run.Counting, "verified_ms": run.VerifiedMs, "paused_ms": run.PausedMs,
			"segments": run.SegmentNo, "historical": false, "end_reason": "",
		}
		if err == nil {
			row["kind"], row["title"] = brief.Kind, brief.Title
			row["started_at"] = brief.StartedAt.UTC().Format(time.RFC3339)
			row["role"] = "host"
			if brief.HostID != userID {
				row["role"] = "cohost"
			}
		}
		out = append([]map[string]any{row}, out...)
	}
	return out, nil
}

// ─── me ──────────────────────────────────────────────────────────────────────

// myLiveTime: GET /v1/me/live-time — today / week / month / lifetime, live.
func (h *handlers) myLiveTime(w http.ResponseWriter, r *http.Request, p principal) {
	now := time.Now()
	lt := h.live.Time()
	cal := lt.Calendar()
	un, err := lt.UserNow(r.Context(), p.UserID, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"now": userNowJSON(un), "calendar": calendarJSON(cal, now),
	})
}

// myLiveTimeDays: GET /v1/me/live-time/days?from&to (default last 31 days).
func (h *handlers) myLiveTimeDays(w http.ResponseWriter, r *http.Request, p principal) {
	now := time.Now()
	cal := h.live.Time().Calendar()
	from, to, err := dayRange(r, cal, now, defaultMyDays)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	days, un, err := h.daysWithLive(r.Context(), p.UserID, cal, from, to, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": from.String(), "to": to.String(), "days": days, "now": userNowJSON(un), "calendar": calendarJSON(cal, now),
	})
}

// myLiveTimeSessions: GET /v1/me/live-time/sessions?day=YYYY-MM-DD (default today).
func (h *handlers) myLiveTimeSessions(w http.ResponseWriter, r *http.Request, p principal) {
	now := time.Now()
	cal := h.live.Time().Calendar()
	from, to, err := dayRange(r, cal, now, 1)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if s := r.URL.Query().Get("day"); s != "" {
		d, err := livetime.ParseDay(s)
		if err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_day", "day must be YYYY-MM-DD."))
			return
		}
		from, to = d, d
	}
	rows, err := h.sessionsWithLive(r.Context(), p.UserID, cal, from, to, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": from.String(), "to": to.String(), "sessions": rows, "calendar": calendarJSON(cal, now),
	})
}

// ─── admin ───────────────────────────────────────────────────────────────────

// adminLiveTimeSearch: GET /v1/admin/live-time/search?q= — accounts by id,
// username, email, phone or name, each with today / lifetime and live state.
func (h *handlers) adminLiveTimeSearch(w http.ResponseWriter, r *http.Request, _ principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		httpx.WriteList(w, "OK", []map[string]any{}, "")
		return
	}
	ids, err := h.store.SearchAdminAccounts(r.Context(), q, queryLimit(r, 20, 40))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	hits, err := h.store.LoadAdminSearchHits(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	lt := h.live.Time()
	out := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		j := modHitJSON(hit)
		j["email"] = hit.Email
		j["phone"] = hit.Phone
		if un, err := lt.UserNow(r.Context(), hit.ID, now); err == nil {
			j["time"] = userNowJSON(un)
		}
		out = append(out, j)
	}
	httpx.WriteList(w, "OK", out, "")
}

// adminLiveTimeUser: GET /v1/admin/live-time/users/{id}?from&to — the host
// header, running figures, day rows and sessions over a label range.
func (h *handlers) adminLiveTimeUser(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	lt := h.live.Time()
	cal := lt.Calendar()
	from, to, err := dayRange(r, cal, now, defaultMyDays)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	hits, err := h.store.LoadAdminSearchHits(r.Context(), []int64{id})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if len(hits) == 0 {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "No such account."))
		return
	}
	days, un, err := h.daysWithLive(r.Context(), id, cal, from, to, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	sessions, err := h.sessionsWithLive(r.Context(), id, cal, from, to, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	user := modHitJSON(hits[0])
	user["email"], user["phone"] = hits[0].Email, hits[0].Phone
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"user": user, "now": userNowJSON(un), "calendar": calendarJSON(cal, now),
		"from": from.String(), "to": to.String(), "days": days, "sessions": sessions,
	})
}

// adminLiveTimeSessions: GET /v1/admin/live-time/users/{id}/sessions?from&to
func (h *handlers) adminLiveTimeSessions(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	cal := h.live.Time().Calendar()
	from, to, err := dayRange(r, cal, now, 1)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rows, err := h.sessionsWithLive(r.Context(), id, cal, from, to, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"from": from.String(), "to": to.String(), "sessions": rows})
}

// adminLiveTimeRoom: GET /v1/admin/live-time/rooms/{id} — the proof timeline
// of one room: header, every segment, every transition, the open rows.
func (h *handlers) adminLiveTimeRoom(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	brief, err := h.store.LiveRoomBrief(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	segs, err := h.store.LiveTimeRoomSegments(r.Context(), id, brief.StartedAt)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	audit, err := h.store.LiveTimeRoomAudit(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	lt := h.live.Time()
	open := make([]map[string]any, 0, 2)
	for _, ov := range lt.OpenAll(now) {
		if ov.Open.RoomID == id {
			open = append(open, openJSON(ov.Open, ov.Running, ov.LastSeen, now))
		}
	}
	userIDs := map[int64]struct{}{brief.HostID: {}}
	segOut := make([]map[string]any, 0, len(segs))
	perUser := map[int64]int64{}
	for _, g := range segs {
		userIDs[g.UserID] = struct{}{}
		perUser[g.UserID] += g.DurationMs
		segOut = append(segOut, segmentJSON(g))
	}
	ids := make([]int64, 0, len(userIDs))
	for u := range userIDs {
		ids = append(ids, u)
	}
	hits, _ := h.store.LoadAdminSearchHits(r.Context(), ids)
	people := make(map[string]any, len(hits))
	for _, hit := range hits {
		j := modHitJSON(hit)
		j["verified_ms"] = perUser[hit.ID]
		people[strconv.FormatInt(hit.ID, 10)] = j
	}
	auditOut := make([]map[string]any, 0, len(audit))
	for _, a := range audit {
		auditOut = append(auditOut, auditJSON(a))
	}
	room := map[string]any{
		"id": strconv.FormatInt(brief.ID, 10), "host_id": strconv.FormatInt(brief.HostID, 10), "kind": brief.Kind,
		"title": brief.Title, "started_at": brief.StartedAt.UTC().Format(time.RFC3339), "end_reason": brief.EndReason,
		"client_id": brief.ClientID, "live": brief.EndedAt == nil,
	}
	if brief.EndedAt != nil {
		room["ended_at"] = brief.EndedAt.UTC().Format(time.RFC3339)
		room["wall_ms"] = brief.EndedAt.Sub(brief.StartedAt).Milliseconds()
	} else {
		room["wall_ms"] = now.Sub(brief.StartedAt).Milliseconds()
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"room": room, "people": people, "segments": segOut, "open": open, "audit": auditOut,
		"host_verified_ms": perUser[brief.HostID], "server_now": now.UTC().Format(time.RFC3339Nano),
	})
}

// adminLiveTimeDays: GET /v1/admin/live-time/days?from&to — platform totals
// per accounting day and the top hosts of the range.
func (h *handlers) adminLiveTimeDays(w http.ResponseWriter, r *http.Request, _ principal) {
	now := time.Now()
	cal := h.live.Time().Calendar()
	from, to, err := dayRange(r, cal, now, 7)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	days, err := h.store.LiveTimePlatformDays(r.Context(), from.Date(), to.Date())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	top, err := h.store.LiveTimeTopHosts(r.Context(), from.Date(), to.Date(), queryLimit(r, 20, 100))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ids := make([]int64, 0, len(top))
	for _, t := range top {
		ids = append(ids, t.UserID)
	}
	hits, _ := h.store.LoadAdminSearchHits(r.Context(), ids)
	byID := make(map[int64]store.AdminSearchHit, len(hits))
	for _, hit := range hits {
		byID[hit.ID] = hit
	}
	dayOut := make([]map[string]any, 0, len(days))
	for _, d := range days {
		dayOut = append(dayOut, map[string]any{
			"day": livetime.DayFromDate(d.Day).String(), "hosts": d.Hosts, "total_ms": d.Total(),
			"host_video_ms": d.HostVideoMs, "host_audio_ms": d.HostAudioMs,
			"cohost_video_ms": d.CohostVideoMs, "cohost_audio_ms": d.CohostAudioMs, "historical_ms": d.HistMs,
		})
	}
	topOut := make([]map[string]any, 0, len(top))
	for _, t := range top {
		j := dayRowJSON(t)
		delete(j, "day")
		j["user_id"] = strconv.FormatInt(t.UserID, 10)
		if hit, ok := byID[t.UserID]; ok {
			j["user"] = modHitJSON(hit)
		}
		topOut = append(topOut, j)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"from": from.String(), "to": to.String(), "days": dayOut, "top": topOut, "calendar": calendarJSON(cal, now),
	})
}

// adminLiveTimeLive: GET /v1/admin/live-time/live — everyone counting right
// now on this process, with the figure the ledger would close them at.
func (h *handlers) adminLiveTimeLive(w http.ResponseWriter, r *http.Request, _ principal) {
	now := time.Now()
	all := h.live.Time().OpenAll(now)
	sort.Slice(all, func(i, j int) bool { return all[i].Open.StartedAt.Before(all[j].Open.StartedAt) })
	if len(all) > maxLiveList {
		all = all[:maxLiveList]
	}
	ids := make([]int64, 0, len(all))
	for _, ov := range all {
		ids = append(ids, ov.Open.UserID)
	}
	hits, _ := h.store.LoadAdminSearchHits(r.Context(), ids)
	byID := make(map[int64]store.AdminSearchHit, len(hits))
	for _, hit := range hits {
		byID[hit.ID] = hit
	}
	out := make([]map[string]any, 0, len(all))
	for _, ov := range all {
		j := openJSON(ov.Open, ov.Running, ov.LastSeen, now)
		if hit, ok := byID[ov.Open.UserID]; ok {
			j["user"] = modHitJSON(hit)
		}
		out = append(out, j)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": out, "count": len(all), "server_now": now.UTC().Format(time.RFC3339Nano)})
}

// adminLiveTimeFindings: GET /v1/admin/live-time/findings?all=1&before=&limit=
func (h *handlers) adminLiveTimeFindings(w http.ResponseWriter, r *http.Request, _ principal) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	rows, err := h.store.LiveTimeFindings(r.Context(), r.URL.Query().Get("all") == "1", before, queryLimit(r, 50, 200))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	next := ""
	for _, f := range rows {
		out = append(out, findingJSON(f))
	}
	if len(rows) > 0 && len(rows) >= queryLimit(r, 50, 200) {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	httpx.WriteList(w, "OK", out, next)
}

// adminLiveTimeResolve: POST /v1/admin/live-time/findings/{id}/resolve
func (h *handlers) adminLiveTimeResolve(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.ResolveLiveTimeFinding(r.Context(), id, p.UserID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Resolved.", nil)
}

// adminLiveTimeRebuildUser: POST /v1/admin/live-time/users/{id}/rebuild —
// recompute every day of one host from the ledger (after a finding).
func (h *handlers) adminLiveTimeRebuildUser(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	n, err := h.live.Time().RebuildUser(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	_ = h.store.ResolveLiveTimeFindingsFor(r.Context(), id, p.UserID)
	httpx.WriteJSON(w, http.StatusOK, "Rebuilt.", map[string]any{"days": n})
}

// adminLiveTimeRebuildAll: POST /v1/admin/live-time/rebuild — re-project the
// whole ledger under the calendar in settings (background; progress on health).
func (h *handlers) adminLiveTimeRebuildAll(w http.ResponseWriter, r *http.Request, _ principal) {
	lt := h.live.Time()
	cal := lt.Calendar()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
		defer cancel()
		if err := lt.RebuildAll(ctx, cal); err != nil {
			slog.Error("livetime: rebuild-all", "err", err)
		}
	}()
	httpx.WriteJSON(w, http.StatusAccepted, "Rebuild started.", map[string]any{"tz": cal.Loc.String(), "day_start": cal.DayStartString()})
}

// adminLiveTimeHealth: GET /v1/admin/live-time/health
func (h *handlers) adminLiveTimeHealth(w http.ResponseWriter, r *http.Request, _ principal) {
	lt := h.live.Time()
	st, err := lt.Health(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	findings, _ := h.store.OpenLiveTimeFindingCount(r.Context())
	m := lt.Metrics()
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"aggregator":             st,
		"open_segments":          lt.OpenCount(),
		"checkpoint_interval_ms": lt.CheckpointInterval().Milliseconds(),
		"open_findings":          findings,
		"instance_id":            lt.InstanceID(),
		"counters": map[string]int64{
			"opened": m.Opened.Load(), "closed": m.Closed.Load(), "splits": m.Splits.Load(),
			"checkpoints": m.Checkpoints.Load(), "checkpoint_rows": m.CheckpointRows.Load(),
			"clock_steps": m.ClockSteps.Load(), "stale_beats": m.StaleBeats.Load(),
			"agg_batches": m.AggBatches.Load(), "agg_segments": m.AggSegments.Load(), "agg_failures": m.AggFailures.Load(),
		},
		"server_now": time.Now().UTC().Format(time.RFC3339Nano),
	})
}

// ─── settings: accounting day ────────────────────────────────────────────────

func (h *handlers) liveTimeSettingsJSON(ctx context.Context) map[string]any {
	lt := h.live.Time()
	cal := lt.Calendar()
	now := time.Now()
	out := map[string]any{
		"day_tz":             h.settings.String(livetime.KeyDayTZ, "UTC"),
		"day_start":          h.settings.String(livetime.KeyDayStart, "00:00"),
		"week_start":         h.settings.String(livetime.KeyWeekStart, "monday"),
		"allowance_beats":    h.settings.Int(livetime.KeyAllowanceBeats, 2),
		"checkpoint_min_sec": h.settings.Int(livetime.KeyCheckpointMinSec, 3),
		"host_beat_sec":      15,
		"cohost_beat_sec":    20,
		"allowance_host_sec":   int(lt.Allowance(livetime.RoleHost) / time.Second),
		"allowance_cohost_sec": int(lt.Allowance(livetime.RoleCohost) / time.Second),
		"calendar":           calendarJSON(cal, now),
	}
	if st, err := lt.Health(ctx); err == nil {
		out["aggregator"] = st
	}
	return out
}

// adminLiveTimeSettingsGet: GET /v1/admin/settings/live-time
func (h *handlers) adminLiveTimeSettingsGet(w http.ResponseWriter, r *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", h.liveTimeSettingsJSON(r.Context()))
}

// adminLiveTimeSettingsPut: PUT /v1/admin/settings/live-time
// {day_tz, day_start, week_start, allowance_beats, checkpoint_min_sec}.
// A calendar change starts a full re-projection in the background; until it
// finishes the aggregator holds and the health line says so.
func (h *handlers) adminLiveTimeSettingsPut(w http.ResponseWriter, r *http.Request, p principal) {
	var req struct {
		DayTZ            *string `json:"day_tz"`
		DayStart         *string `json:"day_start"`
		WeekStart        *string `json:"week_start"`
		AllowanceBeats   *int    `json:"allowance_beats"`
		CheckpointMinSec *int    `json:"checkpoint_min_sec"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	lt := h.live.Time()
	before := lt.Calendar()
	tz := h.settings.String(livetime.KeyDayTZ, "UTC")
	start := h.settings.String(livetime.KeyDayStart, "00:00")
	week := h.settings.String(livetime.KeyWeekStart, "monday")
	if req.DayTZ != nil {
		tz = strings.TrimSpace(*req.DayTZ)
	}
	if req.DayStart != nil {
		start = strings.TrimSpace(*req.DayStart)
	}
	if req.WeekStart != nil {
		week = strings.ToLower(strings.TrimSpace(*req.WeekStart))
	}
	after, err := livetime.ParseCalendar(tz, start, week)
	if err != nil {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_calendar", err.Error()))
		return
	}
	if req.AllowanceBeats != nil && (*req.AllowanceBeats < 1 || *req.AllowanceBeats > 10) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_allowance", "Allowance must be 1–10 heartbeats."))
		return
	}
	if req.CheckpointMinSec != nil && (*req.CheckpointMinSec < 1 || *req.CheckpointMinSec > 120) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_checkpoint", "Checkpoint interval must be 1–120 seconds."))
		return
	}
	save := func(key string, v any) error {
		b, _ := json.Marshal(v)
		if err := h.store.UpsertSetting(r.Context(), key, b); err != nil {
			return err
		}
		h.settings.Put(key, b)
		return nil
	}
	for _, kv := range []struct {
		k string
		v any
	}{
		{livetime.KeyDayTZ, after.Loc.String()}, {livetime.KeyDayStart, after.DayStartString()},
		{livetime.KeyWeekStart, strings.ToLower(after.WeekStart.String())},
	} {
		if err := save(kv.k, kv.v); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if req.AllowanceBeats != nil {
		if err := save(livetime.KeyAllowanceBeats, *req.AllowanceBeats); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	if req.CheckpointMinSec != nil {
		if err := save(livetime.KeyCheckpointMinSec, *req.CheckpointMinSec); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	msg := "Live time settings saved."
	if !before.Same(after) {
		msg = "Live time settings saved. Day totals are being rebuilt for the new day definition."
		slog.Info("livetime: calendar changed", "by", p.UserID, "tz", after.Loc.String(), "day_start", after.DayStartString(), "week_start", after.WeekStart.String())
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
			defer cancel()
			if err := lt.RebuildAll(ctx, after); err != nil {
				slog.Error("livetime: rebuild-all after settings change", "err", err)
			}
		}()
	}
	httpx.WriteJSON(w, http.StatusOK, msg, h.liveTimeSettingsJSON(r.Context()))
}

// ─── metrics ─────────────────────────────────────────────────────────────────

// metrics: GET /metrics — Prometheus text format, bearer token from env.
func (h *handlers) metrics(w http.ResponseWriter, r *http.Request) {
	if h.metricsToken == "" || r.Header.Get("Authorization") != "Bearer "+h.metricsToken {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	h.live.Time().WriteMetrics(w)
}
