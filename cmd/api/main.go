// Command api serves the order API as JSON over HTTP and as gRPC / Connect,
// on one port.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"connectrpc.com/connect"
	"connectrpc.com/otelconnect"
	"github.com/exaring/otelpgx"

	"github.com/AndreeJait/go-corekit/health"
	"github.com/AndreeJait/go-corekit/httpx"
	otelkit "github.com/AndreeJait/go-corekit/otel"
	"github.com/AndreeJait/go-corekit/outbox"
	outboxpg "github.com/AndreeJait/go-corekit/outbox/postgres"
	connectkit "github.com/AndreeJait/go-corekit/rpc/connect"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/api/gen/orders/v1/ordersv1connect"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/httpapi"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/rpc"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/postgres"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/tracing"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
	"github.com/AndreeJait/go-hex-starter/internal/platform"
)

// Config is read from environment variables; see .env.example.
type Config struct {
	platform.Config `envPrefix:""`

	Addr           string        `env:"HTTP_ADDR" default:":8080"`
	RequestTimeout time.Duration `env:"REQUEST_TIMEOUT" default:"10s"`
	Postgres       pg.Config     `envPrefix:"POSTGRES_"`
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var cfg Config
	if err := platform.Load(&cfg, map[string]string{"OTEL_SERVICE_NAME": "orders-api"}); err != nil {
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
	// Events go to the outbox table in the order's transaction; the worker's
	// relay sends them to the broker. otelkit.Publisher saves the trace
	// context with them, so the worker continues this request's trace.
	pub := events.NewPublisher(otelkit.Publisher(outbox.NewPublisher(outboxpg.New(txm))))

	// Core.
	orders := service.NewOrders(postgres.NewOrders(txm), pub, txm)
	orders.SetTracer(tracing.New())

	// Inbound adapters.
	hc := health.New()
	hc.Add("postgres", pg.Check(pool))

	mux := http.NewServeMux()
	mux.Handle("GET /livez", hc.LiveHandler())
	mux.Handle("GET /readyz", hc.ReadyHandler())

	rest := http.NewServeMux()
	httpapi.NewHandler(orders).Register(rest)
	// otelkit.Route around each mux: the middleware below copies the
	// request, which would hide the matched route from metrics and spans.
	mux.Handle("/v1/", httpx.Chain(otelkit.Route(rest), httpx.Timeout(cfg.RequestTimeout)))

	otelInt, err := otelconnect.NewInterceptor(otelconnect.WithTrustRemote())
	if err != nil {
		return fmt.Errorf("otelconnect: %w", err)
	}
	mux.Handle(rpc.NewServer(orders).Handler(
		connect.WithInterceptors(otelInt), // first: its span covers the rest
		connectkit.ServerOptions(log, cfg.RequestTimeout),
	))
	connectkit.MountHealthAndReflection(mux, hc, ordersv1connect.OrderServiceName)

	handler := httpx.Chain(otelkit.Route(mux),
		otelkit.HTTPMiddleware(),
		httpx.RequestID(),
		httpx.AccessLog(log),
		httpx.Recover(log),
	)
	a.Add("http", connectkit.NewServer(cfg.Addr, handler)) // HTTP/1.1 and h2c
	log.Info("api starting", "addr", cfg.Addr)
	return a.Run(ctx)
}
