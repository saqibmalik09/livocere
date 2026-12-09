package gifting

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Condition is one check. Value/Values/From/To are used by type:
//
//	SENDER_ROLE, RECEIVER_ROLE, UPLINE_ROLE, GIFT_CATEGORY, GIFT_ID: op in, Values = ids
//	SENDER_LEVEL, RECEIVER_LEVEL, ACCOUNT_AGE, MIN_GIFT_VALUE, MIN_COUNT, UPLINE_DEPTH,
//	SENT_TODAY, RECEIVED_TODAY: op gte|lte|eq, Value
//	LIVE_ROLE, LIVE_MODE, ROOM_TYPE, PK_SIDE: op in, Texts = codes
//	TIME_WINDOW: From/To "HH:MM" (UTC business clock), wraps midnight when To < From
type Condition struct {
	Type   string   `json:"type"`
	Op     string   `json:"op,omitempty"`
	Value  int64    `json:"value,omitempty"`
	Values []int64  `json:"values,omitempty"`
	Texts  []string `json:"texts,omitempty"`
	From   string   `json:"from,omitempty"`
	To     string   `json:"to,omitempty"`
}

// RolePair allows senders holding any of SenderRoles to gift receivers
// holding any of ReceiverRoles. Empty side = any role (including none).
type RolePair struct {
	SenderRoles   []int16 `json:"sender_roles"`
	ReceiverRoles []int16 `json:"receiver_roles"`
}

// Notify is where a gift is announced. Nil fields inherit.
type Notify struct {
	Chat         *bool `json:"chat,omitempty"`
	System       *bool `json:"system,omitempty"`
	PushSender   *bool `json:"push_sender,omitempty"`
	PushReceiver *bool `json:"push_receiver,omitempty"`
}

// EligibilityBody is "who may send this to whom, when". Every field is a
// pointer: nil inherits from the next wider scope (gift → categories →
// parent categories → global → built-in default).
type EligibilityBody struct {
	Pairs          *[]RolePair  `json:"pairs,omitempty"`            // empty list = anyone to anyone
	AllowSelf      *bool        `json:"allow_self,omitempty"`       // default true (legacy behaviour)
	LiveModes      *[]string    `json:"live_modes,omitempty"`       // audio · video; empty = any
	LiveRoles      *[]string    `json:"live_roles,omitempty"`       // host · guest · viewer; empty = any
	RoomTypes      *[]string    `json:"room_types,omitempty"`       // live · pk; empty = any
	Conditions     *[]Condition `json:"conditions,omitempty"`       // all must pass
	MaxCount       *int         `json:"max_count,omitempty"`        // per send
	DailyCapCoins  *int64       `json:"daily_cap_coins,omitempty"`  // sender, this gift, business day; 0 = none
	HideWhenLocked *bool        `json:"hide_when_locked,omitempty"` // false = show locked with reason
	Notify         *Notify      `json:"notify,omitempty"`
}

// Allocation is one slice of a gift's distributable value.
//
//	Bps or Fixed (value units) — one of them. Asset defaults: diamonds, except
//	target sender which pays coins. RoleID for upline_by_role, Depth for
//	upline_by_depth, BpsByDepth for any_upline (index 0 = direct upline).
//	Qualify: conditions the beneficiary must meet; Fallback when nobody
//	qualifies (platform · receiver · skip).
type Allocation struct {
	Target     string      `json:"target"`
	Label      string      `json:"label,omitempty"`
	Bps        int         `json:"bps,omitempty"`
	Fixed      int64       `json:"fixed,omitempty"`
	Asset      string      `json:"asset,omitempty"`
	RoleID     int16       `json:"role_id,omitempty"`
	Depth      int         `json:"depth,omitempty"`
	BpsByDepth []int       `json:"bps_by_depth,omitempty"`
	Fallback   string      `json:"fallback,omitempty"`
	Qualify    []Condition `json:"qualify,omitempty"`
	// MaxDiamonds caps one allocation per gift (0 = none).
	MaxDiamonds int64 `json:"max_diamonds,omitempty"`
}

// DistributionBody is "what happens to the value, immediately".
type DistributionBody struct {
	Allocations *[]Allocation `json:"allocations,omitempty"`
	Remainder   *string       `json:"remainder,omitempty"` // platform · receiver (default platform)
}

// maxRandomRewardBps bounds any one tier's payout: 400× the gift (4_000_000
// bps). House-funded policies can actually pay that; without house funding a
// win is still clamped to the sender's leftover platform share.
const maxRandomRewardBps = 4_000_000

// Bounds for the running band. They are sanity rails on what an admin can
// type. Without house funding a payout is still capped by the platform's
// own accumulated share, so a fat-fingered ceiling cannot drain the
// receiver. With house funding the numbers here are the real ceiling.
const (
	// A quarter is the longest window worth keeping warm; past that the
	// per-sender day rows stop being a cheap range scan.
	maxRandomRewardWindowDays = 90
	// 400× of coins sent. Matches the per-tier ceiling so a jackpot of
	// 400× is not immediately crushed by the window return cap.
	maxRandomRewardReturnBps = 4_000_000
	// Holding winnings for more than this many gifts stops reading as a
	// bonus and starts reading as a bug.
	maxRandomRewardAccumGifts = 1_000
)

// RandomRewardTier is one weighted outcome of the draw on a gift: Bps of the
// gift's distributable value paid back to the sender (0 = no win this
// round), Weight relative to the other tiers (the draw is weighted, not a
// flat chance per tier).
type RandomRewardTier struct {
	Label  string `json:"label,omitempty"`
	Bps    int    `json:"bps"`
	Weight int    `json:"weight"`
}

// RandomRewardBody configures a weighted chance-of-return for gifts in this
// scope (global → category → gift, the same chain eligibility and
// distribution walk). Nil fields inherit from the next wider scope; Tiers is
// all-or-nothing — a scope that sets it replaces the wider scope's whole
// table, the same rule Distribution.Allocations follows. No active policy
// anywhere in the chain means the draw never runs for that gift.
type RandomRewardBody struct {
	Tiers *[]RandomRewardTier `json:"tiers,omitempty"`
	// MaxBps hard-caps any one tier's payout (and any inherited tier above
	// it); 0/unset = the built-in 400× ceiling.
	MaxBps *int `json:"max_bps,omitempty"`
	// PerUserDayCoins caps one sender's total winnings per business day
	// across every gift this policy covers; 0 = no cap.
	PerUserDayCoins *int64 `json:"per_user_day_coins,omitempty"`
	// PlatformGuardBps is the slice of the gift's value the platform always
	// keeps; a win is clamped so it never dips into this floor. Default 2000
	// (20%).
	PlatformGuardBps *int `json:"platform_guard_bps,omitempty"`
	// Notify tells the sender they won (default true); Message is the text
	// shown, "{coins}" substituted with the amount (default built-in text).
	Notify  *bool   `json:"notify,omitempty"`
	Message *string `json:"message,omitempty"`
	// BannerKey is a catalog media key (PNG/WebP with a transparent circle on
	// the left for the winner's face and an empty bar for the win text).
	// BannerActive must also be true for the app to use it; when either is
	// off, clients keep the plain toast. Nil inherits the wider scope.
	BannerKey    *string `json:"banner_key,omitempty"`
	BannerActive *bool   `json:"banner_active,omitempty"`

	// --- Running band -------------------------------------------------
	//
	// Setting any one of the four below switches this scope from "every
	// gift is its own independent draw" to "a sender's gifts are judged
	// together over a window". Leave all four unset and the engine takes
	// exactly the path it took before they existed: one draw per gift, no
	// extra read, no extra write.
	//
	// The band is measured in coins sent versus coins won, so it does not
	// drift when the coin/diamond conversion changes.

	// WindowDays is how many business days the band looks back over,
	// today included. 0/unset = 1 (today only). The window is also what
	// MaxReturnBps and MaxLossBps are measured across.
	WindowDays *int `json:"window_days,omitempty"`
	// MaxReturnBps caps a sender's winnings across the window at this share
	// of what they sent in it — "never more than 140% back" is 14000. 0 =
	// no ceiling beyond the funding limit below.
	MaxReturnBps *int `json:"max_return_bps,omitempty"`
	// MaxLossBps is the most of their own sending a sender may be down over
	// the window — "never worse than 30% down" is 3000. The engine tops
	// them up toward it on later gifts. 0 = no floor, which is how every
	// existing policy behaves.
	//
	// A top-up is still funded like any other win (see the funding note on
	// PlatformGuardBps): if the platform's accumulated share of this
	// sender's gifts cannot cover the gap, the sender is only brought as
	// close to the floor as that share allows. The floor is a promise the
	// platform's own slice has to be able to keep.
	MaxLossBps *int `json:"max_loss_bps,omitempty"`
	// AccumulateMinCoins / AccumulateMinGifts hold winnings back instead of
	// paying a few coins on every gift: the draw still runs each time, but
	// the result banks until the bank reaches MinCoins *or* MinGifts gifts
	// have passed, whichever comes first, and is then paid as one win. Both
	// 0 = pay every gift immediately. This is also what lets a payout
	// exceed any single gift's platform share, since the bank is funded by
	// every gift in the window rather than the one being sent.
	AccumulateMinCoins *int64 `json:"accumulate_min_coins,omitempty"`
	AccumulateMinGifts *int   `json:"accumulate_min_gifts,omitempty"`
	// HouseFunded pays the drawn multiple of coins the sender just spent,
	// from the platform, instead of clamping the win to this sender's
	// leftover platform share. Off (the default, and every policy written
	// before this field existed) keeps the original funding rule. A 400×
	// jackpot on a cheap gift is only possible with this on.
	HouseFunded *bool `json:"house_funded,omitempty"`
}

// ParseEligibility decodes and validates a body.
func ParseEligibility(raw json.RawMessage) (EligibilityBody, error) {
	var b EligibilityBody
	if len(raw) == 0 {
		return b, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return b, fmt.Errorf("eligibility: %w", err)
	}
	return b, ValidateEligibility(b)
}

// ParseDistribution decodes and validates a body.
func ParseDistribution(raw json.RawMessage) (DistributionBody, error) {
	var b DistributionBody
	if len(raw) == 0 {
		return b, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return b, fmt.Errorf("distribution: %w", err)
	}
	return b, ValidateDistribution(b)
}

// ParseRandomReward decodes and validates a body.
func ParseRandomReward(raw json.RawMessage) (RandomRewardBody, error) {
	var b RandomRewardBody
	if len(raw) == 0 {
		return b, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&b); err != nil {
		return b, fmt.Errorf("random_reward: %w", err)
	}
	return b, ValidateRandomReward(b)
}

var (
	validModes  = map[string]bool{"audio": true, "video": true}
	validLRoles = map[string]bool{"host": true, "guest": true, "viewer": true}
	validRooms  = map[string]bool{"live": true, "pk": true}
	validSides  = map[string]bool{"left": true, "right": true}
)

// ValidateEligibility rejects bodies the engine cannot evaluate.
func ValidateEligibility(b EligibilityBody) error {
	if b.LiveModes != nil {
		for _, m := range *b.LiveModes {
			if !validModes[m] {
				return fmt.Errorf("live_modes: unknown %q", m)
			}
		}
	}
	if b.LiveRoles != nil {
		for _, r := range *b.LiveRoles {
			if !validLRoles[r] {
				return fmt.Errorf("live_roles: unknown %q", r)
			}
		}
	}
	if b.RoomTypes != nil {
		for _, r := range *b.RoomTypes {
			if !validRooms[r] {
				return fmt.Errorf("room_types: unknown %q", r)
			}
		}
	}
	if b.MaxCount != nil && (*b.MaxCount < 1 || *b.MaxCount > 9999) {
		return errors.New("max_count: 1–9999")
	}
	if b.DailyCapCoins != nil && *b.DailyCapCoins < 0 {
		return errors.New("daily_cap_coins: must be ≥ 0")
	}
	if b.Conditions != nil {
		for i, c := range *b.Conditions {
			if err := validateCondition(c); err != nil {
				return fmt.Errorf("conditions[%d]: %w", i, err)
			}
		}
	}
	return nil
}

func validateCondition(c Condition) error {
	switch c.Type {
	case CondSenderRole, CondReceiverRole, CondUplineRole, CondGiftCategory, CondGiftID:
		if len(c.Values) == 0 {
			return fmt.Errorf("%s: needs values", c.Type)
		}
	case CondSenderLevel, CondReceiverLevel, CondAccountAge, CondMinGiftValue, CondMinCount, CondUplineDepth, CondSentToday, CondReceivedToday:
		if c.Op != OpGte && c.Op != OpLte && c.Op != OpEq {
			return fmt.Errorf("%s: op must be gte, lte or eq", c.Type)
		}
		if c.Value < 0 {
			return fmt.Errorf("%s: value must be ≥ 0", c.Type)
		}
	case CondLiveRole:
		return validTexts(c, validLRoles)
	case CondLiveMode:
		return validTexts(c, validModes)
	case CondRoomType:
		return validTexts(c, validRooms)
	case CondPkSide:
		return validTexts(c, validSides)
	case CondTimeWindow:
		if _, ok := parseHHMM(c.From); !ok {
			return errors.New("TIME_WINDOW: from must be HH:MM")
		}
		if _, ok := parseHHMM(c.To); !ok {
			return errors.New("TIME_WINDOW: to must be HH:MM")
		}
	default:
		return fmt.Errorf("unknown condition %q", c.Type)
	}
	return nil
}

func validTexts(c Condition, ok map[string]bool) error {
	if len(c.Texts) == 0 {
		return fmt.Errorf("%s: needs texts", c.Type)
	}
	for _, t := range c.Texts {
		if !ok[t] {
			return fmt.Errorf("%s: unknown %q", c.Type, t)
		}
	}
	return nil
}

func parseHHMM(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	h := int(s[0]-'0')*10 + int(s[1]-'0')
	m := int(s[3]-'0')*10 + int(s[4]-'0')
	if s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' || s[3] < '0' || s[3] > '9' || s[4] < '0' || s[4] > '9' {
		return 0, false
	}
	if h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// ValidateDistribution rejects plans that cannot sum, pay, or settle.
func ValidateDistribution(b DistributionBody) error {
	if b.Remainder != nil && *b.Remainder != FallbackPlatform && *b.Remainder != FallbackReceiver {
		return errors.New("remainder: platform or receiver")
	}
	if b.Allocations == nil {
		return nil
	}
	total := 0
	seenReceiver := false
	for i, a := range *b.Allocations {
		pfx := fmt.Sprintf("allocations[%d] (%s)", i, a.Target)
		switch a.Target {
		case TargetReceiver:
			seenReceiver = true
		case TargetSender, TargetPlatform, TargetDirectUpline, TargetPkWinner, TargetPkLoser:
		case TargetUplineRole:
			if a.RoleID <= 0 {
				return errors.New(pfx + ": needs role_id")
			}
		case TargetUplineDepth:
			if a.Depth < 1 || a.Depth > 32 {
				return errors.New(pfx + ": depth 1–32")
			}
		case TargetAnyUpline:
			if len(a.BpsByDepth) == 0 || len(a.BpsByDepth) > 32 {
				return errors.New(pfx + ": bps_by_depth 1–32 entries")
			}
			for _, v := range a.BpsByDepth {
				if v < 0 || v > 10_000 {
					return errors.New(pfx + ": bps_by_depth entries 0–10000")
				}
				total += v
			}
		default:
			return fmt.Errorf("%s: unknown target", pfx)
		}
		if a.Target != TargetAnyUpline {
			if a.Bps < 0 || a.Bps > 10_000 {
				return errors.New(pfx + ": bps 0–10000")
			}
			if a.Fixed < 0 {
				return errors.New(pfx + ": fixed must be ≥ 0")
			}
			if a.Bps == 0 && a.Fixed == 0 {
				return errors.New(pfx + ": needs bps or fixed")
			}
			if a.Bps > 0 && a.Fixed > 0 {
				return errors.New(pfx + ": bps or fixed, not both")
			}
			total += a.Bps
		}
		if a.Asset != "" && a.Asset != AssetDiamonds && a.Asset != AssetCoins {
			return errors.New(pfx + ": asset diamonds or coins")
		}
		if a.Target == TargetSender && a.Asset == AssetDiamonds {
			return errors.New(pfx + ": sender cashback pays coins")
		}
		if a.Fallback != "" && a.Fallback != FallbackPlatform && a.Fallback != FallbackReceiver && a.Fallback != FallbackSkip {
			return errors.New(pfx + ": fallback platform, receiver or skip")
		}
		if a.MaxDiamonds < 0 {
			return errors.New(pfx + ": max_diamonds must be ≥ 0")
		}
		for j, q := range a.Qualify {
			if err := validateCondition(q); err != nil {
				return fmt.Errorf("%s qualify[%d]: %w", pfx, j, err)
			}
		}
	}
	if total > 10_000 {
		return fmt.Errorf("allocations sum to %d bps; the maximum is 10000 (100%%)", total)
	}
	if !seenReceiver {
		return errors.New("a receiver allocation is required (it may be 0 bps only if you really mean it: add it explicitly)")
	}
	return nil
}

// ValidateRandomReward rejects bodies the engine cannot draw from safely.
func ValidateRandomReward(b RandomRewardBody) error {
	if b.MaxBps != nil && (*b.MaxBps < 0 || *b.MaxBps > maxRandomRewardBps) {
		return fmt.Errorf("max_bps: 0–%d", maxRandomRewardBps)
	}
	if b.PlatformGuardBps != nil && (*b.PlatformGuardBps < 0 || *b.PlatformGuardBps > 10_000) {
		return errors.New("platform_guard_bps: 0–10000")
	}
	if b.PerUserDayCoins != nil && *b.PerUserDayCoins < 0 {
		return errors.New("per_user_day_coins: must be ≥ 0")
	}
	if b.Message != nil && len(*b.Message) > 280 {
		return errors.New("message: 280 characters max")
	}
	if b.BannerKey != nil && len(strings.TrimSpace(*b.BannerKey)) > 256 {
		return errors.New("banner_key: 256 characters max")
	}
	if b.WindowDays != nil && (*b.WindowDays < 1 || *b.WindowDays > maxRandomRewardWindowDays) {
		return fmt.Errorf("window_days: 1–%d", maxRandomRewardWindowDays)
	}
	if b.MaxReturnBps != nil && (*b.MaxReturnBps < 0 || *b.MaxReturnBps > maxRandomRewardReturnBps) {
		return fmt.Errorf("max_return_bps: 0–%d", maxRandomRewardReturnBps)
	}
	if b.MaxLossBps != nil && (*b.MaxLossBps < 0 || *b.MaxLossBps > 10_000) {
		return errors.New("max_loss_bps: 0–10000")
	}
	// A floor above the ceiling has no outcome the engine can honour, and
	// silently preferring one of them is how a policy ends up doing the
	// opposite of what its summary says. 10000-MaxLossBps is the floor as a
	// share of what the sender sent, so it has to sit under the ceiling.
	if b.MaxLossBps != nil && b.MaxReturnBps != nil && *b.MaxReturnBps > 0 && 10_000-*b.MaxLossBps > *b.MaxReturnBps {
		return errors.New("max_loss_bps: leaves a floor above max_return_bps")
	}
	if b.AccumulateMinCoins != nil && *b.AccumulateMinCoins < 0 {
		return errors.New("accumulate_min_coins: must be ≥ 0")
	}
	if b.AccumulateMinGifts != nil && (*b.AccumulateMinGifts < 0 || *b.AccumulateMinGifts > maxRandomRewardAccumGifts) {
		return fmt.Errorf("accumulate_min_gifts: 0–%d", maxRandomRewardAccumGifts)
	}
	if b.Tiers != nil {
		if len(*b.Tiers) == 0 {
			return errors.New("tiers: at least one")
		}
		ceiling := maxRandomRewardBps
		if b.MaxBps != nil {
			ceiling = *b.MaxBps
		}
		totalWeight := 0
		for i, tier := range *b.Tiers {
			if tier.Weight <= 0 {
				return fmt.Errorf("tiers[%d]: weight must be > 0", i)
			}
			if tier.Bps < 0 || tier.Bps > ceiling {
				return fmt.Errorf("tiers[%d]: bps 0–%d", i, ceiling)
			}
			totalWeight += tier.Weight
		}
		if totalWeight <= 0 {
			return errors.New("tiers: total weight must be > 0")
		}
	}
	return nil
}

// RoleNamer resolves role ids to titles for summaries (refdata).
type RoleNamer interface {
	RoleTitle(id int16) string
}

// CategoryNamer resolves catalog ids for summaries.
type CategoryNamer interface {
	CategoryTitle(id int64) string
	GiftTitle(id int64) string
}

// Summarize renders a policy body as plain English. The admin saves this
// sentence with the version so history reads without the JSON.
func Summarize(kind string, raw json.RawMessage, roles RoleNamer, cats CategoryNamer) (string, error) {
	switch kind {
	case KindEligibility:
		b, err := ParseEligibility(raw)
		if err != nil {
			return "", err
		}
		return summarizeEligibility(b, roles, cats), nil
	case KindDistribution:
		b, err := ParseDistribution(raw)
		if err != nil {
			return "", err
		}
		return summarizeDistribution(b, roles), nil
	case KindProgram:
		return "Program (progress, levels and bonuses).", nil
	case KindRandomReward:
		b, err := ParseRandomReward(raw)
		if err != nil {
			return "", err
		}
		return summarizeRandomReward(b), nil
	}
	return "", fmt.Errorf("unknown policy kind %q", kind)
}

func pct(bps int) string {
	if bps%100 == 0 {
		return fmt.Sprintf("%d%%", bps/100)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", float64(bps)/100), "0"), ".") + "%"
}

func roleList(ids []int16, roles RoleNamer) string {
	if len(ids) == 0 {
		return "anyone"
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		n := ""
		if roles != nil {
			n = roles.RoleTitle(id)
		}
		if n == "" {
			n = fmt.Sprintf("role #%d", id)
		}
		names = append(names, n)
	}
	return strings.Join(names, " or ")
}

func summarizeEligibility(b EligibilityBody, roles RoleNamer, cats CategoryNamer) string {
	parts := make([]string, 0, 8)
	if b.Pairs != nil {
		if len(*b.Pairs) == 0 {
			parts = append(parts, "Anyone can send it to anyone.")
		} else {
			ps := make([]string, 0, len(*b.Pairs))
			for _, p := range *b.Pairs {
				ps = append(ps, roleList(p.SenderRoles, roles)+" → "+roleList(p.ReceiverRoles, roles))
			}
			parts = append(parts, "Allowed: "+strings.Join(ps, "; ")+".")
		}
	}
	if b.AllowSelf != nil && !*b.AllowSelf {
		parts = append(parts, "Not to yourself.")
	}
	if b.LiveModes != nil && len(*b.LiveModes) > 0 {
		parts = append(parts, "Only in "+strings.Join(*b.LiveModes, " or ")+" lives.")
	}
	if b.LiveRoles != nil && len(*b.LiveRoles) > 0 {
		parts = append(parts, "Only to the "+strings.Join(*b.LiveRoles, " or ")+".")
	}
	if b.RoomTypes != nil && len(*b.RoomTypes) > 0 {
		parts = append(parts, "Only during "+strings.Join(*b.RoomTypes, " or ")+".")
	}
	if b.Conditions != nil {
		for _, c := range *b.Conditions {
			parts = append(parts, DescribeCondition(c, roles, cats)+".")
		}
	}
	if b.MaxCount != nil {
		parts = append(parts, fmt.Sprintf("Up to %d at once.", *b.MaxCount))
	}
	if b.DailyCapCoins != nil && *b.DailyCapCoins > 0 {
		parts = append(parts, fmt.Sprintf("Each sender up to %d coins of it per day.", *b.DailyCapCoins))
	}
	if b.HideWhenLocked != nil && *b.HideWhenLocked {
		parts = append(parts, "Hidden from people who cannot send it.")
	}
	if b.Notify != nil {
		on := make([]string, 0, 4)
		if b.Notify.Chat != nil && *b.Notify.Chat {
			on = append(on, "chat")
		}
		if b.Notify.System != nil && *b.Notify.System {
			on = append(on, "system notice")
		}
		if b.Notify.PushSender != nil && *b.Notify.PushSender {
			on = append(on, "push to sender")
		}
		if b.Notify.PushReceiver != nil && *b.Notify.PushReceiver {
			on = append(on, "push to receiver")
		}
		if len(on) > 0 {
			parts = append(parts, "Announced in "+strings.Join(on, ", ")+".")
		}
	}
	if len(parts) == 0 {
		return "No changes: everything inherits from the wider scope."
	}
	return strings.Join(parts, " ")
}

// DescribeCondition is one condition as a sentence fragment.
func DescribeCondition(c Condition, roles RoleNamer, cats CategoryNamer) string {
	switch c.Type {
	case CondSenderRole, CondReceiverRole, CondUplineRole:
		ids := make([]int16, 0, len(c.Values))
		for _, v := range c.Values {
			ids = append(ids, int16(v))
		}
		return Describe(c.Type) + " is " + roleList(ids, roles)
	case CondGiftCategory, CondGiftID:
		names := make([]string, 0, len(c.Values))
		for _, v := range c.Values {
			n := ""
			if cats != nil {
				if c.Type == CondGiftCategory {
					n = cats.CategoryTitle(v)
				} else {
					n = cats.GiftTitle(v)
				}
			}
			if n == "" {
				n = fmt.Sprintf("#%d", v)
			}
			names = append(names, n)
		}
		return Describe(c.Type) + " is " + strings.Join(names, " or ")
	case CondLiveRole, CondLiveMode, CondRoomType, CondPkSide:
		return Describe(c.Type) + " is " + strings.Join(c.Texts, " or ")
	case CondTimeWindow:
		return "Between " + c.From + " and " + c.To
	default:
		return fmt.Sprintf("%s %s %d", Describe(c.Type), Describe(c.Op), c.Value)
	}
}

func summarizeDistribution(b DistributionBody, roles RoleNamer) string {
	if b.Allocations == nil {
		if b.Remainder != nil {
			return "Whatever is left " + Describe("fallback:"+*b.Remainder) + "."
		}
		return "No changes: everything inherits from the wider scope."
	}
	parts := make([]string, 0, len(*b.Allocations)+1)
	for _, a := range *b.Allocations {
		amount := pct(a.Bps)
		if a.Fixed > 0 {
			amount = fmt.Sprintf("%d value", a.Fixed)
		}
		who := Describe(a.Target)
		switch a.Target {
		case TargetUplineRole:
			who = "the receiver's upline who is " + roleList([]int16{a.RoleID}, roles)
		case TargetUplineDepth:
			who = fmt.Sprintf("the receiver's upline %d level%s up", a.Depth, plural(a.Depth))
		case TargetAnyUpline:
			segs := make([]string, 0, len(a.BpsByDepth))
			for i, v := range a.BpsByDepth {
				if v > 0 {
					segs = append(segs, fmt.Sprintf("%s to level %d", pct(v), i+1))
				}
			}
			amount = strings.Join(segs, ", ")
			who = "the receiver's upline chain"
		}
		s := amount + " to " + who
		if a.Asset == AssetCoins && a.Target != TargetSender {
			s += " (in coins)"
		}
		if a.MaxDiamonds > 0 {
			s += fmt.Sprintf(", at most %d per gift", a.MaxDiamonds)
		}
		if len(a.Qualify) > 0 {
			qs := make([]string, 0, len(a.Qualify))
			for _, q := range a.Qualify {
				qs = append(qs, strings.ToLower(DescribeCondition(q, roles, nil)))
			}
			s += " if " + strings.Join(qs, " and ")
		}
		if a.Fallback != "" && a.Target != TargetReceiver && a.Target != TargetSender && a.Target != TargetPlatform {
			s += "; otherwise it " + Describe("fallback:"+a.Fallback)
		}
		parts = append(parts, s)
	}
	rem := FallbackPlatform
	if b.Remainder != nil {
		rem = *b.Remainder
	}
	parts = append(parts, "whatever is left "+Describe("fallback:"+rem))
	out := strings.Join(parts, "; ") + "."
	return strings.ToUpper(out[:1]) + out[1:]
}

func summarizeRandomReward(b RandomRewardBody) string {
	parts := make([]string, 0, 4)
	if b.Tiers != nil {
		segs := make([]string, 0, len(*b.Tiers))
		for _, tier := range *b.Tiers {
			label := tier.Label
			if label == "" {
				if tier.Bps <= 0 {
					label = "no win"
				} else {
					label = pct(tier.Bps) + " back"
				}
			}
			segs = append(segs, fmt.Sprintf("%s (weight %d)", label, tier.Weight))
		}
		parts = append(parts, "On each gift, one weighted draw: "+strings.Join(segs, ", ")+".")
	}
	if b.MaxBps != nil {
		parts = append(parts, fmt.Sprintf("No tier may pay more than %s.", pct(*b.MaxBps)))
	}
	if b.PerUserDayCoins != nil && *b.PerUserDayCoins > 0 {
		parts = append(parts, fmt.Sprintf("Capped at %d coins of winnings per sender per day.", *b.PerUserDayCoins))
	}
	parts = append(parts, summarizeRunningBand(b)...)
	if b.PlatformGuardBps != nil {
		parts = append(parts, fmt.Sprintf("The platform always keeps at least %s of the value.", pct(*b.PlatformGuardBps)))
	}
	if b.HouseFunded != nil {
		if *b.HouseFunded {
			parts = append(parts, "Jackpots are paid from the platform, not only this sender's leftover share.")
		} else {
			parts = append(parts, "A win is paid only from this sender's leftover platform share.")
		}
	}
	if b.Notify != nil && !*b.Notify {
		parts = append(parts, "The sender is not told when they win.")
	}
	if b.Message != nil && *b.Message != "" {
		parts = append(parts, fmt.Sprintf("Win message: %q.", *b.Message))
	}
	switch {
	case b.BannerActive != nil && *b.BannerActive && b.BannerKey != nil && strings.TrimSpace(*b.BannerKey) != "":
		parts = append(parts, "Styled win banner is on.")
	case b.BannerActive != nil && !*b.BannerActive:
		parts = append(parts, "Styled win banner is off.")
	case b.BannerKey != nil && strings.TrimSpace(*b.BannerKey) != "":
		parts = append(parts, "A win banner image is set (inactive until turned on).")
	}
	if len(parts) == 0 {
		return "No changes: everything inherits from the wider scope."
	}
	return strings.Join(parts, " ")
}

// summarizeRunningBand words the four band fields. Separate from
// summarizeRandomReward because it is the half an admin most needs to read
// back: it is the only part that can pay a sender who did not win, and the
// only part whose promise depends on gifts other than the one in front of
// them. Returns nothing at all when the band is off, so every policy written
// before it existed reads exactly as it did.
func summarizeRunningBand(b RandomRewardBody) []string {
	if b.MaxReturnBps == nil && b.MaxLossBps == nil && b.AccumulateMinCoins == nil && b.AccumulateMinGifts == nil {
		return nil
	}
	window := "today"
	if b.WindowDays != nil && *b.WindowDays > 1 {
		window = fmt.Sprintf("any %d days", *b.WindowDays)
	}
	out := make([]string, 0, 3)
	if b.MaxReturnBps != nil && *b.MaxReturnBps > 0 {
		out = append(out, fmt.Sprintf("Across %s a sender's winnings stop at %s of what they sent.", window, pct(*b.MaxReturnBps)))
	}
	if b.MaxLossBps != nil && *b.MaxLossBps > 0 {
		out = append(out, fmt.Sprintf("A sender who is more than %s down across %s is topped up on later gifts, as far as the platform's share of their gifts covers.", pct(*b.MaxLossBps), window))
	}
	switch {
	case b.AccumulateMinCoins != nil && *b.AccumulateMinCoins > 0 && b.AccumulateMinGifts != nil && *b.AccumulateMinGifts > 0:
		out = append(out, fmt.Sprintf("Winnings are held back and paid as one amount once they reach %d coins or %d gifts have passed, whichever comes first.", *b.AccumulateMinCoins, *b.AccumulateMinGifts))
	case b.AccumulateMinCoins != nil && *b.AccumulateMinCoins > 0:
		out = append(out, fmt.Sprintf("Winnings are held back and paid as one amount once they reach %d coins.", *b.AccumulateMinCoins))
	case b.AccumulateMinGifts != nil && *b.AccumulateMinGifts > 0:
		out = append(out, fmt.Sprintf("Winnings are held back and paid as one amount every %d gifts.", *b.AccumulateMinGifts))
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
