// Package handler owns public API endpoint behavior.
package handler

import (
	"errors"
	"inferroute/internal/api/middleware"
	"inferroute/internal/api/openai"
	"inferroute/internal/apperr"
	"io"
	"mime"
	"net/http"
	"time"
)

const jsonMediaType = "application/json"

// ChatCompletions decodes and validates a chat request before honestly
// reporting that Phase 1 has no configured provider.
func ChatCompletions(maxBodyBytes int64, maxJSONDepth int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		requestID := middleware.RequestID(r.Context())
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			apperr.Render(w, requestID, apperr.MethodNotAllowed())
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != jsonMediaType {
			apperr.Render(w, requestID, apperr.UnsupportedMediaType())
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		body, err := io.ReadAll(r.Body)
		if err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				apperr.Render(w, requestID, apperr.PayloadTooLarge())
				return
			}
			apperr.Render(w, requestID, apperr.InvalidJSON())
			return
		}
		request, err := openai.Decode(body, maxJSONDepth)
		if err == nil {
			err = request.Validate()
		}
		if err != nil {
			apperr.Render(w, requestID, err)
			return
		}
		apperr.Render(w, requestID, apperr.NoProviderAvailable(time.Second))
	}
}
