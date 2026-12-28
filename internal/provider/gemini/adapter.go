// Package gemini adapts non-streaming Gemini generateContent calls.
package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"io"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

const (
	name      = "gemini"
	modelsURL = "https://generativelanguage.googleapis.com/v1beta/models"
)

var (
	modelID                   = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._-]*$")
	_       provider.Provider = (*Client)(nil)
)

// Client makes one bounded attempt per request.
type Client struct {
	client *http.Client
	key    config.Secret
	limit  int64
	models map[string]provider.Capabilities
}

// New creates a client without advertising unverified model capabilities.
func New(key config.Secret, cfg provider.HTTPClientConfig) *Client {
	return NewWithModels(key, cfg, nil)
}

// NewWithModels snapshots the configured model declarations.
func NewWithModels(key config.Secret, cfg provider.HTTPClientConfig, models map[string]provider.Capabilities) *Client {
	return &Client{client: provider.NewHTTPClient(cfg), key: key, limit: cfg.MaxResponseBytes, models: maps.Clone(models)}
}

func (c *Client) Name() string { return name }

func (c *Client) Capabilities(model string) (provider.Capabilities, error) {
	caps, ok := c.models[model]
	if !ok {
		return provider.Capabilities{}, failure(model, provider.KindNotFound)
	}
	return provider.Capabilities{Tools: caps.Tools, StopSequences: caps.StopSequences, ContextWindow: caps.ContextWindow, MaxOutputTokens: caps.MaxOutputTokens}, nil
}

func (c *Client) Close() error {
	c.client.CloseIdleConnections()
	return nil
}

func failure(model string, kind provider.Kind) *provider.Error {
	return &provider.Error{Kind: kind, Provider: name, Model: model}
}

func (c *Client) StreamChatCompletion(context.Context, *provider.Request) (provider.Stream, error) {
	return nil, failure("", provider.KindUnsupported)
}

func (c *Client) HealthCheck(ctx context.Context) error {
	data, err := c.do(ctx, http.MethodGet, modelsURL+"?pageSize=1", "", nil)
	if err != nil {
		return err
	}
	var health struct{ Models []struct{ Name string } }
	if json.Unmarshal(data, &health) != nil || len(health.Models) == 0 || health.Models[0].Name == "" {
		return failure("", provider.KindMalformedResponse)
	}
	return nil
}

func (c *Client) ChatCompletion(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	if req == nil || !modelID.MatchString(req.UpstreamModel) || len(req.Messages) == 0 {
		return nil, failure("", provider.KindInvalidRequest)
	}
	model := req.UpstreamModel
	payload, err := translate(req)
	if err != nil {
		return nil, err
	}
	data, err := c.do(ctx, http.MethodPost, modelsURL+"/"+model+":generateContent", model, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	return parseResponse(model, data)
}

func (c *Client) do(ctx context.Context, method, endpoint, model string, payload io.Reader) ([]byte, error) {
	if c.key.Reveal() == "" {
		return nil, failure(model, provider.KindAuth)
	}
	call, err := http.NewRequestWithContext(ctx, method, endpoint, payload)
	if err != nil {
		return nil, provider.ClassifyTransport(name, model, err)
	}
	if payload != nil {
		call.Header.Set("Content-Type", "application/json")
	}
	call.Header.Set("x-goog-api-key", c.key.Reveal())
	resp, err := c.client.Do(call) //nolint:bodyclose // ReadBoundedResponse owns and closes the response on every path.
	if err != nil {
		return nil, provider.ClassifyTransport(name, model, err)
	}
	body, readErr := provider.ReadBoundedResponse(name, model, resp, c.limit)
	if ctx.Err() != nil {
		return nil, provider.ClassifyTransport(name, model, ctx.Err())
	}
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, classify(model, resp.StatusCode, resp.Header.Get("Retry-After"), body)
	}
	return body, nil
}

func classify(model string, status int, hint string, body []byte) *provider.Error {
	var envelope struct {
		Error struct {
			Status, Message string
			Details         []struct{ Reason string }
		}
	}
	var delay time.Duration
	if seconds, err := strconv.ParseUint(hint, 10, 32); err == nil && status == http.StatusTooManyRequests {
		delay = time.Duration(seconds) * time.Second
	}
	if json.Unmarshal(body, &envelope) != nil {
		return provider.ClassifyHTTP(name, model, status, "", "", delay)
	}
	upstream := envelope.Error
	result := provider.ClassifyHTTP(name, model, status, upstream.Status, upstream.Message, delay)
	result.Code = ""
	result.Message = ""
	for _, detail := range upstream.Details {
		if detail.Reason == "API_KEY_INVALID" || detail.Reason == "API_KEY_EXPIRED" {
			result.Kind = provider.KindAuth
			result.Retryable = false
		}
	}
	return result
}
