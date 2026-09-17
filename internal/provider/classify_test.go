package provider_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"inferroute/internal/apperr"
	"inferroute/internal/provider"
)

type timeoutError struct{}

func (timeoutError) Error() string   { return "timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestClassifyHTTPMatrix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		code   string
		msg    string
		want   provider.Kind
	}{
		{"bad request", http.StatusBadRequest, "", "", provider.KindInvalidRequest},
		{"auth", http.StatusUnauthorized, "", "", provider.KindAuth},
		{"permission", http.StatusForbidden, "", "", provider.KindPermission},
		{"not found", http.StatusNotFound, "", "", provider.KindNotFound},
		{"rate limit", http.StatusTooManyRequests, "", "", provider.KindRateLimit},
		{"quota hint", http.StatusTooManyRequests, "insufficient_quota", "", provider.KindQuotaExceeded},
		{"context hint", http.StatusBadRequest, "context_length_exceeded", "", provider.KindContextLength},
		{"content filter hint", http.StatusBadRequest, "content_filter", "", provider.KindContentFilter},
		{"overloaded hint", http.StatusInternalServerError, "", "model is overloaded", provider.KindOverloaded},
		{"service unavailable", http.StatusServiceUnavailable, "", "", provider.KindOverloaded},
		{"provider 529", 529, "", "", provider.KindOverloaded},
		{"upstream error", http.StatusInternalServerError, "", "", provider.KindUpstreamError},
		{"unknown", http.StatusTeapot, "", "", provider.KindUnknown},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ClassifyHTTP("provider_a", "model_a", tt.status, tt.code, tt.msg, time.Second)
			if got.Kind != tt.want {
				t.Fatalf("kind = %v, want %v", got.Kind, tt.want)
			}
			if got.Provider != "provider_a" || got.Model != "model_a" || got.HTTPStatus != tt.status {
				t.Fatalf("provider metadata not preserved: %#v", got)
			}
		})
	}
}

func TestClassifyTransportMatrix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want provider.Kind
	}{
		{"canceled", context.Canceled, provider.KindCanceled},
		{"deadline", context.DeadlineExceeded, provider.KindTimeout},
		{"net timeout", timeoutError{}, provider.KindTimeout},
		{"network", errors.New("connection reset"), provider.KindNetwork},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ClassifyTransport("provider_a", "model_a", tt.err)
			if got.Kind != tt.want {
				t.Fatalf("kind = %v, want %v", got.Kind, tt.want)
			}
			var netErr net.Error
			_ = errors.As(tt.err, &netErr)
			if !errors.Is(got, tt.err) {
				t.Fatalf("classified error does not wrap cause")
			}
		})
	}
}

func TestProviderKindClientMapping(t *testing.T) {
	t.Parallel()

	want := map[provider.Kind]apperr.Code{
		provider.KindUnknown:           apperr.CodeUpstream,
		provider.KindAuth:              apperr.CodeProviderConfiguration,
		provider.KindPermission:        apperr.CodeProviderConfiguration,
		provider.KindInvalidRequest:    apperr.CodeInvalidParameterValue,
		provider.KindNotFound:          apperr.CodeProviderConfiguration,
		provider.KindRateLimit:         apperr.CodeProviderRateLimited,
		provider.KindQuotaExceeded:     apperr.CodeProviderConfiguration,
		provider.KindContextLength:     apperr.CodeContextLengthExceeded,
		provider.KindContentFilter:     apperr.CodeContentFilter,
		provider.KindOverloaded:        apperr.CodeUpstream,
		provider.KindUpstreamError:     apperr.CodeUpstream,
		provider.KindTimeout:           apperr.CodeGatewayTimeout,
		provider.KindNetwork:           apperr.CodeUpstream,
		provider.KindMalformedResponse: apperr.CodeUpstreamInvalidResponse,
		provider.KindUnsupported:       apperr.CodeUnsupportedCapability,
		provider.KindCanceled:          apperr.CodeInternal,
	}
	for _, kind := range provider.AllKinds() {
		got := provider.ClientError(&provider.Error{Kind: kind, RetryAfter: time.Second})
		if got.Code != want[kind] {
			t.Fatalf("%s maps to %s, want %s", kind, got.Code, want[kind])
		}
	}
}

func TestRetryableAndBreakerPolicy(t *testing.T) {
	t.Parallel()

	for _, kind := range provider.AllKinds() {
		retryable := provider.Retryable(kind, time.Second)
		switch kind {
		case provider.KindNetwork, provider.KindUpstreamError, provider.KindRateLimit:
			if !retryable {
				t.Fatalf("%s should be retryable", kind)
			}
		default:
			if retryable {
				t.Fatalf("%s should not be retryable", kind)
			}
		}
	}
	if provider.Retryable(provider.KindRateLimit, 0) {
		t.Fatal("rate limit without Retry-After should not retry same provider")
	}
}
