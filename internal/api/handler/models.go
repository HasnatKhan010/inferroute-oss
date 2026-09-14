package handler

import (
	"inferroute/internal/api/middleware"
	"inferroute/internal/apperr"
	"inferroute/internal/gateway"
	"net/http"
)

type modelResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type modelListResponse struct {
	Object string          `json:"object"`
	Data   []modelResponse `json:"data"`
}

// ListModels returns the stable OpenAI model-list shape from the injected registry.
func ListModels(models *gateway.Models) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			apperr.Render(w, middleware.RequestID(r.Context()), apperr.MethodNotAllowed())
			return
		}
		registered := models.List()
		data := make([]modelResponse, 0, len(registered))
		for _, model := range registered {
			data = append(data, responseModel(model))
		}
		writeJSON(w, http.StatusOK, modelListResponse{Object: "list", Data: data})
	}
}

// GetModel returns one exact logical model id without alias resolution.
func GetModel(models *gateway.Models) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			apperr.Render(w, middleware.RequestID(r.Context()), apperr.MethodNotAllowed())
			return
		}
		model, ok := models.Get(r.PathValue("id"))
		if !ok {
			apperr.Render(w, middleware.RequestID(r.Context()), apperr.ModelNotFound())
			return
		}
		writeJSON(w, http.StatusOK, responseModel(model))
	}
}

func responseModel(model gateway.Model) modelResponse {
	return modelResponse{ID: model.ID, Object: "model", Created: model.Created, OwnedBy: model.OwnedBy}
}
