package assessmentsvc

import "errors"

// UserError marks errors whose message is safe and meaningful to show to the
// student (validation failures, registration conflicts, timing rules). Anything
// else — database/driver internals — stays behind a generic message.
type UserError struct{ msg string }

func (e *UserError) Error() string { return e.msg }

func NewUserError(msg string) error { return &UserError{msg: msg} }

func IsUserError(err error) bool {
	var ue *UserError
	return errors.As(err, &ue)
}
