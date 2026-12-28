package openaicompat

import (
	"bytes"
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"inferroute/internal/provider/providertest"
	"io"
	"net/http"
	"os"
	"sync"
	"testing"
)

const (
	root        = "https://example.org/v1"
	textFixture = "compat-gemini-3.5-flash-lite"
	badFixture  = "cc-invalid"
)

type capture struct {
	mu     sync.Mutex
	seen   providertest.Observation
	status int
	data   []byte
	retry  string
	reset  bool
}
type observed struct {
	*bytes.Reader
	owner *capture
}

func (b *observed) Close() error {
	c := b.owner
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen.BytesRead = int64(len(c.data) - b.Len())
	c.seen.ConnectionClosed = true
	return nil
}

func (c *capture) observe() providertest.Observation { c.mu.Lock(); defer c.mu.Unlock(); return c.seen }

func (c *capture) RoundTrip(r *http.Request) (*http.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen.Attempts++
	if r.Header.Get("Authorization") != "Bearer "+providertest.CredentialCanary || r.URL.Host != "example.org" {
		return nil, errors.New("unexpected credential or host")
	}
	if r.Method == http.MethodPost {
		data, err := io.ReadAll(r.Body)
		closeErr := r.Body.Close()
		if err != nil || closeErr != nil || r.URL.Path != "/v1/chat/completions" {
			return nil, errors.New("bad POST")
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil {
			return nil, err
		}
		c.seen.SentParameters = map[string]bool{}
		for k := range fields {
			c.seen.SentParameters[k] = true
		}
		var wire []message
		if err := json.Unmarshal(fields["messages"], &wire); err != nil {
			return nil, err
		}
		c.seen.WireMessages = nil
		for _, item := range wire {
			m := provider.Message{Role: item.Role, Name: item.Name, ToolCallID: item.Result}
			if item.Content != "" {
				m.Content = []provider.ContentPart{{Type: provider.PartTypeText, Text: item.Content}}
			}
			for _, v := range item.Calls {
				m.ToolCalls = append(m.ToolCalls, provider.ToolCall{ID: v.ID, Type: v.Type, Function: provider.ToolCallFunction{Name: v.Function.Name, Arguments: v.Function.Arguments}})
			}
			c.seen.WireMessages = append(c.seen.WireMessages, m)
		}
	} else if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
		return nil, errors.New("bad health request")
	}
	if c.reset {
		return nil, io.ErrUnexpectedEOF
	}
	h := make(http.Header)
	if c.retry != "" {
		h.Set("Retry-After", c.retry)
	}
	return &http.Response{StatusCode: c.status, Header: h, Body: &observed{Reader: bytes.NewReader(c.data), owner: c}}, nil
}

func TestContractWithInjectedFaults(t *testing.T) {
	providertest.Run(t, providertest.Harness{Factory: subject})
}

func subject(s providertest.Scenario) (providertest.Subject, error) {
	c := &capture{status: 200}
	file := textFixture
	var limit int64
	switch s {
	case providertest.ScenarioToolCall:
		file = "cc-tool"
	case providertest.ScenarioMaxTokens:
		file = "cc-length"
	case providertest.ScenarioUnauthorized, providertest.ScenarioHealthAuth, providertest.ScenarioCredential:
		file = "cc-auth"
		c.status = 400
	case providertest.ScenarioRateLimitHint, providertest.ScenarioRateLimitNoHint:
		file = badFixture
		c.status = 429
		if s == providertest.ScenarioRateLimitHint {
			c.retry = "3"
		}
	case providertest.ScenarioServerError:
		file = badFixture
		c.status = 500
	case providertest.ScenarioUnavailable, providertest.ScenarioOverloaded, providertest.ScenarioHealthUnavailable:
		file = badFixture
		c.status = 503
	case providertest.ScenarioUnknownError:
		file = badFixture
		c.status = 418
	case providertest.ScenarioContextLength:
		file = badFixture
		c.status = 400
	case providertest.ScenarioConnectionReset:
		c.reset = true
	case providertest.ScenarioOversized:
		limit = 32
	case providertest.ScenarioSimpleCompletion, providertest.ScenarioContentFilter, providertest.ScenarioSystemMultiTurn, providertest.ScenarioUnsetParameters, providertest.ScenarioToolResult, providertest.ScenarioMalformed, providertest.ScenarioCanceled, providertest.ScenarioDeadline, providertest.ScenarioCapabilities, providertest.ScenarioLogSafety, providertest.ScenarioConcurrency:
	default:
		return providertest.Subject{}, errors.New("unmapped scenario")
	}
	data, err := os.ReadFile("testdata/" + file + ".json")
	if err != nil {
		return providertest.Subject{}, err
	}
	c.data = data
	switch s {
	case providertest.ScenarioMalformed:
		c.data = data[:len(data)/2]
	case providertest.ScenarioContextLength:
		c.data = bytes.Replace(data, []byte("INVALID_ARGUMENT"), []byte("context_length"), 1)
	case providertest.ScenarioContentFilter:
		c.data = bytes.Replace(data, []byte("stop"), []byte("content_filter"), 1)
	case providertest.ScenarioCredential:
		c.data = bytes.Replace(data, []byte("INVALID_ARGUMENT"), []byte(providertest.CredentialCanary), 1)
	}
	client, err := New(root, config.NewSecret(providertest.CredentialCanary), provider.HTTPClientConfig{MaxResponseBytes: limit}, map[string]provider.Capabilities{"contract-model": {Tools: true, Streaming: true}})
	if err != nil {
		return providertest.Subject{}, err
	}
	client.http.Transport = c
	return providertest.Subject{Adapter: client, Observe: c.observe, ResponseLimit: limit, CapabilitiesWant: provider.Capabilities{Tools: true}}, nil
}

func TestClient(t *testing.T) {
	key := config.NewSecret(providertest.CredentialCanary)
	for _, bad := range []string{"http://example.org", "https://user@example.org", "https://example.org/?token=x"} {
		if _, err := New(bad, key, provider.HTTPClientConfig{}, nil); err == nil {
			t.Fatal("invalid URL accepted")
		}
	}
	client, err := New(root, key, provider.HTTPClientConfig{}, nil)
	if err != nil || client.Name() != name {
		t.Fatal("client setup")
	}
	if _, err = client.Capabilities("absent"); err == nil {
		t.Fatal("unknown model")
	}
	if _, err = client.StreamChatCompletion(t.Context(), nil); err == nil {
		t.Fatal("stream accepted")
	}
	if _, err = client.ChatCompletion(t.Context(), nil); err == nil {
		t.Fatal("missing request")
	}
	data, err := os.ReadFile("testdata/cc-health.json")
	if err != nil {
		t.Fatal(err)
	}
	c := &capture{data: data, status: 200}
	client.http.Transport = c
	if err = client.HealthCheck(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.data = nil
	if err = client.HealthCheck(t.Context()); err == nil {
		t.Fatal("empty model list")
	}
	if err = client.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestPoliciesAndSignature(t *testing.T) {
	msg := provider.Message{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "test"}}}
	r := &provider.Request{Messages: []provider.Message{msg}, Tools: []provider.Tool{{Type: functionType, Function: provider.ToolFunction{Name: "lookup"}}}}
	for _, mode := range []string{"none", "auto", "required", functionType} {
		r.ToolChoice = &provider.ToolChoice{Type: mode, Function: "lookup"}
		if _, err := translate(r); err != nil {
			t.Fatal(err)
		}
	}
	var signed extra
	signed.Google.Signature = "opaque"
	data, err := os.ReadFile("testdata/cc-tool.json")
	if err != nil {
		t.Fatal(err)
	}
	x, err := json.Marshal(signed)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(`"id": "call_1"`), []byte(`"id":"call_1","extra_content":`+string(x)), 1)
	resp, err := parseResponse("model", data)
	if err != nil {
		t.Fatal(err)
	}
	assistant := resp.Choices[0].Message
	result := msg
	result.Role = provider.RoleTool
	result.ToolCallID = assistant.ToolCalls[0].ID
	r.Messages = []provider.Message{msg, assistant, result}
	payload, err := translate(r)
	if err != nil {
		t.Fatal(err)
	}
	var w request
	if json.Unmarshal(payload, &w) != nil || w.Messages[1].Calls[0].Extra == nil || w.Messages[1].Calls[0].Extra.Google.Signature != "opaque" || w.Messages[2].Result != "call_1" {
		t.Fatal("lost signed ID")
	}
	for _, bad := range []*provider.Request{
		{Stream: true},
		{Tools: []provider.Tool{{}}},
		{ToolChoice: &provider.ToolChoice{Type: "bad"}},
		{ToolChoice: &provider.ToolChoice{Type: functionType}},
		{Messages: []provider.Message{assistant}},
		{Messages: []provider.Message{result}},
		{Messages: []provider.Message{{Role: provider.RoleUser}}},
		{Messages: []provider.Message{{Role: provider.RoleUser, Content: []provider.ContentPart{{}}}}},
		{Messages: []provider.Message{{Role: provider.RoleUser, Content: []provider.ContentPart{{}, {}}}}},
		{Messages: []provider.Message{{Role: provider.RoleAssistant, ToolCalls: []provider.ToolCall{{ID: "ircc:!"}}}}},
		{Messages: []provider.Message{assistant, msg}},
	} {
		if _, err := translate(bad); err == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
