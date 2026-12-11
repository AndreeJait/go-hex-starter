-- +goose Up
CREATE TABLE orders (
    id           text        PRIMARY KEY,
    customer_id  text        NOT NULL,
    amount_cents bigint      NOT NULL CHECK (amount_cents > 0),
    currency     char(3)     NOT NULL,
    status       text        NOT NULL,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);

-- The expiry job lists pending orders by age.
CREATE INDEX orders_pending_created_at ON orders (created_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE orders;
