package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/rewards"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Live rewards: the host's My Rewards screen, the pre-live eligibility
// sheet, claims, and the dashboard's Live Rewards section (health, payouts,
// daily/weekly/monthly, campaigns + editor + simulator, user debugger,
// findings, settings). Every day label and timestamp follows the Live Time
// business calendar so the two sections agree on "which day".

func (h *handlers) rewardsOn(w http.ResponseWriter) bool {
	if h.rewards == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "rewards_unavailable", "Live rewards are not available."))
		return false
	}
	return true
}

func rewardErr(w http.ResponseWriter, err error) {
	var ve rewards.ValidationError
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &ve):
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+ve.Field, ve.Msg))
	case errors.As(err, &pgErr) && (pgErr.Code == "23514" || pgErr.Code == "23502" || pgErr.Code == "23505"):
		// A rule the schema refused (check / not-null / unique). The constraint
		// name is the schema's vocabulary, not SQL text, so the editor can show it.
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_rule", "The rule was refused by the database constraint "+pgErr.ConstraintName+". Adjust the rule and try again."))
	case errors.Is(err, store.ErrNotFound):
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
	case errors.Is(err, rewards.ErrNothingToClaim):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
	case errors.Is(err, rewards.ErrClaimLimit):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "claim_limit", "You have reached today's claim limit."))
	case errors.Is(err, rewards.ErrOverdraft):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "overdraft", "The balance cannot cover this reversal."))
	case errors.Is(err, store.ErrRewardConflict):
		httpx.WriteError(w, httpx.E(http.StatusConflict, "conflict", "Changed concurrently; try again."))
	default:
		httpx.WriteError(w, err)
	}
}

// ─── user ────────────────────────────────────────────────────────────────────

// myRewards: GET /v1/me/rewards?range=today|week|month|all|custom&from&to
func (h *handlers) myRewards(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	now := time.Now()
	q := r.URL.Query()
	sum, err := h.rewards.UserSummary(r.Context(), p.UserID, now, q.Get("range"), q.Get("from"), q.Get("to"))
	if err != nil {
		rewardErr(w, err)
		return
	}
	claim, _ := h.rewards.ClaimableNow(r.Context(), p.UserID, now)
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"summary": sum, "claimable": claim, "calendar": h.rewards.CalendarInfo(now), "enabled": h.rewards.Enabled(),
	})
}

// myRewardHistory: GET /v1/me/rewards/history?from&to&status&asset&cursor&limit
func (h *handlers) myRewardHistory(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	now := time.Now()
	f, err := rewardFilter(r, h.rewards.Calendar(), now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// A user's own history is bounded to reward.history_max_days (40 by
	// default): the keyset page never walks older than that.
	floor := h.rewards.HistoryFloor(now)
	if f.From.IsZero() || f.From.Before(floor) {
		f.From = floor
	}
	page, err := h.rewards.UserHistory(r.Context(), p.UserID, now, f)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"days": page.Days, "cursor": page.Cursor, "calendar": h.rewards.CalendarInfo(now),
		"history_days": h.rewards.HistoryMaxDays()})
}

// myRewardDetail: GET /v1/me/rewards/{id}
func (h *handlers) myRewardDetail(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.rewards.RewardDetail(r.Context(), id, time.Now())
	if err != nil {
		rewardErr(w, err)
		return
	}
	if d.UserID != p.UserID {
		httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", d)
}

// myRewardEligibility: GET /v1/me/rewards/eligibility?role=host|cohost&mode=audio|video
// — the pre-live sheet and the HUD chip: per campaign, am I eligible, what is
// next, when. role/mode are the presumption for a user who is not live yet.
func (h *handlers) myRewardEligibility(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	var role, mode int16
	switch r.URL.Query().Get("role") {
	case "host":
		role = rewards.RoleHost
	case "cohost":
		role = rewards.RoleCohost
	}
	switch r.URL.Query().Get("mode") {
	case "audio":
		mode = rewards.ModeAudio
	case "video":
		mode = rewards.ModeVideo
	}
	// Live users read the stored snapshot (primary-key probes, no
	// re-evaluation on the request path); the pre-live sheet dry-runs.
	// Stale snapshots fall back to a dry-run inside UserProgress so the
	// chip matches the dashboard. Member response drops USER_ROLE-
	// mismatched campaigns — another role's card is noise, not status.
	el, err := h.rewards.UserProgress(r.Context(), p.UserID, time.Now(), role, mode)
	if err != nil {
		rewardErr(w, err)
		return
	}
	el.Campaigns = rewards.MemberFacingCampaigns(el.Campaigns)
	el.Calendar = h.rewards.CalendarInfo(time.Now())
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"eligibility": el, "enabled": h.rewards.Enabled()})
}

// myRewardClaim: POST /v1/me/rewards/claim {asset, idem_key}
func (h *handlers) myRewardClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	var req struct {
		Asset   string `json:"asset"`
		IdemKey string `json:"idem_key"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.rewards.Claim(r.Context(), p.UserID, req.Asset, req.IdemKey)
	if err != nil {
		rewardErr(w, err)
		return
	}
	views := make([]rewards.LedgerView, 0, len(res.Claimed))
	for _, l := range res.Claimed {
		views = append(views, h.rewards.View(l))
	}
	httpx.WriteJSON(w, http.StatusOK, "Added to your balance.", map[string]any{"claim": res, "rewards": views})
}

func rewardFilter(r *http.Request, cal livetime.Calendar, now time.Time) (store.RewardLedgerFilter, error) {
	q := r.URL.Query()
	f := store.RewardLedgerFilter{Limit: queryLimit(r, 50, 200), Status: q.Get("status"), Asset: q.Get("asset"), Source: q.Get("source"), EntryKind: q.Get("kind")}
	if q.Get("from") != "" || q.Get("to") != "" {
		from, to, err := dayRange(r, cal, now, 31)
		if err != nil {
			return f, err
		}
		f.From, f.To = cal.Start(from), cal.End(to)
	}
	if c := q.Get("cursor"); c != "" {
		parts := strings.SplitN(c, "|", 2)
		if len(parts) == 2 {
			if t, err := time.Parse(time.RFC3339Nano, parts[0]); err == nil {
				f.BeforeAt = t
			}
			f.BeforeID, _ = strconv.ParseInt(parts[1], 10, 64)
		}
	}
	if v := q.Get("campaign_id"); v != "" {
		f.CampaignID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("user_id"); v != "" {
		f.UserID, _ = strconv.ParseInt(v, 10, 64)
	}
	return f, nil
}

func reverseFilterBody(campaignID, fromS, toS string, userIDs []string, cal livetime.Calendar) (rewards.ReverseFilter, error) {
	f := rewards.ReverseFilter{}
	if campaignID == "" {
		return f, httpx.E(http.StatusBadRequest, "invalid_campaign_id", "Pick one campaign.")
	}
	cid, err := strconv.ParseInt(campaignID, 10, 64)
	if err != nil || cid == 0 {
		return f, httpx.E(http.StatusBadRequest, "invalid_campaign_id", "Invalid campaign.")
	}
	f.CampaignID = cid
	now := time.Now()
	today := cal.DayOf(now)
	fromDay, toDay := today, today
	if fromS != "" {
		d, err := livetime.ParseDay(fromS)
		if err != nil {
			return f, httpx.E(http.StatusBadRequest, "invalid_day", "from must be YYYY-MM-DD.")
		}
		fromDay = d
	}
	if toS != "" {
		d, err := livetime.ParseDay(toS)
		if err != nil {
			return f, httpx.E(http.StatusBadRequest, "invalid_day", "to must be YYYY-MM-DD.")
		}
		toDay = d
	}
	if fromS != "" || toS != "" {
		if toDay.Before(fromDay) {
			return f, httpx.E(http.StatusBadRequest, "invalid_day", "to must be on or after from.")
		}
		f.From, f.To = cal.Start(fromDay), cal.End(toDay)
	}
	for _, s := range userIDs {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id == 0 {
			continue
		}
		f.UserIDs = append(f.UserIDs, id)
	}
	return f, nil
}

// ─── admin: health / stats / payouts ─────────────────────────────────────────

func (h *handlers) adminRewardHealth(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	hl, err := h.rewards.Health(r.Context(), time.Now())
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", hl)
}

// adminRewardStats: GET /v1/admin/rewards/stats?bucket=day|week|month&from&to&campaign_id
func (h *handlers) adminRewardStats(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	q := r.URL.Query()
	var cid int64
	if v := q.Get("campaign_id"); v != "" {
		cid, _ = strconv.ParseInt(v, 10, 64)
	}
	now := time.Now()
	rows, err := h.rewards.PlatformStats(r.Context(), now, q.Get("bucket"), q.Get("from"), q.Get("to"), cid)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"buckets": rows, "calendar": h.rewards.CalendarInfo(now)})
}

// adminRewardPayouts: GET /v1/admin/rewards/payouts?user_id&campaign_id&status&asset&source&kind&from&to&cursor&limit
func (h *handlers) adminRewardPayouts(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	now := time.Now()
	f, err := rewardFilter(r, h.rewards.Calendar(), now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rows, err := h.store.RewardLedgerPage(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	totals, _ := h.store.RewardLedgerTotals(r.Context(), f)
	ids := make([]int64, 0, len(rows))
	seen := map[int64]bool{}
	views := make([]rewards.LedgerView, 0, len(rows))
	for _, l := range rows {
		views = append(views, h.rewards.View(l))
		if !seen[l.UserID] {
			seen[l.UserID] = true
			ids = append(ids, l.UserID)
		}
	}
	people := map[string]any{}
	if hits, err := h.store.LoadAdminSearchHits(r.Context(), ids); err == nil {
		for _, hit := range hits {
			people[strconv.FormatInt(hit.ID, 10)] = modHitJSON(hit)
		}
	}
	cursor := ""
	if len(rows) >= f.Limit && len(rows) > 0 {
		last := rows[len(rows)-1]
		cursor = last.EarnedAt.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(last.ID, 10)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"items": views, "people": people, "totals": totals, "cursor": cursor, "calendar": h.rewards.CalendarInfo(now),
	})
}

// adminRewardSearch: GET /v1/admin/rewards/search?q= — accounts with their
// reward totals for today, so the operator can jump to a person.
func (h *handlers) adminRewardSearch(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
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
	briefs, _ := h.rewards.LevelBriefs(r.Context(), ids, now)
	out := make([]map[string]any, 0, len(hits))
	for _, hit := range hits {
		j := modHitJSON(hit)
		if sum, err := h.rewards.UserSummary(r.Context(), hit.ID, now, "month", "", ""); err == nil {
			j["month"] = map[string]any{"added": sum.Added, "live_ms": sum.LiveMs, "count": sum.Count}
		}
		j["levels"] = levelBriefsJSON(briefs[hit.ID])
		out = append(out, j)
	}
	httpx.WriteList(w, "OK", out, "")
}

func levelBriefsJSON(b []rewards.LevelBrief) []rewards.LevelBrief {
	if b == nil {
		return []rewards.LevelBrief{}
	}
	return b
}

// adminRewardUser: GET /v1/admin/rewards/users/{id}?range&from&to — the
// debugger: eligibility now, snapshot, progress hints, thresholds, recent
// ledger, plus the summary for the range.
func (h *handlers) adminRewardUser(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	ex, err := h.rewards.ExplainUser(r.Context(), id, now)
	if err != nil {
		rewardErr(w, err)
		return
	}
	q := r.URL.Query()
	sum, _ := h.rewards.UserSummary(r.Context(), id, now, q.Get("range"), q.Get("from"), q.Get("to"))
	var person any
	if hits, err := h.store.LoadAdminSearchHits(r.Context(), []int64{id}); err == nil && len(hits) == 1 {
		j := modHitJSON(hits[0])
		j["email"], j["phone"] = hits[0].Email, hits[0].Phone
		person = j
	}
	var timeNow any
	if un, err := h.live.Time().UserNow(r.Context(), id, now); err == nil {
		timeNow = userNowJSON(un)
	}
	resets, _ := h.rewards.UserTimeResets(r.Context(), id)
	rs := make([]map[string]any, 0, len(resets))
	for _, x := range resets {
		rs = append(rs, timeResetJSON(x))
	}
	// Open checks for this host (wrong tier, missing hour, over limit, …)
	// so a wrongly paid or missed reward is on the host's own page.
	checks := make([]map[string]any, 0, 8)
	if rows, err := h.store.RewardFindingsFiltered(r.Context(), store.RewardFindingFilter{UserID: id, Limit: 50}); err == nil {
		for _, f := range rows {
			checks = append(checks, rewardFindingJSON(f))
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"user": person, "explain": ex, "summary": sum, "time": timeNow, "enabled": h.rewards.Enabled(), "resets": rs,
		"checks": checks, "history_days": h.rewards.HistoryMaxDays()})
}

// adminRewardRoster: GET /v1/admin/rewards/roster?day=YYYY-MM-DD — everyone
// who was live on a business day with their time, rewards and gifts. Reads the
// source tables so it never shows empty because a projection is behind.
func (h *handlers) adminRewardRoster(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	res, err := h.rewards.OnlineRoster(r.Context(), r.URL.Query().Get("day"))
	if err != nil {
		rewardErr(w, err)
		return
	}
	ids := make([]int64, 0, len(res.Entries))
	for _, e := range res.Entries {
		ids = append(ids, e.UserID)
	}
	hits, _ := h.store.LoadAdminSearchHits(r.Context(), ids)
	byID := make(map[int64]store.AdminSearchHit, len(hits))
	for _, hit := range hits {
		byID[hit.ID] = hit
	}
	// Level / next-payout column from the stored snapshots: one batch per
	// campaign, never an evaluation per row.
	briefs, _ := h.rewards.LevelBriefs(r.Context(), ids, time.Now())
	items := make([]map[string]any, 0, len(res.Entries))
	for _, e := range res.Entries {
		j := rosterEntryJSON(e)
		if hit, ok := byID[e.UserID]; ok {
			j["user"] = modHitJSON(hit)
		}
		j["levels"] = levelBriefsJSON(briefs[e.UserID])
		items = append(items, j)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
		"day": res.Day, "calendar": res.Calendar, "entries": items,
		"hosts": res.Hosts, "live_now": res.LiveNow, "total_ms": res.TotalMs,
	})
}

func rosterEntryJSON(e rewards.RosterEntry) map[string]any {
	rw := make([]map[string]any, 0, len(e.Rewards))
	for _, a := range e.Rewards {
		rw = append(rw, map[string]any{"asset": a.Asset, "amount": a.Amount, "count": a.Count, "versions": a.Versions})
	}
	return map[string]any{
		"user_id": strconv.FormatInt(e.UserID, 10),
		"live_ms": e.LiveMs, "live": e.Live, "role": e.Role, "mode": e.Mode,
		"room_id": strconv.FormatInt(e.RoomID, 10), "start": e.Start, "end": e.End,
		"rewards": rw, "reward_last_at": e.RewardLast,
		"gift_coins": e.GiftCoins, "gift_count": e.GiftCount,
	}
}

func timeResetJSON(r store.RewardTimeReset) map[string]any {
	var revokedBy any
	if r.RevokedBy != nil {
		revokedBy = strconv.FormatInt(*r.RevokedBy, 10)
	}
	return map[string]any{
		"id": strconv.FormatInt(r.ID, 10), "user_id": strconv.FormatInt(r.UserID, 10), "day": r.Day.Format("2006-01-02"),
		"from_at": r.FromAt, "to_at": r.ToAt, "cleared_ms": r.ToAt.Sub(r.FromAt).Milliseconds(), "reason": r.Reason,
		"removed_pending": r.RemovedPending, "created_by": strconv.FormatInt(r.CreatedBy, 10), "created_at": r.CreatedAt,
		"revoked_by": revokedBy, "revoked_at": r.RevokedAt,
	}
}

// adminRewardTimeReset: POST /v1/admin/rewards/users/{id}/time-reset {day?: YYYY-MM-DD, reason}
// Clears what the user's live time counts for rewards on that business day
// (today: from the day start until now). The time ledger is not touched.
func (h *handlers) adminRewardTimeReset(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Day    string `json:"day"`
		Reason string `json:"reason"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.rewards.ResetUserTime(r.Context(), p.UserID, id, req.Day, req.Reason)
	if err != nil {
		rewardErr(w, err)
		return
	}
	msg := "Time cleared for rewards. Counting restarts from now."
	if res.RemovedPending > 0 {
		msg = "Time cleared for rewards; " + strconv.Itoa(res.RemovedPending) + " unpaid pending level(s) removed. Counting restarts from now."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, timeResetJSON(res))
}

// adminRewardTimeResetRevoke: DELETE /v1/admin/rewards/time-resets/{id} — put the window back.
func (h *handlers) adminRewardTimeResetRevoke(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.rewards.RevokeUserTimeReset(r.Context(), p.UserID, id); err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Reset revoked; the time counts again.", map[string]any{"id": strconv.FormatInt(id, 10)})
}

func (h *handlers) adminRewardUserHistory(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	f, err := rewardFilter(r, h.rewards.Calendar(), now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	page, err := h.rewards.UserHistory(r.Context(), id, now, f)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"days": page.Days, "cursor": page.Cursor, "calendar": h.rewards.CalendarInfo(now)})
}

// adminRewardReevaluate: POST /v1/admin/rewards/users/{id}/reevaluate
func (h *handlers) adminRewardReevaluate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	res, err := h.rewards.Reevaluate(r.Context(), id)
	if err != nil {
		rewardErr(w, err)
		return
	}
	views := make([]rewards.LedgerView, 0, len(res.Issued))
	for _, l := range res.Issued {
		views = append(views, h.rewards.View(l))
	}
	httpx.WriteJSON(w, http.StatusOK, "Re-evaluated.", map[string]any{
		"at": res.At, "live": res.Live, "issued": views, "blocked": res.Blocked, "reached": res.Reached, "next_due": res.NextDue,
	})
}

func (h *handlers) adminRewardDetail(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	d, err := h.rewards.RewardDetail(r.Context(), id, time.Now())
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", d)
}

// ─── admin: campaigns ────────────────────────────────────────────────────────

func campaignJSON(c store.RewardCampaign) map[string]any {
	return map[string]any{
		"id": strconv.FormatInt(c.ID, 10), "name": c.Name, "description": c.Description, "status": c.Status,
		"created_by": strconv.FormatInt(c.CreatedBy, 10), "created_at": c.CreatedAt, "updated_at": c.UpdatedAt,
	}
}

func (h *handlers) adminRewardCampaigns(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	list, err := h.store.ListRewardCampaigns(r.Context(), r.URL.Query().Get("archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	now := time.Now()
	set := h.rewards.Policies()
	out := make([]map[string]any, 0, len(list))
	for _, c := range list {
		j := campaignJSON(c)
		if p := set.Current(c.ID, now); p != nil {
			j["active_version"] = versionJSON(p.RewardVersion)
		}
		out = append(out, j)
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"campaigns": out, "vocab": rewards.Vocabulary(), "calendar": h.rewards.CalendarInfo(now), "enabled": h.rewards.Enabled()})
}

func (h *handlers) adminRewardCampaignCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		// CopyFrom: optional source campaign — the new campaign starts with
		// a draft copy of that campaign's newest rule (levels, conditions,
		// limits, ladder), disabled until activated.
		CopyFrom string `json:"copy_from"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	var c store.RewardCampaign
	var err error
	if req.CopyFrom != "" {
		srcID, perr := strconv.ParseInt(req.CopyFrom, 10, 64)
		if perr != nil || srcID <= 0 {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_copy_from", "copy_from is not a campaign id."))
			return
		}
		c, err = h.rewards.CopyCampaign(r.Context(), p.UserID, srcID, req.Name, req.Description)
	} else {
		c, err = h.rewards.CreateCampaign(r.Context(), p.UserID, req.Name, req.Description)
	}
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Campaign created.", campaignJSON(c))
}

func (h *handlers) adminRewardCampaign(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	c, err := h.store.GetRewardCampaign(r.Context(), id)
	if err != nil {
		rewardErr(w, err)
		return
	}
	versions, err := h.store.ListRewardVersions(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	vs := make([]map[string]any, 0, len(versions))
	for _, v := range versions {
		vs = append(vs, versionJSON(v))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"campaign": campaignJSON(c), "versions": vs, "vocab": rewards.Vocabulary(), "enabled": h.rewards.Enabled()})
}

func (h *handlers) adminRewardCampaignUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if req.Status != nil {
		if err := h.rewards.SetCampaignStatus(r.Context(), p.UserID, id, *req.Status); err != nil {
			rewardErr(w, err)
			return
		}
	}
	if req.Name != nil || req.Description != nil {
		cur, err := h.store.GetRewardCampaign(r.Context(), id)
		if err != nil {
			rewardErr(w, err)
			return
		}
		name, desc := cur.Name, cur.Description
		if req.Name != nil {
			name = *req.Name
		}
		if req.Description != nil {
			desc = *req.Description
		}
		if err := h.rewards.UpdateCampaign(r.Context(), p.UserID, id, name, desc); err != nil {
			rewardErr(w, err)
			return
		}
	}
	c, err := h.store.GetRewardCampaign(r.Context(), id)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Saved.", campaignJSON(c))
}

// versionInput is the editor's shape; it maps 1:1 onto store.RewardVersion.
type versionInput struct {
	ChangeBehavior           string          `json:"change_behavior"`
	EligibleRoles            []int16         `json:"eligible_roles"`
	ModeRule                 string          `json:"mode_rule"`
	TimeRequirement          string          `json:"time_requirement"`
	MinSessionMs             int64           `json:"min_session_ms"`
	PeriodKind               string          `json:"period_kind"`
	RollingDays              int             `json:"rolling_days"`
	IncludeHistorical        bool            `json:"include_historical"`
	RewardMode               string          `json:"reward_mode"`
	RepeatIntervalMs         int64           `json:"repeat_interval_ms"`
	RepeatAsset              string          `json:"repeat_asset"`
	RepeatAmount             int64           `json:"repeat_amount"`
	RepeatAmountCohost       *int64          `json:"repeat_amount_cohost"`
	MaxTotal                 int             `json:"max_total"`
	MaxPerDay                int             `json:"max_per_day"`
	MaxPerDayAudio           int             `json:"max_per_day_audio"`
	MaxPerDayVideo           int             `json:"max_per_day_video"`
	MaxPerWeek               int             `json:"max_per_week"`
	MaxPerMonth              int             `json:"max_per_month"`
	MinIntervalMs            int64           `json:"min_interval_ms"`
	QualificationExtensionMs int64           `json:"qualification_extension_ms"`
	Delivery                 string          `json:"delivery"`
	ClaimRule                string          `json:"claim_rule"`
	ClaimAfterMs             int64           `json:"claim_after_ms"`
	ClaimExpiresMs           int64           `json:"claim_expires_ms"`
	ClaimDaysOfMonth         []int16         `json:"claim_days_of_month"`
	ClaimFrom                *time.Time      `json:"claim_from"`
	ClaimUntil               *time.Time      `json:"claim_until"`
	ClaimMaxPerDay           int             `json:"claim_max_per_day"`
	NotifyPush               bool            `json:"notify_push"`
	NotifyNotice             bool            `json:"notify_notice"`
	NotifyLiveToast          bool            `json:"notify_live_toast"`
	NotifyTitle              string          `json:"notify_title"`
	NotifyBody               string          `json:"notify_body"`
	Conditions               json.RawMessage `json:"conditions"`
	EditorSnapshot           json.RawMessage `json:"editor_snapshot"`
	Note                     string          `json:"note"`
	// Restart schedule (period_kind = cycle) and resume level. Dates are
	// YYYY-MM-DD business-day labels; absent/empty = unset.
	CycleWeekdays    []int16 `json:"cycle_weekdays"`
	CycleDaysOfMonth []int16 `json:"cycle_days_of_month"`
	CycleEveryDays   int     `json:"cycle_every_days"`
	CycleAnchor      string  `json:"cycle_anchor"`
	// CyclePerHost: the cycle is each host's own week, anchored at their
	// signup day plus the ladder's new-host days.
	CyclePerHost   bool `json:"cycle_per_host"`
	ResetToLevelNo int  `json:"reset_to_level_no"`
	// RateTiers: optional gift-level ladder for repeating rewards (see
	// rewards.RateTier). Absent / null = plain repeating reward.
	RateTiers json.RawMessage `json:"rate_tiers"`
	// Ladder group switches. Pointers so a client that does not send them
	// keeps the default ON — absent must never silently switch a group off.
	TiersWeeklyOn  *bool `json:"tiers_weekly_on"`
	TiersNewHostOn *bool `json:"tiers_new_host_on"`
	Levels         []struct {
		ThresholdMs  int64  `json:"threshold_ms"`
		Asset        string `json:"asset"`
		Amount       int64  `json:"amount"`
		AmountCohost *int64 `json:"amount_cohost"`
		Label        string `json:"label"`
		// Per-level rules; every field optional.
		Conditions       json.RawMessage `json:"conditions"`
		MaxTotal         int             `json:"max_total"`
		MaxPerDay        int             `json:"max_per_day"`
		MaxPerWeek       int             `json:"max_per_week"`
		MaxPerMonth      int             `json:"max_per_month"`
		DaysOfWeek       []int16         `json:"days_of_week"`
		DaysOfMonth      []int16         `json:"days_of_month"`
		ActiveFrom       string          `json:"active_from"`
		ActiveUntil      string          `json:"active_until"`
		RequiresPrevious bool            `json:"requires_previous"`
	} `json:"levels"`
}

// dayLabel parses a YYYY-MM-DD editor value; anything else is "unset".
// Validate reports a missing date where one is required.
func dayLabel(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

func dayLabelJSON(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format("2006-01-02")
}

func (in versionInput) toStore(campaignID int64) store.RewardVersion {
	v := store.RewardVersion{
		CampaignID: campaignID, ChangeBehavior: in.ChangeBehavior, EligibleRoles: in.EligibleRoles, ModeRule: in.ModeRule,
		TimeRequirement: in.TimeRequirement, MinSessionMs: in.MinSessionMs, PeriodKind: in.PeriodKind, RollingDays: in.RollingDays,
		IncludeHistorical: in.IncludeHistorical, RewardMode: in.RewardMode, RepeatIntervalMs: in.RepeatIntervalMs, RepeatAsset: in.RepeatAsset,
		RepeatAmount: in.RepeatAmount, RepeatAmountCohost: in.RepeatAmountCohost, MaxTotal: in.MaxTotal, MaxPerDay: in.MaxPerDay,
		MaxPerDayAudio: in.MaxPerDayAudio, MaxPerDayVideo: in.MaxPerDayVideo,
		MaxPerWeek: in.MaxPerWeek, MaxPerMonth: in.MaxPerMonth, MinIntervalMs: in.MinIntervalMs, QualificationExtensionMs: in.QualificationExtensionMs,
		Delivery: in.Delivery, ClaimRule: in.ClaimRule, ClaimAfterMs: in.ClaimAfterMs, ClaimExpiresMs: in.ClaimExpiresMs,
		ClaimDaysOfMonth: in.ClaimDaysOfMonth, ClaimFrom: in.ClaimFrom, ClaimUntil: in.ClaimUntil, ClaimMaxPerDay: in.ClaimMaxPerDay,
		NotifyPush: in.NotifyPush, NotifyNotice: in.NotifyNotice, NotifyLiveToast: in.NotifyLiveToast, NotifyTitle: in.NotifyTitle,
		NotifyBody: in.NotifyBody, Conditions: in.Conditions, EditorSnapshot: in.EditorSnapshot, Note: in.Note,
		CycleWeekdays: in.CycleWeekdays, CycleDaysOfMonth: in.CycleDaysOfMonth, CycleEveryDays: in.CycleEveryDays,
		CycleAnchor: dayLabel(in.CycleAnchor), CyclePerHost: in.CyclePerHost, ResetToLevelNo: in.ResetToLevelNo, RateTiers: in.RateTiers,
		TiersWeeklyOn: in.TiersWeeklyOn == nil || *in.TiersWeeklyOn, TiersNewHostOn: in.TiersNewHostOn == nil || *in.TiersNewHostOn,
	}
	for _, l := range in.Levels {
		v.Levels = append(v.Levels, store.RewardLevel{ThresholdMs: l.ThresholdMs, Asset: l.Asset, Amount: l.Amount, AmountCohost: l.AmountCohost, Label: l.Label,
			Conditions: l.Conditions, MaxTotal: l.MaxTotal, MaxPerDay: l.MaxPerDay, MaxPerWeek: l.MaxPerWeek, MaxPerMonth: l.MaxPerMonth,
			DaysOfWeek: l.DaysOfWeek, DaysOfMonth: l.DaysOfMonth, ActiveFrom: dayLabel(l.ActiveFrom), ActiveUntil: dayLabel(l.ActiveUntil),
			RequiresPrevious: l.RequiresPrevious})
	}
	return v
}

func versionJSON(v store.RewardVersion) map[string]any {
	levels := make([]map[string]any, 0, len(v.Levels))
	for _, l := range v.Levels {
		dow, dom := l.DaysOfWeek, l.DaysOfMonth
		if dow == nil {
			dow = []int16{}
		}
		if dom == nil {
			dom = []int16{}
		}
		levels = append(levels, map[string]any{
			"id": strconv.FormatInt(l.ID, 10), "level_no": l.LevelNo, "threshold_ms": l.ThresholdMs, "asset": l.Asset,
			"amount": l.Amount, "amount_cohost": l.AmountCohost, "label": l.Label,
			"conditions": rawOrEmpty(l.Conditions), "max_total": l.MaxTotal, "max_per_day": l.MaxPerDay, "max_per_week": l.MaxPerWeek,
			"max_per_month": l.MaxPerMonth, "days_of_week": dow, "days_of_month": dom,
			"active_from": dayLabelJSON(l.ActiveFrom), "active_until": dayLabelJSON(l.ActiveUntil), "requires_previous": l.RequiresPrevious,
		})
	}
	cw, cdm := v.CycleWeekdays, v.CycleDaysOfMonth
	if cw == nil {
		cw = []int16{}
	}
	if cdm == nil {
		cdm = []int16{}
	}
	resetTo := v.ResetToLevelNo
	if resetTo < 1 {
		resetTo = 1
	}
	return map[string]any{
		"id": strconv.FormatInt(v.ID, 10), "campaign_id": strconv.FormatInt(v.CampaignID, 10), "version_no": v.VersionNo, "status": v.Status,
		"effective_from": v.EffectiveFrom, "effective_to": v.EffectiveTo, "activated_at": v.ActivatedAt, "change_behavior": v.ChangeBehavior,
		"reset_progress": v.ResetProgress, "eligible_roles": v.EligibleRoles, "mode_rule": v.ModeRule, "time_requirement": v.TimeRequirement,
		"min_session_ms": v.MinSessionMs, "period_kind": v.PeriodKind, "rolling_days": v.RollingDays, "include_historical": v.IncludeHistorical,
		"reward_mode": v.RewardMode, "repeat_interval_ms": v.RepeatIntervalMs, "repeat_asset": v.RepeatAsset, "repeat_amount": v.RepeatAmount,
		"repeat_amount_cohost": v.RepeatAmountCohost, "max_total": v.MaxTotal, "max_per_day": v.MaxPerDay,
		"max_per_day_audio": v.MaxPerDayAudio, "max_per_day_video": v.MaxPerDayVideo, "max_per_week": v.MaxPerWeek,
		"max_per_month": v.MaxPerMonth, "min_interval_ms": v.MinIntervalMs, "qualification_extension_ms": v.QualificationExtensionMs,
		"delivery": v.Delivery, "claim_rule": v.ClaimRule, "claim_after_ms": v.ClaimAfterMs, "claim_expires_ms": v.ClaimExpiresMs,
		"claim_days_of_month": v.ClaimDaysOfMonth, "claim_from": v.ClaimFrom, "claim_until": v.ClaimUntil, "claim_max_per_day": v.ClaimMaxPerDay,
		"notify_push": v.NotifyPush, "notify_notice": v.NotifyNotice, "notify_live_toast": v.NotifyLiveToast, "notify_title": v.NotifyTitle,
		"notify_body": v.NotifyBody, "conditions": rawOrEmpty(v.Conditions), "condition_types": v.ConditionTypes,
		"editor_snapshot": rawOrEmpty(v.EditorSnapshot), "note": v.Note, "created_at": v.CreatedAt, "levels": levels,
		"cycle_weekdays": cw, "cycle_days_of_month": cdm, "cycle_every_days": v.CycleEveryDays, "cycle_anchor": dayLabelJSON(v.CycleAnchor),
		"cycle_per_host": v.CyclePerHost, "reset_to_level_no": resetTo, "rate_tiers": rawArrayOrEmpty(v.RateTiers),
		"tiers_weekly_on": v.TiersWeeklyOn, "tiers_new_host_on": v.TiersNewHostOn,
	}
}

func rawOrEmpty(j json.RawMessage) json.RawMessage {
	if len(j) == 0 {
		return json.RawMessage(`{}`)
	}
	return j
}

func rawArrayOrEmpty(j json.RawMessage) json.RawMessage {
	if len(j) == 0 || string(j) == "null" {
		return json.RawMessage(`[]`)
	}
	return j
}

// adminRewardVersionCreate: POST /v1/admin/rewards/campaigns/{id}/versions — validate + save a draft.
func (h *handlers) adminRewardVersionCreate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in versionInput
	if err := httpx.ReadJSON(w, r, &in, maxBody*4); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.rewards.SaveDraft(r.Context(), p.UserID, in.toStore(id))
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Draft saved.", versionJSON(v))
}

// adminRewardVersionUpdate: PUT /v1/admin/rewards/versions/{id} — rewrite a
// version in place (same version number). Drafts, validated drafts and the
// campaign's active policy are all accepted; retired versions are refused.
func (h *handlers) adminRewardVersionUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in versionInput
	if err := httpx.ReadJSON(w, r, &in, maxBody*4); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.rewards.UpdateDraft(r.Context(), p.UserID, id, in.toStore(0))
	if err != nil {
		rewardErr(w, err)
		return
	}
	msg := "Draft updated."
	if v.Status == "active" {
		msg = "Policy saved. Live evaluation uses the new rule now — no new version."
	}
	httpx.WriteJSON(w, http.StatusOK, msg, versionJSON(v))
}

// adminRewardVersionValidate: POST /v1/admin/rewards/campaigns/{id}/versions/validate — dry validation + simulation.
func (h *handlers) adminRewardVersionValidate(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		versionInput
		Simulate *rewards.SimInput `json:"simulate"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody*4); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v := req.versionInput.toStore(id)
	if err := h.rewards.Validate(&v); err != nil {
		rewardErr(w, err)
		return
	}
	out := map[string]any{"ok": true, "normalized": versionJSON(v)}
	if req.Simulate != nil {
		sim, err := rewards.Simulate(v, *req.Simulate)
		if err != nil {
			rewardErr(w, err)
			return
		}
		out["simulation"] = sim
	}
	httpx.WriteJSON(w, http.StatusOK, "Valid.", out)
}

func (h *handlers) adminRewardVersionDelete(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.rewards.DeleteDraft(r.Context(), p.UserID, id); err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Draft deleted.", map[string]any{"id": strconv.FormatInt(id, 10)})
}

// adminRewardLadderToggles: POST /v1/admin/rewards/versions/{id}/ladder-toggles
// {weekly_on?, new_host_on?} — flip the ladder's group switches, allowed on
// the ACTIVE version (the one runtime switch versions have). Absent field =
// keep as is. Audited; takes effect immediately.
func (h *handlers) adminRewardLadderToggles(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var in struct {
		WeeklyOn  *bool `json:"weekly_on"`
		NewHostOn *bool `json:"new_host_on"`
	}
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.rewards.SetLadderToggles(r.Context(), p.UserID, id, in.WeeklyOn, in.NewHostOn)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Switches saved.", versionJSON(v))
}

// adminRewardVersionActivate: POST /v1/admin/rewards/versions/{id}/activate {effective_from?, change_behavior, reset_progress}
func (h *handlers) adminRewardVersionActivate(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		EffectiveFrom  *time.Time `json:"effective_from"`
		ChangeBehavior string     `json:"change_behavior"`
		ResetProgress  bool       `json:"reset_progress"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.rewards.Activate(r.Context(), p.UserID, id, req.EffectiveFrom, req.ChangeBehavior, req.ResetProgress); err != nil {
		rewardErr(w, err)
		return
	}
	v, err := h.store.GetRewardVersion(r.Context(), id)
	if err != nil {
		rewardErr(w, err)
		return
	}
	msg := "Version activated."
	if !h.rewards.Enabled() {
		// The most common "why did nobody get paid": a live campaign under a
		// switched-off engine. Say it in the reply the dashboard shows.
		msg = "Version activated — but the live rewards engine is OFF, so nothing will be paid. Turn it on in Settings → Live rewards engine."
	}
	out := versionJSON(v)
	out["engine_enabled"] = h.rewards.Enabled()
	httpx.WriteJSON(w, http.StatusOK, msg, out)
}

// ─── admin: manual / reverse / findings / settings ───────────────────────────

func (h *handlers) adminRewardManual(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	var in rewards.ManualInput
	if err := httpx.ReadJSON(w, r, &in, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.rewards.IssueManual(r.Context(), p.UserID, in)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, "Reward added.", v)
}

func (h *handlers) adminRewardReverse(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	v, err := h.rewards.Reverse(r.Context(), p.UserID, id, req.Note)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Reward reversed.", v)
}

func (h *handlers) adminRewardReversePreview(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	var req struct {
		CampaignID string   `json:"campaign_id"`
		From       string   `json:"from"`
		To         string   `json:"to"`
		UserIDs    []string `json:"user_ids"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := reverseFilterBody(req.CampaignID, req.From, req.To, req.UserIDs, h.rewards.Calendar())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	items, totals, err := h.rewards.ReversePreview(r.Context(), f)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "totals": totals, "count": len(items)})
}

func (h *handlers) adminRewardReverseBulk(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	var req struct {
		CampaignID string   `json:"campaign_id"`
		From       string   `json:"from"`
		To         string   `json:"to"`
		UserIDs    []string `json:"user_ids"`
		Note       string   `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f, err := reverseFilterBody(req.CampaignID, req.From, req.To, req.UserIDs, h.rewards.Calendar())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	n, skip, errs, err := h.rewards.ReverseBulk(r.Context(), p.UserID, f, req.Note)
	if err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Bulk reverse finished.", map[string]any{"reversed": n, "skipped": skip, "errors": errs})
}

func (h *handlers) adminRewardFindings(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	q := r.URL.Query()
	f := store.RewardFindingFilter{IncludeResolved: q.Get("resolved") == "1", Kind: q.Get("kind"), PeriodKey: q.Get("period_key"), Limit: queryLimit(r, 50, 200)}
	if v := q.Get("user_id"); v != "" {
		f.UserID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("campaign_id"); v != "" {
		f.CampaignID, _ = strconv.ParseInt(v, 10, 64)
	}
	if v := q.Get("severity"); v != "" {
		f.MinSeverity, _ = strconv.Atoi(v)
	}
	if v := q.Get("cursor"); v != "" {
		f.BeforeID, _ = strconv.ParseInt(v, 10, 64)
	}
	limit := f.Limit
	rows, err := h.store.RewardFindingsFiltered(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	cursor := ""
	if len(rows) >= limit && len(rows) > 0 {
		cursor = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	counts, _ := h.store.OpenRewardFindingCounts(r.Context())
	if counts == nil {
		counts = map[string]int{}
	}
	items := make([]map[string]any, 0, len(rows))
	for _, f := range rows {
		items = append(items, rewardFindingJSON(f))
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"items": items, "open": counts, "cursor": cursor})
}

// rewardFindingJSON: snowflake ids as strings (a JS number loses them past 2^53),
// an empty list instead of null, nullable times as null.
func rewardFindingJSON(f store.RewardFinding) map[string]any {
	var ledger any
	if f.LedgerID != nil && *f.LedgerID != 0 {
		ledger = strconv.FormatInt(*f.LedgerID, 10)
	}
	var resolvedBy any
	if f.ResolvedBy != nil && *f.ResolvedBy != 0 {
		resolvedBy = strconv.FormatInt(*f.ResolvedBy, 10)
	}
	return map[string]any{
		"id": strconv.FormatInt(f.ID, 10), "kind": f.Kind, "severity": f.Severity,
		"user_id": strconv.FormatInt(f.UserID, 10), "campaign_id": strconv.FormatInt(f.CampaignID, 10),
		"period_key": f.PeriodKey, "threshold_ms": f.ThresholdMs, "ledger_id": ledger, "detail": rawOrEmpty(f.Detail),
		"found_at": f.FoundAt, "repaired_at": f.RepairedAt, "repair_attempts": f.RepairAttempts, "next_retry_at": f.NextRetryAt,
		"resolved_at": f.ResolvedAt, "resolved_by": resolvedBy,
	}
}

func (h *handlers) adminRewardResolve(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.rewardsOn(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.rewards.ResolveFinding(r.Context(), p.UserID, id); err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Resolved.", map[string]any{"id": strconv.FormatInt(id, 10)})
}

func (h *handlers) adminRewardRebuild(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.rewardsOn(w) {
		return
	}
	if err := h.rewards.RebuildProjections(r.Context()); err != nil {
		rewardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Projections rebuilt from the ledger.", map[string]any{})
}

// Settings the operator may tune. Everything else is a developer default.
var rewardSettingKeys = []struct {
	Key      string
	Min, Max int
}{
	{rewards.KeyEventLagSec, 1, 60}, {rewards.KeySweeperIntervalSec, 5, 120}, {rewards.KeyDirtyDebounceMs, 200, 60000},
	{rewards.KeySchedulerBackoff, 5, 300}, {rewards.KeyReconcileIntervalSec, 60, 3600}, {rewards.KeyReconcileRecent, 1, 14},
	{rewards.KeyReconcileDeep, 1, 90}, {rewards.KeyRepairPerSec, 1, 1000}, {rewards.KeyRepairMaxBatch, 10, 5000},
	{rewards.KeyMaxActiveCampaigns, 1, 200}, {rewards.KeyMaxLevels, 1, 50}, {rewards.KeyRollingMaxDays, 2, 90},
	{rewards.KeyRetentionDirtyDays, 1, 90}, {rewards.KeyHintChannelSize, 256, 1_000_000},
}

func (h *handlers) rewardSettingsJSON() map[string]any {
	out := map[string]any{"enabled": h.settings.Bool(rewards.KeyEnabled, false), "metrics_mode": h.settings.String(rewards.KeyMetricsMode, "direct")}
	for _, k := range rewardSettingKeys {
		out[strings.TrimPrefix(k.Key, "reward.")] = h.settings.Int(k.Key, 0)
	}
	return out
}

func (h *handlers) adminRewardSettingsGet(w http.ResponseWriter, r *http.Request, _ principal) {
	httpx.WriteJSON(w, http.StatusOK, "OK", h.rewardSettingsJSON())
}

// adminRewardSettingsPut: PUT /v1/admin/settings/rewards {enabled?, <key>?...}
func (h *handlers) adminRewardSettingsPut(w http.ResponseWriter, r *http.Request, _ principal) {
	var req map[string]json.RawMessage
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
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
	if raw, ok := req["enabled"]; ok {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_enabled", "enabled must be true or false."))
			return
		}
		if err := save(rewards.KeyEnabled, b); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	for _, k := range rewardSettingKeys {
		short := strings.TrimPrefix(k.Key, "reward.")
		raw, ok := req[short]
		if !ok {
			continue
		}
		var n int
		if err := json.Unmarshal(raw, &n); err != nil || n < k.Min || n > k.Max {
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_"+short, short+" must be "+strconv.Itoa(k.Min)+"–"+strconv.Itoa(k.Max)+"."))
			return
		}
		if err := save(k.Key, n); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, "Live reward settings saved.", h.rewardSettingsJSON())
}
