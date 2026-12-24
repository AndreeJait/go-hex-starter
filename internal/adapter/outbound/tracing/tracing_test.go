package tracing_test

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/tracing"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

func setup(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return exp
}

func TestSpanNesting(t *testing.T) {
	exp := setup(t)
	ctx, server := otel.Tracer("test").Start(context.Background(), "POST /v1/orders")

	ctx, span := tracing.New().Start(ctx, "Orders.Create")
	span.Set(slog.String("order.id", "o1"))
	span.Set(slog.Int("n", 2))
	_, sql := otel.Tracer("test").Start(ctx, "INSERT orders")
	sql.End()
	span.End(nil)
	server.End()

	spans := exp.GetSpans()
	if len(spans) != 3 {
		t.Fatalf("got %d spans, want 3", len(spans))
	}
	sqlS, uc, srv := spans[0], spans[1], spans[2]
	if uc.Parent.SpanID() != srv.SpanContext.SpanID() || sqlS.Parent.SpanID() != uc.SpanContext.SpanID() {
		t.Fatal("want server -> Orders.Create -> INSERT orders")
	}
	if uc.Status.Code != codes.Unset {
		t.Errorf("status = %v, want unset", uc.Status.Code)
	}
	if got := uc.InstrumentationScope.Name; !strings.HasSuffix(got, "/internal/core/service") {
		t.Errorf("scope = %q, want the service package path", got)
	}
	want := map[attribute.Key]attribute.Value{"order.id": attribute.StringValue("o1"), "n": attribute.Int64Value(2)}
	for _, kv := range uc.Attributes {
		if w, ok := want[kv.Key]; ok && w == kv.Value {
			delete(want, kv.Key)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing attributes %v in %v", want, uc.Attributes)
	}
}

func TestErrorType(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: amount", domain.ErrInvalid), "invalid"},
		{fmt.Errorf("get: %w", domain.ErrNotFound), "not_found"},
		{domain.ErrConflict, "conflict"},
		{fmt.Errorf("db down"), "internal"},
	} {
		exp := setup(t)
		_, span := tracing.New().Start(context.Background(), "Orders.Get")
		span.End(tc.err)
		s := exp.GetSpans()[0]
		if s.Status.Code != codes.Error || len(s.Events) != 1 {
			t.Errorf("%v: status %v, %d events; want error status and the error recorded", tc.err, s.Status.Code, len(s.Events))
		}
		var got string
		for _, kv := range s.Attributes {
			if kv.Key == "error.type" {
				got = kv.Value.AsString()
			}
		}
		if got != tc.want {
			t.Errorf("%v: error.type = %q, want %q", tc.err, got, tc.want)
		}
	}
}

// BenchmarkOTelSpan measures the adapter with a recording provider and no
// exporter (recorded for H16, not a pass criterion).
func BenchmarkOTelSpan(b *testing.B) {
	tp := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(tp)
	tr := tracing.New()
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		_, span := tr.Start(ctx, "Orders.Get")
		span.End(nil)
	}
}
