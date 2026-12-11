# Swap Postgres for MySQL

The core sees the database only through `OrderRepository` and `Transactor`. Swapping Postgres for
MySQL replaces the repository adapter, the SQL files and the wiring. The core and its tests do not
change, and the MySQL repository must pass the same contract suite (`coretest.RunOrderRepository`).

!!! success "Checked"
    Done on 2026-12-11: the repository contract suite, the outbox rollback tests and the
    end-to-end test pass on MySQL 8.4. Nothing in `internal/core` changed.

## What changes

| Part | Postgres | MySQL |
|---|---|---|
| Repository adapter | `internal/adapter/outbound/postgres` (pgx) | `internal/adapter/outbound/mysql` (database/sql) |
| Connection and transactions | `sql/postgres`: `Open`, `NewTxManager` | `sql/mysql`: `Open`; `sqldb.NewManager` |
| Outbox store | `outbox/postgres` | `outbox/mysql` |
| Worker idempotency store | `idempotency/postgres` | `idempotency/redis` (no MySQL store yet) |
| Migrations | `db/migrations` in Postgres SQL | the same files rewritten in MySQL SQL |
| Queries | `$1` placeholders | `?` placeholders |
| `sqlc.yaml` | `engine: postgresql`, `sql_package: pgx/v5` | `engine: mysql` |
| Query tracing | `otelpgx` spans | none (go-corekit has no MySQL tracer yet) |

## Steps

1. Add the adapters:

    ```sh
    go get github.com/AndreeJait/go-corekit/sql/mysql github.com/AndreeJait/go-corekit/outbox/mysql \
      github.com/AndreeJait/go-corekit/idempotency/redis
    ```

2. Rewrite `db/migrations` for MySQL (`DATETIME(6)` for times, `` `key` `` quoted in the outbox
   table; copy the outbox table from `outbox/mysql.Schema`). Change the placeholders in
   `db/queries/orders.sql` to `?`.

3. In `sqlc.yaml`, set `engine: mysql`, drop `sql_package` and the overrides, and point `out` to
   `internal/adapter/outbound/mysql/sqlcgen`. Run `make generate`.

4. Copy the repository to `internal/adapter/outbound/mysql`. Only three lines differ:

    ```go
    txm *sqldb.Manager                                       // was *pg.TxManager
    errors.AsType[*driver.MySQLError](err) ... Number == 1062 // was PgError Code "23505"
    errors.Is(err, sql.ErrNoRows)                             // was pgx.ErrNoRows
    ```

    Its test runs the same contract suite on a MySQL container.

5. In each `cmd/*/main.go`, open MySQL instead of Postgres:

    ```go
    MySQL mysqlkit.Config `envPrefix:"MYSQL_"` // was: Postgres pg.Config `envPrefix:"POSTGRES_"`
    ```

    ```go
    db, err := mysqlkit.Open(ctx, cfg.MySQL)
    if err != nil {
        return err
    }
    a.OnStop("mysql", func(context.Context) error { return db.Close() })
    txm := sqldb.NewManager(db)
    orders := service.NewOrders(mysql.NewOrders(txm), pub, txm)
    ```

    In `cmd/migrate`, use `migrate.MySQL`. In the worker, keep idempotency keys in Redis:
    `middleware.Idempotent(idemredis.New(rdb), ttl)`.

6. Local setup: a `mysql:8.4` service in `docker-compose.yml`, and
   `MYSQL_DSN=app:app@tcp(localhost:3306)/app` in `.env.example`.

!!! note "Slow starts"
    A cold MySQL container can take more than a minute to start. The tests wait up to 3 minutes.
