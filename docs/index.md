# go-hex-starter

A Go project template built on hexagonal architecture (ports & adapters), with DI and agent skills,
ready to grow with your service.

!!! warning "Early stage (v0)"
    The template works end to end; guides and agent skills are still being added. Pages marked
    *planned* describe what is coming.

## Why this template

- **Business code stays clean.** The core has no imports of HTTP frameworks, database drivers or
  brokers. It can be tested in milliseconds with in-memory fakes.
- **Technology is swappable.** Postgres or MySQL, Kafka or NATS, net/http or Gin or Echo: each is an
  adapter you choose in `main.go`.
- **Simple wiring.** No DI framework. Mistakes fail at `go build`, not at startup.
  ([Why](adr/0001-manual-di.md))
- **Agent-ready.** `AGENTS.md` and skills teach AI coding agents the same rules.
- **Tested decisions.** Every major choice was tested first. See [Decisions](adr/index.md).

## Where to go next

- [Getting started](getting-started.md)
- [Hexagonal architecture in 5 minutes](concepts/hexagonal.md)
- [Project layout](concepts/layout.md)
- [How an order flows](concepts/layout.md#how-an-order-flows)
