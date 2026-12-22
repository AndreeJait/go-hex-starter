# Work with coding agents

The template has instructions for coding agents (Claude Code, Codex, Cursor, Copilot and others),
so they follow the layers and the dependency rule when they change your service.

| File | What it is |
|---|---|
| [`AGENTS.md`](https://github.com/AndreeJait/go-hex-starter/blob/master/AGENTS.md) | The rules in short: layout, dependency rule, ports, wiring, errors, commands, tests, commits. Most agents read it on their own. |
| [`.agents/skills/`](https://github.com/AndreeJait/go-hex-starter/tree/master/.agents/skills) | Step-by-step skills in the `SKILL.md` format. `AGENTS.md` tells the agent which one to read for a task. |

## Skills

| Skill | Use it to | Matching docs |
|---|---|---|
| `hexagonal-overview` | decide where code goes | [Hexagonal architecture](../concepts/hexagonal.md), [Project layout](../concepts/layout.md) |
| `add-usecase` | add a use case or a service | [Generate code](generate-code.md#2-service-and-use-cases) |
| `add-outbound-adapter` | add a port, its fake and contract, and an adapter | [Generate code](generate-code.md#1-repository), [Swap Postgres for MySQL](swap-database.md) |
| `add-entrypoint` | add an HTTP route, RPC, consumer or job | [Generate code](generate-code.md#3-handlers), [Dependency injection](../concepts/di.md) |
| `write-tests` | test each layer with fakes and contract suites | [ADR 0002](../adr/0002-no-input-ports.md) |

How much they help was tested: [ADR 0007](../adr/0007-agent-instructions.md).

Every skill starts from [`hexgen`](generate-code.md) and ends with the same checks as CI:
`go build`, `make test-short` (or `make test`), `make lint`. The dependency rule is also checked
by `internal/core/arch_test.go` and `depguard`, so a change that breaks it fails even if the agent
skips a step.

## Make them yours

Change `AGENTS.md` and the skills when your service grows its own rules. Keep them short: an agent
follows a short, exact rule better than a long explanation.
