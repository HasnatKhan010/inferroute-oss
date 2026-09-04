package apperr

import (
	"errors"
	"time"
)

// Error is the sole client-facing error type. Cause is retained for operators
// and errors.Is/As, but the renderer never serializes it.
type Error struct {
	Code       Code
	Type       Type
	HTTPStatus int
	Message    string
	Param      string
	Kind       string
	Cause      error
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Cause }

// Is compares stable error codes so callers can use errors.Is without exposing causes.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && e != nil && other != nil && e.Code != "" && e.Code == other.Code
}

// New returns the documented default for code. Unknown codes fail closed as internal_error.
func New(code Code) *Error {
	spec, ok := specifications[code]
	if !ok {
		spec = specifications[CodeInternal]
		code = CodeInternal
	}
	return &Error{Code: code, Type: spec.typeName, HTTPStatus: spec.status, Message: spec.message}
}

// InvalidParam supplies the documented invalid_parameter_value code for a named field.
func InvalidParam(param, message string) *Error {
	err := New(CodeInvalidParameterValue)
	err.Param = param
	if message != "" {
		err.Message = message
	}
	return err
}

// NotFound supplies the documented not_found code.
func NotFound() *Error { return New(CodeNotFound) }

// Internal wraps an unexpected failure without exposing it to clients.
func Internal(cause error) *Error {
	err := New(CodeInternal)
	err.Cause = cause
	return err
}

// As returns the canonical Error from err when one is present.
func As(err error) (*Error, bool) {
	var target *Error
	if !errors.As(err, &target) {
		return nil, false
	}
	return target, true
}
