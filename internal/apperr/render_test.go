package apperr

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
	documented := documentedCatalogueCodes(t, string(document))
	implemented := make(map[Code]struct{}, len(AllCodes()))
	for _, code := range AllCodes() {
		implemented[code] = struct{}{}
	}
	if !reflect.DeepEqual(documented, implemented) {
		t.Fatalf("documented catalogue does not match implementation: documented=%v implemented=%v", documented, implemented)
	}
}

func documentedCatalogueCodes(t *testing.T, document string) map[Code]struct{} {
	t.Helper()
	start := strings.Index(document, "## 3. Catalogue")
	end := strings.Index(document, "### Non-standard, logged only")
	if start < 0 || end <= start {
		t.Fatal("documented catalogue boundaries are missing")
	}
	codeCell := regexp.MustCompile("^`([a-z][a-z0-9_]+)`$")
	types := map[string]bool{
		"invalid_request_error": true, "authentication_error": true, "permission_error": true,
		"not_found_error": true, "rate_limit_error": true, "api_error": true,
	}
	codes := make(map[Code]struct{})
	for _, line := range strings.Split(document[start:end], "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "|") {
			continue
		}
		for _, cell := range strings.Split(line, "|") {
			match := codeCell.FindStringSubmatch(strings.TrimSpace(cell))
			if len(match) == 2 && match[1] != "code" && match[1] != "type" && !types[match[1]] {
				codes[Code(match[1])] = struct{}{}
			}
		}
	}
	return codes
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
			Render(recorder, "018f9e9d-1234-7abc-8def-0123456789ab", newError(code))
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
			var got envelope
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode rendered body: %v", err)
			}
			wantEnvelope := envelope{Error: responseError{
				Message: want.Message, Type: want.Type, Code: code,
				RequestID: "018f9e9d-1234-7abc-8def-0123456789ab",
			}}
			if !reflect.DeepEqual(got, wantEnvelope) {
				t.Fatalf("body = %#v, want %#v", got, wantEnvelope)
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
	err := newError(CodeRateLimitExceeded)
	err.Cause = cause
	err.RetryAfter = 3 * time.Second
	if !errors.Is(err, cause) || !errors.Is(err, newError(CodeRateLimitExceeded)) {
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
