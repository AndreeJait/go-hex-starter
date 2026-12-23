package service

import (
	"context"
	"log/slog"
)

// Tracer starts a span for a use case. It is a driven port, so the core
// stays free of tracing libraries: an outbound adapter implements it (with
// OpenTelemetry in this template), and the default does nothing.
//
// Each use case starts one span and ends it with its error:
//
//	func (s *Orders) Create(ctx context.Context, in CreateOrder) (_ domain.Order, err error) {
//		ctx, span := s.tracer.Start(ctx, "Orders.Create")
//		defer func() { span.End(err) }()
//		...
//
// Pass the returned ctx on, so repository and publisher calls become child
// spans.
type Tracer interface {
	Start(ctx context.Context, name string) (context.Context, Span)
}

// Span is a running use-case span.
type Span interface {
	// Set adds an attribute, for example slog.String("order.id", id). Ids
	// are fine on spans; secrets and personal data are not. (Set takes one
	// attribute, not a variadic list: a list passed through an interface
	// allocates even when the tracer is a no-op.)
	Set(attr slog.Attr)
	// End ends the span. A non-nil err marks the span as failed.
	End(err error)
}

// NoopTracer is the default Tracer: it records nothing and costs a few
// nanoseconds.
type NoopTracer struct{}

// Start returns ctx unchanged and a span that does nothing.
func (NoopTracer) Start(ctx context.Context, _ string) (context.Context, Span) {
	return ctx, noopSpan{}
}

type noopSpan struct{}

func (noopSpan) Set(slog.Attr) {}
func (noopSpan) End(error)     {}
