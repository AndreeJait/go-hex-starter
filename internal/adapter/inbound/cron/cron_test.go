package cron_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AndreeJait/go-corekit/scheduler"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/cron"
	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

func TestExpirePending(t *testing.T) {
	ctx := context.Background()
	clock := coretest.NewClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	repo := coretest.NewOrders()
	svc := service.NewOrders(repo, &coretest.Events{}, coretest.Tx{}, service.WithClock(clock.Now))
	o, err := svc.Create(ctx, service.CreateOrder{CustomerID: "c1", AmountCents: 1, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour)

	var buf bytes.Buffer
	job := cron.ExpirePending(svc, scheduler.Every(time.Minute), 30*time.Minute, 100, slog.New(slog.NewTextHandler(&buf, nil)))
	if job.Name == "" || job.Schedule == nil {
		t.Fatalf("job %+v: name and schedule are required", job)
	}
	if err := job.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, o.ID); got.Status != domain.StatusCancelled {
		t.Fatalf("status %s, want cancelled", got.Status)
	}
	if !strings.Contains(buf.String(), "count=1") {
		t.Fatalf("log %q, want count=1", buf.String())
	}

	repo.Err = context.DeadlineExceeded
	if err := job.Run(ctx); err == nil {
		t.Fatal("want the use case's error")
	}
}
