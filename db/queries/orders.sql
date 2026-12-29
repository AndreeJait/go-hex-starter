-- name: CreateOrder :exec
INSERT INTO orders (id, customer_id, amount_cents, currency, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: GetOrder :one
SELECT id, customer_id, amount_cents, currency, status, created_at, updated_at
FROM orders
WHERE id = $1;

-- name: UpdateOrderStatus :execrows
UPDATE orders
SET status = sqlc.arg(status), updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id) AND status = sqlc.arg(from_status);

-- name: ListPendingBefore :many
SELECT id, customer_id, amount_cents, currency, status, created_at, updated_at
FROM orders
WHERE status = 'pending' AND created_at < $1
ORDER BY created_at, id
LIMIT $2;

-- Newest first, after a position (keyset pagination): late pages are as fast
-- as the first one. The index is orders_created_at_id.
-- name: ListOrders :many
SELECT id, customer_id, amount_cents, currency, status, created_at, updated_at
FROM orders
WHERE (created_at, id) < (sqlc.arg(after_created_at)::timestamptz, sqlc.arg(after_id)::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows);
