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

// newError returns the documented default for code. Keeping catalogue lookup
// private forces callers through the semantic constructors below.
func newError(code Code) *Error {
	spec, ok := specifications[code]
	if !ok {
		spec = specifications[CodeInternal]
		code = CodeInternal
	}
	return &Error{Code: code, Type: spec.typeName, HTTPStatus: spec.status, Message: spec.message}
}

func withParam(err *Error, param string) *Error {
	err.Param = param
	return err
}

func withMessage(err *Error, message string) *Error {
	if message != "" {
		err.Message = message
	}
	return err
}

func withRetryAfter(err *Error, retryAfter time.Duration) *Error {
	err.RetryAfter = retryAfter
	return err
}

func InvalidJSON() *Error                  { return newError(CodeInvalidJSON) }
func UnknownParameter(param string) *Error { return withParam(newError(CodeUnknownParameter), param) }

func UnsupportedParameter(param string) *Error {
	return withParam(newError(CodeUnsupportedParameter), param)
}

func MissingParameter(param string) *Error { return withParam(newError(CodeMissingParameter), param) }

func MessagesEmpty() *Error           { return withParam(newError(CodeMessagesEmpty), "messages") }
func InvalidRole(param string) *Error { return withParam(newError(CodeInvalidRole), param) }
func InvalidMessageContent(param string) *Error {
	return withParam(newError(CodeInvalidMessageContent), param)
}

func InvalidToolDefinition(param string) *Error {
	return withParam(newError(CodeInvalidToolDefinition), param)
}

func InvalidResponseFormat(param string) *Error {
	return withParam(newError(CodeInvalidResponseFormat), param)
}

func StreamingNotEnabled() *Error    { return withParam(newError(CodeStreamingNotEnabled), "stream") }
func ContentFilter() *Error          { return newError(CodeContentFilter) }
func ConflictingCredentials() *Error { return newError(CodeConflictingCredentials) }
func InvalidModelFormat(param string) *Error {
	return withParam(newError(CodeInvalidModelFormat), param)
}
func InvalidAPIKey() *Error        { return newError(CodeInvalidAPIKey) }
func InsufficientScope() *Error    { return newError(CodeInsufficientScope) }
func ModelAccessDenied() *Error    { return newError(CodeModelAccessDenied) }
func AdminRequired() *Error        { return newError(CodeAdminRequired) }
func ModelNotFound() *Error        { return newError(CodeModelNotFound) }
func NotFound() *Error             { return newError(CodeNotFound) }
func MethodNotAllowed() *Error     { return newError(CodeMethodNotAllowed) }
func PayloadTooLarge() *Error      { return newError(CodePayloadTooLarge) }
func UnsupportedMediaType() *Error { return newError(CodeUnsupportedMediaType) }
func Internal(cause error) *Error  { err := newError(CodeInternal); err.Cause = cause; return err }
func Upstream(cause error) *Error  { err := newError(CodeUpstream); err.Cause = cause; return err }
func UpstreamUnavailable(cause error) *Error {
	err := newError(CodeUpstream)
	err.HTTPStatus = 503
	err.Cause = cause
	return err
}

func UpstreamInvalidResponse(cause error) *Error {
	err := newError(CodeUpstreamInvalidResponse)
	err.Cause = cause
	return err
}

func ProviderConfiguration(cause error) *Error {
	err := newError(CodeProviderConfiguration)
	err.Cause = cause
	return err
}

func GatewayTimeout(cause error) *Error {
	err := newError(CodeGatewayTimeout)
	err.Cause = cause
	return err
}

func TooManyItems(param, message string) *Error {
	return withMessage(withParam(newError(CodeTooManyItems), param), message)
}

func ContextLengthExceeded(message string) *Error {
	return withMessage(newError(CodeContextLengthExceeded), message)
}

func MaxTokensTooLarge(param, message string) *Error {
	return withMessage(withParam(newError(CodeMaxTokensTooLarge), param), message)
}

func UnsupportedCapability(param, message string) *Error {
	return withMessage(withParam(newError(CodeUnsupportedCapability), param), message)
}

func RateLimitExceeded(retryAfter time.Duration) *Error {
	return withRetryAfter(newError(CodeRateLimitExceeded), retryAfter)
}

func QuotaExceeded(retryAfter time.Duration) *Error {
	return withRetryAfter(newError(CodeQuotaExceeded), retryAfter)
}

func ProviderRateLimited(retryAfter time.Duration) *Error {
	return withRetryAfter(newError(CodeProviderRateLimited), retryAfter)
}

func NoProviderAvailable(retryAfter time.Duration) *Error {
	return withRetryAfter(newError(CodeNoProviderAvailable), retryAfter)
}

func ServiceUnavailable(retryAfter time.Duration) *Error {
	return withRetryAfter(newError(CodeServiceUnavailable), retryAfter)
}

// InvalidParam supplies the documented invalid_parameter_value code for a named field.
func InvalidParam(param, message string) *Error {
	err := newError(CodeInvalidParameterValue)
	err.Param = param
	if message != "" {
		err.Message = message
	}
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
