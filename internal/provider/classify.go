package provider

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
)

// ClassifyHTTP maps an upstream HTTP failure and optional provider hints to a normalized Error.
func ClassifyHTTP(providerName, model string, status int, code, message string, retryAfter time.Duration) *Error {
	kind := classifyHTTP(status, code, message)
	return &Error{
		Kind:       kind,
		Provider:   providerName,
		Model:      model,
		HTTPStatus: status,
		Code:       code,
		Message:    message,
		RetryAfter: retryAfter,
		Retryable:  Retryable(kind, retryAfter),
	}
}

// ClassifyTransport maps a transport-level failure to a normalized Error.
func ClassifyTransport(providerName, model string, err error) *Error {
	kind := KindNetwork
	switch {
	case errors.Is(err, context.Canceled):
		kind = KindCanceled
	case errors.Is(err, context.DeadlineExceeded):
		kind = KindTimeout
	default:
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			kind = KindTimeout
		}
	}
	return &Error{
		Kind:      kind,
		Provider:  providerName,
		Model:     model,
		Retryable: Retryable(kind, 0),
		Cause:     err,
	}
}

// CanFallback reports whether another provider may be attempted after kind.
func CanFallback(kind Kind) bool {
	switch kind {
	case KindNetwork, KindTimeout, KindOverloaded, KindUpstreamError, KindRateLimit,
		KindQuotaExceeded, KindMalformedResponse, KindAuth, KindPermission, KindNotFound,
		KindUnsupported, KindUnknown:
		return true
	default:
		return false
	}
}

// ClassifyMalformedResponse maps an invalid upstream body to a normalized Error.
func ClassifyMalformedResponse(providerName, model string, err error) *Error {
	return &Error{
		Kind:      KindMalformedResponse,
		Provider:  providerName,
		Model:     model,
		Retryable: Retryable(KindMalformedResponse, 0),
		Cause:     err,
	}
}

// Retryable reports whether same-provider retry is allowed for kind.
func Retryable(kind Kind, retryAfter time.Duration) bool {
	switch kind {
	case KindNetwork, KindUpstreamError:
		return true
	case KindRateLimit:
		return retryAfter > 0
	default:
		return false
	}
}

// CountsAgainstBreaker reports whether kind contributes to provider breaker failure accounting.
func CountsAgainstBreaker(kind Kind) bool {
	switch kind {
	case KindNetwork, KindTimeout, KindOverloaded, KindUpstreamError, KindRateLimit,
		KindQuotaExceeded, KindMalformedResponse, KindAuth, KindPermission, KindNotFound, KindUnknown:
		return true
	default:
		return false
	}
}

func classifyHTTP(status int, code, message string) Kind {
	hint := strings.ToLower(code + " " + message)
	switch status {
	case http.StatusBadRequest:
		switch {
		case containsAny(hint, "context", "maximum context", "too many tokens"):
			return KindContextLength
		case containsAny(hint, "content_filter", "content filter", "safety", "policy"):
			return KindContentFilter
		case containsAny(hint, "quota", "billing", "insufficient credit"):
			return KindQuotaExceeded
		}
		return KindInvalidRequest
	case http.StatusUnauthorized:
		return KindAuth
	case http.StatusForbidden:
		return KindPermission
	case http.StatusNotFound:
		return KindNotFound
	case http.StatusTooManyRequests:
		if containsAny(hint, "quota", "billing", "insufficient credit") {
			return KindQuotaExceeded
		}
		return KindRateLimit
	case http.StatusServiceUnavailable, 529:
		return KindOverloaded
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
		if containsAny(hint, "overloaded", "capacity") {
			return KindOverloaded
		}
		return KindUpstreamError
	default:
		if status >= 500 {
			if containsAny(hint, "overloaded", "capacity") {
				return KindOverloaded
			}
			return KindUpstreamError
		}
		return KindUnknown
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
