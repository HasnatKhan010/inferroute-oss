package provider

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHTTPClientAppliesConfiguredTransportLimits(t *testing.T) {
	t.Parallel()

	client := NewHTTPClient(HTTPClientConfig{
		ConnectTimeout:      4 * time.Second,
		AttemptTimeout:      5 * time.Second,
		TLSHandshakeTimeout: 6 * time.Second,
		ResponseHeaderTime:  7 * time.Second,
		MaxResponseBytes:    8,
	})
	limited, ok := client.Transport.(*responseLimitTransport)
	if !ok {
		t.Fatalf("transport type = %T, want responseLimitTransport", client.Transport)
	}
	base, ok := limited.base.(*http.Transport)
	if !ok {
		t.Fatalf("base transport type = %T, want http.Transport", limited.base)
	}
	if client.Timeout != 5*time.Second || limited.limit != 8 || base.TLSHandshakeTimeout != 6*time.Second || base.ResponseHeaderTimeout != 7*time.Second {
		t.Fatalf("client settings not applied: timeout=%s limit=%d tls=%s header=%s", client.Timeout, limited.limit, base.TLSHandshakeTimeout, base.ResponseHeaderTimeout)
	}
	client.CloseIdleConnections()

	defaults := NewHTTPClient(HTTPClientConfig{})
	defaultLimited, ok := defaults.Transport.(*responseLimitTransport)
	if !ok {
		t.Fatalf("default transport type = %T, want responseLimitTransport", defaults.Transport)
	}
	defaultBase, ok := defaultLimited.base.(*http.Transport)
	if !ok {
		t.Fatalf("default base transport type = %T, want http.Transport", defaultLimited.base)
	}
	if defaults.Timeout != 60*time.Second || defaultLimited.limit != 16<<20 || defaultBase.TLSHandshakeTimeout != 3*time.Second || defaultBase.ResponseHeaderTimeout != 30*time.Second {
		t.Fatalf("documented defaults not applied: timeout=%s limit=%d tls=%s header=%s", defaults.Timeout, defaultLimited.limit, defaultBase.TLSHandshakeTimeout, defaultBase.ResponseHeaderTimeout)
	}
}

func TestDialerUsesOnlyTheVettedResolvedAddress(t *testing.T) {
	t.Parallel()

	lookupCalls := 0
	dialCalls := 0
	dialer := NewDialer(time.Second)
	dialer.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		lookupCalls++
		return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}}, nil
	}
	dialer.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		dialCalls++
		if address != "203.0.113.10:443" {
			t.Fatalf("dial address = %q, want vetted IP", address)
		}
		return nil, errors.New("fixture dial stopped")
	}

	_, err := dialer.DialContext(t.Context(), "tcp", "provider.example:443")
	if err == nil || lookupCalls != 1 || dialCalls != 1 {
		t.Fatalf("err = %v, lookup calls = %d, dial calls = %d", err, lookupCalls, dialCalls)
	}
}

func TestDialerRejectsMixedPublicAndPrivateAnswersBeforeDial(t *testing.T) {
	t.Parallel()

	dialer := NewDialer(time.Second)
	dialer.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}, {IP: net.ParseIP("127.0.0.1")}}, nil
	}
	dialer.dial = func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("dial called for a hostname containing a denied answer")
		return nil, nil
	}

	if _, err := dialer.DialContext(t.Context(), "tcp", "provider.example:443"); !errors.Is(err, ErrAddressDenied) {
		t.Fatalf("error = %v, want ErrAddressDenied", err)
	}
}

func TestDialerTriesVettedAddressesWithoutResolvingAgain(t *testing.T) {
	t.Parallel()

	dialer := NewDialer(time.Second)
	dialer.lookup = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("203.0.113.10")}, {IP: net.ParseIP("203.0.113.11")}}, nil
	}
	var addresses []string
	peer, accepted := net.Pipe()
	t.Cleanup(func() {
		if err := peer.Close(); err != nil {
			t.Error(err)
		}
	})
	dialer.dial = func(_ context.Context, _, address string) (net.Conn, error) {
		addresses = append(addresses, address)
		if len(addresses) == 1 {
			return nil, errors.New("first address unavailable")
		}
		return accepted, nil
	}

	conn, err := dialer.DialContext(t.Context(), "tcp", "provider.example:443")
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(addresses, ","); got != "203.0.113.10:443,203.0.113.11:443" {
		t.Fatalf("dialed addresses = %q", got)
	}
}

func TestDialGuardSpecialUseRanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ip   net.IP
		deny bool
	}{
		{"nil", nil, true},
		{"loopback", net.ParseIP("127.0.0.1"), true},
		{"private v4", net.ParseIP("10.0.0.1"), true},
		{"link local v4", net.ParseIP("169.254.1.1"), true},
		{"carrier grade NAT", net.ParseIP("100.127.255.254"), true},
		{"multicast", net.ParseIP("224.0.0.1"), true},
		{"unspecified", net.ParseIP("0.0.0.0"), true},
		{"private v6", net.ParseIP("fc00::1"), true},
		{"link local v6", net.ParseIP("fe80::1"), true},
		{"public v4", net.ParseIP("8.8.8.8"), false},
		{"public v6", net.ParseIP("2606:4700:4700::1111"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := denyIP(tt.ip); got != tt.deny {
				t.Fatalf("denyIP(%v) = %t, want %t", tt.ip, got, tt.deny)
			}
		})
	}
}

func TestDialerReportsResolutionAndAddressErrors(t *testing.T) {
	t.Parallel()

	wantLookupErr := errors.New("lookup failed")
	tests := []struct {
		name    string
		address string
		lookup  func(context.Context, string) ([]net.IPAddr, error)
		want    error
	}{
		{"invalid address", "missing-port", nil, nil},
		{"lookup error", "provider.example:443", func(context.Context, string) ([]net.IPAddr, error) { return nil, wantLookupErr }, wantLookupErr},
		{"no addresses", "provider.example:443", func(context.Context, string) ([]net.IPAddr, error) { return nil, nil }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dialer := NewDialer(time.Second)
			if tt.lookup != nil {
				dialer.lookup = tt.lookup
			}
			_, err := dialer.DialContext(t.Context(), "tcp", tt.address)
			if err == nil {
				t.Fatal("DialContext error = nil")
			}
			if tt.want != nil && !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestConfiguredResponseLimitIsEnforcedAndBodyCloses(t *testing.T) {
	t.Parallel()

	body := &internalTrackingReadCloser{Reader: strings.NewReader("abcdef")}
	transport := &responseLimitTransport{
		base: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
		}),
		limit: 3,
	}
	client := &http.Client{Transport: transport}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://provider.example", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	got, classified := ReadBoundedResponse("provider_a", "model_a", resp, 100)
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(classified, ErrResponseTooLarge) || classified.Kind != KindMalformedResponse {
		t.Fatalf("body = %q, error = %#v, want bounded malformed response", got, classified)
	}
	if !body.closed {
		t.Fatal("response body was not closed")
	}
}

func TestResponseLimitCapsDecodedBody(t *testing.T) {
	t.Parallel()

	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte("decoded-body")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	decoded, err := gzip.NewReader(bytes.NewReader(compressed.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	transport := &responseLimitTransport{
		base: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: decoded}, nil
		}),
		limit: 4,
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://provider.example", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	got, classified := ReadBoundedResponse("provider_a", "model_a", resp, 100)
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if got != nil || !errors.Is(classified, ErrResponseTooLarge) {
		t.Fatalf("decoded response = %q, %#v, want bounded failure", got, classified)
	}
}

func TestResponseLimitTransportPreservesRoundTripFailures(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("round trip failed")
	transport := &responseLimitTransport{
		base: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, wantErr
		}),
		limit: 3,
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://provider.example", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(request)
	if resp != nil && resp.Body != nil {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("RoundTrip error = %v, want %v", err, wantErr)
	}
	transport.CloseIdleConnections()
}

func TestReadBoundedResponsePaths(t *testing.T) {
	t.Parallel()

	const fixtureBody = "abc"
	readErr := errors.New("read failed")
	tests := []struct {
		name     string
		resp     *http.Response
		limit    int64
		wantBody string
		wantErr  error
	}{
		{"nil response", nil, 1, "", nil},
		{"nil body", &http.Response{}, 1, "", nil},
		{"read error", &http.Response{Body: &errorReadCloser{err: readErr}}, 1, "", readErr},
		{"success", &http.Response{Body: io.NopCloser(strings.NewReader(fixtureBody))}, 3, fixtureBody, nil},
		{"default limit", &http.Response{Body: io.NopCloser(strings.NewReader(fixtureBody))}, 0, fixtureBody, nil},
		{"oversized", &http.Response{Body: io.NopCloser(strings.NewReader("abcd"))}, 3, "", ErrResponseTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, classified := ReadBoundedResponse("provider_a", "model_a", tt.resp, tt.limit)
			if tt.wantBody != "" {
				if classified != nil || string(got) != tt.wantBody {
					t.Fatalf("ReadBoundedResponse = %q, %#v", got, classified)
				}
				return
			}
			if classified == nil || classified.Kind != KindMalformedResponse {
				t.Fatalf("classified error = %#v, want malformed response", classified)
			}
			if tt.wantErr != nil && !errors.Is(classified, tt.wantErr) {
				t.Fatalf("classified error = %v, want cause %v", classified, tt.wantErr)
			}
		})
	}
}

func TestResponseLimitAllowsExactBodyAndPreservesEOF(t *testing.T) {
	t.Parallel()

	const fixtureBody = "abc"
	body := &maxBytesBody{body: io.NopCloser(strings.NewReader(fixtureBody)), remaining: 3}
	if n, err := body.Read(nil); n != 0 || err != nil {
		t.Fatalf("zero-length read = %d, %v", n, err)
	}
	got, err := io.ReadAll(body)
	if err != nil || string(got) != fixtureBody {
		t.Fatalf("ReadAll = %q, %v", got, err)
	}
}

func TestResponseLimitStaysFailedAfterOverflow(t *testing.T) {
	t.Parallel()

	body := &maxBytesBody{body: io.NopCloser(strings.NewReader("abcd")), remaining: 3}
	if _, err := io.ReadAll(body); !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("first read error = %v, want ErrResponseTooLarge", err)
	}
	if n, err := body.Read(make([]byte, 1)); n != 0 || !errors.Is(err, ErrResponseTooLarge) {
		t.Fatalf("second read = %d, %v, want persistent ErrResponseTooLarge", n, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type internalTrackingReadCloser struct {
	io.Reader
	closed bool
}

type errorReadCloser struct{ err error }

func (r *errorReadCloser) Read([]byte) (int, error) { return 0, r.err }
func (r *errorReadCloser) Close() error             { return nil }

func (r *internalTrackingReadCloser) Close() error {
	r.closed = true
	return nil
}
