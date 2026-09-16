package api

import (
	"errors"
	"inferroute/internal/api/handler"
	"inferroute/internal/api/middleware"
	"inferroute/internal/apperr"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"net/http"
	"net/http/pprof"
)

// NewPublicRouter exposes Phase 1 public endpoints and the bootstrap readiness
// gate. A missing readiness gate fails closed; server construction still
// requires one.
func NewPublicRouter(readiness *observability.Readiness, cfg *config.Config, models *gateway.Models) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/chat/completions", handler.ChatCompletions(cfg.MaxJSONDepth))
	mux.Handle("/v1/models", handler.ListModels(models))
	mux.Handle("/v1/models/{id}", handler.GetModel(models))
	mux.Handle("/health", requireMethod(http.MethodGet, http.HandlerFunc(handler.Health)))
	mux.Handle("/ready", requireMethod(http.MethodGet, handler.Ready(readiness)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		apperr.Render(w, middleware.RequestID(r.Context()), apperr.NotFound())
	})
	return middleware.SecurityHeaders(cfg.AssumeTLSTerminated,
		middleware.CORS(cfg.CORSAllowedOrigins,
			middleware.Timeout(cfg.RequestTimeout,
				middleware.BodyLimit(cfg.MaxBodyBytes, mux))))
}

func requireMethod(method string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			apperr.Render(w, middleware.RequestID(r.Context()), apperr.MethodNotAllowed())
			return
		}
		next.ServeHTTP(w, r)
	})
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
