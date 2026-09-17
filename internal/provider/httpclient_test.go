package provider_test

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"inferroute/internal/provider"
)

func TestHTTPClientRefusesRedirects(t *testing.T) {
	t.Parallel()

	client := provider.NewHTTPClient(provider.HTTPClientConfig{AttemptTimeout: time.Second})
	next := &http.Request{URL: &url.URL{Scheme: "http", Host: "169.254.169.254"}}
	if err := client.CheckRedirect(next, []*http.Request{{URL: &url.URL{Scheme: "https", Host: "api.example"}}}); err != http.ErrUseLastResponse {
		t.Fatalf("CheckRedirect error = %v, want ErrUseLastResponse", err)
	}
}

func TestDialerDeniesPrivateResolvedIP(t *testing.T) {
	t.Parallel()

	dialer := provider.NewDialer(time.Second)
	conn, err := dialer.DialContext(t.Context(), "tcp", "127.0.0.1:1")
	if conn != nil {
		_ = conn.Close()
		t.Fatal("dial unexpectedly returned a connection")
	}
	if !errors.Is(err, provider.ErrAddressDenied) {
		t.Fatalf("error = %v, want ErrAddressDenied", err)
	}
}

func TestReadBoundedResponseClosesAndRejectsOversizedBody(t *testing.T) {
	t.Parallel()

	body := &trackingReadCloser{Reader: strings.NewReader("abcdef")}
	resp := &http.Response{Body: body}
	got, err := provider.ReadBoundedResponse("provider_a", "model_a", resp, 3)
	if err == nil {
		t.Fatalf("body = %q, want malformed response error", string(got))
	}
	if err.Kind != provider.KindMalformedResponse {
		t.Fatalf("kind = %v, want %v", err.Kind, provider.KindMalformedResponse)
	}
	if !body.closed {
		t.Fatal("response body was not closed")
	}
}

type trackingReadCloser struct {
	io.Reader
	closed bool
}

func (r *trackingReadCloser) Close() error {
	r.closed = true
	return nil
}
