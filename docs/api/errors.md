# API Errors

Status: **Authoritative** (contract; canonical renderer implemented by IR-015)
Last updated: 2026-09-01

One error envelope, one rendering function, one catalogue. Handlers never construct error
bodies inline.

IR-013 serves the bootstrap readiness gate and operational endpoints; IR-015 implements the
canonical error type and renderer. IR-017 wires `/v1/chat/completions` through that renderer.
Transport failures rejected by Go's HTTP server
before a handler runs cannot carry this envelope or a request ID. In particular, oversized
headers return plain-text `431 Request Header Fields Too Large`; header-read timeout closes
the connection. Unknown routes currently use stdlib 404 until the canonical route layer lands.

---

## 1. Envelope

```json
{
  "error": {
    "message": "Model 'gpt-9' not found.",
    "type": "invalid_request_error",
    "param": "model",
    "code": "model_not_found",
    "request_id": "01J8XZ4T7QK9P2M6RN3V5WY0BC"
  }
}
```

| Field | Always | Meaning |
|-------|:------:|---------|
| `message` | yes | Human-readable, actionable, no internals, no upstream body echo |
| `type` | yes | OpenAI-compatible class, so SDK exception mapping works |
| `param` | when applicable | JSON path of the offending field (`messages[2].role`) |
| `code` | yes | **InferRoute-stable identifier — the field clients should switch on** |
| `request_id` | yes | Correlation id, also in `X-Request-Id` |

`type` is one of: `invalid_request_error`, `authentication_error`, `permission_error`,
`not_found_error`, `rate_limit_error`, `api_error`.

`code` is stable across releases. Adding a code is a minor change; changing or removing one
is breaking and requires a `CHANGELOG` entry and a deprecation period.

## 2. Message rules

1. Never include a provider's raw error body, a stack trace, a SQL error, a hostname, an
   internal path, or a credential (even partially).
2. Never disclose which provider failed. Provider identity is operator information; it goes
   to logs, metrics, and `X-InferRoute-Provider` on success — not into client error text.
3. Client-fixable errors state precisely what to fix, including the limit that was exceeded.
4. Server-side errors say only that an upstream/internal failure occurred, plus the
   `request_id` to quote in a support request.
5. Messages are stable strings with interpolated values, not free-form text — they are
   asserted by golden tests.

Right: `"max_tokens (16000) exceeds the maximum output length for model 'ir-chat-large' (8192)."`
Wrong: `"provider_a returned: {\"error\":{\"message\":\"invalid api key sk-abc…\"}}"`

## 3. Catalogue

### 400 — `invalid_request_error`

| `code` | When |
|--------|------|
| `invalid_json` | Body is not valid JSON <!-- contract-ref invalid_json_code=invalid_json --> |
| `unknown_parameter` | Unrecognized field (`param` names it) |
| `unsupported_parameter` | Known but unsupported field (`n>1`, `logit_bias`, `store`, `previous_response_id`, legacy `functions`) |
| `missing_parameter` | Required field absent |
| `invalid_parameter_value` | Wrong type or out of range |
| `messages_empty` | `messages` is empty |
| `invalid_role` | Unsupported role value |
| `invalid_message_content` | Malformed content parts |
| `invalid_tool_definition` | Tool schema malformed or name pattern invalid |
| `invalid_response_format` | `response_format` malformed or schema invalid |
| `too_many_items` | Message/tool/stop count over the limit (`param` names which) |
| `context_length_exceeded` | Estimated prompt tokens exceed every candidate's context window |
| `max_tokens_too_large` | `max_tokens` exceeds the model's max output |
| `unsupported_capability` | Requested feature unsupported by every candidate route |
| `streaming_not_enabled` | `stream: true` before Phase 9 |
| `content_filter` | Upstream refused on policy grounds |
| `conflicting_credentials` | `Authorization` and `X-Api-Key` disagree |
| `invalid_model_format` | `model` fails the identifier pattern |

### 401 — `authentication_error`

| `code` | When |
|--------|------|
| `invalid_api_key` | Missing, malformed, unknown, mismatched, disabled, revoked, or expired key |

**One code only.** All authentication failures return an identical body and comparable
timing. The specific reason is logged and counted, never disclosed. A distinguishable
"unknown key" vs "bad secret" response is a key-enumeration oracle.

### 403 — `permission_error`

| `code` | When |
|--------|------|
| `insufficient_scope` | Key lacks the required scope |
| `model_access_denied` | Model exists but is not in the key's allow-list and the key may know it exists |
| `admin_required` | Admin endpoint accessed with a non-admin principal |

For models the key must not even know exist, return `404 model_not_found` instead.

### 404 — `not_found_error`

| `code` | When |
|--------|------|
| `model_not_found` | Unknown model/alias, retired model, or an intentionally hidden model |
| `not_found` | Unknown path |

### 405 / 413 / 415 / 429

| Status | `type` | `code` | When |
|--------|--------|--------|------|
| 405 | `invalid_request_error` | `method_not_allowed` | Wrong method (`Allow` header set) |
| 413 | `invalid_request_error` | `payload_too_large` | Body over `MAX_BODY_BYTES` |
| 415 | `invalid_request_error` | `unsupported_media_type` | Not `application/json` |
| 429 | `rate_limit_error` | `rate_limit_exceeded` | InferRoute rpm/tpm limit hit (`Retry-After` set) |
| 429 | `rate_limit_error` | `quota_exceeded` | Spend cap or hard quota reached (Phase 8) |
| 429 | `rate_limit_error` | `provider_rate_limited` | All candidate providers rate-limited us |

`rate_limit_exceeded` (the client's own budget) and `provider_rate_limited` (upstream
capacity) are separate codes because the client's remediation differs: slow down vs retry
later.

### 5xx — `api_error`

| Status | `code` | When |
|--------|--------|------|
| 500 | `internal_error` | Unexpected failure or recovered panic. Body carries only the `request_id`. |
| 502 | `upstream_error` | Provider failure not otherwise classified; attempts exhausted |
| 502 | `upstream_invalid_response` | Provider response could not be normalized |
| 502 | `provider_configuration_error` | Provider rejected **our** credentials/config (`KindAuth`, `KindPermission`, `KindNotFound`, `KindQuotaExceeded`) |
| 503 | `no_provider_available` | Every candidate filtered out (unhealthy, circuit open, none configured) |
| 503 | `service_unavailable` | A required dependency is unavailable at boot, or shutting down |
| 504 | `gateway_timeout` | Request deadline exceeded |

`provider_configuration_error` is deliberately distinct: it is an operator alert, not a
client problem, and separating it prevents "502 storms" from hiding a wrong API key.

### Non-standard, logged only

| Status | Meaning |
|--------|---------|
| 499 | Client closed the connection. Not sent (nobody is listening); used in logs and metrics to keep client disconnects out of the error rate. |

## 4. Kind → status mapping

Authoritative mapping from `provider.Kind` (see
[../architecture/provider-system.md](../architecture/provider-system.md)) to the client
response, applied only after retries and fallbacks are exhausted.

| `Kind` | Status | `code` |
|--------|--------|--------|
| `KindInvalidRequest` | 400 | `invalid_parameter_value` (or a more specific validation code) |
| `KindContextLength` | 400 | `context_length_exceeded` |
| `KindContentFilter` | 400 | `content_filter` |
| `KindUnsupported` | 400 | `unsupported_capability` |
| `KindRateLimit` | 429 | `provider_rate_limited` |
| `KindQuotaExceeded` | 502 | `provider_configuration_error` |
| `KindAuth`, `KindPermission`, `KindNotFound` | 502 | `provider_configuration_error` |
| `KindOverloaded` | 503 | `upstream_error` |
| `KindUpstreamError`, `KindNetwork`, `KindUnknown` | 502 | `upstream_error` |
| `KindMalformedResponse` | 502 | `upstream_invalid_response` |
| `KindTimeout` | 504 | `gateway_timeout` |
| `KindCanceled` | 499 | logged only |

## 5. Streaming errors

Once the response has started (`200` + `text/event-stream`), the status cannot change.

**Before the first byte** — normal JSON envelope with the correct status. Retry and fallback
are still available.

**After the first byte** — a terminal SSE error event, then `[DONE]`, then close:

```
data: {"error":{"message":"Upstream connection failed mid-stream.","type":"api_error","code":"stream_interrupted","request_id":"01J..."}}

data: [DONE]

```

Rules:
- No retry, no fallback, no re-attempt. The partial output already delivered stands.
- `inferroute_stream_broken_total{provider,reason}` increments.
- Partial usage is recorded with `outcome='stream_interrupted'`.
- Codes used mid-stream: `stream_interrupted` (transport/upstream failure),
  `stream_timeout` (idle timeout exceeded), `content_filter` (upstream refused mid-generation).
- Clients must treat a stream that ends without a `finish_reason` as failed. This is
  documented because the HTTP status will say `200`.

## 6. Implementation requirements

1. A single `apperr.Error` type carries `{Code, Type, HTTPStatus, Message, Param, Kind, Cause}`.
2. A single renderer writes the envelope, sets `X-Request-Id`, and (for 429/503) `Retry-After`.
   No handler writes an error body directly. Enforced by review and by a lint rule banning
   `http.Error` outside the renderer.
3. Constructors are exhaustive and typed: `apperr.InvalidParam(param, msg)`,
   `apperr.NotFound(...)`, `apperr.Upstream(kind, cause)` — not free-form string building.
4. Every code in this document exists as a Go constant, and a test asserts the constant set
   and the document table match exactly. Documentation drift here breaks clients.
5. `Cause` is never serialized. It is logged with the `request_id`.
6. Golden-file tests cover the rendered body of every code (Phase 1 onward).
7. Panics are recovered, logged with the stack at error level, and returned as
   `500 internal_error` — the stack never reaches the client.
