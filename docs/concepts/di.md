# Dependency injection

We wire dependencies **by hand** in `cmd/<app>/main.go`. No DI framework.

```go
// cmd/api/main.go, shortened
func run(ctx context.Context) error {
    var cfg Config
    if err := platform.Load(&cfg, defaults); err != nil {
        return err
    }
    log, a, err := platform.Start(ctx, cfg.Config) // logger, OpenTelemetry, app runner
    if err != nil {
        return err
    }

    // Outbound adapters.
    pool, err := pg.Open(ctx, cfg.Postgres)
    if err != nil {
        return err
    }
    txm := pg.NewTxManager(pool)
    pub := events.NewPublisher(outbox.NewPublisher(outboxpg.New(txm)))

    // Core.
    orders := service.NewOrders(postgres.NewOrders(txm), pub, txm)

    // Inbound adapters.
    mux := http.NewServeMux()
    pages := request.NewOrderPages(orders, []byte(cfg.CursorSecret))
    httpapi.NewHandler(orders, pages).Register(mux)
    a.Add("http", httpx.NewServer(cfg.Addr, mux))
    return a.Run(ctx) // until SIGTERM, then graceful shutdown
}
```

## Why not uber/fx or wire?

- A forgotten dependency is a **compile error** here. With fx it is a runtime error at startup.
- google/wire was archived in August 2025.
- The manual version was shorter in our test (50 vs 68 lines).

Details and numbers: [ADR 0001](../adr/0001-manual-di.md).
