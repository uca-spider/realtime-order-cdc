-- name: GetProductByID :one
SELECT * FROM products
WHERE id = $1;

-- name: ListProducts :many
SELECT * FROM products
ORDER BY id
LIMIT $1 OFFSET $2;

-- name: CreateProduct :one
INSERT INTO products (name, category, price, stock)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateProduct :one
UPDATE products
SET name = $2,
    category = $3,
    price = $4,
    stock = $5
WHERE id = $1
RETURNING *;
