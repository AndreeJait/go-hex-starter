# 0001 — Manual dependency injection

**Status:** Accepted · **Date:** 2026-12-10

## Context

Options: manual wiring in `main.go`, uber/fx (runtime, reflection, lifecycle hooks), google/wire
(code generation, archived August 2025).

## Test

The same service (repository, service, HTTP handler, background worker) wired by hand and with fx.
Pass criteria were written before the test.

| Check | Manual | fx |
|---|---|---|
| Forgotten dependency | `go build` fails: `not enough arguments in call to service.NewUserService` | builds; fails at startup: `missing dependencies for function NewUserService`. With `fx.NopLogger` it exits 1 with **no message** |
| Wiring code | 50 lines | 68 lines |
| Graceful shutdown on SIGTERM | ✅ | ✅ |
| Extra modules / binary size | 1 / 8.94 MB | 5 / 10.33 MB (+15%) |

## Decision

Manual constructor wiring in `cmd/<app>/main.go`, plus a small lifecycle helper from go-corekit
(signal handling, errgroup, graceful shutdown).

## Limits

Tested with 6 components. If a service grows past about 30, look at this again.
