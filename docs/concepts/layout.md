# Project layout

```text
cmd/
  api/main.go            JSON/HTTP and gRPC/Connect on one port
  worker/main.go         event consumer + outbox relay
  scheduler/main.go      scheduled jobs (one run per tick across instances)
  migrate/main.go        applies db/migrations (embedded)
internal/
  core/                  business code: standard library only
    domain/              entities, rules, domain errors
    service/             use cases + driven port interfaces (ports.go)
    coretest/            in-memory fakes of the ports + repository contract suite
  adapter/
    inbound/
      httpapi/           JSON handlers on net/http (Gin or Echo optional)
      rpc/               Connect/gRPC handlers
      consumer/          message handlers
      cron/              scheduled jobs
      apierr/            domain errors -> status codes
    outbound/
      postgres/          order repository (pgx + sqlc; sqlcgen/ is generated)
      events/            domain events -> pubsub messages
  platform/              config loading, logger, OpenTelemetry (shared by cmd/*)
api/
  proto/                 protobuf definitions
  gen/                   generated protobuf + Connect code
  events/v1/             event payloads other services consume
db/
  migrations/            goose migrations, also the schema sqlc reads
  queries/               SQL queries for sqlc
test/e2e/                end-to-end test of the built binaries (make e2e)
tools/hexgen/            code generator for use cases, repositories and handlers (make new)
docs/                    this site
AGENTS.md                rules for coding agents
.agents/skills/          step-by-step skills for agents (SKILL.md)
```

## Rules

- `internal/core` imports only the standard library and other `internal/core` packages.
- `internal/adapter/...` may import the core, never the other way around.
- `cmd/<app>/main.go` is the only place that knows every concrete type.

Two checks enforce the first rule, and both fail CI:

- `internal/core/arch_test.go`, a plain Go test. It reads the module path from `go.mod`, so it keeps
  working after you rename the module.
- golangci-lint's `depguard` (in `.golangci.yml`). Its error message tells you what to do instead.
  After you create a service with gonew, change the module path in this rule (see
  [Getting started](../getting-started.md)).

## How an order flows

```mermaid
sequenceDiagram
    participant C as Client
    participant A as api
    participant DB as Postgres
    participant W as worker
    participant K as Kafka
    C->>A: POST /v1/orders
    A->>DB: INSERT order + outbox row (one transaction)
    A-->>C: 201 pending
    W->>DB: relay: take outbox rows
    W->>K: publish orders.v1.created
    K->>W: consume orders.v1.created
    W->>DB: UPDATE order: confirmed
```

The event is saved in the same transaction as the order (a *transactional outbox*), so it is
sent if and only if the order is committed. The trace started by the request continues in the
worker: one trace from `POST /v1/orders` to `confirmed`.
