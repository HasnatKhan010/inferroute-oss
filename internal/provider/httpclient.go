package provider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultMaxResponseBytes int64 = 16 << 20

var (
	// ErrRedirectDenied reports an upstream redirect that the shared client refused.
	ErrRedirectDenied = errors.New("provider redirect denied")
	// ErrResponseTooLarge reports a response body that exceeded the configured cap.
	ErrResponseTooLarge = errors.New("provider response exceeded byte limit")
)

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
	if cfg.MaxResponseBytes <= 0 {
		cfg.MaxResponseBytes = defaultMaxResponseBytes
	}
	dialer := NewDialer(cfg.ConnectTimeout)
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   cfg.TLSHandshakeTimeout,
		ResponseHeaderTimeout: cfg.ResponseHeaderTime,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
	}
	return &http.Client{
		Timeout:   cfg.AttemptTimeout,
		Transport: &responseLimitTransport{base: transport, limit: cfg.MaxResponseBytes},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return ErrRedirectDenied
		},
	}
}

type responseLimitTransport struct {
	base  http.RoundTripper
	limit int64
}

func (t *responseLimitTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		return resp, err
	}
	resp.Body = &maxBytesBody{body: resp.Body, remaining: t.limit}
	return resp, nil
}

func (t *responseLimitTransport) CloseIdleConnections() {
	if closer, ok := t.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

type maxBytesBody struct {
	body      io.ReadCloser
	remaining int64
	exceeded  bool
}

func (b *maxBytesBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.exceeded {
		return 0, ErrResponseTooLarge
	}
	if b.remaining == 0 {
		var extra [1]byte
		n, err := b.body.Read(extra[:])
		if n > 0 {
			b.exceeded = true
			return 0, ErrResponseTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.body.Read(p)
	b.remaining -= int64(n)
	return n, err
}

func (b *maxBytesBody) Close() error { return b.body.Close() }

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
		return nil, ClassifyMalformedResponse(providerName, model, fmt.Errorf("%w: %d bytes", ErrResponseTooLarge, limit))
	}
	return body, nil
}
