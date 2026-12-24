// Command worker consumes order events and relays the outbox to the broker.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/exaring/otelpgx"

	"github.com/AndreeJait/go-corekit/app"
	"github.com/AndreeJait/go-corekit/health"
	"github.com/AndreeJait/go-corekit/httpx"
	idempg "github.com/AndreeJait/go-corekit/idempotency/postgres"
	otelkit "github.com/AndreeJait/go-corekit/otel"
	"github.com/AndreeJait/go-corekit/outbox"
	outboxpg "github.com/AndreeJait/go-corekit/outbox/postgres"
	"github.com/AndreeJait/go-corekit/pubsub"
	"github.com/AndreeJait/go-corekit/pubsub/kafka"
	"github.com/AndreeJait/go-corekit/pubsub/middleware"
	"github.com/AndreeJait/go-corekit/retry"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	eventsv1 "github.com/AndreeJait/go-hex-starter/api/events/v1"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/consumer"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/postgres"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/tracing"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
	"github.com/AndreeJait/go-hex-starter/internal/platform"
)

// Config is read from environment variables; see .env.example.
type Config struct {
	platform.Config `envPrefix:""`

	HealthAddr string `env:"HEALTH_ADDR" default:":8081"`
	// Attempts is how many times a message is tried before it goes to the
	// dead-letter topic (<topic>.dlq).
	Attempts       int           `env:"CONSUMER_ATTEMPTS" default:"5"`
	RelayInterval  time.Duration `env:"OUTBOX_RELAY_INTERVAL" default:"500ms"`
	IdempotencyTTL time.Duration `env:"IDEMPOTENCY_TTL" default:"168h"`
	Postgres       pg.Config     `envPrefix:"POSTGRES_"`
	Kafka          kafka.Config  `envPrefix:"KAFKA_"`
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("worker stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var cfg Config
	err := platform.Load(&cfg, map[string]string{
		"OTEL_SERVICE_NAME": "orders-worker",
		"KAFKA_GROUP":       "orders-worker",
	})
	if err != nil {
		return err
	}
	log, a, err := platform.Start(ctx, cfg.Config)
	if err != nil {
		return err
	}

	// Outbound adapters.
	pool, err := pg.Open(ctx, cfg.Postgres, pg.WithTracer(otelpgx.NewTracer()))
	if err != nil {
		return err
	}
	a.OnStop("postgres", func(context.Context) error { pool.Close(); return nil })
	txm := pg.NewTxManager(pool)
	kafkaPub, err := kafka.NewPublisher(cfg.Kafka)
	if err != nil {
		return err
	}
	a.OnStop("kafka", func(context.Context) error { kafkaPub.Close(); return nil })
	outboxStore := outboxpg.New(txm)
	// Events published while handling a message also go through the outbox.
	pub := events.NewPublisher(otelkit.Publisher(outbox.NewPublisher(outboxStore)))

	// Core.
	orders := service.NewOrders(postgres.NewOrders(txm), pub, txm)
	orders.SetTracer(tracing.New())

	// Inbound adapters. The first middleware is the outermost.
	handle := pubsub.Chain(consumer.ConfirmOrders(orders),
		otelkit.Consume(), // continues the trace saved by the API
		middleware.Log(log),
		middleware.DeadLetter(kafkaPub), // after the last attempt: to <topic>.dlq
		middleware.Retry(retry.Policy{
			MaxAttempts:  cfg.Attempts,
			InitialDelay: 200 * time.Millisecond,
			MaxDelay:     5 * time.Second,
			Multiplier:   2,
			Jitter:       0.2,
		}),
		middleware.Idempotent(idempg.New(pool), cfg.IdempotencyTTL), // a redelivered message runs once
		middleware.Recover(),
	)
	sub := kafka.NewSubscriber(cfg.Kafka, kafka.WithLogger(log))
	a.Add("consume "+eventsv1.TopicOrderCreated, app.ComponentFunc(func(ctx context.Context) error {
		return sub.Subscribe(ctx, eventsv1.TopicOrderCreated, handle)
	}))
	// The relay sends what the API saved in the outbox. Several workers may
	// run it; each message is taken by one. otelkit.OutboxStore traces each
	// batch and reports corekit.outbox.pending.
	a.Add("outbox-relay", outbox.NewRelay(otelkit.OutboxStore(outboxStore), kafkaPub,
		outbox.WithInterval(cfg.RelayInterval), outbox.WithLogger(log)))

	hc := health.New()
	hc.Add("postgres", pg.Check(pool))
	hc.Add("kafka", kafkaPub.Check())
	mux := http.NewServeMux()
	mux.Handle("GET /livez", hc.LiveHandler())
	mux.Handle("GET /readyz", hc.ReadyHandler())
	a.Add("health", httpx.NewServer(cfg.HealthAddr, mux))

	log.Info("worker starting", "topic", eventsv1.TopicOrderCreated)
	return a.Run(ctx)
}
