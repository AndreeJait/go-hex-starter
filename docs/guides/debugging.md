# Debug a service

Start from what you have, usually a failing request, and work down to the line of code:

1. [Find the request](#find-the-request): its logs and trace, from `request_id` or `trace_id`.
2. [Find what is slow](#find-what-is-slow): Jaeger, Prometheus, slow SQL.
3. [Turn on debug logs](#turn-on-debug-logs-without-a-restart) without a restart.
4. [Profile it](#profile-it): CPU, memory and goroutines with pprof.
5. [Step through it](#step-through-it-with-delve) with Delve, locally or in Docker.

## Find the request

Every error response carries both ids, in the body and in headers:

```sh
$ curl -si localhost:8080/v1/orders/missing
HTTP/1.1 404 Not Found
X-Request-Id: 7458f258167576a205e731a3b1d3fd38
X-Trace-Id: 5c27a7495eba672e44193e62177211d6

{"error":{"code":"not_found","message":"order missing","request_id":"7458f258167576a205e731a3b1d3fd38","trace_id":"5c27a7495eba672e44193e62177211d6"}}
```

- **Logs:** every log line of the request has the same `request_id` and `trace_id`, including the
  access log line (`msg="http request"` with method, path, status and duration). With
  `LOG_FORMAT=json`, `grep 5c27a7495eba672e44193e62177211d6` finds them in every binary's output,
  the worker's too, because the trace id travels with the event. The worker logs a failed event at
  error level, but a handled one only at debug level (see
  [Turn on debug logs](#turn-on-debug-logs-without-a-restart)).
- **Trace:** open `http://localhost:16686/trace/<trace_id>`. It shows the HTTP span, the use case
  (`Orders.Get`), each SQL statement and, for events, the worker's part. See
  [Tracing and metrics](tracing-and-metrics.md).

An internal error (500) shows only `"internal error"` to the client. Its cause is in the log line
`msg="request failed"` with the same `request_id`.

## Find what is slow

- **Which route:** Prometheus (`http://localhost:9090`) or the Grafana dashboard. The p95 per
  route is in [Tracing and metrics](tracing-and-metrics.md#metrics).
- **Which request:** in Jaeger, search the service with *Min Duration* (for example `500ms`).
- **Which part:** in the trace, the widest child span is where the time went. SQL spans carry the
  statement (`db.query.text`), so a slow query shows its text. Run it with `EXPLAIN ANALYZE` in
  `docker compose exec postgres psql -U app app`.

## Turn on debug logs without a restart

Set `DEBUG_ADDR` to start the debug server next to the binary. It is off when empty, and `:6060`
binds to `127.0.0.1` only. It never shares the public port: `/debug/*` on `:8080` is a 404.

```sh
make run-api DEBUG_ADDR=:6060
make run-worker DEBUG_ADDR=:6061      # one port per binary

curl -s localhost:6060/debug/loglevel                           # {"level":"INFO"}
curl -s -X PUT localhost:6060/debug/loglevel -d '{"level":"debug"}'
# ... reproduce the problem ...
curl -s -X PUT localhost:6060/debug/loglevel -d '{"level":"info"}'
```

The change applies to the running process at once. It is logged at info level
(`msg="log level changed"`), so the line is not written when the new level is `warn` or `error`. A
restart goes back to `LOG_LEVEL`. Levels are `debug`, `info`, `warn` and `error`.

## Profile it

With `DEBUG_ADDR` set:

```sh
# CPU for 30 s while you send load, then a flame graph in the browser
go tool pprof -http=:8000 'http://127.0.0.1:6060/debug/pprof/profile?seconds=30'

# memory in use now; -sample_index=alloc_space for all allocations
go tool pprof -http=:8000 http://127.0.0.1:6060/debug/pprof/heap

# every goroutine's stack: look for many stuck at the same line
curl -s 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=2' | less

# an execution trace, for latency and scheduling
curl -so trace.out 'http://127.0.0.1:6060/debug/pprof/trace?seconds=5' && go tool trace trace.out
```

Quick checks without pprof:

| Endpoint | Tells you |
|---|---|
| `/debug/runtime` | goroutines, heap, GC count and pause, uptime. Goroutines growing between two calls points to a leak |
| `/debug/buildinfo` | the module version, `vcs.revision` and `vcs.modified` of the running binary: is it the code you think? `go run` (so `make run-*`) leaves the two `vcs` values out; `go build` in a git checkout sets them |
| `/debug/vars` | `expvar`: memstats, command line |

More on reading profiles: [go.dev/doc/diagnostics](https://go.dev/doc/diagnostics).

## Step through it with Delve

Delve runs through `go run`, so nothing needs installing. Each target starts the binary under
headless Delve on `DLV_ADDR` (default `127.0.0.1:2345`), and it keeps running until you attach:

```sh
make debug-api            # or debug-worker, debug-scheduler
```

Attach from a terminal and stop in a use case:

```console
$ go run github.com/go-delve/delve/cmd/dlv@v1.28.0 connect 127.0.0.1:2345
(dlv) break internal/core/service/orders.go:82
(dlv) continue
# curl localhost:8080/v1/orders/no-such-order in another terminal
> [Breakpoint 1] .../internal/core/service.(*Orders).Get() ./internal/core/service/orders.go:82
(dlv) print id
"no-such-order"
(dlv) stack 3
0  .../internal/core/service.(*Orders).Get           orders.go:82
1  .../internal/adapter/inbound/httpapi.(*Handler).get  httpapi.go:69
...
(dlv) clearall
(dlv) quit -c             # -c leaves the service running
```

The request's deadline keeps running while it is stopped: after `REQUEST_TIMEOUT` (10 s) the
request ends with a timeout error once you continue. Raise it while debugging, for example
`make debug-api REQUEST_TIMEOUT=10m`.

**Editors.** Both attach to `127.0.0.1:2345`:

- **VS Code** (Go extension): *Run and Debug* → *Attach to Delve*. `.vscode/launch.json` also has
  *Launch api/worker/scheduler*, which read `.env.example`.
- **GoLand:** the *Attach to Delve* run configuration in `.run/`.

**In Docker.** `make debug-docker` runs one binary under Delve in a `golang` container on the compose
network, with Postgres, Redis and Kafka at their service names. The source is mounted at the same
path as on the host, so breakpoints set in the editor match with no path mapping:

```sh
make up
make debug-docker              # the api; make debug-docker CMD=worker for another
```

It publishes Delve on `127.0.0.1:2345`, the API on `127.0.0.1:8080` and the debug server on
`127.0.0.1:6060`. Stop `make run-api` first, as both use port 8080. Containers reach Kafka at
`kafka:29092`; the host uses `localhost:9092`.

## Common errors

| You see | Cause and fix |
|---|---|
| Metrics export fails, `404` on `/v1/metrics` | `OTEL_EXPORTER_OTLP_ENDPOINT` points straight at Jaeger, which takes traces only. Use the Collector (`make up`), or set `OTEL_METRICS_EXPORTER=none` |
| No trace in Jaeger | `OTEL_TRACES_EXPORTER=none`, or the Collector is not running (`docker compose ps`). Spans are sent in batches, so wait about 5 s |
| `curl: (7) Failed to connect` on the debug port | `DEBUG_ADDR` is empty, or the binary runs in a container and `:6060` bound to the container's `127.0.0.1`. Use `0.0.0.0:6060` there and publish the port to `127.0.0.1` |
| `bind: address already in use` | Another binary has the port. Give each its own `HTTP_ADDR`, `HEALTH_ADDR`, `DEBUG_ADDR` and `DLV_ADDR` |
| A container cannot reach Kafka at `localhost:9092` | Inside the compose network the broker is `kafka:29092` |
| The worker handles nothing for up to 45 s after a restart | The old worker did not leave the consumer group (killed, or stopped under Delve), so Kafka waits for its session to time out |
| A breakpoint is never hit | Check that the code path runs (the access log shows the request). Build under Delve with `make debug-*`: it turns optimizations off, so variables and lines match the source |
