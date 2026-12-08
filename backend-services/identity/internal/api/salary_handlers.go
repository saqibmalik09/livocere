package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/salary"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

const permSalary = "salary.manage"

func (h *handlers) salaryReady(w http.ResponseWriter) bool {
	if h.salary == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Salary is not available."))
		return false
	}
	return true
}

func (h *handlers) mySalary(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.salaryReady(w) {
		return
	}
	out, err := h.salary.UserOverview(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

func (h *handlers) mySalaryUnits(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.salaryReady(w) {
		return
	}
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	periodID, _ := strconv.ParseInt(q.Get("period_id"), 10, 64)
	if programID < 1 && periodID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_program", "program_id is required."))
		return
	}
	page, err := h.salary.Units(r.Context(), p.UserID, programID, periodID)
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

func (h *handlers) mySalaryHistory(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.salaryReady(w) {
		return
	}
	q := r.URL.Query()
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.salary.History(r.Context(), p.UserID, programID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"periods": rows})
}

func (h *handlers) mySalaryClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.salaryReady(w) {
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
	res, err := h.salary.Claim(r.Context(), p.UserID, ids, idem)
	if err != nil {
		switch {
		case errors.Is(err, salary.ErrNothingToClaim):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
		case errors.Is(err, salary.ErrBadRequest):
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

type salaryProgramReq struct {
	Label           string     `json:"label"`
	Enabled         bool       `json:"enabled"`
	RoleIDs         flexInt16s `json:"role_ids"`
	UnitRoleIDs     flexInt16s `json:"unit_role_ids"`
	MemberRoleIDs   flexInt16s `json:"member_role_ids"`
	UnitDepth       int16      `json:"unit_depth"`
	MemberDepth     int16      `json:"member_depth"`
	MinMembers      int        `json:"min_members"`
	MinDiamonds     int64      `json:"min_diamonds"`
	PeriodKind      string     `json:"period_kind"`
	Source          string     `json:"source"`
	ClaimRequired   bool       `json:"claim_required"`
	AutoClaimDay    int16      `json:"auto_claim_day"`
	ClaimExpiryDays int        `json:"claim_expiry_days"`
	Tiers           []struct {
		MinUnits  int   `json:"min_units"`
		MinActive int   `json:"min_active"`
		Amount    int64 `json:"amount"`
	} `json:"tiers"`
}

func (h *handlers) parseSalaryProgram(req salaryProgramReq) (store.SalaryProgram, error) {
	p := store.SalaryProgram{
		Label: strings.TrimSpace(req.Label), Enabled: req.Enabled,
		RoleIDs: []int16(req.RoleIDs), UnitRoleIDs: []int16(req.UnitRoleIDs), MemberRoleIDs: []int16(req.MemberRoleIDs),
		UnitDepth: req.UnitDepth, MemberDepth: req.MemberDepth,
		MinMembers: req.MinMembers, MinDiamonds: req.MinDiamonds,
		PeriodKind: strings.TrimSpace(req.PeriodKind), Source: strings.TrimSpace(req.Source),
		ClaimRequired: req.ClaimRequired, AutoClaimDay: req.AutoClaimDay, ClaimExpiryDays: req.ClaimExpiryDays,
	}
	if p.RoleIDs == nil {
		p.RoleIDs = []int16{}
	}
	if p.UnitRoleIDs == nil {
		p.UnitRoleIDs = []int16{}
	}
	if p.MemberRoleIDs == nil {
		p.MemberRoleIDs = []int16{}
	}
	if p.PeriodKind == "" {
		p.PeriodKind = "month"
	}
	if p.Source == "" {
		p.Source = store.CommissionSourceGifts
	}
	if p.UnitDepth == 0 {
		p.UnitDepth = 5
	}
	switch {
	case p.Label == "" || len(p.Label) > 80:
		return p, httpx.E(http.StatusBadRequest, "invalid_label", "Give the program a label (max 80 chars).")
	case len(p.RoleIDs) == 0:
		return p, httpx.E(http.StatusBadRequest, "invalid_roles", "Pick at least one role that earns this salary.")
	case p.PeriodKind != "day" && p.PeriodKind != "week" && p.PeriodKind != "month":
		return p, httpx.E(http.StatusBadRequest, "invalid_period", "period_kind must be day, week or month.")
	case p.Source != store.CommissionSourceGifts && p.Source != store.CommissionSourcePaidContact && p.Source != store.CommissionSourceBoth:
		return p, httpx.E(http.StatusBadRequest, "invalid_source", "source must be gifts, paid_contact or both.")
	case p.UnitDepth < 1 || p.UnitDepth > 10:
		return p, httpx.E(http.StatusBadRequest, "invalid_depth", "Team depth must be between 1 and 10.")
	case p.MemberDepth < 0 || p.MemberDepth > 10:
		return p, httpx.E(http.StatusBadRequest, "invalid_member_depth", "Host depth must be between 0 and 10.")
	case p.MinMembers < 0 || p.MinMembers > 100000:
		return p, httpx.E(http.StatusBadRequest, "invalid_hosts", "Hosts per team must be between 0 and 100000.")
	case p.MinDiamonds < 0:
		return p, httpx.E(http.StatusBadRequest, "invalid_target", "Diamond target cannot be negative.")
	case p.AutoClaimDay < 0 || p.AutoClaimDay > 31:
		return p, httpx.E(http.StatusBadRequest, "invalid_auto_claim", "auto_claim_day must be 0 (off) to 31.")
	case p.ClaimExpiryDays < 0 || p.ClaimExpiryDays > 3650:
		return p, httpx.E(http.StatusBadRequest, "invalid_expiry", "claim_expiry_days must be 0 (never) to 3650.")
	case len(req.Tiers) == 0 || len(req.Tiers) > 20:
		return p, httpx.E(http.StatusBadRequest, "invalid_tiers", "Add at least one salary amount.")
	}
	p.Tiers = make([]store.SalaryTier, 0, len(req.Tiers))
	for _, t := range req.Tiers {
		if t.MinUnits < 0 || t.MinActive < 0 || t.Amount < 0 || t.MinUnits > 100000 || t.MinActive > 100000 {
			return p, httpx.E(http.StatusBadRequest, "invalid_tier", "Each salary step needs teams ≥ 0, active ≥ 0, and an amount ≥ 0.")
		}
		p.Tiers = append(p.Tiers, store.SalaryTier{
			ID: h.ids(), MinUnits: t.MinUnits, MinActive: t.MinActive, Amount: t.Amount,
		})
	}
	return p, nil
}

func (h *handlers) adminSalaryPrograms(w http.ResponseWriter, r *http.Request, _ principal) {
	rows, err := h.store.ListSalaryPrograms(r.Context(), r.URL.Query().Get("include_archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"programs": rows})
}

func (h *handlers) adminSalaryProgramCreate(w http.ResponseWriter, r *http.Request, _ principal) {
	var req salaryProgramReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := h.parseSalaryProgram(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = h.ids()
	if err := h.store.CreateSalaryProgram(r.Context(), row); err != nil {
		httpx.WriteError(w, err)
		return
	}
	created, err := h.store.GetSalaryProgram(r.Context(), row.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", created)
}

func (h *handlers) adminSalaryProgramUpdate(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var req salaryProgramReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := h.parseSalaryProgram(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = id
	if err := h.store.UpdateSalaryProgram(r.Context(), row); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	updated, err := h.store.GetSalaryProgram(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", updated)
}

func (h *handlers) adminSalaryProgramDelete(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.store.ArchiveSalaryProgram(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Program not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "Archived.", map[string]any{"id": strconv.FormatInt(id, 10)})
}

func (h *handlers) adminSalaryPeriods(w http.ResponseWriter, r *http.Request, _ principal) {
	q := r.URL.Query()
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	programID, _ := strconv.ParseInt(q.Get("program_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListSalaryPeriods(r.Context(), store.SalaryPeriodQuery{
		UserID: userID, ProgramID: programID, Status: q.Get("status"), BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"periods": rows})
}

func (h *handlers) adminSalaryPeriodUnits(w http.ResponseWriter, r *http.Request, _ principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	units, err := h.store.SalaryPeriodUnits(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"units": units})
}

func (h *handlers) adminSalaryLive(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.salaryReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	q := r.URL.Query()
	after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	page, err := h.salary.AdminLive(r.Context(), id, after, limit)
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

func (h *handlers) adminSalaryLiveUnits(w http.ResponseWriter, r *http.Request, _ principal) {
	if !h.salaryReady(w) {
		return
	}
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, err := strconv.ParseInt(r.PathValue("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "That account id is not valid."))
		return
	}
	page, err := h.salary.AdminLiveUnits(r.Context(), id, userID)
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
