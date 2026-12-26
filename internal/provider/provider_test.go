package provider_test

import (
	"context"
	"errors"
	"inferroute/internal/provider"
	"testing"
)

type contractProvider struct{}

func (contractProvider) Name() string { return "contract" }
func (contractProvider) Capabilities(string) (provider.Capabilities, error) {
	return provider.Capabilities{}, nil
}

func (contractProvider) ChatCompletion(context.Context, *provider.Request) (*provider.Response, error) {
	return &provider.Response{}, nil
}

func (contractProvider) StreamChatCompletion(context.Context, *provider.Request) (provider.Stream, error) {
	return contractStream{}, nil
}
func (contractProvider) HealthCheck(context.Context) error { return nil }
func (contractProvider) Close() error                      { return nil }

type contractStream struct{}

func (contractStream) Next() bool                  { return false }
func (contractStream) Event() provider.StreamEvent { return provider.StreamEvent{} }
func (contractStream) Err() error                  { return nil }
func (contractStream) Close() error                { return nil }

func TestInterfaceAssertions(t *testing.T) {
	t.Parallel()

	var _ provider.Provider = contractProvider{}
	var _ provider.Stream = contractStream{}
}

func TestKindExhaustiveness(t *testing.T) {
	t.Parallel()

	kinds := provider.AllKinds()
	if len(kinds) != 16 {
		t.Fatalf("kind count = %d, want 16", len(kinds))
	}
	seen := make(map[provider.Kind]bool, len(kinds))
	for _, kind := range kinds {
		if seen[kind] {
			t.Fatalf("duplicate kind %v", kind)
		}
		seen[kind] = true
		if got := kind.String(); got == "" || got == "invalid" {
			t.Fatalf("kind %d string = %q", kind, got)
		}
	}
	for i := range 16 {
		kind := provider.Kind(i)
		if !seen[kind] {
			t.Fatalf("kind %d missing from AllKinds", i)
		}
	}
}

func TestErrorSupportsErrorsAsAndIsByKind(t *testing.T) {
	t.Parallel()

	cause := errors.New("dial failed")
	err := &provider.Error{Kind: provider.KindNetwork, Provider: "openai", Cause: cause}
	if !errors.Is(err, cause) {
		t.Fatal("provider error does not unwrap cause")
	}
	if !errors.Is(err, &provider.Error{Kind: provider.KindNetwork}) {
		t.Fatal("provider error does not match by kind")
	}
	if errors.Is(err, &provider.Error{Kind: provider.KindAuth}) {
		t.Fatal("provider error matched the wrong kind")
	}
	var normalized *provider.Error
	if !errors.As(err, &normalized) {
		t.Fatal("provider error does not support errors.As")
	}
}

func TestErrorSafeSummary(t *testing.T) {
	t.Parallel()

	var nilError *provider.Error
	if got := nilError.Error(); got != "<nil>" {
		t.Fatalf("nil error summary = %q, want <nil>", got)
	}
	if got := (&provider.Error{Kind: provider.KindTimeout}).Error(); got != "timeout" {
		t.Fatalf("error summary without provider = %q, want timeout", got)
	}
	err := &provider.Error{
		Kind:     provider.KindAuth,
		Provider: "provider_a",
		Message:  "upstream-secret-canary",
	}
	if got := err.Error(); got != "provider_a: auth" {
		t.Fatalf("error summary = %q, want redacted provider kind", got)
	}
	if got := nilError.Unwrap(); got != nil {
		t.Fatalf("nil error unwrap = %v, want nil", got)
	}
	if got := provider.Kind(255).String(); got != "invalid" {
		t.Fatalf("invalid kind string = %q, want invalid", got)
	}
}

func TestErrorIsHandlesNilValues(t *testing.T) {
	t.Parallel()

	var nilError *provider.Error
	if !nilError.Is(nilError) {
		t.Fatal("nil provider errors should match")
	}
	if nilError.Is(&provider.Error{Kind: provider.KindUnknown}) {
		t.Fatal("nil provider error matched a non-nil error")
	}
	if (&provider.Error{Kind: provider.KindUnknown}).Is(errors.New("other")) {
		t.Fatal("provider error matched an unrelated error type")
	}
}
