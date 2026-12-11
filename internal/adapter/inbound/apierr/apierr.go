// Package apierr turns domain errors into go-corekit errs errors, which the
// HTTP and Connect layers turn into status codes and safe messages.
package apierr

import (
	"errors"
	"strings"

	"github.com/AndreeJait/go-corekit/errs"

	"github.com/AndreeJait/go-hex-starter/internal/core/domain"
)

// From returns err with the errs kind of its domain error. Other errors are
// returned as they are and become 500 Internal, with no details shown.
func From(err error) error {
	if err == nil {
		return nil
	}
	for _, m := range []struct {
		target error
		kind   errs.Kind
	}{
		{domain.ErrNotFound, errs.NotFound},
		{domain.ErrInvalid, errs.Invalid},
		{domain.ErrConflict, errs.Conflict},
	} {
		if errors.Is(err, m.target) {
			return errs.Wrap(err, m.kind, message(err, m.target))
		}
	}
	return err
}

// message is the text after "<domain error>: ", which domain code writes for
// clients. Wrapping added by the service (like "save order: ") is dropped.
func message(err, target error) string {
	s := err.Error()
	if i := strings.Index(s, target.Error()+": "); i >= 0 {
		return s[i+len(target.Error())+2:]
	}
	return target.Error()
}
