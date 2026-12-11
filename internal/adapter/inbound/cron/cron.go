// Package cron is the scheduled-job inbound adapter: each job is a
// go-corekit scheduler.Job that calls a use case.
package cron

import (
	"context"
	"log/slog"
	"time"

	"github.com/AndreeJait/go-corekit/scheduler"

	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// ExpirePending returns a job that cancels pending orders older than maxAge,
// up to batch per run.
func ExpirePending(orders *service.Orders, every scheduler.Schedule, maxAge time.Duration, batch int, log *slog.Logger) scheduler.Job {
	return scheduler.Job{
		Name:     "expire-pending-orders",
		Schedule: every,
		Run: func(ctx context.Context) error {
			n, err := orders.ExpirePending(ctx, maxAge, batch)
			if err != nil {
				return err
			}
			log.InfoContext(ctx, "expired pending orders", "count", n)
			return nil
		},
	}
}
