# Swap net/http for Gin or Echo

The JSON API runs on the standard library router by default. To use Gin or Echo, you replace one
inbound adapter and a few lines of `cmd/api/main.go`. The core, the Connect API and the tests of
everything else do not change.

!!! success "Checked"
    Done on 2026-12-11 for both frameworks: the handler tests (same table as `httpapi`), the
    end-to-end test and lint all pass. Files changed: the adapter, its test, `cmd/api/main.go`,
    `go.mod`/`go.sum`. The list endpoint and the rate limit came later and were not run with
    Gin or Echo.

## Steps (Gin)

1. Add the go-corekit adapter, which sets Gin up to work with the shared middleware:

    ```sh
    go get github.com/AndreeJait/go-corekit/http/gin
    ```

2. Copy `internal/adapter/inbound/httpapi` to `internal/adapter/inbound/ginapi` and change the
   handlers to Gin's signature. Only the framework calls change:

    ```go
    func (h *Handler) Register(r gin.IRouter) {
        r.POST("/v1/orders", ginkit.Handle(h.create))
        r.GET("/v1/orders", ginkit.Handle(h.list))
        r.GET("/v1/orders/:id", ginkit.Handle(h.get))
        r.POST("/v1/orders/:id/cancel", ginkit.Handle(h.cancel))
    }

    func (h *Handler) get(c *gin.Context) error {
        o, err := h.orders.Get(c, c.Param("id"))
        if err != nil {
            return apierr.From(err) // same error mapping as before
        }
        c.JSON(http.StatusOK, toJSON(o))
        return nil
    }
    ```

3. In the test, build the router with `ginkit.New()` instead of `http.NewServeMux()`. The test
   table stays the same, so both adapters must give the same status codes and bodies.

4. In `cmd/api/main.go`, mount the Gin engine where the mux was:

    ```go
    gin.SetMode(gin.ReleaseMode)
    rest := ginkit.New()
    rest.Use(ginkit.Timeout(cfg.RequestTimeout))
    ginapi.NewHandler(orders, pages).Register(rest)
    mux.Handle("/v1/", limitHTTP(rest))
    ```

    Request id, access log, recovery and tracing stay on the outer `httpx.Chain`, so they work the
    same for Gin, Echo and Connect.

5. Delete `internal/adapter/inbound/httpapi` and run `go mod tidy`.

## Echo

The same steps with `github.com/AndreeJait/go-corekit/http/echo`:

```go
func (h *Handler) Register(e *echo.Echo) {
    e.POST("/v1/orders", h.create)
    e.GET("/v1/orders", h.list)
    e.GET("/v1/orders/:id", h.get)
    e.POST("/v1/orders/:id/cancel", h.cancel)
}
```

```go
rest := echokit.New() // sets echokit.ErrorHandler: errors become the same JSON body
rest.Use(echokit.Timeout(cfg.RequestTimeout))
echoapi.NewHandler(orders, pages).Register(rest)
mux.Handle("/v1/", limitHTTP(rest))
```

Echo handlers return the error; `echokit.ErrorHandler` writes it, so there is no `Handle` wrapper.

## Tracing after the swap

`otelkit.HTTPMiddleware` still wraps the engine, so every request keeps its span, trace id and
metrics. But Gin and Echo don't set `r.Pattern`, so spans are named after the method only (`GET`)
and `http_server_request_duration_seconds` has no `http_route` label: the
[dashboard](tracing-and-metrics.md) shows one line per method instead of one per route.
`otelkit.Route` has nothing to read with these routers.
