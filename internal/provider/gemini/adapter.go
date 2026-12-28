// Package gemini translates non-streaming text requests for the native Gemini API.
package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"net/http"
	"regexp"
)

const name = "gemini"

var modelID = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]*$")

// Client makes one bounded attempt per request.
type Client struct {
	client *http.Client
	key    config.Secret
}

// New creates a native Gemini client with the shared outbound safeguards.
func New(key config.Secret, cfg provider.HTTPClientConfig) *Client {
	return &Client{client: provider.NewHTTPClient(cfg), key: key}
}

func (c *Client) Close() error {
	c.client.CloseIdleConnections()
	return nil
}

func (c *Client) ChatCompletion(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	if req == nil || !modelID.MatchString(req.UpstreamModel) || len(req.Messages) == 0 {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: name}
	}
	model := req.UpstreamModel
	if c.key.Reveal() == "" {
		return nil, &provider.Error{Kind: provider.KindAuth, Provider: name, Model: model}
	}
	payload, err := translate(req)
	if err != nil {
		return nil, err
	}
	endpoint := "https://generativelanguage.googleapis.com/v1beta/models/" + model + ":generateContent"
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, provider.ClassifyTransport(name, model, err)
	}
	call.Header.Set("Content-Type", "application/json")
	call.Header.Set("x-goog-api-key", c.key.Reveal())
	resp, err := c.client.Do(call) //nolint:bodyclose // ReadBoundedResponse below owns and closes the body on every path.
	if err != nil {
		return nil, provider.ClassifyTransport(name, model, err)
	}
	body, readErr := provider.ReadBoundedResponse(name, model, resp, 0)
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, provider.ClassifyHTTP(name, model, resp.StatusCode, "", "", 0)
	}
	return parseResponse(model, body)
}

type part struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

type generation struct {
	MaxTokens   *int     `json:"maxOutputTokens,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"topP,omitempty"`
	Stop        []string `json:"stopSequences,omitempty"`
}

type request struct {
	Contents []content  `json:"contents"`
	System   *content   `json:"systemInstruction,omitempty"`
	Config   generation `json:"generationConfig,omitzero"`
}

func translate(req *provider.Request) ([]byte, error) {
	unsupported := &provider.Error{Kind: provider.KindUnsupported, Provider: name, Model: req.UpstreamModel}
	if req.Stream || len(req.Tools) > 0 || req.ToolChoice != nil || req.ResponseFormat != nil || req.Seed != nil || req.PresencePenalty != nil || req.FrequencyPenalty != nil || len(req.ProviderParams) > 0 {
		return nil, unsupported
	}
	wire := request{Config: generation{MaxTokens: req.MaxTokens, Temperature: req.Temperature, TopP: req.TopP, Stop: req.Stop}}
	for _, msg := range req.Messages {
		if len(msg.Content) == 0 || len(msg.ToolCalls) > 0 || msg.ToolCallID != "" || msg.Name != "" {
			return nil, unsupported
		}
		var item content
		for _, p := range msg.Content {
			if p.Type != provider.PartTypeText {
				return nil, unsupported
			}
			item.Parts = append(item.Parts, part{Text: p.Text})
		}
		switch msg.Role {
		case provider.RoleSystem:
			if len(wire.Contents) > 0 || wire.System != nil {
				return nil, unsupported
			}
			wire.System = &item
			continue
		case provider.RoleAssistant:
			item.Role = "model"
		case provider.RoleUser:
			item.Role = "user"
		default:
			return nil, unsupported
		}
		wire.Contents = append(wire.Contents, item)
	}
	if len(wire.Contents) == 0 {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: name, Model: req.UpstreamModel}
	}
	data, err := json.Marshal(wire)
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: name, Model: req.UpstreamModel}
	}
	return data, nil
}

type result struct {
	ID         string `json:"responseId"`
	Candidates []struct {
		Content content `json:"content"`
		Finish  string  `json:"finishReason"`
	} `json:"candidates"`
	Usage struct {
		Prompt   *int `json:"promptTokenCount"`
		Output   *int `json:"candidatesTokenCount"`
		Total    *int `json:"totalTokenCount"`
		Cached   *int `json:"cachedContentTokenCount"`
		Thoughts *int `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
}

func parseResponse(model string, body []byte) (*provider.Response, error) {
	var raw result
	malformed := provider.ClassifyMalformedResponse(name, model, errors.New("invalid Gemini text response"))
	if json.Unmarshal(body, &raw) != nil || len(raw.Candidates) != 1 {
		return nil, malformed
	}
	candidate := raw.Candidates[0]
	var finish provider.FinishReason
	switch candidate.Finish {
	case "STOP":
		finish = provider.FinishReasonStop
	case "MAX_TOKENS":
		finish = provider.FinishReasonLength
	case "SAFETY":
		return nil, &provider.Error{Kind: provider.KindContentFilter, Provider: name, Model: model}
	default:
		return nil, malformed
	}
	msg := provider.Message{Role: provider.RoleAssistant}
	for _, p := range candidate.Content.Parts {
		if !p.Thought && p.Text != "" {
			msg.Content = append(msg.Content, provider.ContentPart{Type: provider.PartTypeText, Text: p.Text})
		}
	}
	if len(msg.Content) == 0 && finish != provider.FinishReasonLength {
		return nil, malformed
	}
	u := raw.Usage
	usage := provider.Usage{PromptTokens: u.Prompt, CompletionTokens: u.Output, TotalTokens: u.Total, CachedPromptTokens: u.Cached, ReasoningTokens: u.Thoughts, Source: provider.UsageSourceUnknown}
	if u.Total != nil {
		usage.Source = provider.UsageSourceReported
	}
	return &provider.Response{UpstreamID: raw.ID, UpstreamModel: model, Choices: []provider.Choice{{Message: msg, FinishReason: finish}}, Usage: usage}, nil
}
