package middleware

import (
	"net/http"
	"slices"
)

const (
	corsMethods = "POST, GET, OPTIONS"
	corsHeaders = "Authorization, Content-Type, X-Request-Id"
	corsExposed = "X-Request-Id, X-InferRoute-Provider, X-InferRoute-Model, X-InferRoute-Attempts, X-InferRoute-Cache, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset, Retry-After"
)

// CORS emits nothing when no origins are configured. Config validation owns
// origin syntax and forbids wildcard origins in production.
func CORS(allowedOrigins []string, next http.Handler) http.Handler {
	origins := append([]string(nil), allowedOrigins...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(origins) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" || (!slices.Contains(origins, origin) && !slices.Contains(origins, "*")) {
			next.ServeHTTP(w, r)
			return
		}
		allowOrigin := origin
		if slices.Contains(origins, "*") {
			allowOrigin = "*"
		} else {
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
		w.Header().Set("Access-Control-Allow-Methods", corsMethods)
		w.Header().Set("Access-Control-Allow-Headers", corsHeaders)
		w.Header().Set("Access-Control-Expose-Headers", corsExposed)
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
