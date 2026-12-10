# Dependency injection

We wire dependencies **by hand** in `cmd/<app>/main.go`. No DI framework.

```go
func run(ctx context.Context) error {
    cfg := config.MustLoad()
    log := logger.New(cfg.Log)

    pool, err := pgxpool.New(ctx, cfg.DB.URL)
    if err != nil {
        return err
    }
    defer pool.Close()

    repo := postgres.NewUserRepository(pool)   // outbound adapter
    svc := service.NewUserService(repo)          // core
    handler := http.NewUserHandler(svc)          // inbound adapter

    return app.Run(ctx, log, httpServer(cfg, handler))
}
```

## Why not uber/fx or wire?

- A forgotten dependency is a **compile error** here. With fx it is a runtime error at startup.
- google/wire was archived in August 2025.
- The manual version was shorter in our test (50 vs 68 lines).

Details and numbers: [ADR 0001](../adr/0001-manual-di.md).
