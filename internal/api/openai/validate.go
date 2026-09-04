package openai

import (
	"encoding/json"
	"inferroute/internal/apperr"
	"math"
)

func (r *ChatCompletionRequest) Validate() error {
	if r.Model == "" {
		return apperr.InvalidParam("model", "model is required.")
	}
	if len(r.Messages) == 0 {
		return apperr.MessagesEmpty()
	}
	if r.MaxTokens != nil && r.MaxCompletionTokens != nil {
		return apperr.InvalidParam("max_tokens", "max_tokens and max_completion_tokens cannot both be set.")
	}
	if r.Temperature != nil && (math.IsNaN(*r.Temperature) || math.IsInf(*r.Temperature, 0) || *r.Temperature < 0 || *r.Temperature > 2) {
		return apperr.InvalidParam("temperature", "temperature must be between 0 and 2.")
	}
	if r.TopP != nil && (*r.TopP <= 0 || *r.TopP > 1 || math.IsNaN(*r.TopP) || math.IsInf(*r.TopP, 0)) {
		return apperr.InvalidParam("top_p", "top_p must be greater than 0 and at most 1.")
	}
	if r.N != nil && *r.N != 1 {
		return apperr.UnsupportedParameter("n")
	}
	if r.Stream {
		return apperr.StreamingNotEnabled()
	}
	for _, message := range r.Messages {
		if message.Role != "system" && message.Role != "user" && message.Role != "assistant" && message.Role != "tool" && message.Role != "developer" {
			return apperr.InvalidRole("messages.role")
		}
		if len(message.Content) == 0 || string(message.Content) == "null" {
			return apperr.InvalidMessageContent("messages.content")
		}
		var text string
		if json.Unmarshal(message.Content, &text) != nil {
			var parts []struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(message.Content, &parts) != nil || len(parts) == 0 {
				return apperr.InvalidMessageContent("messages.content")
			}
			for _, part := range parts {
				if part.Type != "text" && part.Type != "image_url" {
					return apperr.InvalidMessageContent("messages.content")
				}
			}
		}
	}
	return nil
}
