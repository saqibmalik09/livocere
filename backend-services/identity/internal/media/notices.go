package media

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/store"
)

const (
	noticePostRestricted = "post_restricted"
	noticeRestrictTitle  = "Video restricted"
	noticeRestrictBody   = "Your video has been restricted for posting against guidelines. If you think this is a mistake you can appeal back for review."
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
	go s.pushNotice(userID, n.Title, n.Body)
}

func (s *Service) pushNotice(userID int64, title, body string) {
	if s.push == nil || !s.push.Ready() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	tokens, err := s.st.PushTokensForUsers(ctx, []int64{userID})
	if err != nil {
		slog.Warn("media: notice tokens", "err", err)
		return
	}
	if len(tokens) == 0 {
		slog.Info("media: notice push skipped", "user", userID, "reason", "no_token")
		return
	}
	for _, t := range tokens {
		if err := s.push.SendNotice(ctx, t.Token, title, body); err != nil {
			slog.Warn("media: notice push", "user", userID, "err", err)
			if strings.Contains(err.Error(), "dead token") ||
				strings.Contains(err.Error(), "UNREGISTERED") ||
				strings.Contains(err.Error(), "INVALID_ARGUMENT") {
				_ = s.st.ClearPushToken(ctx, t.Token)
			}
		}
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
