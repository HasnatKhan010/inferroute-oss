package middleware

import (
	"context"
	"inferroute/internal/apperr"
	"inferroute/internal/observability"
	"log/slog"
	"net/http"
	"runtime/debug"
)

// RecoverMiddleware converts a downstream panic into the canonical internal error.
func RecoverMiddleware(metrics *observability.Metrics, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func(ctx context.Context) {
			if recover() == nil {
				return
			}
			route := r.Pattern
			if route == "" {
				route = "unmatched"
			}
			if metrics != nil {
				metrics.PanicRecovered(route)
			}
			panicLogger := logger
			if contextual, ok := observability.FromContext(ctx); ok {
				panicLogger = contextual
			}
			if panicLogger != nil {
				panicLogger.ErrorContext(ctx, "panic recovered", slog.String("route", route), slog.String("stack", string(debug.Stack())))
			}
			apperr.Render(w, RequestID(ctx), apperr.Internal(nil))
		}(r.Context())
		next.ServeHTTP(w, r)
	})
}
