// Package gateway orchestrates application operations for the HTTP layer.
package gateway

import "inferroute/internal/registry"

// modelRegistry is the consumer-owned contract the configured Phase 3 registry
// will implement. The HTTP layer remains unaware of registry implementations.
type modelRegistry interface {
	List() []registry.Model
	Get(id string) (registry.Model, bool)
}

// Model is the model identity returned to API handlers.
type Model struct {
	ID      string
	Created int64
	OwnedBy string
}

// Models exposes model catalogue operations across the API/gateway boundary.
type Models struct {
	registry modelRegistry
}

// NewModels wires a registry implementation to the gateway model operations.
func NewModels(models modelRegistry) *Models {
	return &Models{registry: models}
}

// NewStaticModels wires the temporary Phase 1 registry. IR-044 removes this
// constructor together with registry.Static.
func NewStaticModels() *Models {
	return NewModels(registry.NewStatic())
}

// List returns every model visible in the current catalogue.
func (m *Models) List() []Model {
	if m == nil || m.registry == nil {
		return nil
	}
	registered := m.registry.List()
	models := make([]Model, 0, len(registered))
	for _, model := range registered {
		models = append(models, modelFromRegistry(model))
	}
	return models
}

// Get performs exact logical-id lookup in the current catalogue.
func (m *Models) Get(id string) (Model, bool) {
	if m == nil || m.registry == nil {
		return Model{}, false
	}
	model, ok := m.registry.Get(id)
	if !ok {
		return Model{}, false
	}
	return modelFromRegistry(model), true
}

func modelFromRegistry(model registry.Model) Model {
	return Model{ID: model.ID, Created: model.Created, OwnedBy: model.OwnedBy}
}
