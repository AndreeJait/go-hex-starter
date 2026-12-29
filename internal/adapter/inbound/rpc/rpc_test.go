package rpc_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	connectkit "github.com/AndreeJait/go-corekit/rpc/connect"

	ordersv1 "github.com/AndreeJait/go-hex-starter/api/gen/orders/v1"
	"github.com/AndreeJait/go-hex-starter/api/gen/orders/v1/ordersv1connect"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/request"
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
	mux.Handle(rpc.NewServer(svc, request.NewOrderPages(svc, []byte("test-cursor-secret"))).Handler(connectkit.ServerOptions(log, time.Second)))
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

func TestListOrdersInPages(t *testing.T) {
	c := client(t)
	ctx := t.Context()
	for range 3 {
		if _, err := c.CreateOrder(ctx, &ordersv1.CreateOrderRequest{CustomerId: "c1", AmountCents: 1, Currency: "USD"}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := c.ListOrders(ctx, &ordersv1.ListOrdersRequest{PageSize: 2})
	if err != nil || len(first.GetOrders()) != 2 || first.GetNextCursor() == "" {
		t.Fatalf("first page: %v, %v", first, err)
	}
	second, err := c.ListOrders(ctx, &ordersv1.ListOrdersRequest{PageSize: 2, Cursor: first.GetNextCursor()})
	if err != nil || len(second.GetOrders()) != 1 || second.GetOrders()[0].GetId() != "id-1" || second.GetNextCursor() != "" {
		t.Fatalf("second page: %v, %v", second, err)
	}
	if all, err := c.ListOrders(ctx, &ordersv1.ListOrdersRequest{}); err != nil || len(all.GetOrders()) != 3 {
		t.Fatalf("default page size: %v, %v", all, err)
	}
	if _, err := c.ListOrders(ctx, &ordersv1.ListOrdersRequest{PageSize: -1}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("page_size -1: %v", err)
	}
}

func TestInvalidOrderListsTheFields(t *testing.T) {
	_, err := client(t).CreateOrder(t.Context(), &ordersv1.CreateOrderRequest{Currency: "usd"})
	ce, ok := errors.AsType[*connect.Error](err)
	if !ok || ce.Code() != connect.CodeInvalidArgument || len(ce.Details()) == 0 {
		t.Fatalf("got %v, want invalid_argument with details", err)
	}
	v, err := ce.Details()[0].Value()
	if err != nil {
		t.Fatal(err)
	}
	if n := len(v.(*errdetails.BadRequest).GetFieldViolations()); n != 3 {
		t.Fatalf("%d fields in %v, want 3", n, v)
	}
}
