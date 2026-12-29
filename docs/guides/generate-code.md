# Generate code with hexgen

`hexgen` writes the files for a new use case, repository or handler, in the right folder and with
a test, so you start from code that already builds and follows the [layout](../concepts/layout.md).

It lives in the template (`tools/hexgen`), so your copy has it too and it always matches your
copy's layout. It reads the module path from `go.mod`, so it works after you rename the module.

```sh
go run ./tools/hexgen <command> ...     # or: make new ARGS="<command> ..."
go run ./tools/hexgen -h                # every command and flag
```

!!! note "It only creates files"
    `hexgen` never edits a file that exists. It stops if a file it would write is already there.
    When it is done, it prints the lines to add to `cmd/*/main.go` and the commands to run next.
    Add `-dry-run` to see the files without writing them.

!!! success "Checked"
    CI runs every command below on a copy of the template (`scripts/hexgen-check.sh`), then
    `make generate`, build, lint and all tests, including the repository contract test against
    Postgres.

## A new feature, end to end

Say the service needs payments: store them, capture one over HTTP, and refund one when a message
arrives.

### 1. Repository

```sh
go run ./tools/hexgen repository payment -fields amount_cents:int64,currency:string,captured_at:time
make generate   # sqlc code for the new queries
```

| File | What it is |
|---|---|
| `internal/core/domain/payment.go` | `domain.Payment` with `ID`, your fields, `CreatedAt`, `UpdatedAt`. Skipped if the type exists: its fields are used instead. |
| `internal/core/service/payment_repository.go` | The port: `PaymentRepository` with `Create`, `Get`, `Update`, `Delete`. |
| `internal/core/coretest/payment_repository.go` | An in-memory fake for service tests. |
| `internal/core/coretest/payment_repository_contract.go` | `RunPaymentRepository`, the contract suite every implementation must pass. |
| `db/migrations/0000N_payments.sql` | The table (goose). Change the table name with `-table`. |
| `db/queries/payments.sql` | sqlc queries. |
| `internal/adapter/outbound/postgres/payment.go` | The Postgres adapter. |
| `..._test.go` | The fake and the Postgres adapter both run the contract suite. |

Field types: `string`, `int32`, `int64`, `bool`, `float64`, `time`. An existing domain type may
also use named types over these, like `type Status string`.

### 2. Service and use cases

```sh
go run ./tools/hexgen usecase payments -ports PaymentRepository,Transactor
go run ./tools/hexgen usecase payments.Capture
go run ./tools/hexgen usecase payments.Refund
```

The first command creates `service.Payments` and `NewPayments(paymentRepository, transactor)`.
Each `<service>.<Method>` creates one file with the method, its input and result types
(`PaymentsCaptureInput`, `PaymentsCaptureResult`) and a test. If the service does not exist yet, it
is created too.

Services hexgen creates embed `spans`, and each generated method starts a span named
`Payments.Capture` and ends it with the method's error. The span sits in the trace between the
handler and the SQL (ADR 0008). Keep those two lines when you write the method. To trace a
service, wire it with `payments.SetTracer(tracing.New())`, as hexgen prints. A use case added to a
hand-written service that does not embed `spans` gets no span, and hexgen says so.

The method is a stub that returns an error. Add the fields, write the method, then replace the
generated test: it checks the stub, so it fails once the method works. That is on purpose.

Add the fields **before** step 3: the handlers are built from them. For this example:

```go
// internal/core/service/payments_capture.go
type PaymentsCaptureInput struct {
	ID string // filled from {id} in the route
}

type PaymentsCaptureResult struct {
	ID     string
	Status string
}

// internal/core/service/payments_refund.go
type PaymentsRefundInput struct {
	ID     string
	Reason string
}
```

With no fields, step 3 stops with `-route: wildcard {id} matches no input field`.

### 3. Handlers

Each handler calls one use case and maps its input and result fields:

```sh
go run ./tools/hexgen handler http payments.Capture -route "POST /v1/payments/{id}/capture"
go run ./tools/hexgen handler consumer payments.Refund -topic payments.v1.refund-requested
go run ./tools/hexgen handler cron payments.Refund
go run ./tools/hexgen handler rpc payments
```

| Kind | Creates | Notes |
|---|---|---|
| `http` | `internal/adapter/inbound/httpapi/payments_capture.go` | JSON request and response types. A path wildcard such as `{id}` fills the input field of the same name. `GET` and `DELETE` read string fields from the query. Default route: `POST /v1/<service>/<method>`. |
| `consumer` | `internal/adapter/inbound/consumer/payments_refund.go` | A message type and a `pubsub.Handler`. Default topic: `<service>.v1.<method>`. |
| `cron` | `internal/adapter/inbound/cron/payments_refund.go` | A `scheduler.Job`. The use case's input becomes arguments of the job constructor. |
| `rpc` | `api/proto/payments/v1/payments.proto` and `internal/adapter/inbound/rpc/payments.go` | One RPC per use case of the service. Run `make generate` after it. Times and durations travel as strings. |

`http` handlers with a JSON body get a `Validate` method, and `rpc` methods the same checks: every
string (and time, over HTTP) is required, and all wrong fields are reported at once. Change the
rules to fit ([Validation](protect-the-api.md#validation)).

Generate handlers after you have added the use case's fields: they are copied from the input and
result types when you run the command. Fields hexgen cannot map (nested structs, slices) get a
`TODO` comment.

Handlers also work on use cases you wrote by hand, when they look like the generated ones:

```go
Method(ctx context.Context, in Input) (Result, error)   // a struct input
Method(ctx context.Context, id string) (Result, error)  // basic parameters
Method(ctx context.Context, ...) error                  // no result
```

For example, `hexgen handler http orders.Get -route "GET /v1/orders/{id}"` works on the example
service.

### 4. Wire it

`hexgen` prints the wiring. For this example, in `cmd/api/main.go`:

```go
// Outbound adapters.
paymentRepo := postgres.NewPaymentRepository(txm)

// Core.
payments := service.NewPayments(paymentRepo, txm)

// Inbound adapters.
rest.Handle("POST /v1/payments/{id}/capture", httpapi.PaymentsCapture(payments))
```

Then run `make migrate`, `make test` and `make lint`.

## Change what it generates

The templates are in `tools/hexgen/templates`, as Go `text/template` files. Change them to fit your
team's style. Run `scripts/hexgen-check.sh` afterwards: it fails if the output stops building or
passing lint.
