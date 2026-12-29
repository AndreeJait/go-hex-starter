# go-hex-starter

[![ci](https://github.com/AndreeJait/go-hex-starter/actions/workflows/ci.yml/badge.svg)](https://github.com/AndreeJait/go-hex-starter/actions/workflows/ci.yml)
[![Docs](https://img.shields.io/badge/docs-site-blue)](https://andreejait.github.io/go-hex-starter/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

A Go project template built on hexagonal architecture (ports & adapters), with DI and agent skills,
ready to grow with your service.

> **Status: early (v0).** The template runs end to end (API, worker, scheduler). The layout can
> still change between minor versions; each release's CHANGELOG has upgrade notes.

## Start a new service

You need Go 1.26+, Docker and make.

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/AndreeJait/go-hex-starter example.com/my-service
cd my-service
make up         # Postgres, Redis, Kafka, Collector, Jaeger and Prometheus in Docker, then migrations
make run-api    # API on :8080
```

In a second terminal:

```sh
curl -s -XPOST localhost:8080/v1/orders -H 'content-type: application/json' \
  -d '{"customer_id":"c1","amount_cents":1250,"currency":"USD"}'
```

Or click **Use this template** on GitHub. Next steps (renaming the module in `.golangci.yml`, the
worker and the scheduler) are in
[Getting started](https://andreejait.github.io/go-hex-starter/getting-started/).

## What you get

- Hexagonal layout: business code in the core, technology in adapters.
- An example `orders` service: JSON/HTTP and gRPC/Connect API, a Kafka consumer, a scheduled job.
- Requests checked before they reach your code: every wrong field reported at once, lists in pages
  with signed cursors, one rate limit for all instances, CORS.
- Events sent with a transactional outbox; one trace from the API request to the consumer.
- Traces in Jaeger and rate, errors and duration metrics in Prometheus, with a Grafana dashboard.
- Postgres with sqlc and goose migrations; unit tests with in-memory fakes, integration and
  end-to-end tests with testcontainers.
- Plain dependency injection: everything is wired in `main.go`, mistakes fail at compile time.
- `hexgen`, a code generator for new use cases, repositories and handlers (HTTP, Connect,
  consumer, cron), with their tests: `make new ARGS="usecase payments.Refund"`.
- Built on [go-corekit](https://github.com/AndreeJait/go-corekit) ports and adapters.
- `AGENTS.md` and agent skills, so AI coding agents follow the same layers you do.

## Documentation

https://andreejait.github.io/go-hex-starter/

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
