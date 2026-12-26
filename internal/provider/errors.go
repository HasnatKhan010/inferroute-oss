package provider

import (
	"errors"
	"fmt"
	"time"
)

// Error is the normalized provider failure returned by adapters.
type Error struct {
	Kind       Kind
	Provider   string
	Model      string
	HTTPStatus int
	Code       string
	Message    string
	RetryAfter time.Duration
	Retryable  bool
	Cause      error
}

// Error returns a redacted, client-safe summary.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Provider == "" {
		return e.Kind.String()
	}
	return fmt.Sprintf("%s: %s", e.Provider, e.Kind)
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is reports equality by normalized kind.
func (e *Error) Is(target error) bool {
	var other *Error
	if !errors.As(target, &other) {
		return false
	}
	if e == nil || other == nil {
		return e == other
	}
	return e.Kind == other.Kind
}

// Kind classifies a provider failure for policy decisions.
type Kind uint8

const (
	KindUnknown Kind = iota
	KindAuth
	KindPermission
	KindInvalidRequest
	KindNotFound
	KindRateLimit
	KindQuotaExceeded
	KindContextLength
	KindContentFilter
	KindOverloaded
	KindUpstreamError
	KindTimeout
	KindNetwork
	KindMalformedResponse
	KindUnsupported
	KindCanceled
)

// AllKinds returns every defined provider kind in declaration order.
func AllKinds() []Kind {
	return []Kind{
		KindUnknown,
		KindAuth,
		KindPermission,
		KindInvalidRequest,
		KindNotFound,
		KindRateLimit,
		KindQuotaExceeded,
		KindContextLength,
		KindContentFilter,
		KindOverloaded,
		KindUpstreamError,
		KindTimeout,
		KindNetwork,
		KindMalformedResponse,
		KindUnsupported,
		KindCanceled,
	}
}

// String returns the stable policy name for the kind.
func (k Kind) String() string {
	switch k {
	case KindUnknown:
		return "unknown"
	case KindAuth:
		return "auth"
	case KindPermission:
		return "permission"
	case KindInvalidRequest:
		return "invalid_request"
	case KindNotFound:
		return "not_found"
	case KindRateLimit:
		return "rate_limit"
	case KindQuotaExceeded:
		return "quota_exceeded"
	case KindContextLength:
		return "context_length"
	case KindContentFilter:
		return "content_filter"
	case KindOverloaded:
		return "overloaded"
	case KindUpstreamError:
		return "upstream_error"
	case KindTimeout:
		return "timeout"
	case KindNetwork:
		return "network"
	case KindMalformedResponse:
		return "malformed_response"
	case KindUnsupported:
		return "unsupported"
	case KindCanceled:
		return "canceled"
	default:
		return "invalid"
	}
}
