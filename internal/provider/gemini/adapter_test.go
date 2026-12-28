package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"inferroute/internal/provider/providertest"
	"net/http"
	"os"
	"testing"
)

type observedBody struct {
	*bytes.Reader
	closed bool
}

func (b *observedBody) Close() error {
	b.closed = true
	return nil
}

type captureTransport struct {
	response *observedBody
	status   int
	body     []byte
	calls    int
}

func (c *captureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls++
	defer func() {
		if err := r.Body.Close(); err != nil {
			return
		}
	}()
	var wire request
	if json.NewDecoder(r.Body).Decode(&wire) != nil || r.Method != http.MethodPost || r.URL.Host != "generativelanguage.googleapis.com" || r.URL.Path != "/v1beta/models/gemini-3.8-flash:generateContent" || r.URL.RawQuery != "" || r.Header.Get("x-goog-api-key") != providertest.CredentialCanary || len(wire.Contents) != 1 || wire.Contents[0].Role != "user" {
		return nil, errors.New("unexpected wire request")
	}
	if c.status == 0 {
		c.status = http.StatusOK
	}
	c.response = &observedBody{Reader: bytes.NewReader(c.body)}
	return &http.Response{StatusCode: c.status, Body: c.response}, nil
}

func TestRecordedCompletion(t *testing.T) {
	data, err := os.ReadFile("testdata/success.json")
	if err != nil {
		t.Fatal(err)
	}
	c := New(config.NewSecret(providertest.CredentialCanary), provider.HTTPClientConfig{})
	transport := &captureTransport{body: data}
	c.client.Transport = transport
	msg := provider.Message{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "test"}}}
	req := &provider.Request{UpstreamModel: "gemini-3.8-flash", Messages: []provider.Message{msg}}
	resp, err := c.ChatCompletion(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !transport.response.closed {
		t.Fatal("success body left open")
	}
	if transport.calls != 1 || len(resp.Choices) != 1 || resp.Choices[0].FinishReason != provider.FinishReasonStop || resp.Choices[0].Message.Content[0].Text != "contract response" {
		t.Fatal("unexpected normalized choice")
	}
	usage := resp.Usage
	if usage.Source != provider.UsageSourceReported || *usage.PromptTokens != 4 || *usage.CompletionTokens != 1 || *usage.ReasoningTokens != 26 || *usage.TotalTokens != 31 {
		t.Fatal("reported usage mismatch")
	}
	req.UpstreamModel = "../other"
	if _, err = c.ChatCompletion(context.Background(), req); err == nil || transport.calls != 1 {
		t.Fatal("invalid model reached transport")
	}
	if err = c.Close(); err != nil {
		t.Fatal(err)
	}
}

func FuzzGeminiResponse(f *testing.F) {
	providertest.FuzzResponseParser(f, func(data []byte) {
		if _, err := parseResponse("test", data); err != nil {
			return
		}
	})
}

func TestTextTranslation(t *testing.T) {
	req := &provider.Request{}
	for _, role := range []provider.Role{provider.RoleSystem, provider.RoleUser, provider.RoleAssistant, provider.RoleUser} {
		req.Messages = append(req.Messages, provider.Message{Role: role, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: string(role)}}})
	}
	data, err := translate(req)
	if err != nil {
		t.Fatal(err)
	}
	var wire request
	if json.Unmarshal(data, &wire) != nil || wire.System == nil || len(wire.Contents) != 3 || wire.Contents[1].Role != "model" || bytes.Contains(data, []byte("generationConfig")) {
		t.Fatal("incorrect system, multi-turn or unset parameter translation")
	}
	zero := 0.0
	req.Temperature = &zero
	data, err = translate(req)
	if err != nil || !bytes.Contains(data, []byte(`"temperature":0`)) {
		t.Fatal("explicit zero temperature lost")
	}
	req.Messages[1].Content[0].Type = provider.PartTypeImageURL
	if _, err = translate(req); err == nil {
		t.Fatal("image silently discarded")
	}
	req.Stream = true
	if _, err = translate(req); err == nil {
		t.Fatal("stream treated as text")
	}
}

func TestTruncatedCapture(t *testing.T) {
	data, err := os.ReadFile("testdata/success.json")
	if err != nil {
		t.Fatal(err)
	}
	_, err = parseResponse("test", data[:len(data)/2])
	var normalized *provider.Error
	if !errors.As(err, &normalized) || normalized.Kind != provider.KindMalformedResponse {
		t.Fatal("expected normalized malformed response")
	}
}

func TestFailurePaths(t *testing.T) {
	ctx := context.Background()
	client := New(config.NewSecret(""), provider.HTTPClientConfig{})
	msg := provider.Message{Role: provider.RoleUser, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: "test"}}}
	req := &provider.Request{UpstreamModel: "gemini-3.8-flash", Messages: []provider.Message{msg}}
	check := func(kind provider.Kind) {
		t.Helper()
		_, err := client.ChatCompletion(ctx, req)
		var pe *provider.Error
		if !errors.As(err, &pe) || pe.Kind != kind {
			t.Fatalf("expected %v, got %v", kind, err)
		}
	}
	check(provider.KindAuth)
	client.key = config.NewSecret(providertest.CredentialCanary)
	tr := &captureTransport{status: http.StatusServiceUnavailable}
	client.client.Transport = tr
	check(provider.KindOverloaded)
	if !tr.response.closed {
		t.Fatal("error body left open")
	}
	tr.status = http.StatusTooManyRequests
	check(provider.KindRateLimit)
	client.key = config.NewSecret("invalid-for-test")
	check(provider.KindNetwork)
	req.Messages[0].Role = provider.RoleSystem
	check(provider.KindInvalidRequest)
	req.Messages = append(req.Messages, msg)
	req.Messages[1].Role = provider.RoleSystem
	check(provider.KindUnsupported)
	req.Messages[1].Role = provider.RoleTool
	check(provider.KindInvalidRequest)
	req.Messages[1].Content = nil
	check(provider.KindInvalidRequest)
	if tr.calls != 3 {
		t.Fatal("unexpected attempt count")
	}
}
