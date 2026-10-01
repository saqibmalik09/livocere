package roles

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
)

// Notice kinds written to the inbox Notifications tab. Clients map kind →
// screen (request detail) via ref_id.
const (
	NoticeRoleRequest  = "role_request"  // to an approver: something waits for you
	NoticeRoleDecision = "role_decision" // to the subject: approved / rejected / expired
	NoticeRoleChange   = "role_change"   // to the subject: transferred / suspended / revoked / blocked
)

// noticeView mirrors media.NoticeView so the inbox row shape is identical.
type noticeView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	RefID     string `json:"ref_id,omitempty"`
	CreatedMs int64  `json:"created_ms"`
}

// notify writes an inbox notice, fans it out on the user's live stream and
// sends a device push. Failures are logged, never returned: a notification
// must not roll back an approval.
func (s *Service) notify(ctx context.Context, userID int64, kind, title, body string, refID int64) {
	if userID <= 0 {
		return
	}
	n := store.UserNotice{
		ID: s.ids(), UserID: userID, Kind: kind, Title: title, Body: push.Clip(body, 180),
		RefID: refID, CreatedAt: time.Now(),
	}
	if err := s.st.InsertUserNotice(ctx, n); err != nil {
		slog.Warn("roles: notice", "err", err)
		return
	}
	view := noticeView{
		ID: strconv.FormatInt(n.ID, 10), Kind: n.Kind, Title: n.Title, Body: n.Body,
		CreatedMs: n.CreatedAt.UTC().UnixMilli(),
	}
	if refID != 0 {
		view.RefID = strconv.FormatInt(refID, 10)
	}
	if s.hub != nil {
		s.hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: n.ID, Data: view})
	}
	if s.push != nil {
		dest, params := "notices", map[string]string(nil)
		if refID != 0 {
			dest = "role_request"
			params = map[string]string{"request_id": strconv.FormatInt(refID, 10)}
		}
		s.push.Notify(ctx, []int64{userID}, push.Note{
			Category: push.CatAccount, Title: title, Body: n.Body, Dest: dest, Params: params,
			Tag: kind + strconv.FormatInt(refID, 10),
		})
	}
}

// userName is a person's display name for notification copy; "" when unknown.
func (s *Service) userName(ctx context.Context, id int64) string {
	if id <= 0 {
		return ""
	}
	briefs, err := s.st.GetUserBriefs(ctx, []int64{id})
	if err != nil {
		return ""
	}
	b, ok := briefs[id]
	if !ok {
		return ""
	}
	if n := strings.TrimSpace(b.FullName); n != "" {
		return n
	}
	if b.Username != "" {
		return "@" + b.Username
	}
	return ""
}

// ─── audit ───────────────────────────────────────────────────────────────────

func (s *Service) audit(ctx context.Context, tx pgx.Tx, actor, subject int64, action string, entityType int16, entityID, requestID int64, before, after any) error {
	var b, a json.RawMessage
	if before != nil {
		b, _ = json.Marshal(before)
	}
	if after != nil {
		a, _ = json.Marshal(after)
	}
	return s.st.AppendAuditTx(ctx, tx, store.AuditEvent{
		ID: s.ids(), ActorUserID: actor, SubjectUserID: subject, Action: action,
		EntityType: entityType, EntityID: entityID, RequestID: requestID, Before: b, After: a,
	})
}
