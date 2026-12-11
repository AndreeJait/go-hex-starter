package domain

import "errors"

// Domain errors. Wrap them with fmt.Errorf("%w: ...") to add details; inbound
// adapters use errors.Is to turn them into status codes. The text after the
// colon is safe to show to clients.
var (
	// ErrNotFound means the requested entity does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalid means the input breaks a business rule.
	ErrInvalid = errors.New("invalid input")
	// ErrConflict means the entity is in a state that does not allow the
	// change, or it was changed by someone else at the same time.
	ErrConflict = errors.New("conflict")
)
