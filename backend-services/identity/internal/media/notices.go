package media

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
)

const (
	noticePostRestricted = "post_restricted"
	noticeRestrictTitle  = "Video restricted"
	noticeRestrictBody   = "Your video has been restricted for posting against guidelines. If you think this is a mistake you can appeal back for review."

	noticeSupportReply = "support_reply"
	noticeSupportTitle = "Support replied"
)

// NoticeView is one inbox-notifications row.
type NoticeView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	RefID     string `json:"ref_id,omitempty"`
	CreatedMs int64  `json:"created_ms"`
}

func noticeView(n store.UserNotice) NoticeView {
	v := NoticeView{
		ID: strconv.FormatInt(n.ID, 10), Kind: n.Kind, Title: n.Title, Body: n.Body,
		CreatedMs: n.CreatedAt.UTC().UnixMilli(),
	}
	if n.RefID != 0 {
		v.RefID = strconv.FormatInt(n.RefID, 10)
	}
	return v
}

func (s *Service) notifyPostRestricted(ctx context.Context, userID, postID int64) {
	n := store.UserNotice{
		ID: s.ids(), UserID: userID, Kind: noticePostRestricted,
		Title: noticeRestrictTitle, Body: noticeRestrictBody, RefID: postID,
		CreatedAt: time.Now(),
	}
	if err := s.st.InsertUserNotice(ctx, n); err != nil {
		slog.Warn("media: notice", "err", err)
		return
	}
	if s.hub != nil {
		s.hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: n.ID, Data: noticeView(n)})
	}
	s.push.Notify(ctx, []int64{userID}, push.Note{
		Category: push.CatAccount, Title: n.Title, Body: n.Body, Dest: "notices",
		Tag: "notice" + strconv.FormatInt(n.ID, 10),
	})
}

// NotifySupportReply writes an inbox notice and device push when staff answer a report.
func (s *Service) NotifySupportReply(ctx context.Context, userID, ticketID int64, subject, replyBody string) {
	if s == nil || userID <= 0 || ticketID <= 0 {
		return
	}
	body := strings.TrimSpace(subject)
	preview := strings.TrimSpace(replyBody)
	if preview != "" {
		if body != "" {
			body = body + " — " + preview
		} else {
			body = preview
		}
	}
	if body == "" {
		body = "You have a new reply on your report."
	}
	if len(body) > 180 {
		body = body[:177] + "…"
	}
	n := store.UserNotice{
		ID: s.ids(), UserID: userID, Kind: noticeSupportReply,
		Title: noticeSupportTitle, Body: body, RefID: ticketID,
		CreatedAt: time.Now(),
	}
	if err := s.st.InsertUserNotice(ctx, n); err != nil {
		slog.Warn("media: support notice", "err", err)
		return
	}
	if s.hub != nil {
		s.hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: n.ID, Data: noticeView(n)})
	}
	if s.push != nil {
		s.push.Notify(ctx, []int64{userID}, push.Note{
			Category: push.CatAccount,
			Title:    n.Title,
			Body:     n.Body,
			Dest:     "support_ticket",
			Params:   map[string]string{"ticket_id": strconv.FormatInt(ticketID, 10)},
			Tag:      "support" + strconv.FormatInt(ticketID, 10),
		})
	}
}

// NotifyModeration writes an inbox notice and a device push for a moderation
// action on this account — a warning, mic disabled/enabled, capture granted or
// revoked. Failures are logged, never returned: the moderation write that
// triggered it already succeeded.
func (s *Service) NotifyModeration(ctx context.Context, userID int64, kind, title, body string) {
	if s == nil || userID <= 0 {
		return
	}
	n := store.UserNotice{
		ID: s.ids(), UserID: userID, Kind: kind,
		Title: title, Body: push.Clip(body, 180),
		CreatedAt: time.Now(),
	}
	if err := s.st.InsertUserNotice(ctx, n); err != nil {
		slog.Warn("media: moderation notice", "kind", kind, "err", err)
		return
	}
	if s.hub != nil {
		s.hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: n.ID, Data: noticeView(n)})
	}
	if s.push != nil {
		s.push.Notify(ctx, []int64{userID}, push.Note{
			Category: push.CatAccount, Title: n.Title, Body: n.Body, Dest: "notices",
			Tag: "notice" + strconv.FormatInt(n.ID, 10),
		})
	}
}

// Notices pages the caller's inbox notifications tab.
func (s *Service) Notices(ctx context.Context, userID, beforeID int64, limit int) ([]NoticeView, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	rows, err := s.st.ListUserNotices(ctx, userID, beforeID, limit)
	if err != nil {
		return nil, "", err
	}
	out := make([]NoticeView, 0, len(rows))
	for _, n := range rows {
		out = append(out, noticeView(n))
	}
	next := ""
	if len(rows) == limit {
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	return out, next, nil
}

// UnreadNotices counts notices above the caller's read boundary (capped).
func (s *Service) UnreadNotices(ctx context.Context, userID int64) (int64, error) {
	return s.st.UnreadNoticeCount(ctx, userID)
}

// MarkNoticesSeen moves the caller's read boundary; lastID 0 = everything.
func (s *Service) MarkNoticesSeen(ctx context.Context, userID, lastID int64) error {
	return s.st.MarkNoticesSeen(ctx, userID, lastID)
}
