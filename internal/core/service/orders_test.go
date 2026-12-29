package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

type fixture struct {
	repo   *coretest.Orders
	events *coretest.Events
	clock  *coretest.Clock
	svc    *service.Orders
}

func newFixture() *fixture {
	f := &fixture{repo: coretest.NewOrders(), events: &coretest.Events{}, clock: coretest.NewClock(t0)}
	f.svc = service.NewOrders(f.repo, f.events, coretest.Tx{},
		service.WithClock(f.clock.Now), service.WithIDs(coretest.IDs()))
	return f
}

func (f *fixture) create(t *testing.T) domain.Order {
	t.Helper()
	o, err := f.svc.Create(context.Background(), service.CreateOrder{CustomerID: "cust-1", AmountCents: 1250, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestRepositoryFakeContract(t *testing.T) {
	coretest.RunOrderRepository(t, func(*testing.T) service.OrderRepository { return coretest.NewOrders() })
}

func TestCreate(t *testing.T) {
	f := newFixture()
	o := f.create(t)

	want := domain.Order{ID: "id-1", CustomerID: "cust-1", AmountCents: 1250, Currency: "USD",
		Status: domain.StatusPending, CreatedAt: t0, UpdatedAt: t0}
	if o != want {
		t.Fatalf("got %+v, want %+v", o, want)
	}
	if got, err := f.repo.Get(context.Background(), "id-1"); err != nil || got != want {
		t.Fatalf("stored %+v, %v", got, err)
	}
	if ev := f.events.Created(); len(ev) != 1 || ev[0] != want {
		t.Fatalf("events = %+v, want one OrderCreated for the order", ev)
	}
}

func TestCreateDefaultIDs(t *testing.T) {
	svc := service.NewOrders(coretest.NewOrders(), &coretest.Events{}, coretest.Tx{})
	in := service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "EUR"}
	a, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.ID) != 26 || a.ID == b.ID {
		t.Fatalf("ids %q and %q: want two different 26-character ids", a.ID, b.ID)
	}
	if a.CreatedAt.Location() != time.UTC {
		t.Fatalf("CreatedAt is in %v, want UTC", a.CreatedAt.Location())
	}
}

func TestCreateInvalid(t *testing.T) {
	cases := map[string]service.CreateOrder{
		"no customer":    {CustomerID: " ", AmountCents: 1, Currency: "USD"},
		"zero amount":    {CustomerID: "c", AmountCents: 0, Currency: "USD"},
		"lower currency": {CustomerID: "c", AmountCents: 1, Currency: "usd"},
		"long currency":  {CustomerID: "c", AmountCents: 1, Currency: "USDT"},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			_, err := f.svc.Create(context.Background(), in)
			if !errors.Is(err, domain.ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
			if len(f.events.Created()) != 0 {
				t.Fatal("an event was published for invalid input")
			}
		})
	}
}

func TestCreateFailures(t *testing.T) {
	boom := errors.New("boom")

	f := newFixture()
	f.repo.Err = boom
	if _, err := f.svc.Create(context.Background(), service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "USD"}); !errors.Is(err, boom) {
		t.Fatalf("repository failure: err = %v", err)
	}
	if len(f.events.Created()) != 0 {
		t.Fatal("event published although the order was not saved")
	}

	f = newFixture()
	f.events.Err = boom
	if _, err := f.svc.Create(context.Background(), service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "USD"}); !errors.Is(err, boom) {
		t.Fatalf("publisher failure: err = %v", err)
	}
}

func TestGet(t *testing.T) {
	f := newFixture()
	o := f.create(t)
	got, err := f.svc.Get(context.Background(), o.ID)
	if err != nil || got != o {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, id := range []string{"", "missing"} {
		if _, err := f.svc.Get(context.Background(), id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("Get(%q): err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestCancel(t *testing.T) {
	f := newFixture()
	o := f.create(t)
	f.clock.Advance(time.Minute)

	got, err := f.svc.Cancel(context.Background(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusCancelled || !got.UpdatedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("got %+v", got)
	}
	if _, err := f.svc.Cancel(context.Background(), o.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second cancel: err = %v, want ErrConflict", err)
	}
	if _, err := f.svc.Confirm(context.Background(), o.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("confirm cancelled: err = %v, want ErrConflict", err)
	}
	if _, err := f.svc.Cancel(context.Background(), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("cancel missing: err = %v, want ErrNotFound", err)
	}
}

func TestConfirmIsIdempotent(t *testing.T) {
	f := newFixture()
	o := f.create(t)
	first, err := f.svc.Confirm(context.Background(), o.ID)
	if err != nil || first.Status != domain.StatusConfirmed {
		t.Fatalf("first confirm: %+v, %v", first, err)
	}
	f.clock.Advance(time.Minute)
	again, err := f.svc.Confirm(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("second confirm: %v, want nil (redelivered event)", err)
	}
	if again != first {
		t.Fatalf("second confirm changed the order: %+v, want %+v", again, first)
	}
}

// racingRepo changes the order between Get and UpdateStatus, like a second
// instance would.
type racingRepo struct {
	*coretest.Orders
	race func()
}

func (r racingRepo) UpdateStatus(ctx context.Context, o domain.Order, from domain.Status) error {
	r.race()
	return r.Orders.UpdateStatus(ctx, o, from)
}

func TestConcurrentChangeIsConflict(t *testing.T) {
	ctx := context.Background()
	inner := coretest.NewOrders()
	plain := service.NewOrders(inner, &coretest.Events{}, coretest.Tx{}, service.WithIDs(coretest.IDs()))
	o, err := plain.Create(ctx, service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	once := false
	repo := racingRepo{inner, func() {
		if !once {
			once = true
			if _, err := plain.Confirm(ctx, o.ID); err != nil {
				t.Error(err)
			}
		}
	}}
	svc := service.NewOrders(repo, &coretest.Events{}, coretest.Tx{})

	got, err := svc.Cancel(ctx, o.ID)
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if got.Status != domain.StatusConfirmed {
		t.Fatalf("returned status %s, want the stored status confirmed", got.Status)
	}

	// Confirm racing with another Confirm is not an error.
	o2, err := plain.Create(ctx, service.CreateOrder{CustomerID: "c", AmountCents: 1, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	o = o2
	once = false
	got, err = svc.Confirm(ctx, o2.ID)
	if err != nil || got.Status != domain.StatusConfirmed {
		t.Fatalf("confirm racing with confirm: %+v, %v; want confirmed, nil", got, err)
	}
}

func TestExpirePending(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	old1, old2 := f.create(t), f.create(t)
	confirmed := f.create(t)
	if _, err := f.svc.Confirm(ctx, confirmed.ID); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(20 * time.Minute)
	fresh := f.create(t)
	f.clock.Advance(time.Minute)

	n, err := f.svc.ExpirePending(ctx, 15*time.Minute, 10)
	if err != nil || n != 2 {
		t.Fatalf("n, err = %d, %v; want 2, nil", n, err)
	}
	for id, want := range map[string]domain.Status{
		old1.ID: domain.StatusCancelled, old2.ID: domain.StatusCancelled,
		confirmed.ID: domain.StatusConfirmed, fresh.ID: domain.StatusPending,
	} {
		got, err := f.svc.Get(ctx, id)
		if err != nil || got.Status != want {
			t.Errorf("%s: %s, %v; want %s", id, got.Status, err, want)
		}
	}
	if n, err := f.svc.ExpirePending(ctx, 15*time.Minute, 10); n != 0 || err != nil {
		t.Fatalf("second run: %d, %v; want 0, nil", n, err)
	}
}

func TestExpirePendingSkipsRaces(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	o := f.create(t)
	f.clock.Advance(time.Hour)
	svc := service.NewOrders(racingRepo{f.repo, func() {
		if _, err := f.svc.Confirm(ctx, o.ID); err != nil {
			t.Error(err)
		}
	}}, f.events, coretest.Tx{}, service.WithClock(f.clock.Now))

	n, err := svc.ExpirePending(ctx, time.Minute, 10)
	if err != nil || n != 0 {
		t.Fatalf("n, err = %d, %v; want 0, nil (order confirmed meanwhile)", n, err)
	}
}

func TestExpirePendingErrors(t *testing.T) {
	boom := errors.New("boom")
	f := newFixture()
	f.create(t)
	f.clock.Advance(time.Hour)
	f.repo.Err = boom
	if _, err := f.svc.ExpirePending(context.Background(), time.Minute, 10); !errors.Is(err, boom) {
		t.Fatalf("list failure: err = %v", err)
	}

	f = newFixture()
	f.create(t)
	f.clock.Advance(time.Hour)
	svc := service.NewOrders(racingRepo{f.repo, func() { f.repo.Err = boom }}, f.events, coretest.Tx{},
		service.WithClock(f.clock.Now))
	if _, err := svc.ExpirePending(context.Background(), time.Minute, 10); !errors.Is(err, boom) {
		t.Fatalf("update failure: err = %v", err)
	}
}

func TestList(t *testing.T) {
	f := newFixture()
	f.create(t)
	f.clock.Advance(time.Minute)
	newest := f.create(t)

	list, err := f.svc.List(t.Context(), service.OrderPosition{}, 1)
	if err != nil || len(list) != 1 || list[0].ID != newest.ID {
		t.Fatalf("first: %+v, %v; want the newest order", list, err)
	}
	list, err = f.svc.List(t.Context(), service.OrderPosition{CreatedAt: newest.CreatedAt, ID: newest.ID}, 10)
	if err != nil || len(list) != 1 || list[0].ID != "id-1" {
		t.Fatalf("after the newest: %+v, %v", list, err)
	}
	if _, err := f.svc.List(t.Context(), service.OrderPosition{}, 0); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("limit 0: %v, want ErrInvalid", err)
	}
}
