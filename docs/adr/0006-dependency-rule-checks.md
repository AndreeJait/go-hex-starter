# 0006 — Dependency rule: depguard and an architecture test

**Status:** Accepted · **Date:** 2026-12-11

## Context

The core may import only the standard library and itself. golangci-lint's `depguard` checks this
well (lab H14: it reports the file, the import and our message). But its rule must name the module
path, and `gonew` does not rewrite `.golangci.yml`. In a new service, the rule would flag every
import of the core's own packages until someone edits it.

## Decision

Two checks, both in CI:

- `internal/core/arch_test.go`: a Go test that parses the core's imports and reads the module path
  from `go.mod`. It works in every copy, with no edit.
- `depguard`, kept for its message in the editor and in lint output. After gonew you change one
  path in `.golangci.yml` (in the Getting started steps).

## Evidence

Adding an import of an adapter and of `pgx` to `internal/core/service` made both checks fail. The
CI gonew check (`scripts/gonew-check.sh`) runs the tests of a renamed copy; the architecture test
passes there with no change.
