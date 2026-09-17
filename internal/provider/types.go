package provider

import (
	"encoding/json"
	"time"
)

// Request is the normalized chat-completion request consumed by adapters.
type Request struct {
	RequestID     string
	UpstreamModel string
	LogicalModel  string

	Messages   []Message
	Tools      []Tool
	ToolChoice *ToolChoice

	MaxTokens        *int
	Temperature      *float64
	TopP             *float64
	Stop             []string
	PresencePenalty  *float64
	FrequencyPenalty *float64
	Seed             *int64
	ResponseFormat   *ResponseFormat
	Stream           bool
	IncludeUsage     bool

	ProviderParams map[string]any
	UserRef        string
}

// Role identifies a normalized chat message role.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is a normalized chat message.
type Message struct {
	Role       Role
	Content    []ContentPart
	Name       string
	ToolCalls  []ToolCall
	ToolCallID string
}

// PartType identifies a normalized content part.
type PartType string

const (
	PartTypeText     PartType = "text"
	PartTypeImageURL PartType = "image_url"
)

// ContentPart is one ordered item of message content.
type ContentPart struct {
	Type     PartType
	Text     string
	ImageURL *ImageURL
}

// ImageURL carries provider-normalized image input.
type ImageURL struct {
	URL    string
	Detail string
}

// Tool describes a callable tool declaration.
type Tool struct {
	Type     string
	Function ToolFunction
}

// ToolFunction describes a function tool.
type ToolFunction struct {
	Name        string
	Description string
	Parameters  json.RawMessage
}

// ToolChoice carries a normalized tool selection.
type ToolChoice struct {
	Type     string
	Function string
}

// ToolCall is a normalized assistant tool call.
type ToolCall struct {
	ID       string
	Type     string
	Function ToolCallFunction
}

// ToolCallFunction carries a normalized function call.
type ToolCallFunction struct {
	Name      string
	Arguments string
}

// ResponseFormat is a normalized response format request.
type ResponseFormat struct {
	Type       string
	JSONSchema json.RawMessage
}

// Response is the normalized non-streaming provider response.
type Response struct {
	UpstreamID    string
	UpstreamModel string
	Created       time.Time
	Choices       []Choice
	Usage         Usage
	Raw           json.RawMessage
}

// Choice is one normalized completion choice.
type Choice struct {
	Index        int
	Message      Message
	FinishReason FinishReason
	LogProbs     *LogProbs
}

// FinishReason names why a choice stopped.
type FinishReason string

const (
	FinishReasonStop          FinishReason = "stop"
	FinishReasonLength        FinishReason = "length"
	FinishReasonToolCalls     FinishReason = "tool_calls"
	FinishReasonContentFilter FinishReason = "content_filter"
	FinishReasonError         FinishReason = "error"
	FinishReasonUnknown       FinishReason = "unknown"
)

// LogProbs carries optional token log probabilities.
type LogProbs struct {
	Content []TokenLogProb
}

// TokenLogProb is one token probability entry.
type TokenLogProb struct {
	Token   string
	LogProb float64
}

// Usage is normalized token accounting.
type Usage struct {
	PromptTokens       *int
	CompletionTokens   *int
	TotalTokens        *int
	CachedPromptTokens *int
	ReasoningTokens    *int
	Source             UsageSource
}

// UsageSource identifies whether usage was reported, estimated, or unknown.
type UsageSource string

const (
	UsageSourceReported  UsageSource = "reported"
	UsageSourceEstimated UsageSource = "estimated"
	UsageSourceUnknown   UsageSource = "unknown"
)

// StreamEvent is one normalized streaming event.
type StreamEvent struct {
	Type          StreamEventType
	Index         int
	ContentDelta  string
	ToolCallDelta *ToolCallDelta
	FinishReason  FinishReason
	Usage         *Usage
}

// StreamEventType identifies the event shape.
type StreamEventType string

const (
	StreamEventDelta         StreamEventType = "delta"
	StreamEventToolCallDelta StreamEventType = "tool_call_delta"
	StreamEventUsage         StreamEventType = "usage"
	StreamEventDone          StreamEventType = "done"
)

// ToolCallDelta carries an incremental tool-call update.
type ToolCallDelta struct {
	ID        string
	Name      string
	Arguments string
}
