# Project layout

*Planned layout; it may still change before v0.1.0.*

```text
cmd/
  api/main.go          HTTP + gRPC/Connect server
  worker/main.go       message consumers
  scheduler/main.go    scheduled jobs
internal/
  core/
    domain/            entities, value objects, domain errors
    service/           use cases + driven port interfaces
  adapter/
    inbound/
      http/            handlers (net/http by default; Gin or Echo optional)
      rpc/             Connect/gRPC handlers
      consumer/        message handlers
      cron/            job handlers
    outbound/
      postgres/        repository (pgx + sqlc)
      kafka/           event publisher
      redis/           cache
  config/              config loading
api/proto/             protobuf definitions
db/
  migrations/          SQL migrations (also the sqlc schema)
  queries/             SQL queries for sqlc
docs/                  this site
AGENTS.md              rules for AI coding agents
.agents/skills/        task skills for agents
```

## Rules

- `internal/core` imports only the standard library and other `internal/core` packages.
- `internal/adapter/...` may import the core, never the other way around.
- `cmd/<app>/main.go` is the only place that knows every concrete type.

These rules are checked by the linter in CI.
