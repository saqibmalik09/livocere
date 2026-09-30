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

// RunCampaigns fills and sends console push jobs. One loop, bounded batches,
// never on the request thread.
func RunCampaigns(ctx context.Context, st *store.Store, sender *Sender) {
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
		runOneCampaign(ctx, st, sender, id)
	}
}

func runOneCampaign(ctx context.Context, st *store.Store, sender *Sender, id int64) {
	if err := st.MarkAdminPushJobSending(ctx, id); err != nil {
		slog.Warn("push campaign: mark sending", "job", id, "err", err)
		return
	}
	job, err := st.GetAdminPushJob(ctx, id)
	if err != nil {
		return
	}
	ok := true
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
			fail := func(reason string) {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptFailed, reason)
				_ = st.SetAdminPushJobFailReason(ctx, id, reason)
				failed++
				ok = false
			}
			if sender == nil {
				fail(ExplainFail(nil, "no_sender"))
				continue
			}
			tokens, err := st.PushTokensForUsers(ctx, []int64{p.ID})
			if err != nil {
				fail(ExplainFail(err, "tokens"))
				continue
			}
			if len(tokens) == 0 {
				fail(ExplainFail(nil, "no_token"))
				continue
			}
			delivered := false
			lastErr := error(nil)
			for _, t := range tokens {
				if strings.TrimSpace(t.Token) == "" {
					continue
				}
				sendCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				err := sender.Send(sendCtx, t.Token, id, Note{
					Category: CatAnnouncements, Title: job.Title, Body: job.Body,
					Dest: "home", Tag: "campaign" + strconv.FormatInt(id, 10), To: p.ID,
				})
				cancel()
				if err != nil {
					lastErr = err
					if IsDeadToken(err) {
						_ = st.ClearPushToken(ctx, t.Token)
					}
					continue
				}
				delivered = true
			}
			if delivered {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptSent, "")
				sent++
			} else {
				fail(ExplainFail(lastErr, ""))
			}
		}
		_ = st.AddAdminPushJobCounts(ctx, id, sent, failed, 0)
	}
	_ = st.FinishAdminPushJob(ctx, id, ok)
}
