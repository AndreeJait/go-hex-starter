package rpc_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	connectkit "github.com/AndreeJait/go-corekit/rpc/connect"

	ordersv1 "github.com/AndreeJait/go-hex-starter/api/gen/orders/v1"
	"github.com/AndreeJait/go-hex-starter/api/gen/orders/v1/ordersv1connect"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/rpc"
	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

func client(t *testing.T) ordersv1connect.OrderServiceClient {
	t.Helper()
	svc := service.NewOrders(coretest.NewOrders(), &coretest.Events{}, coretest.Tx{},
		service.WithClock(coretest.NewClock(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)).Now),
		service.WithIDs(coretest.IDs()))
	mux := http.NewServeMux()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux.Handle(rpc.NewServer(svc).Handler(connectkit.ServerOptions(log, time.Second)))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL)
}

func TestOrderService(t *testing.T) {
	c := client(t)
	ctx := t.Context()

	created, err := c.CreateOrder(ctx, &ordersv1.CreateOrderRequest{CustomerId: "c1", AmountCents: 1250, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	o := created.GetOrder()
	if o.GetId() != "id-1" || o.GetStatus() != ordersv1.OrderStatus_ORDER_STATUS_PENDING || o.GetCreatedAt() != "2026-01-02T03:04:05Z" {
		t.Fatalf("created %v", o)
	}
	got, err := c.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: "id-1"})
	if err != nil || got.GetOrder().GetAmountCents() != 1250 {
		t.Fatalf("get: %v, %v", got, err)
	}
	cancelled, err := c.CancelOrder(ctx, &ordersv1.CancelOrderRequest{Id: "id-1"})
	if err != nil || cancelled.GetOrder().GetStatus() != ordersv1.OrderStatus_ORDER_STATUS_CANCELLED {
		t.Fatalf("cancel: %v, %v", cancelled, err)
	}

	for name, c := range map[string]struct {
		call func() error
		code connect.Code
	}{
		"invalid": {func() error {
			_, err := c.CreateOrder(ctx, &ordersv1.CreateOrderRequest{CustomerId: "c1", Currency: "USD"})
			return err
		}, connect.CodeInvalidArgument},
		"not found": {func() error {
			_, err := c.GetOrder(ctx, &ordersv1.GetOrderRequest{Id: "nope"})
			return err
		}, connect.CodeNotFound},
		"conflict": {func() error {
			_, err := c.CancelOrder(ctx, &ordersv1.CancelOrderRequest{Id: "id-1"})
			return err
		}, connect.CodeAlreadyExists},
	} {
		if err := c.call(); connect.CodeOf(err) != c.code {
			t.Errorf("%s: code %v (%v), want %v", name, connect.CodeOf(err), err, c.code)
		}
	}
}
