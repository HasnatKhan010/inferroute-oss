// Package provider defines the normalized contract implemented by upstream adapters.
package provider

import "context"

// Provider is implemented once per upstream vendor or protocol family.
// Implementations must be safe for concurrent use by multiple goroutines.
type Provider interface {
	// Name is the stable adapter identifier used in config, metrics, and logs.
	Name() string

	// Capabilities reports what the given upstream model supports.
	Capabilities(upstreamModel string) (Capabilities, error)

	// ChatCompletion performs a single non-streaming attempt.
	// It must respect ctx deadlines and must not retry internally.
	ChatCompletion(ctx context.Context, req *Request) (*Response, error)

	// StreamChatCompletion performs a single streaming attempt.
	// It must return an error before any Stream is returned if the upstream
	// stream could not be established, so the caller can still fall back.
	StreamChatCompletion(ctx context.Context, req *Request) (Stream, error)

	// HealthCheck performs a cheap liveness probe against the provider.
	// Called only by the background health checker, never in the request path.
	HealthCheck(ctx context.Context) error

	// Close releases adapter resources.
	Close() error
}

// Stream yields normalized events until exhausted. It is not safe for concurrent use.
// The caller must always Close, even after Next returns false.
type Stream interface {
	Next() bool
	Event() StreamEvent
	Err() error
	Close() error
}
