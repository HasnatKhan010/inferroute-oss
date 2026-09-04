package middleware

import (
	"bytes"
	"context"
	"encoding/hex"
	"inferroute/internal/observability"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

const testInboundID = "client-request_01"

func TestRequestIDMiddlewareTrustAndValidation(t *testing.T) {
	t.Parallel()
	generated := "018f9e9d-1234-7abc-8def-0123456789ab"
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := RequestID(r.Context()); got == "" {
			t.Fatal("request ID missing from context")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	for _, tc := range []struct {
		name, inbound, want string
		trust               bool
	}{
		{name: "trusted_valid", inbound: testInboundID, want: testInboundID, trust: true},
		{name: "trusted_invalid", inbound: "bad space", want: generated, trust: true},
		{name: "trusted_undocumented_colon", inbound: "client:request-01", want: generated, trust: true},
		{name: "trusted_undocumented_dot", inbound: "client.request-01", want: generated, trust: true},
		{name: "untrusted_valid", inbound: testInboundID, want: generated, trust: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", nil)
			req.Header.Set(requestIDHeader, tc.inbound)
			recorder := httptest.NewRecorder()
			RequestIDMiddleware(tc.trust, func() string { return generated }, nil, next).ServeHTTP(recorder, req)
			if got := recorder.Header().Get(requestIDHeader); got != tc.want {
				t.Fatalf("response request ID = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUUIDv7InjectedSources(t *testing.T) {
	t.Parallel()
	entropy, err := hex.DecodeString("00112233445566778899")
	if err != nil {
		t.Fatal(err)
	}
	id := UUIDv7(func() time.Time { return time.UnixMilli(0x018f9e9d1234) }, bytes.NewReader(entropy))()
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("not UUIDv7: %q", id)
	}
	fallback := UUIDv7(func() time.Time { return time.UnixMilli(1) }, strings.NewReader(""))()
	if !regexp.MustCompile(`^[0-9a-f-]{36}$`).MatchString(fallback) {
		t.Fatalf("fallback is not UUID-shaped: %q", fallback)
	}
}

func TestRecoverMiddlewareRendersAndCountsPanic(t *testing.T) {
	t.Parallel()
	const testValue = "test"
	metrics, err := observability.NewMetrics(observability.BuildInfo{Version: testValue, Commit: testValue, GoVersion: testValue}, time.Unix(100, 0))
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("private-panic-canary") })
	handler := RequestIDMiddleware(true, func() string { return "018f9e9d-1234-7abc-8def-0123456789ab" }, logger,
		RecoverMiddleware(metrics, logger, mux))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError || recorder.Header().Get(requestIDHeader) == "" ||
		strings.Contains(recorder.Body.String(), "private-panic-canary") || strings.Contains(logs.String(), "private-panic-canary") ||
		!strings.Contains(logs.String(), "stack=") || !strings.Contains(logs.String(), "request_id=018f9e9d-1234-7abc-8def-0123456789ab") {
		t.Fatalf("panic response leaked or lacked correlation: status=%d headers=%v body=%s logs=%s", recorder.Code, recorder.Header(), recorder.Body.String(), logs.String())
	}
	metricsResponse := httptest.NewRecorder()
	metrics.ServeHTTP(metricsResponse, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil))
	if !strings.Contains(metricsResponse.Body.String(), `inferroute_panics_recovered_total{route="GET /panic"} 1`) {
		t.Fatalf("panic counter missing: %s", metricsResponse.Body.String())
	}
}
