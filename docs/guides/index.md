# How-to guides

Short recipes. Each swap guide was done on a branch of the template and checked with the full test
suite, including the end-to-end test.

- [Generate code with hexgen](generate-code.md): a use case, a repository or a handler, with tests
- [Work with coding agents](agents.md): `AGENTS.md` and the skills in `.agents/skills`
- [Tracing and metrics](tracing-and-metrics.md): find a failing request's trace, read the metrics, keep new code traced
- [Validate, page and limit requests](protect-the-api.md): field errors, lists with cursors, rate limit, CORS
- [Debug a service](debugging.md): from a failing request to its logs and trace, live log level, pprof, Delve
- [Swap net/http for Gin or Echo](swap-http.md)
- [Swap Kafka for NATS JetStream](swap-broker.md)
- [Swap Postgres for MySQL](swap-database.md)

Adding a use case, an outbound adapter or an entry point, and writing tests, are covered by the
[generate code](generate-code.md) guide and the [agent skills](agents.md).
