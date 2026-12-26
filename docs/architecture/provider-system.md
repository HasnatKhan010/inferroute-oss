# Provider System

Status: **Authoritative** (normalized interfaces and shared contract tests are implemented;
concrete adapters remain Phase 2 work)
Last updated: 2026-09-20
Related: [ADR-0003](../adr/0003-provider-adapter-abstraction.md)

The provider layer is the only place in InferRoute that knows a specific vendor exists.
Everything above it operates on normalized types. If provider-specific logic appears
outside `internal/provider/<name>/`, the design has been violated.

---

## 1. Design rules

1. **One interface, many adapters.** Adapters translate; they do not decide. Routing,
   retrying, breaking, caching, and accounting all live above the adapter.
2. **Normalized types are the contract.** Adapters accept `provider.Request` and return
   `provider.Response` / `provider.Error`. Provider wire structs are unexported.
3. **Capabilities are declared, not inferred.** An adapter reports what a model supports
   from configuration + code, never by probing at request time.
4. **Errors are classified at the edge.** The adapter that made the call is the only code
   that can correctly interpret the vendor's status codes and error bodies, so it produces
   the normalized `Error` including its `Kind` and `Retryable`.
5. **Adapters are stateless per request.** Any state (HTTP client, token cache) is
   constructed once and is safe for concurrent use.
6. **No adapter imports `router`, `api`, `registry`, `cache`, or `store`.** Adapters depend
   only on `provider`, `apperr`, `observability`, and the standard library.
7. **Adapters never retry.** Retry policy is global and lives in `internal/reliability`.
   An adapter that retries internally makes the retry budget unenforceable.
8. **Adapters never log at info or above** for normal operation; they return errors and let
   the caller log with full request context.

## 2. Interface

```go
package provider

// Provider is implemented once per upstream vendor or protocol family.
// Implementations must be safe for concurrent use by multiple goroutines.
type Provider interface {
    // Name is the stable adapter identifier used in config, metrics, and logs.
    // Lowercase, [a-z0-9_]. Example: "openai", "anthropic", "openai_compatible".
    Name() string

    // Capabilities reports what the given upstream model supports.
    // Returns ErrUnknownModel if the adapter has no declaration for it.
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

    // Close releases adapter resources (connection pools, refresh goroutines).
    Close() error
}

// Stream yields normalized events until exhausted. Not safe for concurrent use.
// The caller must always Close, even after Next returns false.
type Stream interface {
    Next() bool          // advances; false on end-of-stream or error
    Event() StreamEvent  // valid only after Next returned true
    Err() error          // nil on clean end-of-stream; normalized *Error otherwise
    Close() error        // idempotent; aborts the upstream connection
}
```

Errors returned by `ChatCompletion`, `StreamChatCompletion`, `HealthCheck`, and `Stream.Err`
are always `*provider.Error` (wrapped with `%w` so `errors.As` works).

## 3. Normalized request

```go
type Request struct {
    // Identity and correlation
    RequestID     string
    UpstreamModel string   // provider-side model name resolved by the registry
    LogicalModel  string   // client-facing name, for telemetry only

    // Content
    Messages []Message
    Tools      []Tool
    ToolChoice *ToolChoice

    // Generation parameters — nil means "not specified by the client";
    // adapters must omit unspecified parameters rather than sending defaults.
    MaxTokens        *int
    Temperature      *float64
    TopP             *float64
    Stop             []string
    PresencePenalty  *float64
    FrequencyPenalty *float64
    Seed             *int64
    ResponseFormat   *ResponseFormat
    Stream           bool
    IncludeUsage     bool

    // Pass-through for provider-specific parameters explicitly allow-listed in
    // configuration. Never populated from arbitrary client input.
    ProviderParams map[string]any

    // Metadata for adapters that support tagging/attribution.
    UserRef string // opaque, non-PII client-supplied `user` value
}

type Message struct {
    Role       Role          // system | user | assistant | tool
    Content    []ContentPart // text and image parts, ordered
    Name       string
    ToolCalls  []ToolCall    // assistant messages
    ToolCallID string        // tool result messages
}

type ContentPart struct {
    Type     PartType // text | image_url | input_audio (FUTURE)
    Text     string
    ImageURL *ImageURL
}
```

Rules:
- Pointer scalars distinguish "unset" from "zero". Sending `temperature: 0` when the client
  said nothing changes model behavior and is a bug.
- `ProviderParams` is populated only from an operator-configured allow-list per route.
  Passing unknown client fields upstream is forbidden (SSRF/quota/abuse surface).
- The request struct is treated as immutable by adapters. Adapters that need to mutate copy first.

## 4. Normalized response

```go
type Response struct {
    UpstreamID    string          // provider's response id, internal use only
    UpstreamModel string          // the model the provider says served it
    Created       time.Time
    Choices       []Choice
    Usage         Usage
    Raw           json.RawMessage // retained only when debug capture is enabled
}

type Choice struct {
    Index        int
    Message      Message
    FinishReason FinishReason // stop | length | tool_calls | content_filter | error | unknown
    LogProbs     *LogProbs
}

type Usage struct {
    PromptTokens     *int
    CompletionTokens *int
    TotalTokens      *int
    // Optional, provider-dependent; nil when not reported.
    CachedPromptTokens *int
    ReasoningTokens    *int
    Source             UsageSource // reported | estimated | unknown
}

type StreamEvent struct {
    Type         StreamEventType // delta | tool_call_delta | usage | done
    Index        int
    ContentDelta string
    ToolCallDelta *ToolCallDelta
    FinishReason  FinishReason
    Usage         *Usage // only on the final event, when available
}
```

`Usage.Source` is mandatory and load-bearing: cost reporting distinguishes measured from
estimated data. Nil token counts are never coerced to `0`.

## 5. Normalized error

```go
type Error struct {
    Kind       Kind          // classification driving all policy decisions
    Provider   string
    Model      string        // upstream model, when known
    HTTPStatus int           // upstream status, 0 for transport-level failures
    Code       string        // provider's own error code, verbatim
    Message    string        // provider's message, truncated and redacted
    RetryAfter time.Duration // from Retry-After / provider hint; 0 if absent
    Retryable  bool          // derived from Kind; may be narrowed by the adapter
    Cause      error
}

type Kind uint8

const (
    KindUnknown Kind = iota
    KindAuth                // upstream credentials rejected
    KindPermission          // credential valid, action not allowed
    KindInvalidRequest      // upstream rejected our request shape
    KindNotFound            // upstream model/endpoint does not exist
    KindRateLimit           // 429 / quota
    KindQuotaExceeded       // hard billing/quota stop, not a transient limit
    KindContextLength       // prompt/output exceeded model limits
    KindContentFilter       // upstream refused on policy grounds
    KindOverloaded          // 503/529, capacity, "model is overloaded"
    KindUpstreamError       // other 5xx
    KindTimeout             // deadline exceeded on our side
    KindNetwork             // DNS, dial, TLS, connection reset
    KindMalformedResponse   // response could not be normalized
    KindUnsupported         // capability not supported by this adapter/model
    KindCanceled            // client disconnected / context cancelled
)
```

Classification is normative. The mapping from `Kind` to retryability, to fallback
behavior, and to client-facing HTTP status is defined once in
[failure-handling.md](failure-handling.md) and [../api/errors.md](../api/errors.md).
Adapters choose the `Kind`; they do not choose the policy.

## 6. Capabilities

```go
type Capabilities struct {
    Streaming        bool
    Tools            bool
    ParallelTools    bool
    JSONMode         bool
    JSONSchema       bool
    Vision           bool
    Logprobs         bool
    Seed             bool
    StopSequences    int  // max supported, 0 = unsupported
    ContextWindow    int  // total tokens
    MaxOutputTokens  int
    SupportsUsageInStream bool
}
```

- Declared per (adapter, upstream model) in configuration, validated at load.
- Consumed by the capability filter at lifecycle stage 7, before any provider call.
- `SupportsUsageInStream=false` implies streaming usage will be `estimated`.
- A capability declared but not actually supported shows up as a `KindInvalidRequest`
  from upstream — which is why adapter contract tests assert declarations against
  recorded fixtures.

## 7. Provider configuration

```yaml
providers:
  - name: provider_a              # unique; matches adapter Name()
    adapter: openai               # which adapter implements it
    enabled: true
    base_url: https://api.provider-a.example/v1
    credential_ref: PROVIDER_A_API_KEY   # env var or *_FILE; never an inline secret
    timeouts:
      connect: 2s
      attempt: 60s                # per attempt; overall deadline is global
      stream_idle: 30s            # no event for this long => treat as network failure
    limits:
      max_concurrent: 256         # 0 = unlimited
      max_response_bytes: 16MiB
    health_check:
      enabled: true
      interval: 15s
      timeout: 3s
      failure_threshold: 3        # consecutive failures => unhealthy
      success_threshold: 2        # consecutive successes => healthy
    retry_hints:
      respect_retry_after: true
      max_retry_after: 10s        # ignore absurd values, fall back instead
    models:
      - upstream_model: a-large-1
        capabilities: { streaming: true, tools: true, json_schema: true,
                        vision: true, context_window: 200000, max_output_tokens: 8192,
                        supports_usage_in_stream: true }
```

Invariants:
- `base_url` must match `INFERROUTE_PROVIDER_URL_ALLOWLIST` (SSRF defense, S6). A
  non-matching URL fails startup.
- `credential_ref` names an environment variable or file path; the value is read once at
  startup, stored in memory, and never written anywhere.
- Unknown YAML keys fail validation — silent typos in provider config are outages.

## 8. Health checking

Owned by `internal/reliability`, not by adapters. The checker calls
`Provider.HealthCheck` on an interval and maintains a state machine per provider:

```mermaid
stateDiagram-v2
    [*] --> Unknown
    Unknown --> Healthy: success_threshold consecutive successes
    Unknown --> Unhealthy: failure_threshold consecutive failures
    Healthy --> Degraded: 1 failure
    Degraded --> Healthy: success_threshold consecutive successes
    Degraded --> Unhealthy: failure_threshold consecutive failures
    Unhealthy --> Degraded: 1 success
```

- `Unknown` at boot: the provider is **eligible** (fail-open) so a slow first probe does not
  make the gateway useless; `Unknown` is deprioritized behind `Healthy`.
- `Degraded` providers remain eligible as last resort. `Unhealthy` are filtered out.
- Health state is distinct from the circuit breaker: health is *proactive probing*, the
  breaker is *reactive to real traffic*. Either can exclude a provider.
- `HealthCheck` must be cheap: a models-list call or a documented lightweight endpoint.
  It must never perform a paid completion.
- Transitions are persisted to `provider_health` (Phase 7) and exported as metrics.

## 9. Adding a new provider

The checklist. Steps 1–3 happen **before** any code.

1. **Document it.** Add the provider to the registry config docs and note its quirks
   (auth scheme, error body shape, streaming framing, usage reporting, rate-limit headers).
   If it changes a normalized type, write an ADR first.
2. **Confirm no existing adapter covers it.** If the vendor is OpenAI-wire-compatible, use
   `openai_compatible` with configuration — **do not write a new adapter.** Check
   `internal/provider/` before writing anything (see `AGENTS.md`).
3. **Add a task** in [../TASKS.md](../TASKS.md) with an ID; do not free-solo it.
4. Create `internal/provider/<name>/` with `provider.go`, `translate.go`, `errors.go`,
   `stream.go`, `capabilities.go`.
5. Implement `Provider`. Keep vendor structs unexported and inside the package.
6. Map every documented vendor error condition to a `Kind`. Unmapped conditions must
   default to `KindUpstreamError` and increment `provider_unclassified_errors_total`.
7. Record HTTP fixtures (`testdata/*.json`) for: success, streaming success, 400, 401, 403,
   404, 429 with and without `Retry-After`, 500, 503/overloaded, malformed body, and a
   truncated stream.
8. Register the adapter in the provider registry constructor (the single allowed
   switch/map over adapter names).
9. Run the shared contract test suite — it must pass with **zero adapter-specific
   exemptions**. An exemption requires an ADR.
10. Add capability declarations and prices to the registry config.
11. Update [../api/openai-compatibility.md](../api/openai-compatibility.md) if client-visible
    behavior differs, and [../CHANGELOG.md](../CHANGELOG.md).
12. Verify against the live provider once, manually, and record the result in the task's
    verification note.

## 10. Contract test suite (shared, Phase 2)

Every adapter runs the same table-driven suite. It is the primary defense against
provider-specific behavior leaking upward. `providertest.Run` owns the fixed Phase 2 scenario
catalogue and assertions; an adapter supplies only a `providertest.Factory` that loads the
matching recorded fixture and reports vendor-neutral wire observations. Missing fixtures or
observers fail closed. Streaming scenarios are a second fixed group activated for every adapter
in Phase 9; they are phase-gated, not adapter-specific exemptions. Adapter response parsers wrap
their fuzz target with `providertest.FuzzResponseParser`.

| Case | Assertion |
|------|-----------|
| Simple completion | Normalized response has text, `finish_reason=stop`, usage reported |
| System + multi-turn | Message ordering and roles preserved in the wire request |
| Unset parameters | Omitted from the upstream request (not sent as zeros) |
| Tool call response | `finish_reason=tool_calls`, tool call id/name/args normalized |
| Tool result round trip | Tool result message accepted and correctly shaped |
| `max_tokens` truncation | `finish_reason=length` |
| Content filter | `KindContentFilter`, not a generic 400 |
| 401 | `KindAuth`, `Retryable=false` |
| 429 with `Retry-After: 3` | `KindRateLimit`, `RetryAfter=3s`, `Retryable=true` |
| 429 without header | `KindRateLimit`, `RetryAfter=0`, `Retryable=false` (fall back) |
| 500 / 503 / 529 | `KindUpstreamError`, `Retryable=true` / `KindOverloaded`, `Retryable=false` (fall back first) |
| Context length error | `KindContextLength`, `Retryable=false` |
| Malformed JSON body | `KindMalformedResponse`, no panic, body not echoed |
| Connection reset | `KindNetwork`, `Retryable=true` |
| Context cancelled | `KindCanceled`, no retry, upstream connection closed |
| Deadline exceeded | `KindTimeout`, request abandoned within the deadline + slack |
| Oversized response | Aborted at the byte limit, `KindMalformedResponse`, memory bounded |
| Stream: normal | Events in order, final usage when supported, clean `Err()==nil` |
| Stream: truncated | `Err()` is `KindNetwork`/`KindMalformedResponse`, `Close()` releases resources |
| Stream: error event mid-stream | Surfaced via `Err()`, prior events preserved |
| Capabilities declaration | Matches what the recorded fixtures demonstrate |
| Credential redaction | The credential never appears in any error message or log |
| Concurrency | 100 parallel calls, no data race under `-race` |
