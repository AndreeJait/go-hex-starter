// Package request holds what the HTTP and Connect adapters share about
// requests: which values are well formed, and reading a list in pages. Both
// APIs report the same wrong fields and accept the same cursors.
//
// These checks look at the shape of a request and report every wrong field
// at once. The business rules stay in the domain, which checks them again.
package request

import (
	"context"
	"regexp"
	"time"

	"github.com/AndreeJait/go-corekit/page"
	"github.com/AndreeJait/go-corekit/validate"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/apierr"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var currency = regexp.MustCompile(`^[A-Z]{3}$`)

// CheckCreateOrder returns an errs.Invalid error that lists the wrong fields
// of in, or nil.
func CheckCreateOrder(in service.CreateOrder) error {
	var v validate.Validator
	v.Check("customer_id", validate.Required(in.CustomerID), validate.MaxLen(in.CustomerID, 64))
	v.Check("amount_cents", validate.Min(in.AmountCents, 1))
	v.Check("currency", validate.Required(in.Currency),
		validate.Match(in.Currency, currency, "must be 3 upper-case letters, like USD"))
	return v.Err()
}

// Page sizes of the order list.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// OrderPages reads the order list in pages.
type OrderPages struct {
	orders  *service.Orders
	cursors *page.Codec
}

// NewOrderPages returns the pages of orders. secret signs the cursors: it
// needs at least page.MinSecret bytes, the same in every instance.
func NewOrderPages(orders *service.Orders, secret []byte) *OrderPages {
	return &OrderPages{orders: orders, cursors: page.NewCodec("orders", secret)}
}

// orderCursor is service.OrderPosition inside a cursor. Its JSON names must
// not change while clients hold cursors.
type orderCursor struct {
	CreatedAt time.Time `json:"t"`
	ID        string    `json:"i"`
}

// Get returns the page after cursor; "" is the first page. pageSize is the
// number the client sent, or "" for the default.
func (p *OrderPages) Get(ctx context.Context, pageSize, cursor string) (page.Page[domain.Order], error) {
	var none page.Page[domain.Order]
	size, err := page.Size(pageSize, DefaultPageSize, MaxPageSize)
	if err != nil {
		return none, err
	}
	var after orderCursor
	if err := p.cursors.Decode(cursor, &after); err != nil {
		return none, err
	}
	// One more than needed shows whether there is a next page.
	rows, err := p.orders.List(ctx, service.OrderPosition(after), size+1)
	if err != nil {
		return none, apierr.From(err)
	}
	return page.New(p.cursors, rows, size, func(o domain.Order) orderCursor {
		return orderCursor{CreatedAt: o.CreatedAt, ID: o.ID}
	})
}
