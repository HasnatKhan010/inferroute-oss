package provider_test

import (
	"context"
	"errors"
	"inferroute/internal/apperr"
	"inferroute/internal/provider"
	"net/http"
	"testing"
	"time"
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
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ClassifyHTTP("provider_a", "model_a", tt.status, tt.code, tt.msg, time.Second)
			if got.Kind != tt.want {
				t.Fatalf("kind = %v, want %v", got.Kind, tt.want)
			}
			if got.Provider != "provider_a" || got.Model != "model_a" || got.HTTPStatus != tt.status {
				t.Fatalf("provider metadata not preserved: %#v", got)
			}
			if got.Code != tt.code || got.Message != tt.msg || got.RetryAfter != time.Second {
				t.Fatalf("upstream metadata not preserved: %#v", got)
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
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := provider.ClassifyTransport("provider_a", "model_a", tt.err)
			if got.Kind != tt.want {
				t.Fatalf("kind = %v, want %v", got.Kind, tt.want)
			}
			if !errors.Is(got, tt.err) {
				t.Fatalf("classified error does not wrap cause")
			}
		})
	}
}

func TestClassifyMalformedResponse(t *testing.T) {
	t.Parallel()

	cause := errors.New("invalid JSON")
	got := provider.ClassifyMalformedResponse("provider_a", "model_a", cause)
	if got.Kind != provider.KindMalformedResponse || got.Retryable || !errors.Is(got, cause) {
		t.Fatalf("malformed response classification = %#v", got)
	}
}

func TestProviderFailurePolicyMatrix(t *testing.T) {
	t.Parallel()

	type policy struct {
		retryable bool
		fallback  bool
		breaker   bool
		code      apperr.Code
		status    int
	}
	want := map[provider.Kind]policy{
		provider.KindUnknown:           {false, true, true, apperr.CodeUpstream, http.StatusBadGateway},
		provider.KindAuth:              {false, true, true, apperr.CodeProviderConfiguration, http.StatusBadGateway},
		provider.KindPermission:        {false, true, true, apperr.CodeProviderConfiguration, http.StatusBadGateway},
		provider.KindInvalidRequest:    {false, false, false, apperr.CodeInvalidParameterValue, http.StatusBadRequest},
		provider.KindNotFound:          {false, true, true, apperr.CodeProviderConfiguration, http.StatusBadGateway},
		provider.KindRateLimit:         {true, true, true, apperr.CodeProviderRateLimited, http.StatusTooManyRequests},
		provider.KindQuotaExceeded:     {false, true, true, apperr.CodeProviderConfiguration, http.StatusBadGateway},
		provider.KindContextLength:     {false, false, false, apperr.CodeContextLengthExceeded, http.StatusBadRequest},
		provider.KindContentFilter:     {false, false, false, apperr.CodeContentFilter, http.StatusBadRequest},
		provider.KindOverloaded:        {false, true, true, apperr.CodeUpstream, http.StatusServiceUnavailable},
		provider.KindUpstreamError:     {true, true, true, apperr.CodeUpstream, http.StatusBadGateway},
		provider.KindTimeout:           {false, true, true, apperr.CodeGatewayTimeout, http.StatusGatewayTimeout},
		provider.KindNetwork:           {true, true, true, apperr.CodeUpstream, http.StatusBadGateway},
		provider.KindMalformedResponse: {false, true, true, apperr.CodeUpstreamInvalidResponse, http.StatusBadGateway},
		provider.KindUnsupported:       {false, true, false, apperr.CodeUnsupportedCapability, http.StatusBadRequest},
		provider.KindCanceled:          {false, false, false, "", 0},
	}
	if len(want) != len(provider.AllKinds()) {
		t.Fatalf("policy rows = %d, kinds = %d", len(want), len(provider.AllKinds()))
	}
	for _, kind := range provider.AllKinds() {
		t.Run(kind.String(), func(t *testing.T) {
			t.Parallel()

			policy := want[kind]
			if got := provider.Retryable(kind, time.Second); got != policy.retryable {
				t.Fatalf("retryable = %t, want %t", got, policy.retryable)
			}
			if got := provider.CanFallback(kind); got != policy.fallback {
				t.Fatalf("fallback = %t, want %t", got, policy.fallback)
			}
			if got := provider.CountsAgainstBreaker(kind); got != policy.breaker {
				t.Fatalf("breaker = %t, want %t", got, policy.breaker)
			}
			clientErr := provider.ClientError(&provider.Error{Kind: kind, RetryAfter: time.Second})
			if policy.code == "" {
				if clientErr != nil {
					t.Fatalf("client error = %#v, want no response", clientErr)
				}
				return
			}
			if clientErr == nil || clientErr.Code != policy.code || clientErr.HTTPStatus != policy.status {
				t.Fatalf("client error = %#v, want code %s status %d", clientErr, policy.code, policy.status)
			}
		})
	}
	if provider.Retryable(provider.KindRateLimit, 0) {
		t.Fatal("rate limit without Retry-After should not retry same provider")
	}
	if got := provider.ClientError(nil); got.Code != apperr.CodeUpstream {
		t.Fatalf("nil provider error maps to %s, want %s", got.Code, apperr.CodeUpstream)
	}
	invalidKind := provider.Kind(255)
	if provider.Retryable(invalidKind, time.Second) || provider.CanFallback(invalidKind) || provider.CountsAgainstBreaker(invalidKind) {
		t.Fatal("invalid kind unexpectedly permits policy action")
	}
	if got := provider.ClientError(&provider.Error{Kind: invalidKind}); got.Code != apperr.CodeUpstream {
		t.Fatalf("invalid kind maps to %s, want %s", got.Code, apperr.CodeUpstream)
	}
	if got := provider.ClassifyHTTP("provider_a", "model_a", http.StatusTeapot, "", "", 0); got.Kind != provider.KindUnknown {
		t.Fatalf("unclassifiable status maps to %s, want unknown", got.Kind)
	}
	if got := provider.ClassifyHTTP("provider_a", "model_a", 599, "", "", 0); got.Kind != provider.KindUpstreamError {
		t.Fatalf("unlisted 5xx maps to %s, want upstream_error", got.Kind)
	}
	if got := provider.ClassifyHTTP("provider_a", "model_a", http.StatusUnauthorized, "", "CAPACITY policy", 0); got.Kind != provider.KindAuth {
		t.Fatalf("irrelevant hint changed 401 mapping to %s", got.Kind)
	}
	if got := provider.ClassifyHTTP("provider_a", "model_a", 599, "", "CAPACITY exhausted", 0); got.Kind != provider.KindOverloaded {
		t.Fatalf("case-insensitive 5xx hint maps to %s, want overloaded", got.Kind)
	}
	if got := provider.ClassifyHTTP("provider_a", "model_a", http.StatusTeapot, "insufficient_quota", "", 0); got.Kind != provider.KindUnknown {
		t.Fatalf("irrelevant hint changed unknown status mapping to %s", got.Kind)
	}
	if got := provider.ClassifyTransport("provider_a", "model_a", nil); got.Kind != provider.KindNetwork {
		t.Fatalf("nil transport cause maps to %s, want network", got.Kind)
	}
}
