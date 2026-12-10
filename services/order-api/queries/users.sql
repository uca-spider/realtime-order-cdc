-- name: CreateUser :one
-- The UNIQUE constraint on email is what actually prevents duplicate accounts.
-- A "SELECT first, then INSERT" check would still race under concurrency, so the
-- handler relies on the constraint violation (SQLSTATE 23505) instead.
INSERT INTO users (name, email, password_hash, role, city)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1;
