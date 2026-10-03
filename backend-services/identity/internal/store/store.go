// Package store is the identity persistence layer over pgx. Every query is a
// named access pattern backed by an index created in the migrations; there
// are no ad-hoc scans. All statements carry the caller's context deadline.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// New connects with sane pool limits.
func New(ctx context.Context, dbURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 16
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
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

// Pool exposes the pool for migrations/health only.
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// ErrNotFound is the store-level missing-row error.
var ErrNotFound = errors.New("store: not found")

// ErrConflict is a unique-key clash the handler can turn into a 409 (e.g. a
// second app-version row with the same version string).
var ErrConflict = errors.New("store: conflict")

// UniqueViolation reports which unique constraint a write violated, if any.
func UniqueViolation(err error) (constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}

// ForeignKey reports a missing referenced row (e.g. unknown country).
func ForeignKey(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// SchemaMissing reports a missing table, column, or sequence — usually an
// unapplied migration for the role engine.
func SchemaMissing(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	switch pgErr.Code {
	case "42P01", // undefined_table
		"42703", // undefined_column
		"42704": // undefined_object (sequence, etc.)
		return true
	}
	return false
}

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
