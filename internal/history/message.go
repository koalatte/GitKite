package history

import "fmt"

// Delay translation of formatted errors until display. Preserve the original
// error chain and keep user-supplied branch names and paths out of lookups.
type MessageError struct {
	error
	format string
	args   []any
}

func messageError(format string, args ...any) error {
	return &MessageError{fmt.Errorf(format, args...), format, args}
}

func (e *MessageError) Unwrap() error { return e.error }

func (e *MessageError) Translate(tr func(string) string) string {
	return fmt.Errorf(tr(e.format), e.args...).Error()
}
