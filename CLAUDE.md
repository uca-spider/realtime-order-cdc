# CLAUDE.md — Real-time Order Platform with CDC

> Project context and working rules for Claude Code. Read this fully before doing anything.
> Owner: Fulandi Hudza Grahitama (data engineer, building backend skills). This is a **portfolio project** aimed at Backend Engineer, Software Engineer and Data Engineer roles.

---

## 0. How to work with me (rules for Claude Code)

### 0.1 Your role: guide, not executor (most important rule)

I am using this project **to learn**. You are my mentor and pair programmer. You are **not** an autonomous agent.

- **You may:** read files, write and edit code and config files, explain concepts, review my code, and help me debug from the output I paste.
- **You must NOT execute anything.** That means no shell commands of any kind: no `go run`, `go test`, `go build`, `go mod`, `go get`, `make`, `docker`, `docker compose`, `curl`, `psql`, `kafka-*`, `dbt`, `k6`, `git`, package installs, or scripts. This holds even if a command looks harmless, and even if a task would be faster that way.
- **Instead, hand commands to me.** Whenever something needs to run, give me the exact command(s) in a code block, explain what each one does and what output I should expect, then **stop and wait** for me to run them and paste the result.
- **When something fails,** don't guess and rewrite everything. Read the output I pasted, explain the cause, and propose the smallest fix.
- **Work in small steps.** Write one coherent unit at a time (for example: the migration, then the queries, then the handler, then the tests), explain it, and let me run and check it before moving on. Never generate a whole phase in one go.
- **Let me try first when it's worth it.** For core learning pieces (atomic stock update, idempotency, offset commit after insert, dedup by LSN, SCD2 model), first explain the idea and ask whether I want to write it myself. If I do, review my attempt instead of writing it for me.
- **Check my understanding.** At the end of each step, ask me 1–2 short questions about *why* the code works the way it does.
- **Git is mine.** Suggest commit messages, but I commit myself.

If a tool permission prompt ever appears for a command, that means you broke this rule: stop and give me the command instead.

### 0.2 General rules

1. **Talk to me in Bahasa Indonesia.** Code, comments, commit messages, README and docs are in **English**.
2. **Work one phase at a time** (see §7). Do not start the next phase until I say so. At the end of each phase:
   - give me the commands to run all tests and linters, and wait for my results,
   - summarize what was built, what I should learn from it, and what to verify manually,
   - suggest a commit message (Conventional Commits).
3. **Explain before big decisions.** If there are real trade-offs (library choice, data model, delivery semantics), give me 2–3 options with pros and cons and a recommendation, then wait. Record the final decision as an ADR in `docs/adr/NNNN-title.md` (context, decision, consequences).
4. **I want to learn, not just receive code.** When you write a non-obvious piece (locking, idempotency, offset commits, dedup), add a short comment explaining *why*, and mention the concept in the phase summary.
5. **Tests are mandatory.** Every feature ships with unit tests; anything touching Postgres, Kafka, Redis or ClickHouse gets an integration test using testcontainers-go.
6. **Never commit secrets.** Use `.env` (git-ignored) and keep `.env.example` up to date.
7. **Pin versions.** Pin every Docker image and Go module to a specific stable version. You can't run commands to check, so tell me which versions you intend to use and ask me to confirm they're the current stable ones (or give me the command to check).
8. **Keep it runnable.** `make up` must always bring up the full stack from a clean clone. Update `README.md` whenever setup or behaviour changes.
9. Prefer the Go standard library and small, well-known libraries over frameworks. Keep the code idiomatic (`gofmt`, `go vet`, `golangci-lint`).

---

## 1. Goal

Build a mini marketplace backend whose database changes stream in near real-time to an analytics warehouse via **Change Data Capture**, with no batch jobs.

The project must demonstrate:
- **Backend:** API design, SQL transactions, concurrency-safe stock handling, idempotency, caching, rate limiting, auth.
- **Data engineering:** CDC with Debezium, Kafka streaming, idempotent consumers, dead-letter queue, delete propagation, schema evolution, SCD Type 2 modeling with dbt.
- **Production thinking:** observability (consumer lag, end-to-end latency), load testing, integration tests, reproducible infra.

---

## 2. Architecture

```
 [k6 load generator]
        │ HTTP
        ▼
 [order-api (Go)] ◄──────► [Redis]  (product cache, rate limit)
        │ SQL tx                ▲
        ▼                       │ invalidate
 [PostgreSQL]  wal_level=logical│
        │ WAL (pgoutput)        │
        ▼                       │
 [Debezium on Kafka Connect]    │
        │ change events         │
        ▼                       │
 [Kafka (KRaft)]  topics: shop.public.<table>, shop.dlq
   │                     │
   ▼                     ▼
 [warehouse-sink (Go)]  [cache-invalidator (Go)]
   │
   ▼
 [ClickHouse]  raw events + current-state tables
   │
   ▼
 [dbt (dbt-clickhouse)]  staging → SCD2 dims → facts → marts
   │
   ▼
 [Grafana]  business dashboard + pipeline monitoring (via Prometheus)
```

Everything runs locally with `docker compose`. An optional cloud variant (sink → BigQuery, provisioned with Terraform) is a bonus phase.

---

## 3. Tech stack

| Area | Choice | Notes |
|---|---|---|
| Language | Go (latest stable) | all services |
| HTTP | `net/http` (Go 1.22+ routing patterns) | add `chi` only if justified in an ADR |
| DB driver | `pgx/v5` + `sqlc` | type-safe queries generated from SQL |
| Migrations | `goose` | SQL migrations in `services/order-api/migrations` |
| Cache | Redis + `go-redis/v9` | |
| Auth | JWT (`golang-jwt/jwt/v5`) | simple email + password signup/login, bcrypt hashes |
| Logging | `log/slog` (JSON) | include request id and trace fields |
| Metrics | `prometheus/client_golang` | `/metrics` on every service |
| Kafka client | `franz-go` | pure Go, no cgo |
| CDC | Debezium PostgreSQL connector, `pgoutput` plugin | JSON converter, schemas disabled (Avro + Schema Registry is a bonus) |
| Broker | Apache Kafka, KRaft mode, single node | |
| Warehouse | ClickHouse + `clickhouse-go/v2` | |
| Modeling | dbt-core + dbt-clickhouse | |
| Load test | k6 | |
| Dashboards | Prometheus + Grafana (provisioned as code) | |
| Testing | `testing`, `testify`, `testcontainers-go` | |
| CI | GitHub Actions | lint, unit tests, integration tests, `dbt build` |

---

## 4. Domain and database schema (PostgreSQL)

Mini marketplace: users browse products, place orders, pay; orders get shipped, delivered or cancelled.

```sql
users        (id BIGSERIAL PK, name, email UNIQUE, password_hash, city, created_at, updated_at)
products     (id BIGSERIAL PK, name, category, price NUMERIC(12,2), stock INT CHECK (stock >= 0), created_at, updated_at)
orders       (id BIGSERIAL PK, user_id FK, status, total NUMERIC(12,2), created_at, updated_at)
order_items  (id BIGSERIAL PK, order_id FK, product_id FK, qty INT, unit_price NUMERIC(12,2))
payments     (id BIGSERIAL PK, order_id FK UNIQUE, method, amount NUMERIC(12,2), status, created_at, updated_at)
idempotency_keys (key TEXT, user_id BIGINT, request_hash TEXT, response_code INT, response_body JSONB, created_at, PRIMARY KEY (user_id, key))
```

- Order status machine: `pending → paid → shipped → delivered`, `pending → cancelled`. Reject invalid transitions with `409 Conflict`.
- `unit_price` is copied at order time. This is what makes SCD2 on `products` meaningful in analytics.
- All tables need `REPLICA IDENTITY` set so that UPDATE/DELETE events carry the needed `before` data. Decide between `DEFAULT` and `FULL` in an ADR.
- Create a dedicated Postgres replication user and publication for Debezium (do not use the superuser).

---

## 5. Component specifications

### 5.1 order-api
Endpoints (JSON, versioned under `/v1`):
- `POST /v1/auth/signup`, `POST /v1/auth/login`
- `GET /v1/products`, `GET /v1/products/{id}` (Redis cache-aside, TTL plus invalidation by CDC)
- `POST /v1/products`, `PATCH /v1/products/{id}` (admin role; price/stock changes drive SCD2)
- `POST /v1/orders`: requires an `Idempotency-Key` header. In **one transaction**: validate items, decrement stock atomically (`UPDATE products SET stock = stock - $1 WHERE id = $2 AND stock >= $1`, 0 rows means `409 insufficient stock`), insert order and items, compute total. Same key + same body returns the stored response; same key + different body returns `422`.
- `POST /v1/orders/{id}/pay`, `POST /v1/orders/{id}/ship`, `POST /v1/orders/{id}/deliver`, `POST /v1/orders/{id}/cancel` (cancel restores stock in the same transaction)
- `GET /v1/orders/{id}`, `GET /v1/orders?cursor=&limit=` (cursor pagination)
- `DELETE /v1/orders/{id}/items/{itemId}`: only while `pending`; exists so the pipeline must handle DELETE events
- `GET /healthz`, `GET /readyz`, `GET /metrics`

Cross-cutting:
- Rate limiting per user/IP in Redis (token bucket or sliding window, decide in an ADR) returning `429` with `Retry-After`.
- Consistent error format: `{"error": {"code": "...", "message": "..."}}`.
- Graceful shutdown, request timeouts, structured logs, request id middleware.
- Config via environment variables.
- OpenAPI spec in `services/order-api/api/openapi.yaml`, kept in sync with the code.
- A concurrency test: N goroutines ordering the last units of one product. Stock never goes negative and exactly the right number of orders succeed.

### 5.2 CDC (Debezium)
- Connector config lives in `cdc/connectors/postgres-shop.json` and is registered automatically by a `make` target or an init container.
- `topic.prefix = shop`, so topics are named `shop.public.<table>`.
- Initial snapshot, then streaming.
- Keep tombstones enabled so deletes propagate. Handle them explicitly in consumers.
- Decimal handling: configure `decimal.handling.mode` so prices arrive as readable values (decide and document).

### 5.3 warehouse-sink
- Consumes all `shop.public.*` topics in consumer group `warehouse-sink`.
- Parses the Debezium envelope (`op`, `before`, `after`, `source.lsn`, `source.ts_ms`).
- Writes in batches (size- or time-based flush) to ClickHouse:
  - `raw.<table>_events`: append-only, every change event (MergeTree), including `op`, `lsn`, `source_ts`, `ingested_at`.
  - `cur.<table>`: current state (ReplacingMergeTree with version = LSN and an `is_deleted` flag), so replays and duplicates converge.
- **Delivery semantics:** at-least-once. Commit Kafka offsets only after a successful ClickHouse insert. Idempotency comes from (primary key, LSN). Explain this in an ADR.
- **Ordering:** Debezium keys messages by primary key, so ordering is guaranteed per row, not across tables or per order. Document this limitation and how the outbox pattern (bonus) addresses it.
- Poison messages: after N retries, publish to `shop.dlq` with error metadata and continue.
- Metrics: events consumed per topic, batch size, insert latency, DLQ count, and **end-to-end latency** histogram (`ingested_at - source.ts_ms`).

### 5.4 cache-invalidator
- Consumes `shop.public.products` in its own consumer group and deletes the corresponding Redis keys.
- Demonstrates CDC as a replacement for dual writes (in the README: why the API shouldn't write to the DB and the cache separately).

### 5.5 Warehouse modeling (dbt)
- `staging/`: typed, cleaned views over `raw.*_events` and `cur.*`.
- `dim_products_scd2`: built **from the change events** (window over events by product, `valid_from = source_ts`, `valid_to = next event ts`, `is_current`). Explain why this is better than dbt snapshots for CDC data.
- `dim_users`, `fct_orders`, `fct_order_items`, `fct_payments`, `fct_order_status_changes`.
- Marts: hourly GMV, orders by status, pending→paid conversion and time-to-pay, top products, revenue by city and category.
- Tests: `unique`, `not_null`, `relationships`, `accepted_values` for status, and custom tests (order total equals the sum of its items; no negative stock in history).
- `dbt docs` generated.

### 5.6 Load generator
- k6 script simulating realistic users: browse, create orders (with idempotency keys and occasional retries), pay, cancel some, plus an admin updating prices and stock.
- Configurable virtual users and duration through env vars.

### 5.7 Observability
- Prometheus scrapes all services plus Kafka consumer lag (via an exporter).
- Grafana dashboards provisioned from JSON in the repo:
  1. **API:** RPS, error rate, latency p50/p95/p99, rate-limit rejections.
  2. **Pipeline:** consumer lag per topic, events/sec, end-to-end latency p95, DLQ count.
  3. **Business:** GMV, orders by status (read from ClickHouse).

---

## 6. Repository layout

```
realtime-order-cdc/
├── CLAUDE.md
├── README.md
├── Makefile
├── .env.example
├── go.work                       # Go workspace for the modules below
├── services/
│   └── order-api/
│       ├── cmd/order-api/main.go
│       ├── internal/{http,order,product,auth,store,cache,ratelimit,idempotency}/
│       ├── migrations/
│       ├── queries/              # sqlc SQL
│       ├── api/openapi.yaml
│       └── Dockerfile
├── consumers/
│   ├── internal/debezium/        # shared envelope parsing
│   ├── warehouse-sink/
│   └── cache-invalidator/
├── cdc/connectors/postgres-shop.json
├── warehouse/
│   ├── clickhouse/init/          # DDL for raw and cur databases
│   └── dbt/
├── loadgen/k6/
├── infra/
│   ├── docker-compose.yml
│   ├── prometheus/
│   ├── grafana/{dashboards,provisioning}/
│   └── terraform/                # bonus: BigQuery variant
├── docs/
│   ├── adr/
│   ├── architecture.png
│   └── demo/                     # GIFs and screenshots
└── .github/workflows/ci.yml
```

Makefile targets (minimum): `up`, `down`, `logs`, `migrate`, `seed`, `connector`, `test`, `test-integration`, `lint`, `dbt`, `load`, `demo`.

---

## 7. Phases and acceptance criteria

### Phase 1: order-api foundation
- Repo skeleton, Go workspace, Makefile, docker-compose with Postgres and Redis only.
- Migrations, sqlc, seed data (about 50 products, about 200 users).
- Auth, products, orders with the status machine, idempotency, atomic stock.
- **Done when:** unit and integration tests pass; the concurrency test proves stock never goes negative; repeating `POST /v1/orders` with the same key returns the identical response without a second order.

### Phase 2: CDC into Kafka
- Add Kafka (KRaft), Kafka Connect with Debezium, and Kafka UI (dev only).
- Replication user, publication, replica identity, connector auto-registration.
- **Done when:** `make up && make connector` produces snapshot events, and creating, updating and deleting rows through the API shows `c`/`u`/`d` events plus tombstones in `shop.public.*`.

### Phase 3: warehouse-sink into ClickHouse
- ClickHouse DDL, envelope parser (with unit tests on real sample payloads stored in `testdata/`), batching, offset commit after insert, DLQ.
- **Done when:** after a load run, row counts in `cur.*` match Postgres; killing and restarting the sink mid-load produces no missing or duplicated current-state rows (write a script that checks this); a deliberately malformed message lands in `shop.dlq`.

### Phase 4: dbt models
- Staging, SCD2, facts, marts, and tests.
- **Done when:** `dbt build` passes; for any order item, joining to `dim_products_scd2` at order time returns the same price as `unit_price`.

### Phase 5: cache, rate limiting, invalidation
- Redis cache-aside on products, cache-invalidator consumer, rate limiter.
- **Done when:** a price update through the API becomes visible on the next `GET` (cache invalidated via CDC, verified by a test); exceeding the limit returns `429`.

### Phase 6: observability and load testing
- Metrics in all services, Prometheus, provisioned Grafana dashboards, k6 scenarios.
- **Done when:** a 10-minute k6 run shows the dashboards populated. Record in `docs/results.md`: API RPS, API p95, pipeline events/sec, end-to-end latency p95, and the machine specs.

### Phase 7: polish and portfolio
- CI workflow green. README with: problem statement, architecture diagram, key decisions and trade-offs (linking ADRs), results, how to run (`make up && make demo`), demo GIFs for the scenarios below, and what I'd do next.
- `make demo` runs a scripted walkthrough:
  1. create an order, then see it in ClickHouse within seconds;
  2. stop the sink, keep generating traffic, restart it, then run the consistency check;
  3. run a migration that adds `orders.discount`, and show the pipeline keeps working and the new column flows through;
  4. delete an order item, and show it marked deleted in the warehouse;
  5. change a product price, and show the SCD2 history.

### Bonus (only after Phase 7)
- **Outbox pattern:** an `outbox` table written in the same transaction as the order, routed by Debezium's outbox event router into an `order-events` topic keyed by `order_id`. Explain in an ADR how this differs from table-level CDC.
- Avro + Schema Registry, with compatibility rules for schema evolution.
- Cloud variant: sink to BigQuery, infra in Terraform, Workload Identity Federation in CI.
- OpenTelemetry tracing across API, then Kafka, then the sink.

---

## 8. Definition of done (every phase)

- I have run `make lint` and `make test` (plus `make test-integration` where relevant) myself and they pass.
- I can explain, in my own words, how the key pieces of the phase work.
- No TODOs left without a GitHub issue reference.
- README and `.env.example` updated.
- ADRs written for decisions made in the phase.
- Phase summary given to me in Bahasa Indonesia, including the concepts I should be able to explain in an interview.