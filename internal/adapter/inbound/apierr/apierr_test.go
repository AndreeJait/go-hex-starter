package apierr_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/AndreeJait/go-corekit/errs"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/apierr"
	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

func TestFrom(t *testing.T) {
	cases := []struct {
		err  error
		kind errs.Kind
		msg  string
	}{
		{fmt.Errorf("%w: order o1", domain.ErrNotFound), errs.NotFound, "order o1"},
		{fmt.Errorf("save: %w: amount too low", domain.ErrInvalid), errs.Invalid, "amount too low"},
		{domain.ErrConflict, errs.Conflict, "conflict"},
		{errors.New("db down"), errs.Internal, ""},
	}
	for _, c := range cases {
		got := apierr.From(c.err)
		if !errors.Is(got, c.err) {
			t.Errorf("%v: cause lost", c.err)
		}
		if k := errs.KindOf(got); k != c.kind {
			t.Errorf("%v: kind %v, want %v", c.err, k, c.kind)
		}
		if c.msg != "" && errs.Message(got) != c.msg {
			t.Errorf("%v: message %q, want %q", c.err, errs.Message(got), c.msg)
		}
	}
	if apierr.From(nil) != nil {
		t.Error("From(nil) != nil")
	}
}
