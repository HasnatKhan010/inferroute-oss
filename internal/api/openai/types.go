// Package openai contains the strict public OpenAI-compatible wire types.
package openai

import (
	"bytes"
	"encoding/json"
)

type ChatCompletionRequest struct {
	Model               string                     `json:"model"`
	Messages            []Message                  `json:"messages"`
	MaxTokens           *int                       `json:"max_tokens,omitempty"`
	MaxCompletionTokens *int                       `json:"max_completion_tokens,omitempty"`
	Temperature         *float64                   `json:"temperature,omitempty"`
	TopP                *float64                   `json:"top_p,omitempty"`
	N                   *int                       `json:"n,omitempty"`
	Stream              bool                       `json:"stream,omitempty"`
	Stop                json.RawMessage            `json:"stop,omitempty"`
	PresencePenalty     *float64                   `json:"presence_penalty,omitempty"`
	FrequencyPenalty    *float64                   `json:"frequency_penalty,omitempty"`
	Seed                *int                       `json:"seed,omitempty"`
	Tools               json.RawMessage            `json:"tools,omitempty"`
	ToolChoice          json.RawMessage            `json:"tool_choice,omitempty"`
	ResponseFormat      json.RawMessage            `json:"response_format,omitempty"`
	User                string                     `json:"user,omitempty"`
	Logprobs            json.RawMessage            `json:"logprobs,omitempty"`
	TopLogprobs         *int                       `json:"top_logprobs,omitempty"`
	Metadata            map[string]json.RawMessage `json:"metadata,omitempty"`
}

type Message struct {
	Role       string          `json:"role"`
	Content    json.RawMessage `json:"content"`
	Name       string          `json:"name,omitempty"`
	ToolCalls  json.RawMessage `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
}

func (m *Message) UnmarshalJSON(data []byte) error {
	type message Message
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var value message
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*m = Message(value)
	return nil
}
