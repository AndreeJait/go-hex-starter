package main

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"
	goredis "github.com/redis/go-redis/v9"

	"github.com/AndreeJait/go-corekit/app"
	"github.com/AndreeJait/go-corekit/httpx"
	"github.com/AndreeJait/go-corekit/ratelimit"
	limitredis "github.com/AndreeJait/go-corekit/ratelimit/redis"
	connectkit "github.com/AndreeJait/go-corekit/rpc/connect"
)

// rateLimit returns the limit for the JSON API and for the Connect API.
// Both count by client IP in the same Redis keys.
func rateLimit(cfg Config, a *app.App) (httpx.Middleware, connect.HandlerOption, error) {
	if cfg.RateLimitPerMinute == 0 {
		return func(next http.Handler) http.Handler { return next }, connect.WithInterceptors(), nil
	}
	limit := ratelimit.PerMinute(cfg.RateLimitPerMinute)
	if err := limit.Validate(); err != nil {
		return nil, nil, err
	}
	opts, err := goredis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, nil, err
	}
	// Requests go through when Redis is down, so do not make them wait for
	// it. That is also why Redis is not in /readyz.
	opts.DialTimeout, opts.ReadTimeout, opts.WriteTimeout = 100*time.Millisecond, 100*time.Millisecond, 100*time.Millisecond
	opts.DialerRetries = 1
	opts.MaxRetries = -1
	rdb := goredis.NewClient(opts)
	a.OnStop("redis", func(context.Context) error { return rdb.Close() })

	limiter := limitredis.New(rdb, limit)
	clientIP := httpx.ClientIP(cfg.TrustedProxies...)
	byIP := func(_ context.Context, h http.Header, peer connect.Peer) string {
		return clientIP(&http.Request{RemoteAddr: peer.Addr, Header: h})
	}
	return httpx.RateLimit(limiter, httpx.RateLimitBy(clientIP)),
		connect.WithInterceptors(connectkit.RateLimit(limiter, byIP)), nil
}
