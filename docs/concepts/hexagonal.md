# Hexagonal architecture in 5 minutes

Hexagonal architecture (also called *ports and adapters*) keeps business rules in the center and
pushes technology to the edges.

```mermaid
flowchart LR
    subgraph in["Inbound adapters (drive the app)"]
        http[HTTP handler]
        grpc[gRPC / Connect]
        cons[Message consumer]
        cron[Scheduled job]
    end
    subgraph core["Core"]
        svc[Service: use cases]
        dom[Domain: entities and rules]
        ports([Driven ports: interfaces])
    end
    subgraph out["Outbound adapters (driven by the app)"]
        pg[(Postgres)]
        kafka[[Kafka]]
        redis[(Redis)]
    end
    http --> svc
    grpc --> svc
    cons --> svc
    cron --> svc
    svc --> dom
    svc --> ports
    pg -. implements .-> ports
    kafka -. implements .-> ports
    redis -. implements .-> ports
```

## The one rule

**Dependencies point inward.** Adapters import the core. The core never imports an adapter.

## Terms

| Term | Meaning | In this template |
|---|---|---|
| Domain | Entities and business rules | `internal/core/domain` |
| Service | Use cases that coordinate the domain and ports | `internal/core/service` |
| Driven port | Interface the core needs (repository, publisher, cache) | defined in the core, next to the service |
| Outbound adapter | Implements a driven port with real technology | `internal/adapter/outbound/...` |
| Inbound adapter | Turns a request/message/tick into a service call | `internal/adapter/inbound/...` |
| Composition root | The one place that wires everything | `cmd/<app>/main.go` |

## What we don't do

Inbound adapters call the **concrete service**, not an interface (no *input ports*).
Tests use in-memory fakes of the driven ports instead. ([Why](../adr/0002-no-input-ports.md))
