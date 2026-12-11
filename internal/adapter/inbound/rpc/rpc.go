// Package rpc is the gRPC / Connect inbound adapter. It serves the
// OrderService from api/proto with the same use cases as the HTTP adapter.
package rpc

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"

	ordersv1 "github.com/AndreeJait/go-hex-starter/api/gen/orders/v1"
	"github.com/AndreeJait/go-hex-starter/api/gen/orders/v1/ordersv1connect"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/apierr"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var _ ordersv1connect.OrderServiceHandler = (*Server)(nil)

// Server implements ordersv1connect.OrderServiceHandler. Errors are
// returned as errs errors; the go-corekit Errors interceptor turns them
// into Connect codes.
type Server struct {
	orders *service.Orders
}

// NewServer returns the OrderService, backed by orders.
func NewServer(orders *service.Orders) *Server { return &Server{orders: orders} }

// CreateOrder implements ordersv1connect.OrderServiceHandler.
func (s *Server) CreateOrder(ctx context.Context, req *ordersv1.CreateOrderRequest) (*ordersv1.CreateOrderResponse, error) {
	o, err := s.orders.Create(ctx, service.CreateOrder{
		CustomerID:  req.GetCustomerId(),
		AmountCents: req.GetAmountCents(),
		Currency:    req.GetCurrency(),
	})
	if err != nil {
		return nil, apierr.From(err)
	}
	return &ordersv1.CreateOrderResponse{Order: toProto(o)}, nil
}

// GetOrder implements ordersv1connect.OrderServiceHandler.
func (s *Server) GetOrder(ctx context.Context, req *ordersv1.GetOrderRequest) (*ordersv1.GetOrderResponse, error) {
	o, err := s.orders.Get(ctx, req.GetId())
	if err != nil {
		return nil, apierr.From(err)
	}
	return &ordersv1.GetOrderResponse{Order: toProto(o)}, nil
}

// CancelOrder implements ordersv1connect.OrderServiceHandler.
func (s *Server) CancelOrder(ctx context.Context, req *ordersv1.CancelOrderRequest) (*ordersv1.CancelOrderResponse, error) {
	o, err := s.orders.Cancel(ctx, req.GetId())
	if err != nil {
		return nil, apierr.From(err)
	}
	return &ordersv1.CancelOrderResponse{Order: toProto(o)}, nil
}

var statuses = map[domain.Status]ordersv1.OrderStatus{
	domain.StatusPending:   ordersv1.OrderStatus_ORDER_STATUS_PENDING,
	domain.StatusConfirmed: ordersv1.OrderStatus_ORDER_STATUS_CONFIRMED,
	domain.StatusCancelled: ordersv1.OrderStatus_ORDER_STATUS_CANCELLED,
}

func toProto(o domain.Order) *ordersv1.Order {
	return &ordersv1.Order{
		Id:          o.ID,
		CustomerId:  o.CustomerID,
		AmountCents: o.AmountCents,
		Currency:    o.Currency,
		Status:      statuses[o.Status],
		CreatedAt:   o.CreatedAt.Format(time.RFC3339Nano),
		UpdatedAt:   o.UpdatedAt.Format(time.RFC3339Nano),
	}
}

// Handler returns the path and handler to mount on a mux, with opts (for
// example go-corekit's connect.ServerOptions and an OpenTelemetry
// interceptor).
func (s *Server) Handler(opts ...connect.HandlerOption) (string, http.Handler) {
	return ordersv1connect.NewOrderServiceHandler(s, opts...)
}
