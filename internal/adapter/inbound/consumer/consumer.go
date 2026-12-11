// Package consumer is the message inbound adapter: it turns messages into
// use-case calls. Retries, dead-lettering and duplicate dropping are
// go-corekit pubsub middleware, added in cmd/worker.
package consumer

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/AndreeJait/go-corekit/pubsub"

	eventsv1 "github.com/AndreeJait/go-hex-starter/api/events/v1"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// ConfirmOrders handles OrderCreated events by confirming the order. In a
// real service this is where payment or stock would be checked first.
func ConfirmOrders(orders *service.Orders) pubsub.Handler {
	return func(ctx context.Context, msg pubsub.Message) error {
		var ev eventsv1.OrderCreated
		if err := json.Unmarshal(msg.Payload, &ev); err != nil {
			return fmt.Errorf("decode OrderCreated %s: %w", msg.ID, err)
		}
		if _, err := orders.Confirm(ctx, ev.OrderID); err != nil {
			return fmt.Errorf("confirm order %s: %w", ev.OrderID, err)
		}
		return nil
	}
}
