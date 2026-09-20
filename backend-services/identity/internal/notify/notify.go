// Package notify delivers verification and reset codes.
//
// Delivery is asynchronous and bounded on purpose. Email and SMS providers are
// slow and fail often, and a signup must never wait on one: the API answers
// "we sent a code" and the send happens on a worker. If the provider is down
// or the queue is full we log and drop rather than stall the request — the
// client already has a "resend" path, which is the recovery mechanism users
// actually reach for when a mobile mail app never shows the message.
package notify

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Message is one outbound notification.
type Message struct {
	Channel int16 // store.ChannelEmail / store.ChannelSMS
	To      string
	Subject string
	Body    string
}

// Transport actually delivers a message. Implementations must respect ctx.
type Transport interface {
	Send(ctx context.Context, m Message) error
	Name() string
}

// LogTransport writes the message to the service log instead of sending it.
// This is the default until SMTP/SMS credentials are configured, so every
// flow is testable end to end without a provider account.
type LogTransport struct {
	// RevealCode controls whether the body (which contains the code) is
	// logged. Never enable this in production.
	RevealCode bool
}

// Name identifies the transport in logs.
func (LogTransport) Name() string { return "log" }

// Send logs the delivery.
func (t LogTransport) Send(_ context.Context, m Message) error {
	attrs := []any{"channel", m.Channel, "to", mask(m.To), "subject", m.Subject}
	if t.RevealCode {
		attrs = append(attrs, "body", m.Body)
	}
	slog.Info("notify (log transport)", attrs...)
	return nil
}

// mask keeps a destination greppable without writing a full address to disk.
func mask(to string) string {
	if len(to) <= 4 {
		return "***"
	}
	return to[:2] + "***" + to[len(to)-2:]
}

const (
	queueSize  = 4096
	workers    = 4
	sendBudget = 10 * time.Second
)

// Dispatcher is a bounded worker pool in front of a Transport.
type Dispatcher struct {
	transport Transport
	queue     chan Message
	wg        sync.WaitGroup
	dropped   atomicCounter
}

// NewDispatcher starts the workers.
func NewDispatcher(t Transport) *Dispatcher {
	d := &Dispatcher{transport: t, queue: make(chan Message, queueSize)}
	d.wg.Add(workers)
	for i := 0; i < workers; i++ {
		go d.work()
	}
	return d
}

func (d *Dispatcher) work() {
	defer d.wg.Done()
	for m := range d.queue {
		ctx, cancel := context.WithTimeout(context.Background(), sendBudget)
		if err := d.transport.Send(ctx, m); err != nil {
			// A failed send is not an account problem. The user retries via
			// "resend", so we record it and move on instead of retrying here
			// and holding a worker hostage to a dead provider.
			slog.Warn("notify send failed", "transport", d.transport.Name(), "to", mask(m.To), "err", err)
		}
		cancel()
	}
}

// Enqueue hands a message to the workers. It never blocks: a full queue means
// the provider is backed up, and dropping is better than stalling signups.
func (d *Dispatcher) Enqueue(m Message) {
	select {
	case d.queue <- m:
	default:
		d.dropped.add(1)
		slog.Warn("notify queue full; message dropped", "to", mask(m.To), "dropped_total", d.dropped.load())
	}
}

// Close drains the queue and stops the workers.
func (d *Dispatcher) Close() {
	close(d.queue)
	d.wg.Wait()
}

type atomicCounter struct {
	mu sync.Mutex
	n  uint64
}

func (c *atomicCounter) add(n uint64) {
	c.mu.Lock()
	c.n += n
	c.mu.Unlock()
}

func (c *atomicCounter) load() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}
