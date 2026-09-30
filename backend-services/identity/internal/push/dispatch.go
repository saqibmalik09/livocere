package push

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"sync"
	"time"

	"xani.dev/identity/internal/store"
)

const (
	claimBatch    = 200
	claimLease    = 90 * time.Second
	sendParallel  = 16
	sendTimeout   = 8 * time.Second
	maxAttempts   = 5
	idlePoll      = 2 * time.Second
	followerPage  = 5000
	liveCooldown  = 15 * time.Minute
	pruneAfter    = 72 * time.Hour
	pruneInterval = 10 * time.Minute
)

// Dispatcher is the one way features send a push. Notify writes a durable
// event + per-recipient delivery rows and returns; the worker loop resolves
// preferences and devices, sends, retries with backoff, and cleans dead tokens.
// Nothing on a request path waits for Google.
type Dispatcher struct {
	st     *store.Store
	sender *Sender
	ids    func() int64
	wake   chan struct{}

	liveMu   sync.Mutex
	liveLast map[int64]time.Time // host → last follower fan-out
}

// NewDispatcher wires the dispatcher; Run starts its worker.
func NewDispatcher(st *store.Store, sender *Sender, ids func() int64) *Dispatcher {
	return &Dispatcher{st: st, sender: sender, ids: ids, wake: make(chan struct{}, 1), liveLast: map[int64]time.Time{}}
}

// Sender exposes the provider client (calls stay on their direct path).
func (d *Dispatcher) Sender() *Sender {
	if d == nil {
		return nil
	}
	return d.sender
}

// Notify queues one note for the given accounts. Invalid routes and unknown
// categories are dropped here so nothing malformed reaches a device.
func (d *Dispatcher) Notify(ctx context.Context, userIDs []int64, n Note) {
	if d == nil || len(userIDs) == 0 {
		return
	}
	spec, ok := Lookup(n.Category)
	if !ok || !ValidRoute(n.Dest, n.Params) {
		slog.Warn("push: dropped invalid note", "category", n.Category, "dest", n.Dest)
		return
	}
	ev := d.event(spec, n)
	if err := d.st.InsertPushEvent(ctx, ev, userIDs); err != nil {
		slog.Warn("push: enqueue", "category", n.Category, "err", err)
		return
	}
	d.kick()
}

// NotifyFollowersLive tells a host's followers they went live, once per
// cooldown so a host who restarts a stream does not spam everyone.
func (d *Dispatcher) NotifyFollowersLive(hostID int64, n Note) {
	if d == nil || hostID == 0 {
		return
	}
	d.liveMu.Lock()
	if last, ok := d.liveLast[hostID]; ok && time.Since(last) < liveCooldown {
		d.liveMu.Unlock()
		return
	}
	d.liveLast[hostID] = time.Now()
	if len(d.liveLast) > 50_000 {
		for k, t := range d.liveLast {
			if time.Since(t) > liveCooldown {
				delete(d.liveLast, k)
			}
		}
	}
	d.liveMu.Unlock()

	n.Category = CatLive
	if !ValidRoute(n.Dest, n.Params) {
		return
	}
	spec, _ := Lookup(CatLive)
	ev := d.event(spec, n)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if err := d.st.InsertPushEvent(ctx, ev, nil); err != nil {
			slog.Warn("push: live event", "err", err)
			return
		}
		var after int64
		for {
			last, got, err := d.st.EnqueueFollowerPush(ctx, ev.ID, hostID, after, followerPage)
			if err != nil {
				slog.Warn("push: live fan-out", "host", hostID, "err", err)
				return
			}
			d.kick()
			if got < followerPage {
				return
			}
			after = last
		}
	}()
}

func (d *Dispatcher) event(spec Spec, n Note) store.PushEvent {
	return store.PushEvent{
		ID: d.ids(), Category: string(spec.Category), Title: Clip(n.Title, 80), Body: Clip(n.Body, 180),
		Dest: n.Dest, Params: n.Params, Tag: n.Tag, Image: n.Image, TTLSec: int32(spec.TTLSec),
	}
}

func (d *Dispatcher) kick() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Run drains the delivery queue until ctx ends.
func (d *Dispatcher) Run(ctx context.Context) {
	if d == nil {
		return
	}
	go d.prune(ctx)
	for {
		n := d.drainOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if n == claimBatch {
			continue
		}
		t := time.NewTimer(idlePoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-d.wake:
			t.Stop()
		case <-t.C:
		}
	}
}

func (d *Dispatcher) drainOnce(ctx context.Context) int {
	jobs, err := d.st.ClaimPushDeliveries(ctx, claimBatch, claimLease)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("push: claim", "err", err)
		}
		return 0
	}
	if len(jobs) == 0 {
		return 0
	}
	outs := d.deliver(ctx, jobs)
	if err := d.st.FinishPushDeliveries(context.WithoutCancel(ctx), outs); err != nil {
		slog.Warn("push: finish", "err", err)
	}
	return len(jobs)
}

type send struct {
	job   int
	token store.PushToken
}

func (d *Dispatcher) deliver(ctx context.Context, jobs []store.PushJob) []store.PushOutcome {
	outs := make([]store.PushOutcome, len(jobs))
	eventIDs := make([]int64, 0, 4)
	userIDs := make([]int64, 0, len(jobs))
	seenE := map[int64]bool{}
	seenU := map[int64]bool{}
	for i, j := range jobs {
		outs[i] = store.PushOutcome{EventID: j.EventID, UserID: j.UserID, State: store.PushSent}
		if !seenE[j.EventID] {
			seenE[j.EventID] = true
			eventIDs = append(eventIDs, j.EventID)
		}
		if !seenU[j.UserID] {
			seenU[j.UserID] = true
			userIDs = append(userIDs, j.UserID)
		}
	}
	if !d.sender.Ready() {
		for i, j := range jobs {
			outs[i] = retryOrFail(j, "provider_not_configured")
		}
		return outs
	}
	events, err := d.st.PushEventsByIDs(ctx, eventIDs)
	if err != nil {
		return retryAll(jobs, "events_unavailable")
	}
	muted, err := d.st.NotificationMutedMany(ctx, userIDs)
	if err != nil {
		return retryAll(jobs, "prefs_unavailable")
	}
	tokens, err := d.st.PushTokensForUsers(ctx, userIDs)
	if err != nil {
		return retryAll(jobs, "tokens_unavailable")
	}
	byUser := make(map[int64][]store.PushToken, len(userIDs))
	for _, t := range tokens {
		byUser[t.UserID] = append(byUser[t.UserID], t)
	}

	sends := make([]send, 0, len(jobs))
	for i, j := range jobs {
		ev, ok := events[j.EventID]
		switch {
		case !ok:
			outs[i] = skip(j, "event_gone")
		case time.Since(ev.CreatedAt) > time.Duration(ev.TTLSec)*time.Second:
			outs[i] = skip(j, "expired")
		case !Allowed(Category(ev.Category), muted[j.UserID]):
			outs[i] = skip(j, "muted")
		case len(byUser[j.UserID]) == 0:
			outs[i] = skip(j, "no_token")
		default:
			for _, t := range byUser[j.UserID] {
				sends = append(sends, send{job: i, token: t})
			}
		}
	}

	type result struct {
		job     int
		device  int64
		token   string
		outcome Outcome
		err     error
	}
	results := make([]result, len(sends))
	sem := make(chan struct{}, sendParallel)
	var wg sync.WaitGroup
	for k, sd := range sends {
		wg.Add(1)
		sem <- struct{}{}
		go func(k int, sd send) {
			defer wg.Done()
			defer func() { <-sem }()
			j := jobs[sd.job]
			ev := events[j.EventID]
			sctx, cancel := context.WithTimeout(ctx, sendTimeout)
			err := d.sender.Send(sctx, sd.token.Token, ev.ID, Note{
				Category: Category(ev.Category), Title: ev.Title, Body: ev.Body,
				Dest: ev.Dest, Params: ev.Params, Tag: ev.Tag, Image: ev.Image, To: j.UserID,
			})
			cancel()
			r := result{job: sd.job, device: sd.token.DeviceID, token: sd.token.Token, err: err}
			if err != nil {
				r.outcome = Classify(err)
			}
			results[k] = r
		}(k, sd)
	}
	wg.Wait()

	delivered := map[int]bool{}
	lastFail := map[int]result{}
	var okDev, badDev []int64
	for _, r := range results {
		if r.err == nil {
			delivered[r.job] = true
			okDev = append(okDev, r.device)
			continue
		}
		badDev = append(badDev, r.device)
		if r.outcome == OutcomeDead {
			if err := d.st.ClearPushToken(ctx, r.token); err != nil {
				slog.Warn("push: clear dead token", "device", r.device, "err", err)
			}
		}
		if prev, ok := lastFail[r.job]; !ok || prev.outcome == OutcomeDead {
			lastFail[r.job] = r
		}
	}
	_ = d.st.MarkPushTokens(ctx, okDev, badDev)
	for job, r := range lastFail {
		if delivered[job] {
			continue
		}
		j := jobs[job]
		switch r.outcome {
		case OutcomeDead:
			outs[job] = skip(j, "dead_token")
		case OutcomeReject:
			outs[job] = store.PushOutcome{EventID: j.EventID, UserID: j.UserID, State: store.PushFailed, Reason: reasonOf(r.err)}
			slog.Warn("push: provider rejected", "category", events[j.EventID].Category, "err", r.err)
		default:
			outs[job] = retryOrFail(j, reasonOf(r.err))
		}
	}
	return outs
}

func reasonOf(err error) string {
	if fe, ok := err.(*FCMError); ok {
		return "fcm_" + strconv.Itoa(fe.Status) + "_" + fe.Code
	}
	switch Classify(err) {
	case OutcomeConfig:
		return "provider_config"
	default:
		return "provider_unavailable"
	}
}

func skip(j store.PushJob, reason string) store.PushOutcome {
	return store.PushOutcome{EventID: j.EventID, UserID: j.UserID, State: store.PushSkipped, Reason: reason}
}

// retryOrFail backs off exponentially with jitter (10s, 40s, 2.5m, 10m) and
// gives up after maxAttempts.
func retryOrFail(j store.PushJob, reason string) store.PushOutcome {
	if j.Attempts >= maxAttempts {
		return store.PushOutcome{EventID: j.EventID, UserID: j.UserID, State: store.PushFailed, Reason: reason}
	}
	return store.PushOutcome{EventID: j.EventID, UserID: j.UserID, State: store.PushPending, Reason: reason,
		NextAt: time.Now().Add(Backoff(int(j.Attempts)))}
}

// Backoff is the wait before retry number attempt (1-based), ±20 % jitter.
func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	base := 10 * time.Second << (2 * (attempt - 1))
	if base > 30*time.Minute {
		base = 30 * time.Minute
	}
	jitter := time.Duration(rand.Int64N(int64(base)/5+1)) - base/10
	return base + jitter
}

func retryAll(jobs []store.PushJob, reason string) []store.PushOutcome {
	outs := make([]store.PushOutcome, len(jobs))
	for i, j := range jobs {
		outs[i] = retryOrFail(j, reason)
	}
	return outs
}

func (d *Dispatcher) prune(ctx context.Context) {
	t := time.NewTicker(pruneInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for {
			n, err := d.st.PrunePushEvents(ctx, time.Now().Add(-pruneAfter), 2000)
			if err != nil || n < 2000 {
				break
			}
		}
	}
}
