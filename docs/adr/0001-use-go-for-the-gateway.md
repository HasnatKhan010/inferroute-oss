# ADR-0001 — Use Go for the gateway

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-010 and every subsequent backend task

## Context

InferRoute sits on the critical path of every client request. Its own work per request is small —
authenticate, resolve a model, pick a provider, forward, normalize, record — but it must do that
work under high concurrency, hold thousands of simultaneous streaming connections, and add as
little latency as possible. The performance objectives in
[PROJECT_SPEC.md](../PROJECT_SPEC.md) (P1: P50 gateway overhead < 2 ms, P99 < 15 ms; P4: thousands
of concurrent streams per instance) are the binding constraint.

Relevant properties of the workload:

- **I/O bound with long-lived connections.** Most of a request's wall-clock time is spent waiting
  for a provider. Streaming responses hold a connection open for seconds to minutes.
- **Very little CPU work per request**, but a lot of it: JSON translation, HMAC verification, small
  amounts of bookkeeping.
- **Operationally sensitive.** It must be deployable as a small, self-contained artifact, and it
  must be diagnosable in production without a debugger attached.
- Cancellation matters: a disconnected client must release the upstream connection promptly, or a
  slow-client attack becomes a resource exhaustion attack.

## Decision

**The gateway is written in Go**, targeting the current stable release (≥ 1.23), using the standard
library for HTTP, JSON, logging, and cryptography, with dependencies added reluctantly and
justified individually.

Specifically:

- `net/http` for both the server and outbound calls — no web framework.
- `log/slog` for structured logging.
- `context` for deadline and cancellation propagation on every I/O path.
- Goroutine-per-request, which is what makes thousands of concurrent streams straightforward rather
  than a design problem.
- A single static binary in a distroless container image.

The Next.js/TypeScript dashboard (Phase 11) is a separate concern and is not affected by this
decision; it is a client of the admin API.

## Alternatives considered

**Rust (axum/tower).** Better raw performance and no GC pauses. Rejected because the workload is
I/O bound, so the achievable gain over Go is small relative to provider latency, while async Rust's
complexity cost is paid on every change — and the dominant risk in this project is engineering
throughput and correctness, not CPU efficiency. Cancellation-safety in async Rust is also a subtle,
recurring source of bugs precisely in the streaming code we care most about.

**Node.js/TypeScript.** Shares a language with the dashboard, and the OpenAI ecosystem is
JavaScript-heavy. Rejected because a single-threaded event loop makes the CPU-bound fraction
(JSON translation of large payloads, HMAC) a tail-latency risk, requiring clustering to use a
multi-core machine and reintroducing per-process state problems that Go avoids entirely.
Backpressure on streaming is also easier to get wrong.

**Python (FastAPI).** Fastest to prototype and the richest AI library ecosystem. Rejected on the
performance objectives: per-request overhead and the GIL make P99 < 15 ms under thousands of
concurrent streams impractical without substantial process-level engineering. None of the AI
libraries are useful to a *routing* layer, which does no inference itself.

**Java/Kotlin (Netty, virtual threads).** Excellent throughput and mature observability. Rejected
on operational weight: JVM startup, heap tuning, and image size are real costs for a horizontally
scaled stateless service, with no benefit that Go does not already provide for this workload.

## Consequences

### Positive

- Goroutine-per-request makes concurrent streaming, timeouts, and cancellation ordinary rather than
  exotic.
- `context.Context` gives one uniform mechanism for the deadline hierarchy the reliability design
  depends on.
- A single static binary in a distroless image means fast rollouts, small images, and a minimal
  attack surface.
- `pprof`, the race detector, and `testing`'s parallel table-driven style directly support the
  performance and determinism requirements in [../TESTING_STRATEGY.md](../TESTING_STRATEGY.md).
- The standard library covers nearly the whole surface, which keeps the supply-chain surface small.

### Negative

- GC pauses are a tail-latency factor at high allocation rates. Mitigation: avoid buffering whole
  responses (a streaming requirement anyway), reuse buffers on hot paths, and treat
  `go_gc_duration_seconds` as a monitored signal.
- Go's error handling is verbose. Accepted deliberately: explicit error handling is the point in a
  gateway, and it is why `internal/apperr` exists.
- No compile-time exhaustiveness for the `Kind` enum, so a missed case is a runtime bug. Mitigation:
  an exhaustiveness test (IR-030) and a default branch that classifies as `KindUnknown` **and**
  increments a counter rather than failing silently.
- The dashboard is in a different language, so types are duplicated across the boundary. Mitigation:
  generate the dashboard's types from the admin API schema; never hand-maintain both.

### Follow-on obligations

- Every goroutine has a documented owner, stop condition, and cancellation path
  ([../CODING_STANDARDS.md §6](../CODING_STANDARDS.md)).
- Every test runs under `-race`; a race is a bug, never a flake.
- Dependencies require justification in the pull request against the stdlib-first rule.
- The performance claims in P1–P6 must be measured (Phase 12), not assumed from the language choice.
