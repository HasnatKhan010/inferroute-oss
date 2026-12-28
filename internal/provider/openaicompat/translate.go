package openaicompat

import (
	"encoding/base64"
	"encoding/json"
	"inferroute/internal/provider"
	"strings"
)

const (
	functionType = "function"
	prefix       = "ircc:"
)

type function struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
	Arguments   string          `json:"arguments,omitempty"`
}
type (
	extra struct {
		Google struct {
			Signature string `json:"thought_signature"`
		} `json:"google"`
	}
	call struct {
		ID       string   `json:"id,omitempty"`
		Type     string   `json:"type"`
		Function function `json:"function"`
		Extra    *extra   `json:"extra_content,omitempty"`
	}
)

type message struct {
	Role    provider.Role `json:"role"`
	Name    string        `json:"name,omitempty"`
	Content string        `json:"content,omitempty"`
	Calls   []call        `json:"tool_calls,omitempty"`
	Result  string        `json:"tool_call_id,omitempty"`
}
type request struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
	Tools    []call    `json:"tools,omitempty"`
	Choice   any       `json:"tool_choice,omitempty"`
	Max      *int      `json:"max_tokens,omitempty"`
	Temp     *float64  `json:"temperature,omitempty"`
	Top      *float64  `json:"top_p,omitempty"`
	Stop     []string  `json:"stop,omitempty"`
}

func decodeID(id string) (string, *extra) {
	encoded, ok := strings.CutPrefix(id, prefix)
	if !ok {
		return id, nil
	}
	raw, sig, found := strings.Cut(encoded, ":")
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if !found || err != nil {
		return "", nil
	}
	if sig == "" {
		return string(data), nil
	}
	var x extra
	x.Google.Signature = sig
	return string(data), &x
}

func translate(r *provider.Request) ([]byte, error) {
	unsupported := failure(r.UpstreamModel, provider.KindUnsupported)
	invalid := failure(r.UpstreamModel, provider.KindInvalidRequest)
	if r.Stream || r.IncludeUsage || r.ResponseFormat != nil || r.Seed != nil || r.PresencePenalty != nil || r.FrequencyPenalty != nil || len(r.ProviderParams) > 0 {
		return nil, unsupported
	}
	w := request{Model: r.UpstreamModel, Max: r.MaxTokens, Temp: r.Temperature, Top: r.TopP, Stop: r.Stop}
	for _, tool := range r.Tools {
		f := tool.Function
		if tool.Type != functionType || f.Name == "" {
			return nil, invalid
		}
		w.Tools = append(w.Tools, call{Type: functionType, Function: function{Name: f.Name, Description: f.Description, Parameters: f.Parameters}})
	}
	if ch := r.ToolChoice; ch != nil {
		switch ch.Type {
		case "none", "auto", "required":
			w.Choice = ch.Type
		case functionType:
			if ch.Function == "" {
				return nil, invalid
			}
			w.Choice = call{Type: functionType, Function: function{Name: ch.Function}}
		default:
			return nil, invalid
		}
	}
	var pending string
	for _, m := range r.Messages {
		out := message{Role: m.Role, Name: m.Name}
		if len(m.Content) > 1 || len(m.ToolCalls) > 1 {
			return nil, unsupported
		}
		if len(m.Content) == 1 {
			if m.Content[0].Type != provider.PartTypeText {
				return nil, unsupported
			}
			out.Content = m.Content[0].Text
		}
		if m.Role == provider.RoleTool {
			if pending == "" || pending != m.ToolCallID {
				return nil, invalid
			}
			out.Result, _ = decodeID(pending)
			pending = ""
		} else if pending != "" || m.ToolCallID != "" || (m.Role != provider.RoleUser && m.Role != provider.RoleSystem && m.Role != provider.RoleAssistant) {
			return nil, invalid
		}
		if len(m.ToolCalls) == 1 {
			t := m.ToolCalls[0]
			id, x := decodeID(t.ID)
			if m.Role != provider.RoleAssistant || id == "" || t.Type != functionType || t.Function.Name == "" || !json.Valid([]byte(t.Function.Arguments)) {
				return nil, invalid
			}
			pending = t.ID
			out.Calls = []call{{Type: t.Type, ID: id, Extra: x, Function: function{Name: t.Function.Name, Arguments: t.Function.Arguments}}}
		} else if out.Content == "" {
			return nil, invalid
		}
		w.Messages = append(w.Messages, out)
	}
	if pending != "" {
		return nil, invalid
	}
	data, err := json.Marshal(w)
	if err != nil {
		return nil, invalid
	}
	return data, nil
}
