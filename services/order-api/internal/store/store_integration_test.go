//go:build integration

package store_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	// Registers the "pgx" driver for database/sql, used only to run migrations.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/store"
	"github.com/uca-spider/realtime-order-cdc/services/order-api/internal/store/db"
)

// startPostgres spins up a throwaway Postgres container and returns its DSN.
func startPostgres(ctx context.Context, t *testing.T) string {
	t.Helper()

	container, err := postgres.Run(ctx, "postgres:17.6",
		postgres.WithDatabase("shop"),
		postgres.WithUsername("shop"),
		postgres.WithPassword("shop_dev_password"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	return dsn
}

// applyMigrations runs the goose migrations against the container database.
func applyMigrations(t *testing.T, dsn string) {
	t.Helper()

	sqlDB, err := sql.Open("pgx", dsn)
	require.NoError(t, err)
	defer sqlDB.Close()

	require.NoError(t, goose.SetDialect("postgres"))
	// Path is relative to this test file: internal/store -> ../../migrations.
	require.NoError(t, goose.Up(sqlDB, "../../migrations"))
}

// TestProductDecimalRoundTrip proves that a fractional money value survives a
// full write/read cycle through pgx + the shopspring/decimal codec, exactly.
func TestProductDecimalRoundTrip(t *testing.T) {
	ctx := context.Background()

	dsn := startPostgres(ctx, t)
	applyMigrations(t, dsn)

	st, err := store.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(st.Close)

	want := decimal.RequireFromString("19.99")

	created, err := st.Queries.CreateProduct(ctx, db.CreateProductParams{
		Name:     "Widget",
		Category: "misc",
		Price:    want,
		Stock:    5,
	})
	require.NoError(t, err)

	got, err := st.Queries.GetProductByID(ctx, created.ID)
	require.NoError(t, err)

	// Equal compares decimal values, not their textual form.
	require.True(t, want.Equal(got.Price),
		"price mismatch: want %s, got %s", want, got.Price)
	require.Equal(t, int32(5), got.Stock)
}
