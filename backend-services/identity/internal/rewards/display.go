package rewards

import (
	"fmt"
	"strings"
)

// Member-facing display: the words the app shows on a campaign card,
// rendered HERE from the policy version + evaluated state so a wording or
// criteria fix ships from the backend without an app release. The app
// renders these strings verbatim (falling back to its own wording only for
// servers that predate the field).
//
// Built exclusively from CampaignStatus — the same struct the API answer
// and the stored reward_progress snapshot carry — so every path (dry-run,
// snapshot write, snapshot clamp) regenerates identical words from
// identical numbers. English only by design: the policy is the source of
// truth and operators audit one wording.

// CampaignDisplay is the additive `display` block on each campaign.
type CampaignDisplay struct {
	// Criteria: one row per condition leaf, worded from the policy
	// ("Platform role Star host"), with the member's own standing.
	Criteria []CriterionView `json:"criteria"`
	// StatusLine: one short line for the current standing ("Next: 1000
	// diamonds · 55m to go", "Daily reward limit reached · earning resumes
	// tomorrow"). Never teases a payout a cap already refused.
	StatusLine string `json:"status_line"`
	// LevelLine: gift-level ladder standing ("Level 3 · 5000 diamonds per
	// hour · 1 of 2 paid today · 2000 diamonds to Level 4"); empty when the
	// campaign has no ladder.
	LevelLine string `json:"level_line,omitempty"`
	// Progress: the one bar worth drawing — live time toward the next
	// threshold, or diamonds toward the next gift level when no time
	// target remains.
	Progress *DisplayProgress `json:"progress,omitempty"`
}

// CriterionView is one condition leaf as the member reads it.
type CriterionView struct {
	Label string `json:"label"`
	Pass  bool   `json:"pass"`
	// Yours: the member's own value for this criterion ("Star host",
	// "2 days", "Not verified"); empty when there is nothing to show.
	Yours string `json:"yours,omitempty"`
}

// DisplayProgress carries either a time pair or a diamond pair, never both.
type DisplayProgress struct {
	CurrentMs       int64 `json:"current_ms,omitempty"`
	TargetMs        int64 `json:"target_ms,omitempty"`
	CurrentDiamonds int64 `json:"current_diamonds,omitempty"`
	TargetDiamonds  int64 `json:"target_diamonds,omitempty"`
}

// newCampaignDisplay renders the display block. Pure function of the
// status: campaignStatus() calls it when a status is built, and the
// snapshot clamps call it again after flipping eligibility so a stale
// stored line can never tease a refused payout.
func newCampaignDisplay(cs *CampaignStatus) *CampaignDisplay {
	d := &CampaignDisplay{Criteria: make([]CriterionView, 0, len(cs.Conditions))}
	for _, leaf := range cs.Conditions {
		d.Criteria = append(d.Criteria, criterionView(leaf, cs.PeriodKind))
	}
	d.StatusLine = displayStatusLine(cs)
	d.LevelLine = displayLevelLine(cs)
	d.Progress = displayProgressOf(cs)
	return d
}

// displayStatusLine is the one-line standing. Caps and holds speak first;
// a projected next payout is worded only while the server still projects
// one (eligible + next threshold), mirroring applyVersionLimits.
func displayStatusLine(cs *CampaignStatus) string {
	if cs.Eligible {
		switch {
		case cs.NextMs > 0 && cs.NextAmount > 0 && cs.VerifiedMs <= 0 && cs.Count == 0 && cs.DayCount == 0:
			// Brand-new standing (nothing verified, nothing paid this
			// period): say in plain words what to do and what it pays,
			// instead of a countdown over numbers a first-timer has no
			// context for.
			return "Go live " + fmtDur(cs.NextMs) + " to earn your first " + fmtAmount(cs.NextAsset, cs.NextAmount)
		case cs.NextMs > 0 && cs.NextAmount > 0:
			rem := cs.RemainingMs
			if rem < 0 {
				rem = 0
			}
			return "Next: " + fmtAmount(cs.NextAsset, cs.NextAmount) + " · " + fmtDur(rem) + " to go"
		case cs.NextMs <= 0:
			return allReachedLine(cs.PeriodKind)
		}
		return "Eligible"
	}
	switch cs.Reason {
	case ReasonMaxPerDay, ReasonMaxPerDayAudio, ReasonMaxPerDayVideo, ReasonLevelMaxPerDay, ReasonTierMaxHours:
		return "Daily reward limit reached · earning resumes tomorrow"
	case ReasonMaxPerWeek, ReasonLevelMaxPerWeek:
		return "Weekly reward limit reached"
	case ReasonMaxPerMonth, ReasonLevelMaxPerMonth:
		return "Monthly reward limit reached"
	case ReasonMaxTotal, ReasonLevelMaxTotal:
		return allReachedLine(cs.PeriodKind)
	case ReasonMinInterval:
		return "Next reward unlocks shortly"
	case ReasonFaceNotVerified:
		return "Verify your face to receive rewards"
	case ReasonRateNotUnlocked:
		if ls := cs.Ladder; ls != nil && ls.NextTierName != "" && ls.RemainingDiamonds > 0 {
			return fmt.Sprintf("No gift level yet · %d diamonds to %s", ls.RemainingDiamonds, ls.NextTierName)
		}
		return "No gift level unlocked yet"
	case ReasonLadderOff:
		return "Gift levels are paused"
	case ReasonRoleNotAllowed:
		if len(cs.Roles) > 0 {
			return "Go live as " + orWords(cs.Roles) + " to earn"
		}
		return "This live role does not earn here"
	case ReasonHostSeatPriority:
		return "Live as host — co-host reward is not paid while you host"
	case ReasonPeerHostLimitReached:
		return "Host reward limit reached — co-host reward is paused"
	case ReasonMinSessionNotMet:
		return "Stay live longer in one session to earn"
	case ReasonReachPriorDay:
		return "Yesterday’s hour was not paid after the daily limit — keep live for the next hour"
	case ReasonModeNotAllowed:
		switch cs.ModeRule {
		case ModeRuleAudio:
			return "Audio lives only"
		case ModeRuleVideo:
			return "Video lives only"
		}
		return "This live type does not earn here"
	case ReasonQualifiedDaysNotMet:
		if line := qualifiedDaysLine(cs); line != "" {
			return line
		}
	case ReasonPolicyDisabled:
		return "Paused"
	case ReasonLevelSchedule:
		return "This level pays on scheduled days only"
	case ReasonLevelPreviousUnpaid:
		return "Complete the previous level first"
	}
	// Anything else: name the first failed criterion rather than go silent.
	for _, leaf := range cs.Conditions {
		if !leaf.Pass {
			return "Needs: " + criterionView(leaf, cs.PeriodKind).Label
		}
	}
	return "Not eligible yet"
}

// qualifiedDaysLine words a QUALIFIED_DAYS shortfall with the live tally:
// "Qualifying days: 2 of 5 · today 1h 20m of 3h".
func qualifiedDaysLine(cs *CampaignStatus) string {
	for _, leaf := range cs.Conditions {
		if leaf.Type != CondQualifiedDays || leaf.Pass {
			continue
		}
		need, okN := anyNum(leaf.Required)
		have, okH := anyNum(leaf.Actual)
		if !okN || !okH {
			return ""
		}
		line := fmt.Sprintf("Qualifying days: %d of %d", int64(have), int64(need))
		if cs.TodayMs > 0 && len(cs.Levels) > 0 && cs.Levels[0].ThresholdMs > 0 {
			line += " · today " + fmtDur(cs.TodayMs) + " of " + fmtDur(cs.Levels[0].ThresholdMs)
		}
		return line
	}
	return ""
}

// displayLevelLine is the ladder standing ("Level 3 · 5000 diamonds per
// hour · 1 of 2 paid today · 2000 diamonds to Level 4"). Empty without a
// ladder.
func displayLevelLine(cs *CampaignStatus) string {
	ls := cs.Ladder
	if ls == nil {
		return ""
	}
	if !ls.Unlocked {
		if cs.Reason == ReasonLadderOff {
			return "Gift levels are paused"
		}
		if ls.NextTierName != "" && ls.RemainingDiamonds > 0 {
			return fmt.Sprintf("No gift level yet · %d diamonds to %s", ls.RemainingDiamonds, ls.NextTierName)
		}
		return "No gift level unlocked yet"
	}
	parts := make([]string, 0, 4)
	name := ls.TierName
	if name == "" {
		name = "Current level"
	}
	parts = append(parts, name)
	if ls.Rate > 0 {
		if ls.Milestone {
			// The ladder prices ONE payout per period at the level held.
			w := periodWord(cs.PeriodKind)
			if w == "" {
				w = "this period"
			}
			parts = append(parts, fmtAmount(ls.Asset, ls.Rate)+" "+w)
		} else {
			parts = append(parts, fmtAmount(ls.Asset, ls.Rate)+" per hour")
		}
	}
	if !ls.Milestone && ls.CapHoursToday > 0 {
		paid := ls.HoursPaidToday
		if paid > ls.CapHoursToday {
			paid = ls.CapHoursToday
		}
		parts = append(parts, fmt.Sprintf("%d of %d paid today", paid, ls.CapHoursToday))
	}
	if ls.NextTierName != "" && ls.RemainingDiamonds > 0 {
		parts = append(parts, fmt.Sprintf("%d diamonds to %s", ls.RemainingDiamonds, ls.NextTierName))
	}
	if ls.NewHost && ls.NewHostDaysLeft > 0 {
		parts = append(parts, fmt.Sprintf("new-host rate · %d days left", ls.NewHostDaysLeft))
	}
	return strings.Join(parts, " · ")
}

// displayProgressOf picks the one bar worth drawing: live time toward the
// next threshold while one is projected, else diamonds toward the next
// gift level. Emitted even at current=0 — a brand-new host gets a 0% bar
// with the target on it, not a blank card — but never while a used-up cap
// holds the campaign: no bar toward a payout the cap already refused
// (clampDayCap keeps NextMs for "resumes tomorrow", so the reason is the
// only truthful gate here).
func displayProgressOf(cs *CampaignStatus) *DisplayProgress {
	if !cs.Eligible && capReason(cs.Reason) {
		return nil
	}
	if cs.NextMs > 0 {
		cur := cs.VerifiedMs
		if cur < 0 {
			cur = 0
		}
		return &DisplayProgress{CurrentMs: cur, TargetMs: cs.NextMs}
	}
	if ls := cs.Ladder; ls != nil && ls.NextTierMin > 0 {
		return &DisplayProgress{CurrentDiamonds: ls.ReceivedDiamonds, TargetDiamonds: ls.NextTierMin}
	}
	return nil
}

// capReason: the reason is a used-up volume cap or interval hold — the same
// set displayStatusLine words as a reached limit.
func capReason(r string) bool {
	switch r {
	case ReasonMaxPerDay, ReasonMaxPerDayAudio, ReasonMaxPerDayVideo, ReasonLevelMaxPerDay, ReasonTierMaxHours,
		ReasonMaxPerWeek, ReasonLevelMaxPerWeek,
		ReasonMaxPerMonth, ReasonLevelMaxPerMonth,
		ReasonMaxTotal, ReasonLevelMaxTotal, ReasonMinInterval:
		return true
	}
	return false
}

// criterionView words one condition leaf from the policy's own numbers.
func criterionView(l LeafState, periodKind string) CriterionView {
	cv := CriterionView{Pass: l.Pass}
	win := windowWords(l, periodKind)
	suffix := ""
	if win != "" {
		suffix = " " + win
	}
	switch l.Type {
	case CondUserRole:
		cv.Label = "Platform role " + orWords(prettySlugs(anyList(l.Required)))
		cv.Yours = andWords(prettySlugs(anyList(l.Actual)))
	case CondLiveRole:
		cv.Label = "Go live as " + orWords(anyList(l.Required))
		cv.Yours = strings.Join(anyList(l.Actual), ", ")
	case CondLiveMode:
		cv.Label = "Live type " + orWords(anyList(l.Required))
		cv.Yours = strings.Join(anyList(l.Actual), ", ")
	case CondFaceVerified:
		cv.Label = "Face verification approved"
		if ok, has := anyBool(l.Actual); has {
			if ok {
				cv.Yours = "Verified"
			} else {
				cv.Yours = "Not verified"
			}
		}
	case CondPeerHostLimitOpen:
		cv.Label = "Host reward still has capacity"
		if ok, has := anyBool(l.Actual); has {
			if ok {
				cv.Yours = "Host limit open"
			} else {
				cv.Yours = "Host limit reached"
			}
		}
	case CondRoleDays:
		n, _ := anyNum(l.Required)
		role := orWords(prettySlugs(l.Roles))
		if l.Op == OpLte {
			cv.Label = fmt.Sprintf("Within the first %d days of having role %s", int64(n), role)
		} else {
			cv.Label = fmt.Sprintf("Role %s held for at least %d days", role, int64(n))
		}
		if a, ok := anyNum(l.Actual); ok {
			cv.Yours = fmt.Sprintf("%d days", int64(a))
		} else {
			cv.Yours = "No role yet"
		}
	case CondAccountAge:
		n, _ := anyNum(l.Required)
		if l.Op == OpLte {
			cv.Label = fmt.Sprintf("Account at most %d days old", int64(n))
		} else {
			cv.Label = fmt.Sprintf("Account at least %d days old", int64(n))
		}
		if a, ok := anyNum(l.Actual); ok {
			cv.Yours = fmt.Sprintf("%d days", int64(a))
		}
	case CondPurchasedCoins:
		n, _ := anyNum(l.Required)
		if l.Op == OpLte {
			cv.Label = fmt.Sprintf("Coins purchased at most %s (lifetime, system or seller)", coinsWord(n))
		} else {
			cv.Label = fmt.Sprintf("Coins purchased at least %s (lifetime, system or seller)", coinsWord(n))
		}
		cv.Yours = coinsWord(l.Actual)
	case CondSessionTime:
		n, _ := anyNum(l.Required)
		cv.Label = "A single live session of at least " + fmtDur(int64(n))
		if a, ok := anyNum(l.Actual); ok {
			cv.Yours = fmtDur(int64(a))
		}
	case CondQualifiedDays:
		n, _ := anyNum(l.Required)
		cv.Label = fmt.Sprintf("At least %d qualifying days%s", int64(n), suffix)
		if a, ok := anyNum(l.Actual); ok {
			cv.Yours = fmt.Sprintf("%d days", int64(a))
		}
	case CondReceivedValue:
		cv.Label = giftValueLabel("Gifts received worth", l, suffix)
		cv.Yours = coinsWord(l.Actual)
	case CondReceivedCount:
		n, _ := anyNum(l.Required)
		cv.Label = fmt.Sprintf("At least %d gifts received%s", int64(n), suffix)
		cv.Yours = plainCount(l.Actual)
	case CondUniqueGifters:
		n, _ := anyNum(l.Required)
		cv.Label = fmt.Sprintf("Gifts from at least %d different people%s", int64(n), suffix)
		cv.Yours = plainCount(l.Actual)
	case CondSentValue:
		cv.Label = giftValueLabel("Gifts sent worth", l, suffix)
		cv.Yours = coinsWord(l.Actual)
	case CondSentCount:
		n, _ := anyNum(l.Required)
		cv.Label = fmt.Sprintf("At least %d gifts sent%s", int64(n), suffix)
		cv.Yours = plainCount(l.Actual)
	case CondUniqueRecipients:
		n, _ := anyNum(l.Required)
		cv.Label = fmt.Sprintf("Gifts sent to at least %d different people%s", int64(n), suffix)
		cv.Yours = plainCount(l.Actual)
	default:
		// A condition type newer than this wording still names itself.
		cv.Label = prettySlug(l.Type)
		if list := anyList(l.Required); len(list) > 0 {
			cv.Label += " " + orWords(list)
		} else if n, ok := anyNum(l.Required); ok {
			cv.Label += fmt.Sprintf(" %d", int64(n))
		}
	}
	return cv
}

func giftValueLabel(prefix string, l LeafState, suffix string) string {
	n, _ := anyNum(l.Required)
	bound := "at least"
	if l.Op == OpLte {
		bound = "at most"
	}
	return fmt.Sprintf("%s %s %d coins%s", prefix, bound, int64(n), suffix)
}

func coinsWord(v any) string {
	if n, ok := anyNum(v); ok {
		return fmt.Sprintf("%d coins", int64(n))
	}
	return ""
}

func plainCount(v any) string {
	if n, ok := anyNum(v); ok {
		return fmt.Sprintf("%d", int64(n))
	}
	return ""
}

// windowWords is the window a leaf counts over, as a phrase ("this week",
// "in the last 48 hours"); the campaign's own period for WinPeriod.
func windowWords(l LeafState, periodKind string) string {
	switch l.Window {
	case WinCurrentDay:
		return "today"
	case WinCalendarWeek:
		return "this week"
	case WinCalendarMonth:
		return "this month"
	case WinLifetime:
		return "all time"
	case WinRollingHours:
		return fmt.Sprintf("in the last %d hours", l.WindowN)
	case WinRollingDays:
		return fmt.Sprintf("in the last %d days", l.WindowN)
	}
	return periodWord(periodKind)
}

// periodWord is the campaign period as a phrase ("this cycle"); empty for
// lifetime.
func periodWord(kind string) string {
	switch kind {
	case PeriodSession:
		return "this session"
	case PeriodDay:
		return "today"
	case PeriodWeek:
		return "this week"
	case PeriodMonth:
		return "this month"
	case PeriodCycle:
		return "this cycle"
	case PeriodRolling:
		return "in this window"
	case PeriodLifetime:
		return ""
	}
	return "this period"
}

func allReachedLine(periodKind string) string {
	w := periodWord(periodKind)
	if w == "" {
		return "All rewards reached"
	}
	return "All rewards reached for " + w
}

// prettySlug turns a role slug into a word: "star_host" → "Star host".
func prettySlug(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "_", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func prettySlugs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if p := prettySlug(s); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func orWords(xs []string) string  { return joinWords(xs, " or ") }
func andWords(xs []string) string { return joinWords(xs, " and ") }

func joinWords(xs []string, last string) string {
	switch len(xs) {
	case 0:
		return ""
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + last + xs[len(xs)-1]
}

// anyNum / anyList / anyBool read LeafState.Required / Actual, which hold
// native values in-process and generic JSON values after a snapshot
// round-trip.
func anyNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}

func anyList(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return []string{x}
	}
	return nil
}

func anyBool(v any) (val, ok bool) {
	b, ok := v.(bool)
	return b, ok
}
