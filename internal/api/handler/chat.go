// Package handler owns public API endpoint behavior.
package handler

import (
	"inferroute/internal/api/middleware"
	"inferroute/internal/api/openai"
	"inferroute/internal/apperr"
	"io"
	"net/http"
	"time"
)

// ChatCompletions decodes and validates a chat request before honestly
// reporting that Phase 1 has no configured provider.
func ChatCompletions(maxJSONDepth int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			apperr.Render(w, middleware.RequestID(r.Context()), apperr.InvalidJSON())
			return
		}
		request, err := openai.Decode(body, maxJSONDepth)
		if err == nil {
			err = request.Validate()
		}
		if err != nil {
			apperr.Render(w, middleware.RequestID(r.Context()), err)
			return
		}
		apperr.Render(w, middleware.RequestID(r.Context()), apperr.NoProviderAvailable(time.Second))
	}
}
