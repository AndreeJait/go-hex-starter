package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

func TestOrderTransitions(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	o, err := domain.NewOrder("o1", " cust ", 10, "IDR", now)
	if err != nil {
		t.Fatal(err)
	}
	if o.CustomerID != "cust" || o.Status != domain.StatusPending {
		t.Fatalf("got %+v", o)
	}
	later := now.Add(time.Second)
	if err := o.Confirm(later); err != nil {
		t.Fatal(err)
	}
	if o.Status != domain.StatusConfirmed || !o.UpdatedAt.Equal(later) {
		t.Fatalf("got %+v", o)
	}
	if err := o.Cancel(later); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("cancel confirmed: err = %v, want ErrConflict", err)
	}
	if o.Status != domain.StatusConfirmed {
		t.Fatal("a failed transition changed the status")
	}
}
