package registry

const (
	staticModelID      = "ir-chat-large"
	staticModelCreated = int64(1772582400)
	staticModelOwner   = "inferroute"
)

// Static is the Phase 1 immutable model catalogue. IR-044 removes it when the
// configured Phase 3 snapshot becomes authoritative.
type Static struct {
	models []Model
	byID   map[string]Model
}

// NewStatic returns the single documented Phase 1 logical model. It deliberately
// contains no aliases, capabilities, providers, or routes; those belong to Phase 3.
func NewStatic() *Static {
	model := Model{ID: staticModelID, Created: staticModelCreated, OwnedBy: staticModelOwner}
	return &Static{models: []Model{model}, byID: map[string]Model{model.ID: model}}
}

// List returns a defensive copy in stable display order.
func (s *Static) List() []Model {
	if s == nil {
		return nil
	}
	return append([]Model(nil), s.models...)
}

// Get returns the model with the exact logical id. Static aliases do not exist.
func (s *Static) Get(id string) (Model, bool) {
	if s == nil {
		return Model{}, false
	}
	model, ok := s.byID[id]
	return model, ok
}
