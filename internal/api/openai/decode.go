package openai

import (
	"bytes"
	"encoding/json"
	"errors"
	"inferroute/internal/apperr"
	"io"
	"strconv"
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
		if param, ok := unknownField(err); ok {
			return ChatCompletionRequest{}, apperr.UnknownParameter(param)
		}
		return ChatCompletionRequest{}, apperr.InvalidJSON()
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ChatCompletionRequest{}, apperr.InvalidJSON()
	}
	return request, nil
}

func unknownField(err error) (string, bool) {
	const prefix = "json: unknown field "
	value, ok := strings.CutPrefix(err.Error(), prefix)
	if !ok {
		return "", false
	}
	field, unquoteErr := strconv.Unquote(value)
	return field, unquoteErr == nil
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
			return apperr.InvalidJSON()
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			level++
			if level > maxDepth {
				return apperr.InvalidParam("body", "JSON nesting exceeds the configured limit.")
			}
		case json.Delim('}'), json.Delim(']'):
			level--
		}
	}
}
