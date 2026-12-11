// Package eventsv1 is the public contract of the events this service
// publishes. Other services may copy or import these types; change them only
// in backward-compatible ways, or publish a v2 next to v1.
package eventsv1

import "time"

// TopicOrderCreated is the topic of OrderCreated events.
const TopicOrderCreated = "orders.v1.created"

// OrderCreated is published when an order is created. The message key is the
// order id, so events of one order stay in order.
type OrderCreated struct {
	OrderID     string    `json:"order_id"`
	CustomerID  string    `json:"customer_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	CreatedAt   time.Time `json:"created_at"`
}
