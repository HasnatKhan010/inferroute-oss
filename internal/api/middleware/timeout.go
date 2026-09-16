package middleware

import (
	"context"
	"net/http"
	"time"
)

// Timeout gives application work the configured request deadline. Transport
// timeouts independently bound socket reads and writes in the HTTP server.
func Timeout(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
