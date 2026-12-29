# AGENTS.md

Instructions for coding agents working in this repository. People can read it too: it is the short
version of `docs/concepts` and `CONTRIBUTING.md`.

This is a Go service built with **hexagonal architecture** (ports and adapters). Business rules
live in the core; technology lives in adapters at the edges.

## Skills

Step-by-step guides for common tasks are in `.agents/skills/`. Read the matching one before you
start:

| Task | Skill |
|---|---|
| Understand the layers before any change | `.agents/skills/hexagonal-overview/SKILL.md` |
| Add a use case (a service method) | `.agents/skills/add-usecase/SKILL.md` |
| Add an outbound adapter (repository, publisher, client for another system) | `.agents/skills/add-outbound-adapter/SKILL.md` |
| Add an entry point (HTTP route, RPC, message consumer, scheduled job) | `.agents/skills/add-entrypoint/SKILL.md` |
| Write or fix tests | `.agents/skills/write-tests/SKILL.md` |

## Layout

```text
cmd/<app>/main.go          composition root: the only place that wires concrete types
internal/core/domain       entities, business rules, domain errors
internal/core/service      use cases + driven port interfaces
internal/core/coretest     in-memory fakes of the ports + contract suites
internal/adapter/inbound   httpapi, rpc, consumer, cron, request, apierr
internal/adapter/outbound  postgres (pgx + sqlc), events
internal/platform          config, logger, OpenTelemetry (shared by cmd/*)
api/proto, api/gen         protobuf definitions and generated code
db/migrations, db/queries  goose migrations and sqlc queries
tools/hexgen               code generator (make new)
```

## Rules

1. **Dependencies point inward.** `internal/core/...` imports only the standard library and other
   `internal/core` packages. Never import an adapter, `go-corekit`, pgx, a driver or any other
   module from the core. `internal/core/arch_test.go` and the `depguard` lint rule fail if you do.
2. **The core owns its ports.** When a use case needs the outside world (store, publish, call
   another service), define an interface in `internal/core/service`, write an in-memory fake in
   `internal/core/coretest`, and implement it in `internal/adapter/outbound/...`. The clock and ID
   generator are not ports: `service.Orders` takes them as options (`WithClock`, `WithIDs`) and
   tests set fixed values. Tracing is a port: services embed `spans`, every use case starts with
   `ctx, span := s.startSpan(ctx, "<Service>.<Method>")` and `defer func() { span.End(err) }()`
   (named result `err`), and `cmd/*` call `SetTracer(tracing.New())` (ADR 0008).
3. **No input-port interfaces.** Inbound adapters call the concrete service (`*service.Orders`),
   not an interface in front of it (ADR 0002). Test them with the real service and the fakes.
4. **Wire by hand** in `cmd/<app>/main.go`: outbound adapters, then the core, then inbound
   adapters. No DI framework (ADR 0001). A missing dependency must be a compile error.
5. **Domain errors.** Return errors that wrap `domain.ErrNotFound`, `domain.ErrInvalid` or
   `domain.ErrConflict` with `fmt.Errorf("%w: <message safe for clients>", ...)`. Inbound adapters
   map them to status codes through `internal/adapter/inbound/apierr`. Any other error becomes a
   500 with no details.
   Inbound adapters check the shape of a request with go-corekit `validate`, so clients see every
   wrong field at once (`internal/adapter/inbound/request`). The domain still checks its own rules.
6. **Transactions and events.** Changes and the events they cause go in one
   `Transactor.WithinTx` call. Events go through `service.EventPublisher` (a transactional outbox in
   `cmd/api`), never straight to a broker from the core.
7. **Generated code is not edited by hand.** `api/gen/**` and
   `internal/adapter/outbound/postgres/sqlcgen/**` come from `make generate`. Change the `.proto`
   or `.sql` source instead.
8. **Start new code with `hexgen`.** It writes files in the right place with tests, and never
   overwrites a file. See `docs/guides/generate-code.md`.

## Commands

```sh
go run ./tools/hexgen -h   # or: make new ARGS="usecase payments.Refund"
make generate              # sqlc + buf, after changing db/ or api/proto/
make test-short            # unit tests, no Docker
make test                  # all tests; integration tests need Docker
make lint                  # golangci-lint + buf lint
make e2e                   # end-to-end test of the built binaries (Docker)
go vet ./...
go mod tidy -diff
```

Before you say a change is done, run at least `go build ./...`, `make test-short` and `make lint`,
and `make test` if you changed an outbound adapter, SQL or migrations.

## Tests

- Every new file of behaviour has a test next to it. Tests use the `_test` package
  (`package service_test`).
- Service tests use the fakes in `internal/core/coretest`, never mocks of the service.
- A repository passes its contract suite (`coretest.Run<Entity>Repository`), both the fake and the
  real adapter. Postgres tests run in a container (testcontainers) and skip with `-short`.
- HTTP handlers are tested with `httptest` against the real service and the fakes.
- Use `t.Context()` and fixed times (`coretest.NewClock`), not `time.Now()`.

## Code style

- Simple, readable code. Early return instead of nested `if`.
- Every exported identifier has a doc comment.
- Wrap errors with context: `fmt.Errorf("save order: %w", err)`.
- Imports in three groups: standard library, other modules, this module (`goimports`).

## Commits and PRs

- [Conventional Commits](https://www.conventionalcommits.org/): `feat:`, `fix:`, `docs:`,
  `test:`, `refactor:`, `chore:`, `ci:`. PRs are squash-merged; the PR title is the commit message
  and decides the next release.
- Do not add a `Co-Authored-By` line or any other line that names an AI assistant as author or
  co-author. CI (`scripts/no-claude-coauthor.sh`) fails on it.
- Never create or move tags; release-please does releases.

## Docs

- Concepts: `docs/concepts/hexagonal.md`, `docs/concepts/layout.md`, `docs/concepts/di.md`
- Decisions: `docs/adr/`
- Guides: `docs/guides/` (generate code, swap database, swap broker, swap HTTP framework)
