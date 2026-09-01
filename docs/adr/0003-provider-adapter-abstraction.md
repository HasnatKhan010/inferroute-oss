# ADR-0003 — Provider adapter abstraction with normalized types

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-030–IR-039, and every future provider adapter

## Context

InferRoute must route a single logical request to any of several providers whose APIs differ in
wire format, error reporting, streaming framing, capability sets, and usage accounting. The routing,
retry, breaker, cost, and observability layers all need to make decisions based on **what happened**
— not on which provider it happened to.

The concrete forces:

- Retry and circuit-breaker logic needs to know whether a failure is retryable. That is a property
  of the *class* of failure, not of the HTTP status, which differs by provider.
- Cost and usage accounting needs token counts in one shape, with an honest indication of whether
  they were reported or estimated.
- Adding a provider must not require touching the router, the reliability layer, the handlers, or
  the database.
- A provider that returns something unexpected must fail in a way we can diagnose, not corrupt a
  response.

The classic failure mode is the opposite: provider-specific `if` statements accumulate in the
routing and handler code until adding a provider means changing eight files and no one can say what
the system does.

## Decision

**Define the provider abstraction before any provider is implemented**, and require every adapter
to satisfy a shared contract test suite.

The abstraction (specified in full in
[../architecture/provider-system.md](../architecture/provider-system.md)):

- `Provider` interface: identity, declared `Capabilities`, `Complete` (non-streaming),
  `Stream` (streaming), and `Probe` (health).
- Normalized types: `Request`, `Message`, `ContentPart`, `Response`, `Choice`, `Usage`,
  `StreamEvent`.
- A single normalized error type carrying a `Kind` from a closed set of **16 values**
  (`KindUnknown`, `KindAuth`, `KindPermission`, `KindInvalidRequest`, `KindNotFound`,
  `KindRateLimit`, `KindQuotaExceeded`, `KindContextLength`, `KindContentFilter`, `KindOverloaded`,
  `KindUpstreamError`, `KindTimeout`, `KindNetwork`, `KindMalformedResponse`, `KindUnsupported`,
  `KindCanceled`) plus retryability and an optional `Retry-After`.

Division of responsibility — this is the part that matters:

| Concern | Owner |
|---------|-------|
| Wire translation in and out | The adapter |
| Provider-specific error classification hints | The adapter |
| Mapping status/body/transport failure to `Kind` | Shared `classify` helpers |
| Retry, backoff, fallback, circuit breaking | The reliability layer — **never the adapter** |
| Routing and provider selection | The router |
| Usage extraction shape, cost calculation | The usage layer, from normalized `Usage` |

Hard rules, enforced by lint and by the contract suite:

- An adapter **never retries internally**. Nested retries multiply invisibly and make the retry
  budget meaningless.
- An adapter **never logs above debug** and never places credentials, prompts, or completions in a
  log or error.
- An adapter **never surfaces an upstream response body to a client**.
- An adapter may not import `internal/api`, `internal/router`, `internal/gateway`, or
  `internal/store` (`depguard`).
- An adapter constructs its HTTP client **only** through the shared factory, so timeouts, the SSRF
  guard, redirect refusal, and body caps cannot be bypassed.
- Every adapter passes the shared contract suite with **no exemptions**. An exemption request means
  normalization is leaking and is resolved by fixing the abstraction, not by excusing the adapter.

## Alternatives considered

**Direct provider calls with per-provider branches in the request path.** Simplest for the first
provider. Rejected: it does not survive the second one. Routing, retry, and cost logic would each
grow provider-specific cases, and "add a provider" would become a cross-cutting change with no
place to test it.

**Adopt one provider's format as the internal representation (e.g. use OpenAI's types
internally).** Tempting because the external contract is already OpenAI-shaped, and it would remove
one translation step for OpenAI-compatible providers. Rejected: it privileges one provider's model
of the world, and any provider whose shape differs then requires bidirectional hacks in the core.
Keeping the internal type separate — even where it currently resembles OpenAI's — is what makes the
boundary real. The cost is one extra translation for the common case, which is negligible.

**Generic pass-through with a per-provider transformation config (data-driven adapters).** Attractive
for adding providers without code. Rejected: streaming framing, error semantics, and capability
differences are not expressible as field mappings, and a configuration language complex enough to
express them is a programming language with worse tooling and no type checking.

**A plugin system (separate processes or dynamically loaded modules).** Rejected as unjustified
complexity: providers are added by us, in-tree, and a compiled interface gives type safety, one
binary, and simple deployment.

**Let each adapter own its own retry logic.** Rejected outright. It defeats the global retry budget,
makes the breaker's error accounting wrong, and produces multiplicative attempt counts that are
invisible in metrics. This is why the "no retry in an adapter" rule is a contract-suite assertion
rather than a guideline.

## Consequences

### Positive

- Adding a provider touches its own package, one registration point, and documentation — nothing
  else. The generic `openai_compatible` adapter (IR-035) exists partly as ongoing proof of this.
- Routing, retry, breaker, cost, and observability code is written once against `Kind`, not per
  provider.
- The contract suite means a new adapter is developed against a specification instead of the
  specification being reverse-engineered from the first adapter.
- Normalization drift becomes detectable: a previously-working provider producing
  `KindMalformedResponse` is a strong signal that its wire format changed.

### Negative

- Two translation steps for OpenAI-compatible providers (client shape → normalized → provider
  shape). Accepted; the cost is small relative to provider latency, and the boundary is the point.
- Normalization can lose provider-specific detail. Mitigation: preserve provider-specific fields
  where they matter, and record what is deliberately dropped in the adapter's documentation.
- Declared capabilities can drift from reality. Mitigation: `provider_capability_mismatch_total`
  (C-10) counts observed contradictions, so declarations are checked by traffic rather than trusted.
- `Kind` is a closed set, so a genuinely new failure class requires a decision to extend it.
  Accepted deliberately: an open set would let unclassified failures pass silently, which is exactly
  what `KindUnknown` plus `provider_unclassified_errors_total` is designed to make visible instead.

### Follow-on obligations

- The interface and types are defined (IR-030) and the contract suite exists (IR-033) **before** the
  first adapter (IR-034). The order is not an accident.
- `Stream` is defined in Phase 2 and implemented in Phase 9; defining it late would have changed
  every adapter's signature.
- Fixtures are captured from real providers and scrubbed; hand-written fixtures test our imagination
  rather than the provider.
- Each adapter performs one recorded live call as part of its Definition of Done — a contract suite
  passing against fixtures does not prove the provider was ever reached.
