// Package registry owns the model catalogue consumed through the gateway and by routing.
package registry

// Model is the stable model identity exposed through the OpenAI-compatible API.
// Phase 3 extends this domain type with routing metadata while preserving this identity.
type Model struct {
	ID      string
	Created int64
	OwnedBy string
}
