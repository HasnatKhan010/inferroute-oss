package gemini

import (
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"inferroute/internal/provider/providertest"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestModelSnapshot(t *testing.T) {
	models := map[string]provider.Capabilities{"lite": {Tools: true, Streaming: true, Vision: true, StopSequences: 3}}
	c := NewWithModels(config.Secret{}, provider.HTTPClientConfig{}, models)
	delete(models, "lite")
	caps, err := c.Capabilities("lite")
	if err != nil || c.Name() != "gemini" || !caps.Tools || caps.Streaming || caps.Vision || caps.StopSequences != 3 {
		t.Fatal("incorrect capabilities")
	}
	if _, err = c.Capabilities("unknown"); err == nil {
		t.Fatal("unknown model accepted")
	}
	if _, err = c.StreamChatCompletion(t.Context(), nil); err == nil {
		t.Fatal("stream accepted")
	}
}

func TestHealthCaptures(t *testing.T) {
	for _, tc := range []struct {
		file   string
		status int
		kind   provider.Kind
	}{
		{"health", 200, provider.KindUnknown}, {"success", 200, provider.KindMalformedResponse}, {"error-403", 403, provider.KindPermission}, {"error-404", 404, provider.KindNotFound}, {badRequestFixture, 400, provider.KindInvalidRequest},
	} {
		data, err := os.ReadFile("testdata/" + tc.file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		c := New(config.NewSecret(providertest.CredentialCanary), provider.HTTPClientConfig{})
		r := &replay{data: data, status: tc.status}
		c.client.Transport = r
		err = c.HealthCheck(t.Context())
		var pe *provider.Error
		if tc.file == "health" {
			if err != nil {
				t.Fatal(err)
			}
		} else if !errors.As(err, &pe) || pe.Kind != tc.kind {
			t.Fatalf("wrong classification for %s", tc.file)
		}
		if !r.observe().ConnectionClosed {
			t.Fatal("leaked response")
		}
	}
}

func TestMissingErrorBody(t *testing.T) {
	e := classify("", http.StatusTooManyRequests, "3", nil)
	if e.RetryAfter != 3*time.Second {
		t.Fatal("lost retry hint")
	}
}

func TestFunctionPolicies(t *testing.T) {
	for mode, want := range map[string]string{"none": "NONE", "required": "ANY", "auto": "AUTO", functionType: "ANY"} {
		var wire request
		req := &provider.Request{ToolChoice: &provider.ToolChoice{Type: mode, Function: lookupName}, Tools: []provider.Tool{{Type: functionType, Function: provider.ToolFunction{Name: lookupName}}}}
		if err := wire.addTools(req); err != nil || wire.ToolConfig.Calling.Mode != want || len(wire.Tools) != 1 {
			t.Fatal(mode)
		}
		if mode == functionType && wire.ToolConfig.Calling.Names[0] != lookupName {
			t.Fatal("lost name")
		}
	}
	for _, req := range []*provider.Request{{ToolChoice: &provider.ToolChoice{Type: functionType}}, {ToolChoice: &provider.ToolChoice{Type: "invalid"}}, {Tools: []provider.Tool{{}}}} {
		var wire request
		if wire.addTools(req) == nil {
			t.Fatal("invalid policy accepted")
		}
	}
}

func TestOpaqueCall(t *testing.T) {
	p := part{Call: &functionCall{ID: "x", Name: lookupName, Args: map[string]json.RawMessage{}}, Signature: "opaque:signature"}
	tool, err := p.normalizedCall()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := nativeCall(tool)
	if !ok || got.Signature != p.Signature || got.Call.ID != p.Call.ID {
		t.Fatal("lost signature or ID")
	}
	for _, id := range []string{"gemini:!", "gemini:!:sig", ""} {
		bad := tool
		bad.ID = id
		if _, valid := nativeCall(bad); valid {
			t.Fatal("invalid ID accepted")
		}
	}
	if _, err = (part{Call: &functionCall{}}).normalizedCall(); err == nil {
		t.Fatal("accepted empty function")
	}
	assistant := provider.Message{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{tool}}
	for _, messages := range [][]provider.Message{
		{assistant}, {assistant, assistant}, {{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{tool, tool}}}, {{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{}}}}, {{Role: provider.RoleUser, Name: "alias"}}, {{Role: provider.RoleUser}}, {{Role: provider.RoleUser, Content: []provider.ContentPart{{}}}},
	} {
		if translateMessages(&provider.Request{Messages: messages}, &request{}) == nil {
			t.Fatal("invalid messages accepted")
		}
	}
}
