package gemini

import (
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
)

type part struct {
	Call      *functionCall     `json:"functionCall,omitempty"`
	Result    *functionResponse `json:"functionResponse,omitempty"`
	Signature string            `json:"thoughtSignature,omitempty"`
	Text      string            `json:"text,omitempty"`
	Thought   bool              `json:"thought,omitempty"`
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
	Tools      []functions `json:"tools,omitempty"`
	ToolConfig *toolConfig `json:"toolConfig,omitempty"`
	Contents   []content   `json:"contents"`
	System     *content    `json:"systemInstruction,omitempty"`
	Config     generation  `json:"generationConfig,omitzero"`
}

func translate(req *provider.Request) ([]byte, error) {
	unsupported := &provider.Error{Kind: provider.KindUnsupported, Provider: name, Model: req.UpstreamModel}
	if req.Stream || req.ResponseFormat != nil || req.Seed != nil || req.PresencePenalty != nil || req.FrequencyPenalty != nil || len(req.ProviderParams) > 0 {
		return nil, unsupported
	}
	wire := request{Config: generation{MaxTokens: req.MaxTokens, Temperature: req.Temperature, TopP: req.TopP, Stop: req.Stop}}
	if err := wire.addTools(req); err != nil {
		return nil, err
	}
	if err := translateMessages(req, &wire); err != nil {
		return nil, err
	}
	data, err := json.Marshal(wire)
	if err != nil {
		return nil, &provider.Error{Kind: provider.KindInvalidRequest, Provider: name, Model: req.UpstreamModel}
	}
	return data, nil
}

type result struct {
	Feedback   struct{ BlockReason string } `json:"promptFeedback"`
	ID         string                       `json:"responseId"`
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
	if json.Unmarshal(body, &raw) != nil {
		return nil, malformed
	}
	if raw.Feedback.BlockReason != "" {
		return nil, failure(model, provider.KindContentFilter)
	}
	if len(raw.Candidates) != 1 {
		return nil, malformed
	}
	candidate := raw.Candidates[0]
	var finish provider.FinishReason
	switch candidate.Finish {
	case "STOP":
		finish = provider.FinishReasonStop
	case "MAX_TOKENS":
		finish = provider.FinishReasonLength
	case "SAFETY", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII", "RECITATION":
		return nil, &provider.Error{Kind: provider.KindContentFilter, Provider: name, Model: model}
	default:
		return nil, malformed
	}
	msg := provider.Message{Role: provider.RoleAssistant}
	for _, p := range candidate.Content.Parts {
		if p.Thought {
			continue
		}
		if p.Call != nil {
			tool, err := p.normalizedCall()
			if err != nil || len(msg.ToolCalls) > 0 {
				return nil, malformed
			}
			msg.ToolCalls = append(msg.ToolCalls, tool)
			finish = provider.FinishReasonToolCalls
		}
		if p.Text != "" {
			msg.Content = append(msg.Content, provider.ContentPart{Type: provider.PartTypeText, Text: p.Text})
		}
	}
	if len(msg.ToolCalls) == 0 && len(msg.Content) == 0 && finish != provider.FinishReasonLength {
		return nil, malformed
	}
	u := raw.Usage
	usage := provider.Usage{PromptTokens: u.Prompt, CompletionTokens: u.Output, TotalTokens: u.Total, CachedPromptTokens: u.Cached, ReasoningTokens: u.Thoughts, Source: provider.UsageSourceUnknown}
	if u.Total != nil {
		usage.Source = provider.UsageSourceReported
	}
	return &provider.Response{UpstreamID: raw.ID, UpstreamModel: model, Choices: []provider.Choice{{Message: msg, FinishReason: finish}}, Usage: usage}, nil
}
