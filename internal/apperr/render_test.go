package apperr

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type goldenError struct {
	Status  int    `json:"status"`
	Type    Type   `json:"type"`
	Message string `json:"message"`
}

func TestAllCodesAreDocumented(t *testing.T) {
	t.Parallel()
	document, err := os.ReadFile(filepath.Join("..", "..", "docs", "api", "errors.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range AllCodes() {
		if !strings.Contains(string(document), "`"+string(code)+"`") {
			t.Errorf("emitted code %q is absent from docs/api/errors.md", code)
		}
	}
}

func TestRenderCatalogue(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("..", "api", "testdata", "golden", "errors", "catalogue.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden map[Code]goldenError
	if err := json.Unmarshal(fixture, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden) != len(AllCodes()) {
		t.Fatalf("golden codes = %d, want %d", len(golden), len(AllCodes()))
	}
	for _, code := range AllCodes() {
		t.Run(string(code), func(t *testing.T) {
			t.Parallel()
			recorder := httptest.NewRecorder()
			Render(recorder, "018f9e9d-1234-7abc-8def-0123456789ab", New(code))
			want, ok := golden[code]
			if !ok {
				t.Fatalf("missing golden response for %q", code)
			}
			if recorder.Code != want.Status {
				t.Fatalf("status = %d, want %d", recorder.Code, want.Status)
			}
			if got := recorder.Header().Get("X-Request-Id"); got != "018f9e9d-1234-7abc-8def-0123456789ab" {
				t.Fatalf("request id = %q", got)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("content type = %q", got)
			}
			if !strings.Contains(recorder.Body.String(), `"code":"`+string(code)+`"`) {
				t.Fatalf("body does not contain code: %s", recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), `"type":"`+string(want.Type)+`"`) ||
				!strings.Contains(recorder.Body.String(), `"message":"`+want.Message+`"`) {
				t.Fatalf("body does not match golden response: %s", recorder.Body.String())
			}
		})
	}
}

func TestRenderDoesNotLeakCauseAndFailsClosed(t *testing.T) {
	t.Parallel()
	const canary = "private-upstream-canary"
	recorder := httptest.NewRecorder()
	Render(recorder, "request-id", &Error{Code: "not_documented", Cause: errors.New(canary)})
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), canary) ||
		!strings.Contains(recorder.Body.String(), `"code":"internal_error"`) {
		t.Fatalf("unsafe fallback response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestErrorSupportsIsAsAndRetryAfter(t *testing.T) {
	t.Parallel()
	cause := errors.New("private cause")
	err := New(CodeRateLimitExceeded)
	err.Cause = cause
	err.RetryAfter = 3 * time.Second
	if !errors.Is(err, cause) || !errors.Is(err, New(CodeRateLimitExceeded)) {
		t.Fatal("errors.Is did not preserve cause and stable code")
	}
	wrapped := errors.Join(errors.New("context"), err)
	canonical, ok := As(wrapped)
	if !ok || canonical != err {
		t.Fatal("errors.As did not recover canonical error")
	}
	recorder := httptest.NewRecorder()
	Render(recorder, "request-id", err)
	if got := recorder.Header().Get("Retry-After"); got != "3" {
		t.Fatalf("retry after = %q", got)
	}
}
