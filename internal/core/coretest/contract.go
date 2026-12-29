package coretest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

// RunOrderRepository checks that a repository behaves as
// service.OrderRepository documents. newRepo must return an empty
// repository for each call.
func RunOrderRepository(t *testing.T, newRepo func(t *testing.T) service.OrderRepository) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	order := func(t *testing.T, id string, created time.Time) domain.Order {
		t.Helper()
		o, err := domain.NewOrder(id, "cust-1", 1250, "USD", created)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}

	t.Run("CreateThenGet", func(t *testing.T) {
		repo := newRepo(t)
		want := order(t, "o1", base)
		if err := repo.Create(ctx, want); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "o1")
		if err != nil {
			t.Fatal(err)
		}
		if !equal(got, want) {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("GetMissingIsNotFound", func(t *testing.T) {
		_, err := newRepo(t).Get(ctx, "missing")
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("CreateDuplicateFails", func(t *testing.T) {
		repo := newRepo(t)
		if err := repo.Create(ctx, order(t, "o1", base)); err != nil {
			t.Fatal(err)
		}
		if err := repo.Create(ctx, order(t, "o1", base)); err == nil {
			t.Fatal("second Create with the same id succeeded")
		}
	})

	t.Run("UpdateStatus", func(t *testing.T) {
		repo := newRepo(t)
		o := order(t, "o1", base)
		if err := repo.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		if err := o.Confirm(base.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := repo.UpdateStatus(ctx, o, domain.StatusPending); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "o1")
		if err != nil {
			t.Fatal(err)
		}
		if !equal(got, o) {
			t.Fatalf("got %+v, want %+v", got, o)
		}
	})

	t.Run("UpdateStatusFromWrongStatusIsConflict", func(t *testing.T) {
		repo := newRepo(t)
		o := order(t, "o1", base)
		if err := repo.Create(ctx, o); err != nil {
			t.Fatal(err)
		}
		o.Status = domain.StatusCancelled
		err := repo.UpdateStatus(ctx, o, domain.StatusConfirmed)
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
		got, err := repo.Get(ctx, "o1")
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != domain.StatusPending {
			t.Fatalf("status = %s after a failed update, want pending", got.Status)
		}
	})

	t.Run("UpdateStatusMissingIsNotFound", func(t *testing.T) {
		err := newRepo(t).UpdateStatus(ctx, order(t, "missing", base), domain.StatusPending)
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("ListPendingBefore", func(t *testing.T) {
		repo := newRepo(t)
		for i, id := range []string{"o3", "o1", "o2", "o4"} {
			if err := repo.Create(ctx, order(t, id, base.Add(time.Duration(i)*time.Minute))); err != nil {
				t.Fatal(err)
			}
		}
		done := order(t, "o5", base.Add(-time.Hour))
		if err := repo.Create(ctx, done); err != nil {
			t.Fatal(err)
		}
		if err := done.Cancel(base); err != nil {
			t.Fatal(err)
		}
		if err := repo.UpdateStatus(ctx, done, domain.StatusPending); err != nil {
			t.Fatal(err)
		}

		// o3, o1, o2 are older than base+3m; o4 is not; o5 is not pending.
		list, err := repo.ListPendingBefore(ctx, base.Add(3*time.Minute), 2)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(list); !slices.Equal(got, []string{"o3", "o1"}) {
			t.Fatalf("ids = %v, want [o3 o1] (oldest first, limit 2)", got)
		}
		list, err = repo.ListPendingBefore(ctx, base.Add(3*time.Minute), 10)
		if err != nil {
			t.Fatal(err)
		}
		if got := ids(list); !slices.Equal(got, []string{"o3", "o1", "o2"}) {
			t.Fatalf("ids = %v, want [o3 o1 o2]", got)
		}
	})

	t.Run("ListInPages", func(t *testing.T) {
		repo := newRepo(t)
		if list, err := repo.List(ctx, service.OrderPosition{}, 10); err != nil || len(list) != 0 {
			t.Fatalf("empty repository: %v, %v", list, err)
		}
		// o2, o3 and o4 were created at the same time: the id decides.
		for id, minute := range map[string]int{"o1": 0, "o2": 1, "o3": 1, "o4": 1, "o5": 2} {
			if err := repo.Create(ctx, order(t, id, base.Add(time.Duration(minute)*time.Minute))); err != nil {
				t.Fatal(err)
			}
		}
		next := func(after service.OrderPosition) ([]string, service.OrderPosition) {
			t.Helper()
			list, err := repo.List(ctx, after, 2)
			if err != nil {
				t.Fatal(err)
			}
			if len(list) == 0 {
				return nil, after
			}
			last := list[len(list)-1]
			return ids(list), service.OrderPosition{CreatedAt: last.CreatedAt, ID: last.ID}
		}
		page1, pos := next(service.OrderPosition{})
		// An order added at the top meanwhile does not shift the next page.
		if err := repo.Create(ctx, order(t, "o6", base.Add(time.Hour))); err != nil {
			t.Fatal(err)
		}
		page2, pos := next(pos)
		page3, pos := next(pos)
		page4, _ := next(pos)
		if got := slices.Concat(page1, page2, page3); !slices.Equal(got, []string{"o5", "o4", "o3", "o2", "o1"}) || len(page4) != 0 {
			t.Fatalf("pages %v %v %v %v, want o5 to o1 once each", page1, page2, page3, page4)
		}
	})
}

func equal(a, b domain.Order) bool {
	return a.ID == b.ID && a.CustomerID == b.CustomerID && a.AmountCents == b.AmountCents &&
		a.Currency == b.Currency && a.Status == b.Status &&
		a.CreatedAt.Equal(b.CreatedAt) && a.UpdatedAt.Equal(b.UpdatedAt)
}

func ids(list []domain.Order) []string {
	out := make([]string, len(list))
	for i, o := range list {
		out[i] = o.ID
	}
	return out
}
