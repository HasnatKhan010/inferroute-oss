# Observability

Status: **Authoritative**
Last updated: 2026-09-01
Related: [ADR-0007](adr/0007-otel-tracing-prometheus-metrics.md) ·
[architecture/request-lifecycle.md](architecture/request-lifecycle.md)

InferRoute sits between applications and expensive third-party APIs. When something is slow,
failing, or costing money, the only way to know *why* is telemetry that was designed in, not
added afterwards. Three signals, each with a distinct job:

| Signal | Job | Cardinality | Retention |
|--------|-----|-------------|-----------|
| **Metrics** | Aggregate health, alerting, capacity, cost trends | Strictly bounded | Long (months) |
| **Logs** | Per-request forensics, "what happened to request X" | Unbounded but sampled | Short (days–weeks) |
| **Traces** | Where the latency went inside one request | Sampled | Short (days) |

**Never in any signal: prompt content, completion content, tool arguments, API keys, provider
credentials, the pepper, full client IPs, or raw upstream error bodies.** This is enforced by
the redaction canary test ([SECURITY_MODEL.md §7](SECURITY_MODEL.md#7-log-redaction)).

---

## 1. Correlation identifiers

| ID | Source | Where it appears |
|----|--------|------------------|
| `request_id` | Generated per request (UUIDv7), or a validated inbound `X-Request-Id` | Response header, every log line, span attribute, `requests` row, error envelope |
| `trace_id` / `span_id` | OpenTelemetry | Every log line when a trace is active, span, `requests` row |
| `api_key_id` | Verified credential (uuid, never the key) | Logs, metrics via aggregates only, `requests` row |
| `attempt_id` | Per provider attempt (uuid) | Attempt span, attempt log, `request_usage` row |

One rule makes the whole system debuggable: **given a `request_id` from a client, an operator
must be able to retrieve the log line, the trace, and the database row.** Every design decision
here serves that.

Inbound `X-Request-Id` is accepted only if it matches `^[A-Za-z0-9_.:-]{8,64}$`; otherwise it is
replaced (and the replacement noted once at debug level). Trusting arbitrary client strings
lets a client poison log search for everyone.

## 2. Metrics

### 2.1 Conventions

- Prefix: `inferroute_`.
- Exposed on the **internal listener only** (`:9464/metrics`). It reveals model names,
  provider names, volumes, and cost — reconnaissance material.
- Base units: seconds for duration, bytes for size, `_total` suffix for counters.
- Histogram buckets chosen for LLM latency, not web latency:
  `0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 20, 30, 60, 120`.
- **Label values come only from bounded sets** — the registry (model, provider), our own enums
  (outcome, error kind, strategy), or fixed literals. Never a client-supplied string, never a
  `request_id`, never `api_key_id`, never a URL, never an error message. A metric with
  unbounded labels takes down Prometheus, and it always happens in production first.
- Every metric registered in code must exist in the table below; a unit test enforces both
  directions (K-01).

### 2.2 Metric catalogue

IR-013 currently registers only the process metrics listed at the end of this catalogue, in a private registry.
The HTTP and downstream metric families below remain planned for their owning tasks.

**HTTP / API layer** (Phase 1)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_http_requests_total` | counter | `route`, `method`, `status` | Traffic and error rate <!-- contract-ref http_requests_metric=inferroute_http_requests_total --> |
| `inferroute_http_request_duration_seconds` | histogram | `route`, `method`, `status` | End-to-end latency |
| `inferroute_http_request_size_bytes` | histogram | `route` | Payload profile |
| `inferroute_http_response_size_bytes` | histogram | `route` | Payload profile |
| `inferroute_http_inflight_requests` | gauge | `route` | Concurrency and saturation |
| `inferroute_http_rejected_total` | counter | `route`, `reason` | Rejections before handling (`body_too_large`, `bad_content_type`, `malformed_json`, `depth_exceeded`) |
| `inferroute_panics_recovered_total` | counter | `route` | Must stay at 0; alert on any increase |

`route` is the **registered pattern** (`/v1/chat/completions`), never the raw path.

**Gateway logic** (Phase 2+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_gateway_overhead_seconds` | histogram | `route` | Our latency excluding upstream — the P1 objective |
| `inferroute_requests_by_outcome_total` | counter | `model`, `outcome` | `success`, `client_error`, `no_provider`, `internal_error`, `all_failed`, `cache_hit`, `rate_limited`, `client_disconnect`, `timeout` |
| `inferroute_attempts_per_request` | histogram | `model` | Retry/fallback amplification |

**Provider layer** (Phase 2+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_provider_requests_total` | counter | `provider`, `upstream_model`, `result` | Per-provider volume and success rate |
| `inferroute_provider_duration_seconds` | histogram | `provider`, `upstream_model`, `stream` | Upstream latency |
| `inferroute_provider_ttfb_seconds` | histogram | `provider`, `upstream_model` | Streaming responsiveness (P2) |
| `inferroute_provider_errors_total` | counter | `provider`, `kind` | Error-kind breakdown; drives triage |
| `inferroute_provider_inflight` | gauge | `provider` | Concurrency cap headroom |
| `inferroute_provider_unclassified_errors_total` | counter | `provider` | Adapter classification gaps — should trend to 0 |
| `inferroute_capability_declaration_mismatch_total` | counter | `provider`, `capability` | Declared capabilities diverging from reality |

**Routing** (Phase 4+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_route_selections_total` | counter | `model`, `provider`, `strategy` | Actual traffic distribution vs. intent |
| `inferroute_route_candidates_dropped_total` | counter | `model`, `reason` | `disabled`, `capability`, `not_permitted`, `unhealthy`, `circuit_open`, `probe_limit` |
| `inferroute_no_provider_available_total` | counter | `model`, `dominant_reason` | Why requests could not be served |
| `inferroute_registry_reloads_total` | counter | `result` | Config reload health |
| `inferroute_registry_snapshot_age_seconds` | gauge | — | Staleness of the in-memory snapshot |

**Reliability** (Phase 5+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_retries_total` | counter | `provider`, `kind` | Retry volume by cause |
| `inferroute_retry_budget_exhausted_total` | counter | `provider` | Amplification protection engaging |
| `inferroute_fallbacks_total` | counter | `model`, `from_provider`, `to_provider` | Fallback effectiveness |
| `inferroute_circuit_breaker_state` | gauge | `provider` | `0`=closed, `1`=half_open, `2`=open |
| `inferroute_circuit_breaker_transitions_total` | counter | `provider`, `to_state` | Flapping detection |
| `inferroute_provider_health_state` | gauge | `provider` | `0`=healthy, `1`=degraded, `2`=unhealthy |
| `inferroute_health_probe_duration_seconds` | histogram | `provider` | Probe cost and latency |
| `inferroute_request_timeouts_total` | counter | `stage` | Which deadline fired |

**Rate limiting and quotas** (Phase 6+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_ratelimit_decisions_total` | counter | `dimension`, `result` | Allow/deny by rpm/tpm |
| `inferroute_ratelimit_degraded_total` | counter | — | Fail-open windows (over-admission risk) |
| `inferroute_quota_exceeded_total` | counter | `kind` | Spend-cap and quota rejections |

**Cache** (Phase 9)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_cache_lookups_total` | counter | `result` | `hit`, `miss`, `ineligible`, `error`, `corrupt` |
| `inferroute_cache_stores_total` | counter | `result` | Write success/failure |
| `inferroute_cache_hit_latency_seconds` | histogram | — | Value of the cache |
| `inferroute_cache_saved_cost_usd_total` | counter | `model` | Money the cache saved |
| `inferroute_cache_entry_bytes` | histogram | — | Memory sizing for Redis |

**Usage and cost** (Phase 8+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_tokens_total` | counter | `model`, `provider`, `direction` | Token volume (`prompt`, `completion`) |
| `inferroute_cost_usd_total` | counter | `model`, `provider` | Spend; the headline business metric |
| `inferroute_usage_records_written_total` | counter | `result` | Writer health |
| `inferroute_usage_dropped_total` | counter | `reason` | **Must be 0**; billing data loss <!-- contract-ref usage_dropped_metric=inferroute_usage_dropped_total --> |
| `inferroute_usage_buffer_depth` | gauge | — | Backpressure early warning |
| `inferroute_pricing_missing_total` | counter | `provider`, `upstream_model` | Un-priced models producing null cost |
| `inferroute_usage_estimated_total` | counter | `provider` | How often tokens were estimated, not reported |

**Streaming** (Phase 9)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_streams_active` | gauge | — | Concurrent SSE connections (P4) |
| `inferroute_stream_duration_seconds` | histogram | `model` | Stream lifetime |
| `inferroute_stream_broken_total` | counter | `reason` | `upstream_truncated`, `upstream_timeout`, `client_disconnect`, `write_error` |
| `inferroute_unknown_finish_reason_total` | counter | `provider` | Normalization gaps |

**Dependencies** (Phase 7+)

| Metric | Type | Labels | Purpose |
|--------|------|--------|---------|
| `inferroute_redis_commands_total` | counter | `op`, `result` | Redis health |
| `inferroute_redis_command_duration_seconds` | histogram | `op` | Redis latency |
| `inferroute_redis_degraded_total` | counter | `subsystem` | Fallback engagement — key reliability signal |
| `inferroute_redis_pool_connections` | gauge | `state` | Pool saturation |
| `inferroute_postgres_queries_total` | counter | `query`, `result` | Named queries only, never raw SQL as a label |
| `inferroute_postgres_query_duration_seconds` | histogram | `query` | Query latency |
| `inferroute_postgres_pool_connections` | gauge | `state` | Pool saturation |
| `inferroute_postgres_degraded_total` | counter | `subsystem` | Serving from cache during an outage |

**Process**: standard Go collectors (`go_*`, `process_*`) plus
`inferroute_build_info{version, commit, go_version}` (gauge = 1) and
`inferroute_start_time_seconds`.

### 2.3 Adding a metric

1. Confirm no existing metric answers the question (search first — the anti-duplication rule
   applies to telemetry too).
2. Add the row to §2.2 with its labels and the question it answers.
3. Verify every label has a bounded value set.
4. Register it in `internal/observability/metrics.go`, the single registration site.
5. If it should be alerted on or displayed, add it to §6 or the Grafana dashboard in the same
   change. A metric nobody looks at is cost without benefit.

## 3. Logging

### 3.1 Format and levels

`slog` with the JSON handler, one object per line, to stdout. The container platform ships logs;
the application never writes log files or rotates anything.

| Level | Used for | Volume |
|-------|----------|--------|
| `error` | The gateway itself is broken: panic recovered, usage dropped, config reload failed, audit write failed | Should be ~0; alert on rate |
| `warn` | Degradation or a bad-but-handled condition: dependency fallback engaged, breaker opened, all providers failed, pricing missing | Low |
| `info` | One completion line per request; lifecycle events (start, ready, shutdown, reload) | 1/request |
| `debug` | Per-attempt detail, routing decisions, cache decisions, provider request/response metadata | Off in production |

**A failed client request is not an application error.** A `400` is `info`; logging it at
`error` trains operators to ignore errors. Conversely, `inferroute_usage_dropped_total`
incrementing *is* an error — we lost billing data.

### 3.2 Canonical request log line

Exactly one `info` line per request, emitted at completion, containing everything needed to
answer "what happened to this request" without joining other lines:

```json
{
  "time": "2026-09-01T12:34:56.789Z",
  "level": "INFO",
  "msg": "request completed",
  "request_id": "0193f0c1-8a2e-7b3c-9d4e-5f6a7b8c9d0e",
  "trace_id": "4bf92f3577b34da6a3ce929d0e0e4736",
  "route": "/v1/chat/completions",
  "status": 200,
  "api_key_id": "0193f0c1-1111-7000-8000-000000000001",
  "user_id": "0193f0c1-2222-7000-8000-000000000002",
  "model": "ir-chat-large",
  "provider": "provider_a",
  "upstream_model": "provider-a-model-v2",
  "strategy": "priority",
  "attempts": 2,
  "outcome": "success",
  "stream": false,
  "cache": "miss",
  "prompt_tokens": 812,
  "completion_tokens": 240,
  "usage_source": "reported",
  "cost_usd": 0.00412,
  "duration_ms": 1843,
  "gateway_overhead_ms": 3,
  "client_ip_hash": "9f2b1c…"
}
```

On failure, add `error_kind`, `error_code`, and a **safe** `error_message` (our text, never an
upstream body). On multi-attempt requests, add `attempt_summary` as a compact array of
`{provider, kind, duration_ms}` — enough to see the fallback chain in one line.

### 3.3 Rules

1. Structured attributes only. No `fmt.Sprintf` into the message; the message is a stable,
   low-cardinality string so it can be grouped.
2. `request_id` on every line inside a request. Achieved by putting the logger in the context —
   handlers never construct a bare logger.
3. Log a condition **once**, at the layer that decides the outcome. The same failure logged by
   the adapter, the router, and the handler produces three lines and a false picture of volume.
4. Never log a secret, prompt, completion, tool payload, or raw upstream body (§0, enforced).
5. No unbounded strings. Safe metadata strings are bounded to 512 bytes. Raw upstream messages
   are never logged, including at debug; truncation would not make content safe.
6. Sampling: `debug` may be sampled by request; `info` request lines are never sampled — the
   canonical line is the forensic record.
7. Never log inside a tight loop or per-token in a stream. That is a self-inflicted outage.

### 3.4 Phase 1 logging implementation

IR-012 provides a logger factory with an injected writer and clock, request-scoped context
loggers, and a once-only completion handle. Production request wiring is IR-014.
The caller supplies an already validated/generated request ID and registry-owned metadata;
request headers, bodies, query strings and raw provider data are never metadata sources.

Canonical completions are INFO even for client 400s and even when the ordinary log threshold
is warn/error. Unavailable usage, cost and gateway-overhead measurements are `null`.
The handle returns an output error and does not retry or claim successful delivery.
Phase 1 completion outcomes are `success` for statuses below 400, `client_error` for 4xx,
`no_provider` for `no_provider_available`, and `internal_error` for other 5xx (D-74).

The handler allows the §3.2 metadata names plus `span_id` and `attempt_id` from §1.
Raw errors, arbitrary objects, unknown attribute names and unknown event messages are redacted;
`Secret` retains its own redaction. Custom `LogValue` methods are not executed, because a
serializer could turn an object into sensitive text. Bound and grouped attributes pass through
the same handler.
Safe strings are limited to 512 bytes. This is defense against accidental logging, not permission
to put sensitive text in a field whose name describes safe metadata. Only the fixed safe
`error_message` text `request failed` is currently emitted; the underlying cause is never logged.

Initial stable event messages: `request completed`, `gateway starting`, `gateway ready`,
`gateway stopping`, `gateway stopped`, `shutdown deadline exceeded`, `panic recovered`,
`shutdown flush failed`, `HTTP server error`, `TLS termination not acknowledged`.
IR-013 emits lifecycle events, forced-close/flush errors, sanitized HTTP server diagnostics and
the production TLS-termination warning. `public_addr` and `internal_addr` contain bound socket
addresses at startup; `listener` is the fixed value `public` or `internal`. Raw stdlib diagnostics
are discarded because panic text can expose content. Recovery emitters remain IR-014. New
metadata/event names require documentation in their owning task.

## 4. Tracing

OpenTelemetry, OTLP/gRPC to a collector (`INFERROUTE_OTEL_ENDPOINT`). Disabled by default;
when the endpoint is unset, tracing is a no-op with no overhead beyond context propagation.

### 4.1 Span tree

```
inferroute.request                     (server span; route, status, request_id)
├── inferroute.auth                    (cache hit/miss, api_key_id)
├── inferroute.ratelimit               (dimension, allowed, remaining)
├── inferroute.cache.lookup            (result)
├── inferroute.route.select            (strategy, candidates, dropped, chosen)
├── inferroute.provider.attempt        (provider, upstream_model, attempt_no)  ← repeated
│   └── HTTP client span               (auto-instrumented; URL host only)
├── inferroute.stream                  (streaming only; chunks, bytes, ttfb_ms)
├── inferroute.cache.store             (result)
└── inferroute.usage.enqueue           (buffered, depth)
```

The async usage **write** is a separate root span linked to the request span — it outlives the
request, and pretending otherwise distorts request latency.

### 4.2 Attributes

Follow OTel semantic conventions where they exist (`http.*`, `server.*`, `error.type`), plus
GenAI conventions on attempt spans: `gen_ai.system`, `gen_ai.request.model`,
`gen_ai.response.model`, `gen_ai.usage.input_tokens`, `gen_ai.usage.output_tokens`,
`gen_ai.response.finish_reasons`.

InferRoute-specific attributes use the `inferroute.` prefix: `inferroute.request_id`,
`inferroute.model`, `inferroute.provider`, `inferroute.strategy`, `inferroute.attempt`,
`inferroute.cache`, `inferroute.cost_usd`, `inferroute.usage_source`.

**The GenAI convention's optional prompt/completion capture is deliberately not implemented.**
It would put prompt content in traces, contradicting S3. This is a documented deviation, not an
oversight.

Span attributes pass through an allow-list before export — the same defense that keeps secrets
out of logs, applied to the signal people forget about.

### 4.3 Sampling

| Environment | Default | Rationale |
|-------------|---------|-----------|
| Local | Always on | Debugging |
| Production | Parent-based, 5% ratio root sampler | Cost control |
| Errors / slow requests | Always sampled | Tail-based via the collector; a 5% sample of failures is useless |

Inbound `traceparent` is respected so InferRoute joins the client's trace; when absent, a new
trace starts. Outbound provider calls always propagate context, so provider-side traces (if the
provider participates) join ours.

## 5. Dashboards

Grafana, provisioned as code in `deploy/grafana/dashboards/`, so a dashboard is reviewable and
cannot drift into an undocumented state.

| Dashboard | Audience | Panels |
|-----------|----------|--------|
| **Gateway overview** | On-call | RPS by outcome, error rate, P50/P95/P99 latency, gateway overhead, in-flight, active streams |
| **Providers** | On-call, capacity | Per-provider RPS, success rate, latency, TTFB, error kinds, breaker state, health state, in-flight vs cap |
| **Routing** | Engineering | Selections by provider/strategy, candidates dropped by reason, fallback rate, attempts distribution, `no_provider_available` |
| **Cost and usage** | Product, finance | Cost/hour by model and provider, tokens by direction, top keys by spend, cache saved cost, pricing gaps |
| **Reliability** | On-call | Retries by kind, retry-budget exhaustion, timeouts by stage, degraded counters (Redis/Postgres), rate-limit degradation |
| **Dependencies** | On-call | Redis and Postgres latency/errors/pool saturation, usage buffer depth, dropped usage |

## 6. Alerts

Alert on symptoms users feel and on data loss — not on every anomaly. Rules live in
`deploy/prometheus/rules/`.

| Alert | Condition | Severity | Meaning |
|-------|-----------|----------|---------|
| `GatewayErrorRateHigh` | 5xx rate > 1% for 5 m | critical | Users are failing |
| `GatewayLatencyHigh` | overhead P99 > 50 ms for 10 m | warning | We are the bottleneck, not the provider |
| `NoProviderAvailable` | `no_provider_available_total` rate > 0 for 5 m | critical | Requests cannot be served at all |
| `AllProvidersUnhealthy` | every provider for a model unhealthy for 2 m | critical | Model is down |
| `ProviderBreakerOpen` | breaker state = 2 for 5 m | warning | One provider is out of rotation |
| `ProviderBreakerFlapping` | > 5 transitions in 15 m | warning | Thresholds are wrong or the provider is unstable |
| `UsageDropped` | `usage_dropped_total` increase > 0 | critical | **Billing data lost** |
| `UsageBufferBacklog` | buffer depth > 70% for 5 m | warning | Writer falling behind |
| `PanicRecovered` | any increase | critical | A bug reached production |
| `RedisDegraded` | `redis_degraded_total` rate > 0 for 5 m | warning | Fail-open window; limits are approximate |
| `PostgresDegraded` | `postgres_degraded_total` rate > 0 for 2 m | critical | Auth/registry serving from cache; will fail at TTL |
| `RateLimitDegraded` | `ratelimit_degraded_total` rate > 0 for 5 m | warning | Over-admission possible |
| `CostSpike` | cost/hour > 3× the 7-day same-hour baseline | warning | Runaway client or misrouting |
| `PricingMissing` | `pricing_missing_total` increase > 0 | warning | Un-priced model; cost data incomplete |
| `UnclassifiedProviderErrors` | rate > 0.1/s for 10 m | warning | Adapter classification gap |
| `CertificateOrCredentialFailure` | `provider_errors_total{kind="auth"}` > 0 for 2 m | critical | Credential expired or revoked |

Every alert must name a runbook section in
[operations/runbook.md](operations/runbook.md). **An alert without a documented response is
noise**, and noise gets muted, which is how real alerts get missed.

## 7. Health and readiness semantics

| Endpoint | Meaning | Fails when |
|----------|---------|------------|
| `/health` | The process is alive and its HTTP stack works | Only if the process is broken. Never depends on Postgres, Redis, or providers — a liveness probe that checks dependencies restarts healthy pods during a dependency outage, turning a partial outage into a total one. |
| `/ready` | This instance should receive traffic | Config invalid, no registry snapshot loaded, or shutdown in progress. **Not** when Redis is down or a provider is unhealthy — those are `degraded`, still serving. |

`/ready` returns `{"status":"ready"|"degraded"|"not_ready", "checks":{…}}`; ready and degraded
return 200, and not_ready returns 503 only for genuine unreadiness. Detail is minimal on the public
listener; the internal listener may expose more.

## 8. Cost observability

Cost is a first-class operational signal here, not a reporting afterthought:

- Emitted as `inferroute_cost_usd_total{model, provider}` in near real time (Phase 8).
- Recorded per attempt in `request_usage` with a price snapshot, so history is stable when
  prices change.
- **Retried and failed attempts still cost money.** `requests.cost_usd` (client-attributable)
  and `SUM(request_usage.cost_usd)` (actual spend) intentionally differ, and the difference —
  waste from retries and fallbacks — is itself a dashboard panel.
- Cache savings are counted explicitly rather than inferred from a hit-rate.
- Un-priced models produce a null cost and a counter, never a silent zero. A silent zero is how
  a month of spend goes unnoticed.

## 9. What must never be done

| Never | Why |
|-------|-----|
| Put `request_id`, `api_key_id`, user text, or a URL in a metric label | Cardinality explosion; kills Prometheus |
| Log prompt or completion content | S3; privacy commitment |
| Put prompt content in span attributes | Same, via the signal people forget to audit |
| Expose `/metrics` on the public listener | Leaks models, providers, volumes, and cost |
| Alert on a metric with no runbook entry | Becomes noise, then gets muted |
| Log the same failure at multiple layers | Inflates error counts, hides the real rate |
| Use `error` level for client mistakes | Desensitizes on-call |
| Add a metric without documenting it here | Undocumented telemetry rots; the K-01 test fails |
| Make `/health` depend on Postgres, Redis, or providers | Turns a dependency blip into a restart storm |
| Sample the canonical request log line | Destroys per-request forensics |
