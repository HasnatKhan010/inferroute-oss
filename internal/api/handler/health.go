package handler

import (
	"encoding/json"
	"inferroute/internal/observability"
	"net/http"
)

type healthResponse struct {
	Status string `json:"status"`
}

type readinessResponse struct {
	Status string                              `json:"status"`
	Checks map[string]observability.CheckState `json:"checks"`
}

// Health reports process liveness without inspecting any dependency.
func Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// Ready reports whether the instance should receive application traffic.
func Ready(readiness *observability.Readiness) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if readiness == nil {
			writeJSON(w, http.StatusServiceUnavailable, readinessResponse{
				Status: string(observability.CheckNotReady), Checks: map[string]observability.CheckState{},
			})
			return
		}
		snapshot := readiness.Snapshot()
		status := http.StatusOK
		if snapshot.Status == string(observability.CheckNotReady) {
			status = http.StatusServiceUnavailable
		}
		writeJSON(w, status, readinessResponse{Status: snapshot.Status, Checks: snapshot.Checks})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", jsonMediaType)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}
