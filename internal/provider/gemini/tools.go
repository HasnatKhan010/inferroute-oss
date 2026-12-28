package gemini

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
	"strings"
)

const functionType = "function"

type functionCall struct {
	ID   string                     `json:"id"`
	Name string                     `json:"name"`
	Args map[string]json.RawMessage `json:"args"`
}
type functionResponse struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Response map[string]string `json:"response"`
}
type declaration struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}
type functions struct {
	Declarations []declaration `json:"functionDeclarations"`
}
type calling struct {
	Mode  string   `json:"mode"`
	Names []string `json:"allowedFunctionNames,omitempty"`
}
type toolConfig struct {
	Calling calling `json:"functionCallingConfig"`
}

func (r *request) addTools(req *provider.Request) error {
	invalid := failure(req.UpstreamModel, provider.KindInvalidRequest)
	var methods functions
	for _, tool := range req.Tools {
		fn := tool.Function
		if tool.Type != functionType || fn.Name == "" {
			return invalid
		}
		methods.Declarations = append(methods.Declarations, declaration{Name: fn.Name, Description: fn.Description, Parameters: fn.Parameters})
	}
	if len(methods.Declarations) > 0 {
		r.Tools = []functions{methods}
	}
	if req.ToolChoice == nil {
		return nil
	}
	var policy calling
	switch req.ToolChoice.Type {
	case "none":
		policy.Mode = "NONE"
	case "auto":
		policy.Mode = "AUTO"
	case "required":
		policy.Mode = "ANY"
	case functionType:
		if req.ToolChoice.Function == "" {
			return invalid
		}
		policy.Mode = "ANY"
		policy.Names = []string{req.ToolChoice.Function}
	default:
		return invalid
	}
	r.ToolConfig = &toolConfig{Calling: policy}
	return nil
}

// Preserve the opaque signature on the call itself so concurrent conversations need no shared cache.
func (p part) normalizedCall() (provider.ToolCall, error) {
	call := p.Call
	if call.Name == "" || call.ID == "" || call.Args == nil {
		return provider.ToolCall{}, errors.New("invalid function call")
	}
	args, err := json.Marshal(call.Args)
	if err != nil {
		return provider.ToolCall{}, err
	}
	id := call.ID
	if p.Signature != "" || strings.HasPrefix(id, "gemini:") {
		id = "gemini:" + base64.RawURLEncoding.EncodeToString([]byte(id)) + ":" + p.Signature
	}
	return provider.ToolCall{ID: id, Type: functionType, Function: provider.ToolCallFunction{Name: call.Name, Arguments: string(args)}}, nil
}

func nativeCall(tool provider.ToolCall) (part, bool) {
	id := tool.ID
	var signature string
	if encoded, ok := strings.CutPrefix(id, "gemini:"); ok {
		key, sig, found := strings.Cut(encoded, ":")
		raw, err := base64.RawURLEncoding.DecodeString(key)
		if !found || err != nil {
			return part{}, false
		}
		id, signature = string(raw), sig
	}
	call := &functionCall{ID: id, Name: tool.Function.Name}
	if id == "" || tool.Type != functionType || call.Name == "" || json.Unmarshal([]byte(tool.Function.Arguments), &call.Args) != nil || call.Args == nil {
		return part{}, false
	}
	return part{Call: call, Signature: signature}, true
}

func translateMessages(req *provider.Request, wire *request) error {
	invalid := failure(req.UpstreamModel, provider.KindInvalidRequest)
	unsupported := failure(req.UpstreamModel, provider.KindUnsupported)
	pending := make(map[string]*functionCall)
	for _, msg := range req.Messages {
		if msg.Name != "" || (msg.Role != provider.RoleTool && msg.ToolCallID != "") {
			return unsupported
		}
		if msg.Role == provider.RoleTool {
			call := pending[msg.ToolCallID]
			if call == nil || len(msg.Content) != 1 || msg.Content[0].Type != provider.PartTypeText || len(msg.ToolCalls) > 0 {
				return invalid
			}
			result := functionResponse{ID: call.ID, Name: call.Name, Response: map[string]string{"result": msg.Content[0].Text}}
			wire.Contents = append(wire.Contents, content{Role: "user", Parts: []part{{Result: &result}}})
			delete(pending, msg.ToolCallID)
			continue
		}
		var item content
		for _, p := range msg.Content {
			if p.Type != provider.PartTypeText {
				return unsupported
			}
			item.Parts = append(item.Parts, part{Text: p.Text})
		}
		if len(pending) > 0 || (len(msg.ToolCalls) > 0 && msg.Role != provider.RoleAssistant) {
			return invalid
		}
		if len(msg.ToolCalls) > 1 {
			return unsupported
		}
		for _, tool := range msg.ToolCalls {
			p, ok := nativeCall(tool)
			if !ok {
				return invalid
			}
			pending[tool.ID] = p.Call
			item.Parts = append(item.Parts, p)
		}
		if len(item.Parts) == 0 {
			return unsupported
		}
		switch msg.Role {
		case provider.RoleSystem:
			if len(wire.Contents) > 0 || wire.System != nil {
				return unsupported
			}
			wire.System = &item
			continue
		case provider.RoleAssistant:
			item.Role = "model"
		case provider.RoleUser:
			item.Role = "user"
		default:
			return unsupported
		}
		wire.Contents = append(wire.Contents, item)
	}
	if len(wire.Contents) == 0 || len(pending) > 0 {
		return invalid
	}
	return nil
}
