// Package coretest has in-memory fakes of the driven ports and a contract
// test suite for OrderRepository. Service tests and inbound adapter tests use
// the fakes; every real repository must pass RunOrderRepository, so the
// fakes and the real adapters behave the same.
package coretest

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var (
	_ service.OrderRepository = (*Orders)(nil)
	_ service.EventPublisher  = (*Events)(nil)
	_ service.Transactor      = Tx{}
	_ service.Tracer          = (*Tracer)(nil)
)

// Orders is an in-memory OrderRepository. Set Err to make every call fail.
type Orders struct {
	mu     sync.Mutex
	orders map[string]domain.Order
	Err    error
}

// NewOrders returns an empty repository.
func NewOrders() *Orders { return &Orders{orders: map[string]domain.Order{}} }

// Create implements service.OrderRepository.
func (r *Orders) Create(_ context.Context, o domain.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	if _, ok := r.orders[o.ID]; ok {
		return fmt.Errorf("%w: order %s exists", domain.ErrConflict, o.ID)
	}
	r.orders[o.ID] = o
	return nil
}

// Get implements service.OrderRepository.
func (r *Orders) Get(_ context.Context, id string) (domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return domain.Order{}, r.Err
	}
	o, ok := r.orders[id]
	if !ok {
		return domain.Order{}, fmt.Errorf("%w: order %s", domain.ErrNotFound, id)
	}
	return o, nil
}

// UpdateStatus implements service.OrderRepository.
func (r *Orders) UpdateStatus(_ context.Context, o domain.Order, from domain.Status) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	stored, ok := r.orders[o.ID]
	switch {
	case !ok:
		return fmt.Errorf("%w: order %s", domain.ErrNotFound, o.ID)
	case stored.Status != from:
		return fmt.Errorf("%w: order %s is %s, not %s", domain.ErrConflict, o.ID, stored.Status, from)
	}
	stored.Status, stored.UpdatedAt = o.Status, o.UpdatedAt
	r.orders[o.ID] = stored
	return nil
}

// ListPendingBefore implements service.OrderRepository.
func (r *Orders) ListPendingBefore(_ context.Context, t time.Time, limit int) ([]domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	var list []domain.Order
	for _, o := range r.orders {
		if o.Status == domain.StatusPending && o.CreatedAt.Before(t) {
			list = append(list, o)
		}
	}
	slices.SortFunc(list, func(a, b domain.Order) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return list[:min(limit, len(list))], nil
}

// List implements service.OrderRepository.
func (r *Orders) List(_ context.Context, after service.OrderPosition, limit int) ([]domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return nil, r.Err
	}
	newestFirst := func(a, b service.OrderPosition) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	}
	position := func(o domain.Order) service.OrderPosition {
		return service.OrderPosition{CreatedAt: o.CreatedAt, ID: o.ID}
	}
	var list []domain.Order
	for _, o := range r.orders {
		if after.IsZero() || newestFirst(position(o), after) > 0 {
			list = append(list, o)
		}
	}
	slices.SortFunc(list, func(a, b domain.Order) int { return newestFirst(position(a), position(b)) })
	return list[:min(limit, len(list))], nil
}

// Events records published events. Set Err to make publishing fail.
type Events struct {
	mu      sync.Mutex
	created []domain.Order
	Err     error
}

// OrderCreated implements service.EventPublisher.
func (e *Events) OrderCreated(_ context.Context, o domain.Order) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Err != nil {
		return e.Err
	}
	e.created = append(e.created, o)
	return nil
}

// Created returns the orders passed to OrderCreated, in order.
func (e *Events) Created() []domain.Order {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.created)
}

// Tx is a Transactor without transactions: it just calls fn. Rollback is
// tested against the real database in the adapter tests.
type Tx struct{}

// WithinTx implements service.Transactor.
func (Tx) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

// Clock is a settable clock for service.WithClock.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock returns a clock set to t.
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

// Now returns the clock's time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward by d.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// IDs returns a generator of ids "id-1", "id-2", … for service.WithIDs.
func IDs() func() string {
	var mu sync.Mutex
	n := 0
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		n++
		return fmt.Sprintf("id-%d", n)
	}
}

// Tracer is a service.Tracer that records ended spans, for tests that check
// a use case reports its span and error.
type Tracer struct {
	mu    sync.Mutex
	spans []EndedSpan
}

// EndedSpan is a span recorded by Tracer. Parent is the name of the span
// that was in the context when it started, or "".
type EndedSpan struct {
	Name, Parent string
	Attrs        []slog.Attr
	Err          error
}

type spanKey struct{}

// Start implements service.Tracer.
func (t *Tracer) Start(ctx context.Context, name string) (context.Context, service.Span) {
	parent, _ := ctx.Value(spanKey{}).(string)
	return context.WithValue(ctx, spanKey{}, name), &fakeSpan{t: t, name: name, parent: parent}
}

// Spans returns the ended spans, in the order they ended.
func (t *Tracer) Spans() []EndedSpan {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.spans)
}

type fakeSpan struct {
	t            *Tracer
	name, parent string
	attrs        []slog.Attr
}

func (s *fakeSpan) Set(a slog.Attr) { s.attrs = append(s.attrs, a) }

func (s *fakeSpan) End(err error) {
	s.t.mu.Lock()
	defer s.t.mu.Unlock()
	s.t.spans = append(s.t.spans, EndedSpan{Name: s.name, Parent: s.parent, Attrs: s.attrs, Err: err})
}
