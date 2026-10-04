package gifting

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Notifier delivers outbox rows (system notice, push). Implemented by the
// composition root over the notices table and FCM; gifting never imports
// either.
type Notifier interface {
	Notice(ctx context.Context, userID int64, p NoticePayload) error
	Push(ctx context.Context, userID int64, p NoticePayload) error
}

// Workers are the background loops. Run them in the gifting-worker role (or
// in-process in a single-binary deployment). Every loop is bounded, reads
// its cadence from settings on each tick, and never blocks a request.
type Workers struct {
	svc      *Service
	notifier Notifier
}

// NewWorkers binds the loops to a service.
func NewWorkers(svc *Service, n Notifier) *Workers { return &Workers{svc: svc, notifier: n} }

// Run starts every loop and returns when ctx is done.
func (w *Workers) Run(ctx context.Context) {
	go w.settleLoop(ctx)
	go w.outboxLoop(ctx)
	go w.maintenanceLoop(ctx)
	<-ctx.Done()
}

// settleLoop pays pending relation shares. Idle cadence from settings; when
// a batch is full it runs again immediately so a burst drains in under a
// second rather than at one batch per interval.
func (w *Workers) settleLoop(ctx context.Context) {
	for {
		interval := time.Duration(w.svc.settings.Int(KeySettleIntervalMs, 500)) * time.Millisecond
		if interval < 100*time.Millisecond {
			interval = 100 * time.Millisecond
		}
		batch := w.svc.settings.Int(KeySettleBatch, 200)
		n := 0
		if w.svc.Enabled() {
			cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			settled, failed, err := w.svc.st.SettleBatch(cctx, w.svc.ledger, WalletGiftShare, batch, w.svc.ids)
			cancel()
			logErr("settle", err)
			n = settled + failed
			if failed > 0 {
				slog.Warn("gifting: settle batch had failures", "settled", settled, "failed", failed)
			}
		}
		wait := interval
		if n >= batch {
			wait = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// outboxLoop delivers notices / pushes queued with gifts.
func (w *Workers) outboxLoop(ctx context.Context) {
	if w.notifier == nil {
		return
	}
	for {
		interval := time.Duration(w.svc.settings.Int(KeyOutboxIntervalMs, 1000)) * time.Millisecond
		if interval < 200*time.Millisecond {
			interval = 200 * time.Millisecond
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		rows, err := w.svc.st.ClaimOutbox(cctx, 100)
		cancel()
		logErr("outbox claim", err)
		done := make([]int64, 0, len(rows))
		for _, r := range rows {
			var p NoticePayload
			if err := json.Unmarshal(r.Payload, &p); err != nil {
				done = append(done, r.ID) // unreadable: never retry
				continue
			}
			dctx, dcancel := context.WithTimeout(ctx, 5*time.Second)
			var derr error
			switch r.Channel {
			case "notice":
				derr = w.notifier.Notice(dctx, r.UserID, p)
			case "push":
				derr = w.notifier.Push(dctx, r.UserID, p)
			}
			dcancel()
			if derr != nil {
				_ = w.svc.st.OutboxFailed(ctx, r.ID, derr.Error())
				continue
			}
			done = append(done, r.ID)
		}
		if len(done) > 0 {
			logErr("outbox done", w.svc.st.OutboxDone(ctx, done))
		}
		wait := interval
		if len(rows) >= 100 {
			wait = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// maintenanceLoop creates partitions ahead and prunes idempotency / outbox
// rows. Hourly; also once at start.
func (w *Workers) maintenanceLoop(ctx context.Context) {
	run := func() {
		cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		if n, err := w.svc.st.EnsurePartitions(cctx, w.svc.settings.Int(KeyPartitionDaysAhead, 14)); err != nil {
			logErr("ensure partitions", err)
		} else if n > 0 {
			slog.Info("gifting: partitions created", "count", n)
		}
		keep := time.Duration(w.svc.settings.Int(KeyIdemRetentionDays, 7)) * 24 * time.Hour
		logErr("prune idem", second(w.svc.st.PruneIdem(cctx, keep)))
		logErr("prune outbox", second(w.svc.st.PruneOutbox(cctx, 7*24*time.Hour)))
	}
	run()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

func second[T any](_ T, err error) error { return err }
