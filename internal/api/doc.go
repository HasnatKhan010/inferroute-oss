// Package api owns the HTTP listeners and route tables. Middleware, inference handlers,
// and OpenAI-compatible request and response types arrive in later tasks. It is the top of the
// dependency graph in ADR-0008 — everything may be imported by it, and it may be imported
// by nothing except cmd/.
//
// The layering rule that matters here is that a handler must not reach past
// internal/gateway into internal/router, internal/provider, internal/reliability,
// internal/registry, internal/usage, or internal/store. A handler that calls a provider
// directly silently bypasses routing, retries, the breaker, and usage accounting, and the
// resulting request is invisible in exactly the places an operator would look for it. That
// is why the restriction is a lint rule in .golangci.yml rather than a review habit.
package api
