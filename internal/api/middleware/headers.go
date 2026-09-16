package middleware

import "net/http"

const (
	hstsValue = "max-age=63072000; includeSubDomains"
	cspValue  = "default-src 'none'"
)

// SecurityHeaders applies the public-listener response policy before handlers run.
func SecurityHeaders(tlsTerminated bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", cspValue)
		if tlsTerminated {
			w.Header().Set("Strict-Transport-Security", hstsValue)
		}
		next.ServeHTTP(w, r)
	})
}
