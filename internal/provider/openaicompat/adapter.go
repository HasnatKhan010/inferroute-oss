package openaicompat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"inferroute/internal/config"
	"inferroute/internal/provider"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const name = "openai_compatible"

var _ provider.Provider = (*Client)(nil)

// Client performs a single bounded request to a configured endpoint.
type Client struct {
	http   *http.Client
	base   string
	key    config.Secret
	limit  int64
	models map[string]provider.Capabilities
}

// New expects an operator-approved API root (including its version path).
func New(base string, key config.Secret, cfg provider.HTTPClientConfig, models map[string]provider.Capabilities) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || key.Reveal() == "" {
		return nil, errors.New("invalid compatible provider configuration")
	}
	return &Client{http: provider.NewHTTPClient(cfg), base: strings.TrimRight(base, "/"), key: key, limit: cfg.MaxResponseBytes, models: maps.Clone(models)}, nil
}
func (c *Client) Name() string { return name }
func (c *Client) Close() error { c.http.CloseIdleConnections(); return nil }
func failure(model string, k provider.Kind) *provider.Error {
	return &provider.Error{Provider: name, Model: model, Kind: k}
}

func (c *Client) Capabilities(model string) (provider.Capabilities, error) {
	v, ok := c.models[model]
	if !ok {
		return provider.Capabilities{}, failure(model, provider.KindNotFound)
	}
	return provider.Capabilities{Tools: v.Tools, ContextWindow: v.ContextWindow, MaxOutputTokens: v.MaxOutputTokens, StopSequences: v.StopSequences}, nil
}

func (c *Client) StreamChatCompletion(context.Context, *provider.Request) (provider.Stream, error) {
	return nil, failure("", provider.KindUnsupported)
}

func (c *Client) HealthCheck(ctx context.Context) error {
	data, err := c.do(ctx, "", nil)
	if err != nil {
		return err
	}
	var list struct{ Data []struct{ ID string } }
	if json.Unmarshal(data, &list) != nil || len(list.Data) == 0 || list.Data[0].ID == "" {
		return failure("", provider.KindMalformedResponse)
	}
	return nil
}

func (c *Client) ChatCompletion(ctx context.Context, r *provider.Request) (*provider.Response, error) {
	if r == nil || r.UpstreamModel == "" || len(r.Messages) == 0 {
		return nil, failure("", provider.KindInvalidRequest)
	}
	body, err := translate(r)
	if err != nil {
		return nil, err
	}
	data, err := c.do(ctx, r.UpstreamModel, body)
	if err != nil {
		return nil, err
	}
	return parseResponse(r.UpstreamModel, data)
}

func (c *Client) do(ctx context.Context, model string, body []byte) ([]byte, error) {
	method, path := http.MethodPost, "/chat/completions"
	if body == nil {
		method, path = http.MethodGet, "/models"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, failure(model, provider.KindInvalidRequest)
	}
	req.Header.Set("Authorization", "Bearer "+c.key.Reveal())
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req) //nolint:bodyclose // ReadBoundedResponse closes the body on all paths.
	if err != nil {
		return nil, provider.ClassifyTransport(name, model, err)
	}
	data, readErr := provider.ReadBoundedResponse(name, model, resp, c.limit)
	if ctx.Err() != nil {
		return nil, provider.ClassifyTransport(name, model, ctx.Err())
	}
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, classify(model, resp.StatusCode, resp.Header.Get("Retry-After"), data)
	}
	return data, nil
}

func classify(model string, status int, hint string, body []byte) *provider.Error {
	type envelope struct {
		Error struct {
			Message, Status, Type string
			Code                  any
		}
	}
	var e envelope
	if json.Unmarshal(body, &e) != nil {
		var entries []envelope
		if json.Unmarshal(body, &entries) == nil && len(entries) == 1 {
			e = entries[0]
		}
	}
	var delay time.Duration
	if seconds, err := strconv.ParseUint(hint, 10, 32); err == nil && status == http.StatusTooManyRequests {
		delay = time.Duration(seconds) * time.Second
	}
	code, ok := e.Error.Code.(string)
	if !ok {
		code = ""
	}
	result := provider.ClassifyHTTP(name, model, status, code+" "+e.Error.Type+" "+e.Error.Status, e.Error.Message, delay)
	if status == http.StatusBadRequest && strings.Contains(strings.ToLower(e.Error.Message), "please pass a valid api key") {
		result.Kind = provider.KindAuth
	}
	result.Message, result.Code = "", ""
	return result
}
