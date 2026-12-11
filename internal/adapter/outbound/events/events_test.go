package events_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/AndreeJait/go-corekit/pubsub"

	eventsv1 "github.com/AndreeJait/go-hex-starter/api/events/v1"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

type recorder struct {
	msgs []pubsub.Message
	err  error
}

func (r *recorder) Publish(_ context.Context, msgs ...pubsub.Message) error {
	r.msgs = append(r.msgs, msgs...)
	return r.err
}

func TestOrderCreated(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	o, err := domain.NewOrder("o1", "c1", 1250, "USD", created)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	if err := events.NewPublisher(rec).OrderCreated(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if len(rec.msgs) != 1 {
		t.Fatalf("published %d messages, want 1", len(rec.msgs))
	}
	m := rec.msgs[0]
	if m.Topic != eventsv1.TopicOrderCreated || m.Key != "o1" || m.ID != "order-created:o1" {
		t.Fatalf("message = %+v", m)
	}
	var ev eventsv1.OrderCreated
	if err := json.Unmarshal(m.Payload, &ev); err != nil {
		t.Fatal(err)
	}
	want := eventsv1.OrderCreated{OrderID: "o1", CustomerID: "c1", AmountCents: 1250, Currency: "USD", CreatedAt: created}
	if ev != want {
		t.Fatalf("event = %+v, want %+v", ev, want)
	}

	rec.err = errors.New("boom")
	if err := events.NewPublisher(rec).OrderCreated(context.Background(), o); !errors.Is(err, rec.err) {
		t.Fatalf("err = %v, want the publisher's error", err)
	}
}
