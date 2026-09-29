package push

import (
	"context"
	"errors"
	"log/slog"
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
		if sender == nil || !sender.Ready() {
			for _, p := range batch {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptFailed)
			}
			_ = st.AddAdminPushJobCounts(ctx, id, 0, len(batch), 0)
			ok = false
			continue
		}
		var sent, failed, skipped int
		for _, p := range batch {
			tokens, err := st.PushTokensForUsers(ctx, []int64{p.ID})
			if err != nil {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptFailed)
				failed++
				continue
			}
			if len(tokens) == 0 {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptSkipped)
				skipped++
				continue
			}
			delivered := false
			for _, t := range tokens {
				sendCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				err := sender.SendNotice(sendCtx, t.Token, job.Title, job.Body)
				cancel()
				if err != nil {
					if IsDeadToken(err) {
						_ = st.ClearPushToken(ctx, t.Token)
					}
					continue
				}
				delivered = true
			}
			if delivered {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptSent)
				sent++
			} else {
				_ = st.SetAdminPushRecipientStatus(ctx, id, p.ID, store.PushRcptFailed)
				failed++
			}
		}
		_ = st.AddAdminPushJobCounts(ctx, id, sent, failed, skipped)
	}
	_ = st.FinishAdminPushJob(ctx, id, ok)
}
