package rewards

import (
	"context"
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
	switch l.EntryKind {
	case EntryReversal:
		msg.Title = "Reward reversed"
		msg.Body = fmt.Sprintf("%s was removed from your balance.", fmtAmount(l.Asset, -l.Amount))
		msg.StatusLabel = "Reversed"
	case EntryManual:
		msg.Title = "Reward added"
		msg.Body = fmt.Sprintf("You received %s (%s).", amt, campaignName)
		msg.StatusLabel = "Added"
	default:
		switch st {
		case "added":
			msg.Title = fmt.Sprintf("+%s", amt)
			msg.Body = fmt.Sprintf("%s of %s time on %s — %s added at %s.", fmtDur(l.RequiredMs), role, day, amt, msg.AddedAt)
			msg.StatusLabel = "Added"
		case "claimable":
			msg.Title = fmt.Sprintf("%s ready to claim", amt)
			msg.Body = fmt.Sprintf("%s of %s time on %s — tap to claim.", fmtDur(l.RequiredMs), role, day)
			msg.StatusLabel = "Claimable"
		case "claimed":
			msg.Title = fmt.Sprintf("+%s", amt)
			msg.Body = fmt.Sprintf("%s of %s time on %s — claimed.", fmtDur(l.RequiredMs), role, day)
			msg.StatusLabel = "Claimed"
		case "expired":
			msg.Title = fmt.Sprintf("%s expired", amt)
			msg.Body = fmt.Sprintf("The claim window for %s of %s time on %s closed.", fmtDur(l.RequiredMs), role, day)
			msg.StatusLabel = "Expired"
		case "cancelled":
			msg.Title = "Reward cancelled"
			msg.Body = fmt.Sprintf("%s for %s on %s was cancelled.", amt, fmtDur(l.RequiredMs), day)
			msg.StatusLabel = "Cancelled"
		default:
			msg.Title = fmt.Sprintf("%s earned", amt)
			msg.Body = fmt.Sprintf("%s of %s time on %s — being added.", fmtDur(l.RequiredMs), role, day)
			msg.StatusLabel = "Pending"
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Campaign: %s\n", campaignName)
	fmt.Fprintf(&sb, "Reward day: %s (%s)\n", day, cal.Loc)
	fmt.Fprintf(&sb, "Required: %s · Verified: %s\n", fmtDur(l.RequiredMs), fmtDur(l.VerifiedMs))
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
	msg.Detail = strings.TrimRight(sb.String(), "\n")
	return msg
}

// notify delivers one outbox row.
func (s *Service) notify(ctx context.Context, o store.RewardOutbox) error {
	l, err := s.st.RewardLedgerByID(ctx, o.LedgerID)
	if err != nil {
		return err
	}
	camp, _ := s.campaign(l.CampaignID)
	msg := Render(s.Calendar(), l, camp.Name)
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
