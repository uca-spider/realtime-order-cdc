// Package store provides database access backed by a pgx connection pool and
// the sqlc-generated queries.
package store

import (
	"context"
	"fmt"

	pgxdecimal "github.com/jackc/pgx-shopspring-decimal"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/store/db"
)

// Store owns the connection pool and exposes the generated queries.
type Store struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
}

// New parses the DSN, builds a connection pool, registers the decimal codec on
// every connection, and verifies connectivity with a ping.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	// Register the shopspring/decimal codec on each new pooled connection.
	// Without this, pgx has no idea how to map Postgres NUMERIC to
	// decimal.Decimal, and any query touching a money column fails at runtime.
	// (See docs/adr/0002-money-representation.md.)
	poolCfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		pgxdecimal.Register(conn.TypeMap())
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}

	// Ping now so a bad DSN or an unreachable DB fails at startup, not on the
	// first request.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &Store{Pool: pool, Queries: db.New(pool)}, nil
}

// Ping verifies the database is reachable. The HTTP readiness probe uses it.
func (s *Store) Ping(ctx context.Context) error {
	return s.Pool.Ping(ctx)
}

// Close releases all pooled connections.
func (s *Store) Close() {
	s.Pool.Close()
}
