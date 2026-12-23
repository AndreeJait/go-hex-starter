package service_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

func TestUseCasesEndTheirSpan(t *testing.T) {
	f := newFixture()
	tr := &coretest.Tracer{}
	f.svc = service.NewOrders(f.repo, f.events, coretest.Tx{},
		service.WithClock(f.clock.Now), service.WithIDs(coretest.IDs()), service.WithTracer(tr))
	ctx := context.Background()

	o, err := f.svc.Create(ctx, service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.svc.Create(ctx, service.CreateOrder{}) // invalid
	_, _ = f.svc.Get(ctx, "missing")
	_, _ = f.svc.Confirm(ctx, o.ID)
	_, _ = f.svc.Cancel(ctx, o.ID) // conflict: already confirmed
	_, _ = f.svc.ExpirePending(ctx, 0, 10)

	want := []struct {
		name string
		err  error
	}{
		{"Orders.Create", nil},
		{"Orders.Create", domain.ErrInvalid},
		{"Orders.Get", domain.ErrNotFound},
		{"Orders.Confirm", nil},
		{"Orders.Cancel", domain.ErrConflict},
		{"Orders.ExpirePending", nil},
	}
	got := tr.Spans()
	if len(got) != len(want) {
		t.Fatalf("got %d spans %+v, want %d (one per use-case call, none nested)", len(got), got, len(want))
	}
	if a := got[2].Attrs; len(a) != 1 || a[0].String() != "order.id=missing" {
		t.Errorf("Orders.Get attrs = %v, want order.id=missing", a)
	}
	for i, w := range want {
		if got[i].Name != w.name || got[i].Parent != "" || !errors.Is(got[i].Err, w.err) || (w.err == nil) != (got[i].Err == nil) {
			t.Errorf("span %d = %+v, want %s with error %v and no parent", i, got[i], w.name, w.err)
		}
	}
}

// useCase is the span pattern every use case follows.
//
//go:noinline
func useCase(ctx context.Context, tr service.Tracer) (err error) {
	_, span := tr.Start(ctx, "Bench.UseCase")
	defer func() { span.End(err) }()
	return nil
}

// BenchmarkNoopSpan measures what the default tracer adds to a use case
// (H16: < 50 ns and 0 allocs).
func BenchmarkNoopSpan(b *testing.B) {
	ctx := context.Background()
	var tr service.Tracer = service.NoopTracer{}
	b.ReportAllocs()
	for b.Loop() {
		_ = useCase(ctx, tr)
	}
}

//go:noinline
func useCaseWithAttr(ctx context.Context, tr service.Tracer, id string) (err error) {
	_, span := tr.Start(ctx, "Bench.UseCase")
	span.Set(slog.String("order.id", id))
	defer func() { span.End(err) }()
	return nil
}

// BenchmarkNoopSpanWithAttr is BenchmarkNoopSpan with one attribute, as in
// Orders.Get (H16: < 50 ns and 0 allocs).
func BenchmarkNoopSpanWithAttr(b *testing.B) {
	ctx := context.Background()
	var tr service.Tracer = service.NoopTracer{}
	b.ReportAllocs()
	for b.Loop() {
		_ = useCaseWithAttr(ctx, tr, "order-1")
	}
}

// BenchmarkNoUseCaseSpan is the same function without a span, for comparison.
func BenchmarkNoUseCaseSpan(b *testing.B) {
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		_ = plain(ctx)
	}
}

//go:noinline
func plain(context.Context) (err error) {
	defer func() { _ = err }()
	return nil
}
