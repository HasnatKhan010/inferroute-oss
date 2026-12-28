// Package openaicompat normalizes OpenAI-compatible Chat Completions responses.
package openaicompat

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
	"strings"
)

func parseResponse(model string, body []byte) (*provider.Response, error) {
	var wire struct {
		ID      string
		Model   string
		Object  string
		Choices []struct {
			Index   int
			Finish  provider.FinishReason `json:"finish_reason"`
			Message message
		}
		Usage struct {
			Prompt     *int `json:"prompt_tokens"`
			Completion *int `json:"completion_tokens"`
			Total      *int `json:"total_tokens"`
		}
	}
	malformed := provider.ClassifyMalformedResponse("openai_compatible", model, errors.New("invalid chat completion"))
	if json.Unmarshal(body, &wire) != nil || wire.Object != "chat.completion" || len(wire.Choices) != 1 || wire.Model == "" {
		return nil, malformed
	}
	choice := wire.Choices[0]
	msg := choice.Message
	if choice.Index != 0 || msg.Role != provider.RoleAssistant {
		return nil, malformed
	}
	normalized := provider.Message{Role: msg.Role}
	if msg.Content != "" {
		normalized.Content = []provider.ContentPart{{Type: provider.PartTypeText, Text: msg.Content}}
	}
	if len(msg.Calls) > 0 && choice.Finish != provider.FinishReasonToolCalls {
		return nil, malformed
	}
	switch choice.Finish {
	case provider.FinishReasonStop:
		if msg.Content == "" {
			return nil, malformed
		}
	case provider.FinishReasonLength:
	case provider.FinishReasonToolCalls:
		if len(msg.Calls) != 1 {
			return nil, malformed
		}
		t := msg.Calls[0]
		var args map[string]json.RawMessage
		if t.ID == "" || t.Type != functionType || t.Function.Name == "" || json.Unmarshal([]byte(t.Function.Arguments), &args) != nil || args == nil {
			return nil, malformed
		}
		var sig string
		if t.Extra != nil {
			sig = t.Extra.Google.Signature
		}
		if sig != "" || strings.HasPrefix(t.ID, prefix) {
			t.ID = prefix + base64.RawURLEncoding.EncodeToString([]byte(t.ID)) + ":" + sig
		}
		encoded, err := json.Marshal(args)
		if err != nil {
			return nil, malformed
		}
		normalized.ToolCalls = []provider.ToolCall{{ID: t.ID, Type: t.Type, Function: provider.ToolCallFunction{Name: t.Function.Name, Arguments: string(encoded)}}}
	case "content_filter":
		return nil, failure(model, provider.KindContentFilter)
	default:
		return nil, malformed
	}
	u := wire.Usage
	usage := provider.Usage{PromptTokens: u.Prompt, CompletionTokens: u.Completion, TotalTokens: u.Total, Source: provider.UsageSourceUnknown}
	for _, n := range []*int{u.Prompt, u.Completion, u.Total} {
		if n != nil && *n < 0 {
			return nil, malformed
		}
	}
	if u.Total != nil {
		usage.Source = provider.UsageSourceReported
	}

	return &provider.Response{UpstreamID: wire.ID, UpstreamModel: wire.Model, Choices: []provider.Choice{{Message: normalized, FinishReason: choice.Finish}}, Usage: usage}, nil
}
