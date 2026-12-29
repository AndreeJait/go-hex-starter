package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

// Orders holds the order use cases.
type Orders struct {
	spans
	repo   OrderRepository
	events EventPublisher
	tx     Transactor
	now    func() time.Time
	newID  func() string
}

// Option changes an Orders service; tests use it to fix time and ids.
type Option func(*Orders)

// WithClock sets the clock. The default is time.Now in UTC, cut to
// microseconds as databases store it.
func WithClock(now func() time.Time) Option { return func(s *Orders) { s.now = now } }

// WithIDs sets the id generator. The default returns random 26-character ids.
func WithIDs(newID func() string) Option { return func(s *Orders) { s.newID = newID } }

// NewOrders returns the order use cases.
func NewOrders(repo OrderRepository, events EventPublisher, tx Transactor, opts ...Option) *Orders {
	s := &Orders{
		repo:   repo,
		events: events,
		tx:     tx,
		now:    func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
		newID:  rand.Text,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// CreateOrder is the input of Orders.Create.
type CreateOrder struct {
	CustomerID  string
	AmountCents int64
	Currency    string
}

// Create saves a new pending order and publishes OrderCreated in the same
// transaction.
func (s *Orders) Create(ctx context.Context, in CreateOrder) (_ domain.Order, err error) {
	ctx, span := s.startSpan(ctx, "Orders.Create")
	defer func() { span.End(err) }()
	o, err := domain.NewOrder(s.newID(), in.CustomerID, in.AmountCents, in.Currency, s.now())
	if err != nil {
		return domain.Order{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, o); err != nil {
			return fmt.Errorf("save order: %w", err)
		}
		if err := s.events.OrderCreated(ctx, o); err != nil {
			return fmt.Errorf("publish order created: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Order{}, err
	}
	return o, nil
}

// Get returns an order by id.
func (s *Orders) Get(ctx context.Context, id string) (_ domain.Order, err error) {
	ctx, span := s.startSpan(ctx, "Orders.Get")
	span.Set(slog.String("order.id", id))
	defer func() { span.End(err) }()
	return s.get(ctx, id)
}

func (s *Orders) get(ctx context.Context, id string) (domain.Order, error) {
	if id == "" {
		return domain.Order{}, fmt.Errorf("%w: order id is empty", domain.ErrNotFound)
	}
	return s.repo.Get(ctx, id)
}

// List returns up to limit orders after the given position, newest first.
// The position of the last order returned gives the next ones.
func (s *Orders) List(ctx context.Context, after OrderPosition, limit int) (_ []domain.Order, err error) {
	ctx, span := s.startSpan(ctx, "Orders.List")
	defer func() { span.End(err) }()
	if limit < 1 {
		return nil, fmt.Errorf("%w: limit must be at least 1", domain.ErrInvalid)
	}
	return s.repo.List(ctx, after, limit)
}

// Cancel cancels a pending order.
func (s *Orders) Cancel(ctx context.Context, id string) (_ domain.Order, err error) {
	ctx, span := s.startSpan(ctx, "Orders.Cancel")
	span.Set(slog.String("order.id", id))
	defer func() { span.End(err) }()
	return s.change(ctx, id, (*domain.Order).Cancel)
}

// Confirm confirms a pending order. Confirming a confirmed order returns it
// unchanged, so a redelivered event is harmless.
func (s *Orders) Confirm(ctx context.Context, id string) (_ domain.Order, err error) {
	ctx, span := s.startSpan(ctx, "Orders.Confirm")
	span.Set(slog.String("order.id", id))
	defer func() { span.End(err) }()
	o, err := s.change(ctx, id, (*domain.Order).Confirm)
	if errors.Is(err, domain.ErrConflict) && o.Status == domain.StatusConfirmed {
		return o, nil
	}
	return o, err
}

// change loads the order, applies fn and saves the new status if no one
// changed it in between. On a conflict it returns the stored order too.
func (s *Orders) change(ctx context.Context, id string, fn func(*domain.Order, time.Time) error) (domain.Order, error) {
	o, err := s.get(ctx, id)
	if err != nil {
		return domain.Order{}, err
	}
	from := o.Status
	if err := fn(&o, s.now()); err != nil {
		return o, err
	}
	if err := s.repo.UpdateStatus(ctx, o, from); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			stored, getErr := s.repo.Get(ctx, id)
			if getErr == nil {
				return stored, err
			}
		}
		return domain.Order{}, err
	}
	return o, nil
}

// ExpirePending cancels up to limit pending orders older than maxAge and
// returns how many it cancelled. Orders confirmed or cancelled meanwhile are
// skipped.
func (s *Orders) ExpirePending(ctx context.Context, maxAge time.Duration, limit int) (_ int, err error) {
	ctx, span := s.startSpan(ctx, "Orders.ExpirePending")
	defer func() { span.End(err) }()
	now := s.now()
	list, err := s.repo.ListPendingBefore(ctx, now.Add(-maxAge), limit)
	if err != nil {
		return 0, fmt.Errorf("list pending orders: %w", err)
	}
	n := 0
	for _, o := range list {
		from := o.Status
		if err := o.Cancel(now); err != nil {
			continue
		}
		err := s.repo.UpdateStatus(ctx, o, from)
		switch {
		case err == nil:
			n++
		case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrNotFound):
			// Changed by someone else since we listed it: nothing to do.
		default:
			return n, fmt.Errorf("cancel order %s: %w", o.ID, err)
		}
	}
	return n, nil
}
