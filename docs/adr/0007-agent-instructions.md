# 0007 — Instructions for coding agents: AGENTS.md and skills

**Status:** Accepted · **Date:** 2026-12-22

## Context

Coding agents now write much of the code in services like this one. Hypothesis H6: an `AGENTS.md`
plus skills (`SKILL.md`) make an agent add a feature that follows the layers. Pass criterion,
written before the test: with the skills, the dependency-rule checks and lint pass and tests are
added.

## Test

Two copies of the template at the same commit. `with`: `AGENTS.md` and `.agents/skills/`.
`without`: both removed, and every mention of them. Each got a fresh agent (Claude, same model)
with the same prompt: add payments (amount, currency, captured or refunded), a use case to refund
one (conflict if already refunded, not found if missing), `POST /v1/payments/{id}/refund`, store it
in Postgres, add tests; read the repository's own instructions first. The copies were then scored
by scripts on a clean clone, not by the agents' reports.

| Check | with | without |
|---|---|---|
| Build and `go vet` | ✅ | ✅ |
| Dependency rule (`arch_test.go`) | ✅ | ✅ |
| `make lint` (golangci-lint incl. depguard, buf) | ✅ 0 issues | ✅ 0 issues |
| `make generate` leaves no diff | ✅ | ✅ |
| `make test-short` / `make test` (Postgres contract suite) | ✅ / ✅ | ✅ / ✅ |
| Files in the right layer, made with `hexgen` | ✅ | ✅ |
| No input-port interface, domain errors, `apierr`, wired in `cmd/api` | ✅ | ✅ |
| Running API: refund 200, again 409, unknown 404 | ✅ | ✅ |
| `make e2e` | ✅ | not run |
| Refund in one `WithinTx` | ✅ | ❌ (single write, so no bug today) |
| Tests added (domain / use case / HTTP) | 4 / 6 / 5 | 2 / 5 / 4 |
| What the agent read first | `AGENTS.md`, all 5 skills | CONTRIBUTING, concepts, ADR 0002, the hexgen guide |

A second test, for go-corekit's `add-adapter-module` skill: an agent added a dummy `cache/dummy`
module. It split the change the way release-please needs (a `chore:` commit with only the
registration files, a `feat(cache/dummy):` commit with only the module folder), passed the shared
cache suite, and added a missing case to that suite when its first version showed a gap.

## Result

H6 is **true** as written: with the skills, every check passes and tests are added.

But the copy **without** the skills passed every check too. The agent found `hexgen` through the
docs (the guide uses payments as its example), and the architecture test and depguard leave little
room for a wrong layer. With the skills, the agent wrapped the use case in a transaction, checked a
cancelled context and wrote a few more tests, as the skills ask: small, real differences, from one
run of each.

## Decision

Keep `AGENTS.md` and the skills. They are short, most agents read `AGENTS.md` on their own, and
they make the rules explicit for agents and tools that do not read the docs first. The checks that
**enforce** the layers stay in CI (`arch_test.go`, depguard, `hexgen-check.sh`): they work whether
or not an agent reads anything.

## Limits

One run per copy, one model, one feature. A weaker model or a task with no `hexgen` example in the
docs may show a bigger difference.
