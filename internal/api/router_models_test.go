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

func TestModelsA15A16(t *testing.T) {
	t.Parallel()
	const requestID = "018f9e9d-1234-7abc-8def-0123456789ab"
	cfg := config.Defaults()
	router := middleware.RequestIDMiddleware(true, func() string { return requestID }, nil,
		middleware.RecoverMiddleware(nil, slog.Default(), NewPublicRouter(nil, &cfg, gateway.NewStaticModels())))

	t.Run("list_has_openai_shape", func(t *testing.T) {
		t.Parallel()
		recorder := requestModels(t, router, http.MethodGet, "/v1/models")
		if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != jsonMediaType || recorder.Header().Get("X-Request-Id") != requestID {
			t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
		}
		var response struct {
			Object string `json:"object"`
			Data   []struct {
				ID      string `json:"id"`
				Object  string `json:"object"`
				Created int64  `json:"created"`
				OwnedBy string `json:"owned_by"`
			} `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Object != "list" || len(response.Data) != 1 || response.Data[0].ID != "ir-chat-large" ||
			response.Data[0].Object != "model" || response.Data[0].Created != 1772582400 || response.Data[0].OwnedBy != "inferroute" {
			t.Fatalf("response = %#v", response)
		}
	})

	t.Run("retrieve_known_model", func(t *testing.T) {
		t.Parallel()
		recorder := requestModels(t, router, http.MethodGet, "/v1/models/ir-chat-large")
		if recorder.Code != http.StatusOK || recorder.Body.String() != "{\"id\":\"ir-chat-large\",\"object\":\"model\",\"created\":1772582400,\"owned_by\":\"inferroute\"}\n" {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("unknown_model_uses_canonical_error", func(t *testing.T) {
		t.Parallel()
		recorder := requestModels(t, router, http.MethodGet, "/v1/models/unknown")
		assertModelError(t, recorder, http.StatusNotFound, "model_not_found", requestID, "")
	})

	t.Run("wrong_method_names_allowed_method", func(t *testing.T) {
		t.Parallel()
		recorder := requestModels(t, router, http.MethodPost, "/v1/models")
		assertModelError(t, recorder, http.StatusMethodNotAllowed, "method_not_allowed", requestID, http.MethodGet)
	})
}

func requestModels(t *testing.T, handler http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), method, target, nil)
	handler.ServeHTTP(recorder, request)
	return recorder
}

func assertModelError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code, requestID, allow string) {
	t.Helper()
	var response struct {
		Error struct {
			Code      string `json:"code"`
			RequestID string `json:"request_id"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != status || response.Error.Code != code || response.Error.RequestID != requestID || recorder.Header().Get("Allow") != allow {
		t.Fatalf("status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}
