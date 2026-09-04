package openai

import (
	"encoding/json"
	"inferroute/internal/apperr"
	"testing"
)

func TestDocumentedRequestShapes(t *testing.T) {
	t.Parallel()
	valid := []string{
		`{"model":"x","messages":[{"role":"user","content":[{"type":"text","text":"hello"},{"type":"image_url","image_url":{"url":"https://example.test/a.png","detail":"low"}}]}]}`,
		`{"model":"x","messages":[{"role":"assistant","content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup-1","arguments":"{}"}}]}]}`,
		`{"model":"x","messages":[{"role":"tool","content":"done","tool_call_id":"call_1"}],"max_tokens":1,"temperature":0,"top_p":1,"presence_penalty":-2,"frequency_penalty":2,"n":1,"stream":false,"stop":["a","b"],"logprobs":true,"top_logprobs":20}`,
		`{"model":"x","messages":[{"role":"user","content":"x"}],"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object","custom_keyword":true}}}],"tool_choice":{"type":"function","function":{"name":"lookup"}},"response_format":{"type":"json_schema","json_schema":{"name":"answer","schema":{"type":"object"},"strict":true}}}`,
	}
	for _, body := range valid {
		request, err := Decode([]byte(body), 32)
		if err != nil {
			t.Fatalf("Decode(%s): %v", body, err)
		}
		if err := request.Validate(); err != nil {
			t.Fatalf("Validate(%s): %v", body, err)
		}
	}
}

func TestDocumentedRequestRejections(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, fields, code, param string
	}{
		{"max_tokens_zero", `"max_tokens":0`, invalidValueCode, "max_tokens"},
		{"max_completion_tokens_zero", `"max_completion_tokens":0`, invalidValueCode, "max_completion_tokens"},
		{"presence_penalty", `"presence_penalty":2.1`, invalidValueCode, "presence_penalty"},
		{"frequency_penalty", `"frequency_penalty":-2.1`, invalidValueCode, "frequency_penalty"},
		{"stream_options_without_stream", `"stream_options":{"include_usage":true}`, invalidValueCode, "stream_options"},
		{"top_logprobs_range", `"logprobs":true,"top_logprobs":21`, invalidValueCode, "top_logprobs"},
		{"top_logprobs_dependency", `"top_logprobs":1`, invalidValueCode, "top_logprobs"},
		{"stop_shape", `"stop":42`, invalidValueCode, "stop"},
		{"invalid_tool", `"tools":[{"type":"function","function":{"name":"bad name","parameters":{}}}]`, "invalid_tool_definition", "tools[0]"},
		{"invalid_tool_choice", `"tool_choice":{"type":"function","function":{"name":"bad name"}}`, invalidValueCode, "tool_choice"},
		{"invalid_response_format", `"response_format":{"type":"json_schema"}`, "invalid_response_format", "response_format.json_schema"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := `{"model":"x","messages":[{"role":"user","content":"x"}],` + tc.fields + `}`
			request, err := Decode([]byte(body), 32)
			if err == nil {
				err = request.Validate()
			}
			assertCanonical(t, err, tc.code, tc.param)
		})
	}
}

func TestEveryKnownUnsupportedField(t *testing.T) {
	t.Parallel()
	fields := []string{"logit_bias", "functions", "function_call", "service_tier", "store", "prediction", "audio", "modalities", "reasoning_effort", "previous_response_id"}
	for _, field := range fields {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			body := `{"model":"x","messages":[{"role":"user","content":"x"}],"` + field + `":null}`
			request, err := Decode([]byte(body), 32)
			if err == nil {
				err = request.Validate()
			}
			assertCanonical(t, err, "unsupported_parameter", field)
		})
	}
}

func TestNestedUnknownFieldIsNamed(t *testing.T) {
	t.Parallel()
	body := `{"model":"x","messages":[{"role":"user","content":[{"type":"text","text":"x","typo":true}]}]}`
	request, err := Decode([]byte(body), 32)
	if err == nil {
		err = request.Validate()
	}
	assertCanonical(t, err, "unknown_parameter", "messages[0].content.typo")
}

func TestPointerScalarsAndResponseShape(t *testing.T) {
	t.Parallel()
	request, err := Decode([]byte(`{"model":"x","messages":[{"role":"user","content":"x"}],"stream":false,"logprobs":false,"n":0}`), 32)
	if err != nil || request.Stream == nil || *request.Stream || request.Logprobs == nil || *request.Logprobs || request.N == nil || *request.N != 0 {
		t.Fatalf("pointer scalar semantics lost: request=%+v err=%v", request, err)
	}
	content := "ok"
	encoded, err := json.Marshal(ChatCompletionResponse{ID: "chatcmpl_1", Object: "chat.completion", Created: 1, Model: "x", Choices: []Choice{{Index: 0, Message: AssistantMessage{Role: "assistant", Content: &content}, FinishReason: "stop"}}, Usage: &Usage{PromptTokens: 1, CompletionTokens: 2, TotalTokens: 3}})
	if err != nil || !json.Valid(encoded) {
		t.Fatalf("response type did not marshal: %s err=%v", encoded, err)
	}
}

func assertCanonical(t *testing.T, err error, code, param string) {
	t.Helper()
	canonical, ok := apperr.As(err)
	if !ok || string(canonical.Code) != code || canonical.Param != param {
		t.Fatalf("error = %#v, want code=%s param=%q", canonical, code, param)
	}
}
