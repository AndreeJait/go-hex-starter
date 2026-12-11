// Package httpapi is the JSON/HTTP inbound adapter, on the standard library
// router. Handlers decode the request, call the service and encode the
// result; they hold no business rules.
package httpapi

import (
	"net/http"
	"time"

	"github.com/AndreeJait/go-corekit/httpx"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/apierr"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// Handler serves the order endpoints.
type Handler struct {
	orders *service.Orders
}

// NewHandler returns the order endpoints, backed by orders.
func NewHandler(orders *service.Orders) *Handler { return &Handler{orders: orders} }

// Register adds the routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("POST /v1/orders", httpx.Handle(h.create))
	mux.Handle("GET /v1/orders/{id}", httpx.Handle(h.get))
	mux.Handle("POST /v1/orders/{id}/cancel", httpx.Handle(h.cancel))
}

// CreateOrderRequest is the body of POST /v1/orders.
type CreateOrderRequest struct {
	CustomerID  string `json:"customer_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
}

// Order is the JSON form of an order.
type Order struct {
	ID          string    `json:"id"`
	CustomerID  string    `json:"customer_id"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) error {
	var req CreateOrderRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		return err
	}
	o, err := h.orders.Create(r.Context(), service.CreateOrder{
		CustomerID:  req.CustomerID,
		AmountCents: req.AmountCents,
		Currency:    req.Currency,
	})
	if err != nil {
		return apierr.From(err)
	}
	w.Header().Set("Location", "/v1/orders/"+o.ID)
	httpx.WriteJSON(w, http.StatusCreated, toJSON(o))
	return nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) error {
	o, err := h.orders.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		return apierr.From(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toJSON(o))
	return nil
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) error {
	o, err := h.orders.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		return apierr.From(err)
	}
	httpx.WriteJSON(w, http.StatusOK, toJSON(o))
	return nil
}

func toJSON(o domain.Order) Order {
	return Order{
		ID:          o.ID,
		CustomerID:  o.CustomerID,
		AmountCents: o.AmountCents,
		Currency:    o.Currency,
		Status:      string(o.Status),
		CreatedAt:   o.CreatedAt,
		UpdatedAt:   o.UpdatedAt,
	}
}
