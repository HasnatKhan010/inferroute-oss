package observability

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsAreIsolatedAndProcessOnly(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"first-build", "second-build"} {
		handler, err := NewMetrics(BuildInfo{Version: version, Commit: "fixture", GoVersion: "fixture"}, time.Unix(100, 0))
		if err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/metrics", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("metrics status %d", recorder.Code)
		}
		body := recorder.Body.String()
		if !strings.Contains(body, `version="`+version+`"`) || !strings.Contains(body, "inferroute_start_time_seconds 100") {
			t.Fatal("build/start gauges missing")
		}
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "inferroute_") && !strings.HasPrefix(line, "inferroute_build_info") && !strings.HasPrefix(line, "inferroute_start_time_seconds") && !strings.HasPrefix(line, "inferroute_panics_recovered") {
				t.Fatalf("future-phase metric registered: %s", line)
			}
		}
	}
}

func TestReadinessCannotUndoDrain(t *testing.T) {
	t.Parallel()
	ready := &Readiness{}
	if ready.Ready() {
		t.Fatal("bootstrap is ready without initialization")
	}
	ready.MarkReady()
	if !ready.Ready() {
		t.Fatal("initialization did not set readiness")
	}
	ready.Drain()
	ready.MarkReady()
	if ready.Ready() {
		t.Fatal("readiness was resurrected during drain")
	}
}

func TestHTTPDiagnosticRedaction(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	logger := newTestLogger(t, &output, "debug", "json")
	ServerErrorLog(logger.Slog(), "public").Println("panic with private-diagnostic-canary")
	logger.Slog().WarnContext(context.Background(), "TLS termination not acknowledged")
	if strings.Contains(output.String(), "private-diagnostic-canary") || !strings.Contains(output.String(), "HTTP server error") || !strings.Contains(output.String(), "TLS termination not acknowledged") {
		t.Fatal("HTTP diagnostics leaked or lost their stable event")
	}
}
