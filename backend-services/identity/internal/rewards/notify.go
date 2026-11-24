package rewards

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/store"
)

// Message is the human rendering of one reward, in the business calendar.
// Every surface (push, notice, toast, history row, detail, admin) shows
// the same words so nobody has to reconcile two stories.
type Message struct {
	Title       string `json:"title"`
	Body        string `json:"body"`
	Detail      string `json:"detail"`
	Day         string `json:"day"`          // business day YYYY-MM-DD
	ReachedAt   string `json:"reached_at"`   // local time the threshold was crossed
	AddedAt     string `json:"added_at"`     // local time the wallet moved ("" if not yet)
	Before      *int64 `json:"before"`       // balance before (nil until added)
	After       *int64 `json:"after"`        // balance after
	TZ          string `json:"tz"`
	Status      string `json:"status"`
	StatusLabel string `json:"status_label"`
}

func fmtDur(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh %dm", h, m)
	case h > 0:
		return fmt.Sprintf("%dh", h)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

func fmtAmount(asset string, n int64) string {
	return fmt.Sprintf("%d %s", n, asset)
}

func local(cal livetime.Calendar, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(cal.Loc).Format("Mon 02 Jan 15:04:05")
}

// Render builds the message for a ledger row.
func Render(cal livetime.Calendar, l store.RewardLedgerRow, campaignName string) Message {
	return RenderWith(cal, l, campaignName, 0)
}

// RenderWith is Render for callers that know the version's repeat interval:
// a repeating reward is then worded as "your Nth reward (1h of live time
// each)" instead of the bare cumulative mark ("8h of live time"), which
// hosts and operators read as an 8-hour requirement that no campaign has.
func RenderWith(cal livetime.Calendar, l store.RewardLedgerRow, campaignName string, repeatMs int64) Message {
	day := livetime.DayFromDate(l.RewardDay)
	st := userStatus(l.Status)
	msg := Message{
		Day: day.String(), ReachedAt: local(cal, l.ThresholdReachedAt), TZ: cal.Loc.String(), Status: st,
		Before: l.BalanceBefore, After: l.BalanceAfter,
	}
	if l.IssuedAt != nil {
		msg.AddedAt = local(cal, *l.IssuedAt)
	}
	amt := fmtAmount(l.Asset, l.Amount)
	role := "live"
	if l.Role == RoleCohost {
		role = "co-host"
	}
	// Gift-level ladder: the hour's tier is in the evidence (no extra read).
	tier := evidenceString(l.Evidence, "tier_name")
	what := fmtDur(l.RequiredMs) + " of " + role + " time"
	if tier != "" {
		what = fmt.Sprintf("%s paid hour at %s", ordinalHour(l), tier)
	} else if repeatMs > 0 && l.RequiredMs >= repeatMs {
		n := l.RequiredMs / repeatMs
		if repeatMs == 3_600_000 {
			what = fmt.Sprintf("your %s hour of %s time this period", ordinalN(n), role)
		} else {
			what = fmt.Sprintf("your %s reward (%s of %s time each)", ordinalN(n), fmtDur(repeatMs), role)
		}
	}
	switch l.EntryKind {
	case EntryReversal:
		msg.Title = "Reward reversed"
		revAmt := fmtAmount(l.Asset, -l.Amount)
		if campaignName != "" {
			msg.Body = fmt.Sprintf("%s (%s) was removed from your balance.", revAmt, campaignName)
		} else {
			msg.Body = fmt.Sprintf("%s was removed from your balance.", revAmt)
		}
		if note := strings.TrimSpace(l.Note); note != "" {
			msg.Body += " Reason: " + note
		}
		msg.StatusLabel = "Reversed"
	case EntryManual:
		msg.Title = "Reward added"
		msg.Body = fmt.Sprintf("You received %s (%s).", amt, campaignName)
		msg.StatusLabel = "Added to wallet"
	default:
		// Every earn body names the campaign, so "which program paid this"
		// never needs a second look.
		switch st {
		case "added":
			msg.Title = fmt.Sprintf("+%s", amt)
			msg.Body = fmt.Sprintf("%s: %s on %s — %s added at %s.", campaignName, what, day, amt, msg.AddedAt)
			msg.StatusLabel = "Added to wallet"
		case "claimable":
			msg.Title = fmt.Sprintf("%s ready to claim", amt)
			msg.Body = fmt.Sprintf("%s: %s on %s — tap to claim.", campaignName, what, day)
			msg.StatusLabel = "Waiting to claim"
		case "claimed":
			msg.Title = fmt.Sprintf("+%s", amt)
			msg.Body = fmt.Sprintf("%s: %s on %s — claimed.", campaignName, what, day)
			msg.StatusLabel = "Claimed"
		case "expired":
			msg.Title = fmt.Sprintf("%s expired", amt)
			msg.Body = fmt.Sprintf("%s: the claim window for %s on %s closed.", campaignName, what, day)
			msg.StatusLabel = "Expired"
		case "cancelled":
			msg.Title = "Reward cancelled"
			msg.Body = fmt.Sprintf("%s for %s on %s was cancelled (%s).", amt, what, day, campaignName)
			msg.StatusLabel = "Cancelled"
		default:
			msg.Title = fmt.Sprintf("%s earned", amt)
			msg.Body = fmt.Sprintf("%s: %s on %s — being added.", campaignName, what, day)
			msg.StatusLabel = "Pending — being added"
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Campaign: %s\n", campaignName)
	if tier != "" {
		fmt.Fprintf(&sb, "Level: %s · %s per hour", tier, fmtAmount(l.Asset, evidenceInt(l.Evidence, "rate")))
		if rc := evidenceInt(l.Evidence, "received_diamonds"); rc > 0 {
			fmt.Fprintf(&sb, " · %d diamonds received this period", rc)
		}
		sb.WriteString("\n")
	}
	fmt.Fprintf(&sb, "Reward day: %s (%s)\n", day, cal.Loc)
	if repeatMs > 0 && l.RequiredMs >= repeatMs {
		fmt.Fprintf(&sb, "Pays per %s of %s time · this was the %s (%s total in the period) · Verified: %s\n",
			fmtDur(repeatMs), role, ordinalN(l.RequiredMs/repeatMs), fmtDur(l.RequiredMs), fmtDur(l.VerifiedMs))
	} else {
		fmt.Fprintf(&sb, "Required: %s · Verified: %s\n", fmtDur(l.RequiredMs), fmtDur(l.VerifiedMs))
	}
	if !l.ThresholdReachedAt.IsZero() {
		fmt.Fprintf(&sb, "Completed at: %s\n", msg.ReachedAt)
	}
	if msg.AddedAt != "" {
		fmt.Fprintf(&sb, "Added at: %s\n", msg.AddedAt)
	}
	if l.BalanceBefore != nil && l.BalanceAfter != nil {
		fmt.Fprintf(&sb, "Balance: %d → %d %s\n", *l.BalanceBefore, *l.BalanceAfter, l.Asset)
	}
	if l.ClaimableFrom != nil {
		fmt.Fprintf(&sb, "Claim from: %s", local(cal, *l.ClaimableFrom))
		if l.ClaimableUntil != nil {
			fmt.Fprintf(&sb, " until %s", local(cal, *l.ClaimableUntil))
		}
		sb.WriteString("\n")
	}
	if l.EntryKind == EntryReversal {
		if note := strings.TrimSpace(l.Note); note != "" {
			fmt.Fprintf(&sb, "Reason: %s\n", note)
		}
	}
	msg.Detail = strings.TrimRight(sb.String(), "\n")
	return msg
}

// evidenceString / evidenceInt read one key of a ledger row's evidence
// without a struct per shape; missing = zero.
func evidenceString(raw []byte, key string) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	var s string
	_ = json.Unmarshal(m[key], &s)
	return s
}

func evidenceInt(raw []byte, key string) int64 {
	if len(raw) == 0 {
		return 0
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return 0
	}
	var n int64
	_ = json.Unmarshal(m[key], &n)
	return n
}

// ordinalHour words the hour index of a ladder payout ("2nd" of the day
// when the evidence knows it, otherwise the hour number in the period).
func ordinalHour(l store.RewardLedgerRow) string {
	n := evidenceInt(l.Evidence, "hour_no_today")
	if n <= 0 {
		n = int64(l.LevelNo)
	}
	return ordinalN(n)
}

// ordinalN renders 1st / 2nd / 3rd / 4th … 11th / 21st.
func ordinalN(n int64) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

// seatGatedLiveNotice is true for channels that must only fire while the
// user currently holds a seat (in-live top toast + FCM push). Inbox notice
// is durable history and is not gated.
func seatGatedLiveNotice(channel string) bool {
	return channel == ChanPush || channel == ChanToast
}

// userSeated is true when the user holds an open live_time_open row — they
// are on a host/cohost seat with timing active. Parked keep-open hosts and
// anyone who stood or left have no open row; the server is the source of
// truth for seat occupancy at notify time.
func (s *Service) userSeated(ctx context.Context, userID int64) bool {
	if s.st == nil || userID == 0 {
		return false
	}
	_, ok, err := s.st.LiveTimeOpenByUser(ctx, s.st.Pool(), userID)
	return err == nil && ok
}

// notify delivers one outbox row.
//
// Live toast and push are seat-gated: a threshold can be reached (or paid by
// the sweeper) after the user already left the seat, but the top timing
// notice must only land while they still hold a seat. Inbox notice stays —
// the wallet/history row is not a live surface.
func (s *Service) notify(ctx context.Context, o store.RewardOutbox) error {
	l, err := s.st.RewardLedgerByID(ctx, o.LedgerID)
	if err != nil {
		return err
	}
	if seatGatedLiveNotice(o.Channel) && !s.userSeated(ctx, l.UserID) {
		return nil
	}
	camp, _ := s.campaign(l.CampaignID)
	var repeatMs int64
	if v := s.set.Version(l.VersionID); v != nil && v.RewardMode == RewardRepeating {
		repeatMs = v.RepeatIntervalMs
	}
	msg := RenderWith(s.Calendar(), l, camp.Name, repeatMs)
	params := map[string]string{
		"ledger_id": fmtID(l.ID), "asset": l.Asset, "amount": fmt.Sprint(l.Amount), "status": msg.Status, "day": msg.Day,
	}
	switch o.Channel {
	case ChanPush:
		return s.notifier.Push(ctx, l.UserID, msg.Title, msg.Body, params, "reward:"+fmtID(l.ID))
	case ChanNotic:
		return s.notifier.Notice(ctx, l.UserID, o.ID, msg.Title, msg.Body, l.ID)
	case ChanToast:
		return s.notifier.Toast(ctx, l.UserID, map[string]any{
			"ledger_id": fmtID(l.ID), "asset": l.Asset, "amount": l.Amount, "status": msg.Status, "title": msg.Title,
			"body": msg.Body, "required_ms": l.RequiredMs, "day": msg.Day, "reached_at": msg.ReachedAt, "added_at": msg.AddedAt,
			"before": l.BalanceBefore, "after": l.BalanceAfter,
		})
	}
	return nil
}
