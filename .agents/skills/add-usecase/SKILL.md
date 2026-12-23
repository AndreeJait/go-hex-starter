---
name: add-usecase
description: Adds a use case (a method of a service in internal/core/service), or a new service, with its input and result types, domain errors and tests, starting from hexgen. Use it when asked to add business behaviour to this Go service.
---

# Add a use case

Docs: `docs/guides/generate-code.md` (step 2), `docs/concepts/hexagonal.md`, ADR 0002.

## Steps

1. **Pick the service.** List them: `ls internal/core/service`. A use case for an existing area
   goes in its service (`orders.Cancel`). A new area gets a new service.

2. **Generate the files.** Never write them by hand first.

   ```sh
   # new service, with the ports it needs (interfaces in internal/core/service)
   go run ./tools/hexgen usecase payments -ports PaymentRepository,Transactor
   # one use case (creates the service too if it is missing)
   go run ./tools/hexgen usecase payments.Refund
   ```

   This writes `internal/core/service/payments_refund.go` with `PaymentsRefundInput`,
   `PaymentsRefundResult`, a stub method and a stub test. Use `-dry-run` first if unsure.
   If a port does not exist yet, add it first (`add-outbound-adapter`).

3. **Fill the types.** Add fields to the input and result structs. Use domain types
   (`domain.Status`, `time.Time`), not transport types.

4. **Write the method.**
   - Keep the two span lines hexgen wrote at the top, and the named result `err` they need:
     `ctx, span := s.startSpan(ctx, "Payments.Refund")` and `defer func() { span.End(err) }()`.
     Pass that `ctx` on, so SQL and publish calls become child spans. Add an id with
     `span.Set(slog.String("payment.id", id))`, never secrets or personal data. A hand-written use
     case does the same. A service struct embeds `spans` to have `startSpan` (ADR 0008).
   - Check `ctx.Err()` first (the stub does).
   - Validate input; return `fmt.Errorf("%w: amount must be positive", domain.ErrInvalid)`.
     The text after `%w: ` is shown to clients; keep it short and safe.
   - Missing entity → the repository already wraps `domain.ErrNotFound`; pass it on with context:
     `fmt.Errorf("get payment: %w", err)`.
   - State that does not allow the change → `domain.ErrConflict`.
   - Business rules that are about one entity go on the entity in `internal/core/domain`
     (like `Order.Cancel`), and the service calls them.
   - Several writes, or a write plus an event → one `WithinTx` call on the service's
     `Transactor` (`s.tx` in `Orders`; hexgen names the field after the port, `s.transactor`),
     and use the `ctx` given to `fn` inside it.
   - Time and IDs: take them from the service (`s.now()`, `s.newID()`), never `time.Now()` in the
     method. For a new service, copy the option pattern of `service.Orders` with names that do
     not clash (`PaymentsOption`, `WithPaymentsClock`).

5. **Replace the stub test.** The generated test expects the stub error, so it fails once the
   method works. That is on purpose. Write real cases (see `write-tests`): success, each
   `ErrInvalid`, `ErrNotFound`, `ErrConflict`, and that the event was (or was not) published.

6. **Expose it** if asked: `add-entrypoint`. For a new service, wire it in `cmd/<app>/main.go`
   with the lines hexgen printed, including `<svc>.SetTracer(tracing.New())`.

## Done when

```sh
go build ./... && go vet ./...
make test-short
make lint
```

all pass, `internal/core` still imports only the standard library and core packages, and the stub
test is gone.
