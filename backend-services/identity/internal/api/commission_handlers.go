package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/commission"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Role commission: users holding admin-selected roles earn a tiered share of
// their downline hosts' gift diamonds, platform-funded. Each program picks
// its own policy (per-host vs one team rate, daily vs period payout, whether
// own-id sending counts) so Agency and OT manager can differ. The console
// owns the programs; the app reads progress, history and claims.

const permCommission = "commission.manage"

func (h *handlers) commReady(w http.ResponseWriter) bool {
	if h.comm == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Commission is not available."))
		return false
	}
	return true
}

// ─── user ────────────────────────────────────────────────────────────────────

// myCommission: GET /v1/me/commission — one section per program the user's
// roles qualify for. Empty programs = the app hides the entry point.
func (h *handlers) myCommission(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	out, err := h.comm.UserOverview(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// myCommissionHosts: GET /v1/me/commission/hosts?program_id=&period_id=&bucket=
// period_id 0/absent = live numbers. bucket day|week|month|period (default
// period = the running campaign window). Sending follows the bucket;
// level / remaining / commission stay on the campaign period.
func (h *handlers) myCommissionHosts(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	periodID, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	if programID < 1 && periodID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_program", "program_id is required."))
		return
	}
	page, err := h.comm.Hosts(r.Context(), p.UserID, programID, periodID, q.Get("bucket"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", page)
}

// myCommissionHistory: GET /v1/me/commission/history?program_id=&before=&limit=
func (h *handlers) myCommissionHistory(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.comm.History(r.Context(), p.UserID, programID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"periods": rows})
}

// myCommissionSeries: GET /v1/me/commission/series?program_id=&bucket=&n=
// bucket day|week|month — the base-earnings chart buckets.
func (h *handlers) myCommissionSeries(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	if programID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_program", "program_id is required."))
		return
	}
	n, _ := strconv.Atoi(q.Get("n"))
	points, err := h.comm.Series(r.Context(), p.UserID, programID, q.Get("bucket"), n)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"points": points})
}

// myCommissionClaim: POST /v1/me/commission/claim
// body {"client_id","period_ids":["…"]} — empty period_ids claims everything open.
func (h *handlers) myCommissionClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	var req struct {
		ClientID  string   `json:"client_id"`
		PeriodIDs []string `json:"period_ids"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	idem := strings.TrimSpace(req.ClientID)
	if idem == "" || len(idem) > 64 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		return
	}
	ids := make([]int64, 0, len(req.PeriodIDs))
	for _, s := range req.PeriodIDs {
		if id, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); id > 0 {
			ids = append(ids, id)
		}
	}
	res, err := h.comm.Claim(r.Context(), p.UserID, ids, idem)
	if err != nil {
		switch {
		case errors.Is(err, commission.ErrNothingToClaim):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
		case errors.Is(err, commission.ErrBadRequest):
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// ─── console ─────────────────────────────────────────────────────────────────

type commissionProgramReq struct {
	Label           string     `json:"label"`
	Enabled         bool       `json:"enabled"`
	RoleIDs         flexInt16s `json:"role_ids"`
	CountedRoleIDs  flexInt16s `json:"counted_role_ids"`
	MaxDepth        int16      `json:"max_depth"`
	PeriodKind      string     `json:"period_kind"`
	ClaimRequired   bool       `json:"claim_required"`
	AutoClaimDay    int16      `json:"auto_claim_day"`
	ClaimExpiryDays int        `json:"claim_expiry_days"`
	Source          string     `json:"source"`     // gifts | paid_contact | both (empty = gifts)
	RateBasis       string     `json:"rate_basis"` // host | team
	IncludeSelf     bool       `json:"include_self"`
	PayoutKind      string     `json:"payout_kind"` // period | daily
	LevelLock       bool       `json:"level_lock"`
	// Active-team target (opt-in). Off = min_members on every level is
	// ignored and the program grades on diamonds alone, as before.
	TargetEnabled     bool       `json:"target_enabled"`
	TargetRoleIDs     flexInt16s `json:"target_role_ids"`
	TargetMinDiamonds int64      `json:"target_min_diamonds"` // 0 = receiving not required
	Tiers             []struct {
		MinDiamonds int64 `json:"min_diamonds"`
		MaxDiamonds int64 `json:"max_diamonds"`
		RateBps     int   `json:"rate_bps"`
		MinMembers  int   `json:"min_members"`
	} `json:"tiers"`
}

// flexInt16s is a role-id list that accepts JSON numbers or numeric strings
// so a dashboard that stringifies ids still stores the same smallint keys.
type flexInt16s []int16

func (s *flexInt16s) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*s = []int16{}
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	out := make([]int16, 0, len(raw))
	for _, item := range raw {
		n, err := parseFlexInt16(item)
		if err != nil {
			return err
		}
		if n > 0 {
			out = append(out, n)
		}
	}
	*s = out
	return nil
}

func parseFlexInt16(item json.RawMessage) (int16, error) {
	var n int64
	if err := json.Unmarshal(item, &n); err == nil {
		if n < 0 || n > 32767 {
			return 0, strconv.ErrRange
		}
		return int16(n), nil
	}
	var str string
	if err := json.Unmarshal(item, &str); err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(str), 10, 16)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, strconv.ErrRange
	}
	return int16(n), nil
}

// parseCommissionProgram validates the console payload into a store row.
// Tier bands must not overlap so every host lands in exactly one rate.
func (h *handlers) parseCommissionProgram(req commissionProgramReq) (store.CommissionProgram, error) {
	p := store.CommissionProgram{
		Label: strings.TrimSpace(req.Label), Enabled: req.Enabled,
		RoleIDs: []int16(req.RoleIDs), CountedRoleIDs: []int16(req.CountedRoleIDs),
		MaxDepth: req.MaxDepth, PeriodKind: strings.TrimSpace(req.PeriodKind),
		ClaimRequired: req.ClaimRequired, AutoClaimDay: req.AutoClaimDay,
		ClaimExpiryDays: req.ClaimExpiryDays, Source: strings.TrimSpace(req.Source),
		RateBasis: strings.TrimSpace(req.RateBasis), IncludeSelf: req.IncludeSelf,
		PayoutKind: strings.TrimSpace(req.PayoutKind), LevelLock: req.LevelLock,
		TargetEnabled: req.TargetEnabled, TargetRoleIDs: []int16(req.TargetRoleIDs),
		TargetMinDiamonds: req.TargetMinDiamonds,
	}
	if p.Source == "" {
		p.Source = store.CommissionSourceGifts
	}
	if p.RateBasis == "" {
		p.RateBasis = store.CommissionRateHost
	}
	if p.PayoutKind == "" {
		p.PayoutKind = store.CommissionPayoutPeriod
	}
	if p.RoleIDs == nil {
		p.RoleIDs = []int16{}
	}
	if p.CountedRoleIDs == nil {
		p.CountedRoleIDs = []int16{}
	}
	if p.TargetRoleIDs == nil {
		p.TargetRoleIDs = []int16{}
	}
	if !p.TargetEnabled {
		// Keep a disabled target inert in storage: nothing to misread later.
		p.TargetRoleIDs, p.TargetMinDiamonds = []int16{}, 0
	}
	if p.MaxDepth == 0 {
		p.MaxDepth = 1
	}
	if p.PeriodKind == "" {
		p.PeriodKind = "month"
	}
	switch {
	case p.Label == "" || len(p.Label) > 80:
		return p, httpx.E(http.StatusBadRequest, "invalid_label", "Give the program a label (max 80 chars).")
	case len(p.RoleIDs) == 0:
		return p, httpx.E(http.StatusBadRequest, "invalid_roles", "Pick at least one role that earns this commission.")
	case p.PeriodKind != "day" && p.PeriodKind != "week" && p.PeriodKind != "month":
		return p, httpx.E(http.StatusBadRequest, "invalid_period", "period_kind must be day, week or month.")
	case p.Source != store.CommissionSourceGifts && p.Source != store.CommissionSourcePaidContact && p.Source != store.CommissionSourceBoth:
		return p, httpx.E(http.StatusBadRequest, "invalid_source", "source must be gifts, paid_contact or both.")
	case p.RateBasis != store.CommissionRateHost && p.RateBasis != store.CommissionRateTeam:
		return p, httpx.E(http.StatusBadRequest, "invalid_rate_basis", "rate_basis must be host (per member) or team (one rate for every host).")
	case p.PayoutKind != store.CommissionPayoutPeriod && p.PayoutKind != store.CommissionPayoutDaily:
		return p, httpx.E(http.StatusBadRequest, "invalid_payout", "payout_kind must be period or daily.")
	case p.MaxDepth < 1 || p.MaxDepth > 10:
		return p, httpx.E(http.StatusBadRequest, "invalid_depth", "max_depth must be between 1 and 10.")
	case p.AutoClaimDay < 0 || p.AutoClaimDay > 31:
		return p, httpx.E(http.StatusBadRequest, "invalid_auto_claim", "auto_claim_day must be 0 (off) to 31.")
	case p.ClaimExpiryDays < 0 || p.ClaimExpiryDays > 3650:
		return p, httpx.E(http.StatusBadRequest, "invalid_expiry", "claim_expiry_days must be 0 (never) to 3650.")
	case len(req.Tiers) == 0 || len(req.Tiers) > 20:
		return p, httpx.E(http.StatusBadRequest, "invalid_tiers", "Add between 1 and 20 levels.")
	case p.TargetMinDiamonds < 0:
		return p, httpx.E(http.StatusBadRequest, "invalid_target", "Diamonds to count a member as active cannot be negative (0 = not required).")
	}
	if p.RateBasis != store.CommissionRateTeam {
		p.LevelLock = false
	}
	p.Tiers = make([]store.CommissionTier, 0, len(req.Tiers))
	for _, t := range req.Tiers {
		if t.MinDiamonds < 0 || (t.MaxDiamonds != 0 && t.MaxDiamonds < t.MinDiamonds) || t.RateBps < 0 || t.RateBps > 10000 {
			return p, httpx.E(http.StatusBadRequest, "invalid_tier", "Each level needs min ≤ max (min 0 is allowed; max 0 = no cap) and a rate between 0% and 100%.")
		}
		if t.MinMembers < 0 || t.MinMembers > 100000 {
			return p, httpx.E(http.StatusBadRequest, "invalid_tier_members", "Active members per level must be between 0 and 100000.")
		}
		members := t.MinMembers
		if !p.TargetEnabled {
			members = 0
		}
		p.Tiers = append(p.Tiers, store.CommissionTier{
			ID: h.ids(), MinDiamonds: t.MinDiamonds, MaxDiamonds: t.MaxDiamonds,
			RateBps: t.RateBps, MinMembers: members,
		})
	}
	for i := 0; i < len(p.Tiers); i++ {
		for j := i + 1; j < len(p.Tiers); j++ {
			if p.Tiers[j].MinDiamonds < p.Tiers[i].MinDiamonds {
				p.Tiers[i], p.Tiers[j] = p.Tiers[j], p.Tiers[i]
			}
		}
	}
	for i := 1; i < len(p.Tiers); i++ {
		prev := p.Tiers[i-1]
		if prev.MaxDiamonds == 0 || p.Tiers[i].MinDiamonds <= prev.MaxDiamonds {
			return p, httpx.E(http.StatusBadRequest, "overlapping_tiers", "Levels must not overlap; sending lands in exactly one band.")
		}
		// Member targets are climbed in order: a level asking for fewer
		// active members than the one below it could never be reached.
		if p.TargetEnabled && p.Tiers[i].MinMembers < prev.MinMembers {
			return p, httpx.E(http.StatusBadRequest, "decreasing_members", "Active members per level must not go down as levels go up.")
		}
	}
	return p, nil
}

// adminCommissionPrograms: GET /v1/admin/commission/programs?include_archived=1
func (h *handlers) adminCommissionPrograms(w http.ResponseWriter, r *http.Request, p principal) {
	rows, err := h.store.ListCommissionPrograms(r.Context(), r.URL.Query().Get("include_archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"programs": rows})
}

// adminCommissionProgramCreate: POST /v1/admin/commission/programs
func (h *handlers) adminCommissionProgramCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req commissionProgramReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := h.parseCommissionProgram(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = h.ids()
	if err := h.store.CreateCommissionProgram(r.Context(), row); err != nil {
		httpx.WriteError(w, err)
		return
	}
	created, err := h.store.GetCommissionProgram(r.Context(), row.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", created)
}

// adminCommissionProgramUpdate: PUT /v1/admin/commission/programs/{id}
// Edits shape future periods only; finalized snapshots never change.
func (h *handlers) adminCommissionProgramUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad program id."))
		return
	}
	var req commissionProgramReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := h.parseCommissionProgram(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = id
	if err := h.store.UpdateCommissionProgram(r.Context(), row); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	updated, err := h.store.GetCommissionProgram(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", updated)
}

// adminCommissionProgramDelete: DELETE /v1/admin/commission/programs/{id}
// Soft delete: the program stops running, finalized history stays.
func (h *handlers) adminCommissionProgramDelete(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad program id."))
		return
	}
	if err := h.store.ArchiveCommissionProgram(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"archived": true})
}

// adminCommissionPeriods: GET /v1/admin/commission/periods?program_id=&user_id=&status=&before=&limit=
func (h *handlers) adminCommissionPeriods(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	status := strings.TrimSpace(q.Get("status"))
	switch status {
	case "", "claimable", "claimed", "paid", "expired", "void":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	rows, err := h.store.ListCommissionPeriods(r.Context(), store.CommissionPeriodQuery{
		UserID: userID, ProgramID: programID, Status: status, BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"periods": rows})
}

// adminCommissionLiveTimeout bounds one live page (up to 50 beneficiaries,
// one totals read each) so a large tree cannot hold a connection open.
const adminCommissionLiveTimeout = 20 * time.Second

// adminCommissionLive: GET /v1/admin/commission/programs/{id}/live?after=&limit=&only_missing=1
// Running-period standing and eligibility checks per beneficiary. Read-only.
func (h *handlers) adminCommissionLive(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad program id."))
		return
	}
	q := r.URL.Query()
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	ctx, cancel := context.WithTimeout(r.Context(), adminCommissionLiveTimeout)
	defer cancel()
	page, err := h.comm.AdminLive(ctx, id, after, limit, q.Get("only_missing") == "1")
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", page)
}

// adminCommissionLiveHosts: GET /v1/admin/commission/programs/{id}/live/{user_id}/hosts
func (h *handlers) adminCommissionLiveHosts(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.commReady(w) {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	userID, _ := strconv.ParseInt(r.PathValue("user_id"), 10, 64)
	if id < 1 || userID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad program or user id."))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), adminCommissionLiveTimeout)
	defer cancel()
	page, err := h.comm.AdminLiveHosts(ctx, id, userID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", page)
}

// adminCommissionPeriodHosts: GET /v1/admin/commission/periods/{id}/hosts
func (h *handlers) adminCommissionPeriodHosts(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad period id."))
		return
	}
	hosts, err := h.store.CommissionPeriodHosts(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"hosts": hosts})
}
