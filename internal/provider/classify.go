package provider

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Classification is the normalized result of classifying an upstream failure.
type Classification struct {
	Kind         Kind
	Retryable    bool
	Unclassified bool
}

// ClassifyHTTP maps an upstream HTTP failure and optional provider hints to a normalized Error.
func ClassifyHTTP(providerName, model string, status int, code, message string, retryAfter time.Duration) *Error {
	kind, _ := classifyHTTP(status, code, message)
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
	if errors.Is(err, context.Canceled) {
		kind = KindCanceled
	} else if errors.Is(err, context.DeadlineExceeded) {
		kind = KindTimeout
	} else {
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

// ClassifyStatus returns the normalized kind and policy flags without constructing an Error.
func ClassifyStatus(status int, code, message string) Classification {
	kind, unclassified := classifyHTTP(status, code, message)
	return Classification{Kind: kind, Retryable: Retryable(kind, 0), Unclassified: unclassified}
}

func classifyHTTP(status int, code, message string) (Kind, bool) {
	hint := strings.ToLower(code + " " + message)
	switch {
	case containsAny(hint, "context", "maximum context", "too many tokens"):
		return KindContextLength, false
	case containsAny(hint, "content_filter", "content filter", "safety", "policy"):
		return KindContentFilter, false
	case containsAny(hint, "quota", "billing", "insufficient credit"):
		return KindQuotaExceeded, false
	case containsAny(hint, "overloaded", "capacity"):
		return KindOverloaded, false
	}
	switch status {
	case http.StatusBadRequest:
		return KindInvalidRequest, false
	case http.StatusUnauthorized:
		return KindAuth, false
	case http.StatusForbidden:
		return KindPermission, false
	case http.StatusNotFound:
		return KindNotFound, false
	case http.StatusTooManyRequests:
		return KindRateLimit, false
	case http.StatusServiceUnavailable:
		return KindOverloaded, false
	case 529:
		return KindOverloaded, false
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusGatewayTimeout:
		return KindUpstreamError, false
	default:
		if status >= 500 {
			return KindUpstreamError, false
		}
		return KindUnknown, true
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

// LimitReader returns a reader that reports KindMalformedResponse once limit bytes are exceeded.
func LimitReader(r io.Reader, limit int64) io.Reader {
	return io.LimitReader(r, limit+1)
}
