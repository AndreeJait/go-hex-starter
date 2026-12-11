package postgres_test

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/AndreeJait/go-corekit/outbox"
	outboxpg "github.com/AndreeJait/go-corekit/outbox/postgres"
	"github.com/AndreeJait/go-corekit/sql/migrate"
	pg "github.com/AndreeJait/go-corekit/sql/postgres"

	"github.com/AndreeJait/go-hex-starter/db"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/events"
	"github.com/AndreeJait/go-hex-starter/internal/adapter/outbound/postgres"
	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// pool is connected to a migrated test database, started once in TestMain.
var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		log.Print("-short: skipping integration tests (they need Docker)")
		os.Exit(0)
	}
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	c, err := tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.BasicWaitStrategies())
	defer func() { _ = testcontainers.TerminateContainer(c) }()
	if err != nil {
		log.Printf("start postgres: %v", err)
		return 1
	}
	url, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Print(err)
		return 1
	}
	pool, err = pg.Open(ctx, pg.Config{URL: url, MaxConns: 4})
	if err != nil {
		log.Print(err)
		return 1
	}
	defer pool.Close()
	if err := migrateUp(ctx); err != nil {
		log.Printf("migrate: %v", err)
		return 1
	}
	return m.Run()
}

func migrateUp(ctx context.Context) error {
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	mig, err := migrate.New(sqlDB, migrate.Postgres, db.Migrations, migrate.WithDir("migrations"))
	if err != nil {
		return err
	}
	return mig.Up(ctx)
}

func reset(t *testing.T) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), "TRUNCATE orders, outbox"); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOrderRepositoryContract(t *testing.T) {
	coretest.RunOrderRepository(t, func(t *testing.T) service.OrderRepository {
		reset(t)
		return postgres.NewOrders(pg.NewTxManager(pool))
	})
}

// The order and its OrderCreated event are committed together.
func TestCreateWritesOrderAndOutbox(t *testing.T) {
	reset(t)
	txm := pg.NewTxManager(pool)
	pub := events.NewPublisher(outbox.NewPublisher(outboxpg.New(txm)))
	svc := service.NewOrders(postgres.NewOrders(txm), pub, txm)

	o, err := svc.Create(t.Context(), service.CreateOrder{CustomerID: "c1", AmountCents: 500, Currency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	var key, topic string
	if err := pool.QueryRow(t.Context(), "SELECT key, topic FROM outbox").Scan(&key, &topic); err != nil {
		t.Fatal(err)
	}
	if key != o.ID || topic != "orders.v1.created" {
		t.Fatalf("outbox row key=%q topic=%q", key, topic)
	}
	got, err := svc.Get(t.Context(), o.ID)
	if err != nil || got != o {
		t.Fatalf("stored %+v, %v; want %+v", got, err, o)
	}
}

// If publishing fails, the order is rolled back.
func TestCreateRollsBackWhenPublishFails(t *testing.T) {
	reset(t)
	txm := pg.NewTxManager(pool)
	boom := errors.New("boom")
	svc := service.NewOrders(postgres.NewOrders(txm), &coretest.Events{Err: boom}, txm)

	if _, err := svc.Create(t.Context(), service.CreateOrder{CustomerID: "c1", AmountCents: 500, Currency: "EUR"}); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if n := count(t, "orders"); n != 0 {
		t.Fatalf("%d orders saved, want 0 after rollback", n)
	}
}
