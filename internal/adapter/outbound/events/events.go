// Package events publishes the service's domain events as messages through a
// go-corekit pubsub.Publisher. In cmd/api that publisher is the transactional
// outbox, so events are saved with the order and sent by the relay.
package events

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AndreeJait/go-corekit/pubsub"

	eventsv1 "github.com/AndreeJait/go-hex-starter/api/events/v1"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var _ service.EventPublisher = (*Publisher)(nil)

// Publisher implements service.EventPublisher.
type Publisher struct {
	pub pubsub.Publisher
}

// NewPublisher returns a Publisher that sends messages with pub.
func NewPublisher(pub pubsub.Publisher) *Publisher { return &Publisher{pub: pub} }

// OrderCreated implements service.EventPublisher.
func (p *Publisher) OrderCreated(ctx context.Context, o domain.Order) error {
	payload, err := json.Marshal(eventsv1.OrderCreated{
		OrderID:     o.ID,
		CustomerID:  o.CustomerID,
		AmountCents: o.AmountCents,
		Currency:    o.Currency,
		CreatedAt:   o.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("encode OrderCreated: %w", err)
	}
	return p.pub.Publish(ctx, pubsub.Message{
		// A fixed id per event lets consumers drop redeliveries.
		ID:      "order-created:" + o.ID,
		Topic:   eventsv1.TopicOrderCreated,
		Key:     o.ID,
		Payload: payload,
	})
}
