-- +goose Up

-- Shared trigger function: keep updated_at accurate no matter who writes the
-- row (app, migration, manual fix). Wrapped in StatementBegin/End because the
-- function body contains semicolons, which goose would otherwise split on.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- users -----------------------------------------------------------------------
-- `role` is not in the original schema spec but is required by §5.1 (admin-only
-- product endpoints). `city` is nullable because API signup does not collect it;
-- seed users will have it for the "revenue by city" analytics.
CREATE TABLE users (
    id            BIGSERIAL   PRIMARY KEY,
    name          TEXT        NOT NULL,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'customer'
                              CHECK (role IN ('customer', 'admin')),
    city          TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- products --------------------------------------------------------------------
-- Money is NUMERIC(12,2), never float, to avoid binary rounding errors.
-- CHECK (stock >= 0) is the last line of defense: even a buggy app cannot drive
-- stock negative. This complements the atomic decrement added later (step 10).
CREATE TABLE products (
    id         BIGSERIAL     PRIMARY KEY,
    name       TEXT          NOT NULL,
    category   TEXT          NOT NULL,
    price      NUMERIC(12,2) NOT NULL CHECK (price >= 0),
    stock      INTEGER       NOT NULL CHECK (stock >= 0),
    created_at TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ   NOT NULL DEFAULT now()
);

CREATE INDEX idx_products_category ON products (category);

CREATE TRIGGER products_set_updated_at
    BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- orders ----------------------------------------------------------------------
-- status is TEXT + CHECK instead of a Postgres ENUM: enums are painful to
-- evolve (ALTER TYPE) and less friendly to CDC/Debezium and dbt accepted_values.
CREATE TABLE orders (
    id         BIGSERIAL     PRIMARY KEY,
    user_id    BIGINT        NOT NULL REFERENCES users (id),
    status     TEXT          NOT NULL DEFAULT 'pending'
                             CHECK (status IN ('pending', 'paid', 'shipped', 'delivered', 'cancelled')),
    total      NUMERIC(12,2) NOT NULL DEFAULT 0 CHECK (total >= 0),
    created_at TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ   NOT NULL DEFAULT now()
);

-- Composite index supports cursor pagination per user (GET /orders?cursor=),
-- which lists a user's orders by id descending.
CREATE INDEX idx_orders_user_id_id ON orders (user_id, id DESC);

CREATE TRIGGER orders_set_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- order_items -----------------------------------------------------------------
-- unit_price is COPIED at order time (not read live from products), which is
-- exactly what makes SCD2 on products meaningful in analytics later.
CREATE TABLE order_items (
    id         BIGSERIAL     PRIMARY KEY,
    order_id   BIGINT        NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id BIGINT        NOT NULL REFERENCES products (id),
    qty        INTEGER       NOT NULL CHECK (qty > 0),
    unit_price NUMERIC(12,2) NOT NULL CHECK (unit_price >= 0)
);

-- Postgres does NOT auto-index foreign keys; these keep joins and FK checks fast.
CREATE INDEX idx_order_items_order_id   ON order_items (order_id);
CREATE INDEX idx_order_items_product_id ON order_items (product_id);

-- payments --------------------------------------------------------------------
-- order_id is UNIQUE: at most one payment per order.
CREATE TABLE payments (
    id         BIGSERIAL     PRIMARY KEY,
    order_id   BIGINT        NOT NULL UNIQUE REFERENCES orders (id),
    method     TEXT          NOT NULL
                             CHECK (method IN ('card', 'bank_transfer', 'ewallet', 'cash')),
    amount     NUMERIC(12,2) NOT NULL CHECK (amount >= 0),
    status     TEXT          NOT NULL DEFAULT 'pending'
                             CHECK (status IN ('pending', 'succeeded', 'failed')),
    created_at TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ   NOT NULL DEFAULT now()
);

CREATE TRIGGER payments_set_updated_at
    BEFORE UPDATE ON payments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- idempotency_keys ------------------------------------------------------------
-- Composite PK (user_id, key) scopes idempotency per user: the same key from
-- two different users must not collide. request_hash lets us detect the
-- "same key + different body" case (-> 422). The stored response is replayed
-- verbatim when the same key + same body arrives again.
CREATE TABLE idempotency_keys (
    user_id       BIGINT      NOT NULL REFERENCES users (id),
    key           TEXT        NOT NULL,
    request_hash  TEXT        NOT NULL,
    response_code INTEGER     NOT NULL,
    response_body JSONB       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);

-- +goose Down
DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
DROP TABLE IF EXISTS products;
DROP TABLE IF EXISTS users;
-- +goose StatementBegin
DROP FUNCTION IF EXISTS set_updated_at();
-- +goose StatementEnd
