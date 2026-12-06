// Package service contains the business logic of the order service.
package service

import "errors"

// Kind classifies a service error; handlers map it to an HTTP status.
type Kind int

// Error kinds.
const (
	KindInvalid     Kind = iota + 1 // 400
	KindForbidden                   // 403
	KindNotFound                    // 404
	KindConflict                    // 409
	KindUnavailable                 // 503
)

// Error is an expected failure whose message is safe to show to the client.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

// KindOf returns the kind of a service error; ok is false for unexpected errors.
func KindOf(err error) (Kind, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind, true
	}
	return 0, false
}

func invalid(msg string) error     { return &Error{Kind: KindInvalid, Message: msg} }
func forbidden(msg string) error   { return &Error{Kind: KindForbidden, Message: msg} }
func notFound(msg string) error    { return &Error{Kind: KindNotFound, Message: msg} }
func conflict(msg string) error    { return &Error{Kind: KindConflict, Message: msg} }
func unavailable(msg string) error { return &Error{Kind: KindUnavailable, Message: msg} }
