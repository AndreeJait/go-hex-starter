// Package tracing implements service.Tracer with OpenTelemetry, so use
// cases show up as spans between the inbound adapter's span (HTTP, Connect,
// consumer, job) and the outbound ones (SQL, publish).
package tracing

import (
	"context"
	"errors"
	"log/slog"
	"reflect"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// scope is the service package's import path, read at run time so it
// follows the module path of a service made with gonew.
var scope = reflect.TypeFor[service.Orders]().PkgPath()

// Tracer is a service.Tracer that uses OpenTelemetry.
type Tracer struct{ tracer trace.Tracer }

// New returns a Tracer that uses the global tracer provider (set by
// otelkit.Setup), so call it after Setup.
func New() Tracer { return Tracer{tracer: otel.Tracer(scope)} }

// Start starts an internal span named name, a child of the span in ctx.
func (t Tracer) Start(ctx context.Context, name string) (context.Context, service.Span) {
	ctx, span := t.tracer.Start(ctx, name)
	return ctx, otelSpan{span}
}

type otelSpan struct{ span trace.Span }

// Set adds a as a span attribute.
func (s otelSpan) Set(a slog.Attr) { s.span.SetAttributes(toAttribute(a)) }

// End records err, if any, with an error.type of not_found, invalid,
// conflict or internal, and ends the span.
func (s otelSpan) End(err error) {
	if err != nil {
		s.span.RecordError(err)
		s.span.SetStatus(codes.Error, err.Error())
		s.span.SetAttributes(attribute.String("error.type", ErrorType(err)))
	}
	s.span.End()
}

// ErrorType names the kind of err for the error.type attribute: one of the
// domain errors, or internal for anything else.
func ErrorType(err error) string {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "not_found"
	case errors.Is(err, domain.ErrInvalid):
		return "invalid"
	case errors.Is(err, domain.ErrConflict):
		return "conflict"
	}
	return "internal"
}

func toAttribute(a slog.Attr) attribute.KeyValue {
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return attribute.String(a.Key, v.String())
	case slog.KindInt64:
		return attribute.Int64(a.Key, v.Int64())
	case slog.KindUint64:
		return attribute.Int64(a.Key, int64(v.Uint64()))
	case slog.KindFloat64:
		return attribute.Float64(a.Key, v.Float64())
	case slog.KindBool:
		return attribute.Bool(a.Key, v.Bool())
	}
	return attribute.String(a.Key, v.String())
}
