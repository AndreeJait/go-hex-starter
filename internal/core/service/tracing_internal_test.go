package service

import (
	"context"
	"testing"
)

//go:noinline
func embeddedUseCase(ctx context.Context, s *spans) (err error) {
	_, span := s.startSpan(ctx, "Bench.UseCase")
	defer func() { span.End(err) }()
	return nil
}

// BenchmarkEmbeddedSpansZero measures a use case on a service whose tracer
// was never set: the cost every service pays by default (H16: < 50 ns, 0 allocs).
func BenchmarkEmbeddedSpansZero(b *testing.B) {
	ctx := context.Background()
	var s spans
	b.ReportAllocs()
	for b.Loop() {
		_ = embeddedUseCase(ctx, &s)
	}
}
