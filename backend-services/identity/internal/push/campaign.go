package push

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"xani.dev/identity/internal/store"
)

const campaignIdle = 400 * time.Millisecond

// noticeAnnouncement is the inbox-notice kind for an admin console broadcast.
// The client renders an unknown kind as plain title + body with no navigation,
// which is exactly what a broadcast wants.
const noticeAnnouncement = "announcement"

// RunCampaigns fills and sends console push jobs. One loop, bounded batches,
// never on the request thread. ids mints inbox-notice ids when a job targets
// the inbox channel; it may be nil (inbox delivery is then skipped).
func RunCampaigns(ctx context.Context, st *store.Store, sender *Sender, ids func() int64) {
	if st == nil {
		return
	}
	_ = st.ResumeSendingAdminPushJobs(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		id, err := st.NextQueuedAdminPushJob(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			t := time.NewTimer(campaignIdle)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			continue
		}
		if err != nil {
			slog.Warn("push campaign: next job", "err", err)
			time.Sleep(time.Second)
			continue
		}
		runOneCampaign(ctx, st, sender, ids, id)
	}
}

func runOneCampaign(ctx context.Context, st *store.Store, sender *Sender, ids func() int64, id int64) {
	if err := st.MarkAdminPushJobSending(ctx, id); err != nil {
		slog.Warn("push campaign: mark sending", "job", id, "err", err)
		return
	}
	job, err := st.GetAdminPushJob(ctx, id)
	if err != nil {
		return
	}
	ok := true
	pushReq := job.Channels&store.PushChannelPush != 0
	inboxReq := job.Channels&store.PushChannelInbox != 0 && ids != nil
	if !pushReq && !inboxReq { // unknown/zero mask → behave exactly as before
		pushReq = true
	}
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		batch, err := st.ClaimAdminPushRecipients(ctx, id, 20)
		if err != nil {
			ok = false
			slog.Warn("push campaign: claim", "job", id, "err", err)
			break
		}
		if len(batch) == 0 {
			break
		}
		var sent, failed int
		for _, p := range batch {
			delivered := false   // true once any requested channel reaches the person
			failReason := ""     // first channel's failure, surfaced only if all fail

			// Inbox system notice: a persistent row on the Notifications tab.
			// Idempotent on id so a worker restart does not stack duplicates.
			if inboxReq {
				n := store.UserNotice{
					ID: ids(), UserID: p.ID, Kind: noticeAnnouncement,
					Title: job.Title, Body: job.Body, RefID: id, CreatedAt: time.Now(),
				}
				if err := st.InsertUserNoticeIdem(ctx, n); err != nil {
					failReason = ExplainFail(err, "inbox")
				} else {
					delivered = true
				}
			}

			// Device push: the existing FCM path, now gated on the push channel.
			if pushReq {
				switch {
				case sender == nil:
					if failReason == "" {
						failReason = ExplainFail(nil, "no_sender")
					}
				default:
					tokens, err := st.PushTokensForUsers(ctx, []int64{p.ID})
					switch {
					case err != nil:
						if failReason == "" {
							failReason = ExplainFail(err, "tokens")
						}
					case len(tokens) == 0:
						if failReason == "" {
							failReason = ExplainFail(nil, "no_token")
						}
					default:
						pushed := false
						lastErr := error(nil)
						for _, t := range tokens {
							if strings.TrimSpace(t.Token) == "" {
								continue
							}
							sendCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
							serr := sender.Send(sendCtx, t.Token, id, Note{
								Category: CatAnnouncements, Title: job.Title, Body: job.Body,
								Dest: "home", Tag: "campaign" + strconv.FormatInt(id, 10), To: p.ID,
							})
							cancel()
							if serr != nil {
								lastErr = serr
								if IsDeadToken(serr) {
									_ = st.ClearPushToken(ctx, t.Token)
								}
								continue
							}
							pushed = true
						}
						if pushed {
							delivered = true
						} else if failReason == "" {
							failReason = ExplainFail(lastErr, "")
						}
					}
				}
			}

			if delivered {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptSent, "")
				sent++
			} else {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptFailed, failReason)
				_ = st.SetAdminPushJobFailReason(ctx, id, failReason)
				failed++
				ok = false
			}
		}
		_ = st.AddAdminPushJobCounts(ctx, id, sent, failed, 0)
	}
	_ = st.FinishAdminPushJob(ctx, id, ok)
}
