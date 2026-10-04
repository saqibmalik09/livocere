package gifting

import (
	"time"
)

// ChainNode is one upline of a party, nearest first (Depth 1 = direct).
type ChainNode struct {
	UserID       int64 `json:"user_id,string"`
	RoleID       int16 `json:"role_id"`
	MembershipID int64 `json:"membership_id,string"`
	Depth        int   `json:"depth"`
}

// Party is everything the rules may ask about one side.
type Party struct {
	ID            int64
	Roles         []int16 // every live role the person holds
	PrimaryRole   int16   // the role of the membership whose chain is used
	MembershipID  int64
	CreatedAt     time.Time
	Level         int   // gifting level (sender level for senders, receiver level for receivers)
	SentCoins     int64 // lifetime
	ReceivedCoins int64 // lifetime
	Chain         []ChainNode
}

// Context is one gift as the rules see it. The service builds it once per
// send (bounded reads, cached where possible) and the same struct feeds the
// admin simulator.
type Context struct {
	Now      time.Time
	Day      time.Time // business day (UTC midnight)
	Sender   Party
	Receiver Party
	RoomID   int64
	GiftID   int64
	Count    int
	Combo    int
	Coins    int64 // total coins (unit × count)
	LiveRole int16 // receiver's seat
	LiveMode int16
	InPk     bool
	PkMatch  int64
	PkSide   int16
	Blocked  bool
	// Day totals before this gift.
	SenderSentToday       int64 // coins
	ReceiverReceivedToday int64 // diamonds
	SenderGiftTodayCoins  int64 // coins of this gift today (daily cap)
}

// LeafState is one gift's availability for one sender in one context: the
// catalog renders locked + why, the send path refuses with the same code.
type LeafState struct {
	Allowed bool   `json:"allowed"`
	Hidden  bool   `json:"hidden,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Text    string `json:"text,omitempty"`
}

func deny(code string) LeafState { return LeafState{Reason: code, Text: Describe(code)} }

func hasRole(roles []int16, want []int16) bool {
	if len(want) == 0 {
		return true
	}
	for _, r := range roles {
		for _, w := range want {
			if r == w {
				return true
			}
		}
	}
	return false
}

func hasText(list []string, v string) bool {
	if len(list) == 0 {
		return true
	}
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func liveRoleText(r int16) string {
	switch r {
	case LiveRoleHost:
		return "host"
	case LiveRoleGuest:
		return "guest"
	case LiveRoleViewer:
		return "viewer"
	}
	return ""
}

func liveModeText(m int16) string {
	switch m {
	case ModeAudio:
		return "audio"
	case ModeVideo:
		return "video"
	}
	return ""
}

// Evaluate decides whether the gift may be sent in this context. Checks are
// ordered cheapest → most specific so the reason shown is the one the user
// can act on.
func Evaluate(c Context, e ResolvedEligibility, idx *catalogIndex) LeafState {
	hidden := e.HideWhenLocked
	fail := func(code string) LeafState {
		s := deny(code)
		s.Hidden = hidden
		return s
	}
	if c.Blocked {
		return fail(ReasonBlocked)
	}
	if c.Sender.ID == c.Receiver.ID && !e.AllowSelf {
		return fail(ReasonSelfGift)
	}
	if len(e.Pairs) > 0 {
		ok := false
		for _, p := range e.Pairs {
			if hasRole(c.Sender.Roles, p.SenderRoles) && hasRole(c.Receiver.Roles, p.ReceiverRoles) {
				ok = true
				break
			}
		}
		if !ok {
			return fail(ReasonPairDenied)
		}
	}
	if c.LiveMode != ModeNone && !hasText(e.LiveModes, liveModeText(c.LiveMode)) {
		return fail(ReasonModeNotAllowed)
	}
	if c.LiveRole != LiveRoleNone && !hasText(e.LiveRoles, liveRoleText(c.LiveRole)) {
		return fail(ReasonLiveRole)
	}
	if len(e.RoomTypes) > 0 {
		rt := "live"
		if c.InPk {
			rt = "pk"
		}
		if !hasText(e.RoomTypes, rt) {
			if c.InPk {
				return fail(ReasonNotInPk)
			}
			return fail(ReasonPkOnly)
		}
	}
	if c.Count > e.MaxCount {
		return fail(ReasonCountCap)
	}
	if e.DailyCapCoins > 0 && c.SenderGiftTodayCoins+c.Coins > e.DailyCapCoins {
		return fail(ReasonDailyCap)
	}
	for _, cond := range e.Conditions {
		if code := checkCondition(cond, c, c.Receiver, idx); code != "" {
			return fail(code)
		}
	}
	return LeafState{Allowed: true}
}

// checkCondition returns "" when met, else the reason code. subject is the
// party a relation condition (UPLINE_*) refers to.
func checkCondition(cond Condition, c Context, subject Party, idx *catalogIndex) string {
	switch cond.Type {
	case CondSenderRole:
		if !hasRole(c.Sender.Roles, toInt16(cond.Values)) {
			return ReasonRoleNotAllowed
		}
	case CondReceiverRole:
		if !hasRole(c.Receiver.Roles, toInt16(cond.Values)) {
			return ReasonRoleNotAllowed
		}
	case CondUplineRole:
		want := toInt16(cond.Values)
		ok := false
		for _, n := range subject.Chain {
			if hasRole([]int16{n.RoleID}, want) {
				ok = true
				break
			}
		}
		if !ok {
			return ReasonUplineUnqualified
		}
	case CondUplineDepth:
		if !cmp(int64(len(subject.Chain)), cond.Op, cond.Value) {
			return ReasonUplineUnqualified
		}
	case CondSenderLevel:
		if !cmp(int64(c.Sender.Level), cond.Op, cond.Value) {
			return ReasonLevelTooLow
		}
	case CondReceiverLevel:
		if !cmp(int64(c.Receiver.Level), cond.Op, cond.Value) {
			return ReasonLevelTooLow
		}
	case CondAccountAge:
		days := int64(0)
		if !c.Sender.CreatedAt.IsZero() {
			days = int64(c.Now.Sub(c.Sender.CreatedAt).Hours() / 24)
		}
		if !cmp(days, cond.Op, cond.Value) {
			return ReasonAccountAge
		}
	case CondMinGiftValue:
		if !cmp(c.Coins, cond.Op, cond.Value) {
			return ReasonMinValue
		}
	case CondMinCount:
		if !cmp(int64(c.Count), cond.Op, cond.Value) {
			return ReasonCountCap
		}
	case CondGiftCategory:
		ok := false
		if idx != nil {
			for _, cid := range idx.categoryPath(c.GiftID) {
				for _, v := range cond.Values {
					if cid == v {
						ok = true
					}
				}
			}
		}
		if !ok {
			return ReasonConditionFailed
		}
	case CondGiftID:
		ok := false
		for _, v := range cond.Values {
			if v == c.GiftID {
				ok = true
			}
		}
		if !ok {
			return ReasonConditionFailed
		}
	case CondLiveRole:
		if !hasText(cond.Texts, liveRoleText(c.LiveRole)) {
			return ReasonLiveRole
		}
	case CondLiveMode:
		if !hasText(cond.Texts, liveModeText(c.LiveMode)) {
			return ReasonModeNotAllowed
		}
	case CondRoomType:
		rt := "live"
		if c.InPk {
			rt = "pk"
		}
		if !hasText(cond.Texts, rt) {
			if c.InPk {
				return ReasonNotInPk
			}
			return ReasonPkOnly
		}
	case CondPkSide:
		side := ""
		switch c.PkSide {
		case 1:
			side = "left"
		case 2:
			side = "right"
		}
		if !hasText(cond.Texts, side) {
			return ReasonConditionFailed
		}
	case CondTimeWindow:
		from, _ := parseHHMM(cond.From)
		to, _ := parseHHMM(cond.To)
		m := c.Now.UTC().Hour()*60 + c.Now.UTC().Minute()
		in := false
		if from <= to {
			in = m >= from && m <= to
		} else {
			in = m >= from || m <= to
		}
		if !in {
			return ReasonOutsideWindow
		}
	case CondSentToday:
		if !cmp(c.SenderSentToday, cond.Op, cond.Value) {
			return ReasonConditionFailed
		}
	case CondReceivedToday:
		if !cmp(c.ReceiverReceivedToday, cond.Op, cond.Value) {
			return ReasonConditionFailed
		}
	}
	return ""
}

// qualifies runs an allocation's Qualify list against a beneficiary (the
// beneficiary stands in as the subject for level/role checks).
func qualifies(conds []Condition, c Context, beneficiary Party) bool {
	for _, q := range conds {
		switch q.Type {
		case CondSenderRole, CondReceiverRole, CondSenderLevel, CondReceiverLevel:
			// For a beneficiary these read as "the beneficiary's role / level".
			switch q.Type {
			case CondSenderRole, CondReceiverRole:
				if !hasRole(beneficiary.Roles, toInt16(q.Values)) {
					return false
				}
			default:
				if !cmp(int64(beneficiary.Level), q.Op, q.Value) {
					return false
				}
			}
		default:
			if checkCondition(q, c, beneficiary, nil) != "" {
				return false
			}
		}
	}
	return true
}

func cmp(have int64, op string, want int64) bool {
	switch op {
	case OpGte, "":
		return have >= want
	case OpLte:
		return have <= want
	case OpEq:
		return have == want
	}
	return false
}

func toInt16(v []int64) []int16 {
	out := make([]int16, 0, len(v))
	for _, x := range v {
		out = append(out, int16(x))
	}
	return out
}
