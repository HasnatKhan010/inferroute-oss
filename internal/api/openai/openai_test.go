package openai

import (
	"inferroute/internal/apperr"
	"testing"
)

const invalidValueCode = "invalid_parameter_value"

func TestDecodeAndValidate(t *testing.T) {
	t.Parallel()
	valid := `{"model":"ir-chat-large","messages":[{"role":"user","content":"hello"}]}`
	for _, tc := range []struct {
		name      string
		body      string
		code      string
		wantValid bool
	}{
		{name: "valid", body: valid, wantValid: true},
		{name: "unknown_field", body: `{"model":"x","messages":[{"role":"user","content":"x"}],"typo":true}`, code: "unknown_parameter"},
		{name: "malformed_json", body: `{"model":`, code: "invalid_json"},
		{name: "empty_messages", body: `{"model":"x","messages":[]}`, code: "messages_empty"},
		{name: "invalid_role", body: `{"model":"x","messages":[{"role":"robot","content":"x"}]}`, code: "invalid_role"},
		{name: "streaming_before_phase_nine", body: `{"model":"x","messages":[{"role":"user","content":"x"}],"stream":true}`, code: "streaming_not_enabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req, err := Decode([]byte(tc.body), 32)
			if err != nil {
				if tc.wantValid {
					t.Fatal(err)
				}
				if got := errorCode(err); got != tc.code {
					t.Fatalf("code = %q, want %q", got, tc.code)
				}
				return
			}
			err = req.Validate()
			if tc.wantValid {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if errorCode(err) != tc.code {
				t.Fatalf("code = %q, want %q", errorCode(err), tc.code)
			}
		})
	}
	zero := 0
	request, err := Decode([]byte(`{"model":"x","messages":[{"role":"user","content":"x"}],"temperature":0}`), 32)
	if err != nil || request.Temperature == nil || *request.Temperature != 0 || request.N != nil || zero != 0 {
		t.Fatal("unset and zero pointer semantics lost")
	}
}

func TestValidateRanges(t *testing.T) {
	t.Parallel()
	base := ChatCompletionRequest{Model: "x", Messages: []Message{{Role: "user", Content: []byte(`"x"`)}}}
	tests := []struct {
		name string
		set  func(*ChatCompletionRequest)
		want string
	}{
		{"temperature_low", func(r *ChatCompletionRequest) { v := -1.0; r.Temperature = &v }, invalidValueCode},
		{"temperature_high", func(r *ChatCompletionRequest) { v := 2.1; r.Temperature = &v }, invalidValueCode},
		{"top_p_zero", func(r *ChatCompletionRequest) { v := 0.0; r.TopP = &v }, invalidValueCode},
		{"conflicting_token_fields", func(r *ChatCompletionRequest) { a, b := 1, 2; r.MaxTokens, r.MaxCompletionTokens = &a, &b }, invalidValueCode},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := errorCode(func() error { r := base; tc.set(&r); return r.Validate() }())
			if got != tc.want {
				t.Fatalf("code = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDecodeDepthLimit(t *testing.T) {
	t.Parallel()
	if _, err := Decode([]byte(`{"model":"x","messages":[{"role":"user","content":[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[[1]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]]}`), 8); errorCode(err) != "invalid_parameter_value" {
		t.Fatalf("depth error = %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add([]byte(`{"model":"x","messages":[{"role":"user","content":"x"}]}`))
	f.Add([]byte(`{"model":`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		if _, err := Decode(data, 32); err != nil {
			return
		}
	})
}

func errorCode(err error) string {
	if err == nil {
		return ""
	}
	if canonical, ok := apperr.As(err); ok {
		return string(canonical.Code)
	}
	return ""
}
