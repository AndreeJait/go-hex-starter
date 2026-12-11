// Command migrate applies the SQL migrations in db/migrations, which are
// embedded in the binary.
//
//	migrate up | down | down-to <version> | status | version
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/AndreeJait/go-corekit/config"
	"github.com/AndreeJait/go-corekit/sql/migrate"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/db"
)

// Config is read from environment variables; see .env.example.
type Config struct {
	Postgres pg.Config `envPrefix:"POSTGRES_"`
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	var cfg Config
	if err := config.Load(&cfg); err != nil {
		return err
	}
	pool, err := pg.Open(ctx, cfg.Postgres)
	if err != nil {
		return err
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	m, err := migrate.New(sqlDB, migrate.Postgres, db.Migrations, migrate.WithDir("migrations"))
	if err != nil {
		return err
	}
	return m.Run(ctx, args, os.Stdout)
}
