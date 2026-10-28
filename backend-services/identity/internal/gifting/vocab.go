// Package gifting is the gifting engine: a bounded service that decides, for
// every gift sent, who may gift whom (eligibility), what happens immediately
// (distribution: receiver, sender cashback, platform, upline relations), and
// records an immutable fact pinned to the policy versions that produced it.
//
// One calculation engine serves the send path, the workers, the admin
// simulator and (later) the reconciler. No other package computes gift money.
//
// Dependency direction: gifting imports the shared store types for the
// wallet ledger, the live hub for publishing, the live-time calendar
// (read-only) and refdata for role names. It never imports rewards,
// broadcast or roles; those reach it through the interfaces in service.go.
package gifting

// Settings keys (seeded in 00060_gifting.sql).
const (
	KeyEnabled             = "gift.enabled"
	KeyReceivingVisibility = "gift.receiving_visibility" // everyone · followers · self
	KeyDefaultNotify       = "gift.default_notify"
	KeyMaxCount            = "gift.max_count"
	KeyChainDepth          = "gift.chain_depth"
	KeyRulesRefreshSec     = "gift.rules_refresh_sec"
	KeySettleBatch         = "gift.settle_batch"
	KeySettleIntervalMs    = "gift.settle_interval_ms"
	KeyOutboxIntervalMs    = "gift.outbox_interval_ms"
	KeyIdemRetentionDays   = "gift.idem_retention_days"
	KeyPartitionDaysAhead  = "gift.partition_days_ahead"
	KeyPlatformFallback    = "gift.platform_fallback"
	// KeyPlatformUserID is shared with the legacy split (gifts.platform_user_id).
	KeyPlatformUserID = "gifts.platform_user_id"
	// KeyLegacyReceiverBps is the pre-engine receiver share; used as the
	// built-in distribution when no policy is active so behaviour is unchanged.
	KeyLegacyReceiverBps = "gifts.receiver_bps"
)

// Policy kinds.
const (
	KindEligibility  = "eligibility"
	KindDistribution = "distribution"
	KindProgram      = "program"
	// KindRandomReward is a weighted chance that part of a gift's value pays
	// back to the sender, on top of the normal split. Optional, scoped like
	// every other kind; with none active a gift's send is unchanged.
	KindRandomReward = "random_reward"
)

// Policy scopes, most specific last.
const (
	ScopeGlobal   = "global"
	ScopeCategory = "category"
	ScopeGift     = "gift"
	// ScopeCategoryExcept applies everywhere except one category (and its
	// sub-categories). Distribution ("where the value goes") only: eligibility
	// and random reward keep the original three scopes. In the resolution
	// chain it sits between the gift/category scopes and global, so a gift
	// inside the excluded category simply falls through to its own rules.
	ScopeCategoryExcept = "category_except"
)

// Policy / version statuses.
const (
	StatusDraft     = "draft"
	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusRetired   = "retired"
)

// Activation modes (how a new version takes over).
const (
	ActivateImmediate   = "immediate"
	ActivateNewPeriods  = "new_periods"
	ActivateNewSessions = "new_sessions"
)

// Distribution targets: who an allocation goes to.
const (
	TargetReceiver     = "receiver"
	TargetSender       = "sender"
	TargetPlatform     = "platform"
	TargetDirectUpline = "direct_upline"
	TargetUplineRole   = "upline_by_role"
	TargetUplineDepth  = "upline_by_depth"
	TargetAnyUpline    = "any_upline"
	TargetPkWinner     = "pk_winner"
	TargetPkLoser      = "pk_loser"
)

// Relations recorded on the ledger row.
const (
	RelationSelf     = "self"
	RelationDirect   = "direct"
	RelationUpline   = "upline"
	RelationPlatform = "platform"
	RelationPk       = "pk"
)

// Fallbacks when a relation target has nobody to pay.
const (
	FallbackPlatform = "platform"
	FallbackReceiver = "receiver"
	FallbackSkip     = "skip"
)

// Assets an allocation can pay in.
const (
	AssetDiamonds = "diamonds"
	AssetCoins    = "coins"
)

// Fact status.
const (
	FactCommitted int16 = 1
	FactReversed  int16 = 2
	FactVoided    int16 = 3
)

// Ledger settle states.
const (
	SettleInline  int16 = 1
	SettlePending int16 = 2
	SettleSettled int16 = 3
	SettleFailed  int16 = 4
	SettleSkipped int16 = 5
)

// Ledger kinds.
const (
	LedgerAllocation int16 = 1
	LedgerReversal   int16 = 2
)

// Directions on projections.
const (
	DirReceived int16 = 1
	DirSent     int16 = 2
)

// Live role of the receiver in the room (fact.live_role).
const (
	LiveRoleNone   int16 = 0
	LiveRoleHost   int16 = 1
	LiveRoleGuest  int16 = 2
	LiveRoleViewer int16 = 3
)

// Live mode (fact.live_mode).
const (
	ModeNone  int16 = 0
	ModeAudio int16 = 1
	ModeVideo int16 = 2
)

// Wallet entry kinds owned by gifting (store.Wallet* 2/3/8 remain in use).
const (
	WalletGiftShare     int16 = 12 // upline / relation share (diamonds)
	WalletGiftCashback  int16 = 13 // sender cashback (coins)
	WalletGiftBonus     int16 = 14 // program bonus (P2)
	WalletGiftReversal  int16 = 15 // compensating entry (P3)
	WalletGiftRandomWin int16 = 16 // random-reward draw win (coins, paid like cashback)
)

// DefaultRandomWinMessage is the win text when a random_reward policy sets
// notify but no custom message. "{coins}" is substituted with the amount.
const DefaultRandomWinMessage = "Lucky! You won {coins} coins back on that gift."

// Condition types. Shared vocabulary with the reward engine where the
// meaning is identical, plus gifting-only ones.
const (
	CondSenderRole    = "SENDER_ROLE"
	CondReceiverRole  = "RECEIVER_ROLE"
	CondUplineRole    = "UPLINE_ROLE"
	CondUplineDepth   = "UPLINE_DEPTH"
	CondSenderLevel   = "SENDER_LEVEL"
	CondReceiverLevel = "RECEIVER_LEVEL"
	CondAccountAge    = "ACCOUNT_AGE"
	CondMinGiftValue  = "MIN_GIFT_VALUE"
	CondMinCount      = "MIN_COUNT"
	CondGiftCategory  = "GIFT_CATEGORY"
	CondGiftID        = "GIFT_ID"
	CondLiveRole      = "LIVE_ROLE"
	CondLiveMode      = "LIVE_MODE"
	CondRoomType      = "ROOM_TYPE"
	CondPkSide        = "PK_SIDE"
	CondTimeWindow    = "TIME_WINDOW"
	CondSentToday     = "SENT_TODAY"
	CondReceivedToday = "RECEIVED_TODAY"
)

// Operators.
const (
	OpGte = "gte"
	OpLte = "lte"
	OpEq  = "eq"
	OpIn  = "in"
)

// Reason codes (structured; every code has English text in Text).
const (
	ReasonOK               = "OK"
	ReasonDisabled         = "GIFTING_DISABLED"
	ReasonSelfGift         = "SELF_GIFT"
	ReasonPairDenied       = "PAIR_DENIED"
	ReasonBlocked          = "BLOCKED"
	ReasonConditionFailed  = "CONDITION_FAILED"
	ReasonRoleNotAllowed   = "ROLE_NOT_ALLOWED"
	ReasonLevelTooLow      = "LEVEL_TOO_LOW"
	ReasonAccountAge       = "ACCOUNT_TOO_NEW"
	ReasonMinValue         = "MIN_VALUE"
	ReasonModeNotAllowed   = "MODE_NOT_ALLOWED"
	ReasonLiveRole         = "LIVE_ROLE_NOT_ALLOWED"
	ReasonPkOnly           = "PK_ONLY"
	ReasonNotInPk          = "NOT_IN_PK"
	ReasonOutsideWindow    = "OUTSIDE_TIME_WINDOW"
	ReasonDailyCap         = "DAILY_CAP"
	ReasonCountCap         = "COUNT_CAP"
	ReasonNoUpline         = "NO_UPLINE"
	ReasonUplineUnqualified = "UPLINE_UNQUALIFIED"
	ReasonInsufficient     = "INSUFFICIENT_FUNDS"
)

// Text is the English description of every code the engine emits. The admin
// console and the apps render these sentences (or their own translations
// keyed by the code), never the raw code.
var Text = map[string]string{
	// reasons
	ReasonOK:                "Allowed.",
	ReasonDisabled:          "Gifting is switched off right now.",
	ReasonSelfGift:          "You cannot send a gift to yourself here.",
	ReasonPairDenied:        "Your role is not allowed to gift this person's role.",
	ReasonBlocked:           "You cannot send gifts to this account.",
	ReasonConditionFailed:   "A gifting condition is not met yet.",
	ReasonRoleNotAllowed:    "This gift is not available for your role.",
	ReasonLevelTooLow:       "Your level is not high enough for this gift yet.",
	ReasonAccountAge:        "Your account is too new for this gift.",
	ReasonMinValue:          "This gift needs a higher amount.",
	ReasonModeNotAllowed:    "This gift is not available in this kind of live.",
	ReasonLiveRole:          "This gift cannot be sent to this person's seat.",
	ReasonPkOnly:            "This gift can only be sent during a PK.",
	ReasonNotInPk:           "This gift cannot be sent during a PK.",
	ReasonOutsideWindow:     "This gift is not available at this time.",
	ReasonDailyCap:          "You have reached today's limit for this gift.",
	ReasonCountCap:          "You can send fewer of this gift at once.",
	ReasonNoUpline:          "No upline to pay; the share went to the fallback.",
	ReasonUplineUnqualified: "The upline did not meet the qualification; the share went to the fallback.",
	ReasonInsufficient:      "You do not have enough coins for this gift.",
	// targets
	TargetReceiver:     "Receiver",
	TargetSender:       "Sender (cashback)",
	TargetPlatform:     "Platform",
	TargetDirectUpline: "Receiver's direct upline",
	TargetUplineRole:   "Receiver's upline with a role",
	TargetUplineDepth:  "Receiver's upline at a depth",
	TargetAnyUpline:    "Every upline of the receiver",
	TargetPkWinner:     "PK winner",
	TargetPkLoser:      "PK loser",
	// conditions
	CondSenderRole:    "Sender's role",
	CondReceiverRole:  "Receiver's role",
	CondUplineRole:    "Receiver's upline role",
	CondUplineDepth:   "Receiver's upline depth",
	CondSenderLevel:   "Sender's gifting level",
	CondReceiverLevel: "Receiver's gifting level",
	CondAccountAge:    "Sender's account age (days)",
	CondMinGiftValue:  "Gift value (coins)",
	CondMinCount:      "Gift count",
	CondGiftCategory:  "Gift category",
	CondGiftID:        "Specific gift",
	CondLiveRole:      "Receiver's seat (host, guest, viewer)",
	CondLiveMode:      "Live mode (audio, video)",
	CondRoomType:      "Room type (live, pk)",
	CondPkSide:        "PK side",
	CondTimeWindow:    "Time of day",
	CondSentToday:     "Sender's coins sent today",
	CondReceivedToday: "Receiver's diamonds received today",
	// operators
	OpGte: "at least",
	OpLte: "at most",
	OpEq:  "exactly",
	OpIn:  "one of",
	// fallbacks (keyed separately: codes overlap with targets)
	"fallback:" + FallbackPlatform: "goes to the platform",
	"fallback:" + FallbackReceiver: "goes to the receiver",
	"fallback:" + FallbackSkip:     "is not paid",
	// activation
	ActivateImmediate:   "applies to every new gift immediately",
	ActivateNewPeriods:  "applies from the next period",
	ActivateNewSessions: "applies from the next live session",
}

// Describe returns the English text for a code (the code itself if unknown).
func Describe(code string) string {
	if t, ok := Text[code]; ok {
		return t
	}
	return code
}

// Vocabulary is what the admin builder renders its pickers from: every code
// with its text, so the dashboard never hardcodes the engine's words.
type Vocabulary struct {
	Targets     []Item `json:"targets"`
	Conditions  []Item `json:"conditions"`
	Operators   []Item `json:"operators"`
	Fallbacks   []Item `json:"fallbacks"`
	Activations []Item `json:"activations"`
	Reasons     []Item `json:"reasons"`
	Assets      []Item `json:"assets"`
	Scopes      []Item `json:"scopes"`
	LiveModes   []Item `json:"live_modes"`
	LiveRoles   []Item `json:"live_roles"`
	RoomTypes   []Item `json:"room_types"`
}

// Item is one code + its English text.
type Item struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

func items(codes ...string) []Item {
	out := make([]Item, 0, len(codes))
	for _, c := range codes {
		out = append(out, Item{Code: c, Text: Describe(c)})
	}
	return out
}

// Vocab is the full vocabulary.
func Vocab() Vocabulary {
	return Vocabulary{
		Targets: items(TargetReceiver, TargetSender, TargetPlatform, TargetDirectUpline, TargetUplineRole,
			TargetUplineDepth, TargetAnyUpline, TargetPkWinner, TargetPkLoser),
		Conditions: items(CondSenderRole, CondReceiverRole, CondUplineRole, CondUplineDepth, CondSenderLevel,
			CondReceiverLevel, CondAccountAge, CondMinGiftValue, CondMinCount, CondGiftCategory, CondGiftID,
			CondLiveRole, CondLiveMode, CondRoomType, CondPkSide, CondTimeWindow, CondSentToday, CondReceivedToday),
		Operators:   items(OpGte, OpLte, OpEq, OpIn),
		Fallbacks: []Item{
			{FallbackPlatform, Describe("fallback:" + FallbackPlatform)},
			{FallbackReceiver, Describe("fallback:" + FallbackReceiver)},
			{FallbackSkip, Describe("fallback:" + FallbackSkip)},
		},
		Activations: items(ActivateImmediate, ActivateNewPeriods, ActivateNewSessions),
		Reasons: items(ReasonDisabled, ReasonSelfGift, ReasonPairDenied, ReasonBlocked, ReasonConditionFailed,
			ReasonRoleNotAllowed, ReasonLevelTooLow, ReasonAccountAge, ReasonMinValue, ReasonModeNotAllowed,
			ReasonLiveRole, ReasonPkOnly, ReasonNotInPk, ReasonOutsideWindow, ReasonDailyCap, ReasonCountCap,
			ReasonNoUpline, ReasonUplineUnqualified, ReasonInsufficient),
		Assets:    []Item{{AssetDiamonds, "Diamonds"}, {AssetCoins, "Coins"}},
		Scopes: []Item{{ScopeGlobal, "Everywhere"}, {ScopeCategory, "One category (and its sub-categories)"}, {ScopeGift, "One gift"},
			{ScopeCategoryExcept, "Everywhere except one category (and its sub-categories)"}},
		LiveModes: []Item{{"audio", "Audio live"}, {"video", "Video live"}},
		LiveRoles: []Item{{"host", "Host"}, {"guest", "Guest on stage"}, {"viewer", "Viewer"}},
		RoomTypes: []Item{{"live", "Normal live"}, {"pk", "PK battle"}},
	}
}
