package provider_test

import (
	"errors"
	"inferroute/internal/provider"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHTTPClientRefusesRedirects(t *testing.T) {
	t.Parallel()

	client := provider.NewHTTPClient(provider.HTTPClientConfig{AttemptTimeout: time.Second})
	next := &http.Request{URL: &url.URL{Scheme: "http", Host: "169.254.169.254"}}
	if err := client.CheckRedirect(next, []*http.Request{{URL: &url.URL{Scheme: "https", Host: "api.example"}}}); !errors.Is(err, provider.ErrRedirectDenied) {
		t.Fatalf("CheckRedirect error = %v, want ErrRedirectDenied", err)
	}
}

func TestHTTPClientReturnsRedirectError(t *testing.T) {
	t.Parallel()

	client := provider.NewHTTPClient(provider.HTTPClientConfig{AttemptTimeout: time.Second})
	calls := 0
	client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     http.Header{"Location": []string{"http://169.254.169.254/latest/meta-data"}},
			Body:       io.NopCloser(strings.NewReader("redirect")),
		}, nil
	})
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://provider.example", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(request)
	if resp != nil && resp.Body != nil {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if !errors.Is(err, provider.ErrRedirectDenied) || calls != 1 {
		t.Fatalf("client.Do error = %v, calls = %d", err, calls)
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

func TestDialerDeniesCarrierGradeNAT(t *testing.T) {
	t.Parallel()

	dialer := provider.NewDialer(time.Second)
	conn, err := dialer.DialContext(t.Context(), "tcp", "100.64.0.1:1")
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
