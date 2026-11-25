# realtime-order-cdc

A mini marketplace backend whose database changes stream in near real-time to an
analytics warehouse via **Change Data Capture** — no batch jobs.

> ⚠️ **Work in progress.** Building phase by phase (see `CLAUDE.md` §7).
> Current status: **Phase 1 — order-api foundation (step 1: repo scaffolding).**

## What this project demonstrates

- **Backend:** API design, SQL transactions, concurrency-safe stock handling,
  idempotency, caching, rate limiting, JWT auth.
- **Data engineering:** CDC with Debezium, Kafka streaming, idempotent consumers,
  dead-letter queue, delete propagation, schema evolution, SCD Type 2 with dbt.
- **Production thinking:** observability (consumer lag, end-to-end latency),
  load testing, integration tests, reproducible infra.

## Architecture

See `CLAUDE.md` §2 for the full diagram. High level:

```
k6 → order-api (Go) → PostgreSQL → Debezium → Kafka → warehouse-sink → ClickHouse → dbt → Grafana
                   ↘ Redis (cache + rate limit)        ↘ cache-invalidator
```

## Tech stack

Go, PostgreSQL (`pgx` + `sqlc`, `goose` migrations), Redis, Kafka (KRaft) +
Debezium, ClickHouse, dbt, Prometheus + Grafana, k6. Full table: `CLAUDE.md` §3.

## Getting started (local, via WSL2)

Prerequisites: Go 1.27.x, Docker Desktop with WSL integration, GNU Make,
`sqlc`, `goose`, `golangci-lint`. See `docs/adr/0001-dev-environment-wsl.md`.

```bash
cp .env.example .env     # adjust if needed
make help                # list available targets
make up                  # start Postgres + Redis (available from Phase 1, step 2)
```

More setup steps are documented as each phase lands.

## Repository layout

```
services/order-api/   # the HTTP API (Phase 1)
consumers/            # warehouse-sink + cache-invalidator (Phase 2/3)
cdc/                  # Debezium connector config (Phase 2)
warehouse/            # ClickHouse DDL + dbt (Phase 3/4)
loadgen/k6/           # load tests (Phase 6)
infra/                # docker-compose, Prometheus, Grafana (Phase 1+)
docs/adr/             # architecture decision records
```

## Decisions

Key trade-offs are recorded as ADRs in [`docs/adr/`](docs/adr/).
