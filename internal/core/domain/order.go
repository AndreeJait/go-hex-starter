// Package domain holds the business types and rules of the service. It knows
// nothing about HTTP, SQL or brokers: it imports only the standard library.
package domain

import (
	"fmt"
	"strings"
	"time"
)

// Status is the state of an order.
type Status string

// Order states. An order starts pending; the worker confirms it, or the
// customer or the expiry job cancels it. Confirmed and cancelled are final.
const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusCancelled Status = "cancelled"
)

// Order is the aggregate of this example service.
type Order struct {
	ID          string
	CustomerID  string
	AmountCents int64
	Currency    string
	Status      Status
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewOrder validates the input and returns a pending order.
func NewOrder(id, customerID string, amountCents int64, currency string, now time.Time) (Order, error) {
	customerID = strings.TrimSpace(customerID)
	switch {
	case customerID == "":
		return Order{}, fmt.Errorf("%w: customer_id is required", ErrInvalid)
	case amountCents <= 0:
		return Order{}, fmt.Errorf("%w: amount_cents must be greater than 0", ErrInvalid)
	case !validCurrency(currency):
		return Order{}, fmt.Errorf("%w: currency must be 3 upper-case letters, like USD", ErrInvalid)
	}
	return Order{
		ID:          id,
		CustomerID:  customerID,
		AmountCents: amountCents,
		Currency:    currency,
		Status:      StatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// Confirm moves a pending order to confirmed.
func (o *Order) Confirm(now time.Time) error { return o.moveTo(StatusConfirmed, now) }

// Cancel moves a pending order to cancelled.
func (o *Order) Cancel(now time.Time) error { return o.moveTo(StatusCancelled, now) }

func (o *Order) moveTo(s Status, now time.Time) error {
	if o.Status != StatusPending {
		return fmt.Errorf("%w: order %s is %s, only pending orders can become %s", ErrConflict, o.ID, o.Status, s)
	}
	o.Status = s
	o.UpdatedAt = now
	return nil
}

func validCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}
	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}
