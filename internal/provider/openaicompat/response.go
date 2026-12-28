// Package openaicompat normalizes OpenAI-compatible Chat Completions responses.
package openaicompat

import (
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
)

// parseResponse handles one non-streaming text choice. Reject other shapes
// until their translation is verified rather than silently dropping tool calls.
func parseResponse(model string, body []byte) (*provider.Response, error) {
	var wire struct {
		ID      string
		Model   string
		Object  string
		Choices []struct {
			Index   int
			Finish  provider.FinishReason `json:"finish_reason"`
			Message struct {
				Role    provider.Role
				Content string
				Tools   []json.RawMessage `json:"tool_calls"`
			}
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
	if choice.Index != 0 || choice.Finish != provider.FinishReasonStop || msg.Role != provider.RoleAssistant || msg.Content == "" || len(msg.Tools) != 0 {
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
	normalized := provider.Message{Role: msg.Role, Content: []provider.ContentPart{{Type: provider.PartTypeText, Text: msg.Content}}}
	return &provider.Response{UpstreamID: wire.ID, UpstreamModel: wire.Model, Choices: []provider.Choice{{Message: normalized, FinishReason: choice.Finish}}, Usage: usage}, nil
}
