---
name: add-entrypoint
description: Adds an inbound adapter that calls a use case - an HTTP route (net/http), a Connect/gRPC method, a message consumer, or a scheduled job - starting from hexgen, and wires it in cmd/api, cmd/worker or cmd/scheduler. Use it when a use case must be reachable from outside.
---

# Add an entry point

Docs: `docs/guides/generate-code.md` (steps 3 and 4), `docs/concepts/di.md`, ADR 0002,
ADR 0004 (connect-go), `docs/guides/swap-http.md`, `docs/guides/protect-the-api.md`.

An entry point only translates: decode the request, call **one** use case on the concrete
service, encode the result. No business rules, no repository calls, no SQL.

## Steps

1. Make sure the use case exists and its input and result fields are final (`add-usecase`).
   hexgen copies the fields when it runs.

2. Generate the handler:

   | Kind | Command | Wire in |
   |---|---|---|
   | HTTP | `go run ./tools/hexgen handler http payments.Capture -route "POST /v1/payments/{id}/capture"` | `cmd/api` |
   | Connect/gRPC | `go run ./tools/hexgen handler rpc payments`, then `make generate` | `cmd/api` |
   | Consumer | `go run ./tools/hexgen handler consumer payments.Refund -topic payments.v1.refund-requested` | `cmd/worker` |
   | Job | `go run ./tools/hexgen handler cron payments.Refund` | `cmd/scheduler` |

   A path wildcard (`{id}`) fills the input field with the same name. Fields hexgen cannot map
   get a `TODO`: finish them. HTTP and RPC handlers require every string: change these `validate`
   rules to fit. An endpoint that returns a list must have pages: follow
   `docs/guides/protect-the-api.md`.

3. Errors: return `apierr.From(err)` (HTTP and RPC do this in the generated code). Domain errors
   become 400/404/409 with their message; anything else is a 500 with no details. Never write a
   status code from a business decision in the handler.

4. Consumers: return an error to retry. Retries, dead-lettering and duplicate dropping are
   go-corekit `pubsub` middleware added in `cmd/worker`; do not add them in the handler. A
   message that cannot be decoded is an error with the message ID in it.

5. Wire it in the `cmd/<app>/main.go` from the table, using the lines hexgen printed:
   - HTTP: `rest.Handle("<route>", httpapi.<Name>(<service>))` next to the existing routes, so
     the timeout middleware applies.
   - RPC: `mux.Handle(rpc.New<Service>Server(<service>).Handler(...))` like the orders server.
   - Consumer: subscribe the handler, wrapped in the same `pubsub.Chain` as `ConfirmOrders`.
   - Job: add it to the scheduler next to `ExpirePending`.

6. Test it (see `write-tests`): HTTP with `httptest` on the real service and the fakes; a
   consumer with a decoded message and with a bad payload; a job by running `job.Run`.

## Done when

```sh
make generate && go build ./... && go vet ./...
make test-short
make lint
```

all pass, the handler calls only the service, and `make e2e` still passes if you changed
`cmd/*`.
