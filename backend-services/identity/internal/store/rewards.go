package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Live rewards: a domain that reads the live-time ledger and never writes it.
// Everything here is reward_* tables plus read-only SELECTs over live_time_*.

// ─── Campaigns / versions / levels ───────────────────────────────────────────

type RewardCampaign struct {
	ID          int64
	Name        string
	Description string
	Status      string
	CreatedBy   int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type RewardLevel struct {
	ID           int64
	VersionID    int64
	LevelNo      int
	ThresholdMs  int64
	Asset        string
	Amount       int64
	AmountCohost *int64
	Label        string
	// Per-level rules (migration 00068). Zero values = no rule.
	Conditions       json.RawMessage // ALL/ANY tree judged after the version tree
	MaxTotal         int             // times this level may pay one person, ever
	MaxPerDay        int             // … per business day
	MaxPerWeek       int             // … per business week
	MaxPerMonth      int             // … per business month
	DaysOfWeek       []int16         // 0=Sunday..6=Saturday; empty = any day
	DaysOfMonth      []int16         // 1..31; empty = any day
	ActiveFrom       *time.Time      // DATE, inclusive; nil = open
	ActiveUntil      *time.Time      // DATE, inclusive; nil = open
	RequiresPrevious bool            // level below must be paid in the same period
}

type RewardVersion struct {
	ID                       int64
	CampaignID               int64
	VersionNo                int
	Status                   string
	EffectiveFrom            *time.Time
	EffectiveTo              *time.Time
	ActivatedBy              *int64
	ActivatedAt              *time.Time
	ChangeBehavior           string
	ResetProgress            bool
	EligibleRoles            []int16
	ModeRule                 string
	TimeRequirement          string
	MinSessionMs             int64
	PeriodKind               string
	RollingDays              int
	IncludeHistorical        bool
	RewardMode               string
	RepeatIntervalMs         int64
	RepeatAsset              string
	RepeatAmount             int64
	RepeatAmountCohost       *int64
	MaxTotal                 int
	MaxPerDay                int
	MaxPerDayAudio           int // 0 = no audio-only daily cap (still subject to MaxPerDay)
	MaxPerDayVideo           int // 0 = no video-only daily cap (still subject to MaxPerDay)
	MaxPerWeek               int
	MaxPerMonth              int
	MinIntervalMs            int64
	QualificationExtensionMs int64
	Delivery                 string
	ClaimRule                string
	ClaimAfterMs             int64
	ClaimExpiresMs           int64
	ClaimDaysOfMonth         []int16
	ClaimFrom                *time.Time
	ClaimUntil               *time.Time
	ClaimMin                 json.RawMessage
	ClaimMaxPerRequest       json.RawMessage
	ClaimMaxPerDay           int
	NotifyPush               bool
	NotifyNotice             bool
	NotifyLiveToast          bool
	NotifyTitle              string
	NotifyBody               string
	Conditions               json.RawMessage
	ConditionTypes           []string
	EditorSnapshot           json.RawMessage
	CreatedBy                int64
	Note                     string
	CreatedAt                time.Time
	// Restart schedule (period_kind = cycle) and resume level (migration 00068).
	CycleWeekdays    []int16    // 0=Sunday..6=Saturday
	CycleDaysOfMonth []int16    // 1..31
	CycleEveryDays   int        // every N days from CycleAnchor
	CycleAnchor      *time.Time // DATE
	ResetToLevelNo   int        // 1 = start every period at level 1
	// RateTiers: gift-level ladder for repeating rewards (migration 00069).
	// JSON array; "[]" = plain repeating reward.
	RateTiers json.RawMessage
	// CyclePerHost (migration 00071): the cycle is each host's own week —
	// every CycleEveryDays (default 7) anchored at the host's signup day
	// plus the ladder's new-host days, instead of a global restart weekday.
	CyclePerHost bool
	// Ladder group switches (migration 00072): flippable at any time, even
	// on the active version (SetRewardLadderToggles). Weekly off blocks
	// hours outside the new-signup window (LADDER_OFF); new-host off sends
	// young hosts to the weekly ladder from day one.
	TiersWeeklyOn  bool
	TiersNewHostOn bool
	Levels         []RewardLevel
}

const rewardVersionCols = `id, campaign_id, version_no, status, effective_from, effective_to, activated_by, activated_at,
	change_behavior, reset_progress, eligible_roles, mode_rule, time_requirement, min_session_ms, period_kind, rolling_days,
	include_historical, reward_mode, repeat_interval_ms, repeat_asset, repeat_amount, repeat_amount_cohost,
	max_total, max_per_day, max_per_week, max_per_month, min_interval_ms, qualification_extension_ms,
	delivery, claim_rule, claim_after_ms, claim_expires_ms, claim_days_of_month, claim_from, claim_until,
	claim_min, claim_max_per_request, claim_max_per_day, notify_push, notify_notice, notify_live_toast, notify_title, notify_body,
	conditions, condition_types, editor_snapshot, created_by, note,
	cycle_weekdays, cycle_days_of_month, cycle_every_days, cycle_anchor, reset_to_level_no, rate_tiers, cycle_per_host,
	tiers_weekly_on, tiers_new_host_on, max_per_day_audio, max_per_day_video, created_at`

func scanRewardVersion(row rowScanner) (RewardVersion, error) {
	var v RewardVersion
	err := row.Scan(&v.ID, &v.CampaignID, &v.VersionNo, &v.Status, &v.EffectiveFrom, &v.EffectiveTo, &v.ActivatedBy, &v.ActivatedAt,
		&v.ChangeBehavior, &v.ResetProgress, &v.EligibleRoles, &v.ModeRule, &v.TimeRequirement, &v.MinSessionMs, &v.PeriodKind, &v.RollingDays,
		&v.IncludeHistorical, &v.RewardMode, &v.RepeatIntervalMs, &v.RepeatAsset, &v.RepeatAmount, &v.RepeatAmountCohost,
		&v.MaxTotal, &v.MaxPerDay, &v.MaxPerWeek, &v.MaxPerMonth, &v.MinIntervalMs, &v.QualificationExtensionMs,
		&v.Delivery, &v.ClaimRule, &v.ClaimAfterMs, &v.ClaimExpiresMs, &v.ClaimDaysOfMonth, &v.ClaimFrom, &v.ClaimUntil,
		&v.ClaimMin, &v.ClaimMaxPerRequest, &v.ClaimMaxPerDay, &v.NotifyPush, &v.NotifyNotice, &v.NotifyLiveToast, &v.NotifyTitle, &v.NotifyBody,
		&v.Conditions, &v.ConditionTypes, &v.EditorSnapshot, &v.CreatedBy, &v.Note,
		&v.CycleWeekdays, &v.CycleDaysOfMonth, &v.CycleEveryDays, &v.CycleAnchor, &v.ResetToLevelNo, &v.RateTiers, &v.CyclePerHost,
		&v.TiersWeeklyOn, &v.TiersNewHostOn, &v.MaxPerDayAudio, &v.MaxPerDayVideo, &v.CreatedAt)
	if noRows(err) {
		return RewardVersion{}, ErrNotFound
	}
	return v, err
}

func (s *Store) InsertRewardCampaign(ctx context.Context, c RewardCampaign) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_campaigns (id, name, description, status, created_by) VALUES ($1, $2, $3, $4, $5)`,
		c.ID, c.Name, c.Description, c.Status, c.CreatedBy)
	return err
}

func (s *Store) UpdateRewardCampaign(ctx context.Context, db DB, id int64, name, description, status string) error {
	tag, err := db.Exec(ctx,
		`UPDATE reward_campaigns SET name = $2, description = $3, status = $4, updated_at = now() WHERE id = $1`,
		id, name, description, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) GetRewardCampaign(ctx context.Context, id int64) (RewardCampaign, error) {
	var c RewardCampaign
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, description, status, created_by, created_at, updated_at FROM reward_campaigns WHERE id = $1`, id).
		Scan(&c.ID, &c.Name, &c.Description, &c.Status, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt)
	if noRows(err) {
		return RewardCampaign{}, ErrNotFound
	}
	return c, err
}

func (s *Store) ListRewardCampaigns(ctx context.Context, includeArchived bool) ([]RewardCampaign, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, description, status, created_by, created_at, updated_at FROM reward_campaigns
		 WHERE ($1::boolean OR status <> 'archived') ORDER BY created_at DESC LIMIT 500`, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardCampaign
	for rows.Next() {
		var c RewardCampaign
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.Status, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CountActiveRewardCampaigns(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reward_campaigns WHERE status = 'active'`).Scan(&n)
	return n, err
}

// InsertRewardVersion writes a draft version with its levels in one tx.
func (s *Store) InsertRewardVersion(ctx context.Context, db DB, v RewardVersion) error {
	// NOT NULL array columns: a nil Go slice would be sent as SQL NULL.
	if v.EligibleRoles == nil {
		v.EligibleRoles = []int16{}
	}
	if v.ClaimDaysOfMonth == nil {
		v.ClaimDaysOfMonth = []int16{}
	}
	if v.ConditionTypes == nil {
		v.ConditionTypes = []string{}
	}
	if v.CycleWeekdays == nil {
		v.CycleWeekdays = []int16{}
	}
	if v.CycleDaysOfMonth == nil {
		v.CycleDaysOfMonth = []int16{}
	}
	if v.ResetToLevelNo < 1 {
		v.ResetToLevelNo = 1
	}
	_, err := db.Exec(ctx,
		`INSERT INTO reward_policy_versions (`+rewardVersionCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,
		         $29,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,$41,$42,$43,$44,$45,$46,$47,$48,
		         $49,$50,$51,$52,$53,$54,$55,$56,$57,$58,$59,now())`,
		v.ID, v.CampaignID, v.VersionNo, v.Status, v.EffectiveFrom, v.EffectiveTo, v.ActivatedBy, v.ActivatedAt,
		v.ChangeBehavior, v.ResetProgress, v.EligibleRoles, v.ModeRule, v.TimeRequirement, v.MinSessionMs, v.PeriodKind, v.RollingDays,
		v.IncludeHistorical, v.RewardMode, v.RepeatIntervalMs, v.RepeatAsset, v.RepeatAmount, v.RepeatAmountCohost,
		v.MaxTotal, v.MaxPerDay, v.MaxPerWeek, v.MaxPerMonth, v.MinIntervalMs, v.QualificationExtensionMs,
		v.Delivery, v.ClaimRule, v.ClaimAfterMs, v.ClaimExpiresMs, v.ClaimDaysOfMonth, v.ClaimFrom, v.ClaimUntil,
		jsonOrEmpty(v.ClaimMin), jsonOrEmpty(v.ClaimMaxPerRequest), v.ClaimMaxPerDay, v.NotifyPush, v.NotifyNotice, v.NotifyLiveToast, v.NotifyTitle, v.NotifyBody,
		jsonOrEmpty(v.Conditions), v.ConditionTypes, jsonOrEmpty(v.EditorSnapshot), v.CreatedBy, v.Note,
		v.CycleWeekdays, v.CycleDaysOfMonth, v.CycleEveryDays, v.CycleAnchor, v.ResetToLevelNo, jsonArrayOrEmpty(v.RateTiers), v.CyclePerHost,
		v.TiersWeeklyOn, v.TiersNewHostOn, v.MaxPerDayAudio, v.MaxPerDayVideo)
	if err != nil {
		return err
	}
	return s.insertRewardLevels(ctx, db, v)
}

// UpdateRewardDraftVersion rewrites a version in place (same id and
// version_no) and replaces its levels. Levels cascade from the version
// row, so the DELETE here is only the per-level rows. Drafts, validated
// drafts and the one ACTIVE version of a campaign can all be saved this
// way — already-issued payouts keep their version_id and are never
// rewritten. Retired versions are history: zero rows affected → ErrNotFound.
func (s *Store) UpdateRewardDraftVersion(ctx context.Context, db DB, v RewardVersion) error {
	if v.EligibleRoles == nil {
		v.EligibleRoles = []int16{}
	}
	if v.ClaimDaysOfMonth == nil {
		v.ClaimDaysOfMonth = []int16{}
	}
	if v.ConditionTypes == nil {
		v.ConditionTypes = []string{}
	}
	if v.CycleWeekdays == nil {
		v.CycleWeekdays = []int16{}
	}
	if v.CycleDaysOfMonth == nil {
		v.CycleDaysOfMonth = []int16{}
	}
	if v.ResetToLevelNo < 1 {
		v.ResetToLevelNo = 1
	}
	tag, err := db.Exec(ctx,
		`UPDATE reward_policy_versions SET
		   status = $2, change_behavior = $3, eligible_roles = $4, mode_rule = $5, time_requirement = $6, min_session_ms = $7,
		   period_kind = $8, rolling_days = $9, include_historical = $10, reward_mode = $11, repeat_interval_ms = $12,
		   repeat_asset = $13, repeat_amount = $14, repeat_amount_cohost = $15, max_total = $16, max_per_day = $17,
		   max_per_week = $18, max_per_month = $19, min_interval_ms = $20, qualification_extension_ms = $21,
		   delivery = $22, claim_rule = $23, claim_after_ms = $24, claim_expires_ms = $25, claim_days_of_month = $26,
		   claim_from = $27, claim_until = $28, claim_min = $29, claim_max_per_request = $30, claim_max_per_day = $31,
		   notify_push = $32, notify_notice = $33, notify_live_toast = $34, notify_title = $35, notify_body = $36,
		   conditions = $37, condition_types = $38, editor_snapshot = $39, note = $40,
		   cycle_weekdays = $41, cycle_days_of_month = $42, cycle_every_days = $43, cycle_anchor = $44,
		   reset_to_level_no = $45, rate_tiers = $46, cycle_per_host = $47, tiers_weekly_on = $48, tiers_new_host_on = $49,
		   max_per_day_audio = $50, max_per_day_video = $51
		 WHERE id = $1 AND status IN ('draft','validated','active')`,
		v.ID, v.Status, v.ChangeBehavior, v.EligibleRoles, v.ModeRule, v.TimeRequirement, v.MinSessionMs,
		v.PeriodKind, v.RollingDays, v.IncludeHistorical, v.RewardMode, v.RepeatIntervalMs,
		v.RepeatAsset, v.RepeatAmount, v.RepeatAmountCohost, v.MaxTotal, v.MaxPerDay,
		v.MaxPerWeek, v.MaxPerMonth, v.MinIntervalMs, v.QualificationExtensionMs,
		v.Delivery, v.ClaimRule, v.ClaimAfterMs, v.ClaimExpiresMs, v.ClaimDaysOfMonth,
		v.ClaimFrom, v.ClaimUntil, jsonOrEmpty(v.ClaimMin), jsonOrEmpty(v.ClaimMaxPerRequest), v.ClaimMaxPerDay,
		v.NotifyPush, v.NotifyNotice, v.NotifyLiveToast, v.NotifyTitle, v.NotifyBody,
		jsonOrEmpty(v.Conditions), v.ConditionTypes, jsonOrEmpty(v.EditorSnapshot), v.Note,
		v.CycleWeekdays, v.CycleDaysOfMonth, v.CycleEveryDays, v.CycleAnchor,
		v.ResetToLevelNo, jsonArrayOrEmpty(v.RateTiers), v.CyclePerHost, v.TiersWeeklyOn, v.TiersNewHostOn,
		v.MaxPerDayAudio, v.MaxPerDayVideo)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := db.Exec(ctx, `DELETE FROM reward_policy_levels WHERE version_id = $1`, v.ID); err != nil {
		return err
	}
	return s.insertRewardLevels(ctx, db, v)
}

// SetRewardLadderToggles flips the two ladder group switches on a draft,
// validated, or ACTIVE version — only these two booleans, so an operator
// can pause the weekly levels or the new-signup rate from the campaign
// page without opening the editor. A full rewrite of the live policy goes
// through UpdateRewardDraftVersion. Retired versions are read-only.
func (s *Store) SetRewardLadderToggles(ctx context.Context, db DB, id int64, weeklyOn, newHostOn bool) error {
	tag, err := db.Exec(ctx,
		`UPDATE reward_policy_versions SET tiers_weekly_on = $2, tiers_new_host_on = $3
		 WHERE id = $1 AND status IN ('draft','validated','active')`, id, weeklyOn, newHostOn)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) insertRewardLevels(ctx context.Context, db DB, v RewardVersion) error {
	for _, l := range v.Levels {
		dow, dom := l.DaysOfWeek, l.DaysOfMonth
		if dow == nil {
			dow = []int16{}
		}
		if dom == nil {
			dom = []int16{}
		}
		if _, err := db.Exec(ctx,
			`INSERT INTO reward_policy_levels (id, version_id, level_no, threshold_ms, asset, amount, amount_cohost, label,
			   conditions, max_total, max_per_day, max_per_week, max_per_month, days_of_week, days_of_month, active_from, active_until, requires_previous)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
			l.ID, v.ID, l.LevelNo, l.ThresholdMs, l.Asset, l.Amount, l.AmountCohost, l.Label,
			jsonOrEmpty(l.Conditions), l.MaxTotal, l.MaxPerDay, l.MaxPerWeek, l.MaxPerMonth, dow, dom, l.ActiveFrom, l.ActiveUntil, l.RequiresPrevious); err != nil {
			return err
		}
	}
	return nil
}

func jsonOrEmpty(j json.RawMessage) json.RawMessage {
	if len(j) == 0 {
		return json.RawMessage(`{}`)
	}
	return j
}

func jsonArrayOrEmpty(j json.RawMessage) json.RawMessage {
	if len(j) == 0 {
		return json.RawMessage(`[]`)
	}
	return j
}

func (s *Store) DeleteRewardDraftVersion(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM reward_policy_versions WHERE id = $1 AND status IN ('draft','validated')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) SetRewardVersionStatus(ctx context.Context, db DB, id int64, from []string, to string) error {
	tag, err := db.Exec(ctx,
		`UPDATE reward_policy_versions SET status = $3 WHERE id = $1 AND status = ANY($2)`, id, from, to)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ActivateRewardVersion retires the active version (closing its effective
// window at `from`) and activates the new one. The partial unique index on
// (campaign_id) WHERE status='active' is the arbiter against two activations.
func (s *Store) ActivateRewardVersion(ctx context.Context, db DB, campaignID, versionID, actor int64, from time.Time, behavior string, reset bool) error {
	if _, err := db.Exec(ctx,
		`UPDATE reward_policy_versions SET status = 'retired', effective_to = $2
		 WHERE campaign_id = $1 AND status = 'active'`, campaignID, from); err != nil {
		return err
	}
	tag, err := db.Exec(ctx,
		`UPDATE reward_policy_versions
		 SET status = 'active', effective_from = $3, effective_to = NULL, activated_by = $4, activated_at = now(),
		     change_behavior = $5, reset_progress = $6
		 WHERE id = $2 AND campaign_id = $1 AND status IN ('draft','validated')`,
		campaignID, versionID, from, actor, behavior, reset)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = db.Exec(ctx, `UPDATE reward_campaigns SET status = 'active', updated_at = now() WHERE id = $1`, campaignID)
	return err
}

// RetireActiveRewardVersion closes the active version at `at` (campaign disabled/archived).
func (s *Store) RetireActiveRewardVersion(ctx context.Context, db DB, campaignID int64, at time.Time) error {
	_, err := db.Exec(ctx,
		`UPDATE reward_policy_versions SET status = 'retired', effective_to = $2 WHERE campaign_id = $1 AND status = 'active'`,
		campaignID, at)
	return err
}

func (s *Store) GetRewardVersion(ctx context.Context, id int64) (RewardVersion, error) {
	v, err := scanRewardVersion(s.pool.QueryRow(ctx, `SELECT `+rewardVersionCols+` FROM reward_policy_versions WHERE id = $1`, id))
	if err != nil {
		return RewardVersion{}, err
	}
	levels, err := s.rewardLevelsFor(ctx, []int64{id})
	if err != nil {
		return RewardVersion{}, err
	}
	v.Levels = levels[id]
	return v, nil
}

func (s *Store) ListRewardVersions(ctx context.Context, campaignID int64) ([]RewardVersion, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardVersionCols+` FROM reward_policy_versions WHERE campaign_id = $1 ORDER BY version_no DESC`, campaignID)
	if err != nil {
		return nil, err
	}
	out, err := collectRewardVersions(rows)
	if err != nil {
		return nil, err
	}
	return s.attachLevels(ctx, out)
}

func (s *Store) NextRewardVersionNo(ctx context.Context, campaignID int64) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT coalesce(max(version_no), 0) + 1 FROM reward_policy_versions WHERE campaign_id = $1`, campaignID).Scan(&n)
	return n, err
}

// LoadRewardPolicies returns every version that can ever decide a reward:
// active ones and retired ones (needed to resolve the version for a period
// that started under them). Campaign status is carried so disabled
// campaigns stop evaluating without losing history.
func (s *Store) LoadRewardPolicies(ctx context.Context) ([]RewardVersion, map[int64]RewardCampaign, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardVersionCols+` FROM reward_policy_versions
		 WHERE status IN ('active','retired') AND effective_from IS NOT NULL
		 ORDER BY campaign_id, effective_from`)
	if err != nil {
		return nil, nil, err
	}
	out, err := collectRewardVersions(rows)
	if err != nil {
		return nil, nil, err
	}
	out, err = s.attachLevels(ctx, out)
	if err != nil {
		return nil, nil, err
	}
	camps, err := s.ListRewardCampaigns(ctx, true)
	if err != nil {
		return nil, nil, err
	}
	m := make(map[int64]RewardCampaign, len(camps))
	for _, c := range camps {
		m[c.ID] = c
	}
	return out, m, nil
}

func collectRewardVersions(rows pgx.Rows) ([]RewardVersion, error) {
	defer rows.Close()
	var out []RewardVersion
	for rows.Next() {
		v, err := scanRewardVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) attachLevels(ctx context.Context, vs []RewardVersion) ([]RewardVersion, error) {
	if len(vs) == 0 {
		return vs, nil
	}
	ids := make([]int64, len(vs))
	for i, v := range vs {
		ids[i] = v.ID
	}
	levels, err := s.rewardLevelsFor(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range vs {
		vs[i].Levels = levels[vs[i].ID]
	}
	return vs, nil
}

func (s *Store) rewardLevelsFor(ctx context.Context, versionIDs []int64) (map[int64][]RewardLevel, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, version_id, level_no, threshold_ms, asset, amount, amount_cohost, label,
		        conditions, max_total, max_per_day, max_per_week, max_per_month, days_of_week, days_of_month, active_from, active_until, requires_previous
		 FROM reward_policy_levels WHERE version_id = ANY($1) ORDER BY version_id, threshold_ms`, versionIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]RewardLevel{}
	for rows.Next() {
		var l RewardLevel
		if err := rows.Scan(&l.ID, &l.VersionID, &l.LevelNo, &l.ThresholdMs, &l.Asset, &l.Amount, &l.AmountCohost, &l.Label,
			&l.Conditions, &l.MaxTotal, &l.MaxPerDay, &l.MaxPerWeek, &l.MaxPerMonth, &l.DaysOfWeek, &l.DaysOfMonth, &l.ActiveFrom, &l.ActiveUntil, &l.RequiresPrevious); err != nil {
			return nil, err
		}
		out[l.VersionID] = append(out[l.VersionID], l)
	}
	return out, rows.Err()
}

// RewardLevelCounts is how often one level has paid one person: in total
// and since the given business-calendar instants. One index-only scan
// over the earn rows; cancelled / expired rows never count.
type RewardLevelCounts struct {
	Total, Day, Week, Month int
}

// CountRewardLevelPaid answers the per-level repeat caps. day/week/month
// are the business-calendar instants the pay day, pay week and pay month
// started (cal.Start(...)) — the same clock issue()'s own MaxPerDay/Week/
// Month caps and the admin's day view use, so a level never shows one
// count in the cap and a different one in history.
func (s *Store) CountRewardLevelPaid(ctx context.Context, db DB, campaignID, userID int64, levelNo int, day, week, month time.Time) (RewardLevelCounts, error) {
	var c RewardLevelCounts
	err := db.QueryRow(ctx,
		`SELECT count(*),
		        count(*) FILTER (WHERE earned_at >= $4),
		        count(*) FILTER (WHERE earned_at >= $5),
		        count(*) FILTER (WHERE earned_at >= $6)
		 FROM reward_ledger
		 WHERE campaign_id = $1 AND user_id = $2 AND level_no = $3 AND entry_kind = 'earn'
		   AND status NOT IN ('cancelled','expired')`,
		campaignID, userID, levelNo, day, week, month).Scan(&c.Total, &c.Day, &c.Week, &c.Month)
	return c, err
}

// CountRewardPaidByModeToday counts earn rows paid today for one live mode
// (audio / video). Used by max_per_day_audio / max_per_day_video caps.
// dayStart is cal.Start(today) — same clock MaxPerDay uses.
func (s *Store) CountRewardPaidByModeToday(ctx context.Context, db DB, campaignID, userID int64, mode string, dayStart time.Time) (int, error) {
	var n int
	err := db.QueryRow(ctx,
		`SELECT count(*)
		 FROM reward_ledger
		 WHERE campaign_id = $1 AND user_id = $2 AND entry_kind = 'earn'
		   AND status NOT IN ('cancelled','expired')
		   AND mode = $3 AND earned_at >= $4`,
		campaignID, userID, mode, dayStart).Scan(&n)
	return n, err
}

// HasRewardEarnBefore reports whether the person was ever paid by this
// campaign before `at` (any period). Decides whether a period is their
// first one, for the resume-at-level rule.
func (s *Store) HasRewardEarnBefore(ctx context.Context, campaignID, userID int64, at time.Time) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM reward_ledger
		                WHERE campaign_id = $1 AND user_id = $2 AND entry_kind = 'earn'
		                  AND status NOT IN ('cancelled','expired') AND earned_at < $3)`,
		campaignID, userID, at).Scan(&ok)
	return ok, err
}

func (s *Store) InsertRewardAudit(ctx context.Context, db DB, id, actor, campaign, version int64, action string, before, after any) error {
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(after)
	if before == nil {
		b = []byte(`{}`)
	}
	if after == nil {
		a = []byte(`{}`)
	}
	_, err := db.Exec(ctx,
		`INSERT INTO reward_audit (id, actor_id, campaign_id, version_id, action, before, after) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		id, actor, campaign, version, action, b, a)
	return err
}

// ─── Thresholds ──────────────────────────────────────────────────────────────

type RewardThreshold struct {
	ID                    int64
	CampaignID            int64
	VersionID             int64
	UserID                int64
	PeriodKey             string
	ThresholdMs           int64
	LevelNo               int
	OccurrenceNo          int
	SessionKey            string
	Status                string
	ReasonCode            string
	FirstReachedAt        time.Time
	LastEvaluatedAt       time.Time
	NextEvalAt            *time.Time
	VerifiedMsAtReach     int64
	ConditionState        json.RawMessage
	LedgerID              *int64
	QualificationDeadline *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

const rewardThresholdCols = `id, campaign_id, version_id, user_id, period_key, threshold_ms, level_no, occurrence_no, session_key,
	status, reason_code, first_reached_at, last_evaluated_at, next_eval_at, verified_ms_at_reach, condition_state, ledger_id,
	qualification_deadline, created_at, updated_at`

func scanRewardThreshold(row rowScanner) (RewardThreshold, error) {
	var t RewardThreshold
	err := row.Scan(&t.ID, &t.CampaignID, &t.VersionID, &t.UserID, &t.PeriodKey, &t.ThresholdMs, &t.LevelNo, &t.OccurrenceNo, &t.SessionKey,
		&t.Status, &t.ReasonCode, &t.FirstReachedAt, &t.LastEvaluatedAt, &t.NextEvalAt, &t.VerifiedMsAtReach, &t.ConditionState, &t.LedgerID,
		&t.QualificationDeadline, &t.CreatedAt, &t.UpdatedAt)
	if noRows(err) {
		return RewardThreshold{}, ErrNotFound
	}
	return t, err
}

// InsertRewardThreshold creates the state row for a reached threshold. A
// row already present (any status) is left alone; inserted=false.
func (s *Store) InsertRewardThreshold(ctx context.Context, db DB, t RewardThreshold) (bool, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO reward_thresholds (`+rewardThresholdCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,now(),now())
		 ON CONFLICT (campaign_id, user_id, period_key, threshold_ms, version_id) DO NOTHING`,
		t.ID, t.CampaignID, t.VersionID, t.UserID, t.PeriodKey, t.ThresholdMs, t.LevelNo, t.OccurrenceNo, t.SessionKey,
		t.Status, t.ReasonCode, t.FirstReachedAt, t.LastEvaluatedAt, t.NextEvalAt, t.VerifiedMsAtReach, jsonOrEmpty(t.ConditionState), t.LedgerID,
		t.QualificationDeadline)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// PendingRewardThresholds locks and returns the unresolved rows of one
// campaign/user/period (any version) so the caller's decisions serialise.
func (s *Store) PendingRewardThresholds(ctx context.Context, db DB, campaignID, userID int64, periodKey string) ([]RewardThreshold, error) {
	rows, err := db.Query(ctx,
		`SELECT `+rewardThresholdCols+` FROM reward_thresholds
		 WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3 AND status IN ('reached','blocked','eligible')
		 ORDER BY threshold_ms FOR UPDATE`, campaignID, userID, periodKey)
	if err != nil {
		return nil, err
	}
	return collectRewardThresholds(rows)
}

// RewardThresholdsIn lists every row of one campaign/user/period (history).
func (s *Store) RewardThresholdsIn(ctx context.Context, campaignID, userID int64, periodKey string) ([]RewardThreshold, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardThresholdCols+` FROM reward_thresholds
		 WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3 ORDER BY threshold_ms, version_id`, campaignID, userID, periodKey)
	if err != nil {
		return nil, err
	}
	return collectRewardThresholds(rows)
}

func (s *Store) RewardThresholdsForUser(ctx context.Context, userID int64, from, to time.Time, limit int) ([]RewardThreshold, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardThresholdCols+` FROM reward_thresholds
		 WHERE user_id = $1 AND created_at >= $2::timestamptz AND created_at < $3::timestamptz
		 ORDER BY created_at DESC LIMIT $4`, userID, from, to, limit)
	if err != nil {
		return nil, err
	}
	return collectRewardThresholds(rows)
}

// PendingRewardUsers lists users holding unresolved thresholds whose
// re-evaluation time has come (dirty re-checks, interval waits, deadlines).
func (s *Store) PendingRewardUsers(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM reward_thresholds
		 WHERE status IN ('reached','blocked','eligible')
		   AND (next_eval_at <= $1::timestamptz OR qualification_deadline <= $1::timestamptz)
		 LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

func collectRewardThresholds(rows pgx.Rows) ([]RewardThreshold, error) {
	defer rows.Close()
	var out []RewardThreshold
	for rows.Next() {
		t, err := scanRewardThreshold(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func collectInt64s(rows pgx.Rows) ([]int64, error) {
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// TransitionRewardThreshold moves a row forward. The caller has validated
// the transition; the WHERE on the current status makes the write
// compare-and-set so two workers cannot both "win" the same step.
func (s *Store) TransitionRewardThreshold(ctx context.Context, db DB, id int64, from []string, to, reason string, nextEval *time.Time, condState json.RawMessage, ledgerID *int64, at time.Time) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE reward_thresholds
		 SET status = $3, reason_code = $4, next_eval_at = $5,
		     condition_state = CASE WHEN $6::jsonb = '{}'::jsonb THEN condition_state ELSE $6::jsonb END,
		     ledger_id = coalesce($7, ledger_id), last_evaluated_at = $8, updated_at = now()
		 WHERE id = $1 AND status = ANY($2)`,
		id, from, to, reason, nextEval, jsonOrEmpty(condState), ledgerID, at)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ─── Progress hint ───────────────────────────────────────────────────────────

type RewardProgress struct {
	CampaignID       int64
	UserID           int64
	PeriodKey        string
	VersionIDHint    int64
	SessionKey       string
	SessionStartedAt *time.Time
	NextThresholdMs  int64
	NextDueAt        *time.Time
	LastEvaluatedAt  *time.Time
	LastRewardAt     *time.Time
	TotalCount       int
	DayKey           *time.Time
	DayCount         int
	WeekKey          *time.Time
	WeekCount        int
	MonthKey         *time.Time
	MonthCount       int
	// DayAmount: amount paid on DayKey in this period (reset with DayCount).
	DayAmount int64
}

// LockRewardProgress is the per-period serialisation point used by every
// issuance path: INSERT … DO NOTHING so the canonical row exists, then
// SELECT … FOR UPDATE so exactly one transaction holds it.
func (s *Store) LockRewardProgress(ctx context.Context, db DB, campaignID, userID int64, periodKey string) (RewardProgress, error) {
	if _, err := db.Exec(ctx,
		`INSERT INTO reward_progress (campaign_id, user_id, period_key) VALUES ($1, $2, $3)
		 ON CONFLICT (campaign_id, user_id, period_key) DO NOTHING`, campaignID, userID, periodKey); err != nil {
		return RewardProgress{}, err
	}
	var p RewardProgress
	err := db.QueryRow(ctx,
		`SELECT campaign_id, user_id, period_key, version_id_hint, session_key, session_started_at, next_threshold_ms, next_due_at,
		        last_evaluated_at, last_reward_at, total_count, day_key, day_count, week_key, week_count, month_key, month_count, day_amount
		 FROM reward_progress WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3 FOR UPDATE`,
		campaignID, userID, periodKey).
		Scan(&p.CampaignID, &p.UserID, &p.PeriodKey, &p.VersionIDHint, &p.SessionKey, &p.SessionStartedAt, &p.NextThresholdMs, &p.NextDueAt,
			&p.LastEvaluatedAt, &p.LastRewardAt, &p.TotalCount, &p.DayKey, &p.DayCount, &p.WeekKey, &p.WeekCount, &p.MonthKey, &p.MonthCount, &p.DayAmount)
	return p, err
}

// SaveRewardProgressCounters writes the rolled-over / bumped counters while
// the row is held FOR UPDATE.
func (s *Store) SaveRewardProgressCounters(ctx context.Context, db DB, p RewardProgress) error {
	_, err := db.Exec(ctx,
		`UPDATE reward_progress SET last_reward_at = $4, total_count = $5, day_key = $6, day_count = $7,
		        week_key = $8, week_count = $9, month_key = $10, month_count = $11, day_amount = $12, updated_at = now()
		 WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3`,
		p.CampaignID, p.UserID, p.PeriodKey, p.LastRewardAt, p.TotalCount, p.DayKey, p.DayCount, p.WeekKey, p.WeekCount, p.MonthKey, p.MonthCount, p.DayAmount)
	return err
}

// UpsertRewardProgressHint refreshes the realtime hint (never counters) and,
// in the same statement, the display snapshot `view` (migration 00069) with
// a bumped revision. Returns the new revision (0 when view is empty).
func (s *Store) UpsertRewardProgressHint(ctx context.Context, campaignID, userID int64, periodKey string, versionHint int64, sessionKey string, sessionStart *time.Time, nextThresholdMs int64, nextDue *time.Time, at time.Time, view json.RawMessage) (int64, error) {
	var rev int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO reward_progress (campaign_id, user_id, period_key, version_id_hint, session_key, session_started_at, next_threshold_ms, next_due_at, last_evaluated_at, view, revision)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,1)
		 ON CONFLICT (campaign_id, user_id, period_key) DO UPDATE SET
		   version_id_hint = EXCLUDED.version_id_hint, session_key = EXCLUDED.session_key,
		   session_started_at = coalesce(reward_progress.session_started_at, EXCLUDED.session_started_at),
		   next_threshold_ms = EXCLUDED.next_threshold_ms, next_due_at = EXCLUDED.next_due_at,
		   last_evaluated_at = EXCLUDED.last_evaluated_at,
		   view = CASE WHEN EXCLUDED.view = '{}'::jsonb THEN reward_progress.view ELSE EXCLUDED.view END,
		   revision = CASE WHEN EXCLUDED.view = '{}'::jsonb THEN reward_progress.revision ELSE reward_progress.revision + 1 END,
		   updated_at = now()
		 RETURNING revision`,
		campaignID, userID, periodKey, versionHint, sessionKey, sessionStart, nextThresholdMs, nextDue, at, jsonOrEmpty(view)).Scan(&rev)
	return rev, err
}

// RewardProgressView is the stored display snapshot of one host in one
// campaign period: what the HUD and the admin roster show without
// re-evaluating. Freshness is judged by LastEvaluatedAt.
type RewardProgressView struct {
	CampaignID      int64
	PeriodKey       string
	Revision        int64
	LastEvaluatedAt *time.Time
	NextDueAt       *time.Time
	View            json.RawMessage
}

// RewardProgressViews reads the snapshots of one user for the given
// (campaign, period) pairs: one primary-key probe per pair, never a scan.
func (s *Store) RewardProgressViews(ctx context.Context, userID int64, campaignIDs []int64, periodKeys []string) ([]RewardProgressView, error) {
	if len(campaignIDs) == 0 || len(campaignIDs) != len(periodKeys) {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT p.campaign_id, p.period_key, p.revision, p.last_evaluated_at, p.next_due_at, p.view
		 FROM unnest($2::bigint[], $3::text[]) AS k(campaign_id, period_key)
		 JOIN reward_progress p ON p.campaign_id = k.campaign_id AND p.user_id = $1 AND p.period_key = k.period_key`,
		userID, campaignIDs, periodKeys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardProgressView
	for rows.Next() {
		var v RewardProgressView
		if err := rows.Scan(&v.CampaignID, &v.PeriodKey, &v.Revision, &v.LastEvaluatedAt, &v.NextDueAt, &v.View); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// RewardProgressViewsForUsers reads the latest snapshot per user for one
// campaign period (admin roster / search decoration). Bounded by the ids given.
func (s *Store) RewardProgressViewsForUsers(ctx context.Context, campaignID int64, periodKey string, userIDs []int64) (map[int64]RewardProgressView, error) {
	out := map[int64]RewardProgressView{}
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, campaign_id, period_key, revision, last_evaluated_at, next_due_at, view
		 FROM reward_progress WHERE campaign_id = $1 AND period_key = $2 AND user_id = ANY($3::bigint[])`,
		campaignID, periodKey, userIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var v RewardProgressView
		if err := rows.Scan(&uid, &v.CampaignID, &v.PeriodKey, &v.Revision, &v.LastEvaluatedAt, &v.NextDueAt, &v.View); err != nil {
			return nil, err
		}
		out[uid] = v
	}
	return out, rows.Err()
}

// ClearRewardDue parks every hint of a user who is no longer live.
func (s *Store) ClearRewardDue(ctx context.Context, userID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE reward_progress SET next_due_at = NULL, updated_at = now() WHERE user_id = $1 AND next_due_at IS NOT NULL`, userID)
	return err
}

// DueRewardUsers is the durable sweep: users whose projected next threshold
// has passed. The partial index makes this an index-only range scan.
func (s *Store) DueRewardUsers(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM reward_progress WHERE next_due_at <= $1::timestamptz LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

// LiveUsersWithoutRewardHint finds open segments (read-only on live_time_open)
// that no progress row is tracking yet: a lost realtime hint.
func (s *Store) LiveUsersWithoutRewardHint(ctx context.Context, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT o.user_id FROM live_time_open o
		 WHERE NOT EXISTS (SELECT 1 FROM reward_progress p WHERE p.user_id = o.user_id AND p.next_due_at IS NOT NULL)
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

func (s *Store) RewardProgressForUser(ctx context.Context, userID int64) ([]RewardProgress, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT campaign_id, user_id, period_key, version_id_hint, session_key, session_started_at, next_threshold_ms, next_due_at,
		        last_evaluated_at, last_reward_at, total_count, day_key, day_count, week_key, week_count, month_key, month_count, day_amount
		 FROM reward_progress WHERE user_id = $1 ORDER BY updated_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardProgress
	for rows.Next() {
		var p RewardProgress
		if err := rows.Scan(&p.CampaignID, &p.UserID, &p.PeriodKey, &p.VersionIDHint, &p.SessionKey, &p.SessionStartedAt, &p.NextThresholdMs, &p.NextDueAt,
			&p.LastEvaluatedAt, &p.LastRewardAt, &p.TotalCount, &p.DayKey, &p.DayCount, &p.WeekKey, &p.WeekCount, &p.MonthKey, &p.MonthCount, &p.DayAmount); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// RecentRewardProgressUsers: candidates for the reconciler.
func (s *Store) RecentRewardProgressUsers(ctx context.Context, since time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM reward_progress WHERE updated_at >= $1::timestamptz LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

// DeleteRewardProgress drops the hint rows (rebuild). Safe by construction.
func (s *Store) DeleteRewardProgress(ctx context.Context, userID int64) error {
	if userID == 0 {
		_, err := s.pool.Exec(ctx, `DELETE FROM reward_progress`)
		return err
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM reward_progress WHERE user_id = $1`, userID)
	return err
}

// ─── Ledger ──────────────────────────────────────────────────────────────────

type RewardLedgerRow struct {
	ID                 int64
	EntryKind          string
	CampaignID         int64
	VersionID          int64
	UserID             int64
	ThresholdID        *int64
	PeriodKind         string
	PeriodKey          string
	PeriodStart        *time.Time
	PeriodEnd          *time.Time
	RewardDay          time.Time
	SessionKey         string
	LevelNo            int
	OccurrenceNo       int
	Role               int16
	Mode               string
	RequiredMs         int64
	VerifiedMs         int64
	Asset              string
	Amount             int64
	Delivery           string
	Status             string
	IdemKey            string
	Evidence           json.RawMessage
	ConditionsSnapshot json.RawMessage
	Source             string
	EvaluatedAt        time.Time
	ThresholdReachedAt time.Time
	EarnedAt           time.Time
	IssuedAt           *time.Time
	WalletEntryRef     *string
	BalanceBefore      *int64
	BalanceAfter       *int64
	ClaimableFrom      *time.Time
	ClaimableUntil     *time.Time
	ClaimedAt          *time.Time
	ClaimID            *int64
	ReversalOf         *int64
	ActorID            *int64
	Note               string
	CreatedAt          time.Time
}

const rewardLedgerCols = `id, entry_kind, campaign_id, version_id, user_id, threshold_id, period_kind, period_key, period_start, period_end,
	reward_day, session_key, level_no, occurrence_no, role, mode, required_ms, verified_ms, asset, amount, delivery, status, idem_key,
	evidence, conditions_snapshot, source, evaluated_at, threshold_reached_at, earned_at, issued_at, wallet_entry_ref, balance_before,
	balance_after, claimable_from, claimable_until, claimed_at, claim_id, reversal_of, actor_id, note, created_at`

func scanRewardLedger(row rowScanner) (RewardLedgerRow, error) {
	var r RewardLedgerRow
	err := row.Scan(&r.ID, &r.EntryKind, &r.CampaignID, &r.VersionID, &r.UserID, &r.ThresholdID, &r.PeriodKind, &r.PeriodKey, &r.PeriodStart, &r.PeriodEnd,
		&r.RewardDay, &r.SessionKey, &r.LevelNo, &r.OccurrenceNo, &r.Role, &r.Mode, &r.RequiredMs, &r.VerifiedMs, &r.Asset, &r.Amount, &r.Delivery, &r.Status, &r.IdemKey,
		&r.Evidence, &r.ConditionsSnapshot, &r.Source, &r.EvaluatedAt, &r.ThresholdReachedAt, &r.EarnedAt, &r.IssuedAt, &r.WalletEntryRef, &r.BalanceBefore,
		&r.BalanceAfter, &r.ClaimableFrom, &r.ClaimableUntil, &r.ClaimedAt, &r.ClaimID, &r.ReversalOf, &r.ActorID, &r.Note, &r.CreatedAt)
	if noRows(err) {
		return RewardLedgerRow{}, ErrNotFound
	}
	return r, err
}

// InsertRewardLedger appends an obligation. idem_key UNIQUE is the payment
// identity: a conflict returns inserted=false plus the existing row.
func (s *Store) InsertRewardLedger(ctx context.Context, db DB, r RewardLedgerRow) (bool, RewardLedgerRow, error) {
	tag, err := db.Exec(ctx,
		`INSERT INTO reward_ledger (`+rewardLedgerCols+`)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36,$37,$38,$39,$40,now())
		 ON CONFLICT (idem_key) DO NOTHING`,
		r.ID, r.EntryKind, r.CampaignID, r.VersionID, r.UserID, r.ThresholdID, r.PeriodKind, r.PeriodKey, r.PeriodStart, r.PeriodEnd,
		r.RewardDay, r.SessionKey, r.LevelNo, r.OccurrenceNo, r.Role, r.Mode, r.RequiredMs, r.VerifiedMs, r.Asset, r.Amount, r.Delivery, r.Status, r.IdemKey,
		jsonOrEmpty(r.Evidence), jsonOrEmpty(r.ConditionsSnapshot), r.Source, r.EvaluatedAt, r.ThresholdReachedAt, r.EarnedAt, r.IssuedAt, r.WalletEntryRef, r.BalanceBefore,
		r.BalanceAfter, r.ClaimableFrom, r.ClaimableUntil, r.ClaimedAt, r.ClaimID, r.ReversalOf, r.ActorID, r.Note)
	if err != nil {
		return false, RewardLedgerRow{}, err
	}
	if tag.RowsAffected() == 1 {
		return true, r, nil
	}
	existing, err := scanRewardLedger(db.QueryRow(ctx, `SELECT `+rewardLedgerCols+` FROM reward_ledger WHERE idem_key = $1`, r.IdemKey))
	return false, existing, err
}

// MarkRewardIssued records the wallet effect (status earned → issued).
func (s *Store) MarkRewardIssued(ctx context.Context, db DB, id int64, ref string, before, after int64, at time.Time) (bool, error) {
	tag, err := db.Exec(ctx,
		`UPDATE reward_ledger SET status = 'issued', issued_at = $2, wallet_entry_ref = $3, balance_before = $4, balance_after = $5
		 WHERE id = $1 AND status = 'earned'`, id, at, ref, before, after)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) MarkRewardClaimable(ctx context.Context, db DB, id int64, from, until *time.Time) error {
	_, err := db.Exec(ctx,
		`UPDATE reward_ledger SET status = 'claimable', claimable_from = $2, claimable_until = $3 WHERE id = $1 AND status = 'earned'`,
		id, from, until)
	return err
}

func (s *Store) SetRewardLedgerStatus(ctx context.Context, db DB, id int64, from []string, to string) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE reward_ledger SET status = $3 WHERE id = $1 AND status = ANY($2)`, id, from, to)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ConsumedMaxThreshold is the highest threshold already paid (or owed) in
// this period across every version: an earn row that is not cancelled or
// expired, plus thresholds expired as REACH_PRIOR_DAY (day-cap rollover
// skips — they must not remint and auto-pay at midnight). Manual rows never count.
func (s *Store) ConsumedMaxThreshold(ctx context.Context, db DB, campaignID, userID int64, periodKey string) (int64, error) {
	var ms int64
	err := db.QueryRow(ctx,
		`SELECT coalesce(max(ms), 0) FROM (
		    SELECT required_ms AS ms FROM reward_ledger
		     WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3 AND entry_kind = 'earn'
		       AND status NOT IN ('cancelled','expired')
		    UNION ALL
		    SELECT threshold_ms AS ms FROM reward_thresholds
		     WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3
		       AND status = 'expired' AND reason_code = 'REACH_PRIOR_DAY'
		 ) t`, campaignID, userID, periodKey).Scan(&ms)
	return ms, err
}

func (s *Store) RewardLedgerByID(ctx context.Context, id int64) (RewardLedgerRow, error) {
	return scanRewardLedger(s.pool.QueryRow(ctx, `SELECT `+rewardLedgerCols+` FROM reward_ledger WHERE id = $1`, id))
}

func (s *Store) RewardLedgerByIDTx(ctx context.Context, db DB, id int64) (RewardLedgerRow, error) {
	return scanRewardLedger(db.QueryRow(ctx, `SELECT `+rewardLedgerCols+` FROM reward_ledger WHERE id = $1 FOR UPDATE`, id))
}

// RewardLedgerFilter is a keyset page over the ledger, newest first.
type RewardLedgerFilter struct {
	UserID     int64
	CampaignID int64
	Asset      string
	Status     string
	Source     string
	EntryKind  string
	From, To   time.Time // earned_at window (zero = open)
	BeforeAt   time.Time // keyset cursor
	BeforeID   int64
	Limit      int
}

func (s *Store) RewardLedgerPage(ctx context.Context, f RewardLedgerFilter) ([]RewardLedgerRow, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	var before *time.Time
	if !f.BeforeAt.IsZero() {
		before = &f.BeforeAt
	}
	var from, to *time.Time
	if !f.From.IsZero() {
		from = &f.From
	}
	if !f.To.IsZero() {
		to = &f.To
	}
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardLedgerCols+` FROM reward_ledger
		 WHERE ($1::bigint = 0 OR user_id = $1::bigint)
		   AND ($2::bigint = 0 OR campaign_id = $2::bigint)
		   AND ($3::text = '' OR asset = $3::text)
		   AND ($4::text = '' OR status = $4::text)
		   AND ($5::text = '' OR source = $5::text)
		   AND ($6::text = '' OR entry_kind = $6::text)
		   AND ($7::timestamptz IS NULL OR earned_at >= $7::timestamptz)
		   AND ($8::timestamptz IS NULL OR earned_at < $8::timestamptz)
		   AND ($9::timestamptz IS NULL OR (earned_at, id) < ($9::timestamptz, $10::bigint))
		 ORDER BY earned_at DESC, id DESC LIMIT $11`,
		f.UserID, f.CampaignID, f.Asset, f.Status, f.Source, f.EntryKind, from, to, before, f.BeforeID, f.Limit)
	if err != nil {
		return nil, err
	}
	return collectRewardLedger(rows)
}

type RewardTotals struct {
	Asset    string
	Earned   int64
	Issued   int64
	Claimed  int64
	Reversed int64
	Count    int
}

// RewardLedgerTotals sums a filter (for the Payouts totals bar).
func (s *Store) RewardLedgerTotals(ctx context.Context, f RewardLedgerFilter) ([]RewardTotals, error) {
	var from, to *time.Time
	if !f.From.IsZero() {
		from = &f.From
	}
	if !f.To.IsZero() {
		to = &f.To
	}
	rows, err := s.pool.Query(ctx,
		`SELECT asset,
		        coalesce(sum(CASE WHEN entry_kind <> 'reversal' THEN amount END), 0),
		        coalesce(sum(CASE WHEN status IN ('issued','claimed') AND entry_kind <> 'reversal' THEN amount END), 0),
		        coalesce(sum(CASE WHEN status = 'claimed' THEN amount END), 0),
		        coalesce(-sum(CASE WHEN entry_kind = 'reversal' THEN amount END), 0),
		        count(*)
		 FROM reward_ledger
		 WHERE ($1::bigint = 0 OR user_id = $1::bigint)
		   AND ($2::bigint = 0 OR campaign_id = $2::bigint)
		   AND ($3::text = '' OR asset = $3::text)
		   AND ($4::text = '' OR status = $4::text)
		   AND ($5::text = '' OR source = $5::text)
		   AND ($6::text = '' OR entry_kind = $6::text)
		   AND ($7::timestamptz IS NULL OR earned_at >= $7::timestamptz)
		   AND ($8::timestamptz IS NULL OR earned_at < $8::timestamptz)
		 GROUP BY asset ORDER BY asset`,
		f.UserID, f.CampaignID, f.Asset, f.Status, f.Source, f.EntryKind, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardTotals
	for rows.Next() {
		var t RewardTotals
		if err := rows.Scan(&t.Asset, &t.Earned, &t.Issued, &t.Claimed, &t.Reversed, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RewardLedgerInPeriod lists earn rows of one campaign/user/period (reconciler).
func (s *Store) RewardLedgerInPeriod(ctx context.Context, campaignID, userID int64, periodKey string) ([]RewardLedgerRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardLedgerCols+` FROM reward_ledger
		 WHERE campaign_id = $1 AND user_id = $2 AND period_key = $3 AND entry_kind = 'earn' ORDER BY required_ms`,
		campaignID, userID, periodKey)
	if err != nil {
		return nil, err
	}
	return collectRewardLedger(rows)
}

// UndeliveredRewards: direct rewards earned but with no wallet effect yet.
func (s *Store) UndeliveredRewards(ctx context.Context, olderThan time.Time, limit int) ([]RewardLedgerRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardLedgerCols+` FROM reward_ledger
		 WHERE status = 'earned' AND delivery = 'direct' AND earned_at < $1::timestamptz
		 ORDER BY earned_at LIMIT $2`, olderThan, limit)
	if err != nil {
		return nil, err
	}
	return collectRewardLedger(rows)
}

// ExpiredClaimables: claim windows that passed.
func (s *Store) ExpiredClaimables(ctx context.Context, now time.Time, limit int) ([]RewardLedgerRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardLedgerCols+` FROM reward_ledger
		 WHERE status = 'claimable' AND claimable_until IS NOT NULL AND claimable_until < $1::timestamptz
		 ORDER BY claimable_until LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	return collectRewardLedger(rows)
}

// ClaimableRewards locks a user's claimable rows of one asset inside the window.
func (s *Store) ClaimableRewards(ctx context.Context, db DB, userID int64, asset string, now time.Time) ([]RewardLedgerRow, error) {
	rows, err := db.Query(ctx,
		`SELECT `+rewardLedgerCols+` FROM reward_ledger
		 WHERE user_id = $1 AND asset = $2 AND status = 'claimable'
		   AND (claimable_from IS NULL OR claimable_from <= $3::timestamptz)
		   AND (claimable_until IS NULL OR claimable_until > $3::timestamptz)
		 ORDER BY earned_at FOR UPDATE`, userID, asset, now)
	if err != nil {
		return nil, err
	}
	return collectRewardLedger(rows)
}

// ClaimRewards flips the locked rows to claimed; the count must match.
func (s *Store) ClaimRewards(ctx context.Context, db DB, ids []int64, claimID int64, at time.Time) (int64, error) {
	tag, err := db.Exec(ctx,
		`UPDATE reward_ledger SET status = 'claimed', claimed_at = $2, claim_id = $3 WHERE id = ANY($1) AND status = 'claimable'`,
		ids, at, claimID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) InsertRewardClaim(ctx context.Context, db DB, id, userID int64, idem, asset string, amount int64, ledgerIDs []int64, ref string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_claims (id, user_id, idem_key, asset, amount, ledger_ids, wallet_entry_ref) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		id, userID, idem, asset, amount, ledgerIDs, ref)
	return err
}

// ReversalCount counts reversal rows pointing at a ledger row.
func (s *Store) ReversalCount(ctx context.Context, db DB, ledgerID int64) (int, error) {
	var n int
	err := db.QueryRow(ctx, `SELECT count(*) FROM reward_ledger WHERE reversal_of = $1`, ledgerID).Scan(&n)
	return n, err
}

type RewardClaim struct {
	ID        int64
	UserID    int64
	IdemKey   string
	Asset     string
	Amount    int64
	LedgerIDs []int64
	Ref       string
	CreatedAt time.Time
}

// RewardClaimByIdem returns a prior claim with this idempotency key.
func (s *Store) RewardClaimByIdem(ctx context.Context, userID int64, idem string) (RewardClaim, bool, error) {
	var c RewardClaim
	err := s.pool.QueryRow(ctx,
		`SELECT id, user_id, idem_key, asset, amount, ledger_ids, wallet_entry_ref, created_at FROM reward_claims WHERE user_id = $1 AND idem_key = $2`,
		userID, idem).Scan(&c.ID, &c.UserID, &c.IdemKey, &c.Asset, &c.Amount, &c.LedgerIDs, &c.Ref, &c.CreatedAt)
	if noRows(err) {
		return RewardClaim{}, false, nil
	}
	return c, err == nil, err
}

func (s *Store) RewardClaimsToday(ctx context.Context, db DB, userID int64, from, to time.Time) (int, error) {
	var n int
	err := db.QueryRow(ctx,
		`SELECT count(*) FROM reward_claims WHERE user_id = $1 AND created_at >= $2::timestamptz AND created_at < $3::timestamptz`,
		userID, from, to).Scan(&n)
	return n, err
}

// WalletEntryExists checks the wallet side of an issued reward.
func (s *Store) WalletEntryExists(ctx context.Context, ref string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM wallet_entries WHERE ref = $1)`, ref).Scan(&ok)
	return ok, err
}

func collectRewardLedger(rows pgx.Rows) ([]RewardLedgerRow, error) {
	defer rows.Close()
	var out []RewardLedgerRow
	for rows.Next() {
		r, err := scanRewardLedger(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ─── Projections ─────────────────────────────────────────────────────────────

type RewardDailyDelta struct {
	Earned, Issued, Claimable, Claimed, Reversed int64
	Count                                        int
}

func (s *Store) BumpRewardDaily(ctx context.Context, db DB, userID int64, day time.Time, asset string, d RewardDailyDelta) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_daily (user_id, day, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		 ON CONFLICT (user_id, day, asset) DO UPDATE SET
		   earned_amt = reward_daily.earned_amt + EXCLUDED.earned_amt,
		   issued_amt = reward_daily.issued_amt + EXCLUDED.issued_amt,
		   claimable_amt = reward_daily.claimable_amt + EXCLUDED.claimable_amt,
		   claimed_amt = reward_daily.claimed_amt + EXCLUDED.claimed_amt,
		   reversed_amt = reward_daily.reversed_amt + EXCLUDED.reversed_amt,
		   count = reward_daily.count + EXCLUDED.count, updated_at = now()`,
		userID, day, asset, d.Earned, d.Issued, d.Claimable, d.Claimed, d.Reversed, d.Count)
	return err
}

func (s *Store) BumpRewardPlatformDaily(ctx context.Context, db DB, day time.Time, campaignID int64, asset string, d RewardDailyDelta, reached, blocked int) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_platform_daily (day, campaign_id, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count, thresholds_reached, blocked_count)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		 ON CONFLICT (day, campaign_id, asset) DO UPDATE SET
		   earned_amt = reward_platform_daily.earned_amt + EXCLUDED.earned_amt,
		   issued_amt = reward_platform_daily.issued_amt + EXCLUDED.issued_amt,
		   claimable_amt = reward_platform_daily.claimable_amt + EXCLUDED.claimable_amt,
		   claimed_amt = reward_platform_daily.claimed_amt + EXCLUDED.claimed_amt,
		   reversed_amt = reward_platform_daily.reversed_amt + EXCLUDED.reversed_amt,
		   count = reward_platform_daily.count + EXCLUDED.count,
		   thresholds_reached = reward_platform_daily.thresholds_reached + EXCLUDED.thresholds_reached,
		   blocked_count = reward_platform_daily.blocked_count + EXCLUDED.blocked_count, updated_at = now()`,
		day, campaignID, asset, d.Earned, d.Issued, d.Claimable, d.Claimed, d.Reversed, d.Count, reached, blocked)
	return err
}

type RewardDailyRow struct {
	UserID                                       int64
	Day                                          time.Time
	Asset                                        string
	Earned, Issued, Claimable, Claimed, Reversed int64
	Count                                        int
}

func (s *Store) RewardDailyBetween(ctx context.Context, userID int64, from, to time.Time) ([]RewardDailyRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, day, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count
		 FROM reward_daily WHERE user_id = $1 AND day >= $2 AND day <= $3 ORDER BY day DESC, asset`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardDailyRow
	for rows.Next() {
		var r RewardDailyRow
		if err := rows.Scan(&r.UserID, &r.Day, &r.Asset, &r.Earned, &r.Issued, &r.Claimable, &r.Claimed, &r.Reversed, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RewardPlatformDailyRow struct {
	Day                                          time.Time
	CampaignID                                   int64
	Asset                                        string
	Earned, Issued, Claimable, Claimed, Reversed int64
	Count, Users, Reached, Blocked               int
}

func (s *Store) RewardPlatformDailyBetween(ctx context.Context, from, to time.Time, campaignID int64) ([]RewardPlatformDailyRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT day, campaign_id, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count, users, thresholds_reached, blocked_count
		 FROM reward_platform_daily WHERE day >= $1 AND day <= $2 AND ($3::bigint = 0 OR campaign_id = $3::bigint)
		 ORDER BY day DESC, campaign_id, asset`, from, to, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardPlatformDailyRow
	for rows.Next() {
		var r RewardPlatformDailyRow
		if err := rows.Scan(&r.Day, &r.CampaignID, &r.Asset, &r.Earned, &r.Issued, &r.Claimable, &r.Claimed, &r.Reversed, &r.Count, &r.Users, &r.Reached, &r.Blocked); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RebuildRewardProjections re-derives both projections from the ledger in
// one transaction: DELETE, then INSERT … GROUP BY. Threshold counters on
// the platform table come from reward_thresholds.
func (s *Store) RebuildRewardProjections(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	stmts := []string{
		`DELETE FROM reward_daily`,
		`INSERT INTO reward_daily (user_id, day, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count)
		 SELECT user_id, reward_day, asset,
		        coalesce(sum(CASE WHEN entry_kind <> 'reversal' AND status <> 'cancelled' THEN amount END), 0),
		        coalesce(sum(CASE WHEN entry_kind <> 'reversal' AND status IN ('issued','claimed') THEN amount END), 0),
		        coalesce(sum(CASE WHEN status = 'claimable' THEN amount END), 0),
		        coalesce(sum(CASE WHEN status = 'claimed' THEN amount END), 0),
		        coalesce(-sum(CASE WHEN entry_kind = 'reversal' THEN amount END), 0),
		        count(*) FILTER (WHERE entry_kind <> 'reversal')
		 FROM reward_ledger GROUP BY user_id, reward_day, asset`,
		`DELETE FROM reward_platform_daily`,
		`INSERT INTO reward_platform_daily (day, campaign_id, asset, earned_amt, issued_amt, claimable_amt, claimed_amt, reversed_amt, count, users)
		 SELECT reward_day, campaign_id, asset,
		        coalesce(sum(CASE WHEN entry_kind <> 'reversal' AND status <> 'cancelled' THEN amount END), 0),
		        coalesce(sum(CASE WHEN entry_kind <> 'reversal' AND status IN ('issued','claimed') THEN amount END), 0),
		        coalesce(sum(CASE WHEN status = 'claimable' THEN amount END), 0),
		        coalesce(sum(CASE WHEN status = 'claimed' THEN amount END), 0),
		        coalesce(-sum(CASE WHEN entry_kind = 'reversal' THEN amount END), 0),
		        count(*) FILTER (WHERE entry_kind <> 'reversal'),
		        count(DISTINCT user_id)
		 FROM reward_ledger GROUP BY reward_day, campaign_id, asset`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ─── Gift metrics cache ──────────────────────────────────────────────────────

// BumpRewardGiftMetrics runs inside the gift transaction: three short
// statements, no evaluation, no wallet. day is the business-calendar label.
// diamonds is what the receiver was credited (their share of the gift):
// the gift-level ladder measures it, because it is the number the host sees.
func BumpRewardGiftMetrics(ctx context.Context, db DB, senderID, receiverID, coins, diamonds int64, day time.Time) error {
	if _, err := db.Exec(ctx,
		`INSERT INTO reward_user_metrics (user_id, day, received_coins, received_diamonds, received_count) VALUES ($1, $2, $3, $4, 1)
		 ON CONFLICT (user_id, day) DO UPDATE SET received_coins = reward_user_metrics.received_coins + EXCLUDED.received_coins,
		   received_diamonds = reward_user_metrics.received_diamonds + EXCLUDED.received_diamonds,
		   received_count = reward_user_metrics.received_count + 1, updated_at = now()`, receiverID, day, coins, diamonds); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO reward_user_metrics (user_id, day, sent_coins, sent_count) VALUES ($1, $2, $3, 1)
		 ON CONFLICT (user_id, day) DO UPDATE SET sent_coins = reward_user_metrics.sent_coins + EXCLUDED.sent_coins,
		   sent_count = reward_user_metrics.sent_count + 1, updated_at = now()`, senderID, day, coins); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO reward_gifter_days (user_id, day, peer_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, receiverID, day, senderID); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO reward_recipient_days (user_id, day, peer_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, senderID, day, receiverID)
	return err
}

// Dirty bits a gift can raise; mirrors rewards.DirtyGiftsReceived /
// DirtyGiftsSent (asserted equal by the rewards tests). Everything else in
// the mask (role, policy, time) does not come from a gift.
const (
	RewardDirtyGiftsReceived = 1 << 0
	RewardDirtyGiftsSent     = 1 << 1
	// RewardDirtyRole mirrors rewards.DirtyRole: raised when an account
	// gains, loses or changes a role, so cached campaign progress (the live
	// HUD message) re-evaluates instead of waiting out the stale window.
	RewardDirtyRole = 1 << 2
	// RewardDirtyFace mirrors rewards.DirtyFace: raised when a face identity
	// is approved so a FACE_VERIFIED rule is re-judged promptly.
	RewardDirtyFace = 1 << 5
	// RewardDirtyPurchase mirrors rewards.DirtyPurchase: raised when the
	// account buys coins (system recharge or seller receive) so a
	// PURCHASED_COINS rule is re-judged promptly.
	RewardDirtyPurchase = 1 << 6
)

// RewardDirtyParties splits a gift's dirty mask between its two parties:
// the receiver is woken for received-gift bits, the sender for sent-gift
// bits. A party whose share is zero is not written at all, so a gift to a
// live host costs one marker row, not two.
func RewardDirtyParties(receiverID, senderID int64, mask int) map[int64]int {
	out := make(map[int64]int, 2)
	if m := mask & RewardDirtyGiftsReceived; m != 0 && receiverID != 0 {
		out[receiverID] = m
	}
	if m := mask & RewardDirtyGiftsSent; m != 0 && senderID != 0 {
		out[senderID] |= m
	}
	return out
}

// MarkRewardDirty coalesces condition changes per user: the mask ORs in,
// the due time only ever moves earlier.
func MarkRewardDirty(ctx context.Context, db DB, userID int64, mask int, debounce time.Duration) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_dirty (user_id, mask, first_dirty_at, next_eval_at) VALUES ($1, $2, now(), now() + $3::interval)
		 ON CONFLICT (user_id) DO UPDATE SET mask = reward_dirty.mask | EXCLUDED.mask,
		   next_eval_at = LEAST(reward_dirty.next_eval_at, EXCLUDED.next_eval_at), updated_at = now()`,
		userID, mask, debounce)
	return err
}

// RewardRoleDebounce coalesces role-change dirty marks. The exact window is
// not critical — next_eval_at only ever moves earlier — so the store-level
// membership hooks use this fixed value rather than reading settings;
// it matches the reward.dirty_debounce_ms default.
const RewardRoleDebounce = 2 * time.Second

type RewardDirty struct {
	UserID       int64
	Mask         int
	FirstDirtyAt time.Time
	NextEvalAt   time.Time
	Attempts     int
}

// ClaimRewardDirty takes due rows (SKIP LOCKED) and deletes them: a failed
// evaluation re-marks the user with backoff.
func (s *Store) ClaimRewardDirty(ctx context.Context, now time.Time, limit int) ([]RewardDirty, error) {
	rows, err := s.pool.Query(ctx,
		`DELETE FROM reward_dirty WHERE user_id IN (
		    SELECT user_id FROM reward_dirty WHERE next_eval_at <= $1::timestamptz ORDER BY next_eval_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		 RETURNING user_id, mask, first_dirty_at, next_eval_at, attempts`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardDirty
	for rows.Next() {
		var d RewardDirty
		if err := rows.Scan(&d.UserID, &d.Mask, &d.FirstDirtyAt, &d.NextEvalAt, &d.Attempts); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) RequeueRewardDirty(ctx context.Context, d RewardDirty, retryIn time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_dirty (user_id, mask, first_dirty_at, next_eval_at, attempts) VALUES ($1, $2, $3, now() + $4::interval, $5)
		 ON CONFLICT (user_id) DO UPDATE SET mask = reward_dirty.mask | EXCLUDED.mask,
		   next_eval_at = LEAST(reward_dirty.next_eval_at, EXCLUDED.next_eval_at), attempts = EXCLUDED.attempts, updated_at = now()`,
		d.UserID, d.Mask, d.FirstDirtyAt, retryIn, d.Attempts+1)
	return err
}

func (s *Store) RewardDirtyBacklog(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reward_dirty`).Scan(&n)
	return n, err
}

type RewardMetricsRow struct {
	Day                                                   time.Time
	ReceivedCoins, ReceivedDiamonds, SentCoins            int64
	ReceivedCount, SentCount, UniqueGifters, UniqueRecips int
}

// RewardMetricsBetween reads the daily cache plus distinct-peer counts per day.
func (s *Store) RewardMetricsBetween(ctx context.Context, userID int64, from, to time.Time) ([]RewardMetricsRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT m.day, m.received_coins, m.received_diamonds, m.received_count, m.sent_coins, m.sent_count,
		        (SELECT count(*) FROM reward_gifter_days g WHERE g.user_id = m.user_id AND g.day = m.day),
		        (SELECT count(*) FROM reward_recipient_days r WHERE r.user_id = m.user_id AND r.day = m.day)
		 FROM reward_user_metrics m WHERE m.user_id = $1 AND m.day >= $2 AND m.day <= $3 ORDER BY m.day`, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardMetricsRow
	for rows.Next() {
		var r RewardMetricsRow
		if err := rows.Scan(&r.Day, &r.ReceivedCoins, &r.ReceivedDiamonds, &r.ReceivedCount, &r.SentCoins, &r.SentCount, &r.UniqueGifters, &r.UniqueRecips); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RewardDiamondsRolling sums the diamonds credited to one receiver over an
// arbitrary window, straight from the gift ledger (indexed on receiver_id +
// created_at). Exact per-gift rounding — used for windows the daily cache
// cannot answer (non-aligned bounds, or days before received_diamonds
// existed, see reward.ladder_diamonds_since).
func (s *Store) RewardDiamondsRolling(ctx context.Context, userID int64, since, until time.Time) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(receiver_diamonds), 0) FROM live_gifts
		 WHERE receiver_id = $1 AND created_at >= $2::timestamptz AND created_at < $3::timestamptz`, userID, since, until).Scan(&n)
	return n, err
}

// UsersCreatedAt reads signup instants for a page of people in one batch —
// the per-host cycle anchor. Missing ids are simply absent.
func (s *Store) UsersCreatedAt(ctx context.Context, ids []int64) (map[int64]time.Time, error) {
	out := make(map[int64]time.Time, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, created_at FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var t time.Time
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

// RewardUniquePeers counts distinct gifters / recipients over a day range
// (never a sum of daily uniques).
func (s *Store) RewardUniquePeers(ctx context.Context, userID int64, from, to time.Time, received bool) (int, error) {
	table := "reward_gifter_days"
	if !received {
		table = "reward_recipient_days"
	}
	var n int
	err := s.pool.QueryRow(ctx,
		`SELECT count(DISTINCT peer_id) FROM `+table+` WHERE user_id = $1 AND day >= $2 AND day <= $3`, userID, from, to).Scan(&n)
	return n, err
}

type RewardGiftWindow struct {
	Coins, Count, UniquePeers int64
}

// RewardGiftsRolling answers an arbitrary time window from the raw gift
// ledger (indexed on receiver/sender + created_at).
func (s *Store) RewardGiftsRolling(ctx context.Context, userID int64, since, until time.Time, received bool) (RewardGiftWindow, error) {
	col, peer := "receiver_id", "sender_id"
	if !received {
		col, peer = "sender_id", "receiver_id"
	}
	var w RewardGiftWindow
	err := s.pool.QueryRow(ctx,
		`SELECT coalesce(sum(total_coins), 0), count(*), count(DISTINCT `+peer+`) FROM live_gifts
		 WHERE `+col+` = $1 AND created_at >= $2::timestamptz AND created_at < $3::timestamptz`, userID, since, until).
		Scan(&w.Coins, &w.Count, &w.UniquePeers)
	return w, err
}

// ─── Repair queue / outbox / findings / cursors / failed events ─────────────

type RewardRepair struct {
	ID          int64
	Kind        string
	UserID      int64
	CampaignID  int64
	PeriodKey   string
	ThresholdMs int64
	FindingID   *int64
	Attempts    int
}

func (s *Store) EnqueueRewardRepair(ctx context.Context, r RewardRepair) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_repair_queue (id, kind, user_id, campaign_id, period_key, threshold_ms, finding_id)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`,
		r.ID, r.Kind, r.UserID, r.CampaignID, r.PeriodKey, r.ThresholdMs, r.FindingID)
	return err
}

func (s *Store) ClaimRewardRepairs(ctx context.Context, now time.Time, limit int) ([]RewardRepair, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, kind, user_id, campaign_id, period_key, threshold_ms, finding_id, attempts FROM reward_repair_queue
		 WHERE state = 'pending' AND next_at <= $1::timestamptz ORDER BY next_at LIMIT $2 FOR UPDATE SKIP LOCKED`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardRepair
	for rows.Next() {
		var r RewardRepair
		if err := rows.Scan(&r.ID, &r.Kind, &r.UserID, &r.CampaignID, &r.PeriodKey, &r.ThresholdMs, &r.FindingID, &r.Attempts); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) FinishRewardRepair(ctx context.Context, id int64, ok bool, errText string, retryIn time.Duration) error {
	if ok {
		_, err := s.pool.Exec(ctx, `UPDATE reward_repair_queue SET state = 'done', last_error = '' WHERE id = $1`, id)
		return err
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE reward_repair_queue SET attempts = attempts + 1, last_error = $2,
		        state = CASE WHEN attempts + 1 >= 10 THEN 'failed' ELSE 'pending' END,
		        next_at = now() + $3::interval WHERE id = $1`, id, errText, retryIn)
	return err
}

func (s *Store) RewardRepairBacklog(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reward_repair_queue WHERE state = 'pending'`).Scan(&n)
	return n, err
}

type RewardOutbox struct {
	ID       int64
	LedgerID int64
	Channel  string
	Attempts int
}

func (s *Store) InsertRewardOutbox(ctx context.Context, db DB, id, ledgerID int64, channel string) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_outbox (id, ledger_id, channel) VALUES ($1, $2, $3) ON CONFLICT (ledger_id, channel) DO NOTHING`,
		id, ledgerID, channel)
	return err
}

func (s *Store) ClaimRewardOutbox(ctx context.Context, now time.Time, limit int) ([]RewardOutbox, error) {
	rows, err := s.pool.Query(ctx,
		`UPDATE reward_outbox SET state = 'processing', attempts = attempts + 1 WHERE id IN (
		    SELECT id FROM reward_outbox WHERE state IN ('pending','failed') AND attempts < 8 AND next_attempt_at <= $1::timestamptz
		    ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED)
		 RETURNING id, ledger_id, channel, attempts`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardOutbox
	for rows.Next() {
		var o RewardOutbox
		if err := rows.Scan(&o.ID, &o.LedgerID, &o.Channel, &o.Attempts); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) FinishRewardOutbox(ctx context.Context, id int64, ok bool, errText string, retryIn time.Duration) error {
	if ok {
		_, err := s.pool.Exec(ctx, `UPDATE reward_outbox SET state = 'sent', sent_at = now(), last_error = '' WHERE id = $1`, id)
		return err
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE reward_outbox SET state = 'failed', last_error = $2, next_attempt_at = now() + $3::interval WHERE id = $1`, id, errText, retryIn)
	return err
}

// StuckRewardOutbox: failed for good (attempts exhausted).
func (s *Store) StuckRewardOutbox(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM reward_outbox WHERE state = 'failed' AND attempts >= 8`).Scan(&n)
	return n, err
}

type RewardFinding struct {
	ID             int64
	Kind           string
	Severity       int16
	UserID         int64
	CampaignID     int64
	PeriodKey      string
	ThresholdMs    int64
	LedgerID       *int64
	Detail         json.RawMessage
	FoundAt        time.Time
	RepairedAt     *time.Time
	RepairAttempts int
	NextRetryAt    *time.Time
	ResolvedAt     *time.Time
	ResolvedBy     *int64
}

// InsertRewardFinding appends a finding; an identical OPEN one is left
// alone (inserted=false) so a recurring check does not spam, while history
// is preserved once resolved.
func (s *Store) InsertRewardFinding(ctx context.Context, f RewardFinding) (bool, error) {
	tag, err := s.pool.Exec(ctx,
		`INSERT INTO reward_findings (id, kind, severity, user_id, campaign_id, period_key, threshold_ms, ledger_id, detail)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`,
		f.ID, f.Kind, f.Severity, f.UserID, f.CampaignID, f.PeriodKey, f.ThresholdMs, f.LedgerID, jsonOrEmpty(f.Detail))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) MarkRewardFindingRepaired(ctx context.Context, kind string, userID, campaignID int64, periodKey string, thresholdMs int64) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE reward_findings SET repaired_at = now(), resolved_at = now(), resolved_by = 0
		 WHERE kind = $1 AND user_id = $2 AND campaign_id = $3 AND period_key = $4 AND threshold_ms = $5 AND resolved_at IS NULL`,
		kind, userID, campaignID, periodKey, thresholdMs)
	return err
}

func (s *Store) ResolveRewardFinding(ctx context.Context, id, actor int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE reward_findings SET resolved_at = now(), resolved_by = $2 WHERE id = $1 AND resolved_at IS NULL`, id, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) RewardFindings(ctx context.Context, includeResolved bool, kind string, userID, beforeID int64, limit int) ([]RewardFinding, error) {
	return s.RewardFindingsFiltered(ctx, RewardFindingFilter{IncludeResolved: includeResolved, Kind: kind, UserID: userID, BeforeID: beforeID, Limit: limit})
}

// RewardFindingFilter narrows the findings list; zero values mean "any".
type RewardFindingFilter struct {
	IncludeResolved bool
	Kind            string
	UserID          int64
	CampaignID      int64
	PeriodKey       string
	MinSeverity     int
	BeforeID        int64
	Limit           int
}

func (s *Store) RewardFindingsFiltered(ctx context.Context, f RewardFindingFilter) ([]RewardFinding, error) {
	if f.Limit <= 0 {
		f.Limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, kind, severity, user_id, campaign_id, period_key, threshold_ms, ledger_id, detail, found_at, repaired_at, repair_attempts, next_retry_at, resolved_at, resolved_by
		 FROM reward_findings
		 WHERE ($1::boolean OR resolved_at IS NULL) AND ($2::text = '' OR kind = $2::text) AND ($3::bigint = 0 OR user_id = $3::bigint)
		   AND ($4::bigint = 0 OR id < $4::bigint)
		   AND ($6::bigint = 0 OR campaign_id = $6::bigint) AND ($7::text = '' OR period_key = $7::text) AND severity >= $8::int
		 ORDER BY id DESC LIMIT $5`, f.IncludeResolved, f.Kind, f.UserID, f.BeforeID, f.Limit, f.CampaignID, f.PeriodKey, f.MinSeverity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardFinding
	for rows.Next() {
		var f RewardFinding
		if err := rows.Scan(&f.ID, &f.Kind, &f.Severity, &f.UserID, &f.CampaignID, &f.PeriodKey, &f.ThresholdMs, &f.LedgerID, &f.Detail, &f.FoundAt, &f.RepairedAt, &f.RepairAttempts, &f.NextRetryAt, &f.ResolvedAt, &f.ResolvedBy); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) OpenRewardFindingCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT kind, count(*) FROM reward_findings WHERE resolved_at IS NULL GROUP BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

func (s *Store) RewardCursor(ctx context.Context, name string) (time.Time, int64, error) {
	var at time.Time
	var id int64
	err := s.pool.QueryRow(ctx, `SELECT last_created_at, last_id FROM reward_cursors WHERE name = $1`, name).Scan(&at, &id)
	if noRows(err) {
		return time.Time{}, 0, nil
	}
	return at, id, err
}

func (s *Store) SaveRewardCursor(ctx context.Context, name string, at time.Time, id int64) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_cursors (name, last_created_at, last_id) VALUES ($1, $2, $3)
		 ON CONFLICT (name) DO UPDATE SET last_created_at = EXCLUDED.last_created_at, last_id = EXCLUDED.last_id, updated_at = now()`,
		name, at, id)
	return err
}

// LiveTimeEventsAfter pages the time ledger's outbox by id (snowflake,
// time-ordered) with a commit lag so a slower transaction cannot be skipped.
// Read-only on live_time_events.
func (s *Store) LiveTimeEventsAfter(ctx context.Context, afterID int64, until time.Time, limit int) ([]LiveTimeEvent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, user_id, segment_id, room_id, day, role, mode, delta_ms, daily_rev, calc_version FROM live_time_events
		 WHERE id > $1::bigint AND created_at <= $2::timestamptz ORDER BY id LIMIT $3`, afterID, until, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LiveTimeEvent
	for rows.Next() {
		var e LiveTimeEvent
		if err := rows.Scan(&e.ID, &e.UserID, &e.SegmentID, &e.RoomID, &e.Day, &e.Role, &e.Mode, &e.DeltaMs, &e.DailyRev, &e.CalcVersion); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) LiveTimeEventLag(ctx context.Context, afterID int64) (int64, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM live_time_events WHERE id > $1::bigint`, afterID).Scan(&n)
	return n, err
}

func (s *Store) RecordRewardFailedEvent(ctx context.Context, eventID, userID int64, errText string, retryIn time.Duration) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO reward_failed_events (event_id, user_id, attempts, last_error, next_at) VALUES ($1, $2, 1, $3, now() + $4::interval)
		 ON CONFLICT (event_id) DO UPDATE SET attempts = reward_failed_events.attempts + 1, last_error = EXCLUDED.last_error,
		   next_at = now() + ($4::interval * (reward_failed_events.attempts + 1))`, eventID, userID, errText, retryIn)
	return err
}

func (s *Store) DueRewardFailedEvents(ctx context.Context, now time.Time, limit int) ([]int64, [][2]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT event_id, user_id FROM reward_failed_events WHERE next_at <= $1::timestamptz AND attempts < 20 ORDER BY next_at LIMIT $2`, now, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []int64
	var pairs [][2]int64
	for rows.Next() {
		var e, u int64
		if err := rows.Scan(&e, &u); err != nil {
			return nil, nil, err
		}
		ids = append(ids, e)
		pairs = append(pairs, [2]int64{e, u})
	}
	return ids, pairs, rows.Err()
}

func (s *Store) DeleteRewardFailedEvent(ctx context.Context, eventID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM reward_failed_events WHERE event_id = $1`, eventID)
	return err
}

// ─── Reconciler candidates (read-only on live_time_*) ───────────────────────

// LiveTimeUsersOnDays pages the users who have verified time on a label
// range (index-only on live_time_daily).
func (s *Store) LiveTimeUsersOnDays(ctx context.Context, from, to time.Time, afterUser int64, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM live_time_daily WHERE day >= $1 AND day <= $2 AND user_id > $3::bigint ORDER BY user_id LIMIT $4`,
		from, to, afterUser, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

func (s *Store) LiveTimeOpenUsers(ctx context.Context, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id FROM live_time_open LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

// RewardLedgerUsersBetween: users with ledger rows in a window (reconciler
// checks their wallet side too).
func (s *Store) RewardLedgerUsersBetween(ctx context.Context, from, to time.Time, afterUser int64, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM reward_ledger WHERE earned_at >= $1::timestamptz AND earned_at < $2::timestamptz AND user_id > $3::bigint
		 ORDER BY user_id LIMIT $4`, from, to, afterUser, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

// RewardReconcileCandidates is the watermark pass: hosts whose state can be
// wrong, found by index, never a scan of everyone. (a) a projected wake that
// was missed by more than grace; (b) a live host nobody evaluated for longer
// than grace. Healthy hosts cost nothing here.
func (s *Store) RewardReconcileCandidates(ctx context.Context, now time.Time, grace time.Duration, limit int) ([]int64, error) {
	cutoff := now.Add(-grace)
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT user_id FROM (
		    SELECT user_id FROM reward_progress WHERE next_due_at <= $1::timestamptz
		    UNION ALL
		    SELECT o.user_id FROM live_time_open o
		    WHERE NOT EXISTS (SELECT 1 FROM reward_progress p WHERE p.user_id = o.user_id AND p.last_evaluated_at > $1::timestamptz)
		 ) c LIMIT $2`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	return collectInt64s(rows)
}

// Purge helpers: bounded deletes of finished bookkeeping rows so their
// indexes stay small. Financial tables (ledger, thresholds, wallet) are
// never touched here.
func (s *Store) PurgeRewardOutbox(ctx context.Context, sentBefore time.Time, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM reward_outbox WHERE id IN (
		    SELECT id FROM reward_outbox WHERE state = 'sent' AND sent_at < $1::timestamptz LIMIT $2)`, sentBefore, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) PurgeRewardFindings(ctx context.Context, resolvedBefore time.Time, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM reward_findings WHERE id IN (
		    SELECT id FROM reward_findings WHERE resolved_at IS NOT NULL AND resolved_at < $1::timestamptz LIMIT $2)`, resolvedBefore, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) PurgeRewardRepairs(ctx context.Context, before time.Time, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM reward_repair_queue WHERE id IN (
		    SELECT id FROM reward_repair_queue WHERE state IN ('done','failed') AND created_at < $1::timestamptz LIMIT $2)`, before, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (s *Store) PurgeRewardDirty(ctx context.Context, before time.Time, limit int) (int64, error) {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM reward_dirty WHERE user_id IN (
		    SELECT user_id FROM reward_dirty WHERE attempts >= 20 AND updated_at < $1::timestamptz LIMIT $2)`, before, limit)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// RewardHealthCounts: today's headline numbers from the state table.
type RewardHealthCounts struct {
	Reached, Blocked, Eligible, Issued, Claimable, Claimed, Expired int
	IssueDelayP50Ms, IssueDelayP95Ms, IssueDelayMaxMs               int64
}

func (s *Store) RewardHealthCounts(ctx context.Context, since time.Time) (RewardHealthCounts, error) {
	var h RewardHealthCounts
	err := s.pool.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status = 'reached'), count(*) FILTER (WHERE status = 'blocked'),
		        count(*) FILTER (WHERE status = 'eligible'), count(*) FILTER (WHERE status = 'issued'),
		        count(*) FILTER (WHERE status = 'claimable'), count(*) FILTER (WHERE status = 'claimed'),
		        count(*) FILTER (WHERE status = 'expired')
		 FROM reward_thresholds WHERE created_at >= $1::timestamptz`, since).
		Scan(&h.Reached, &h.Blocked, &h.Eligible, &h.Issued, &h.Claimable, &h.Claimed, &h.Expired)
	if err != nil {
		return h, err
	}
	err = s.pool.QueryRow(ctx,
		`SELECT coalesce(percentile_cont(0.5) WITHIN GROUP (ORDER BY d), 0)::bigint,
		        coalesce(percentile_cont(0.95) WITHIN GROUP (ORDER BY d), 0)::bigint,
		        coalesce(max(d), 0)::bigint
		 FROM (SELECT EXTRACT(EPOCH FROM (issued_at - threshold_reached_at)) * 1000 AS d FROM reward_ledger
		       WHERE issued_at IS NOT NULL AND entry_kind = 'earn' AND earned_at >= $1::timestamptz) x`, since).
		Scan(&h.IssueDelayP50Ms, &h.IssueDelayP95Ms, &h.IssueDelayMaxMs)
	return h, err
}

// DBNow is the one authoritative evaluation timestamp: the database clock,
// so version effective_from comparisons never depend on an app host's clock.
func (s *Store) DBNow(ctx context.Context) (time.Time, error) {
	var t time.Time
	err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&t)
	return t, err
}

// UserPendingThresholds lists a user's unresolved rows (unlocked; the
// evaluation re-reads them FOR UPDATE per period).
func (s *Store) UserPendingThresholds(ctx context.Context, userID int64) ([]RewardThreshold, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardThresholdCols+` FROM reward_thresholds
		 WHERE user_id = $1 AND status IN ('reached','blocked','eligible') ORDER BY campaign_id, period_key, threshold_ms LIMIT 500`, userID)
	if err != nil {
		return nil, err
	}
	return collectRewardThresholds(rows)
}

// UserRoleSlugs lists the live role slugs an account holds (default role +
// active memberships), for USER_ROLE conditions.
func (s *Store) UserRoleSlugs(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT r.slug FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		 WHERE ur.user_id = $1 AND (ur.expires_at IS NULL OR ur.expires_at > now()) AND r.status = 2
		 UNION
		 SELECT r.slug FROM memberships m JOIN roles r ON r.id = m.role_id
		 WHERE m.user_id = $1 AND m.status = 2 AND r.status = 2`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, err
		}
		out = append(out, slug)
	}
	return out, rows.Err()
}

// RoleHeldSince is the earliest instant the account gained any of the given
// role slugs and still holds it (zero time = holds none). Matching mirrors
// UserRoleSlugs — live grants only — so "has the role" and "days with the
// role" can never disagree. For USER_ROLE_DAYS conditions.
func (s *Store) RoleHeldSince(ctx context.Context, userID int64, slugs []string) (time.Time, error) {
	var t *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT MIN(x.since) FROM (
		   SELECT ur.granted_at AS since FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		    WHERE ur.user_id = $1 AND r.slug = ANY($2) AND (ur.expires_at IS NULL OR ur.expires_at > now()) AND r.status = 2
		   UNION ALL
		   SELECT coalesce(m.approved_at, m.created_at) FROM memberships m JOIN roles r ON r.id = m.role_id
		    WHERE m.user_id = $1 AND r.slug = ANY($2) AND m.status = 2 AND r.status = 2
		 ) x`, userID, slugs).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}

// UserCreatedAt is the account's creation instant (ACCOUNT_AGE conditions).
func (s *Store) UserCreatedAt(ctx context.Context, userID int64) (time.Time, error) {
	var t time.Time
	err := s.pool.QueryRow(ctx, `SELECT created_at FROM users WHERE id = $1`, userID).Scan(&t)
	if noRows(err) {
		return time.Time{}, ErrNotFound
	}
	return t, err
}

// ─── Reward time resets ──────────────────────────────────────────────────────

// RewardTimeReset: live time in [FromAt, ToAt) on business day Day does not
// count for rewards. The time ledger is untouched.
type RewardTimeReset struct {
	ID             int64
	UserID         int64
	Day            time.Time // date at UTC midnight
	FromAt, ToAt   time.Time
	Reason         string
	RemovedPending int
	CreatedBy      int64
	CreatedAt      time.Time
	RevokedBy      *int64
	RevokedAt      *time.Time
}

const rewardTimeResetCols = `id, user_id, day, from_at, to_at, reason, removed_pending, created_by, created_at, revoked_by, revoked_at`

func scanRewardTimeReset(row rowScanner) (RewardTimeReset, error) {
	var r RewardTimeReset
	err := row.Scan(&r.ID, &r.UserID, &r.Day, &r.FromAt, &r.ToAt, &r.Reason, &r.RemovedPending, &r.CreatedBy, &r.CreatedAt, &r.RevokedBy, &r.RevokedAt)
	if noRows(err) {
		return RewardTimeReset{}, ErrNotFound
	}
	return r, err
}

func (s *Store) InsertRewardTimeReset(ctx context.Context, db DB, r RewardTimeReset) error {
	_, err := db.Exec(ctx,
		`INSERT INTO reward_time_resets (id, user_id, day, from_at, to_at, reason, removed_pending, created_by)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		r.ID, r.UserID, r.Day, r.FromAt, r.ToAt, r.Reason, r.RemovedPending, r.CreatedBy)
	return err
}

// ActiveRewardTimeResets returns the un-revoked windows of a user that
// touch [from, to) — what the snapshot subtracts.
func (s *Store) ActiveRewardTimeResets(ctx context.Context, userID int64, from, to time.Time) ([]RewardTimeReset, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardTimeResetCols+` FROM reward_time_resets
		 WHERE user_id = $1 AND revoked_at IS NULL AND to_at > $2 AND from_at < $3
		 ORDER BY from_at`, userID, from, to)
	if err != nil {
		return nil, err
	}
	return collectRewardTimeResets(rows)
}

// RewardTimeResetsForUser lists every reset (revoked too) newest first, for the debugger.
func (s *Store) RewardTimeResetsForUser(ctx context.Context, userID int64, limit int) ([]RewardTimeReset, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+rewardTimeResetCols+` FROM reward_time_resets WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return collectRewardTimeResets(rows)
}

func (s *Store) GetRewardTimeReset(ctx context.Context, id int64) (RewardTimeReset, error) {
	return scanRewardTimeReset(s.pool.QueryRow(ctx, `SELECT `+rewardTimeResetCols+` FROM reward_time_resets WHERE id = $1`, id))
}

func (s *Store) RevokeRewardTimeReset(ctx context.Context, id, actor int64) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE reward_time_resets SET revoked_by = $2, revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id, actor)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func collectRewardTimeResets(rows pgx.Rows) ([]RewardTimeReset, error) {
	defer rows.Close()
	out := []RewardTimeReset{}
	for rows.Next() {
		r, err := scanRewardTimeReset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteUnpaidRewardThresholdsReachedBetween removes unresolved threshold
// rows (never ones that carry a ledger id) whose reach instant lies inside
// the cleared window, so the period's ladder can be re-projected from the
// time that still counts. Returns the removed rows for the audit record.
func (s *Store) DeleteUnpaidRewardThresholdsReachedBetween(ctx context.Context, db DB, userID int64, from, to time.Time) ([]RewardThreshold, error) {
	rows, err := db.Query(ctx,
		`DELETE FROM reward_thresholds
		 WHERE user_id = $1 AND ledger_id IS NULL AND status IN ('reached','blocked','eligible')
		   AND first_reached_at >= $2 AND first_reached_at < $3
		 RETURNING `+rewardThresholdCols, userID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RewardThreshold
	for rows.Next() {
		t, err := scanRewardThreshold(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ─── Admin "online today" roster ─────────────────────────────────────────────
//
// These reads power the roster that shows every host who was live on a day
// with their time, rewards and gifts. They read the source tables directly
// (segments, open, reward_ledger, live_gifts) so the roster never shows
// empty just because a daily projection is behind. The live-time tables are
// read-only here, as the domain boundary requires.

type RosterTimeRow struct {
	UserID int64
	Ms     int64
	Start  time.Time
	End    time.Time
}

// RosterTimeForDay sums verified segment time for every host whose session
// started in [from, to).
func (s *Store) RosterTimeForDay(ctx context.Context, from, to time.Time) ([]RosterTimeRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, coalesce(sum(duration_ms),0), min(started_at), max(ended_at)
		 FROM live_time_segments
		 WHERE started_at >= $1 AND started_at < $2
		 GROUP BY user_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RosterTimeRow{}
	for rows.Next() {
		var r RosterTimeRow
		if err := rows.Scan(&r.UserID, &r.Ms, &r.Start, &r.End); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RosterOpenRow struct {
	UserID    int64
	RoomID    int64
	Role      int16
	Mode      int16
	StartedAt time.Time
}

// RosterOpenNow is everyone with an open segment right now (live this moment).
func (s *Store) RosterOpenNow(ctx context.Context) ([]RosterOpenRow, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id, room_id, role, mode, started_at FROM live_time_open`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RosterOpenRow{}
	for rows.Next() {
		var r RosterOpenRow
		if err := rows.Scan(&r.UserID, &r.RoomID, &r.Role, &r.Mode, &r.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RosterRewardRow struct {
	UserID     int64
	Asset      string
	Amount     int64
	Count      int
	LastAt     *time.Time
	VersionIDs []int64
}

// RosterRewardsForDay totals what each host was paid (net of reversals)
// during a business day's window [from, to), per asset, with the most recent
// add time and the policy versions that paid. It keys on earned_at (an index
// range scan on reward_ledger_time), NOT on the reward_day label: labels are
// frozen under the calendar in force at pay time, so after a calendar change
// a reward added today could carry another day's label and vanish from the
// roster, while the money is visibly in the wallet.
func (s *Store) RosterRewardsForDay(ctx context.Context, from, to time.Time) ([]RosterRewardRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT user_id, asset, coalesce(sum(amount),0), count(*), max(coalesce(issued_at, earned_at)),
		        array_agg(DISTINCT version_id)
		 FROM reward_ledger
		 WHERE earned_at >= $1 AND earned_at < $2 AND status IN ('issued','claimable','claimed','earned')
		 GROUP BY user_id, asset`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RosterRewardRow{}
	for rows.Next() {
		var r RosterRewardRow
		if err := rows.Scan(&r.UserID, &r.Asset, &r.Amount, &r.Count, &r.LastAt, &r.VersionIDs); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type RosterGiftRow struct {
	UserID int64
	Coins  int64
	Count  int
}

// RosterGiftsForDay is gifts received per host in [from, to), read from the
// gift ledger directly.
func (s *Store) RosterGiftsForDay(ctx context.Context, from, to time.Time) ([]RosterGiftRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT receiver_id, coalesce(sum(total_coins),0), coalesce(sum(count),0)
		 FROM live_gifts
		 WHERE created_at >= $1 AND created_at < $2
		 GROUP BY receiver_id`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RosterGiftRow{}
	for rows.Next() {
		var r RosterGiftRow
		if err := rows.Scan(&r.UserID, &r.Coins, &r.Count); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ErrRewardConflict marks a write lost to a concurrent transition.
var ErrRewardConflict = errors.New("reward: concurrent transition")
