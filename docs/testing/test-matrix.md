# Test Matrix

Status: **Authoritative**
Last updated: 2026-09-01
Strategy: [../TESTING_STRATEGY.md](../TESTING_STRATEGY.md)

Every row is a behavior that must be covered by an automated test, with the level that owns it
and the phase in which it becomes required. `IMPL` = the implementing task must include this
test to be `DONE`.

Legend for **Level**: `U` unit · `C` provider contract · `I` integration (in-process) ·
`IS` integration with real Postgres/Redis · `A` API/SDK compatibility · `S` security ·
`L` load.

---

## 1. API surface

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| A-01 | `POST /v1/chat/completions` with a minimal valid body | I | 1 | Accepted, validated, reaches the router stage |
| A-02 | Missing `model` | U, I | 1 | `400 invalid_request_error`, `param: "model"` |
| A-03 | Empty `messages` array | U, I | 1 | `400`, `param: "messages"` |
| A-04 | Unknown top-level field | U, I | 1 | `400 unknown_parameter`, names the field |
| A-05 | `n > 1` | U | 1 | `400 unsupported_parameter` |
| A-06 | `temperature` out of range (`-1`, `2.1`) | U | 1 | `400`, `param: "temperature"` |
| A-07 | Body exceeding `MAX_BODY_BYTES` | I, S | 1 | `413 request_too_large`, rejected before JSON parsing |
| A-08 | JSON deeper than `MAX_JSON_DEPTH` | U, S | 1 | `400`, no stack growth, no panic |
| A-09 | Malformed JSON | U, I | 1 | `400 invalid_request_error`, no internal detail leaked |
| A-10 | Wrong `Content-Type` | I | 1 | `415 unsupported_media_type` |
| A-11 | Unsupported method on a known path | I | 1 | `405` with `Allow` header |
| A-12 | Unknown path | I | 1 | `404 not_found` in the standard envelope (not Go's default text) |
| A-13 | `X-Request-Id` present in every response, including errors | I | 1 | Echoed if valid, generated otherwise |
| A-14 | No provider configured | I | 1 | `503 no_provider_available` — never a fabricated completion |
| A-15 | `GET /v1/models` shape | I, A | 1 | `{object:"list", data:[…]}`; each entry has `id`, `object`, `owned_by` |
| A-16 | `GET /v1/models/{id}` unknown model | I | 1 | `404 model_not_found` |
| A-17 | `/health` returns 200 with no dependency detail | I, S | 1 | Body has no versions, hostnames, or dependency states |
| A-18 | `/ready` degraded vs unready distinction | IS | 7 | Degraded → 200 with `status:"degraded"`; core-dependency failure → 503 |
| A-19 | Successful proxied completion | I | 2 | Response is valid OpenAI shape; `usage` present |
| A-20 | Response headers `X-InferRoute-Provider/-Model/-Attempts/-Cache` | I | 2 | Present and accurate |
| A-21 | `POST /v1/responses` minimal | I, A | 9 | Documented subset works; unsupported fields → `400` |
| A-22 | Official `openai` Python SDK round-trip | A | 2 | Non-streaming and streaming both work unmodified |
| A-23 | Official `openai` Node SDK round-trip | A | 2 | Same |
| A-24 | Error envelope matches documented codes exactly | U | 1 | Table-driven against [../api/errors.md](../api/errors.md); a code not in the doc fails the test |
| A-25 | `finish_reason` normalization from every provider variant | C, U | 2 | Only documented values emitted; unknown → `stop` + `inferroute_unknown_finish_reason_total` |

## 2. Authentication and authorization

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| B-01 | No credential | I, S | 6 | `401 invalid_api_key` |
| B-02 | Malformed key (bad prefix, wrong segments) | U, I | 6 | `401`, identical body to B-01 |
| B-03 | Unknown `key_id` | I, S | 6 | `401`, identical body; dummy HMAC executed |
| B-04 | Correct `key_id`, wrong secret | I, S | 6 | `401`, identical body |
| B-05 | Disabled / revoked / expired key | I | 6 | `401`, reason logged only |
| B-06 | Timing indistinguishability between B-03 and B-04 | S | 6 | Median difference within the documented tolerance over N samples |
| B-07 | Key in a query string | S | 6 | Not accepted as a credential |
| B-08 | Every non-public route rejects an unauthenticated request | S | 6 | Enumerated from the route table; new routes fail the test by default |
| B-09 | Scope enforcement per endpoint | I, S | 6 | Full scope × endpoint matrix; missing scope → `403 insufficient_scope` |
| B-10 | Per-key `model_allowlist` | I | 6 | Disallowed model → `403 model_access_denied` (or `404` per policy) |
| B-11 | Ownership check on usage reads | IS, S | 11 | `member` cannot read another user's usage |
| B-12 | `user` field cannot influence identity or authorization | S | 6 | Changing `user` changes telemetry only |
| B-13 | Key store backed by Postgres; auth cache honors revocation within TTL | IS | 7 | Revoked key rejected within ≤ 30 s; test uses an injected clock |
| B-14 | Postgres down + auth cache miss | IS | 7 | `503 service_unavailable`, **never** `401` |

## 3. Provider adapters

Full case list: [../architecture/provider-system.md §10](../architecture/provider-system.md#10-contract-test-suite-shared-phase-2).
Summarized obligations, run against **every** adapter:

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| C-01 | Normalizes a successful non-streaming response | C | 2 | Canonical `Response`, `Usage.Source = "provider"` |
| C-02 | Normalizes a streaming response into `StreamEvent`s | C | 9 | Deltas ordered, terminal event once, usage when requested |
| C-03 | Maps every documented upstream error to the correct `Kind` | C | 2 | Table of status/body → `Kind`; no `KindUnknown` for documented cases |
| C-04 | Unclassifiable error | C | 2 | IR-031 yields explicit `KindUnknown`; IR-038 increments `inferroute_provider_unclassified_errors_total` when it is observed |
| C-05 | Never retries internally | C | 2 | Fake transport records exactly one attempt |
| C-06 | Never logs above debug; never logs content | C, S | 2 | Log capture asserts no info+ records and no canary |
| C-07 | Honors `ctx` cancellation promptly | C | 2 | Returns within the documented bound; upstream connection closed |
| C-08 | Response byte cap enforced | C, S | 2 | Oversized body → `KindMalformedResponse`, bounded allocation |
| C-09 | Truncated / malformed SSE | C | 9 | `Err()` set, `KindMalformedResponse`, no panic |
| C-10 | `Capabilities()` matches actual behavior | C | 2 | Declared-vs-observed check; mismatch increments `inferroute_capability_declaration_mismatch_total` |
| C-11 | Credential never appears in returned errors | C, S | 2 | Canary credential absent from `Error.Message` and `Error()` output |
| C-12 | `HealthCheck` distinguishes auth failure from unavailability | C | 5 | `KindAuth` vs `KindOverloaded`/`KindNetwork` |
| C-13 | Fuzz the response parser | C | 2 | No panic, no unbounded allocation on arbitrary bytes |

## 4. Registry and routing

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| D-01 | Alias resolves to a logical model | U | 3 | Deterministic resolution |
| D-02 | Duplicate alias/model id in config | U | 3 | Config validation fails at startup |
| D-03 | Route referencing an unknown provider or model | U | 3 | Startup failure with the offending path named |
| D-04 | `priority` strategy ordering | U | 4 | Strict ascending priority; documented tie-break |
| D-05 | `round_robin` fairness | U, IS | 4 / 7 | Even distribution over N calls, within tolerance; shared cursor across instances once Redis lands (Phase 7) |
| D-06 | `weighted` distribution | U | 4 | Observed shares within tolerance of configured weights; weight 0 never selected |
| D-07 | Capability filter | U | 4 | Route lacking a required capability is dropped with reason `capability` |
| D-08 | Permission filter | U | 6 | Provider not permitted for the key dropped with reason `not_permitted` |
| D-09 | Health filter | U | 5 | Unhealthy route dropped with reason `unhealthy` |
| D-10 | Breaker filter and probe admission | U | 5 | `OPEN` dropped (`circuit_open`); `HALF_OPEN` admits at most `probes` concurrent |
| D-11 | No candidates after filtering | U, I | 4 | `503 no_provider_available` with the dominant drop reason |
| D-12 | Decision record completeness | U | 4 | Every candidate has an outcome; attempt order matches the returned list |
| D-13 | Router not re-invoked mid-request | I | 4 | Attempt list is computed once; asserted via the decision record |
| D-14 | Hot reload swaps the snapshot atomically | I | 3 | In-flight requests keep their snapshot; no torn reads under `-race` |
| D-15 | Invalid config on reload | I | 3 | Previous snapshot retained; error logged and counted; no partial application |

## 5. Reliability: retries, breakers, fallback

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| E-01 | Retryable vs terminal classification | U | 5 | Full 16-row matrix from [../architecture/failure-handling.md](../architecture/failure-handling.md) |
| E-02 | Terminal error not retried | U, I | 5 | Exactly one attempt for `KindInvalidRequest`, `KindContextLength`, `KindContentFilter`, `KindPermission` |
| E-03 | Retry count bounded by `MAX_ATTEMPTS` | I | 5 | Never exceeds 3 attempts total |
| E-04 | Backoff bounds and full jitter | U | 5 | Each delay in `[0, min(cap, base·2^n)]`; distribution not constant |
| E-05 | `Retry-After` honored when shorter than the deadline | U, I | 5 | Waits, then retries; exceeds deadline → abandons |
| E-06 | Retry budget exhaustion | U | 5 | Above `RETRY_BUDGET_RATIO`, retries stop; counter increments |
| E-07 | Deadline respected across attempts | I | 5 | Total wall time ≤ request deadline; no attempt starts without remaining budget |
| E-08 | Breaker transition table | U | 5 | CLOSED→OPEN→HALF_OPEN→CLOSED and HALF_OPEN→OPEN, all thresholds |
| E-09 | Minimum-sample guard | U | 5 | Fewer than `min_requests` never opens the breaker |
| E-10 | Fast trip on consecutive auth failures | U | 5 | 3 consecutive `KindAuth` opens immediately |
| E-11 | 429 weighting | U | 5 | Counted at 0.5 toward the failure ratio |
| E-12 | Open-duration backoff and cap | U | 5 | Doubles per consecutive open, capped at 120 s |
| E-13 | Fallback to the next provider | I | 5 | Client sees success; `X-InferRoute-Attempts: 2`; both attempts recorded |
| E-14 | No fallback after the first byte is flushed | I | 9 | Terminal SSE error event; no second provider attempted |
| E-15 | Breaker state shared via Redis | IS | 7 | Remote `OPEN` respected; remote `CLOSED` does not override local `OPEN` |
| E-16 | Health state machine transitions | U, I | 5 | Consecutive-failure/success thresholds; probe interval backoff |
| E-17 | Concurrency cap per provider | I | 5 | Excess attempts queue or shed per policy; cap never exceeded |

## 6. Rate limiting and quotas

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| F-01 | Bucket refill math | U | 6 | Exact token counts across time steps with an injected clock |
| F-02 | Exactly at the limit | U | 6 | The Nth request in a window is allowed; the N+1th is not |
| F-03 | `429` envelope and headers | I | 6 | `rate_limit_exceeded`, `Retry-After`, `X-RateLimit-*` all consistent |
| F-04 | Lua atomicity | IS | 7 | 200 concurrent goroutines admit exactly `capacity` |
| F-05 | Two instances share one limit | IS | 7 | Combined admissions within ±1 of the configured limit |
| F-06 | Redis down → fail open to per-instance | IS | 7 | Requests succeed; `inferroute_ratelimit_degraded_total` increments |
| F-07 | `NOSCRIPT` recovery | IS | 7 | After `SCRIPT FLUSH`, next call succeeds via `EVAL` |
| F-08 | tpm pre-estimate then reconcile | I | 6 / 8 | Post-request correction applied; no negative balances |
| F-09 | Not bypassable | S | 6 | Changing `user`, casing, IP, or path does not reset the bucket |
| F-10 | Spend cap enforcement | IS | 8 | Over-cap key → `402 quota_exceeded`; falls back to a Postgres query when Redis is down |

## 7. Persistence

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| G-01 | Migrations apply on an empty database | IS | 7 | Schema matches [../database/schema.md](../database/schema.md) |
| G-02 | Migrations are idempotent and forward-only | IS | 7 | Re-running is a no-op; no destructive statements in one release |
| G-03 | Upgrade from the previous release's schema | IS | 7 | Applies cleanly with data present |
| G-04 | Every documented constraint rejects bad data | IS | 7 | One case per CHECK/UNIQUE/FK, including `ck_providers_no_secrets` |
| G-05 | Partition creation and routing | IS | 7 | A row lands in the correct monthly partition; a missing future partition is created by the maintenance job |
| G-06 | Money precision | IS | 8 | `numeric(18,8)` round-trips without float drift; sums exact |
| G-07 | No index without a query, no query without an index | IS | 7 | `EXPLAIN` on every documented query shows no sequential scan on `requests` |
| G-08 | Statement timeout enforced | IS | 7 | A deliberately slow query is cancelled, not hung |
| G-09 | Least-privilege role | IS | 7 | Runtime role cannot `UPDATE`/`DELETE` `audit_logs` or run DDL |
| G-10 | Parameterized SQL only | U | 7 | Lint/static check finds no query built with `fmt.Sprintf` |

## 8. Usage, cost, and accounting

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| H-01 | One `requests` row per client request | IS | 8 | Exactly one, with the final outcome |
| H-02 | One `request_usage` row per attempt reporting usage | IS | 8 | Retried request produces 2 rows; `requests.cost_usd` ≤ `SUM(request_usage.cost_usd)` |
| H-03 | Cost computed from a price snapshot | IS | 8 | Later price change does not alter historical rows |
| H-04 | Missing price | IS | 8 | Cost null, `inferroute_pricing_missing_total` increments, request still succeeds |
| H-05 | Estimated usage marked | IS | 8 | `usage_source='estimated'`, and estimates are never billed as exact |
| H-06 | Cached response accounting | IS | 9 | `outcome='cache_hit'`, `usage_source='cached'`, `cost_usd=0` |
| H-07 | Writer never blocks the response | I | 8 | Response latency unchanged with the writer artificially stalled |
| H-08 | Buffer overflow | I | 8 | `inferroute_usage_dropped_total` increments; request unaffected; warn logged |
| H-09 | Flush on shutdown | I | 8 | SIGTERM flushes buffered records within the grace period |
| H-10 | Idempotent writes | IS | 8 | Duplicate delivery of the same record does not double-count |
| H-11 | Streaming partial usage | IS | 9 | Interrupted stream records tokens actually delivered |

## 9. Caching

Full list: [../architecture/caching.md §11](../architecture/caching.md).

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| I-01 | Identical eligible request hits the cache | IS | 9 | Second call served from cache; no provider attempt |
| I-02 | Any semantic difference misses | U | 9 | One case per canonicalized field |
| I-03 | Irrelevant differences still hit | U | 9 | Key order, whitespace outside content, header differences |
| I-04 | Ineligible requests never cached | U | 9 | `stream=true`, `n>1`, tools present, non-deterministic temperature |
| I-05 | **Cross-key isolation** | IS, S | 9 | Key B cannot read key A's entry; mandatory |
| I-06 | Resolved provider/model in the key | U | 9 | Same logical request routed to a different provider is a different key |
| I-07 | TTL honored | IS | 9 | Entry expires; no stale serving |
| I-08 | Corrupt cache entry | IS | 9 | Treated as a miss; counted; never returned |
| I-09 | Redis down | IS | 9 | All misses; requests succeed |
| I-10 | Saved-cost metric | IS | 9 | `inferroute_cache_saved_cost_usd_total` increases by the would-be cost |

## 10. Streaming

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| J-01 | SSE framing | I, A | 9 | `data: {json}\n\n` frames, terminal `data: [DONE]`, correct headers |
| J-02 | Headers written only after the upstream stream is established | I | 9 | Pre-stream failure returns a normal JSON error, not a 200 with an error event |
| J-03 | `stream_options.include_usage` | I, A | 9 | Final usage chunk present when requested, absent when not |
| J-04 | Client disconnect | I | 9 | Upstream cancelled within 100 ms; `client_disconnect` recorded; no goroutine leak |
| J-05 | Upstream stall past the idle timeout | I | 9 | Terminal `stream_timeout` event; connection closed |
| J-06 | Upstream truncation | I | 9 | Terminal `stream_interrupted` event; no retry |
| J-07 | No provider fallback after first flush | I | 9 | Asserted by attempt count |
| J-08 | Goroutine and connection hygiene | I | 9 | Goroutine count returns to baseline after N streams |
| J-09 | Backpressure with a slow client | L | 12 | Bounded memory per stream; no unbounded buffering |

## 11. Observability

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| K-01 | Every documented metric is registered | U | 10 | Table-driven against [../OBSERVABILITY.md](../OBSERVABILITY.md); an undocumented metric fails the test |
| K-02 | Label cardinality guard | U | 10 | No label accepts unbounded client input; `model`/`provider` values come from the registry only |
| K-03 | Span tree shape | I | 10 | Parent/child relationships match [../architecture/request-lifecycle.md](../architecture/request-lifecycle.md) |
| K-04 | Trace context propagation | I | 10 | Incoming `traceparent` continued; outgoing propagated to providers |
| K-05 | `request_id` in every log line for a request | I | 10 | Asserted over a captured handler |
| K-06 | **Redaction canary** | S | 10 | Canary appears in no log, metric label, span attribute, or response body |
| K-07 | Content logging refusal | U, S | 1 | Either content-logging flag set to true fails in every environment; no unsafe override (D-65) |
| K-08 | Metrics endpoint on the internal listener only | I, S | 10 | `/metrics` absent from the public listener |

## 12. Configuration and lifecycle

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| L-01 | Defaults produce a valid config | U | 1 | Configuration validation succeeds; peppers become required with IR-070 |
| L-02 | Every invalid value fails fast with a precise message | U | 1 | One case per field; message names the field and the constraint |
| L-03 | Missing pepper or too-short pepper | U, S | 6 | Authentication startup fails; IR-011 tests the required-secret validation hook and supplied values |
| L-04 | Provider URL outside the allow-list | U, S | 2 | Startup fails |
| L-05 | Graceful shutdown | I | 1 | In-flight requests complete; listener closed; usage flushed; exit code 0 |
| L-06 | Shutdown deadline exceeded | I | 1 | Forced close after the grace period; logged |
| L-07 | Startup ordering | I | 7 | Health probes and background jobs start only after config validation |
| L-08 | `SIGHUP` config reload; credential reload | I / IS | 3 / 7 | New values applied; failed reload keeps the old snapshot |

## 13. Load and capacity

Details and thresholds: [load-testing.md](load-testing.md).

| # | Behavior | Level | Phase | Expected |
|---|----------|-------|-------|----------|
| M-01 | Steady-state throughput | L | 12 | ≥ 1000 req/s per 4 vCPU against a stub upstream (P3) |
| M-02 | Gateway overhead | L | 12 | P50 ≤ 2 ms, P99 ≤ 15 ms excluding upstream (P1) |
| M-03 | Concurrent streams | L | 12 | Documented target sustained; memory per stream bounded (P4) |
| M-04 | Soak stability | L | 12 | 2 h+ with no memory growth trend, no goroutine growth, no FD growth |
| M-05 | Degradation under provider slowness | L | 12 | Latency bounded by timeouts; breakers open; no queue collapse |
| M-06 | Behavior at the rate limit | L | 12 | Clean `429`s, no latency cliff for compliant traffic |
| M-07 | Redis / Postgres removal under load | L | 12 | Documented degradation holds at load, not just in unit tests |

## 14. Coverage of "must never happen"

These are inverted assertions — tests that fail if the forbidden thing occurs.

| # | Must never happen | Level | Phase |
|---|-------------------|-------|-------|
| N-01 | A secret appears in any output surface | S | 10 |
| N-02 | A fabricated completion is returned when no provider succeeded | I | 1 |
| N-03 | An authentication failure returns a distinguishable body | S | 6 |
| N-04 | A request is retried after the first response byte is flushed | I | 9 |
| N-05 | A cached response crosses a key boundary | S | 9 |
| N-06 | Prompt content is written to PostgreSQL | IS | 8 |
| N-07 | An outbound provider call reaches a private or metadata IP | S | 2 |
| N-08 | `audit_logs` rows are updated or deleted | IS | 11 |
| N-09 | A Redis key is created without a TTL | IS | 7 |
| N-10 | An endpoint is added without auth | S | 6 |
| N-11 | A response is emitted with an error code absent from the error catalogue | U | 1 |
| N-12 | Router runs more than once per request | I | 4 |

## 15. Maintenance rules

1. A new behavior added to any authoritative doc adds a row here in the same change.
2. A row without a corresponding test is a gap; it must appear in
   [../KNOWN_ISSUES.md](../KNOWN_ISSUES.md) with a task ID, never be silently absent.
3. Row IDs are stable and never reused; deleted rows are struck through with the reason.
4. The phase column is the point at which the test becomes **required**, not the earliest it
   may be written.
