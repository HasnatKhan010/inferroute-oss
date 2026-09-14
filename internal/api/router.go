package api

import (
	"errors"
	"inferroute/internal/api/handler"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"net/http"
	"net/http/pprof"
)

// NewPublicRouter exposes Phase 1 public endpoints and the bootstrap readiness
// gate. A missing readiness gate fails closed; server construction still
// requires one.
func NewPublicRouter(readiness *observability.Readiness, cfg *config.Config, models *gateway.Models) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/v1/chat/completions", handler.ChatCompletions(cfg.MaxBodyBytes, cfg.MaxJSONDepth))
	mux.Handle("/v1/models", handler.ListModels(models))
	mux.Handle("/v1/models/{id}", handler.GetModel(models))
	mux.HandleFunc("GET /health", handler.Health)
	mux.Handle("GET /ready", handler.Ready(readiness))
	return mux
}

// NewInternalRouter explicitly isolates profiling and metrics. Although pprof
// registers defaults on import, neither listener ever uses DefaultServeMux.
func NewInternalRouter(metrics http.Handler, enablePprof bool) (*http.ServeMux, error) {
	if metrics == nil {
		return nil, errors.New("internal router requires a metrics handler")
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", metrics)
	if enablePprof {
		mux.HandleFunc("GET /debug/pprof/", pprof.Index)
		mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	}
	return mux, nil
}
