package gemini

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

func TestProviderContractWithInjectedFaults(t *testing.T) {
	providertest.Run(t, providertest.Harness{Factory: newSubject})
}

const (
	lookupName        = "lookup"
	badRequestFixture = "error-400"
	overloadFixture   = "error-503"
)

type replay struct {
	mu          sync.Mutex
	scenario    providertest.Scenario
	data        []byte
	status      int
	retry       string
	observation providertest.Observation
	response    *observedBody
}

func (r *replay) observe() providertest.Observation {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := r.observation
	if r.response != nil {
		seen.BytesRead = int64(len(r.data) - r.response.Len())
		seen.ConnectionClosed = r.response.closed
	}
	return seen
}

func (r *replay) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.observation.Attempts++
	if req.Body != nil {
		data, err := io.ReadAll(req.Body)
		closeErr := req.Body.Close()
		if err != nil || closeErr != nil {
			return nil, errors.New("reading wire request")
		}
		if err := r.decode(data); err != nil {
			return nil, err
		}
	}
	if req.Header.Get("x-goog-api-key") != providertest.CredentialCanary || req.URL.Host != "generativelanguage.googleapis.com" {
		return nil, errors.New("unexpected destination or credential")
	}
	if r.scenario == providertest.ScenarioConnectionReset {
		return nil, io.ErrUnexpectedEOF
	}
	r.response = &observedBody{Reader: bytes.NewReader(r.data)}
	header := make(http.Header)
	if r.retry != "" {
		header.Set("Retry-After", r.retry)
	}
	return &http.Response{StatusCode: r.status, Header: header, Body: r.response}, nil
}

// Inspect the encoded HTTP body independently of the request translator.
func (r *replay) decode(data []byte) error {
	var wire struct {
		System   *content `json:"systemInstruction"`
		Contents []content
		Config   map[string]json.RawMessage `json:"generationConfig"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	seen := &r.observation
	seen.SentParameters = make(map[string]bool)
	for key, param := range map[string]string{"temperature": "temperature", "maxOutputTokens": "max_tokens", "topP": "top_p", "presencePenalty": "presence_penalty", "frequencyPenalty": "frequency_penalty", "seed": "seed", "responseMimeType": "response_format"} {
		_, seen.SentParameters[param] = wire.Config[key]
	}
	if wire.System != nil {
		wire.System.Role = "system"
		wire.Contents = append([]content{*wire.System}, wire.Contents...)
	}
	seen.WireMessages = nil
	for _, entry := range wire.Contents {
		msg := provider.Message{Role: provider.Role(entry.Role)}
		if entry.Role == "model" {
			msg.Role = provider.RoleAssistant
		}
		for _, p := range entry.Parts {
			switch {
			case p.Call != nil:
				args, err := json.Marshal(p.Call.Args)
				if err != nil {
					return err
				}
				msg.ToolCalls = append(msg.ToolCalls, provider.ToolCall{ID: p.Call.ID, Type: functionType, Function: provider.ToolCallFunction{Name: p.Call.Name, Arguments: string(args)}})
			case p.Result != nil:
				if entry.Role != "user" || p.Result.Name != lookupName {
					return errors.New("tool response missing function association")
				}
				msg.Role = provider.RoleTool
				msg.ToolCallID = p.Result.ID
				msg.Content = append(msg.Content, provider.ContentPart{Type: provider.PartTypeText, Text: p.Result.Response["result"]})
			default:
				msg.Content = append(msg.Content, provider.ContentPart{Type: provider.PartTypeText, Text: p.Text})
			}
		}
		seen.WireMessages = append(seen.WireMessages, msg)
	}
	return nil
}

func newSubject(s providertest.Scenario) (providertest.Subject, error) {
	r := &replay{scenario: s, status: http.StatusOK}
	file := "text-gemini-3.1-flash-lite"
	var limit int64
	switch s {
	case providertest.ScenarioToolCall:
		file = "tool-gemini-3.1-flash-lite"
	case providertest.ScenarioMaxTokens:
		file = "length-gemini-3.1-flash-lite"
	case providertest.ScenarioUnauthorized:
		file = "error-401"
		r.status = http.StatusUnauthorized
	case providertest.ScenarioHealthAuth, providertest.ScenarioCredential:
		file = "auth"
		r.status = http.StatusBadRequest
	case providertest.ScenarioUnavailable, providertest.ScenarioOverloaded, providertest.ScenarioHealthUnavailable:
		file = overloadFixture
		r.status = http.StatusServiceUnavailable
	case providertest.ScenarioContextLength:
		file = badRequestFixture
		r.status = http.StatusBadRequest
	case providertest.ScenarioRateLimitHint, providertest.ScenarioRateLimitNoHint:
		file = overloadFixture
		r.status = http.StatusTooManyRequests
		if s == providertest.ScenarioRateLimitHint {
			r.retry = "3"
		}
	case providertest.ScenarioServerError:
		file = overloadFixture
		r.status = http.StatusInternalServerError
	case providertest.ScenarioUnknownError:
		file = badRequestFixture
		r.status = http.StatusTeapot
	case providertest.ScenarioOversized:
		limit = 32
	case providertest.ScenarioContentFilter, providertest.ScenarioSimpleCompletion, providertest.ScenarioSystemMultiTurn, providertest.ScenarioUnsetParameters, providertest.ScenarioToolResult, providertest.ScenarioMalformed, providertest.ScenarioConnectionReset, providertest.ScenarioCanceled, providertest.ScenarioDeadline, providertest.ScenarioCapabilities, providertest.ScenarioLogSafety, providertest.ScenarioConcurrency:
	default:
		return providertest.Subject{}, errors.New("unmapped provider scenario")
	}
	data, err := os.ReadFile("testdata/" + file + ".json")
	if err != nil {
		return providertest.Subject{}, err
	}
	r.data = data
	// Inject contract faults into real captures. Never use these as evidence of live vendor responses.
	switch s {
	case providertest.ScenarioMalformed:
		r.data = data[:len(data)/2]
	case providertest.ScenarioContextLength:
		r.data = bytes.Replace(data, []byte("INVALID_ARGUMENT"), []byte("CONTEXT_LENGTH"), 1)
	case providertest.ScenarioContentFilter:
		r.data = bytes.Replace(data, []byte("STOP"), []byte("SAFETY"), 1)
	case providertest.ScenarioCredential:
		r.data = bytes.Replace(data, []byte("INVALID_ARGUMENT"), []byte(providertest.CredentialCanary), 1)
	}
	model, err := os.ReadFile("testdata/lite-model.json")
	if err != nil {
		return providertest.Subject{}, err
	}
	var metadata struct{ InputTokenLimit, OutputTokenLimit int }
	if err := json.Unmarshal(model, &metadata); err != nil {
		return providertest.Subject{}, err
	}
	caps := provider.Capabilities{Tools: true, ContextWindow: metadata.InputTokenLimit, MaxOutputTokens: metadata.OutputTokenLimit}
	client := NewWithModels(config.NewSecret(providertest.CredentialCanary), provider.HTTPClientConfig{MaxResponseBytes: limit}, map[string]provider.Capabilities{"contract-model": caps})
	client.client.Transport = r
	return providertest.Subject{Adapter: client, Observe: r.observe, ResponseLimit: limit, CapabilitiesWant: provider.Capabilities{Tools: true, ContextWindow: 1048576, MaxOutputTokens: 65536}}, nil
}

func TestFlashLiteQuotaCapture(t *testing.T) {
	data, err := os.ReadFile("testdata/error-429-quota.json")
	if err != nil {
		t.Fatal(err)
	}
	client := New(config.NewSecret(providertest.CredentialCanary), provider.HTTPClientConfig{})
	wire := &replay{status: http.StatusTooManyRequests, data: data}
	client.client.Transport = wire
	msg := provider.Message{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "quota probe"}}}
	response, err := client.ChatCompletion(t.Context(), &provider.Request{UpstreamModel: "gemini-3.1-flash-lite", Messages: []provider.Message{msg}})
	var failure *provider.Error
	if response != nil || !errors.As(err, &failure) || failure.Kind != provider.KindQuotaExceeded || failure.HTTPStatus != http.StatusTooManyRequests {
		t.Fatal("expected a quota rejection")
	}
	if failure.Retryable || failure.RetryAfter != 0 || failure.Code != "" || failure.Message != "" {
		t.Fatal("unexpected retry or upstream error details")
	}
	seen := wire.observe()
	if seen.Attempts != 1 || !seen.ConnectionClosed {
		t.Fatal("expected one closed attempt")
	}
}
