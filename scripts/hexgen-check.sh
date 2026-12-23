#!/usr/bin/env bash
# Runs every hexgen command on a copy of this service, then checks that the
# result regenerates, builds, passes lint and passes its tests (the
# repository contract test runs against Postgres, so this needs Docker).
#
# Usage: scripts/hexgen-check.sh   (needs Go, git, Docker)
set -euo pipefail

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# Tracked and new (not ignored) files: the copy matches the working tree.
git ls-files -z --cached --others --exclude-standard | xargs -0 cp --parents -t "$work"
cd "$work"

gen() { echo "+ hexgen $*"; go run ./tools/hexgen "$@"; }

# A new aggregate, end to end.
gen repository payment -fields amount_cents:int64,currency:string,captured:bool,fee_rate:float64,attempts:int32,captured_at:time
gen usecase payments -ports PaymentRepository,Transactor
gen usecase payments.Capture
gen usecase payments.Refund
gen handler http payments.Capture
gen handler consumer payments.Refund -topic payments.v1.refund-requested
gen handler cron payments.Refund
gen handler rpc payments
gen usecase refunds.Request # a use case of a service that does not exist yet

# The example service: real use cases with structs, named types, times,
# durations and basic results.
gen handler http orders.Create -route "POST /v1/orders-v2"
gen handler http orders.Get -route "GET /v1/orders-v2/{id}"
gen handler http orders.ExpirePending -route "GET /v1/orders-v2/expire"
gen handler consumer orders.Cancel
gen handler cron orders.ExpirePending -name expire-again

# A hand-written service with every mapped type: times and durations
# (parsed in the RPC server), int and named types (converted), skipped
# fields (TODOs) and basic results.
cat > internal/core/service/stock.go <<'EOF'
package service

import (
	"context"
	"time"

	"MODULE/internal/core/domain"
)

// Stock holds the stock use cases (hexgen check fixture).
type Stock struct{}

// NewStock returns the stock use cases.
func NewStock() *Stock { return &Stock{} }

// Reserve is the input of Stock.Reserve.
type Reserve struct {
	SKU      string
	Quantity int
	Until    time.Time
	Hold     time.Duration
	Status   domain.Status
	Tags     []string
	Ratio    float32
	Urgent   bool
}

// Reservation is the result of Stock.Reserve.
type Reservation struct {
	ID        string
	Count     uint
	ExpiresAt time.Time
	Hold      time.Duration
	Status    domain.Status
	Lines     []string
}

// Reserve reserves stock.
func (s *Stock) Reserve(_ context.Context, in Reserve) (Reservation, error) {
	return Reservation{ID: in.SKU, Count: uint(in.Quantity), ExpiresAt: in.Until, Hold: in.Hold, Status: in.Status}, nil //nolint:gosec // fixture
}

// Count returns how many items of sku are left.
func (s *Stock) Count(_ context.Context, sku string, at time.Time) (int64, error) {
	return int64(len(sku)) + int64(at.Year()), nil
}

// Release releases a reservation.
func (s *Stock) Release(_ context.Context, id string) error {
	_ = id
	return nil
}
EOF
sed -i "s#MODULE/#$(go list -m)/#" internal/core/service/stock.go
gen handler rpc stock
gen handler http stock.Reserve
gen handler http stock.Count -route "GET /v1/stock/{sku}"
gen handler http stock.Release -route "DELETE /v1/stock/{id}"
gen handler consumer stock.Reserve
gen handler cron stock.Count

# Generated use cases start a span: the generated Payments.Capture shows up
# in an OpenTelemetry trace with its (stub) error. The hand-written Stock
# has no spans, so its generated code starts none.
cat > internal/adapter/outbound/tracing/hexgen_span_test.go <<'EOF'
package tracing_test

import (
	"testing"

	"go.opentelemetry.io/otel/codes"

	"MODULE/internal/adapter/outbound/tracing"
	"MODULE/internal/core/service"
)

func TestGeneratedUseCaseSpan(t *testing.T) {
	exp := setup(t)
	svc := &service.Payments{}
	svc.SetTracer(tracing.New())
	if _, err := svc.Capture(t.Context(), service.PaymentsCaptureInput{}); err == nil {
		t.Fatal("want the stub error")
	}
	spans := exp.GetSpans()
	if len(spans) != 1 || spans[0].Name != "Payments.Capture" || spans[0].Status.Code != codes.Error {
		t.Fatalf("got %+v, want one failed Payments.Capture span", spans)
	}
}
EOF
sed -i "s#MODULE/#$(go list -m)/#" internal/adapter/outbound/tracing/hexgen_span_test.go
if grep -rq startSpan internal/core/service/stock.go; then
  echo "hexgen started a span in a service without spans" >&2
  exit 1
fi

# hexgen never overwrites.
if go run ./tools/hexgen usecase payments.Capture 2>/dev/null; then
  echo "hexgen overwrote an existing use case" >&2
  exit 1
fi

make generate
go build ./...
go vet ./...
go run "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(make -s print-GOLANGCI_VERSION)" run ./...
go run "github.com/bufbuild/buf/cmd/buf@$(make -s print-BUF_VERSION)" lint
go test -race -count=1 ./...
echo "hexgen check: every generator's output builds, passes lint and passes its tests"
