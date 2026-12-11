# Swap Kafka for NATS JetStream

The worker talks to the broker through go-corekit's `pubsub.Publisher` and `pubsub.Subscriber`.
Swapping the broker changes `cmd/worker/main.go` and the local setup. The API is not affected: it
writes events to the outbox table, and the worker's relay sends them.

!!! success "Checked"
    Done on 2026-12-11: the end-to-end test passes on NATS, including one trace from the API
    request to the consumer (trace context travels in NATS headers). Files changed:
    `cmd/worker/main.go`, `docker-compose.yml`, `.env.example`, `test/e2e`, `go.mod`/`go.sum`.

## Steps

1. Add the adapter:

    ```sh
    go get github.com/AndreeJait/go-corekit/pubsub/nats
    ```

2. In `cmd/worker/main.go`, replace the Kafka config and constructors:

    ```go
    NATS natsx.Config `envPrefix:"NATS_"` // was: Kafka kafka.Config `envPrefix:"KAFKA_"`
    ```

    ```go
    nc, err := natsx.Connect(cfg.NATS)
    if err != nil {
        return err
    }
    a.OnStop("nats", func(context.Context) error { return nc.Drain() })
    brokerPub, err := natsx.NewPublisher(nc, cfg.NATS)
    if err != nil {
        return err
    }
    sub, err := natsx.NewSubscriber(nc, cfg.NATS, natsx.WithLogger(log))
    if err != nil {
        return err
    }
    hc.Add("nats", natsx.Check(nc))
    ```

    Use `brokerPub` where `kafkaPub` was: the dead-letter middleware and the outbox relay. The
    handler chain (retry, dead letter, idempotency, tracing) does not change.

3. Set the consumer group default to `NATS_GROUP` (it names the durable consumer).

4. Local setup: replace the `kafka` service in `docker-compose.yml` with
   `nats:2-alpine` started with `-js`, and `KAFKA_*` in `.env.example` with
   `NATS_URL=nats://localhost:4222`. In `test/e2e`, start the testcontainers NATS module instead of
   Kafka.

## Differences to know

- Topics map to JetStream subjects. Each topic gets its own stream on first use, unless
  `NATS_STREAM` names one stream that covers all subjects.
- Messages with the same `ID` within the stream's duplicate window are dropped by JetStream itself;
  the idempotency middleware stays, for redeliveries after that window.
