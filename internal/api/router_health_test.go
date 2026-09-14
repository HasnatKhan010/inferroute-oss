package api

import (
	"context"
	"encoding/json"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	configCheck   = "config"
	registryCheck = "registry"
	noStore       = "no-store"
)

func TestHealthAndReadinessA17A18(t *testing.T) {
	t.Parallel()
	cfg := config.Defaults()
	readiness := &observability.Readiness{}
	readiness.Set(configCheck, observability.CheckOK)
	readiness.Set(registryCheck, observability.CheckNotReady)
	router := NewPublicRouter(readiness, &cfg, gateway.NewStaticModels())

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", nil))
	if health.Code != http.StatusOK || health.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("health: status=%d body=%s", health.Code, health.Body.String())
	}
	for _, privateField := range []string{"version", "commit", "uptime", registryCheck, "postgres", "redis", "provider"} {
		if strings.Contains(health.Body.String(), privateField) {
			t.Fatalf("health exposes %q: %s", privateField, health.Body.String())
		}
	}

	assertReadiness(t, router, http.StatusServiceUnavailable, "not_ready", map[string]string{configCheck: "ok", registryCheck: "not_ready"})
	readiness.Set(registryCheck, observability.CheckOK)
	assertReadiness(t, router, http.StatusOK, "ready", map[string]string{configCheck: "ok", registryCheck: "ok"})
	readiness.Set("providers", observability.CheckDegraded)
	assertReadiness(t, router, http.StatusOK, "degraded", map[string]string{configCheck: "ok", "providers": "degraded", registryCheck: "ok"})
	readiness.Drain()
	assertReadiness(t, router, http.StatusServiceUnavailable, "not_ready", map[string]string{
		configCheck: "ok", "lifecycle": "not_ready", "providers": "degraded", registryCheck: "ok",
	})
}

func assertReadiness(t *testing.T, router http.Handler, status int, state string, checks map[string]string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", nil))
	var body struct {
		Status string            `json:"status"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != status || body.Status != state || !maps.Equal(body.Checks, checks) || recorder.Header().Get("Cache-Control") != noStore {
		t.Fatalf("ready: status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
	}
}
