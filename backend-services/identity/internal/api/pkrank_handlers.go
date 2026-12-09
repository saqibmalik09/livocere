package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/pkrank"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// PK winning ranking: admin-configured stages on eligible Random-PK wins.
// Shape mirrors the gamerank HTTP surface (same request / response keys) so a
// console that already handles one works for both.

const (
	permPkRank     = "pkrank.manage"
	permPkRankView = "pkrank.view"
)

func (h *handlers) pkrankReady(w http.ResponseWriter) bool {
	if h.pkrank == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "PK ranking is not available."))
		return false
	}
	return true
}

// â”€â”€â”€ user â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// myPkRank: GET /v1/me/pk/rank â€” standing, the ladder, streak, monthly.
func (h *handlers) myPkRank(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	out, err := h.pkrank.Overview(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// myPkRankMatches: GET /v1/me/pk/rank/matches?before=&limit=
func (h *handlers) myPkRankMatches(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	q := r.URL.Query()
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.pkrank.Matches(r.Context(), p.UserID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"matches": rows})
}

// myPkRankRewards: GET /v1/me/pk/rank/rewards?status=&before=&limit=
func (h *handlers) myPkRankRewards(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	if !validPkRankStatus(status) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListPkRankRewards(r.Context(), store.PkRankRewardQuery{
		UserID: p.UserID, Status: status, BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rewards": rows})
}

// myPkRankClaim: POST /v1/me/pk/rank/claim body {"client_id","reward_ids":[]}
func (h *handlers) myPkRankClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	var req struct {
		ClientID  string   `json:"client_id"`
		RewardIDs []string `json:"reward_ids"`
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
	ids := make([]int64, 0, len(req.RewardIDs))
	for _, s := range req.RewardIDs {
		if id, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); id > 0 {
			ids = append(ids, id)
		}
	}
	res, err := h.pkrank.Claim(r.Context(), p.UserID, ids, idem)
	if err != nil {
		switch {
		case errors.Is(err, pkrank.ErrNothingToClaim):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
		case errors.Is(err, pkrank.ErrBadRequest):
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// userPkRankBadge: GET /v1/users/{id}/pk/rank/badge â€” the public streak /
// monthly chip shown on a profile card. Anyone signed in can read it.
func (h *handlers) userPkRankBadge(w http.ResponseWriter, r *http.Request, p principal) {
	id, err := pathID(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if h.pkrank == nil {
		// Soft-degrade: badge is a chip, not a core surface.
		httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{
			"user_id": strconv.FormatInt(id, 10), "streak_days": 0,
			"monthly_wins": 0, "lifetime_wins": 0,
		})
		return
	}
	b, err := h.pkrank.Badge(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", b)
}

// â”€â”€â”€ console â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

type pkRankLevelReq struct {
	LevelNo          int    `json:"level_no"`
	Title            string `json:"title"`
	WinsAtLeast      int    `json:"wins_at_least"`
	RewardCoins      int64  `json:"reward_coins"`
	RewardCurrency   string `json:"reward_currency"`
	MinReceivedCoins int64  `json:"min_received_coins"`
	MinSentCoins     int64  `json:"min_sent_coins"`
	ClaimRequired    bool   `json:"claim_required"`
	ClaimExpiryDays  int    `json:"claim_expiry_days"`
	Enabled          bool   `json:"enabled"`
}

// parsePkRankLevel validates one rung. Threshold/amount/gate bounds are
// enforced here and again by CHECK constraints in the migration.
func parsePkRankLevel(req pkRankLevelReq) (store.PkRankLevel, error) {
	l := store.PkRankLevel{
		LevelNo: req.LevelNo, Title: strings.TrimSpace(req.Title),
		WinsAtLeast: req.WinsAtLeast, RewardCoins: req.RewardCoins,
		RewardCurrency:   strings.TrimSpace(strings.ToLower(req.RewardCurrency)),
		MinReceivedCoins: req.MinReceivedCoins, MinSentCoins: req.MinSentCoins,
		ClaimRequired: req.ClaimRequired, ClaimExpiryDays: req.ClaimExpiryDays,
		Enabled: req.Enabled,
	}
	// Older console builds post no currency at all; coins is what every
	// stage paid before this field existed.
	if l.RewardCurrency == "" {
		l.RewardCurrency = "coins"
	}
	switch {
	case l.LevelNo < 1 || l.LevelNo > 100:
		return l, httpx.E(http.StatusBadRequest, "invalid_level_no", "level_no must be 1 â€“ 100.")
	case l.Title == "" || len(l.Title) > 80:
		return l, httpx.E(http.StatusBadRequest, "invalid_title", "Give the stage a title (max 80 chars).")
	case l.WinsAtLeast < 1:
		return l, httpx.E(http.StatusBadRequest, "invalid_wins", "wins_at_least must be at least 1.")
	case l.RewardCoins <= 0:
		return l, httpx.E(http.StatusBadRequest, "invalid_reward", "reward_coins must be above zero.")
	case l.RewardCurrency != "coins" && l.RewardCurrency != "diamonds" && l.RewardCurrency != "beans":
		return l, httpx.E(http.StatusBadRequest, "invalid_currency", "reward_currency must be coins, diamonds or beans.")
	case l.MinReceivedCoins < 0 || l.MinSentCoins < 0:
		return l, httpx.E(http.StatusBadRequest, "invalid_gate", "Eligibility gates cannot be negative.")
	case l.ClaimExpiryDays < 0 || l.ClaimExpiryDays > pkrank.LevelsMaxExpiryDays:
		return l, httpx.E(http.StatusBadRequest, "invalid_expiry", "claim_expiry_days must be 0 â€“ 3650.")
	}
	return l, nil
}

// adminPkRankLevels: GET /v1/admin/pk-rank/levels?include_archived=1
func (h *handlers) adminPkRankLevels(w http.ResponseWriter, r *http.Request, p principal) {
	rows, err := h.store.ListPkRankLevels(r.Context(), r.URL.Query().Get("include_archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"levels": rows})
}

// adminPkRankLevelCreate: POST /v1/admin/pk-rank/levels
func (h *handlers) adminPkRankLevelCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req pkRankLevelReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parsePkRankLevel(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = h.ids()
	if err := h.store.CreatePkRankLevel(r.Context(), row); err != nil {
		httpx.WriteError(w, pkRankWriteError(err))
		return
	}
	h.pkrankInvalidate()
	created, err := h.store.GetPkRankLevel(r.Context(), row.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", created)
}

// adminPkRankLevelUpdate: PUT /v1/admin/pk-rank/levels/{id}
func (h *handlers) adminPkRankLevelUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad level id."))
		return
	}
	var req pkRankLevelReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parsePkRankLevel(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = id
	if err := h.store.UpdatePkRankLevel(r.Context(), row); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Stage not found."))
			return
		}
		httpx.WriteError(w, pkRankWriteError(err))
		return
	}
	h.pkrankInvalidate()
	updated, err := h.store.GetPkRankLevel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", updated)
}

// adminPkRankLevelDelete: DELETE /v1/admin/pk-rank/levels/{id} (soft delete)
func (h *handlers) adminPkRankLevelDelete(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad level id."))
		return
	}
	if err := h.store.ArchivePkRankLevel(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Stage not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.pkrankInvalidate()
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"archived": true})
}

// adminPkRankProgress: GET /v1/admin/pk-rank/progress?min_wins=&after_wins=&after_user=&limit=
func (h *handlers) adminPkRankProgress(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	q := r.URL.Query()
	minWins, _ := strconv.Atoi(q.Get("min_wins"))
	afterWins, _ := strconv.Atoi(q.Get("after_wins"))
	afterUser, _ := strconv.ParseInt(q.Get("after_user"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	page, err := h.pkrank.Progress(r.Context(), store.PkStreakQuery{
		MinWins: minWins, AfterWins: afterWins, AfterUserID: afterUser, Limit: limit,
		Q: strings.TrimSpace(q.Get("q")),
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", page)
}

// adminPkRankMatches: GET /v1/admin/pk-rank/matches?user_id=&before=&limit=
func (h *handlers) adminPkRankMatches(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	q := r.URL.Query()
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	if userID < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_user", "user_id is required."))
		return
	}
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.pkrank.Matches(r.Context(), userID, beforeID, limit)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"matches": rows})
}

// adminPkRankRewards: GET /v1/admin/pk-rank/rewards?user_id=&level_id=&status=&source=&before=&limit=
func (h *handlers) adminPkRankRewards(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	if !validPkRankStatus(status) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	source := strings.TrimSpace(q.Get("source"))
	switch source {
	case "", store.PkRankSourceLevel, store.PkRankSourceAdmin:
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_source", "source must be level or admin."))
		return
	}
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	levelID, _ := strconv.ParseInt(q.Get("level_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListPkRankRewards(r.Context(), store.PkRankRewardQuery{
		UserID: userID, LevelID: levelID, Status: status, Source: source,
		BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rewards": rows})
}

// adminPkRankGrant: POST /v1/admin/pk-rank/grants
func (h *handlers) adminPkRankGrant(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.pkrankReady(w) {
		return
	}
	var req struct {
		ClientID   string `json:"client_id"`
		UserID     string `json:"user_id"`
		Amount     int64  `json:"amount"`
		Currency   string `json:"currency"`
		Delivery   string `json:"delivery"`
		ExpiryDays int    `json:"expiry_days"`
		Title      string `json:"title"`
		Note       string `json:"note"`
	}
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	userID, _ := strconv.ParseInt(strings.TrimSpace(req.UserID), 10, 64)
	switch strings.TrimSpace(req.Delivery) {
	case "", "claim", "direct":
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_delivery", "delivery must be claim or direct."))
		return
	}
	row, err := h.pkrank.AdminGrant(r.Context(), p.UserID, pkrank.AdminGrantInput{
		UserID: userID, Amount: req.Amount, Currency: req.Currency,
		Delivery: strings.TrimSpace(req.Delivery), ExpiryDays: req.ExpiryDays,
		Title: req.Title, Note: req.Note, ClientID: req.ClientID,
	})
	if err != nil {
		if errors.Is(err, pkrank.ErrDuplicateGrant) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "duplicate_grant", "That grant was already issued."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", row)
}
func (h *handlers) pkrankInvalidate() {
	if h.pkrank != nil {
		h.pkrank.InvalidateLadder()
	}
}

func validPkRankStatus(s string) bool {
	switch s {
	case "", store.PkRankClaimable, store.PkRankClaimed,
		store.PkRankPaid, store.PkRankExpired, store.PkRankVoid:
		return true
	}
	return false
}

func pkRankWriteError(err error) error {
	if _, dup := store.UniqueViolation(err); dup {
		return httpx.E(http.StatusConflict, "duplicate_stage", "Another stage already uses that level_no or wins_at_least.")
	}
	return err
}
