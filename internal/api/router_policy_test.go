package api

import (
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

func TestPublicPolicyA11A12(t *testing.T) {
	t.Parallel()
	const requestID = "018f9e9d-1234-7abc-8def-0123456789ab"
	cfg := config.Defaults()
	handler := middleware.RequestIDMiddleware(false, func() string { return requestID }, nil,
		middleware.RecoverMiddleware(nil, slog.Default(), NewPublicRouter(nil, &cfg, gateway.NewStaticModels())))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/unknown", nil))
	var body struct {
		Error struct {
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusNotFound || body.Error.Code != "not_found" || body.Error.RequestID != requestID ||
		recorder.Header().Get("X-Content-Type-Options") != "nosniff" || recorder.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/health", nil))
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusMethodNotAllowed || body.Error.Code != "method_not_allowed" || recorder.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}
