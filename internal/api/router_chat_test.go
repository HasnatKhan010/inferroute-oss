package api

import (
	"bytes"
	"context"
	"encoding/json"
	"inferroute/internal/api/middleware"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatCompletionsSkeleton(t *testing.T) {
	t.Parallel()
	const requestID = "018f9e9d-1234-7abc-8def-0123456789ab"
	handler := middleware.RequestIDMiddleware(true, func() string { return requestID }, nil,
		middleware.RecoverMiddleware(nil, slog.Default(), NewPublicRouter(nil)))
	for _, test := range []struct {
		name, method, body, contentType, code, param, allow string
		status                                              int
	}{
		{
			name: "valid_request_has_no_fabricated_completion", method: http.MethodPost,
			body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`, contentType: "application/json",
			status: http.StatusServiceUnavailable, code: "no_provider_available",
		},
		{
			name: "invalid_request_is_rendered_before_provider_stage", method: http.MethodPost,
			body: `{"messages":[{"role":"user","content":"hello"}]}`, contentType: "application/json",
			status: http.StatusBadRequest, code: "missing_parameter", param: "model",
		},
		{
			name: "wrong_content_type", method: http.MethodPost,
			body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`, contentType: "text/plain",
			status: http.StatusUnsupportedMediaType, code: "unsupported_media_type",
		},
		{
			name: "body_over_default_limit", method: http.MethodPost,
			body: `{"model":"ir-chat-large","messages":[{"role":"user","content":"` + string(bytes.Repeat([]byte("x"), (4<<20)+1)) + `"}]}`, contentType: "application/json",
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
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.Error.Code != test.code || response.Error.Param != test.param {
				t.Fatalf("error = %#v, want code=%q param=%q", response.Error, test.code, test.param)
			}
		})
	}
}
