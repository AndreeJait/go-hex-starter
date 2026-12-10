# 0002 — No input-port interfaces

**Status:** Accepted · **Date:** 2026-12-10

## Context

Many hexagonal examples add an interface in front of each service (a *driving* or *input* port) so
handlers can be tested with a mock service.

## Test

A service with 4 driven ports (repository, publisher, cache, clock). The HTTP handler written twice:
on the concrete service with in-memory fakes, and on a use-case interface with a mock.

| Check | Concrete service + fakes | Interface + mock |
|---|---|---|
| Covers 200 / 404 / 500 / 201 | ✅ | ✅ |
| Can check the event was published | ✅ | ❌ the mock replaces the service |
| Code only for this test | none (fakes are shared with service tests) | 4-line interface + 14-line mock |
| Test file size | 46 lines | 55 lines |

## Decision

Inbound adapters depend on the **concrete service**. Driven ports stay interfaces owned by the core,
with shared in-memory fakes.
