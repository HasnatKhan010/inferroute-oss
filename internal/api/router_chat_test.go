package api

import (
	"bytes"
	"context"
	"encoding/json"
	"inferroute/internal/api/middleware"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

const jsonMediaType = "application/json"

func TestChatCompletionsSkeleton(t *testing.T) {
	t.Parallel()
	const requestID = "018f9e9d-1234-7abc-8def-0123456789ab"
	cfg := config.Defaults()
	cfg.MaxBodyBytes = 256
	handler := middleware.RequestIDMiddleware(true, func() string { return requestID }, nil,
		middleware.RecoverMiddleware(nil, slog.Default(), NewPublicRouter(nil, &cfg, gateway.NewStaticModels())))
	for _, test := range []struct {
		name, method, body, contentType, code, param, allow string
		status                                              int
	}{
		{
			name: "valid_request_has_no_fabricated_completion", method: http.MethodPost,
			body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`, contentType: jsonMediaType,
			status: http.StatusServiceUnavailable, code: "no_provider_available",
		},
		{
			name: "invalid_request_is_rendered_before_provider_stage", method: http.MethodPost,
			body: `{"messages":[{"role":"user","content":"hello"}]}`, contentType: jsonMediaType,
			status: http.StatusBadRequest, code: "missing_parameter", param: "model",
		},
		{
			name: "wrong_content_type", method: http.MethodPost,
			body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`, contentType: "text/plain",
			status: http.StatusUnsupportedMediaType, code: "unsupported_media_type",
		},
		{
			name: "body_over_configured_limit", method: http.MethodPost,
			body: string(bytes.Repeat([]byte("x"), int(cfg.MaxBodyBytes+1))), contentType: jsonMediaType,
			status: http.StatusRequestEntityTooLarge, code: "payload_too_large",
		},
		{
			name: "unsupported_method", method: http.MethodGet,
			status: http.StatusMethodNotAllowed, code: "method_not_allowed", allow: http.MethodPost,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(context.Background(), test.method, "/v1/chat/completions", bytes.NewBufferString(test.body))
			request.Header.Set("Content-Type", test.contentType)
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, test.status, recorder.Body.String())
			}
			if got := recorder.Header().Get("X-Request-Id"); got != requestID {
				t.Fatalf("X-Request-Id = %q, want %q", got, requestID)
			}
			if got := recorder.Header().Get("Allow"); got != test.allow {
				t.Fatalf("Allow = %q, want %q", got, test.allow)
			}
			var response struct {
				Error struct {
					Code  string `json:"code"`
					Param string `json:"param"`
				} `json:"error"`
				Choices json.RawMessage `json:"choices"`
				Model   json.RawMessage `json:"model"`
				Content json.RawMessage `json:"content"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Error.Code != test.code || response.Error.Param != test.param {
				t.Fatalf("error = %#v, want code=%q param=%q", response.Error, test.code, test.param)
			}
			if response.Choices != nil || response.Model != nil || response.Content != nil {
				t.Fatalf("response contains fabricated completion fields: %s", recorder.Body.String())
			}
		})
	}
}
