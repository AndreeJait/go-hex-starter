---
name: add-outbound-adapter
description: Adds a driven port (interface in internal/core/service), its in-memory fake and contract suite, and the adapter that implements it (Postgres repository with sqlc and goose, event publisher, or a client for another system). Use it when a use case needs to store data, publish, or call something outside the service.
---

# Add an outbound adapter

Docs: `docs/guides/generate-code.md` (step 1), `docs/concepts/hexagonal.md`,
`docs/guides/swap-database.md`, ADR 0003 (pgx + sqlc).

The order is always: **port → fake + contract → adapter → wiring.** The core never sees the
adapter.

## A repository (Postgres)

1. Generate everything:

   ```sh
   go run ./tools/hexgen repository payment -fields amount_cents:int64,currency:string,captured_at:time
   make generate     # sqlc code for the new queries
   ```

   Field types: `string`, `int32`, `int64`, `bool`, `float64`, `time`. If `domain.Payment` already
   exists, leave out `-fields`; its fields are used. Other table name: `-table`.

   You get the domain type (if new), the port `PaymentRepository` (Create, Get, Update, Delete),
   the fake, the contract suite `coretest.RunPaymentRepository`, a goose migration, sqlc queries,
   the Postgres adapter and its test.

2. Need another query (list, find by field)? Add it in this order, so the fake and Postgres agree:
   1. the method on the port, with a doc comment that says which domain error it returns;
   2. a case in the contract suite (`internal/core/coretest/<entity>_repository_contract.go`);
   3. the method on the fake;
   4. the SQL in `db/queries/<table>.sql`, then `make generate`;
   5. the method on the Postgres adapter.

3. Error mapping in the adapter: `pgx.ErrNoRows` → `domain.ErrNotFound`, unique violation
   (`23505`) → `domain.ErrConflict`, zero rows from `:execrows` on update or delete →
   `domain.ErrNotFound`. Wrap others with context.

4. Use the transaction in `ctx`: get the querier through the `TxManager` the adapter was given,
   like `internal/adapter/outbound/postgres/orders.go`, so the call joins `WithinTx`.

5. Schema changes go in a **new** migration file in `db/migrations`; never edit one that is
   already released.

## Another kind of adapter (publisher, HTTP client, cache)

1. Write the port in `internal/core/service/<name>.go` (or `ports.go`): small, in domain terms,
   with doc comments. No technology types in its signature.
2. Write a fake in `internal/core/coretest` that records calls or keeps state in memory, and add
   `var _ service.<Port> = (*<Fake>)(nil)`.
3. Write the adapter in `internal/adapter/outbound/<tech>/`, with
   `var _ service.<Port> = (*<Adapter>)(nil)`. Use go-corekit where it has a piece for it
   (`pubsub`, `httpclient`, `cache/redis`, `resilience`).
4. Events: add a method to `service.EventPublisher`, the payload type in `api/events/v1`, and
   the method in `internal/adapter/outbound/events`, like `OrderCreated`. Give each message a
   stable `ID` so consumers can drop duplicates.
5. Test the adapter against the real technology in a container (testcontainers), skipped with
   `-short`, or with `httptest` for HTTP clients.

## Wire it

Create the adapter in `cmd/<app>/main.go` under `// Outbound adapters.` and pass it to the
service constructor. hexgen prints the exact lines.

## Done when

```sh
make generate && go build ./... && go vet ./...
make test        # the contract suite runs on the fake and on Postgres (Docker)
make lint
```

all pass, and `internal/core` imports nothing new from outside the standard library.
