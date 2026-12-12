// Package domain holds the business rules: entities and their validation. It depends on nothing else in the app.
package domain

import "fmt"

// Kind says what went wrong, so adapters can pick a status without the domain knowing about HTTP.
type Kind int

const (
	Invalid Kind = iota + 1
	Unauthorized
	Forbidden
	NotFound
	Conflict
	TooMany
	Unavailable
)

type Error struct {
	Kind Kind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func Errorf(kind Kind, format string, args ...any) error {
	return &Error{Kind: kind, Msg: fmt.Sprintf(format, args...)}
}
