# 0004 — connect-go for gRPC

**Status:** Accepted · **Date:** 2026-12-10

## Test

| Check | Result |
|---|---|
| grpc-go client → connect-go server: unary, server stream, bidi stream | ✅ |
| curl with JSON → same handler | ✅ |
| connect-go client (gRPC protocol) → grpc-go server | ✅ |
| Interceptor runs for grpc-go client calls | ✅ |
| `CodeNotFound` arrives as gRPC `NotFound` | ✅ |
| grpcurl: reflection list, call, health check | ✅ |

## Decision

connect-go. One `http.Handler` on the standard `net/http` server serves gRPC, gRPC-Web and HTTP/JSON.

## Not tested yet

TLS, L7 load balancers, streaming interceptors. Covered by the template's integration tests.
