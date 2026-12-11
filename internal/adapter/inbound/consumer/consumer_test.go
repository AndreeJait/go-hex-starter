package consumer_test

import (
	"context"
	"errors"
	"testing"

	"github.com/AndreeJait/go-corekit/pubsub"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/consumer"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// capture keeps what the events adapter publishes, so the test feeds the
// consumer the exact message the API produces.
type capture struct{ msgs []pubsub.Message }

func (c *capture) Publish(_ context.Context, msgs ...pubsub.Message) error {
	c.msgs = append(c.msgs, msgs...)
	return nil
}

func TestConfirmOrders(t *testing.T) {
	ctx := context.Background()
	out := &capture{}
	svc := service.NewOrders(coretest.NewOrders(), events.NewPublisher(out), coretest.Tx{})
	o, err := svc.Create(ctx, service.CreateOrder{CustomerID: "c1", AmountCents: 1, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}

	h := consumer.ConfirmOrders(svc)
	for range 2 { // a redelivery is not an error
		if err := h(ctx, out.msgs[0]); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.Get(ctx, o.ID)
	if err != nil || got.Status != domain.StatusConfirmed {
		t.Fatalf("order %+v, %v; want confirmed", got, err)
	}

	if err := h(ctx, pubsub.Message{ID: "bad", Payload: []byte("{")}); err == nil {
		t.Fatal("bad payload: want an error (so the message is retried, then dead-lettered)")
	}
	if err := h(ctx, pubsub.Message{Payload: []byte(`{"order_id":"missing"}`)}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown order: err = %v, want ErrNotFound", err)
	}
}
