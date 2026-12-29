// Package service holds the use cases of the service and the interfaces
// (driven ports) they need from the outside world. Outbound adapters
// implement the ports; inbound adapters call the use cases directly
// (no input-port interfaces, see ADR 0002).
package service

import (
	"context"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

// OrderRepository stores orders.
type OrderRepository interface {
	// Create saves a new order.
	Create(ctx context.Context, o domain.Order) error
	// Get returns the order, or an error wrapping domain.ErrNotFound.
	Get(ctx context.Context, id string) (domain.Order, error)
	// UpdateStatus saves o.Status and o.UpdatedAt if the stored status is
	// still from. Otherwise it returns an error wrapping domain.ErrConflict,
	// or domain.ErrNotFound if the order does not exist.
	UpdateStatus(ctx context.Context, o domain.Order, from domain.Status) error
	// ListPendingBefore returns up to limit pending orders created before t,
	// oldest first.
	ListPendingBefore(ctx context.Context, t time.Time, limit int) ([]domain.Order, error)
	// List returns up to limit orders that come after the position after,
	// newest first (by CreatedAt, then ID). The zero position is the start.
	List(ctx context.Context, after OrderPosition, limit int) ([]domain.Order, error)
}

// OrderPosition is a place in the list of orders: that of the order with
// this CreatedAt and ID.
type OrderPosition struct {
	CreatedAt time.Time
	ID        string
}

// IsZero reports whether p is the start of the list.
func (p OrderPosition) IsZero() bool { return p.ID == "" && p.CreatedAt.IsZero() }

// EventPublisher tells other services what happened. Implementations must
// join the transaction in ctx, so an event is published only if the change
// that caused it is committed (for example with a transactional outbox).
type EventPublisher interface {
	OrderCreated(ctx context.Context, o domain.Order) error
}

// Transactor runs fn in one transaction: repository and publisher calls with
// the ctx given to fn are committed together, or rolled back if fn returns
// an error.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
