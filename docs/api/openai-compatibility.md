# OpenAI Compatibility

Status: **Authoritative** (contract; strict chat request types/decoder implemented by IR-016)
Last updated: 2026-09-01
Related: [ADR-0002](../adr/0002-openai-compatible-api-as-the-contract.md)

The compatibility promise: **an application using an official OpenAI SDK works against
InferRoute by changing `base_url` and the API key, with no other code change**, for the
endpoints and fields listed as *supported* below.

Everything not listed here is unsupported. Unsupported is stated explicitly and returned as
an error — never silently ignored.

---

## 1. Client setup

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:8080/v1",
    api_key="ir_sk_live_a1b2c3d4_...",
)

resp = client.chat.completions.create(
    model="ir-chat-large",
    messages=[{"role": "user", "content": "Hello"}],
)
```

```bash
curl http://localhost:8080/v1/chat/completions \
  -H "Authorization: Bearer $INFERROUTE_KEY" \
  -H "Content-Type: application/json" \
  -d '{"model":"ir-chat-large","messages":[{"role":"user","content":"Hello"}]}'
```

Verified compatibility targets (asserted by integration tests in Phase 9):
`openai-python`, `openai-node`, `curl`. LangChain / LlamaIndex / Vercel AI SDK are expected
to work by virtue of using those shapes but are not gated in CI in 1.0.

## 2. Endpoint coverage

| OpenAI endpoint | InferRoute | Notes |
|-----------------|-----------|-------|
| `POST /v1/chat/completions` | **supported** | Primary surface |
| `POST /v1/responses` | **partial** | Stateless subset, see §6 |
| `GET /v1/models`, `GET /v1/models/{id}` | **supported** | Phase 1 static catalogue; per-key filtering arrives with auth in Phase 6 |
| `POST /v1/completions` (legacy) | **not supported** — `404` | Deprecated upstream; no consumer |
| `POST /v1/embeddings` | not supported (FUTURE) | Would need its own routing/cost model |
| `POST /v1/images/*`, `/v1/audio/*` | not supported (FUTURE) | |
| `/v1/assistants`, `/v1/threads`, `/v1/vector_stores` | not supported (non-goal N5) | Stateful, out of scope |
| `/v1/files`, `/v1/batches`, `/v1/fine_tuning/*` | not supported (non-goal N5) | |
| `/v1/moderations` | not supported (FUTURE) | |

## 3. `chat.completions` request fields

| Field | Support | Behavior |
|-------|---------|----------|
| `model` | supported | Resolved through the registry; aliases accepted |
| `messages` | supported | `system`, `user`, `assistant`, `tool` roles |
| `messages[].content` (string) | supported | |
| `messages[].content` (array of parts) | supported | `text`, `image_url` (needs `vision` capability) |
| `messages[].name` | supported | Passed through where the provider supports it |
| `messages[].tool_calls` | supported | Assistant turns in tool loops |
| `messages[].tool_call_id` | supported | Tool result messages |
| `messages[].role: "developer"` | supported | Mapped to `system` |
| `messages[].role: "function"` (legacy) | **not supported** | Use `tool`; `400 unsupported_parameter` |
| `max_tokens` | supported | Validated against `max_output_tokens` |
| `max_completion_tokens` | supported | Alias of `max_tokens`; both ⇒ `400` |
| `temperature`, `top_p` | supported | Range-validated; unset means unset |
| `n` | **must be 1** | `> 1` ⇒ `400 unsupported_parameter` |
| `stream` | supported (Phase 9) | Before Phase 9 ⇒ `400 streaming_not_enabled` |
| `stream_options.include_usage` | supported | Final usage chunk |
| `stop` | supported | Count limited by capability |
| `presence_penalty`, `frequency_penalty` | supported | Dropped for providers that lack them, with a `param_dropped` counter and a debug log |
| `seed` | supported where declared | Otherwise dropped with a counter |
| `logit_bias` | **not supported** | `400 unsupported_parameter` — semantics differ too much across providers |
| `logprobs`, `top_logprobs` | supported where declared | |
| `tools`, `tool_choice` | supported | Requires `tools` capability |
| `parallel_tool_calls` | supported where declared | |
| `functions`, `function_call` (legacy) | **not supported** | `400 unsupported_parameter` |
| `response_format: {"type":"text"}` | supported | Default |
| `response_format: {"type":"json_object"}` | supported where declared | |
| `response_format: {"type":"json_schema"}` | supported where declared | Schema validated for shape, not content |
| `user` | supported | Stored as `user_ref`; **never** used for authentication or authorization |
| `metadata` | accepted, ignored in 1.0 | Documented as ignored; not stored |
| `service_tier`, `store`, `prediction`, `audio`, `modalities`, `reasoning_effort` | **not supported** | `400 unsupported_parameter` |
| unknown fields | **rejected** | `400 unknown_parameter` naming the field |

Two deliberate deviations from OpenAI's own behavior:
1. **Unknown fields are rejected**, not ignored. Silently dropping a field the client
   believes is in effect is a debugging nightmare and can change billing or safety behavior.
2. **Unsupported-but-known fields are rejected**, not dropped, except for the small set
   marked "dropped with a counter" (penalties, `seed`) where the parameter is advisory and
   dropping it cannot change correctness. Every drop is counted and visible in metrics.

## 4. `chat.completions` response fields

| Field | Behavior |
|-------|----------|
| `id` | `chatcmpl_<ULID>`, InferRoute-generated, traceable to `request_id`. Upstream ids are not exposed. |
| `object` | `chat.completion` / `chat.completion.chunk` |
| `created` | Unix seconds, InferRoute clock |
| `model` | The **logical** model requested (see §7) |
| `choices[].index` | Always `0` in 1.0 (`n=1`) |
| `choices[].message.role` | Always `assistant` |
| `choices[].message.content` | Text, or `null` when only tool calls were produced |
| `choices[].message.tool_calls` | Normalized `id`/`type`/`function.name`/`function.arguments` (arguments is a JSON **string**, as OpenAI does) |
| `choices[].message.refusal` | Populated when a provider signals a refusal distinctly; otherwise absent |
| `choices[].finish_reason` | `stop`, `length`, `tool_calls`, `content_filter` — see §5 |
| `choices[].logprobs` | When requested and supported; otherwise `null` |
| `usage` | `prompt_tokens`, `completion_tokens`, `total_tokens`; omitted only when nothing is known |
| `system_fingerprint` | Omitted — provider-specific, and echoing one provider's fingerprint for a routed request would be misleading |
| `service_tier` | Omitted |

## 5. `finish_reason` normalization

| Meaning | InferRoute value |
|---------|-----------------|
| Natural end / stop sequence hit | `stop` |
| Output token limit reached | `length` |
| Model requested tool invocation | `tool_calls` |
| Provider policy blocked the content | `content_filter` |
| Anything unrecognized | `stop` + `inferroute_unknown_finish_reason_total{provider}` increment + warn log |

Mapping tables live in each adapter and are asserted by the contract suite. Inventing new
`finish_reason` values would break clients that switch on it.

## 6. `/v1/responses` compatibility

Supported: `input` (string or item array), `instructions`, `max_output_tokens`,
`temperature`, `top_p`, `stop`, `tools`, `tool_choice`, `text.format`, `stream`.

Not supported (each returns `400 unsupported_parameter`, naming the field):
`store`, `previous_response_id`, `background`, `truncation`, `include`, `reasoning`,
`parallel_tool_calls` on providers that lack it, built-in tools (web search, file search,
code interpreter, computer use).

Response shape: `id`, `object: "response"`, `created_at`, `model`, `status`, `output[]`
(`message` items with `output_text` content parts), `usage` with `input_tokens` /
`output_tokens` / `total_tokens`.

Streaming uses typed SSE events (`response.created`, `response.output_text.delta`,
`response.completed`) rather than chat chunk framing.

**Stateful behavior is not emulated.** A gateway that pretends to store conversations
without storing them is worse than one that says no.

## 7. Model naming

- Clients use **logical model ids** (`ir-chat-large`) or aliases (`gpt-4o`).
- Aliases exist so an application written against a specific vendor model name keeps working
  when routing changes. Operators define them; InferRoute ships none by default.
- The response `model` field echoes the logical id the client asked for — **not** the
  upstream model. Echoing the upstream name would make a fallback look like a different model
  to the client and break response caching and client-side accounting.
- The upstream model is always available in `X-InferRoute-Model` and in `/admin/v1` usage data.

## 8. Errors

Error bodies use the OpenAI envelope exactly:

```json
{"error": {"message": "…", "type": "invalid_request_error", "param": "messages[0].role", "code": "invalid_role"}}
```

`type` values are the OpenAI set (`invalid_request_error`, `authentication_error`,
`permission_error`, `not_found_error`, `rate_limit_error`, `api_error`), so SDK exception
mapping works. `code` is an InferRoute-stable identifier — richer than OpenAI's and safe to
switch on. Full catalogue: [errors.md](errors.md).

## 9. Known behavioral differences

Documented so they are never "discovered" as bugs:

| # | Difference | Reason |
|---|-----------|--------|
| 1 | Unknown request fields are rejected | Fail loudly rather than change behavior silently |
| 2 | `n > 1`, `logit_bias`, legacy `functions` unsupported | Inconsistent or absent across providers |
| 3 | `system_fingerprint` omitted | Provider-specific; meaningless for a routed request |
| 4 | Response `model` is the logical name | Routing must be invisible to clients |
| 5 | Response `id` is ours, not the provider's | Correlation with our logs and traces |
| 6 | Extra `X-InferRoute-*` response headers | Operability; additive, ignorable |
| 7 | `503 no_provider_available` exists | No OpenAI equivalent; every route was unavailable |
| 8 | Rate-limit headers may reflect InferRoute's limits, not the provider's | We are the limiter of record |
| 9 | A cached response is byte-identical to the original, including `created` | Cache fidelity; `X-InferRoute-Cache: hit` discloses it |
| 10 | Token counts may be `estimated` (marked in usage data, not in the API response) | Some providers omit streaming usage |

## 10. Compatibility test expectations

| Test | Phase | Assertion |
|------|-------|-----------|
| `openai-python` non-streaming | 2 | Official SDK returns a parsed object with no warnings |
| `openai-python` streaming | 9 | `for chunk in stream` yields deltas and terminates cleanly |
| `openai-node` non-streaming + streaming | 9 | Same |
| Tool-calling round trip via SDK | 2/9 | Tool call → tool result → final answer |
| SDK error mapping | 2 | `AuthenticationError`, `RateLimitError`, `BadRequestError`, `APIError` raised correctly per status/type |
| Golden response shapes | 2 | JSON schema of every response compared against committed golden files |
| Unknown/unsupported field rejection | 1 | Every row in §3 marked "not supported" returns the documented code |
| Model listing via SDK | 3 | `client.models.list()` works and is key-scoped |
