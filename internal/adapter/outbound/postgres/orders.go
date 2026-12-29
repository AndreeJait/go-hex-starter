// Package postgres implements the order repository on PostgreSQL with
// sqlc-generated queries (see db/queries and sqlc.yaml).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/postgres/sqlcgen"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var _ service.OrderRepository = (*Orders)(nil)

// Orders is the PostgreSQL order repository. Calls join the transaction in
// ctx, if the TxManager started one.
type Orders struct {
	txm *pg.TxManager
}

// NewOrders returns a repository that runs queries through txm.
func NewOrders(txm *pg.TxManager) *Orders { return &Orders{txm: txm} }

func (r *Orders) q(ctx context.Context) *sqlcgen.Queries { return sqlcgen.New(r.txm.DB(ctx)) }

// Create implements service.OrderRepository.
func (r *Orders) Create(ctx context.Context, o domain.Order) error {
	err := r.q(ctx).CreateOrder(ctx, sqlcgen.CreateOrderParams{
		ID:          o.ID,
		CustomerID:  o.CustomerID,
		AmountCents: o.AmountCents,
		Currency:    o.Currency,
		Status:      string(o.Status),
		CreatedAt:   o.CreatedAt,
		UpdatedAt:   o.UpdatedAt,
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return fmt.Errorf("%w: order %s exists", domain.ErrConflict, o.ID)
	}
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}
	return nil
}

// Get implements service.OrderRepository.
func (r *Orders) Get(ctx context.Context, id string) (domain.Order, error) {
	row, err := r.q(ctx).GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Order{}, fmt.Errorf("%w: order %s", domain.ErrNotFound, id)
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("get order: %w", err)
	}
	return toDomain(row), nil
}

// UpdateStatus implements service.OrderRepository.
func (r *Orders) UpdateStatus(ctx context.Context, o domain.Order, from domain.Status) error {
	n, err := r.q(ctx).UpdateOrderStatus(ctx, sqlcgen.UpdateOrderStatusParams{
		Status:     string(o.Status),
		UpdatedAt:  o.UpdatedAt,
		ID:         o.ID,
		FromStatus: string(from),
	})
	if err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	if n == 1 {
		return nil
	}
	stored, err := r.Get(ctx, o.ID)
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: order %s is %s, not %s", domain.ErrConflict, o.ID, stored.Status, from)
}

// ListPendingBefore implements service.OrderRepository.
func (r *Orders) ListPendingBefore(ctx context.Context, t time.Time, limit int) ([]domain.Order, error) {
	rows, err := r.q(ctx).ListPendingBefore(ctx, sqlcgen.ListPendingBeforeParams{
		CreatedAt: t,
		Limit:     int32(min(limit, 1<<31-1)), //nolint:gosec // clamped above
	})
	if err != nil {
		return nil, fmt.Errorf("list pending orders: %w", err)
	}
	return toDomainList(rows), nil
}

// start is newer than every order: the position before the first page.
var start = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// List implements service.OrderRepository.
func (r *Orders) List(ctx context.Context, after service.OrderPosition, limit int) ([]domain.Order, error) {
	if after.IsZero() {
		after.CreatedAt = start
	}
	rows, err := r.q(ctx).ListOrders(ctx, sqlcgen.ListOrdersParams{
		AfterCreatedAt: after.CreatedAt,
		AfterID:        after.ID,
		MaxRows:        int32(min(limit, 1<<31-1)), //nolint:gosec // clamped above
	})
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return toDomainList(rows), nil
}

func toDomainList(rows []sqlcgen.Order) []domain.Order {
	list := make([]domain.Order, len(rows))
	for i, row := range rows {
		list[i] = toDomain(row)
	}
	return list
}

func toDomain(row sqlcgen.Order) domain.Order {
	return domain.Order{
		ID:          row.ID,
		CustomerID:  row.CustomerID,
		AmountCents: row.AmountCents,
		Currency:    row.Currency,
		Status:      domain.Status(row.Status),
		CreatedAt:   row.CreatedAt.UTC(),
		UpdatedAt:   row.UpdatedAt.UTC(),
	}
}
