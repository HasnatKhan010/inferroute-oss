package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type countingBody struct {
	reader *bytes.Reader
	read   int
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += n
	return n, err
}

func (*countingBody) Close() error { return nil }

func TestBodyLimitStopsReadingAtBoundary(t *testing.T) {
	t.Parallel()
	body := &countingBody{reader: bytes.NewReader(bytes.Repeat([]byte("x"), 1<<20))}
	var readErr error
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/chat/completions", nil)
	req.Body = body
	BodyLimit(8, next).ServeHTTP(httptest.NewRecorder(), req)
	var tooLarge *http.MaxBytesError
	if !errors.As(readErr, &tooLarge) || body.read != 9 {
		t.Fatalf("read error=%v bytes=%d, want MaxBytesError after 9 bytes", readErr, body.read)
	}
}

func TestTimeoutAddsAndCancelsDeadline(t *testing.T) {
	t.Parallel()
	var done <-chan struct{}
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		done = r.Context().Done()
		if _, ok := r.Context().Deadline(); !ok {
			t.Fatal("request context has no deadline")
		}
	})
	Timeout(time.Minute, next).ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil))
	select {
	case <-done:
	default:
		t.Fatal("request context was not canceled after handler returned")
	}
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, wantHSTS string
		tls            bool
	}{
		{name: "without_tls_acknowledgement"},
		{name: "with_tls_acknowledgement", tls: true, wantHSTS: hstsValue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			recorder := httptest.NewRecorder()
			SecurityHeaders(tc.tls, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil))
			header := recorder.Header()
			if header.Get("X-Content-Type-Options") != "nosniff" || header.Get("X-Frame-Options") != "DENY" ||
				header.Get("Referrer-Policy") != "no-referrer" || header.Get("Cache-Control") != "no-store" ||
				header.Get("Content-Security-Policy") != cspValue || header.Get("Strict-Transport-Security") != tc.wantHSTS {
				t.Fatalf("security headers = %v", header)
			}
		})
	}
}

func TestCORS(t *testing.T) {
	t.Parallel()
	const appOrigin = "https://app.example"
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) })
	for _, tc := range []struct {
		name, method, origin, requestMethod string
		allowed                             []string
		wantStatus                          int
		wantOrigin, wantVary                string
	}{
		{name: "disabled", method: http.MethodGet, origin: appOrigin, wantStatus: http.StatusAccepted},
		{name: "allowed", method: http.MethodGet, origin: appOrigin, allowed: []string{appOrigin}, wantStatus: http.StatusAccepted, wantOrigin: appOrigin, wantVary: "Origin"},
		{name: "disallowed", method: http.MethodGet, origin: "https://other.example", allowed: []string{appOrigin}, wantStatus: http.StatusAccepted},
		{name: "preflight", method: http.MethodOptions, origin: appOrigin, requestMethod: http.MethodPost, allowed: []string{appOrigin}, wantStatus: http.StatusNoContent, wantOrigin: appOrigin, wantVary: "Origin"},
		{name: "development_wildcard", method: http.MethodGet, origin: "https://any.example", allowed: []string{"*"}, wantStatus: http.StatusAccepted, wantOrigin: "*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequestWithContext(context.Background(), tc.method, "/v1/models", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Access-Control-Request-Method", tc.requestMethod)
			recorder := httptest.NewRecorder()
			CORS(tc.allowed, next).ServeHTTP(recorder, req)
			if recorder.Code != tc.wantStatus || recorder.Header().Get("Access-Control-Allow-Origin") != tc.wantOrigin ||
				recorder.Header().Get("Vary") != tc.wantVary || recorder.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Fatalf("status=%d headers=%v", recorder.Code, recorder.Header())
			}
			if tc.wantOrigin != "" && (recorder.Header().Get("Access-Control-Allow-Methods") != corsMethods ||
				recorder.Header().Get("Access-Control-Allow-Headers") != corsHeaders || recorder.Header().Get("Access-Control-Expose-Headers") != corsExposed) {
				t.Fatalf("incomplete CORS headers: %v", recorder.Header())
			}
		})
	}
}
