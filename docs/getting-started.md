# Getting started

## Create your service

=== "gonew"

    ```sh
    go run golang.org/x/tools/cmd/gonew@latest github.com/AndreeJait/go-hex-starter example.com/my-service
    cd my-service
    ```

    `gonew` copies the template and renames the module path in `go.mod` and every import.

=== "GitHub"

    Click **Use this template** on the repository page, then rename the module path in `go.mod` and
    in the imports.

Then change the module path in two places gonew does not touch:

- `.golangci.yml`: the `depguard` rule and `goimports.local-prefixes`.
- Run `make generate` once. It refreshes the module path stored inside the generated protobuf code.

## Requirements

- Go 1.26 or newer
- Docker, for the local dependencies and the integration tests
- make

## Run it locally

```sh
make up            # Postgres, Redis, Kafka, Collector, Jaeger and Prometheus in Docker, then migrations
make run-api       # :8080
make run-worker    # in a second terminal
make run-scheduler # in a third terminal, optional
```

Settings come from environment variables. `make` reads `.env` if it exists, else `.env.example`.
Set your own `CURSOR_SECRET` anywhere but on your machine.

Create an order and watch the worker confirm it:

```sh
curl -s -XPOST localhost:8080/v1/orders -H 'content-type: application/json' \
  -d '{"customer_id":"c1","amount_cents":1250,"currency":"USD"}'
curl -s localhost:8080/v1/orders/<id>
```

List the orders, newest first, in pages ([more](guides/protect-the-api.md)):

```sh
curl -s 'localhost:8080/v1/orders?page_size=10'
```

The same API over Connect (gRPC and gRPC-Web work too):

```sh
curl -s -XPOST localhost:8080/orders.v1.OrderService/GetOrder \
  -H 'content-type: application/json' -d '{"id":"<id>"}'
```

Traces: <http://localhost:16686>. Metrics: <http://localhost:9090>, or Grafana at
<http://localhost:3000> after `docker compose --profile grafana up -d`. See
[Tracing and metrics](guides/tracing-and-metrics.md). Health: `/livez` and `/readyz` on the API
(`:8080`), the worker (`:8081`) and the scheduler (`:8082`).

To debug, `make run-api DEBUG_ADDR=:6060` adds pprof and a live log level on `127.0.0.1:6060`, and
`make debug-api` runs the API under Delve. See [Debug a service](guides/debugging.md).

`make down` stops everything and deletes the data.

## Test

| Command | What runs | Needs |
|---|---|---|
| `make test-short` | unit tests: core with fakes, adapters with `httptest` | Go |
| `make test` | plus the Postgres repository against a real database | Docker |
| `make e2e` | the built binaries against Postgres, Kafka and Redis | Docker |

## Change the code

| You change | Then run |
|---|---|
| `db/queries/*.sql` or `db/migrations/*.sql` | `make generate` (sqlc) |
| `api/proto/**/*.proto` | `make generate` (buf) |

To add a use case, a repository or a handler, start from generated code:
[Generate code with hexgen](guides/generate-code.md).

CI fails if the generated code is not up to date.
