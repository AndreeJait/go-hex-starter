-- +goose Up
-- The order list (GET /v1/orders) reads pages in this order.
CREATE INDEX orders_created_at_id ON orders (created_at, id);

-- +goose Down
DROP INDEX orders_created_at_id;
