// Package rewards is the live reward domain: it reads verified live time
// (never writes it), evaluates deployment-wide campaigns composed from the
// vocabulary in this file, and issues rewards into the wallet ledger exactly
// once.
//
// Five concepts are kept strictly apart and never merged:
//
//	LiveTime            how much verified time a person actually spent
//	policy version      what should happen if time and conditions qualify
//	reward_thresholds   has this particular threshold been reached and satisfied
//	reward_ledger       what reward we actually decided and issued
//	wallet_entries      did the asset actually move
//
// reward_progress is a disposable realtime hint. It MUST NOT be consulted to
// determine financial eligibility.
//
// The vocabulary here is owned by the developer and versioned with the code.
// Admins compose campaigns from it in the dashboard; they never write
// expressions. A new primitive is a code change; a new policy never is.
package rewards

import "xani.dev/identity/internal/livetime"

// Roles and modes mirror the time ledger's encoding.
const (
	RoleHost   = livetime.RoleHost
	RoleCohost = livetime.RoleCohost
	ModeAudio  = livetime.ModeAudio
	ModeVideo  = livetime.ModeVideo
)

// Assets are a closed enum: nothing from admin JSON ever reaches SQL.
const (
	AssetCoins    = "coins"
	AssetDiamonds = "diamonds"
	AssetBeans    = "beans"
)

func validAsset(a string) bool { return a == AssetCoins || a == AssetDiamonds || a == AssetBeans }

// Mode rules decide which minutes count toward a threshold.
//
//	audio     audio minutes only
//	video     video minutes only
//	combined  audio + video
//	either    audio >= t OR video >= t   (one reward per threshold)
//	each      audio >= t AND video >= t  (one reward per threshold)
const (
	ModeRuleAudio    = "audio"
	ModeRuleVideo    = "video"
	ModeRuleCombined = "combined"
	ModeRuleEither   = "either"
	ModeRuleEach     = "each"
)

// Time requirements.
//
//	accumulated                  period total
//	single_session               total of one session identity (reconnects inside a broadcast count)
//	accumulated_with_min_session period total counting only sessions >= min_session_ms
const (
	TimeAccumulated       = "accumulated"
	TimeSingleSession     = "single_session"
	TimeAccumulatedMinSes = "accumulated_with_min_session"
)

// Period kinds (keys in periods.go).
const (
	PeriodSession  = "session"
	PeriodDay      = "day"
	PeriodWeek     = "week"
	PeriodMonth    = "month"
	PeriodLifetime = "lifetime"
	PeriodRolling  = "rolling_days"
	// cycle: the campaign's own restart schedule (fixed weekdays, fixed
	// days of the month, or every N days from an anchor). Boundaries are
	// business-day starts like every other period.
	PeriodCycle = "cycle"
)

const (
	RewardFixedLevels = "fixed_levels"
	RewardRepeating   = "repeating"
)

const (
	DeliveryDirect = "direct"
	DeliveryClaim  = "claim"
)

const (
	ClaimImmediate    = "immediate"
	ClaimRelative     = "relative"
	ClaimCalendarDays = "calendar_days"
	ClaimFixedDates   = "fixed_dates"
)

// Change behaviours decide which version a period is judged under.
//
//	new_periods   version active at the period start (default)
//	new_sessions  version active when the session started (MIN segment start)
//	immediate     version active at evaluation time; unresolved thresholds
//	              under the old version are superseded
const (
	BehaviorNewPeriods  = "new_periods"
	BehaviorNewSessions = "new_sessions"
	BehaviorImmediate   = "immediate"
)

// Threshold states (reward_thresholds.status).
const (
	StReached    = "reached"    // verified >= threshold; conditions/limits not yet decided
	StBlocked    = "blocked"    // reached, cannot issue now (reason_code, next_eval_at)
	StEligible   = "eligible"   // conditions + limits passed; issuance not yet completed
	StIssued     = "issued"     // direct wallet credit completed
	StClaimable  = "claimable"  // ledger exists; user must claim
	StClaimed    = "claimed"    // claim wallet transaction completed
	StExpired    = "expired"    // no longer payable
	StSuperseded = "superseded" // unresolved row replaced by a new version
	StCancelled  = "cancelled"  // earned-but-not-issued ledger cancelled by admin
	StReversed   = "reversed"   // financially issued reward reversed
)

// Ledger statuses (reward_ledger.status).
const (
	LedEarned    = "earned"
	LedIssued    = "issued"
	LedClaimable = "claimable"
	LedClaimed   = "claimed"
	LedExpired   = "expired"
	LedCancelled = "cancelled"
)

const (
	EntryEarn     = "earn"
	EntryReversal = "reversal"
	EntryManual   = "manual"
)

// Sources: which driver decided.
const (
	SrcHint      = "hint"
	SrcScheduler = "scheduler"
	SrcSweeper   = "sweeper"
	SrcRepair    = "repair"
	SrcEvent     = "event"
	SrcDirty     = "dirty"
	SrcReconcile = "reconcile"
	SrcManual    = "manual"
	SrcClaim     = "claim"
	SrcAPI       = "api"
)

// Reason codes: every non-reward outcome for a reached threshold carries one.
const (
	ReasonTimeNotReached      = "TIME_NOT_REACHED"
	ReasonRoleNotAllowed      = "ROLE_NOT_ALLOWED"
	ReasonModeNotAllowed      = "MODE_NOT_ALLOWED"
	ReasonMinSessionNotMet    = "MIN_SESSION_NOT_MET"
	ReasonGiftValueNotMet     = "GIFT_VALUE_NOT_MET"
	ReasonGiftCountNotMet     = "GIFT_COUNT_NOT_MET"
	ReasonUniqueGiftersNotMet = "UNIQUE_GIFTERS_NOT_MET"
	ReasonSentNotMet          = "SENT_NOT_MET"
	ReasonQualifiedDaysNotMet = "QUALIFIED_DAYS_NOT_MET"
	ReasonAccountAge          = "ACCOUNT_AGE"
	ReasonUserRole            = "USER_ROLE"
	ReasonRoleDaysNotMet      = "ROLE_DAYS_NOT_MET" // the USER_ROLE_DAYS tenure window (min/max days holding a role) is not satisfied
	ReasonFaceNotVerified     = "FACE_NOT_VERIFIED" // the rule needs an approved face identity and the account has none
	ReasonPurchaseNotMet      = "PURCHASE_NOT_MET"  // lifetime coins bought (system + seller) below the required minimum
	ReasonConditionFailed     = "CONDITION_FAILED"
	ReasonMaxTotal            = "MAX_TOTAL"
	ReasonMaxPerDay           = "MAX_PER_DAY"
	ReasonMaxPerDayAudio      = "MAX_PER_DAY_AUDIO" // audio-only share of the daily cap used up
	ReasonMaxPerDayVideo      = "MAX_PER_DAY_VIDEO" // video-only share of the daily cap used up
	ReasonMaxPerWeek          = "MAX_PER_WEEK"
	ReasonMaxPerMonth         = "MAX_PER_MONTH"
	ReasonMinInterval         = "MIN_INTERVAL"
	ReasonPolicyDisabled      = "POLICY_DISABLED"
	ReasonVersionSuperseded   = "VERSION_SUPERSEDED"
	ReasonHistoricalExcluded  = "HISTORICAL_EXCLUDED"
	ReasonHistoricalNoPolicy  = "HISTORICAL_NO_POLICY"
	ReasonConditionExpired    = "CONDITION_EXPIRED"
	ReasonClaimNotOpen        = "CLAIM_WINDOW_NOT_OPEN"
	ReasonClaimExpired        = "CLAIM_WINDOW_EXPIRED"
	ReasonWalletFailed        = "WALLET_FAILED"
	ReasonDuplicatePrevented  = "DUPLICATE_PREVENTED"
	// Per-level rules (migration 00068).
	ReasonLevelMaxTotal       = "LEVEL_MAX_TOTAL"
	ReasonLevelMaxPerDay      = "LEVEL_MAX_PER_DAY"
	ReasonLevelMaxPerWeek     = "LEVEL_MAX_PER_WEEK"
	ReasonLevelMaxPerMonth    = "LEVEL_MAX_PER_MONTH"
	ReasonLevelSchedule       = "LEVEL_SCHEDULE"
	ReasonLevelPreviousUnpaid = "LEVEL_PREVIOUS_UNPAID"
	// Gift-level ladder (migration 00069).
	ReasonRateNotUnlocked = "RATE_NOT_UNLOCKED" // no tier unlocked for this hour yet
	ReasonTierMaxHours    = "TIER_MAX_HOURS"    // the tier's paid hours for today are used up
	ReasonLadderOff       = "LADDER_OFF"        // the group that would pay this hour is switched off (migration 00072)
	// Seat / peer-campaign gates (zevolive host vs cohost).
	ReasonHostSeatPriority     = "HOST_SEAT_PRIORITY"      // live as host — cohost-only campaigns do not pay
	ReasonPeerHostLimitReached = "PEER_HOST_LIMIT_REACHED" // host campaign already at its period/day limit
	ReasonReachPriorDay        = "REACH_PRIOR_DAY"         // hour completed on a prior business day; not paid after day-cap rollover
)

// Condition types. Each declares the operators, windows and dirty mask it
// uses; the validator rejects anything else.
const (
	CondSessionTime      = "SESSION_TIME"
	CondLiveRole         = "LIVE_ROLE"
	CondLiveMode         = "LIVE_MODE"
	CondUserRole         = "USER_ROLE"
	CondRoleDays         = "USER_ROLE_DAYS" // days the account has held a platform role (leaf lists the roles; gte = held at least N days, lte = within the first N days of holding it)
	CondAccountAge       = "ACCOUNT_AGE"
	CondFaceVerified     = "FACE_VERIFIED" // the account's face identity is approved (face_identities.status = verified)
	// CondPurchasedCoins: lifetime coins the account bought — system recharge
	// (wallet top-up) and/or seller recharge. No time window; set the number
	// to 1 for "has ever purchased", or higher for a minimum spend gate.
	CondPurchasedCoins   = "PURCHASED_COINS"
	CondReceivedValue    = "RECEIVED_GIFT_VALUE"
	CondReceivedCount    = "RECEIVED_GIFT_COUNT"
	CondUniqueGifters    = "UNIQUE_GIFTERS"
	CondSentValue        = "SENT_GIFT_VALUE"
	CondSentCount        = "SENT_GIFT_COUNT"
	CondUniqueRecipients = "UNIQUE_RECIPIENTS"
	CondQualifiedDays    = "QUALIFIED_DAYS"
	// CondPeerHostLimitOpen: on a cohost-paying campaign — require that the
	// user's host-paying campaigns still have remaining capacity this period
	// (day/total caps). Dashboard on/off: add or remove this boolean leaf.
	CondPeerHostLimitOpen = "PEER_HOST_LIMIT_OPEN"
)

// Operators.
const (
	OpGte = "gte"
	OpLte = "lte"
	OpEq  = "eq"
	OpIn  = "in"
)

// Windows a condition can look at.
const (
	WinPeriod        = "period"
	WinCurrentDay    = "current_day"
	WinCalendarWeek  = "calendar_week"
	WinCalendarMonth = "calendar_month"
	WinLifetime      = "lifetime"
	WinRollingHours  = "rolling_hours"
	WinRollingDays   = "rolling_days"
)

// Dirty masks: which condition family changed for a user.
const (
	DirtyGiftsReceived = 1 << 0
	DirtyGiftsSent     = 1 << 1
	DirtyRole          = 1 << 2
	DirtyPolicy        = 1 << 3
	DirtyTime          = 1 << 4
	DirtyFace          = 1 << 5 // face identity approved (mirrored by store.RewardDirtyFace; raised by Service.FaceVerified)
	DirtyPurchase      = 1 << 6 // coins bought via system recharge or seller receive (mirrored by store.RewardDirtyPurchase)
	DirtyAll           = DirtyGiftsReceived | DirtyGiftsSent | DirtyRole | DirtyPolicy | DirtyTime | DirtyFace | DirtyPurchase
)

// condSpec is the registry row for one condition type.
type condSpec struct {
	ops        []string
	windows    []string
	dirty      int
	numeric    bool // value is a number
	flag       bool // value is the boolean true: "the account must have this"
	roleList   bool // the leaf also names platform roles (`roles`): the number is judged against those grants
	reason     string
	needsGifts bool
}

var condRegistry = map[string]condSpec{
	CondSessionTime:      {ops: []string{OpGte}, windows: []string{WinPeriod}, dirty: DirtyTime, numeric: true, reason: ReasonMinSessionNotMet},
	CondLiveRole:         {ops: []string{OpIn, OpEq}, windows: []string{WinPeriod}, dirty: DirtyTime, reason: ReasonRoleNotAllowed},
	CondLiveMode:         {ops: []string{OpIn, OpEq}, windows: []string{WinPeriod}, dirty: DirtyTime, reason: ReasonModeNotAllowed},
	CondUserRole:         {ops: []string{OpIn, OpEq}, windows: []string{WinPeriod}, dirty: DirtyRole, reason: ReasonUserRole},
	CondRoleDays:         {ops: []string{OpGte, OpLte}, windows: []string{WinPeriod}, dirty: DirtyRole, numeric: true, roleList: true, reason: ReasonRoleDaysNotMet},
	CondAccountAge:       {ops: []string{OpGte, OpLte}, windows: []string{WinPeriod}, dirty: DirtyTime, numeric: true, reason: ReasonAccountAge},
	CondFaceVerified:     {ops: []string{OpEq}, windows: []string{WinPeriod}, dirty: DirtyFace, flag: true, reason: ReasonFaceNotVerified},
	CondPurchasedCoins:   {ops: []string{OpGte, OpLte}, windows: []string{WinLifetime}, dirty: DirtyPurchase, numeric: true, reason: ReasonPurchaseNotMet},
	CondReceivedValue:    {ops: []string{OpGte, OpLte}, windows: allGiftWindows, dirty: DirtyGiftsReceived, numeric: true, reason: ReasonGiftValueNotMet, needsGifts: true},
	CondReceivedCount:    {ops: []string{OpGte, OpLte}, windows: allGiftWindows, dirty: DirtyGiftsReceived, numeric: true, reason: ReasonGiftCountNotMet, needsGifts: true},
	CondUniqueGifters:    {ops: []string{OpGte}, windows: allGiftWindows, dirty: DirtyGiftsReceived, numeric: true, reason: ReasonUniqueGiftersNotMet, needsGifts: true},
	CondSentValue:        {ops: []string{OpGte, OpLte}, windows: allGiftWindows, dirty: DirtyGiftsSent, numeric: true, reason: ReasonSentNotMet, needsGifts: true},
	CondSentCount:        {ops: []string{OpGte, OpLte}, windows: allGiftWindows, dirty: DirtyGiftsSent, numeric: true, reason: ReasonSentNotMet, needsGifts: true},
	CondUniqueRecipients: {ops: []string{OpGte}, windows: allGiftWindows, dirty: DirtyGiftsSent, numeric: true, reason: ReasonSentNotMet, needsGifts: true},
	CondQualifiedDays:    {ops: []string{OpGte}, windows: []string{WinPeriod, WinCalendarWeek, WinCalendarMonth}, dirty: DirtyTime, numeric: true, reason: ReasonQualifiedDaysNotMet},
	CondPeerHostLimitOpen: {ops: []string{OpEq}, windows: []string{WinPeriod}, dirty: DirtyPolicy, flag: true, reason: ReasonPeerHostLimitReached},
}

var allGiftWindows = []string{WinPeriod, WinCurrentDay, WinCalendarWeek, WinCalendarMonth, WinLifetime, WinRollingHours, WinRollingDays}

// ConditionTypes lists the registry for the dashboard editor.
func ConditionTypes() []map[string]any {
	out := make([]map[string]any, 0, len(condRegistry))
	for _, t := range []string{CondSessionTime, CondLiveRole, CondLiveMode, CondUserRole, CondRoleDays, CondAccountAge, CondFaceVerified, CondPurchasedCoins, CondReceivedValue, CondReceivedCount, CondUniqueGifters, CondSentValue, CondSentCount, CondUniqueRecipients, CondQualifiedDays, CondPeerHostLimitOpen} {
		sp := condRegistry[t]
		out = append(out, map[string]any{"type": t, "ops": sp.ops, "windows": sp.windows, "numeric": sp.numeric, "boolean": sp.flag, "roles": sp.roleList})
	}
	return out
}

// Vocabulary is everything the dashboard editor needs to render its
// controls: the words come from code, never typed by an operator.
func Vocabulary() map[string]any {
	return map[string]any{
		"roles":             []map[string]any{{"id": RoleHost, "name": "host"}, {"id": RoleCohost, "name": "cohost"}},
		"assets":            []string{AssetCoins, AssetDiamonds, AssetBeans},
		"mode_rules":        []string{ModeRuleAudio, ModeRuleVideo, ModeRuleCombined, ModeRuleEither, ModeRuleEach},
		"time_requirements": []string{TimeAccumulated, TimeSingleSession, TimeAccumulatedMinSes},
		"period_kinds":      []string{PeriodSession, PeriodDay, PeriodWeek, PeriodMonth, PeriodLifetime, PeriodRolling, PeriodCycle},
		"weekdays": []map[string]any{{"id": 0, "name": "sunday"}, {"id": 1, "name": "monday"}, {"id": 2, "name": "tuesday"}, {"id": 3, "name": "wednesday"},
			{"id": 4, "name": "thursday"}, {"id": 5, "name": "friday"}, {"id": 6, "name": "saturday"}},
		"level_reasons":    []string{ReasonLevelMaxTotal, ReasonLevelMaxPerDay, ReasonLevelMaxPerWeek, ReasonLevelMaxPerMonth, ReasonLevelSchedule, ReasonLevelPreviousUnpaid},
		"tier_kinds":       []string{TierWeekly, TierNewHost},
		"tier_reasons":     []string{ReasonRateNotUnlocked, ReasonTierMaxHours},
		"reward_modes":     []string{RewardFixedLevels, RewardRepeating},
		"deliveries":       []string{DeliveryDirect, DeliveryClaim},
		"claim_rules":      []string{ClaimImmediate, ClaimRelative, ClaimCalendarDays, ClaimFixedDates},
		"change_behaviors": []string{BehaviorNewPeriods, BehaviorNewSessions, BehaviorImmediate},
		"threshold_states": []string{StReached, StBlocked, StEligible, StIssued, StClaimable, StClaimed, StExpired, StSuperseded, StCancelled, StReversed},
		"ledger_statuses":  []string{LedEarned, LedIssued, LedClaimable, LedClaimed, LedExpired, LedCancelled},
		"sources":          []string{SrcHint, SrcScheduler, SrcSweeper, SrcEvent, SrcDirty, SrcReconcile, SrcRepair, SrcManual, SrcClaim, SrcAPI},
		"conditions":       ConditionTypes(),
		"condition_limits": map[string]int{"depth": maxCondDepth, "groups": maxCondGroups, "leaves": maxCondLeaves},
		"finding_kinds": []string{FindTimePassNoThreshold, FindEligibleNotIssued, FindLateIssue, FindLedgerNoWallet, FindWalletNoLedger,
			FindClaimedNoClaim, FindAmountMismatch, FindVersionMismatch, FindOverLimit, FindCounterDrift, FindProjectionDrift,
			FindSegmentOverlap, FindStuckOutbox, FindStuckPending, FindClaimExpired, FindRewardBeforeReach,
			FindWrongTier, FindPeriodMismatch, FindProgressDrift},
		"sla_ms": map[string]int64{"realtime": RealtimeSLAms, "worst_case": WorstCaseSLAms},
	}
}

// Limits on the condition tree: an editor, not a programming language.
const (
	maxCondDepth  = 3
	maxCondGroups = 10
	maxCondLeaves = 20
)

// Settings keys (developer defaults seeded by migration 00058).
const (
	KeyEnabled              = "reward.enabled"
	KeyEventLagSec          = "reward.event_lag_sec"
	KeySweeperIntervalSec   = "reward.sweeper_interval_sec"
	KeyDirtyDebounceMs      = "reward.dirty_debounce_ms"
	KeySchedulerBackoff     = "reward.scheduler_backoff_sec"
	KeyProcessingGraceMs    = "reward.processing_grace_ms"
	KeyReconcileRecent      = "reward.reconcile_recent_days"
	KeyReconcileDeep        = "reward.reconcile_deep_days"
	KeyRepairPerSec         = "reward.repair_per_sec"
	KeyRepairMaxBatch       = "reward.repair_max_batch"
	KeyMaxActiveCampaigns   = "reward.max_active_campaigns"
	KeyMaxLevels            = "reward.max_levels"
	KeyRollingMaxDays       = "reward.rolling_window_max_days"
	KeyMetricsMode          = "reward.metrics_mode"
	KeyRetentionDirtyDays   = "reward.retention_dirty_days"
	KeyHintChannelSize      = "reward.hint_channel_size"
	KeyReconcileIntervalSec = "reward.reconcile_interval_sec"
	// Migration 00069.
	KeyHistoryMaxDays        = "reward.history_max_days"
	KeyProgressStaleSec      = "reward.progress_stale_sec"
	KeyReconcilePerSec       = "reward.reconcile_per_sec"
	KeyRetentionOutboxDays   = "reward.retention_outbox_days"
	KeyRetentionFindingsDays = "reward.retention_findings_days"
	KeyPurgeIntervalSec      = "reward.purge_interval_sec"
	// Migration 00071: when the daily gift cache started carrying the
	// receiver's diamonds. Ladder windows starting earlier read the gift
	// ledger instead; after one full cycle this never fires again.
	KeyLadderDiamondsSince = "reward.ladder_diamonds_since"
)

// Finding kinds (reconciler).
const (
	FindTimePassNoThreshold = "TIME_PASS_NO_THRESHOLD"
	FindEligibleNotIssued   = "ELIGIBLE_NOT_ISSUED"
	FindLateIssue           = "LATE_ISSUE"
	FindLedgerNoWallet      = "LEDGER_NO_WALLET"
	FindWalletNoLedger      = "WALLET_NO_LEDGER"
	FindClaimedNoClaim      = "CLAIMED_NO_CLAIM"
	FindAmountMismatch      = "AMOUNT_MISMATCH"
	FindVersionMismatch     = "VERSION_MISMATCH"
	FindOverLimit           = "OVER_LIMIT"
	FindCounterDrift        = "COUNTER_DRIFT"
	FindProjectionDrift     = "PROJECTION_DRIFT"
	FindSegmentOverlap      = "SEGMENT_OVERLAP"
	FindStuckOutbox         = "STUCK_OUTBOX"
	FindStuckPending        = "STUCK_PENDING"
	FindClaimExpired        = "CLAIM_EXPIRED"
	FindRewardBeforeReach   = "REWARD_BEFORE_THRESHOLD"
	// Gift-level ladder replay (migration 00069).
	FindWrongTier      = "WRONG_TIER"        // the tier recorded does not match the ladder for the recorded inputs
	FindPeriodMismatch = "PERIOD_MISMATCH"   // ledger period_key is not the period containing reached_at
	FindProgressDrift  = "PROGRESS_MISMATCH" // stored snapshot disagrees with a fresh dry-run
)

// Outbox channels.
const (
	ChanPush  = "push"
	ChanNotic = "notice"
	ChanToast = "live_toast"
)

// Timing SLA: a direct reward is credited within RealtimeSLA of the verified
// threshold in the normal path and never later than WorstCaseSLA while the
// session is open. Anything slower is a LATE_ISSUE finding.
const (
	RealtimeSLAms  = 5_000
	WorstCaseSLAms = 60_000
)
