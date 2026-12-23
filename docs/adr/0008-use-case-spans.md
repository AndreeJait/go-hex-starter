# 0008 — Use-case spans through a core-owned tracing port

**Status:** Accepted · **Date:** 2026-12-23

## Context

Traces showed the inbound span (HTTP, Connect, consumer) and the SQL spans, but not the use case
between them. The core may import only the standard library (ADR 0006), so it cannot call
OpenTelemetry. Inbound adapters call the concrete service (ADR 0002), so an adapter cannot wrap the
use cases in a tracing decorator without adding input-port interfaces back.

## Test

Hypothesis H16, with criteria written before the run: the core owns a tiny `Tracer` port (no-op by
default), and an outbound adapter implements it with OpenTelemetry.

| Criterion | Result | Pass |
|---|---|---|
| Dependency rule: `TestDependencyRule` + depguard | pass, golangci-lint 0 issues | ✅ |
| One trace per request, SQL under the use case | `POST` → `Orders.Create` → `BEGIN`/`INSERT`/`send`/`COMMIT` (Jaeger). Into the worker: … → `process` → `Orders.Confirm` → `SELECT`/`UPDATE` | ✅ |
| Domain errors mark the span | invalid order: `Orders.Create` ERROR, `error.type=invalid`; missing: `Orders.Get` ERROR, `error.type=not_found` | ✅ |
| No-op cost < 50 ns, 0 allocs | 10–14 ns; 15–22 ns with one attribute; 0 allocs (no span: 5–7 ns). Embedded `spans` with no tracer set: see below | ✅ |
| ≤ 3 lines per use case, old tests unchanged | 2 lines, 3 with an attribute; all old tests pass | ✅ |

Rejected along the way: attributes as a variadic `Start(ctx, name, ...slog.Attr)`. A slice passed
through an interface escapes, so even the no-op cost **~100 ns and 1 alloc (48 B)** per call.

The OTel adapter costs ~1.2 µs, 544 B and 3 allocs per span (recording provider, no exporter).

## Decision

- `internal/core/service/tracing.go` defines `Tracer` (`Start(ctx, name)`) and `Span` (`Set(slog.Attr)`,
  `End(err)`), and an unexported `spans` type that services embed. Its zero value records
  nothing, and its `SetTracer` method is promoted to the service. A `tracer` field set through an
  option would need a different option type per service, and code that hexgen adds to a service
  could not rely on it.
- Every use case starts with:

  ```go
  ctx, span := s.startSpan(ctx, "Orders.Create")
  defer func() { span.End(err) }() // named result err
  ```

  Span names are `<Service>.<Method>`. Internal helpers don't start spans, so a use case that calls
  another use case's helper doesn't nest a second span.
- `internal/adapter/outbound/tracing` implements the port with OpenTelemetry. An error sets status
  Error, records the error and sets `error.type` to `not_found`, `invalid`, `conflict` or
  `internal`. Dashboards can filter out expected business outcomes with `error.type`.
- `cmd/*` call `orders.SetTracer(tracing.New())` after `otelkit.Setup`, while wiring.
- `hexgen usecase` embeds `spans` in new services, starts the span in new methods of services that
  embed it, and prints the `SetTracer` line. `scripts/hexgen-check.sh` checks that a generated use
  case shows up in an OpenTelemetry trace.
- Tests use `coretest.Tracer`, which records spans with their parent and error.

Evidence: `lab/h16-usecase-spans` and `lab/results/h16-raw.txt` in the workshop repo.
