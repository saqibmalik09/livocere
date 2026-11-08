package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xani.dev/identity/internal/gamerank"
	"xani.dev/identity/internal/store"
	"xani.dev/pkg/httpx"
)

// Game winning ranking: admin-configured levels on how much a player has WON
// in games. Reaching a level grants one reward, paid the way role commission
// pays a period — claim in the app, auto-claim on a calendar day, or direct
// credit. The console owns the ladder and can grant a reward by hand; the app
// reads progress and claims.

const permGameRank = "gamerank.manage"

func (h *handlers) grankReady(w http.ResponseWriter) bool {
	if h.grank == nil {
		httpx.WriteError(w, httpx.E(http.StatusServiceUnavailable, "unavailable", "Game ranking is not available."))
		return false
	}
	return true
}

// ─── user ────────────────────────────────────────────────────────────────────

// myGameRank: GET /v1/me/game-rank — standing, the ladder, and anything open
// to claim. One read backs both the profile progress bar and the leaderboard
// badge, so the two can never disagree.
func (h *handlers) myGameRank(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.grankReady(w) {
		return
	}
	out, err := h.grank.Overview(r.Context(), p.UserID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", out)
}

// myGameRankRewards: GET /v1/me/game-rank/rewards?status=&before=&limit=
func (h *handlers) myGameRankRewards(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	if !validGameRankStatus(status) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListGameRankRewards(r.Context(), store.GameRankRewardQuery{
		UserID: p.UserID, Status: status, BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rewards": rows})
}

// myGameRankClaim: POST /v1/me/game-rank/claim
// body {"client_id","reward_ids":["…"]} — empty reward_ids claims everything open.
func (h *handlers) myGameRankClaim(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.grankReady(w) {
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
	res, err := h.grank.Claim(r.Context(), p.UserID, ids, idem)
	if err != nil {
		switch {
		case errors.Is(err, gamerank.ErrNothingToClaim):
			httpx.WriteError(w, httpx.E(http.StatusConflict, "nothing_to_claim", "Nothing to claim right now."))
		case errors.Is(err, gamerank.ErrBadRequest):
			httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_client_id", "client_id is required."))
		default:
			httpx.WriteError(w, err)
		}
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", res)
}

// ─── console ─────────────────────────────────────────────────────────────────

type gameRankLevelReq struct {
	Title       string `json:"title"`
	MinWinnings int64  `json:"min_winnings"`
	// RewardKind picks which value applies: fixed → reward_fixed,
	// percent_of_winnings → reward_percent_bps. Exactly one, never both.
	RewardKind       string `json:"reward_kind"`
	RewardPercentBps int    `json:"reward_percent_bps"`
	RewardFixed      int64  `json:"reward_fixed"`
	Currency         string `json:"currency"`
	ClaimRequired    bool   `json:"claim_required"`
	AutoClaimDay     int16  `json:"auto_claim_day"`
	ClaimExpiryDays  int    `json:"claim_expiry_days"`
	Enabled          bool   `json:"enabled"`
}

// parseGameRankLevel validates one rung. The either/or reward rule is checked
// here and again by a database CHECK, so a row can never carry two prices.
func parseGameRankLevel(req gameRankLevelReq) (store.GameRankLevel, error) {
	l := store.GameRankLevel{
		Title: strings.TrimSpace(req.Title), MinWinnings: req.MinWinnings,
		RewardKind: strings.TrimSpace(req.RewardKind), Currency: strings.TrimSpace(req.Currency),
		ClaimRequired: req.ClaimRequired, AutoClaimDay: req.AutoClaimDay,
		ClaimExpiryDays: req.ClaimExpiryDays, Enabled: req.Enabled,
	}
	if l.Currency == "" {
		l.Currency = "coins"
	}
	switch {
	case l.Title == "" || len(l.Title) > 80:
		return l, httpx.E(http.StatusBadRequest, "invalid_title", "Give the level a title (max 80 chars).")
	case l.MinWinnings < 0:
		return l, httpx.E(http.StatusBadRequest, "invalid_min", "Winnings threshold cannot be negative.")
	case l.Currency != "coins" && l.Currency != "diamonds" && l.Currency != "beans":
		return l, httpx.E(http.StatusBadRequest, "invalid_currency", "Currency must be coins, diamonds or beans.")
	case l.AutoClaimDay < 0 || l.AutoClaimDay > 31:
		return l, httpx.E(http.StatusBadRequest, "invalid_auto_claim", "auto_claim_day must be 0 (off) to 31.")
	case l.ClaimExpiryDays < 0 || l.ClaimExpiryDays > 3650:
		return l, httpx.E(http.StatusBadRequest, "invalid_expiry", "claim_expiry_days must be 0 (never) to 3650.")
	}
	// One price per level: the kind decides which field is read, and the
	// other is stored as zero so nothing stale can ever be charged later.
	switch l.RewardKind {
	case store.GameRankRewardFixed:
		if req.RewardFixed <= 0 {
			return l, httpx.E(http.StatusBadRequest, "invalid_reward", "A fixed reward needs an amount above zero.")
		}
		l.RewardFixed, l.RewardPercentBps = req.RewardFixed, 0
	case store.GameRankRewardPercent:
		if req.RewardPercentBps <= 0 || req.RewardPercentBps > 10000 {
			return l, httpx.E(http.StatusBadRequest, "invalid_reward", "A percentage reward must be above 0% and at most 100%.")
		}
		if l.MinWinnings*int64(req.RewardPercentBps)/10_000 <= 0 {
			return l, httpx.E(http.StatusBadRequest, "invalid_reward", "That percentage of this threshold pays nothing; raise one of them.")
		}
		l.RewardPercentBps, l.RewardFixed = req.RewardPercentBps, 0
	default:
		return l, httpx.E(http.StatusBadRequest, "invalid_reward_kind", "reward_kind must be fixed or percent_of_winnings.")
	}
	return l, nil
}

// adminGameRankLevels: GET /v1/admin/game-rank/levels?include_archived=1
func (h *handlers) adminGameRankLevels(w http.ResponseWriter, r *http.Request, p principal) {
	rows, err := h.store.ListGameRankLevels(r.Context(), r.URL.Query().Get("include_archived") == "1")
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	// Levels are returned lowest rung first; the amount each one pays is
	// priced here so the console never multiplies a percentage itself.
	out := make([]map[string]any, 0, len(rows))
	for i, l := range rows {
		out = append(out, map[string]any{
			"level": i + 1, "config": l, "reward_amount": l.RewardAmount(),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"levels": out})
}

// adminGameRankLevelCreate: POST /v1/admin/game-rank/levels
func (h *handlers) adminGameRankLevelCreate(w http.ResponseWriter, r *http.Request, p principal) {
	var req gameRankLevelReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parseGameRankLevel(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = h.ids()
	if err := h.store.CreateGameRankLevel(r.Context(), row); err != nil {
		httpx.WriteError(w, gameRankWriteError(err))
		return
	}
	h.grankInvalidate()
	created, err := h.store.GetGameRankLevel(r.Context(), row.ID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", created)
}

// adminGameRankLevelUpdate: PUT /v1/admin/game-rank/levels/{id}
// Edits shape future grants only; a reward already earned never changes.
func (h *handlers) adminGameRankLevelUpdate(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad level id."))
		return
	}
	var req gameRankLevelReq
	if err := httpx.ReadJSON(w, r, &req, maxBody); err != nil {
		httpx.WriteError(w, err)
		return
	}
	row, err := parseGameRankLevel(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	row.ID = id
	if err := h.store.UpdateGameRankLevel(r.Context(), row); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Level not found."))
			return
		}
		httpx.WriteError(w, gameRankWriteError(err))
		return
	}
	h.grankInvalidate()
	updated, err := h.store.GetGameRankLevel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", updated)
}

// adminGameRankLevelDelete: DELETE /v1/admin/game-rank/levels/{id}
// Soft delete: the rung stops being graded, rewards granted under it stay.
func (h *handlers) adminGameRankLevelDelete(w http.ResponseWriter, r *http.Request, p principal) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id < 1 {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_id", "Bad level id."))
		return
	}
	if err := h.store.ArchiveGameRankLevel(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.WriteError(w, httpx.E(http.StatusNotFound, "not_found", "Level not found."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	h.grankInvalidate()
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"archived": true})
}

// adminGameRankProgress: GET /v1/admin/game-rank/progress?min_winnings=&after_winnings=&after_user=&limit=
// The ongoing-players table: biggest winners first, each row's level and
// distance to the next rung computed against the ladder as it stands now.
func (h *handlers) adminGameRankProgress(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.grankReady(w) {
		return
	}
	q := r.URL.Query()
	minWinnings, _ := strconv.ParseInt(q.Get("min_winnings"), 10, 64)
	afterWinnings, _ := strconv.ParseInt(q.Get("after_winnings"), 10, 64)
	afterUser, _ := strconv.ParseInt(q.Get("after_user"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	page, err := h.grank.Progress(r.Context(), store.GameRankProgressQuery{
		MinWinnings: minWinnings, AfterWinnings: afterWinnings, AfterUserID: afterUser, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", page)
}

// adminGameRankRewards: GET /v1/admin/game-rank/rewards?user_id=&level_id=&status=&source=&before=&limit=
func (h *handlers) adminGameRankRewards(w http.ResponseWriter, r *http.Request, p principal) {
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	if !validGameRankStatus(status) {
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_status", "Unknown status filter."))
		return
	}
	source := strings.TrimSpace(q.Get("source"))
	switch source {
	case "", store.GameRankSourceLevel, store.GameRankSourceAdmin:
	default:
		httpx.WriteError(w, httpx.E(http.StatusBadRequest, "invalid_source", "source must be level or admin."))
		return
	}
	userID, _ := strconv.ParseInt(q.Get("user_id"), 10, 64)
	levelID, _ := strconv.ParseInt(q.Get("level_id"), 10, 64)
	beforeID, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	rows, err := h.store.ListGameRankRewards(r.Context(), store.GameRankRewardQuery{
		UserID: userID, LevelID: levelID, Status: status, Source: source,
		BeforeID: beforeID, Limit: limit,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", map[string]any{"rewards": rows})
}

// adminGameRankGrant: POST /v1/admin/game-rank/grants
// body {"client_id","user_id","amount","currency","delivery","expiry_days","title","note"}
// A reward granted by hand. It takes the same reward row, ledger kind and
// idempotency rules a level grant takes, so the player's history and the
// ledger read identically either way. client_id makes it exactly-once.
func (h *handlers) adminGameRankGrant(w http.ResponseWriter, r *http.Request, p principal) {
	if !h.grankReady(w) {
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
	row, err := h.grank.AdminGrant(r.Context(), p.UserID, gamerank.AdminGrantInput{
		UserID: userID, Amount: req.Amount, Currency: req.Currency,
		Delivery: strings.TrimSpace(req.Delivery), ExpiryDays: req.ExpiryDays,
		Title: req.Title, Note: req.Note, ClientID: req.ClientID,
	})
	if err != nil {
		if errors.Is(err, gamerank.ErrDuplicateGrant) {
			httpx.WriteError(w, httpx.E(http.StatusConflict, "duplicate_grant", "That grant was already issued."))
			return
		}
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, "OK", row)
}

func (h *handlers) grankInvalidate() {
	if h.grank != nil {
		h.grank.InvalidateLadder()
	}
}

func validGameRankStatus(s string) bool {
	switch s {
	case "", store.GameRankClaimable, store.GameRankClaimed,
		store.GameRankPaid, store.GameRankExpired, store.GameRankVoid:
		return true
	}
	return false
}

// gameRankWriteError turns the ladder's unique threshold into a message the
// console can act on; anything else is reported as-is.
func gameRankWriteError(err error) error {
	if _, dup := store.UniqueViolation(err); dup {
		return httpx.E(http.StatusConflict, "duplicate_threshold", "Another level already starts at that winnings amount.")
	}
	return err
}
