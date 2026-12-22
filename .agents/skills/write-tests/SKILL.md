---
name: write-tests
description: How to test each layer of this Go service - domain rules, use cases with in-memory fakes, repository contract suites against Postgres in a container, HTTP and RPC handlers, consumers and jobs, and the end-to-end test. Use it when writing, fixing or reviewing tests.
---

# Write tests

Docs: ADR 0002 (fakes, not mocks), `docs/concepts/layout.md`, `CONTRIBUTING.md`.

## Rules

- Test package `<pkg>_test`, file next to the code.
- Table tests for several inputs; `t.Run(name, ...)`.
- `t.Context()`, not `context.Background()`, in new tests.
- Fixed time: `coretest.NewClock(t0)` and `service.WithClock(clock.Now)`; fixed IDs:
  `coretest.IDs()`. Never sleep on wall time.
- Check errors with `errors.Is(err, domain.ErrNotFound)`, not by text.
- No mocking library. Use the fakes in `internal/core/coretest`; add one there if a port has none.

## By layer

| Layer | How | Example |
|---|---|---|
| Domain | plain unit tests of rules and transitions | `internal/core/domain/order_test.go` |
| Service | real service + fakes; check the result, what the fake stored, and the events | `internal/core/service/orders_test.go` |
| Port contract | one suite in `coretest`, run on the fake **and** on each adapter | `coretest.RunOrderRepository` |
| Postgres adapter | contract suite against Postgres in a container; skip with `testing.Short()` | `internal/adapter/outbound/postgres/orders_test.go` |
| Event publisher | a recording `pubsub.Publisher`; check topic, key, ID and payload | `internal/adapter/outbound/events/events_test.go` |
| HTTP | `httptest` on the real service + fakes; status, JSON body, side effects | `internal/adapter/inbound/httpapi/httpapi_test.go` |
| RPC | Connect handler over `httptest.NewServer` with a Connect client | `internal/adapter/inbound/rpc/rpc_test.go` |
| Consumer | call the handler with a message; also a bad payload returns an error | `internal/adapter/inbound/consumer/consumer_test.go` |
| Job | build the job, run `job.Run(ctx)`, check the service effect | `internal/adapter/inbound/cron/cron_test.go` |
| End to end | built binaries + Docker dependencies, `-tags e2e` | `test/e2e/e2e_test.go` (`make e2e`) |

## A use case test covers

1. the success path (result, stored state, published event);
2. each `domain.ErrInvalid` input;
3. `domain.ErrNotFound` for a missing entity;
4. `domain.ErrConflict` for a wrong state;
5. that nothing is stored or published when it fails.

Replace the stub test hexgen generated; it only checks the stub.

## Run

```sh
go test ./internal/core/...     # fast, no Docker
make test-short                 # all unit tests
make test                       # + Postgres and other containers (Docker)
go test -race -run TestName ./path/to/pkg
```
