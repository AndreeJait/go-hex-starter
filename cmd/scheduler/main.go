// Command scheduler runs the scheduled jobs. Run as many instances as you
// like: a Redis lock makes each tick of a job run on one instance only.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/redis/go-redis/extra/redisotel/v9"
	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"

	"github.com/AndreeJait/go-corekit/health"
	"github.com/AndreeJait/go-corekit/httpx"
	otelkit "github.com/AndreeJait/go-corekit/otel"
	"github.com/AndreeJait/go-corekit/outbox"
	outboxpg "github.com/AndreeJait/go-corekit/outbox/postgres"
	"github.com/AndreeJait/go-corekit/scheduler"
	"github.com/AndreeJait/go-corekit/scheduler/memory"
	schedredis "github.com/AndreeJait/go-corekit/scheduler/redis"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/cron"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/postgres"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/tracing"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
	"github.com/AndreeJait/go-hex-starter/internal/platform"
)

// Config is read from environment variables; see .env.example.
type Config struct {
	platform.Config `envPrefix:""`

	HealthAddr string `env:"HEALTH_ADDR" default:":8082"`
	RedisURL   string `env:"REDIS_URL" required:"true"`
	// ExpireEvery is how often pending orders are checked, as a duration
	// ("1m") or a cron expression ("*/5 * * * *").
	ExpireEvery string        `env:"EXPIRE_EVERY" default:"1m"`
	ExpireAfter time.Duration `env:"EXPIRE_AFTER" default:"30m"`
	ExpireBatch int           `env:"EXPIRE_BATCH" default:"500"`
	Postgres    pg.Config     `envPrefix:"POSTGRES_"`
}

func main() {
	if err := run(context.Background()); err != nil {
		slog.Error("scheduler stopped", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	var cfg Config
	if err := platform.Load(&cfg, map[string]string{"OTEL_SERVICE_NAME": "orders-scheduler"}); err != nil {
		return err
	}
	log, a, err := platform.Start(ctx, cfg.Config)
	if err != nil {
		return err
	}
	every, err := schedule(cfg.ExpireEvery)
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
	redisOpts, err := goredis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	rdb := goredis.NewClient(redisOpts)
	a.OnStop("redis", func(context.Context) error { return rdb.Close() })
	// Redis commands become spans inside the job's span. ChildSpansOnly
	// drops the lock attempts made before a job starts, so each tick does
	// not start a one-span trace.
	if err := redisotel.InstrumentTracing(rdb, redisotel.WithTracerProvider(otelkit.ChildSpansOnly(otel.GetTracerProvider()))); err != nil {
		return err
	}
	pub := events.NewPublisher(otelkit.Publisher(outbox.NewPublisher(outboxpg.New(txm))))

	// Core.
	orders := service.NewOrders(postgres.NewOrders(txm), pub, txm)
	orders.SetTracer(tracing.New())

	// Inbound adapters.
	// otelkit.Job gives each run a span and corekit.job.duration;
	// otelkit.Locker counts the ticks another instance ran (outcome skipped).
	sched := memory.NewScheduler(memory.WithLocker(otelkit.Locker(schedredis.New(rdb))), memory.WithLogger(log))
	if err := sched.Add(otelkit.Job(cron.ExpirePending(orders, every, cfg.ExpireAfter, cfg.ExpireBatch, log))); err != nil {
		return err
	}
	a.Add("scheduler", sched)

	hc := health.New()
	hc.Add("postgres", pg.Check(pool))
	hc.Add("redis", func(ctx context.Context) error { return rdb.Ping(ctx).Err() })
	mux := http.NewServeMux()
	mux.Handle("GET /livez", hc.LiveHandler())
	mux.Handle("GET /readyz", hc.ReadyHandler())
	a.Add("health", httpx.NewServer(cfg.HealthAddr, mux))

	log.Info("scheduler starting", "expire_every", cfg.ExpireEvery)
	return a.Run(ctx)
}

// schedule reads a duration ("1m") or a cron expression ("*/5 * * * *").
func schedule(s string) (scheduler.Schedule, error) {
	if d, err := time.ParseDuration(s); err == nil {
		return scheduler.Every(d), nil
	}
	return scheduler.Cron(s)
}
