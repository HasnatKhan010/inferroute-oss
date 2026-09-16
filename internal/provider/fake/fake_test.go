package fake

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProviderScript(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	reached := make(chan struct{})
	provider := New(
		Step{Status: http.StatusTooManyRequests, Header: http.Header{"Retry-After": []string{"2"}}, Body: []byte(`{"error":"busy"}`)},
		Step{Wait: release, Reached: reached, Body: []byte(`{"malformed"`)},
	)

	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/chat", bytes.NewBufferString(`{"input":"placeholder"}`))
	firstRequest.Header.Set("Authorization", "Bearer test-placeholder")
	provider.ServeHTTP(first, firstRequest)
	if first.Code != http.StatusTooManyRequests || first.Header().Get("Retry-After") != "2" || first.Body.String() != `{"error":"busy"}` {
		t.Fatalf("first response: status=%d headers=%v body=%s", first.Code, first.Header(), first.Body.String())
	}

	done := make(chan struct{})
	second := httptest.NewRecorder()
	go func() {
		provider.ServeHTTP(second, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/chat", nil))
		close(done)
	}()
	<-reached
	select {
	case <-done:
		t.Fatal("latency gate did not block the response")
	default:
	}
	close(release)
	<-done
	if second.Body.String() != `{"malformed"` {
		t.Fatalf("malformed response was changed: %q", second.Body.String())
	}

	requests := provider.Requests()
	requests[0].Body[0] = 'x'
	if len(requests) != 2 || provider.Requests()[0].Body[0] == 'x' {
		t.Fatalf("captured requests are missing or mutable: %#v", requests)
	}
}

func TestProviderAbortAndExhaustion(t *testing.T) {
	t.Parallel()
	provider := New(Step{Abort: true})
	func() {
		defer func() {
			recovered, ok := recover().(error)
			if !ok || !errors.Is(recovered, http.ErrAbortHandler) {
				t.Fatalf("abort panic = %v", recovered)
			}
		}()
		provider.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	}()
	recorder := httptest.NewRecorder()
	provider.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("exhausted status = %d", recorder.Code)
	}
}

func TestProviderStopsWhenRequestCanceled(t *testing.T) {
	t.Parallel()
	tests := map[string]Step{
		"before reaching upstream": {Reached: make(chan struct{})},
		"while waiting upstream":   {Wait: make(chan struct{})},
	}
	for name, step := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			recorder := httptest.NewRecorder()
			New(step).ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodPost, "/chat", nil))
			if recorder.Body.Len() != 0 {
				t.Fatalf("canceled response body = %q", recorder.Body.String())
			}
		})
	}
}
