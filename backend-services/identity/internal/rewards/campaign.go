package rewards

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"xani.dev/identity/internal/store"
)

// ValidationError is returned for a policy the editor must fix. Field is
// the editor control, Msg the sentence shown beside it.
type ValidationError struct {
	Field string `json:"field"`
	Msg   string `json:"msg"`
}

func (e ValidationError) Error() string { return e.Field + ": " + e.Msg }

func verr(field, format string, a ...any) error {
	return ValidationError{Field: field, Msg: fmt.Sprintf(format, a...)}
}

// Validate checks a version against the vocabulary and the operator
// limits in settings. It is the only gate between the editor and the
// engine: an active version is always valid under the code running.
func (s *Service) Validate(v *store.RewardVersion) error {
	if len(v.EligibleRoles) == 0 {
		return verr("eligible_roles", "choose at least one role")
	}
	for _, r := range v.EligibleRoles {
		if r != RoleHost && r != RoleCohost {
			return verr("eligible_roles", "unknown role %d", r)
		}
	}
	switch v.ModeRule {
	case ModeRuleAudio, ModeRuleVideo, ModeRuleCombined, ModeRuleEither, ModeRuleEach:
	default:
		return verr("mode_rule", "unknown mode rule %q", v.ModeRule)
	}
	switch v.TimeRequirement {
	case TimeAccumulated, TimeSingleSession, TimeAccumulatedMinSes:
		// min_session_ms is honored for every time mode when set (>0).
		if v.TimeRequirement == TimeAccumulatedMinSes || v.MinSessionMs > 0 {
			if v.MinSessionMs < 60_000 {
				return verr("min_session_ms", "minimum session must be at least 1 minute")
			}
		}
	default:
		return verr("time_requirement", "unknown time requirement %q", v.TimeRequirement)
	}
	switch v.PeriodKind {
	case PeriodSession, PeriodDay, PeriodWeek, PeriodMonth, PeriodLifetime:
	case PeriodRolling:
		maxDays := s.settings.Int(KeyRollingMaxDays, 30)
		if v.RollingDays < 2 || v.RollingDays > maxDays {
			return verr("rolling_days", "rolling window must be 2..%d days", maxDays)
		}
	case PeriodCycle:
		if v.CyclePerHost {
			// Each host's own cycle, anchored at their signup day (+ the
			// ladder's new-host days): no global restart schedule to keep.
			v.CycleWeekdays, v.CycleDaysOfMonth, v.CycleAnchor = []int16{}, []int16{}, nil
			if v.CycleEveryDays != 0 && (v.CycleEveryDays < 2 || v.CycleEveryDays > 366) {
				return verr("cycle_every_days", "a per-host cycle repeats every 2..366 days (blank = every 7, the host's own week)")
			}
		} else if err := validateCycle(v); err != nil {
			return err
		}
	default:
		return verr("period_kind", "unknown period %q", v.PeriodKind)
	}
	if v.PeriodKind != PeriodCycle {
		v.CycleWeekdays, v.CycleDaysOfMonth, v.CycleEveryDays, v.CycleAnchor, v.CyclePerHost = []int16{}, []int16{}, 0, nil, false
	}
	if v.ResetToLevelNo < 1 {
		v.ResetToLevelNo = 1
	}
	if v.ResetToLevelNo > 1 {
		if v.RewardMode != RewardFixedLevels {
			return verr("reset_to_level_no", "resuming at a level needs fixed levels")
		}
		if v.PeriodKind == PeriodSession || v.PeriodKind == PeriodLifetime {
			return verr("reset_to_level_no", "a %s period never restarts", v.PeriodKind)
		}
		if v.ResetToLevelNo > len(v.Levels) {
			return verr("reset_to_level_no", "there is no level %d", v.ResetToLevelNo)
		}
	}
	if v.TimeRequirement == TimeSingleSession && v.PeriodKind != PeriodSession {
		return verr("time_requirement", "single_session requires the session period")
	}
	if v.PeriodKind == PeriodSession && v.TimeRequirement != TimeSingleSession {
		return verr("period_kind", "the session period requires single_session")
	}
	if v.IncludeHistorical && v.PeriodKind == PeriodSession {
		return verr("include_historical", "historical time has no meaning for session rewards")
	}
	switch v.RewardMode {
	case RewardFixedLevels:
		if len(v.Levels) == 0 {
			return verr("levels", "add at least one level")
		}
		if max := s.settings.Int(KeyMaxLevels, 20); len(v.Levels) > max {
			return verr("levels", "at most %d levels", max)
		}
		sort.Slice(v.Levels, func(i, j int) bool { return v.Levels[i].ThresholdMs < v.Levels[j].ThresholdMs })
		// Milestone ladder: a fixed level whose amount is the gift level the
		// host holds when the level issues (one payout per period). Fixed
		// levels without a ladder are validated exactly as before.
		tiers, err := validateRateTiers(v, s.settings.Int(KeyMaxLevels, 20))
		if err != nil {
			return err
		}
		milestone := len(tiers) > 0
		if milestone {
			if len(v.Levels) != 1 {
				return verr("rate_tiers", "a gift-level payout needs exactly one level (the time that completes the milestone)")
			}
			if v.PeriodKind == PeriodSession || v.PeriodKind == PeriodLifetime {
				return verr("rate_tiers", "gift levels need a day, week, month, rolling or cycle period")
			}
			for i := range tiers {
				if tiers[i].MaxHoursPerDay != 0 {
					return verr(fmt.Sprintf("rate_tiers[%d].max_hours_per_day", i), "hour caps only apply to repeating rewards")
				}
			}
		}
		for i := range v.Levels {
			l := &v.Levels[i]
			l.LevelNo = i + 1
			if l.ThresholdMs < 60_000 {
				return verr(fmt.Sprintf("levels[%d].threshold_ms", i), "threshold must be at least 1 minute")
			}
			if i > 0 && l.ThresholdMs == v.Levels[i-1].ThresholdMs {
				return verr(fmt.Sprintf("levels[%d].threshold_ms", i), "duplicate threshold")
			}
			if milestone {
				// The ladder prices the payout; the level keeps the first
				// tier's asset/amount so every reader of levels[] stays valid.
				l.Asset, l.Amount, l.AmountCohost = tiers[0].Asset, tiers[0].Amount, tiers[0].AmountCohost
			}
			if !validAsset(l.Asset) {
				return verr(fmt.Sprintf("levels[%d].asset", i), "unknown asset %q", l.Asset)
			}
			if l.Amount <= 0 {
				return verr(fmt.Sprintf("levels[%d].amount", i), "amount must be positive")
			}
			if l.AmountCohost != nil && *l.AmountCohost < 0 {
				return verr(fmt.Sprintf("levels[%d].amount_cohost", i), "co-host amount cannot be negative")
			}
			if err := validateLevelRules(l, i); err != nil {
				return err
			}
		}
		v.RepeatIntervalMs, v.RepeatAmount, v.RepeatAsset, v.RepeatAmountCohost = 0, 0, "", nil
		if !milestone {
			v.RateTiers = json.RawMessage(`[]`)
			v.TiersWeeklyOn, v.TiersNewHostOn = true, true
		}
	case RewardRepeating:
		if v.RepeatIntervalMs < 60_000 {
			return verr("repeat_interval_ms", "interval must be at least 1 minute")
		}
		tiers, err := validateRateTiers(v, s.settings.Int(KeyMaxLevels, 20))
		if err != nil {
			return err
		}
		if len(tiers) > 0 {
			// The ladder prices each hour. The plain amount/asset is the base
			// rate the editor may leave blank: it is filled from the first
			// level (the schema requires a positive repeat amount) and shown
			// as the rate of a ladder with nothing unlocked. Issue never uses
			// it while a ladder exists.
			if v.RepeatAsset == "" {
				v.RepeatAsset = tiers[0].Asset
			}
			if !validAsset(v.RepeatAsset) {
				return verr("repeat_asset", "unknown asset %q", v.RepeatAsset)
			}
			if v.RepeatAmount < 0 {
				return verr("repeat_amount", "amount cannot be negative")
			}
			if v.RepeatAmount == 0 {
				v.RepeatAmount = tiers[0].Amount
			}
			if v.PeriodKind == PeriodSession || v.PeriodKind == PeriodLifetime {
				return verr("rate_tiers", "gift levels need a day, week, month, rolling or cycle period")
			}
		} else {
			v.TiersWeeklyOn, v.TiersNewHostOn = true, true // switches only mean something with a ladder
			if !validAsset(v.RepeatAsset) {
				return verr("repeat_asset", "unknown asset %q", v.RepeatAsset)
			}
			if v.RepeatAmount <= 0 {
				return verr("repeat_amount", "amount must be positive")
			}
		}
		if v.MaxTotal == 0 && v.MaxPerDay == 0 && v.PeriodKind == PeriodLifetime {
			return verr("max_total", "a lifetime repeating reward needs a total or daily cap")
		}
		v.Levels = nil
	default:
		return verr("reward_mode", "unknown reward mode %q", v.RewardMode)
	}
	for f, n := range map[string]int{
		"max_total": v.MaxTotal, "max_per_day": v.MaxPerDay,
		"max_per_day_audio": v.MaxPerDayAudio, "max_per_day_video": v.MaxPerDayVideo,
		"max_per_week": v.MaxPerWeek, "max_per_month": v.MaxPerMonth, "claim_max_per_day": v.ClaimMaxPerDay,
	} {
		if n < 0 {
			return verr(f, "cannot be negative")
		}
	}
	// Per-mode caps cannot exceed the total daily cap when that total is set.
	if v.MaxPerDay > 0 {
		if v.MaxPerDayAudio > v.MaxPerDay {
			return verr("max_per_day_audio", "cannot exceed max rewards per day (%d)", v.MaxPerDay)
		}
		if v.MaxPerDayVideo > v.MaxPerDay {
			return verr("max_per_day_video", "cannot exceed max rewards per day (%d)", v.MaxPerDay)
		}
	}
	if v.MinIntervalMs < 0 || v.QualificationExtensionMs < 0 || v.ClaimAfterMs < 0 || v.ClaimExpiresMs < 0 {
		return verr("min_interval_ms", "durations cannot be negative")
	}
	if v.QualificationExtensionMs > 7*24*3600*1000 {
		return verr("qualification_extension_ms", "extension is at most 7 days")
	}
	switch v.Delivery {
	case DeliveryDirect:
		v.ClaimRule = ClaimImmediate
	case DeliveryClaim:
		switch v.ClaimRule {
		case ClaimImmediate, ClaimRelative:
		case ClaimCalendarDays:
			if len(v.ClaimDaysOfMonth) == 0 {
				return verr("claim_days_of_month", "choose at least one day")
			}
			for _, d := range v.ClaimDaysOfMonth {
				if d < 1 || d > 31 {
					return verr("claim_days_of_month", "days are 1..31")
				}
			}
		case ClaimFixedDates:
			if v.ClaimFrom == nil {
				return verr("claim_from", "a start date is required")
			}
			if v.ClaimUntil != nil && !v.ClaimUntil.After(*v.ClaimFrom) {
				return verr("claim_until", "must be after the start")
			}
		default:
			return verr("claim_rule", "unknown claim rule %q", v.ClaimRule)
		}
	default:
		return verr("delivery", "unknown delivery %q", v.Delivery)
	}
	switch v.ChangeBehavior {
	case "":
		v.ChangeBehavior = BehaviorNewPeriods
	case BehaviorNewPeriods, BehaviorNewSessions, BehaviorImmediate:
	default:
		return verr("change_behavior", "unknown behaviour %q", v.ChangeBehavior)
	}
	cond, err := parseConditions(v.Conditions)
	if err != nil {
		return verr("conditions", "%s", err.Error())
	}
	// condition_types routes gift / role events to the users they can
	// affect, so a condition living on one level must be listed too.
	types := map[string]bool{}
	cond.typesIn(types)
	for i := range v.Levels {
		lc, err := parseConditions(v.Levels[i].Conditions)
		if err != nil {
			return verr(fmt.Sprintf("levels[%d].conditions", i), "%s", err.Error())
		}
		lc.typesIn(types)
		if lc == nil {
			v.Levels[i].Conditions = json.RawMessage(`{}`)
		}
	}
	// Arrays must be non-nil: pgx writes a nil slice as NULL and the columns
	// are NOT NULL — a rule with no conditions would fail to save.
	v.ConditionTypes = make([]string, 0, len(types))
	for t := range types {
		v.ConditionTypes = append(v.ConditionTypes, t)
	}
	sort.Strings(v.ConditionTypes)
	if v.ClaimDaysOfMonth == nil {
		v.ClaimDaysOfMonth = []int16{}
	}
	if v.ClaimRule != ClaimCalendarDays {
		v.ClaimDaysOfMonth = []int16{}
	}
	if v.ClaimRule != ClaimFixedDates {
		v.ClaimFrom, v.ClaimUntil = nil, nil
	}
	if v.ClaimRule != ClaimRelative {
		v.ClaimAfterMs = 0
	}
	if len(v.Conditions) == 0 || string(v.Conditions) == "null" {
		v.Conditions = json.RawMessage(`{}`)
	}
	v.NotifyTitle = strings.TrimSpace(v.NotifyTitle)
	v.NotifyBody = strings.TrimSpace(v.NotifyBody)
	return nil
}

// validateCycle checks a restart schedule: exactly one of weekdays, days
// of month, or every-N-days (with its anchor). Lists are de-duplicated and
// sorted so two editors typing the same rule store the same bytes.
func validateCycle(v *store.RewardVersion) error {
	set := 0
	if len(v.CycleWeekdays) > 0 {
		set++
	}
	if len(v.CycleDaysOfMonth) > 0 {
		set++
	}
	if v.CycleEveryDays > 0 {
		set++
	}
	if set != 1 {
		return verr("period_kind", "a cycle restarts on weekdays, on days of the month, or every N days — choose one")
	}
	var err error
	if v.CycleWeekdays, err = cleanDayList(v.CycleWeekdays, 0, 6); err != nil {
		return verr("cycle_weekdays", "weekdays are 0 (Sunday) .. 6 (Saturday)")
	}
	if v.CycleDaysOfMonth, err = cleanDayList(v.CycleDaysOfMonth, 1, 31); err != nil {
		return verr("cycle_days_of_month", "days of the month are 1..31")
	}
	if v.CycleEveryDays > 0 {
		if v.CycleEveryDays < 2 || v.CycleEveryDays > 366 {
			return verr("cycle_every_days", "every N days must be 2..366 (use the day period for 1)")
		}
		if v.CycleAnchor == nil {
			return verr("cycle_anchor", "pick the date the first cycle starts")
		}
	} else {
		v.CycleAnchor = nil
	}
	return nil
}

// validateLevelRules checks one level's own rules; conditions are parsed
// with the version tree so condition_types stay complete.
// validateRateTiers checks and normalises the gift-level ladder: weekly
// thresholds unique and ascending, positive amounts, valid assets, hour
// caps 0..24, at most one new-host tier. Keys and names are filled so the
// ledger evidence and the HUD can name a tier without the version.
func validateRateTiers(v *store.RewardVersion, max int) ([]RateTier, error) {
	tiers, err := parseRateTiers(v.RateTiers)
	if err != nil {
		return nil, verr("rate_tiers", "not a valid list of levels")
	}
	if len(tiers) == 0 {
		v.RateTiers = json.RawMessage(`[]`)
		return nil, nil
	}
	if len(tiers) > max {
		return nil, verr("rate_tiers", "at most %d levels", max)
	}
	field := func(i int, name string) string { return fmt.Sprintf("rate_tiers[%d].%s", i, name) }
	seenMin := map[int64]int{}
	seenKey := map[string]bool{}
	newHosts := 0
	weekly := 0
	for i := range tiers {
		t := &tiers[i]
		t.Name = strings.TrimSpace(t.Name)
		t.Key = strings.TrimSpace(t.Key)
		switch t.Kind {
		case TierWeekly:
			weekly++
			if t.MinReceived < 0 {
				return nil, verr(field(i, "min_received"), "cannot be negative")
			}
			if j, dup := seenMin[t.MinReceived]; dup {
				return nil, verr(field(i, "min_received"), "same coins threshold as level %d", j+1)
			}
			seenMin[t.MinReceived] = i
			t.NewHostDays = 0
			if t.Key == "" {
				t.Key = fmt.Sprintf("w%d", t.MinReceived)
			}
			if t.Name == "" {
				t.Name = fmt.Sprintf("Level %d", weekly)
			}
		case TierNewHost:
			newHosts++
			if newHosts > 1 {
				return nil, verr(field(i, "kind"), "only one new-host level")
			}
			if t.NewHostDays < 1 || t.NewHostDays > 365 {
				return nil, verr(field(i, "new_host_days"), "days after signup are 1..365")
			}
			t.MinReceived = 0
			if t.Key == "" {
				t.Key = "new_host"
			}
			if t.Name == "" {
				t.Name = "New host"
			}
		default:
			return nil, verr(field(i, "kind"), "level type must be weekly or new_host")
		}
		if seenKey[t.Key] {
			return nil, verr(field(i, "key"), "duplicate level key %q", t.Key)
		}
		seenKey[t.Key] = true
		if len(t.Name) > 80 {
			return nil, verr(field(i, "name"), "name is at most 80 characters")
		}
		if !validAsset(t.Asset) {
			return nil, verr(field(i, "asset"), "unknown asset %q", t.Asset)
		}
		if t.Amount <= 0 {
			return nil, verr(field(i, "amount"), "reward per hour must be positive")
		}
		if t.AmountCohost != nil && *t.AmountCohost < 0 {
			return nil, verr(field(i, "amount_cohost"), "co-host amount cannot be negative")
		}
		if t.MaxHoursPerDay < 0 || t.MaxHoursPerDay > 24 {
			return nil, verr(field(i, "max_hours_per_day"), "max paid hours per day are 0..24")
		}
	}
	// A ladder with only a new-host level is allowed: it pays during the
	// new-signup window and blocks hours with RATE_NOT_UNLOCKED afterwards —
	// the intended shape for a campaign aimed only at brand-new hosts
	// (typically scoped with USER_ROLE_DAYS / ACCOUNT_AGE conditions).
	sort.SliceStable(tiers, func(i, j int) bool {
		if tiers[i].Kind != tiers[j].Kind {
			return tiers[i].Kind == TierWeekly
		}
		return tiers[i].MinReceived < tiers[j].MinReceived
	})
	b, err := json.Marshal(tiers)
	if err != nil {
		return nil, verr("rate_tiers", "cannot store the levels")
	}
	v.RateTiers = b
	return tiers, nil
}

func validateLevelRules(l *store.RewardLevel, i int) error {
	field := func(name string) string { return fmt.Sprintf("levels[%d].%s", i, name) }
	for name, n := range map[string]int{"max_total": l.MaxTotal, "max_per_day": l.MaxPerDay, "max_per_week": l.MaxPerWeek, "max_per_month": l.MaxPerMonth} {
		if n < 0 {
			return verr(field(name), "cannot be negative")
		}
	}
	var err error
	if l.DaysOfWeek, err = cleanDayList(l.DaysOfWeek, 0, 6); err != nil {
		return verr(field("days_of_week"), "weekdays are 0 (Sunday) .. 6 (Saturday)")
	}
	if l.DaysOfMonth, err = cleanDayList(l.DaysOfMonth, 1, 31); err != nil {
		return verr(field("days_of_month"), "days of the month are 1..31")
	}
	if l.ActiveFrom != nil && l.ActiveUntil != nil && l.ActiveUntil.Before(*l.ActiveFrom) {
		return verr(field("active_until"), "must not be before the start date")
	}
	if l.RequiresPrevious && i == 0 {
		return verr(field("requires_previous"), "the first level has no level below it")
	}
	return nil
}

// cleanDayList de-duplicates, sorts and range-checks a SMALLINT[] list;
// nil in → empty out (never NULL in the column).
func cleanDayList(in []int16, lo, hi int16) ([]int16, error) {
	seen := map[int16]bool{}
	out := make([]int16, 0, len(in))
	for _, d := range in {
		if d < lo || d > hi {
			return nil, fmt.Errorf("out of range")
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// CreateCampaign makes a disabled campaign shell. Versions are added separately.
func (s *Service) CreateCampaign(ctx context.Context, actor int64, name, description string) (store.RewardCampaign, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return store.RewardCampaign{}, verr("name", "1..80 characters")
	}
	c := store.RewardCampaign{ID: s.ids(), Name: name, Description: strings.TrimSpace(description), Status: "disabled", CreatedBy: actor}
	if err := s.st.InsertRewardCampaign(ctx, c); err != nil {
		return store.RewardCampaign{}, err
	}
	s.audit(ctx, actor, c.ID, 0, "campaign.create", nil, c)
	return c, s.Reload(ctx)
}

// CopyCampaign makes a new disabled campaign carrying a copy of another
// campaign's newest rule as a draft: the active version when one exists,
// else the latest by number. The copy is re-validated under the running
// vocabulary and stays a draft — nothing pays until it is activated, and
// the source campaign is untouched. A source with no versions yet copies
// as a plain shell.
func (s *Service) CopyCampaign(ctx context.Context, actor, srcID int64, name, description string) (store.RewardCampaign, error) {
	src, err := s.st.GetRewardCampaign(ctx, srcID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.RewardCampaign{}, verr("copy_from", "unknown campaign")
		}
		return store.RewardCampaign{}, err
	}
	versions, err := s.st.ListRewardVersions(ctx, srcID)
	if err != nil {
		return store.RewardCampaign{}, err
	}
	// Newest first (version_no DESC): prefer the active rule, else the newest.
	var pick *store.RewardVersion
	for i := range versions {
		if versions[i].Status == "active" {
			pick = &versions[i]
			break
		}
	}
	if pick == nil && len(versions) > 0 {
		pick = &versions[0]
	}
	c, err := s.CreateCampaign(ctx, actor, name, description)
	if err != nil {
		return store.RewardCampaign{}, err
	}
	if pick != nil {
		v := *pick
		v.CampaignID = c.ID
		v.Note = strings.TrimSpace("Copied from " + src.Name + ". " + v.Note)
		if _, err := s.SaveDraft(ctx, actor, v); err != nil {
			// The shell exists; the draft did not validate under today's
			// vocabulary. Surface the editor error so the admin fixes the
			// rule rather than silently getting an empty campaign.
			return store.RewardCampaign{}, err
		}
	}
	s.audit(ctx, actor, c.ID, 0, "campaign.copy", map[string]any{"source_campaign_id": srcID, "source_name": src.Name}, c)
	return c, nil
}

// UpdateCampaign renames / describes. Status changes go through
// SetCampaignStatus so the version window closes correctly.
func (s *Service) UpdateCampaign(ctx context.Context, actor, id int64, name, description string) error {
	before, err := s.st.GetRewardCampaign(ctx, id)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return verr("name", "1..80 characters")
	}
	if err := s.st.UpdateRewardCampaign(ctx, s.st.Pool(), id, name, strings.TrimSpace(description), before.Status); err != nil {
		return err
	}
	s.audit(ctx, actor, id, 0, "campaign.update", before, map[string]string{"name": name, "description": description})
	return s.Reload(ctx)
}

// SetCampaignStatus: active ↔ disabled, → archived. Disabling closes the
// active version's window at the database clock so periods already
// started keep their version and new ones get POLICY_DISABLED.
func (s *Service) SetCampaignStatus(ctx context.Context, actor, id int64, status string) error {
	before, err := s.st.GetRewardCampaign(ctx, id)
	if err != nil {
		return err
	}
	switch status {
	case "disabled", "archived":
	case "active":
		return verr("status", "activate a version to enable the campaign")
	default:
		return verr("status", "unknown status %q", status)
	}
	if before.Status == "archived" {
		return verr("status", "archived campaigns are read-only")
	}
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return err
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.st.RetireActiveRewardVersion(ctx, tx, id, at); err != nil {
		return err
	}
	if err := s.st.UpdateRewardCampaign(ctx, tx, id, before.Name, before.Description, status); err != nil {
		return err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, id, 0, "campaign.status", before.Status, status); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.Reload(ctx)
}

// SaveDraft validates and stores a new draft version. An already-active
// version of the same campaign can still be rewritten in place via
// UpdateDraft — a new draft is only needed when the operator wants a
// successor (copy, then activate).
func (s *Service) SaveDraft(ctx context.Context, actor int64, v store.RewardVersion) (store.RewardVersion, error) {
	if _, err := s.st.GetRewardCampaign(ctx, v.CampaignID); err != nil {
		return store.RewardVersion{}, err
	}
	if err := s.Validate(&v); err != nil {
		return store.RewardVersion{}, err
	}
	no, err := s.st.NextRewardVersionNo(ctx, v.CampaignID)
	if err != nil {
		return store.RewardVersion{}, err
	}
	v.ID, v.VersionNo, v.Status, v.CreatedBy = s.ids(), no, "validated", actor
	v.EffectiveFrom, v.EffectiveTo, v.ActivatedAt, v.ActivatedBy = nil, nil, nil, nil
	for i := range v.Levels {
		v.Levels[i].ID = s.ids()
		v.Levels[i].VersionID = v.ID
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.RewardVersion{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.st.InsertRewardVersion(ctx, tx, v); err != nil {
		return store.RewardVersion{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, v.CampaignID, v.ID, "version.draft", nil, v); err != nil {
		return store.RewardVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return store.RewardVersion{}, err
	}
	return v, nil
}

// UpdateDraft rewrites a version in place so an admin can change levels,
// checks and the ladder under the same version number — drafts, validated
// drafts, and the campaign's ACTIVE policy. Identity fields (id, campaign,
// version_no, created_by) and, for an active version, the activation window
// come from the stored row, never from the request. Already-issued payouts
// keep their version_id and are not rewritten; the next evaluation uses the
// new rule. Retired versions are history — copy to a new version instead.
func (s *Service) UpdateDraft(ctx context.Context, actor, id int64, in store.RewardVersion) (store.RewardVersion, error) {
	old, err := s.st.GetRewardVersion(ctx, id)
	if err != nil {
		return store.RewardVersion{}, err
	}
	switch old.Status {
	case "draft", "validated", "active":
	default:
		return store.RewardVersion{}, verr("status", "retired versions are history; copy v%d to a new version instead", old.VersionNo)
	}
	camp, err := s.st.GetRewardCampaign(ctx, old.CampaignID)
	if err != nil {
		return store.RewardVersion{}, err
	}
	if camp.Status == "archived" {
		return store.RewardVersion{}, verr("status", "archived campaigns are read-only")
	}
	v := in
	v.ID, v.CampaignID, v.VersionNo, v.CreatedBy, v.CreatedAt = old.ID, old.CampaignID, old.VersionNo, old.CreatedBy, old.CreatedAt
	if err := s.Validate(&v); err != nil {
		return store.RewardVersion{}, err
	}
	if old.Status == "active" {
		// Stay the live policy: same status, same window. Reloaded after commit.
		v.Status = "active"
		v.EffectiveFrom, v.EffectiveTo, v.ActivatedAt, v.ActivatedBy = old.EffectiveFrom, old.EffectiveTo, old.ActivatedAt, old.ActivatedBy
	} else {
		v.Status = "validated"
		v.EffectiveFrom, v.EffectiveTo, v.ActivatedAt, v.ActivatedBy = nil, nil, nil, nil
	}
	for i := range v.Levels {
		v.Levels[i].ID = s.ids()
		v.Levels[i].VersionID = v.ID
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.RewardVersion{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.st.UpdateRewardDraftVersion(ctx, tx, v); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.RewardVersion{}, verr("status", "version was retired meanwhile; copy it to a new version instead")
		}
		return store.RewardVersion{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, v.CampaignID, v.ID, "version.update", old, v); err != nil {
		return store.RewardVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return store.RewardVersion{}, err
	}
	// The in-memory policy set prices every hour: an active rewrite must
	// take effect now, not at the next periodic reload. Drafts are not in
	// the set, so they skip this.
	if v.Status == "active" {
		if err := s.Reload(ctx); err != nil {
			return store.RewardVersion{}, err
		}
	}
	return v, nil
}

// SetLadderToggles flips the ladder's group switches — weekly levels and
// the new-signup rate — independently, at any time, INCLUDING on the active
// version (two booleans, nothing else of the rule; a full rewrite of the
// active policy goes through UpdateDraft). Weekly off blocks hours outside
// the new-signup window with LADDER_OFF — they are re-judged on the next
// pass, so turning the switch back on resumes them within the period's
// deadline. New-signup off sends young hosts to the weekly ladder from day
// one. Every flip is audited with the before/after state.
func (s *Service) SetLadderToggles(ctx context.Context, actor, id int64, weekly, newHost *bool) (store.RewardVersion, error) {
	v, err := s.st.GetRewardVersion(ctx, id)
	if err != nil {
		return store.RewardVersion{}, err
	}
	if len(v.RateTiers) <= 2 { // "[]"
		return store.RewardVersion{}, verr("rate_tiers", "this version has no gift levels to switch")
	}
	weeklyOn, newHostOn := v.TiersWeeklyOn, v.TiersNewHostOn // absent = keep
	if weekly != nil {
		weeklyOn = *weekly
	}
	if newHost != nil {
		newHostOn = *newHost
	}
	if v.TiersWeeklyOn == weeklyOn && v.TiersNewHostOn == newHostOn {
		return v, nil
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return store.RewardVersion{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.st.SetRewardLadderToggles(ctx, tx, id, weeklyOn, newHostOn); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return store.RewardVersion{}, verr("status", "retired versions are read-only")
		}
		return store.RewardVersion{}, err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, v.CampaignID, id, "version.ladder_toggles",
		map[string]bool{"weekly_on": v.TiersWeeklyOn, "new_host_on": v.TiersNewHostOn},
		map[string]bool{"weekly_on": weeklyOn, "new_host_on": newHostOn}); err != nil {
		return store.RewardVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return store.RewardVersion{}, err
	}
	v.TiersWeeklyOn, v.TiersNewHostOn = weeklyOn, newHostOn
	// The in-memory policy set prices every hour: reload so the flip takes
	// effect now, not at the next periodic reload.
	if err := s.Reload(ctx); err != nil {
		return store.RewardVersion{}, err
	}
	return v, nil
}

// DeleteDraft removes a never-activated version.
func (s *Service) DeleteDraft(ctx context.Context, actor, id int64) error {
	v, err := s.st.GetRewardVersion(ctx, id)
	if err != nil {
		return err
	}
	if err := s.st.DeleteRewardDraftVersion(ctx, id); err != nil {
		return err
	}
	s.audit(ctx, actor, v.CampaignID, id, "version.delete", v, nil)
	return nil
}

// Activate makes a validated version the campaign's active one from the
// database clock (or a future instant). Behaviour and reset are chosen at
// activation. The campaign becomes active. Limits are enforced here.
func (s *Service) Activate(ctx context.Context, actor, versionID int64, from *time.Time, behavior string, reset bool) error {
	v, err := s.st.GetRewardVersion(ctx, versionID)
	if err != nil {
		return err
	}
	if v.Status != "validated" && v.Status != "draft" {
		return verr("status", "only a validated draft can be activated")
	}
	// Re-validate under the running vocabulary: the draft may predate a deploy.
	if err := s.Validate(&v); err != nil {
		return err
	}
	switch behavior {
	case "":
		behavior = BehaviorNewPeriods
	case BehaviorNewPeriods, BehaviorNewSessions, BehaviorImmediate:
	default:
		return verr("change_behavior", "unknown behaviour %q", behavior)
	}
	camp, err := s.st.GetRewardCampaign(ctx, v.CampaignID)
	if err != nil {
		return err
	}
	if camp.Status == "archived" {
		return verr("status", "archived campaigns are read-only")
	}
	if camp.Status != "active" {
		n, err := s.st.CountActiveRewardCampaigns(ctx)
		if err != nil {
			return err
		}
		if max := s.settings.Int(KeyMaxActiveCampaigns, 50); n >= max {
			return verr("campaign", "at most %d active campaigns", max)
		}
	}
	at, err := s.st.DBNow(ctx)
	if err != nil {
		return err
	}
	eff := at
	if from != nil && from.After(at) {
		eff = *from
	}
	tx, err := s.st.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := s.st.ActivateRewardVersion(ctx, tx, v.CampaignID, versionID, actor, eff, behavior, reset); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return verr("status", "version is no longer activatable")
		}
		return err
	}
	if err := s.st.InsertRewardAudit(ctx, tx, s.ids(), actor, v.CampaignID, versionID, "version.activate",
		map[string]any{"campaign_status": camp.Status}, map[string]any{"effective_from": eff, "behavior": behavior, "reset": reset}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return s.Reload(ctx)
}

func (s *Service) audit(ctx context.Context, actor, campaign, version int64, action string, before, after any) {
	if err := s.st.InsertRewardAudit(ctx, s.st.Pool(), s.ids(), actor, campaign, version, action, before, after); err != nil {
		// Audit is append-only evidence; a failure is logged by the store caller.
		_ = err
	}
}

// Simulate judges a hypothetical input against a version without touching
// the database: the editor's "what would this pay?" panel.
type SimInput struct {
	Role        int16 `json:"role"`
	AudioMs     int64 `json:"audio_ms"`
	VideoMs     int64 `json:"video_ms"`
	SessionMs   int64 `json:"session_ms"`
	AlreadyPaid int64 `json:"already_paid_ms"` // consumed max
	// Gift-level ladder inputs (ignored when the version has no ladder):
	// diamonds the host received this period and the account's age in days
	// (nil = long-established).
	ReceivedDiamonds int64 `json:"received_diamonds"`
	AccountAgeDays   *int  `json:"account_age_days"`
	// HoursPaidToday: rewards already paid today (a count of paid intervals,
	// whatever their length). Consumed by the version's max_per_day limit
	// and, with a ladder, the level's max_hours_per_day — exactly as the
	// issue path reads prog.DayCount.
	HoursPaidToday int `json:"hours_paid_today"`
	// AudioPaidToday / VideoPaidToday: paid rewards today in that live mode.
	// Used by max_per_day_audio / max_per_day_video. When the sim is a
	// single-mode session and the matching field is 0, HoursPaidToday is
	// treated as that mode's count (handy default for pure audio/video sims).
	AudioPaidToday int `json:"audio_paid_today"`
	VideoPaidToday int `json:"video_paid_today"`
}

type SimAmount struct {
	ThresholdMs int64  `json:"threshold_ms"`
	Asset       string `json:"asset"`
	Amount      int64  `json:"amount"`
	Blocked     string `json:"blocked,omitempty"` // MAX_PER_DAY / TIER_MAX_HOURS: reached but past a day cap
}

// SimLadder is what the ladder decided for the simulated hours.
type SimLadder struct {
	TierKey           string `json:"tier_key,omitempty"`
	TierName          string `json:"tier_name,omitempty"`
	NewHost           bool   `json:"new_host,omitempty"`
	Rate              int64  `json:"rate"`
	Asset             string `json:"asset,omitempty"`
	NextTierName      string `json:"next_tier_name,omitempty"`
	NextTierMin       int64  `json:"next_tier_min,omitempty"`
	NextTierRate      int64  `json:"next_tier_rate,omitempty"`
	RemainingDiamonds int64  `json:"remaining_diamonds,omitempty"`
	CapHoursToday     int    `json:"cap_hours_today,omitempty"`
	CappedHours       int    `json:"capped_hours,omitempty"` // simulated hours blocked by the day cap
	Reason            string `json:"reason,omitempty"`       // RATE_NOT_UNLOCKED (no level reached) or LADDER_OFF (group switched off)
}

type SimOutput struct {
	Verified   int64       `json:"verified_ms"`
	Thresholds []int64     `json:"thresholds_reached"`
	Amounts    []SimAmount `json:"amounts"`
	NextMs     int64       `json:"next_threshold_ms"`
	Reason     string      `json:"reason,omitempty"`
	Ladder     *SimLadder  `json:"ladder,omitempty"`
	// DayLimitBlocked: reached intervals the version's max_per_day (or a
	// per-mode day cap) refused (they pay again tomorrow). MaxPerDay echoes
	// the total daily limit applied.
	DayLimitBlocked int `json:"day_limit_blocked,omitempty"`
	MaxPerDay       int `json:"max_per_day,omitempty"`
}

// simLiveMode is the live type the hypothetical session is in. Pure audio or
// pure video lets the mode day caps apply; mixed audio+video is left as 0
// (mode caps need a single reach mode, which a mixed blob does not have).
func simLiveMode(in SimInput) int16 {
	if in.AudioMs > 0 && in.VideoMs == 0 {
		return ModeAudio
	}
	if in.VideoMs > 0 && in.AudioMs == 0 {
		return ModeVideo
	}
	return 0
}

func simModePaidToday(in SimInput, mode int16) int {
	switch mode {
	case ModeAudio:
		if in.AudioPaidToday > 0 || in.VideoPaidToday > 0 {
			return in.AudioPaidToday
		}
		return in.HoursPaidToday
	case ModeVideo:
		if in.AudioPaidToday > 0 || in.VideoPaidToday > 0 {
			return in.VideoPaidToday
		}
		return in.HoursPaidToday
	}
	return 0
}

func Simulate(v store.RewardVersion, in SimInput) (SimOutput, error) {
	p, err := newPolicy(v, store.RewardCampaign{Status: "active"})
	if err != nil {
		return SimOutput{}, err
	}
	var out SimOutput
	if !p.roleAllowed(in.Role) {
		out.Reason = ReasonRoleNotAllowed
		return out, nil
	}
	ver := Verified{AudioMs: in.AudioMs, VideoMs: in.VideoMs}
	ver.Ms = p.scalar(in.AudioMs, in.VideoMs)
	if v.TimeRequirement == TimeSingleSession {
		ver.Ms = in.SessionMs
	}
	out.Verified = ver.Ms
	out.Thresholds = p.ReachedThresholds(in.AlreadyPaid, ver.Ms)

	// Ladder: resolve the level exactly as the issue path would — from
	// diamonds received this period and the account age — then price each
	// reached hour and apply the level's day cap on top of hours already
	// paid today.
	var tr TierResolution
	paidToday := in.HoursPaidToday
	mode := simLiveMode(in)
	modePaid := simModePaidToday(in, mode)
	modeCap := modeDayCap(p, mode)
	if p.HasLadder() {
		age := 3650 * 24 * time.Hour // omitted = long-established account
		if in.AccountAgeDays != nil && *in.AccountAgeDays >= 0 {
			age = time.Duration(*in.AccountAgeDays) * 24 * time.Hour
		}
		tr = p.resolveRateTier(in.ReceivedDiamonds, age)
		lad := &SimLadder{CapHoursToday: tr.Tier.MaxHoursPerDay}
		if tr.Next != nil {
			lad.NextTierName, lad.NextTierMin, lad.NextTierRate, lad.RemainingDiamonds = tr.Next.Name, tr.Next.MinReceived, tr.Next.Amount, tr.Remaining
		}
		if tr.OK {
			lad.TierKey, lad.TierName, lad.NewHost, lad.Asset = tr.Tier.Key, tr.Tier.Name, tr.NewHost, tr.Tier.Asset
			lad.Rate = tierAmount(tr.Tier, in.Role)
		} else if tr.Off {
			lad.Reason = ReasonLadderOff
		} else {
			lad.Reason = ReasonRateNotUnlocked
		}
		out.Ladder = lad
	}
	// The version's own day limit is a count of paid intervals today, the
	// same counter the level cap reads — a 5-minute interval with
	// max_per_day = 2 pays twice (10 minutes) and nothing more that day,
	// however long the host stays live. Per-mode caps refuse further
	// payouts in that live type only (when the sim is a single-mode session).
	out.MaxPerDay = p.MaxPerDay
	var modeBlockedReason string
	for _, th := range out.Thresholds {
		asset, amt, _ := p.Amount(th, in.Role)
		a := SimAmount{ThresholdMs: th, Asset: asset, Amount: amt}
		switch {
		case p.MaxPerDay > 0 && paidToday >= p.MaxPerDay:
			a.Amount, a.Blocked = 0, ReasonMaxPerDay
			out.DayLimitBlocked++
		case modeCap > 0 && modePaid >= modeCap:
			a.Amount, a.Blocked = 0, modeDayReason(mode)
			out.DayLimitBlocked++
			modeBlockedReason = a.Blocked
		case !p.HasLadder():
			paidToday++
			modePaid++
		case !tr.OK:
			a.Asset, a.Amount, a.Blocked = "", 0, out.Ladder.Reason
		case tr.Tier.MaxHoursPerDay > 0 && paidToday >= tr.Tier.MaxHoursPerDay:
			a.Asset, a.Amount, a.Blocked = tr.Tier.Asset, 0, ReasonTierMaxHours
			out.Ladder.CappedHours++
		default:
			a.Asset, a.Amount = tr.Tier.Asset, tierAmount(tr.Tier, in.Role)
			paidToday++
			modePaid++
		}
		out.Amounts = append(out.Amounts, a)
	}
	above := ver.Ms
	if in.AlreadyPaid > above {
		above = in.AlreadyPaid
	}
	out.NextMs = p.NextThreshold(above)
	if len(out.Thresholds) == 0 && out.NextMs > 0 {
		out.Reason = ReasonTimeNotReached
	}
	if out.Reason == "" && p.HasLadder() && !tr.OK && len(out.Thresholds) > 0 {
		out.Reason = out.Ladder.Reason
	}
	if out.Reason == "" && out.DayLimitBlocked > 0 && out.DayLimitBlocked == len(out.Thresholds) {
		if modeBlockedReason != "" {
			out.Reason = modeBlockedReason
		} else {
			out.Reason = ReasonMaxPerDay // every reached interval refused: today's limit was already used up
		}
	}
	return out, nil
}
