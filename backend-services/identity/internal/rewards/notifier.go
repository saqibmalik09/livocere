package rewards

import (
	"context"
	"strconv"
	"time"

	"xani.dev/identity/internal/live"
	"xani.dev/identity/internal/push"
	"xani.dev/identity/internal/store"
)

// KindRewardToast is the per-user hub event the live HUD shows as a toast.
// Clients dedupe on ledger_id.
const KindRewardToast = "reward_toast"

// HubNotifier delivers the three channels through the app's existing
// surfaces: FCM push, the user_notices inbox (+ hub notice event), and the
// user's own hub stream for the in-live toast.
type HubNotifier struct {
	Store *store.Store
	Hub   *live.Hub
	FCM   *push.Dispatcher
	IDs   func() int64
}

func (n *HubNotifier) Push(ctx context.Context, userID int64, title, body string, params map[string]string, tag string) error {
	if n.FCM == nil {
		return nil
	}
	n.FCM.Notify(ctx, []int64{userID}, push.Note{
		Category: push.CatAccount, Title: title, Body: push.Clip(body, 180), Dest: "rewards", Params: params, Tag: tag,
	})
	return nil
}

type noticeView struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	RefID     string `json:"ref_id,omitempty"`
	CreatedMs int64  `json:"created_ms"`
}

// Notice writes the inbox row keyed by the outbox id so a retry after a
// crash between insert and ack does not duplicate it.
func (n *HubNotifier) Notice(ctx context.Context, userID int64, id int64, title, body string, refID int64) error {
	row := store.UserNotice{ID: id, UserID: userID, Kind: "reward", Title: title, Body: push.Clip(body, 180), RefID: refID, CreatedAt: time.Now()}
	if err := n.Store.InsertUserNoticeIdem(ctx, row); err != nil {
		return err
	}
	if n.Hub != nil {
		n.Hub.Publish(userID, live.Event{Kind: live.KindNotice, Rev: row.ID, Data: noticeView{
			ID: strconv.FormatInt(row.ID, 10), Kind: row.Kind, Title: row.Title, Body: row.Body,
			RefID: strconv.FormatInt(refID, 10), CreatedMs: row.CreatedAt.UTC().UnixMilli(),
		}})
	}
	return nil
}

func (n *HubNotifier) Toast(ctx context.Context, userID int64, payload map[string]any) error {
	if n.Hub != nil {
		n.Hub.Publish(userID, live.Event{Kind: KindRewardToast, Rev: time.Now().UnixMilli(), Data: payload})
	}
	return nil
}

// KindRewardProgress is the per-user hub event carrying one campaign's
// CampaignStatus after an evaluation changed it. Rev is the snapshot
// revision, so a client keeps the highest and drops reordered pushes.
const KindRewardProgress = "reward_progress"

// Progress publishes a changed snapshot to the user's own hub stream. No
// store write: the snapshot already lives in reward_progress.view.
func (n *HubNotifier) Progress(userID int64, revision int64, status any) {
	if n.Hub != nil {
		n.Hub.Publish(userID, live.Event{Kind: KindRewardProgress, Rev: revision, Data: status})
	}
}
