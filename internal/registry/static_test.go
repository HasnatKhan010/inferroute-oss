package registry

import "testing"

func TestStaticRegistry(t *testing.T) {
	t.Parallel()
	models := NewStatic()
	got := models.List()
	if len(got) != 1 || got[0] != (Model{ID: "ir-chat-large", Created: 1772582400, OwnedBy: "inferroute"}) {
		t.Fatalf("List() = %#v", got)
	}
	model, ok := models.Get("ir-chat-large")
	if !ok || model != got[0] {
		t.Fatalf("Get(ir-chat-large) = %#v, %v", model, ok)
	}
	if _, ok := models.Get("gpt-4o"); ok {
		t.Fatal("static registry unexpectedly resolved an alias")
	}

	got[0].ID = "mutated"
	if fresh := models.List(); fresh[0].ID != "ir-chat-large" {
		t.Fatalf("caller mutated registry snapshot: %#v", fresh)
	}
}

func TestNilStaticRegistryFailsClosed(t *testing.T) {
	t.Parallel()
	var models *Static
	if got := models.List(); got != nil {
		t.Fatalf("nil List() = %#v, want nil", got)
	}
	if model, ok := models.Get("ir-chat-large"); ok || model != (Model{}) {
		t.Fatalf("nil Get() = %#v, %v", model, ok)
	}
}
