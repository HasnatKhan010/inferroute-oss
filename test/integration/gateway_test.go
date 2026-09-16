package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPhase1Gateway(t *testing.T) {
	t.Parallel()
	const (
		chatPath = "/v1/chat/completions"
		jsonType = "application/json"
	)
	harness := NewHarness(t, nil)
	for _, test := range []struct {
		name, method, path, contentType, body, code string
		status                                      int
	}{
		{name: "health", method: http.MethodGet, path: "/health", status: http.StatusOK},
		{name: "ready", method: http.MethodGet, path: "/ready", status: http.StatusOK},
		{name: "models", method: http.MethodGet, path: "/v1/models", status: http.StatusOK},
		{name: "chat_no_provider", method: http.MethodPost, path: chatPath, contentType: jsonType, body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`, status: http.StatusServiceUnavailable, code: "no_provider_available"},
		{name: "chat_invalid", method: http.MethodPost, path: chatPath, contentType: jsonType, body: `{}`, status: http.StatusBadRequest, code: "missing_parameter"},
		{name: "wrong_content_type", method: http.MethodPost, path: chatPath, contentType: "text/plain", body: `{}`, status: http.StatusUnsupportedMediaType, code: "unsupported_media_type"},
		{name: "wrong_method", method: http.MethodDelete, path: "/health", status: http.StatusMethodNotAllowed, code: "method_not_allowed"},
		{name: "unknown_path", method: http.MethodGet, path: "/unknown", status: http.StatusNotFound, code: "not_found"},
		{name: "oversized", method: http.MethodPost, path: chatPath, contentType: jsonType, body: strings.Repeat("x", 257), status: http.StatusRequestEntityTooLarge, code: "payload_too_large"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request, err := http.NewRequestWithContext(context.Background(), test.method, harness.Server.URL+test.path, bytes.NewBufferString(test.body))
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Content-Type", test.contentType)
			response, err := harness.Client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			responseBody, err := io.ReadAll(response.Body)
			closeErr := response.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if closeErr != nil {
				t.Fatal(closeErr)
			}
			if response.StatusCode != test.status || response.Header.Get("X-Request-Id") == "" || response.Header.Get("X-Content-Type-Options") != "nosniff" || response.Header.Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("status=%d headers=%v body=%s", response.StatusCode, response.Header, responseBody)
			}
			if test.code != "" {
				var envelope struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}
				if err := json.Unmarshal(responseBody, &envelope); err != nil || envelope.Error.Code != test.code {
					t.Fatalf("error body=%s decode=%v", responseBody, err)
				}
			}
		})
	}
}
