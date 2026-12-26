package apperr

import (
	"encoding/json"
	"net/http"
	"strconv"
)

type envelope struct {
	Error responseError `json:"error"`
}

type responseError struct {
	Message   string `json:"message"`
	Type      Type   `json:"type"`
	Param     string `json:"param,omitempty"`
	Code      Code   `json:"code"`
	RequestID string `json:"request_id"`
}

// Render writes the one OpenAI-shaped error envelope. Unknown or non-canonical
// errors fail closed as internal_error, and causes never reach the response.
func Render(w http.ResponseWriter, requestID string, err error) {
	canonical, ok := As(err)
	if !ok || canonical == nil {
		canonical = Internal(err)
	}
	spec, known := specifications[canonical.Code]
	if !known || canonical.Type != spec.typeName || canonical.HTTPStatus != spec.status {
		canonical = newError(CodeInternal)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Request-Id", requestID)
	if canonical.RetryAfter > 0 && (canonical.HTTPStatus == http.StatusTooManyRequests || canonical.HTTPStatus == http.StatusServiceUnavailable) {
		w.Header().Set("Retry-After", strconv.FormatInt(int64(canonical.RetryAfter.Seconds()), 10))
	}
	w.WriteHeader(canonical.HTTPStatus)
	if err := json.NewEncoder(w).Encode(envelope{Error: responseError{
		Message: canonical.Message, Type: canonical.Type, Param: canonical.Param, Code: canonical.Code, RequestID: requestID,
	}}); err != nil {
		// The response may already be partially written; a second response cannot repair it.
		return
	}
}
