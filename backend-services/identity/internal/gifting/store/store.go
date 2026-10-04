// Package store is the gifting engine's persistence layer: its own pgx pool
// (same database, own limits and timeouts so a gifting storm cannot starve
// login or chat), the `gifting` schema only, plus the shared wallet ledger
// through the identity store's ApplyEntryTx.
//
// Every statement is a named access pattern backed by an index in
// 00060_gifting.sql. Facts are partitioned by created_at; every fact query
// carries a created_at bound so Postgres prunes partitions.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the gifting pool.
type Store struct {
	pool *pgxpool.Pool
}

// Options bound the pool. Zero values take the defaults below.
type Options struct {
	MaxConns     int32
	MinConns     int32
	QueryTimeout time.Duration
}

// New opens the gifting pool on the same DSN as the identity store.
func New(ctx context.Context, dbURL string, o Options) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 24
	if o.MaxConns > 0 {
		cfg.MaxConns = o.MaxConns
	}
	cfg.MinConns = 2
	if o.MinConns > 0 {
		cfg.MinConns = o.MinConns
	}
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	// Statement timeout is the per-connection ceiling: a runaway query dies
	// in the database, not after it has held a connection for a minute.
	timeout := 5 * time.Second
	if o.QueryTimeout > 0 {
		timeout = o.QueryTimeout
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = itoa(int64(timeout / time.Millisecond))
	cfg.ConnConfig.RuntimeParams["application_name"] = "identity-gifting"
	cfg.ConnConfig.RuntimeParams["search_path"] = "gifting, public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Pool is for health checks only.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Begin opens a transaction on the gifting pool.
func (s *Store) Begin(ctx context.Context) (pgx.Tx, error) { return s.pool.Begin(ctx) }

// DB is what both the pool and a transaction satisfy.
type DB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ErrNotFound is the missing-row error.
var ErrNotFound = errors.New("gifting: not found")

// ErrConflict is a unique-key clash (duplicate name, stale version).
var ErrConflict = errors.New("gifting: conflict")

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// UniqueViolation reports a 23505.
func UniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// Health is one cheap probe per pool for the admin health card.
type Health struct {
	Pending      int64     `json:"pending_allocations"`
	Failed       int64     `json:"failed_allocations"`
	OutboxQueued int64     `json:"outbox_queued"`
	OldestPendAt time.Time `json:"oldest_pending_at,omitempty"`
	PoolTotal    int32     `json:"pool_total"`
	PoolIdle     int32     `json:"pool_idle"`
	PoolAcquired int32     `json:"pool_acquired"`
}

// Health reads queue depths from the partial indexes (index-only, bounded to
// the last two days of partitions).
func (s *Store) Health(ctx context.Context) (Health, error) {
	var h Health
	since := time.Now().UTC().Add(-48 * time.Hour)
	var oldest *time.Time
	err := s.pool.QueryRow(ctx,
		`SELECT
		   (SELECT count(*) FROM gifting.distribution_ledger WHERE settle_state = 2 AND created_at >= $1),
		   (SELECT count(*) FROM gifting.distribution_ledger WHERE settle_state = 4 AND created_at >= $1),
		   (SELECT count(*) FROM gifting.outbox WHERE done_at IS NULL),
		   (SELECT min(created_at) FROM gifting.distribution_ledger WHERE settle_state = 2 AND created_at >= $1)`,
		since).Scan(&h.Pending, &h.Failed, &h.OutboxQueued, &oldest)
	if err != nil {
		return h, err
	}
	if oldest != nil {
		h.OldestPendAt = *oldest
	}
	st := s.pool.Stat()
	h.PoolTotal, h.PoolIdle, h.PoolAcquired = st.TotalConns(), st.IdleConns(), st.AcquiredConns()
	return h, nil
}
