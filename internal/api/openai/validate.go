package openai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"inferroute/internal/apperr"
	"math"
	"net/url"
	"regexp"
)

var toolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

const (
	roleAssistant    = "assistant"
	toolTypeFunction = "function"
)

func (r *ChatCompletionRequest) Validate() error {
	if r.Model == "" {
		return apperr.MissingParameter("model")
	}
	if len(r.Messages) == 0 {
		return apperr.MessagesEmpty()
	}
	if r.MaxTokens != nil && r.MaxCompletionTokens != nil {
		return apperr.InvalidParam("max_tokens", "max_tokens and max_completion_tokens cannot both be set.")
	}
	if r.MaxTokens != nil && *r.MaxTokens < 1 {
		return apperr.InvalidParam("max_tokens", "max_tokens must be at least 1.")
	}
	if r.MaxCompletionTokens != nil && *r.MaxCompletionTokens < 1 {
		return apperr.InvalidParam("max_completion_tokens", "max_completion_tokens must be at least 1.")
	}
	if invalidFloat(r.Temperature, 0, 2, true) {
		return apperr.InvalidParam("temperature", "temperature must be between 0 and 2.")
	}
	if invalidFloat(r.TopP, 0, 1, false) {
		return apperr.InvalidParam("top_p", "top_p must be greater than 0 and at most 1.")
	}
	if invalidFloat(r.PresencePenalty, -2, 2, true) {
		return apperr.InvalidParam("presence_penalty", "presence_penalty must be between -2 and 2.")
	}
	if invalidFloat(r.FrequencyPenalty, -2, 2, true) {
		return apperr.InvalidParam("frequency_penalty", "frequency_penalty must be between -2 and 2.")
	}
	if r.N != nil && *r.N != 1 {
		return apperr.UnsupportedParameter("n")
	}
	if r.Stream != nil && *r.Stream {
		return apperr.StreamingNotEnabled()
	}
	if r.StreamOptions != nil && (r.Stream == nil || !*r.Stream) {
		return apperr.InvalidParam("stream_options", "stream_options requires stream=true.")
	}
	if r.TopLogprobs != nil && (*r.TopLogprobs < 0 || *r.TopLogprobs > 20) {
		return apperr.InvalidParam("top_logprobs", "top_logprobs must be between 0 and 20.")
	}
	if r.TopLogprobs != nil && (r.Logprobs == nil || !*r.Logprobs) {
		return apperr.InvalidParam("top_logprobs", "top_logprobs requires logprobs=true.")
	}
	if param := r.unsupportedParameter(); param != "" {
		return apperr.UnsupportedParameter(param)
	}
	if err := validateStop(r.Stop); err != nil {
		return err
	}
	for i := range r.Messages {
		if err := validateMessage(i, &r.Messages[i]); err != nil {
			return err
		}
	}
	for i := range r.Tools {
		if err := validateTool(fmt.Sprintf("tools[%d]", i), &r.Tools[i]); err != nil {
			return err
		}
	}
	if err := validateToolChoice(r.ToolChoice); err != nil {
		return err
	}
	return validateResponseFormat(r.ResponseFormat)
}

func invalidFloat(value *float64, minimum, maximum float64, minimumInclusive bool) bool {
	if value == nil {
		return false
	}
	if math.IsNaN(*value) || math.IsInf(*value, 0) || *value > maximum {
		return true
	}
	if minimumInclusive {
		return *value < minimum
	}
	return *value <= minimum
}

func (r *ChatCompletionRequest) unsupportedParameter() string {
	fields := []struct {
		name string
		raw  json.RawMessage
	}{
		{"logit_bias", r.LogitBias},
		{"functions", r.Functions},
		{"function_call", r.FunctionCall},
		{"service_tier", r.ServiceTier},
		{"store", r.Store},
		{"prediction", r.Prediction},
		{"audio", r.Audio},
		{"modalities", r.Modalities},
		{"reasoning_effort", r.ReasoningEffort},
		{"previous_response_id", r.PreviousResponseID},
	}
	for _, field := range fields {
		if field.raw != nil {
			return field.name
		}
	}
	return ""
}

func validateMessage(index int, message *Message) error {
	base := fmt.Sprintf("messages[%d]", index)
	switch message.Role {
	case "system", "user", roleAssistant, "tool", "developer":
	default:
		return apperr.InvalidRole(base + ".role")
	}
	if message.Role == "tool" && message.ToolCallID == "" {
		return apperr.InvalidParam(base+".tool_call_id", "tool_call_id is required for tool messages.")
	}
	if len(message.ToolCalls) > 0 && message.Role != roleAssistant {
		return apperr.InvalidParam(base+".tool_calls", "tool_calls are valid only for assistant messages.")
	}
	for i := range message.ToolCalls {
		call := &message.ToolCalls[i]
		param := fmt.Sprintf("%s.tool_calls[%d]", base, i)
		if call.ID == "" || call.Type != toolTypeFunction || !toolNamePattern.MatchString(call.Function.Name) || call.Function.Arguments == "" {
			return apperr.InvalidToolDefinition(param)
		}
	}
	if bytes.Equal(bytes.TrimSpace(message.Content), []byte("null")) && message.Role == roleAssistant && len(message.ToolCalls) > 0 {
		return nil
	}
	return validateContent(base+".content", message.Content)
}

func validateContent(param string, raw json.RawMessage) error {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return apperr.InvalidMessageContent(param)
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return nil
	}
	var parts []ContentPart
	if err := decodeStrict(raw, &parts); err != nil {
		if field, ok := unknownField(err); ok {
			return apperr.UnknownParameter(param + "." + field)
		}
		return apperr.InvalidMessageContent(param)
	}
	if len(parts) == 0 {
		return apperr.InvalidMessageContent(param)
	}
	for i, part := range parts {
		partParam := fmt.Sprintf("%s[%d]", param, i)
		switch part.Type {
		case "text":
			if part.Text == nil || part.ImageURL != nil {
				return apperr.InvalidMessageContent(partParam + ".text")
			}
		case "image_url":
			if part.ImageURL == nil || part.Text != nil || !validImageURL(part.ImageURL) {
				return apperr.InvalidMessageContent(partParam + ".image_url")
			}
		default:
			return apperr.InvalidMessageContent(partParam + ".type")
		}
	}
	return nil
}

func validImageURL(image *ImageURL) bool {
	parsed, err := url.Parse(image.URL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	return image.Detail == "" || image.Detail == "auto" || image.Detail == "low" || image.Detail == "high"
}

func validateStop(raw json.RawMessage) error {
	if raw == nil {
		return nil
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return nil
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil || len(many) == 0 {
		return apperr.InvalidParam("stop", "stop must be a string or a non-empty array of strings.")
	}
	return nil
}

func validateTool(param string, tool *Tool) error {
	if tool.Type != toolTypeFunction || !toolNamePattern.MatchString(tool.Function.Name) {
		return apperr.InvalidToolDefinition(param)
	}
	if len(tool.Function.Parameters) == 0 {
		return apperr.InvalidToolDefinition(param + ".function.parameters")
	}
	var schema map[string]json.RawMessage
	if json.Unmarshal(tool.Function.Parameters, &schema) != nil {
		return apperr.InvalidToolDefinition(param + ".function.parameters")
	}
	return nil
}

func validateToolChoice(raw json.RawMessage) error {
	if raw == nil {
		return nil
	}
	var choice string
	if json.Unmarshal(raw, &choice) == nil {
		if choice == "none" || choice == "auto" || choice == "required" {
			return nil
		}
		return apperr.InvalidParam("tool_choice", "Invalid tool_choice value.")
	}
	var named struct {
		Type     string `json:"type"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if decodeStrict(raw, &named) != nil || named.Type != toolTypeFunction || !toolNamePattern.MatchString(named.Function.Name) {
		return apperr.InvalidParam("tool_choice", "Invalid tool_choice object.")
	}
	return nil
}

func validateResponseFormat(format *ResponseFormat) error {
	if format == nil {
		return nil
	}
	switch format.Type {
	case "text", "json_object":
		if format.JSONSchema != nil {
			return apperr.InvalidResponseFormat("response_format")
		}
	case "json_schema":
		if format.JSONSchema == nil || format.JSONSchema.Name == "" || len(format.JSONSchema.Schema) == 0 {
			return apperr.InvalidResponseFormat("response_format.json_schema")
		}
		var schema map[string]json.RawMessage
		if json.Unmarshal(format.JSONSchema.Schema, &schema) != nil {
			return apperr.InvalidResponseFormat("response_format.json_schema.schema")
		}
	default:
		return apperr.InvalidResponseFormat("response_format.type")
	}
	return nil
}
