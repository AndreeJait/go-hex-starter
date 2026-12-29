// Command api serves the order API as JSON over HTTP and as gRPC / Connect,
// on one port.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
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
	"github.com/AndreeJait/go-corekit/page"
	connectkit "github.com/AndreeJait/go-corekit/rpc/connect"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/api/gen/orders/v1/ordersv1connect"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/httpapi"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/request"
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

	// CursorSecret signs list cursors: at least 16 characters, the same in
	// every instance.
	CursorSecret string `env:"CURSOR_SECRET" required:"true"`
	// RateLimitPerMinute is per client IP, for all instances and both APIs
	// together. 0 turns it off.
	RateLimitPerMinute int    `env:"RATE_LIMIT_PER_MINUTE" default:"600"`
	RedisURL           string `env:"REDIS_URL" required:"true"`
	// TrustedProxies are the networks of your load balancers, like
	// "10.0.0.0/8". Without them, all clients behind one share a limit.
	TrustedProxies []netip.Prefix `env:"TRUSTED_PROXIES"`
	// CORSOrigins are the web origins that may call the API from a browser.
	CORSOrigins []string `env:"CORS_ALLOWED_ORIGINS"`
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
	if len(cfg.CursorSecret) < page.MinSecret {
		return fmt.Errorf("CURSOR_SECRET: want at least %d characters", page.MinSecret)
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

	// Rate limit.
	limitHTTP, limitRPC, err := rateLimit(cfg, a)
	if err != nil {
		return err
	}

	// Core.
	orders := service.NewOrders(postgres.NewOrders(txm), pub, txm)
	orders.SetTracer(tracing.New())

	// Inbound adapters.
	pages := request.NewOrderPages(orders, []byte(cfg.CursorSecret))
	hc := health.New()
	hc.Add("postgres", pg.Check(pool))

	mux := http.NewServeMux()
	mux.Handle("GET /livez", hc.LiveHandler())
	mux.Handle("GET /readyz", hc.ReadyHandler())

	rest := http.NewServeMux()
	httpapi.NewHandler(orders, pages).Register(rest)
	// otelkit.Route around each mux: the middleware below copies the
	// request, which would hide the matched route from metrics and spans.
	mux.Handle("/v1/", httpx.Chain(otelkit.Route(rest), limitHTTP, httpx.Timeout(cfg.RequestTimeout)))

	otelInt, err := otelconnect.NewInterceptor(otelconnect.WithTrustRemote())
	if err != nil {
		return fmt.Errorf("otelconnect: %w", err)
	}
	mux.Handle(rpc.NewServer(orders, pages).Handler(
		connect.WithInterceptors(otelInt), // first: its span covers the rest
		connectkit.ServerOptions(log, cfg.RequestTimeout),
		limitRPC,
	))
	connectkit.MountHealthAndReflection(mux, hc, ordersv1connect.OrderServiceName)

	outer := []httpx.Middleware{
		otelkit.HTTPMiddleware(),
		httpx.RequestID(),
		httpx.AccessLog(log),
		httpx.Recover(log),
		httpx.SecureHeaders(),
	}
	if len(cfg.CORSOrigins) > 0 {
		outer = append(outer, httpx.CORS(httpx.CORSConfig{AllowedOrigins: cfg.CORSOrigins}))
	}
	handler := httpx.Chain(otelkit.Route(mux), outer...)
	a.Add("http", connectkit.NewServer(cfg.Addr, handler)) // HTTP/1.1 and h2c
	log.Info("api starting", "addr", cfg.Addr)
	return a.Run(ctx)
}
