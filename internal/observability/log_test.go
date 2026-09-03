package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixedTime() time.Time { return time.Date(2026, 9, 3, 8, 0, 0, 0, time.UTC) }

func newTestLogger(t *testing.T, out io.Writer, level, format string) *Logger {
	t.Helper()
	cfg := config.Defaults()
	cfg.LogLevel, cfg.LogFormat = level, format
	logger, err := New(&cfg, out, fixedTime)
	if err != nil {
		t.Fatal(err)
	}
	return logger
}

func records(t *testing.T, output string) []map[string]any {
	t.Helper()
	var result []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("invalid log JSON: %v", err)
		}
		result = append(result, record)
	}
	return result
}

func TestRequestLoggingHTTPK05K06(t *testing.T) {
	t.Parallel()
	const requestID = "fixture-request-012"
	const canary = "canary-body-header-and-credential-never-log"
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			var output bytes.Buffer
			logger := newTestLogger(t, &output, "info", "json")
			finished := make(chan error, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ctx, completion, err := logger.StartRequest(r.Context(), requestID)
				if err != nil {
					finished <- err
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				requestLogger, ok := FromContext(ctx)
				if !ok {
					finished <- errors.New("missing context logger")
					return
				}
				body, err := io.ReadAll(r.Body)
				if err != nil {
					finished <- err
					return
				}
				requestLogger.WarnContext(ctx, canary,
					slog.Any("headers", r.Header), slog.String("body", string(body)),
					slog.Any("provider", config.NewSecret(canary)), slog.Any("error_message", errors.New(canary)))
				w.Header().Set("X-Request-Id", requestID)
				w.WriteHeader(status)
				if _, err := io.WriteString(w, "fixture response\n"); err != nil {
					finished <- err
					return
				}
				fields := RequestFields{Route: "/fixture", Status: status}
				if err := completion.Complete(ctx, fields); err != nil {
					finished <- err
					return
				}
				finished <- completion.Complete(ctx, fields)
			}))
			defer server.Close()
			req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+"/fixture", strings.NewReader(canary))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+canary)
			response, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, readErr := io.ReadAll(response.Body)
			closeErr := response.Body.Close()
			if readErr != nil || closeErr != nil || response.StatusCode != status ||
				response.Header.Get("X-Request-Id") != requestID || string(body) != "fixture response\n" {
				t.Fatalf("unexpected HTTP response: %s, read=%v close=%v", response.Status, readErr, closeErr)
			}
			if err := <-finished; err != nil {
				t.Fatal(err)
			}
			if strings.Contains(output.String(), canary) {
				t.Fatal("request content leaked into logs")
			}
			lines := records(t, output.String())
			completionCount := 0
			for _, line := range lines {
				if line["request_id"] != requestID || line["time"] != "2026-09-03T08:00:00Z" {
					t.Fatalf("missing correlation or injected time: %v", line)
				}
				if line["level"] == "INFO" {
					completionCount++
					if line["msg"] != "request completed" || line["status"] != float64(status) {
						t.Fatalf("invalid completion: %v", line)
					}
				}
			}
			if completionCount != 1 || len(lines) != 2 {
				t.Fatalf("got %d completions, %d lines", completionCount, len(lines))
			}
			t.Logf("observed %s; X-Request-Id=%s; body=%q; one INFO completion, no canary", response.Status, requestID, body)
		})
	}
}

func TestCompletionSchemaAndConcurrency(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	logger := newTestLogger(t, &output, "error", "json")
	ctx, completion, err := logger.StartRequest(context.Background(), "schema-request-012")
	if err != nil {
		t.Fatal(err)
	}
	fields := RequestFields{Route: "/v1/chat/completions", Status: 503, ErrorKind: "unavailable", ErrorCode: "no_provider_available"}
	var wait sync.WaitGroup
	for range 20 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := completion.Complete(ctx, fields); err != nil {
				t.Error(err)
			}
		}()
	}
	wait.Wait()
	lines := records(t, output.String())
	if len(lines) != 1 {
		t.Fatalf("completion emitted %d times", len(lines))
	}
	line := lines[0]
	wantKeys := strings.Fields("time level msg request_id trace_id route status api_key_id user_id model provider upstream_model strategy attempts outcome stream cache prompt_tokens completion_tokens usage_source cost_usd duration_ms gateway_overhead_ms client_ip_hash error_kind error_code error_message")
	if len(line) != len(wantKeys) {
		t.Fatalf("schema has %d keys, want %d: %v", len(line), len(wantKeys), line)
	}
	for _, key := range wantKeys {
		if _, ok := line[key]; !ok {
			t.Errorf("missing %s", key)
		}
	}
	for _, key := range []string{"prompt_tokens", "completion_tokens", "cost_usd", "gateway_overhead_ms"} {
		if line[key] != nil {
			t.Errorf("unknown %s must be null", key)
		}
	}
	if line["level"] != "INFO" || line["outcome"] != "no_provider" || line["error_message"] != "request failed" {
		t.Fatalf("invalid failure metadata: %v", line)
	}
}

func TestCompletionMeasurements(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		status  int
		outcome string
	}{{200, "success"}, {400, "client_error"}, {500, "internal_error"}} {
		var output bytes.Buffer
		cfg := config.Defaults()
		var ticks atomic.Int64
		logger, err := New(&cfg, &output, func() time.Time { return fixedTime().Add(time.Duration(ticks.Add(1)) * time.Second) })
		if err != nil {
			t.Fatal(err)
		}
		ctx, completion, err := logger.StartRequest(context.Background(), "measured-request-012")
		if err != nil {
			t.Fatal(err)
		}
		tokens, overhead, cost := int64(12), int64(3), 0.001
		err = completion.Complete(ctx, RequestFields{Status: tt.status, PromptTokens: &tokens, CompletionTokens: &tokens, GatewayOverheadMS: &overhead, CostUSD: &cost})
		if err != nil {
			t.Fatal(err)
		}
		line := records(t, output.String())[0]
		if line["duration_ms"] != float64(1000) || line["prompt_tokens"] != float64(12) || line["cost_usd"] != cost || line["outcome"] != tt.outcome {
			t.Fatalf("incorrect measurements: %v", line)
		}
	}
}

type failingWriter struct{ calls int }

func (w *failingWriter) Write([]byte) (int, error) {
	w.calls++
	return 0, errors.New("private-sink-path-canary")
}

func TestLoggerFailuresAndFiltering(t *testing.T) {
	t.Parallel()
	cfg := config.Defaults()
	for _, tc := range []struct {
		cfg *config.Config
		out io.Writer
		now func() time.Time
	}{{nil, io.Discard, fixedTime}, {&cfg, nil, fixedTime}, {&cfg, io.Discard, nil}} {
		if _, err := New(tc.cfg, tc.out, tc.now); err == nil {
			t.Fatal("missing dependency accepted")
		}
	}
	cfg.LogLevel = "invalid"
	if _, err := New(&cfg, io.Discard, fixedTime); err == nil {
		t.Fatal("invalid config accepted")
	}
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("unexpected global fallback logger")
	}
	var output bytes.Buffer
	logger := newTestLogger(t, &output, "warn", "text")
	logger.Slog().InfoContext(context.Background(), "gateway starting")
	if output.Len() != 0 {
		t.Fatal("ordinary info ignored the level threshold")
	}
	logger.Slog().WarnContext(context.Background(), "gateway stopping")
	if !strings.Contains(output.String(), "level=WARN") || !strings.Contains(output.String(), "gateway stopping") {
		t.Fatal("text format not applied")
	}
	if _, _, err := logger.StartRequest(context.Background(), ""); err == nil {
		t.Fatal("missing request ID accepted")
	}
	writer := &failingWriter{}
	logger = newTestLogger(t, writer, "info", "json")
	ctx, completion, err := logger.StartRequest(context.Background(), "failed-output-012")
	if err != nil {
		t.Fatal(err)
	}
	first := completion.Complete(ctx, RequestFields{Status: 200})
	second := completion.Complete(ctx, RequestFields{Status: 200})
	if first == nil || !errors.Is(second, first) || writer.calls != 1 || strings.Contains(first.Error(), "canary") {
		t.Fatal("output failure was lost, exposed or retried")
	}
}
