package openai

import (
	"bytes"
	"encoding/json"
	"errors"
	"inferroute/internal/apperr"
	"io"
	"strings"
)

// Decode rejects unknown fields, trailing JSON, malformed JSON, and excessive nesting.
func Decode(data []byte, maxDepth int) (ChatCompletionRequest, error) {
	if maxDepth <= 0 {
		maxDepth = 32
	}
	if err := depth(data, maxDepth); err != nil {
		return ChatCompletionRequest{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var request ChatCompletionRequest
	if err := decoder.Decode(&request); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field ") {
			return ChatCompletionRequest{}, apperr.New(apperr.CodeUnknownParameter)
		}
		return ChatCompletionRequest{}, apperr.New(apperr.CodeInvalidJSON)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ChatCompletionRequest{}, apperr.New(apperr.CodeInvalidJSON)
	}
	return request, nil
}

func depth(data []byte, maxDepth int) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	level := 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return apperr.New(apperr.CodeInvalidJSON)
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			level++
			if level > maxDepth {
				return apperr.New(apperr.CodeInvalidParameterValue)
			}
		case json.Delim('}'), json.Delim(']'):
			level--
		}
	}
}
