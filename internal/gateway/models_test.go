package gateway

import (
	"inferroute/internal/registry"
	"testing"
)

type registryStub struct {
	models []registry.Model
}

func (s registryStub) List() []registry.Model { return s.models }

func (s registryStub) Get(id string) (registry.Model, bool) {
	for _, model := range s.models {
		if model.ID == id {
			return model, true
		}
	}
	return registry.Model{}, false
}

func TestModelsBoundary(t *testing.T) {
	t.Parallel()
	want := Model{ID: "one", Created: 42, OwnedBy: "owner"}
	models := NewModels(registryStub{models: []registry.Model{{ID: want.ID, Created: want.Created, OwnedBy: want.OwnedBy}}})
	if got := models.List(); len(got) != 1 || got[0] != want {
		t.Fatalf("List() = %#v", got)
	}
	if got, ok := models.Get(want.ID); !ok || got != want {
		t.Fatalf("Get(%q) = %#v, %v", want.ID, got, ok)
	}
	if got, ok := models.Get("missing"); ok || got != (Model{}) {
		t.Fatalf("Get(missing) = %#v, %v", got, ok)
	}
}

func TestNilModelsBoundaryFailsClosed(t *testing.T) {
	t.Parallel()
	for _, models := range []*Models{nil, NewModels(nil)} {
		if got := models.List(); got != nil {
			t.Fatalf("List() = %#v, want nil", got)
		}
		if got, ok := models.Get("one"); ok || got != (Model{}) {
			t.Fatalf("Get(one) = %#v, %v", got, ok)
		}
	}
}
