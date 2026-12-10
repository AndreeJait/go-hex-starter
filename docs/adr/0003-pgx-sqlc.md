# 0003 — pgx + sqlc for SQL

**Status:** Accepted · **Date:** 2026-12-10

## Test

Same repository (create, get, list 50, create user + order in one transaction) with sqlc + pgx and
with GORM, on Postgres 17.

| Op | sqlc allocs / bytes | GORM allocs / bytes |
|---|---|---|
| Create | 13 / 732 B | 65 / 5.3 KiB |
| Get | 10 / 675 B | 77 / 5.3 KiB |
| List 50 | 163 / 18.2 KiB | 609 / 24.8 KiB |

Median latency was lower with sqlc in every comparison except one inside the noise (the database
dominates the time).

**Schema drift** (column renamed): `sqlc generate` fails with file and line. GORM builds fine and fails
at runtime.

## Decision

pgx + sqlc. The SQL migrations are sqlc's schema input.

## Condition

CI must run `sqlc generate` and fail if the generated code changed. Stale generated code fails at
runtime, the same as GORM.
