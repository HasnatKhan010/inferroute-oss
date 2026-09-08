package api

import (
	"errors"
	"inferroute/internal/api/handler"
	"inferroute/internal/config"
	"inferroute/internal/observability"
	"io"
	"net/http"
	"net/http/pprof"
)

// NewPublicRouter exposes Phase 1 public endpoints and the bootstrap readiness
// gate. A missing readiness gate fails closed; server construction still
// requires one.
func NewPublicRouter(readiness *observability.Readiness, cfg *config.Config) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/v1/chat/completions", handler.ChatCompletions(cfg.MaxBodyBytes, cfg.MaxJSONDepth))
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		status, body := http.StatusServiceUnavailable, "{\"status\":\"not_ready\"}\n"
		if readiness != nil && readiness.Ready() {
			status, body = http.StatusOK, "{\"status\":\"ready\"}\n"
		}
		w.WriteHeader(status)
		if _, err := io.WriteString(w, body); err != nil {
			// The connection is gone; no second response can repair the write.
			return
		}
	})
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
