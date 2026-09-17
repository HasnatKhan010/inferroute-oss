package provider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultMaxResponseBytes int64 = 10 << 20

// HTTPClientConfig contains bounded outbound provider client settings.
type HTTPClientConfig struct {
	ConnectTimeout      time.Duration
	AttemptTimeout      time.Duration
	TLSHandshakeTimeout time.Duration
	ResponseHeaderTime  time.Duration
	MaxResponseBytes    int64
}

// NewHTTPClient returns an outbound client with shared provider safety controls.
func NewHTTPClient(cfg HTTPClientConfig) *http.Client {
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = 2 * time.Second
	}
	if cfg.AttemptTimeout <= 0 {
		cfg.AttemptTimeout = 60 * time.Second
	}
	if cfg.TLSHandshakeTimeout <= 0 {
		cfg.TLSHandshakeTimeout = 3 * time.Second
	}
	if cfg.ResponseHeaderTime <= 0 {
		cfg.ResponseHeaderTime = 30 * time.Second
	}
	dialer := NewDialer(cfg.ConnectTimeout)
	return &http.Client{
		Timeout: cfg.AttemptTimeout,
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   cfg.TLSHandshakeTimeout,
			ResponseHeaderTimeout: cfg.ResponseHeaderTime,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// ReadBoundedResponse reads at most limit bytes from resp and always closes the body.
func ReadBoundedResponse(providerName, model string, resp *http.Response, limit int64) ([]byte, *Error) {
	if resp == nil || resp.Body == nil {
		return nil, ClassifyMalformedResponse(providerName, model, errors.New("missing response body"))
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			return
		}
	}()
	if limit <= 0 {
		limit = defaultMaxResponseBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, ClassifyMalformedResponse(providerName, model, err)
	}
	if int64(len(body)) > limit {
		return nil, ClassifyMalformedResponse(providerName, model, fmt.Errorf("provider response exceeded %d bytes", limit))
	}
	return body, nil
}
