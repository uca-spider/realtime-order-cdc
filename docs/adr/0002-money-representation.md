# ADR 0002: Money representation (NUMERIC in Postgres, decimal.Decimal in Go)

- Status: Accepted
- Date: 2026-11-25

## Context

The system handles money in several places: product price, order total,
order-item unit price, and payment amount. Two choices interact:

1. The database column type.
2. The Go type that sqlc generates for that column.

Floating point (`float64` / Postgres `float`) is unacceptable for money because
binary floating point cannot represent decimal fractions exactly (`0.1 + 0.2 !=
0.3`), producing rounding errors that accumulate across orders.

On the Go side, sqlc + pgx offers a few options for a `NUMERIC` column:

- **`pgtype.Numeric`** (sqlc/pgx default): exact, no extra dependency, but
  awkward for business logic and JSON.
- **`string`**: exact as text, no dependency, but every arithmetic operation
  must happen in SQL or via manual parsing.
- **`github.com/shopspring/decimal.Decimal`**: exact decimal arithmetic in Go,
  idiomatic, at the cost of one dependency and registering a pgx codec.

Phase 1 computes order totals (sum of `qty * unit_price`) and compares payment
amounts, so clean, exact arithmetic in Go has real value.

## Decision

- Database columns stay **`NUMERIC(12,2)`**.
- sqlc maps `numeric` to **`github.com/shopspring/decimal.Decimal`** (and
  `decimal.NullDecimal` for nullable columns) via an override in `sqlc.yaml`.
- The pgx connection pool registers the decimal codec
  (`github.com/jackc/pgx-shopspring-decimal`) so pgx can scan/encode `NUMERIC`
  as `decimal.Decimal`. This wiring is added when the pool is created.

## Consequences

- Money math in Go is exact and readable (`a.Add(b)`, `price.Mul(qty)`), no
  float rounding.
- Two new dependencies: `shopspring/decimal` and `pgx-shopspring-decimal`.
- The pool setup must register the codec, otherwise scans into
  `decimal.Decimal` fail at runtime; this is a one-time wiring step and will be
  covered by integration tests.
- HTTP DTOs decide how money is serialized (e.g. as a string) independently of
  the storage/computation type.
