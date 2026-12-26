# API Endpoints

Status: **Authoritative** (contract; implementation status below)
Last updated: 2026-09-01

Canonical endpoint reference. Error bodies are defined in [errors.md](errors.md);
OpenAI field-level compatibility in [openai-compatibility.md](openai-compatibility.md).

Base URL in examples: `http://localhost:8080`. Public listener is `:8080`; the internal <!-- contract-ref public_listener_port=8080 -->
listener `:9464` is separate and must never be exposed publicly. <!-- contract-ref internal_listener_port=9464 -->

IR-013 implements internal `/metrics` (process collectors and build/start gauges) and optional
internal `/debug/pprof/`. IR-018 implements public `/health` and `/ready`; readiness starts with
config and registry `ok`, and becomes permanently false during drain. IR-014 supplies request IDs
and panic recovery on the public listener; IR-015 supplies canonical API errors. IR-017 wires
`POST /v1/chat/completions`: a valid, non-streaming request returns the canonical 503
`no_provider_available` envelope until Phase 2 configures providers, while invalid requests return
their canonical 400 error. The route enforces configured body and JSON-depth limits, requires
an `application/json` media type, and renders canonical 413, 415, and 405 errors; the 405 response
includes `Allow: POST`. IR-019 serves the static model list and exact-id lookup. IR-020 applies
request deadlines, streaming body limits, security headers and configured CORS to the public
handler; unknown paths return canonical request-correlated `404 not_found`. The public listener
never serves metrics or profiling.

Direct construction of the public router without a readiness gate also returns the same 503
response (IR-027); server construction still rejects a missing shared readiness dependency.

---

## 1. Summary

| Method | Path | Auth | Phase | Purpose |
|--------|------|------|-------|---------|
| POST | `/v1/chat/completions` | key | 1 (stub) → 2 (real) → 9 (streaming) | Chat completion |
| POST | `/v1/responses` | key | 9 | Responses API (stateless subset) |
| GET | `/v1/models` | key | 1 (static) → 3 (registry) | List models available to the key |
| GET | `/v1/models/{model}` | key | 1 (exact id) → 3 (aliases) | Model detail |
| GET | `/health` | none | 1 | Liveness |
| GET | `/ready` | none | 1 | Readiness (dependencies) |
| GET | `/metrics` | none, **internal listener only** | 1 | Prometheus scrape |
| GET | `/admin/v1/*` | admin | 11 | Administration (separate document when built) |

Unlisted paths return `404 not_found` in the standard envelope. Unsupported methods on
listed paths return `405 method_not_allowed` with an `Allow` header.

## 2. Authentication

```
Authorization: Bearer ir_sk_live_a1b2c3d4_<secret>
```

`X-Api-Key: <key>` is accepted as an alternative for client libraries that cannot set
`Authorization`. If both are present and differ, the request is rejected with `400
conflicting_credentials`. Details: [../SECURITY_MODEL.md](../SECURITY_MODEL.md).

## 3. `POST /v1/chat/completions`

### Request

```json
{
  "model": "ir-chat-large",
  "messages": [
    {"role": "system", "content": "You are concise."},
    {"role": "user",   "content": "Explain circuit breakers in one sentence."}
  ],
  "max_tokens": 200,
  "temperature": 0.2,
  "stream": false
}
```

| Field | Type | Required | Notes |
|-------|------|:--------:|-------|
| `model` | string | yes | Logical model id or alias |
| `messages` | array | yes | Non-empty; roles `system`/`user`/`assistant`/`tool` |
| `max_tokens` | int | no | ≥ 1; must not exceed the model's `max_output_tokens` |
| `max_completion_tokens` | int | no | Accepted as an alias of `max_tokens`; both present ⇒ `400` |
| `temperature` | number | no | `[0, 2]` |
| `top_p` | number | no | `(0, 1]` |
| `n` | int | no | Must be `1` in 1.0; `> 1` ⇒ `400 unsupported_parameter` |
| `stream` | bool | no | `true` requires Phase 9; before that ⇒ `400 streaming_not_enabled` |
| `stream_options.include_usage` | bool | no | Emits a final usage chunk |
| `stop` | string or array | no | Max entries per model capability |
| `presence_penalty`, `frequency_penalty` | number | no | `[-2, 2]` |
| `seed` | int | no | Pass-through where the provider supports it |
| `tools`, `tool_choice` | array/object | no | Requires the `tools` capability |
| `response_format` | object | no | `text`, `json_object`, `json_schema` per capability |
| `user` | string | no | Opaque; recorded as `user_ref`, never used for auth |
| `logprobs`, `top_logprobs` | bool/int | no | Requires the `logprobs` capability |
| `metadata` | object | no | Ignored (accepted for compatibility, not stored in 1.0) |

Unknown fields are rejected (`400 unknown_parameter`) unless they are on the documented
pass-through allow-list. Silent ignoring of unknown fields hides client bugs.

### Response — 200

```json
{
  "id": "chatcmpl_01J8XZ4T7QK9P2M6RN3V5WY0BC",
  "object": "chat.completion",
  "created": 1772582400,
  "model": "ir-chat-large",
  "choices": [{
    "index": 0,
    "message": {"role": "assistant", "content": "A circuit breaker stops..."},
    "finish_reason": "stop"
  }],
  "usage": {"prompt_tokens": 24, "completion_tokens": 18, "total_tokens": 42}
}
```

- `model` echoes the **logical** model requested. The upstream model appears only in
  `X-InferRoute-Model`.
- `id` is generated by InferRoute and is derivable from the `request_id`, so a client-reported
  `id` is traceable in logs.
- `usage` is omitted only when no token data is available at all; it is never fabricated.

### Response headers

| Header | Always | Value |
|--------|:------:|-------|
| `X-Request-Id` | yes | Correlation id |
| `X-InferRoute-Provider` | on success | Provider that served the request |
| `X-InferRoute-Model` | on success | Upstream model name |
| `X-InferRoute-Attempts` | on success | Provider attempts made (`0` on cache hit) |
| `X-InferRoute-Cache` | yes | `hit` / `miss` / `bypass` |
| `X-RateLimit-Limit`, `-Remaining`, `-Reset` | yes | Requests-per-minute window state |
| `Retry-After` | on 429/503 | Seconds |

### Streaming (Phase 9)

`"stream": true` ⇒ `Content-Type: text/event-stream`, `Cache-Control: no-cache`,
`X-Accel-Buffering: no`.

```
data: {"id":"chatcmpl_01J...","object":"chat.completion.chunk","created":1772582400,"model":"ir-chat-large","choices":[{"index":0,"delta":{"role":"assistant"},"finish_reason":null}]}

data: {"id":"chatcmpl_01J...","object":"chat.completion.chunk","created":1772582400,"model":"ir-chat-large","choices":[{"index":0,"delta":{"content":"A circuit"},"finish_reason":null}]}

data: {"id":"chatcmpl_01J...","object":"chat.completion.chunk","created":1772582400,"model":"ir-chat-large","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: {"id":"chatcmpl_01J...","object":"chat.completion.chunk","created":1772582400,"model":"ir-chat-large","choices":[],"usage":{"prompt_tokens":24,"completion_tokens":18,"total_tokens":42}}

data: [DONE]

```

Rules:
- Every event is `data: <json>\n\n`. The terminal event is exactly `data: [DONE]\n\n`.
- The usage chunk appears only with `stream_options.include_usage: true`, immediately
  before `[DONE]`, with an empty `choices` array.
- Errors **before** the first byte use the normal JSON error envelope with the proper HTTP
  status. Errors **after** streaming has begun are emitted as a terminal SSE error event
  (see [errors.md §5](errors.md#5-streaming-errors)) — the HTTP status is already `200` and
  cannot be changed.
- No retry or fallback occurs after the first byte.
- Client disconnect cancels the upstream call within 100 ms.

## 4. `POST /v1/responses`

**Stateless subset only** (Phase 9). Server-side conversation state is FUTURE.

```json
{
  "model": "ir-chat-large",
  "input": "Explain circuit breakers in one sentence.",
  "max_output_tokens": 200,
  "temperature": 0.2,
  "stream": false
}
```

| Field | Support |
|-------|---------|
| `input` (string, or array of message-like items) | supported |
| `instructions` | supported (mapped to a system message) |
| `max_output_tokens`, `temperature`, `top_p`, `stop` | supported |
| `tools`, `tool_choice` | supported where the model declares `tools` |
| `text.format` / structured output | supported where declared |
| `stream` | supported (SSE, typed events) |
| `store` | **not supported** ⇒ `400 unsupported_parameter` |
| `previous_response_id` | **not supported** ⇒ `400 unsupported_parameter` |
| `background`, `truncation`, `include`, `reasoning` | **not supported** in 1.0 |

Response:

```json
{
  "id": "resp_01J8XZ4T7QK9P2M6RN3V5WY0BC",
  "object": "response",
  "created_at": 1772582400,
  "model": "ir-chat-large",
  "status": "completed",
  "output": [{
    "type": "message",
    "role": "assistant",
    "content": [{"type": "output_text", "text": "A circuit breaker stops..."}]
  }],
  "usage": {"input_tokens": 24, "output_tokens": 18, "total_tokens": 42}
}
```

Internally this maps onto the same normalized request/response as chat completions — there
is exactly **one** inference pipeline. Unsupported parameters are rejected explicitly rather
than ignored, so clients never believe state is being stored when it is not.

## 5. `GET /v1/models`

Phase 1 lists the single built-in logical model from an immutable in-memory registry. Authentication
and per-key allow-list filtering arrive in Phase 6; aliases and configured metadata arrive in Phase 3.

```json
{
  "object": "list",
  "data": [{
    "id": "ir-chat-large",
    "object": "model",
    "created": 1772582400,
    "owned_by": "inferroute"
  }]
}
```

- The Phase 1 response intentionally contains only OpenAI model fields. IR-044 adds the
  `inferroute` metadata extension when the configured registry replaces this static catalogue.
- Once authentication lands, `providers` is included only for `models:read:detail`; aliases remain
  alternate lookup names rather than separate list entries.

The planned IR-044 extension on each configured model is:

```json
"inferroute": {
  "aliases": ["gpt-4o", "claude-sonnet-latest"],
  "context_window": 200000,
  "max_output_tokens": 8192,
  "capabilities": ["streaming", "tools", "json_schema", "vision"],
  "providers": ["provider_a", "provider_b"],
  "status": "available",
  "deprecated": false
}
```

`GET /v1/models/{model}` returns a single object in the same shape. Phase 1 performs exact logical-id
lookup and returns `404 model_not_found` for an unknown id. Once per-key filtering exists, a hidden
model returns the same 404 rather than disclosing its existence with a 403.

## 6. `GET /health`

Liveness only: is this process running and able to serve HTTP? Never touches dependencies.

```json
{"status": "ok"}
```

Always `200` while the process is alive. Unauthenticated. No version, build, uptime, or dependency detail — health
endpoints are internet-reachable in many deployments and must not be reconnaissance tools.

## 7. `GET /ready`

Readiness: should the load balancer send traffic here?

```json
{
  "status": "ready",
  "checks": {
    "config": "ok",
    "registry": "ok",
    "registry": "not_ready"
  }
}
```

| Condition | Status |
|-----------|--------|
| All registered required checks pass | `200 ready` |
| A required dependency unreachable **at boot** (never yet succeeded) | `503 not_ready` |
| A required dependency lost **after** boot, degradation path active | `200 ready` with `"status":"degraded"` and the failing check named |
| Zero healthy providers | `200 ready`, `"status":"degraded"` — the gateway still answers `/v1/models` and returns honest 503s |

Rationale: flapping a whole fleet out of the load balancer because Redis blipped converts a
degradation into an outage. `/ready` gates cold start; metrics and alerts handle degradation.

Requests-per-second on `/health` and `/ready` are rate-limited per source IP and excluded
from usage accounting and latency metrics.

## 8. `GET /metrics` (internal listener, `:9464`)

Prometheus text format. Bound to the internal listener only, never routed through public
ingress. See [../OBSERVABILITY.md](../OBSERVABILITY.md) for the metric catalogue.

`/debug/pprof/*` is served on the internal listener **only when**
`INFERROUTE_ENABLE_PPROF=true`, default false.

## 9. Versioning and compatibility

- `/v1` is the OpenAI-compatible surface. Its request/response shapes do not change
  incompatibly; new capabilities arrive as new optional fields.
- Additive changes (new optional request field, new response field, new `inferroute`
  extension key) are minor.
- Any breaking change requires a new path prefix and an ADR. "It's cleaner" is not a reason.
- `/admin/v1` is explicitly unstable until Phase 11 completes.
- Deprecations are announced in [../CHANGELOG.md](../CHANGELOG.md), signalled with a
  `Warning` response header, and kept working for at least one minor release.

## 10. Global limits

| Limit | Env | Default |
|-------|-----|---------|
| Max request body | `INFERROUTE_MAX_BODY_BYTES` | 4 MiB |
| Max messages per request | `INFERROUTE_MAX_MESSAGES` | 512 |
| Max tools per request | `INFERROUTE_MAX_TOOLS` | 128 |
| Max header bytes | `INFERROUTE_MAX_HEADER_BYTES` | 64 KiB |
| Max upstream response bytes | `INFERROUTE_MAX_UPSTREAM_BYTES` | 16 MiB |
| Request deadline (non-stream / stream) | `INFERROUTE_REQUEST_TIMEOUT` / `_STREAM_REQUEST_TIMEOUT` | 120 s / 600 s |

Application payload/item limits return `413 payload_too_large` or `400 too_many_items` with
the offending limit named. Oversized HTTP headers are rejected by the transport before handlers
run with plain-text 431; they do not receive the application error envelope or request ID.
