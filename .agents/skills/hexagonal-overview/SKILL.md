---
name: hexagonal-overview
description: Explains the layers of this Go service (domain, service, ports, inbound and outbound adapters, composition root) and the dependency rule. Use it before any change that adds or moves code, or when unsure where code belongs.
---

# Hexagonal overview

Docs: `docs/concepts/hexagonal.md`, `docs/concepts/layout.md`, `docs/concepts/di.md`,
ADR 0001 (manual DI), ADR 0002 (no input ports), ADR 0006 (dependency rule checks).

## The one rule

Dependencies point inward. Adapters import the core; the core never imports an adapter or any
module outside the standard library.

```text
inbound adapter ──calls──▶ service (concrete) ──uses──▶ domain
                                 │
                                 └──needs──▶ port (interface in internal/core/service)
                                                  ▲
outbound adapter ───────────implements────────────┘
```

## Where code goes

| You are writing | Put it in | May import |
|---|---|---|
| An entity, a value, a business rule, a domain error | `internal/core/domain` | standard library |
| A use case (one method of a service) | `internal/core/service` | stdlib, `domain` |
| An interface the use case needs (store, publish, call out) | `internal/core/service` (next to the service) | stdlib, `domain` |
| An in-memory fake of a port, a contract suite | `internal/core/coretest` | stdlib, `domain`, `service` |
| Code that talks to Postgres, Kafka, Redis, another API | `internal/adapter/outbound/<tech>` | anything |
| Code that turns HTTP, RPC, a message or a tick into a call | `internal/adapter/inbound/<kind>` | anything |
| Wiring of concrete types | `cmd/<app>/main.go` | anything |

The four apps: `cmd/api` (HTTP + Connect), `cmd/worker` (consumer + outbox relay),
`cmd/scheduler` (jobs), `cmd/migrate`.

## Decide where a change belongs

1. Is it a business rule (a check, a state change, a calculation)? → `domain` or `service`.
2. Does it need data or a call from outside? → add or extend a **port** in `service`, a fake in
   `coretest`, and an outbound adapter. See `add-outbound-adapter`.
3. Is it a new way in (route, RPC, topic, schedule)? → an inbound adapter that calls the existing
   service. See `add-entrypoint`.
4. New behaviour in a use case? → see `add-usecase`.

## Things that are wrong here

- `import ".../internal/adapter/..."` or `"github.com/AndreeJait/go-corekit/..."` or `pgx` in
  `internal/core/...`. Define a port instead.
- An interface in front of a service so a handler can mock it. Handlers use the concrete service
  and the fakes.
- A DI container, `init()` wiring or global state. Wire in `main.go`.
- SQL, JSON tags or HTTP status codes in `internal/core`.
- Editing `api/gen/**` or `internal/adapter/outbound/postgres/sqlcgen/**`; run `make generate`.

## Check

```sh
go test ./internal/core/   # arch_test.go: the dependency rule
make lint                  # depguard says what to do instead
```
