package openaicompat

import (
	"encoding/json"
	"errors"
	"inferroute/internal/provider"
	"inferroute/internal/provider/providertest"
	"os"
	"testing"
)

func TestRecordedChatCompletions(t *testing.T) {
	for model, total := range map[string]int{"gemini-3.5-flash-lite": 10, "gemini-3.6-flash": 100} {
		t.Run(model, func(t *testing.T) {
			data, err := os.ReadFile("testdata/compat-" + model + ".json")
			if err != nil {
				t.Fatal(err)
			}
			resp, err := parseResponse(model, data)
			if err != nil || resp.UpstreamModel != model || len(resp.Choices) != 1 {
				t.Fatal("unexpected response")
			}
			choice := resp.Choices[0]
			if choice.FinishReason != provider.FinishReasonStop || choice.Message.Role != provider.RoleAssistant || len(choice.Message.Content) != 1 || choice.Message.Content[0].Text != "contract response" {
				t.Fatal("unexpected choice")
			}
			u := resp.Usage
			if u.Source != provider.UsageSourceReported || u.PromptTokens == nil || *u.PromptTokens != 9 || u.CompletionTokens == nil || *u.CompletionTokens != 1 || u.TotalTokens == nil || *u.TotalTokens != total {
				t.Fatal("reported counts changed")
			}
			var pe *provider.Error
			if _, err = parseResponse(model, data[:len(data)/2]); !errors.As(err, &pe) || pe.Kind != provider.KindMalformedResponse {
				t.Fatal("truncated capture accepted")
			}
		})
	}
}

func FuzzChatCompletionResponse(f *testing.F) {
	providertest.FuzzResponseParser(f, func(data []byte) {
		if _, err := parseResponse("test", data); err != nil {
			return
		}
	})
}

// Inject faults into a recorded response without treating them as vendor observations.
func TestChatCompletionFaults(t *testing.T) {
	const model = "gemini-3.6-flash"
	data, err := os.ReadFile("testdata/compat-" + model + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if decodeErr := json.Unmarshal(data, &fields); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	encode := func() []byte {
		b, e := json.Marshal(fields)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	delete(fields, "usage")
	resp, err := parseResponse(model, encode())
	if err != nil || resp.Usage.Source != provider.UsageSourceUnknown || resp.Usage.TotalTokens != nil {
		t.Fatal("missing usage treated as reported")
	}
	fields["usage"] = json.RawMessage(`{"total_tokens":-1}`)
	if _, parseErr := parseResponse(model, encode()); parseErr == nil {
		t.Fatal("negative total accepted")
	}
	delete(fields, "usage")
	var choices []map[string]json.RawMessage
	if decodeErr := json.Unmarshal(fields["choices"], &choices); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	delete(choices[0], "finish_reason")
	b, err := json.Marshal(choices)
	if err != nil {
		t.Fatal(err)
	}
	fields["choices"] = b
	if _, parseErr := parseResponse(model, encode()); parseErr == nil {
		t.Fatal("missing finish reason accepted")
	}
}
