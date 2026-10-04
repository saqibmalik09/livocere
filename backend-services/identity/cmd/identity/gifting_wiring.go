package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"xani.dev/identity/internal/gifting"
	"xani.dev/identity/internal/levels"
	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/livetime"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/refdata"
	"xani.dev/identity/internal/store"
)

// Adapters that let the gifting engine reach the rest of the service
// without importing it. Each is a few lines; they live here, in the
// composition root, so gifting's dependency surface stays the interfaces in
// gifting/service.go.

// giftLevels maps lifetime coins to level numbers through the levels cache.
type giftLevels struct{ r *levels.Resolver }

func (g giftLevels) Levels(ctx context.Context, sent, received int64) (int, int) {
	if g.r == nil {
		return 0, 0
	}
	var s, r int
	if v := g.r.Sender(ctx, sent); v != nil {
		s = v.Level
	}
	if v := g.r.Receiver(ctx, received); v != nil {
		r = v.Level
	}
	return s, r
}

// giftCalendar is the live-time business day (read-only use of the
// calendar; the timing ledger itself is never touched).
type giftCalendar struct{ t *livetime.Service }

func (c giftCalendar) Day(at time.Time) time.Time {
	d := c.t.Calendar().DayOf(at)
	return time.Date(d.Y, time.Month(d.M), d.D, 0, 0, 0, 0, time.UTC)
}

// giftPublisher fans per-user gift events onto the user's own hub stream.
type giftPublisher struct{ hub *live.Hub }

func (p giftPublisher) PublishUser(userID int64, kind string, rev int64, data any) {
	p.hub.Publish(userID, live.Event{Kind: kind, Rev: rev, Data: data})
}

// giftRoles names roles for plain-English policy summaries.
type giftRoles struct{ ref *refdata.Cache }

func (g giftRoles) RoleTitle(id int16) string {
	if r, ok := g.ref.RoleByID(id); ok {
		if r.Title != "" {
			return r.Title
		}
		return r.Name
	}
	return ""
}

// giftNotifier delivers outbox rows: inbox notice (+ hub event) and FCM.
type giftNotifier struct {
	st  *store.Store
	hub *live.Hub
	fcm *push.Dispatcher
}

func (n giftNotifier) text(p gifting.NoticePayload) (title, body string) {
	what := p.Title
	if p.Count > 1 {
		what = fmt.Sprintf("%s ×%d", p.Title, p.Count)
	}
	if p.Kind == "gift_sent" {
		return "Gift sent", fmt.Sprintf("You sent %s (%d coins).", what, p.Coins)
	}
	return "Gift received", fmt.Sprintf("You received %s (+%d diamonds).", what, p.Diamonds)
}

func (n giftNotifier) Notice(ctx context.Context, userID int64, p gifting.NoticePayload) error {
	title, body := n.text(p)
	id, _ := strconv.ParseInt(p.GiftID, 10, 64)
	row := store.UserNotice{ID: id, UserID: userID, Kind: "gift", Title: title, Body: body, RefID: id, CreatedAt: time.UnixMilli(p.AtMs)}
	if err := n.st.InsertUserNoticeIdem(ctx, row); err != nil {
		return err
	}
	if n.hub != nil {
		n.hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: row.ID, Data: map[string]any{
			"id": p.GiftID, "kind": "gift", "title": title, "body": body, "ref_id": p.GiftID, "created_ms": p.AtMs,
		}})
	}
	return nil
}

func (n giftNotifier) Push(ctx context.Context, userID int64, p gifting.NoticePayload) error {
	if n.fcm == nil {
		return nil
	}
	title, body := n.text(p)
	n.fcm.Notify(ctx, []int64{userID}, push.Note{
		Category: push.CatAccount, Title: title, Body: push.Clip(body, 180), Dest: "gifting",
		Params: map[string]string{"gift_id": p.GiftID, "peer_id": p.PeerID, "room_id": p.RoomID}, Tag: "gift:" + p.GiftID,
	})
	return nil
}
