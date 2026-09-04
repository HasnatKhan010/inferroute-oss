package middleware

import (
	"context"
	"inferroute/internal/apperr"
	"inferroute/internal/observability"
	"log/slog"
	"net/http"
)

// RecoverMiddleware converts a downstream panic into the canonical internal error.
func RecoverMiddleware(metrics *observability.Metrics, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		defer func(ctx context.Context) {
			if recover() == nil {
				return
			}
			if metrics != nil {
				metrics.PanicRecovered(route)
			}
			if logger != nil {
				logger.ErrorContext(ctx, "panic recovered", slog.String("route", route))
			}
			apperr.Render(w, RequestID(ctx), apperr.Internal(nil))
		}(r.Context())
		next.ServeHTTP(w, r)
	})
}
