// Package apperr defines the application errors shared by every module: a
// Kind that says what went wrong in transport-neutral terms, a stable Code
// ("<module>.<reason>") and a Message in Spanish that is safe to show to the
// user. Any other error is treated as internal.
package apperr

import "errors"

// Kind classifies an application error. The delivery layer maps it to a
// transport status (for example, an HTTP status code).
type Kind int

// The zero Kind is KindInternal, so an Error built without a Kind fails
// closed: it is handled as internal and its message is never shown.
const (
	// KindInternal is an unexpected failure. Its details are logged, never
	// shown to the user.
	KindInternal Kind = iota
	// KindInvalid means the input is malformed or breaks a business rule.
	KindInvalid
	// KindUnauthorized means the caller is not authenticated.
	KindUnauthorized
	// KindForbidden means the caller is authenticated but not allowed.
	KindForbidden
	// KindNotFound means the resource does not exist for the caller.
	KindNotFound
	// KindConflict means the request clashes with the current state (for
	// example, a duplicate).
	KindConflict
	// KindRateLimited means the caller must wait before trying again.
	KindRateLimited
)

// Error is an application error. Code and Message are meant for the client;
// Err, when set, is the underlying cause and is only for logs.
type Error struct {
	Kind Kind
	// Code is a stable identifier with the form "<module>.<reason>".
	Code string
	// Message is a user-facing text in Spanish.
	Message string
	// Err is the optional underlying cause.
	Err error
}

// Error returns the code, followed by the cause when there is one. It never
// includes Message, which is meant for the user.
func (e *Error) Error() string {
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

// Unwrap returns the underlying cause, if any.
func (e *Error) Unwrap() error {
	return e.Err
}

// Invalid returns a KindInvalid error.
func Invalid(code, msg string) *Error {
	return &Error{Kind: KindInvalid, Code: code, Message: msg}
}

// Unauthorized returns a KindUnauthorized error.
func Unauthorized(code, msg string) *Error {
	return &Error{Kind: KindUnauthorized, Code: code, Message: msg}
}

// Forbidden returns a KindForbidden error.
func Forbidden(code, msg string) *Error {
	return &Error{Kind: KindForbidden, Code: code, Message: msg}
}

// NotFound returns a KindNotFound error.
func NotFound(code, msg string) *Error {
	return &Error{Kind: KindNotFound, Code: code, Message: msg}
}

// Conflict returns a KindConflict error.
func Conflict(code, msg string) *Error {
	return &Error{Kind: KindConflict, Code: code, Message: msg}
}

// RateLimited returns a KindRateLimited error.
func RateLimited(code, msg string) *Error {
	return &Error{Kind: KindRateLimited, Code: code, Message: msg}
}

// KindOf returns the Kind of the first *Error in err's chain, or KindInternal
// when there is none (including when err is nil).
func KindOf(err error) Kind {
	if ae, ok := errors.AsType[*Error](err); ok {
		return ae.Kind
	}
	return KindInternal
}
