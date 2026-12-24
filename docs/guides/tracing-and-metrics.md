# Tracing and metrics

The three binaries send traces and metrics with OpenTelemetry (OTLP over HTTP). Locally, `make up`
runs the receiving side:

```text
api, worker, scheduler ──OTLP──▶ Collector :4318 ──traces──▶ Jaeger      http://localhost:16686
                                                 └─metrics─▶ Prometheus  http://localhost:9090
                                                                 ▲
                                    Grafana http://localhost:3000 (optional, see below)
```

Jaeger stores traces only. The Collector sends metrics to Prometheus, which receives them over OTLP
and scrapes nothing.

Grafana is off by default. It comes with the two data sources and an **Orders: rate, errors,
duration** dashboard already set up, and needs no login:

```sh
docker compose --profile grafana up -d
```

## Find the trace of a failing request

Every error response carries the trace id, in the body and in the `X-Trace-ID` header:

```sh
$ curl -si localhost:8080/v1/orders/missing
HTTP/1.1 404 Not Found
Content-Type: application/json
X-Request-Id: 7458f258167576a205e731a3b1d3fd38
X-Trace-Id: 5c27a7495eba672e44193e62177211d6

{"error":{"code":"not_found","message":"order missing","request_id":"7458f258167576a205e731a3b1d3fd38","trace_id":"5c27a7495eba672e44193e62177211d6"}}
```

Open `http://localhost:16686/trace/<trace_id>`. Connect and gRPC errors carry the same id in the
`X-Trace-ID` header (a trailer over gRPC). Every log line of the request has the same `trace_id`.

## What one request looks like

```text
POST /v1/orders                       orders-api      HTTP span, named after the route
└─ Orders.Create                                      use case (ADR 0008)
   ├─ BEGIN, INSERT, COMMIT                           SQL (otelpgx)
   └─ send orders.v1.created                          saved to the outbox with the trace context
      └─ process orders.v1.created    orders-worker   the consumer continues the same trace
         └─ Orders.Confirm
            └─ SELECT, UPDATE
```

Other traces:

- **`outbox relay`** (worker): one per batch the relay sends, linked to the trace of each message.
  It starts its own trace because a batch carries messages from many requests.
- **`job expire-pending-orders`** (scheduler): one per run, with the use case and SQL under it.
  Lock attempts and empty relay polls record nothing.

## Metrics

Each entry point records one histogram. From it you get the rate (requests per second), the errors
(the share that failed) and the duration (p95). These are the names in Prometheus:

| What | Metric | Labels | Error when |
|---|---|---|---|
| HTTP requests | `http_server_request_duration_seconds` | `http_route`, `http_request_method`, `http_response_status_code` | status 5xx |
| Connect and gRPC calls | `rpc_server_call_duration_seconds` | `rpc_method`, `rpc_response_status_code` | `INTERNAL`, `UNKNOWN`, `UNAVAILABLE`, `DATA_LOSS`, `DEADLINE_EXCEEDED` |
| Messages handled | `messaging_process_duration_seconds` | `messaging_destination_name`, `error_type` | `error_type` is set |
| Messages published | `messaging_client_operation_duration_seconds` | `messaging_destination_name`, `error_type` | `error_type` is set |
| Job runs | `corekit_job_duration_seconds` | `job_name`, `outcome` (`ok`, `error`, `skipped`) | `outcome="error"` |
| Outbox | `corekit_outbox_pending` (gauge), `corekit_outbox_relayed_total`, `corekit_outbox_relay_duration_seconds` | `messaging_destination_name` | `pending` keeps growing |

Every series also has `job` (the service name, such as `orders-api`) and `instance` (one id per
process), so replicas don't overwrite each other. `skipped` counts job ticks that another scheduler
instance ran.

Queries, for the API (the dashboard has the same for the others):

```promql
# rate, per route
sum by (http_route) (rate(http_server_request_duration_seconds_count{job="orders-api"}[5m]))

# errors: share of 5xx
sum(rate(http_server_request_duration_seconds_count{job="orders-api",http_response_status_code=~"5.."}[5m]))
  / sum(rate(http_server_request_duration_seconds_count{job="orders-api"}[5m]))

# duration: p95 per route
histogram_quantile(0.95, sum by (le, http_route) (rate(http_server_request_duration_seconds_bucket{job="orders-api"}[5m])))
```

Labels never hold IDs, raw paths or error messages. `error_type` is the error's kind (`internal`,
`invalid`, …), so a service stays well under 1,000 series.

## When you add code

| You add | Do this |
|---|---|
| A use case | Two lines at the top: `ctx, span := s.startSpan(ctx, "Svc.Method")` and `defer func() { span.End(err) }()`. `make new` writes them. |
| An HTTP route | Register it on the `rest` mux. `otelkit.Route` around each mux in `cmd/api` puts the route on spans and metrics. Wrap any new mux the same way, or its requests get no `http_route`. |
| A consumer | Keep `otelkit.Consume()` first in its `pubsub.Chain`. |
| A job | Wrap it: `sched.Add(otelkit.Job(job))`. |
| A Redis, MySQL or MongoDB client | Trace it with `otelkit.ChildSpansOnly`, as `cmd/scheduler` does for Redis. See the go-corekit [otel page](https://andreejait.github.io/go-corekit/packages/otel/#databases-and-redis). |

## Production

- Point `OTEL_EXPORTER_OTLP_ENDPOINT` at your Collector. Sending straight to Jaeger needs
  `OTEL_METRICS_EXPORTER=none`: Jaeger rejects metrics, and `Shutdown` would return that error.
- `OTEL_TRACES_SAMPLER_ARG=0.1` keeps 10% of new traces. Requests that come with a trace follow the
  caller's decision.
- Each process gets a random `service.instance.id`. To use the pod name instead, set
  `OTEL_RESOURCE_ATTRIBUTES=service.instance.id=$(POD_NAME)`.
- Drop `OTEL_METRIC_EXPORT_INTERVAL` (10 s in `.env.example`) to get the default of 60 s.
