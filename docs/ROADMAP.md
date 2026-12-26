# InferRoute — Roadmap

Status: **Authoritative**
Last updated: 2026-09-01

Phases are executed **in order**. A phase may not start until its dependencies
are `DONE` in [TASKS.md](TASKS.md) and its predecessor's acceptance criteria are
met and verified.

Each phase states what must **NOT** be implemented yet. That section is binding.
Building ahead is the single most expensive mistake available in this project: it
produces code with no consumer, no test, and no design, which then gets rewritten.

Legend: ☐ not started · ◐ in progress · ☑ complete (verified)

| Phase | Name | State |
|-------|------|-------|
| 0 | Documentation / Architecture | ◐ |
| 1 | Basic Gateway | ☐ |
| 2 | Provider Abstraction | ☐ |
| 3 | Model Registry + Aliases | ☐ |
| 4 | Routing | ☐ |
| 5 | Reliability | ☐ |
| 6 | Authentication + Rate Limiting | ☐ |
| 7 | PostgreSQL + Redis | ☐ |
| 8 | Usage + Cost Tracking | ☐ |
| 9 | Streaming + Caching + `/v1/responses` | ☐ |
| 10 | Observability | ☐ |
| 11 | Dashboard | ☐ |
| 12 | Load Testing | ☐ |
| 13 | Security Hardening | ☐ |
| 14 | Production Deployment | ☐ |
| 15 | Advanced Routing | ☐ |

Task granularity rule: **Phases 0–6 are fully decomposed** into tasks in
[IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md). Phases 7–10 are decomposed at
medium granularity. Phases 11–15 are intentionally coarse and **must be
decomposed into granular tasks as the first task of that phase**, using knowledge
that does not exist yet.

---

## Phase 0 — Documentation / Architecture

**Objective.** Establish the written source of truth: specification, architecture,
API contract, schema design, security model, test strategy, task tracking, and
agent operating rules — so implementation never has to guess.

**Dependencies.** None.

**Deliverables.**
- `AGENTS.md`, `CLAUDE.md`, `README.md`
- `docs/` tree per [README.md](../README.md#documentation)
- `docs/IMPLEMENTATION_PLAN.md` with Phase 0–6 tasks decomposed
- `docs/TASKS.md` seeded with every known task
- ADRs 0001–0008 for the decisions already made

**Tests.** None (no code). Verification is review-based.

**Acceptance criteria.**
- Every file listed in `README.md#documentation` exists and is non-placeholder.
- A reader can answer, from docs alone: what the request lifecycle is, what the
  provider interface is, how errors are classified, what tables exist and why,
  how a key is authenticated, and what the first ten code tasks are.
- No two documents contradict each other on: port numbers, env var names, metric
  names, error codes, table names, breaker parameters, retry parameters.
- Open questions are recorded in `PROJECT_SPEC.md §11`, not silently answered.

**Must NOT be implemented yet.** Any application code. No `go.mod`, no `main.go`,
no SQL, no Next.js scaffold.

---

## Phase 1 — Basic Gateway

**Objective.** A production-grade HTTP skeleton: configuration, logging, the
OpenAI-compatible request/response types, validation, the canonical error
envelope, health/readiness, and CI. **No upstream provider calls at all.**

**Dependencies.** Phase 0.

**Deliverables.**
- Go module, repository layout per [ADR-0008](adr/0008-repository-layout-and-module-boundaries.md)
- Config loader (env, typed, validated, fail-fast) — `INFERROUTE_*`
- `slog` JSON logging with redaction helpers
- Two listeners: public `:8080`, internal `:9464`
- Middleware: request ID, panic recovery, body size limit, request timeout, access log, CORS
- OpenAI chat-completions request/response types + strict validation
- Canonical error type + OpenAI error envelope renderer (`api/errors.md`)
- `POST /v1/chat/completions` → `503 no_provider_available` (honest stub; no fake completions)
- `GET /health`, `GET /ready`
- `GET /v1/models` from a static in-memory registry
- Test-only fake provider (`internal/provider/fake`) used by tests, never registered in production config
- GitHub Actions CI: build, `go vet`, `golangci-lint`, `go test -race`, coverage report
- `Makefile`/`Taskfile` targets: `build test lint fmt run`

**Tests.**
- Unit: config parsing/validation, validation rules, error rendering, middleware.
- Integration: `httptest` server — happy-path shape, all 4xx validation cases,
  `/health`, `/ready`, `/v1/models`, request-ID echo, body-limit rejection.
- Golden files for the error envelope of every error code defined so far.

**Acceptance criteria.**
- `curl -XPOST /v1/chat/completions` with a valid body returns the documented
  `503` envelope containing a `request_id`.
- An invalid body returns exactly the documented OpenAI-shaped `400`.
- `/ready` returns `503` while any declared dependency is unconfigured.
- CI is green on a clean clone; lint has zero findings.
- Logs are single-line JSON containing `request_id`, and contain no request content.

**Must NOT be implemented yet.** Any real provider HTTP call. Auth. Rate limiting.
Postgres. Redis. Streaming. Caching. Routing strategies. Metrics beyond the
`/metrics` handler being wired with process-level collectors.

---

## Phase 2 — Provider Abstraction

**Objective.** Define and implement the `Provider` interface and normalization
layer, then implement the **first two adapters** against it.

**Dependencies.** Phase 1.

**Deliverables.**
- `internal/provider`: `Provider` interface, normalized `Request`, `Response`,
  `Error`, `Capabilities`, `Stream` (interface only — streaming *implementation*
  is Phase 9), per [architecture/provider-system.md](architecture/provider-system.md)
- Error classification: upstream HTTP/transport failure → normalized `Error.Kind`
- Provider registry: name → constructed adapter, built from config
- Credential resolution by reference (env/secret file), never persisted
- Outbound HTTP client with connection pooling, per-attempt timeout, base-URL allow-list
- Adapter A and Adapter B (see `PROJECT_SPEC.md` Q1) with declared capabilities
- Generic `openai_compatible` adapter for self-hosted endpoints
- `/v1/chat/completions` now actually calls the single configured provider
  (single-candidate path only — no strategies yet)

**Tests.**
- Contract test suite executed against **every** adapter (table-driven), covering
  request translation, response normalization, and each error kind.
- Adapter unit tests using recorded upstream fixtures (`httptest`, no network in CI).
- Error-classification matrix test: every documented upstream status/condition maps
  to exactly the documented `Kind` and retryability.

**Acceptance criteria.**
- A real completion is returned end-to-end from at least one live provider,
  verified manually and recorded in the task's verification note.
- Adding a hypothetical third adapter requires no edits outside
  `internal/provider/<name>` + registration + docs (demonstrated by the generic adapter).
- Zero provider-specific `if` statements exist outside `internal/provider/*`.

**Must NOT be implemented yet.** Streaming bodies. Routing across multiple
candidates. Retries. Breakers. Health-check scheduling (interface only).

---

## Phase 3 — Model Registry + Aliases

**Objective.** Decouple client-facing model names from upstream models.

**Dependencies.** Phase 2.

**Deliverables.**
- Logical model definitions: id, display name, aliases, declared capabilities,
  context window, max output tokens, deprecation flag
- Route definitions: logical model → ordered list of (provider, upstream model,
  priority, weight, prices, enabled)
- Resolver: alias/model id → logical model → candidate routes
- Capability validation: reject a request whose required capability
  (tools, streaming, JSON mode, image input, context length) no candidate supports
- Configuration source: YAML file, hot-reloadable on `SIGHUP`, schema-validated; it is authoritative
  through Phase 6 per [ADR-0010](adr/0010-configuration-authority.md)
- `GET /v1/models` and `GET /v1/models/{id}` served from the registry
- Unknown model → documented `404 model_not_found` listing nothing sensitive

**Tests.**
- Unit: resolution (exact id, alias, case sensitivity, unknown, deprecated,
  disabled), capability rejection per capability, config validation failures.
- Integration: request with an alias reaches the mapped upstream model name;
  `/v1/models` output matches the loaded config.
- Config fixture tests: malformed configs fail loudly at load, not at request time.

**Acceptance criteria.**
- Remapping an alias in YAML + `SIGHUP` changes the upstream model with no restart
  and no client change.
- A `tools` request against a tools-incapable model is rejected with the documented
  error before any provider call.
- Duplicate alias or duplicate model id fails startup.

**Must NOT be implemented yet.** Registry in PostgreSQL (Phase 7). Dashboard
editing (Phase 11). Cost *tracking* (prices are declared here, consumed in Phase 8).

---

## Phase 4 — Routing

**Objective.** Choose among multiple candidate routes deterministically and
explainably.

**Dependencies.** Phase 3.

**Deliverables.**
- Selection pipeline: `candidates → filters → strategy ordering → attempt list`,
  per [architecture/routing-system.md](architecture/routing-system.md)
- Filters: enabled, capability-satisfying, key-permitted
- Strategies: `priority`, `round_robin`, `weighted` (per logical model, configurable)
- Deterministic, seeded selection in tests; distributed round-robin/weighted counters
  are per-instance in this phase (documented limitation)
- Routing decision recorded: chosen candidate, strategy, reason, ordered fallbacks
- Response headers: `X-InferRoute-Provider`, `X-InferRoute-Model`, `X-InferRoute-Attempts`
- Structured `route_decision` log event

**Tests.**
- Unit per strategy, including weight distribution over 10 000 draws within tolerance,
  round-robin fairness, priority tie-breaking, empty-candidate handling.
- Integration: two fake providers; assert selection order and headers.

**Acceptance criteria.**
- Given a logical model with three routes, the attempt order is fully determined by
  the configured strategy and is reproducible under a fixed seed.
- No candidates → documented `503 no_provider_available`, never a 500.
- Every request's decision is reconstructible from logs alone.

**Must NOT be implemented yet.** Latency-aware or cost-aware strategies (Phase 15).
Health-based exclusion (Phase 5). Cross-instance shared counters (Phase 7).

---

## Phase 5 — Reliability

**Objective.** Make provider failure a non-event for the client wherever possible.

**Dependencies.** Phase 4.

**Deliverables.**
- Timeout hierarchy: client deadline → request deadline → attempt timeout → dial/TLS timeouts
- Retry executor: max attempts, exponential backoff, full jitter, `Retry-After` respect,
  budget guard (retries never exceed a configured fraction of traffic)
- Circuit breaker per provider (CLOSED/OPEN/HALF_OPEN) with the exact parameters in
  [architecture/failure-handling.md](architecture/failure-handling.md); in-process state
  in this phase
- Health checker: periodic per-provider probe, state machine, exclusion of unhealthy
  providers from selection
- Fallback across candidate routes on retryable failure
- Guard: never retry or fall back once bytes are flushed to the client
- Metrics + logs for retries, fallbacks, breaker transitions, timeouts

**Tests.**
- Unit: classification → retry decision matrix; backoff sequence bounds with jitter;
  breaker transition table (including HALF_OPEN probe limits and re-open backoff);
  deadline propagation.
- Integration with fault-injecting fake providers: 429 with `Retry-After`, 500, 503,
  connection reset, slow-loris, partial body, context cancellation.
- Chaos-style test: provider A always fails → all requests succeed via B; breaker
  for A opens and stops sending traffic within the configured window.

**Acceptance criteria.**
- Provider A returning 100% 503 produces 0% client errors when B is healthy.
- Breaker opens within the documented threshold and recovers via HALF_OPEN after the
  documented cool-down; transitions are observable.
- Total client-visible latency never exceeds the configured request deadline.
- A killed provider connection mid-stream is **not** retried (no duplicate tokens).

**Must NOT be implemented yet.** Shared breaker state in Redis (Phase 7). Hedging
(FUTURE). Load shedding (NICE, post-1.0).

---

## Phase 6 — Authentication + Rate Limiting

**Objective.** Nobody uses the gateway without a key; no key can monopolize it.

**Dependencies.** Phase 5.

**Deliverables.**
- Key format `ir_sk_{env}_{key_id}_{secret}`; HMAC-SHA256(pepper, secret) verification;
  constant-time comparison; per [ADR-0006](adr/0006-api-key-storage-hmac-sha256.md)
- Auth middleware: 401 taxonomy (missing / malformed / unknown / disabled / expired)
- Scopes and per-key model allow-list enforcement → 403
- Rate limiter: token bucket, requests/minute and tokens/minute, per key;
  in-process implementation in this phase behind a `Limiter` interface
- `429` with `Retry-After` and `X-RateLimit-*` headers
- Key store behind an interface with an in-memory/file implementation (Postgres in Phase 7)
- Auth failures and rate-limit decisions counted in metrics; never logged with the key

**Tests.**
- Unit: key parsing, hash verification, timing-safe compare, scope checks, bucket math
  (refill, burst, clock skew), header values.
- Integration: unauthenticated → 401; wrong scope → 403; disallowed model → 403;
  exceeding rpm → 429 with correct headers; tokens/minute accounted after completion.
- Security test: a valid key's plaintext appears in no log line, metric label, trace
  attribute, or error body.

**Acceptance criteria.**
- No request reaches a provider without a successful auth decision.
- Rate limits are enforced within ±5% over a 60 s window at 100 rps.
- Revoking a key takes effect within the documented cache TTL (≤ 30 s), and immediately
  in-process on the instance handling the revocation.

**Must NOT be implemented yet.** Distributed limiting (Phase 7). Spend caps (Phase 8).
Dashboard key management UI (Phase 11). OIDC/SSO (FUTURE).

---

## Phase 7 — PostgreSQL + Redis

**Objective.** Give the gateway durable state and shared distributed state.

**Dependencies.** Phase 6.

**Deliverables.**
- Migration tooling + forward-only versioned migrations for the schema in
  [database/schema.md](database/schema.md); `cmd/migrate` as a separate binary/step
- `pgx` pool with tuned limits; query timeouts; no ORM
- Repositories: users, api_keys, providers, models, model_routes, provider_health, audit_logs
- Key lookup with a short-TTL in-process cache and explicit invalidation
- Registry loading from PostgreSQL as the sole authority after a transactional YAML seed of an
  empty registry, per [ADR-0010](adr/0010-configuration-authority.md)
- Redis client + the exact usages in [design/redis-usage.md](design/redis-usage.md):
  distributed rate limiting (Lua, atomic), shared breaker state, round-robin/weighted
  counters, health state fan-out
- Degradation paths for R3/R4 in `PROJECT_SPEC.md §9.2`, each individually tested
- `/ready` reflects real dependency health

**Tests.**
- Migration tests: up from empty, and up on a database seeded at the previous release.
- Repository integration tests against real Postgres (Testcontainers or compose service).
- Redis integration tests including atomicity under concurrency (N goroutines, exact counts).
- Degradation tests: kill Redis mid-load → requests still served, documented fallback
  engages, alert-worthy counters increase; kill Postgres → bounded-TTL serving continues.

**Acceptance criteria.**
- Two gateway instances share one rate-limit budget (verified: 2× instances, same key,
  configured limit not exceeded).
- Breaker opened by instance A stops traffic from instance B within the documented window.
- `make migrate` on an empty database yields a schema identical to `database/schema.md`.
- No secret material is present in any table (verified by an explicit test).

**Must NOT be implemented yet.** Usage/cost writes (Phase 8) beyond creating their tables.
Read replicas, sharding, partition automation beyond the initial scheme.

---

## Phase 8 — Usage + Cost Tracking

**Objective.** Know exactly what was consumed and what it cost.

**Dependencies.** Phase 7.

**Deliverables.**
- Token extraction from every adapter's normalized response
- `usage_source` = `reported` | `estimated` | `unknown`, never conflated
- Cost calculation from route prices, `numeric(18,8)` USD, rounding rules documented
- Asynchronous writer: bounded buffered channel → batched inserts, overflow counter,
  graceful-shutdown flush
- `requests`, `request_usage` populated for every terminal outcome including failures
- Per-key spend cap enforcement (FR-42) with a documented evaluation window
- Aggregation queries + indexes for by-key / by-model / by-provider / by-day rollups
- `GET /admin/v1/usage` (read-only, scoped)

**Tests.**
- Unit: cost math per price configuration incl. zero-price and missing-price cases;
  estimator bounds; rounding.
- Integration: N requests → exactly N `requests` rows and the expected `request_usage`
  rows; failure paths recorded; buffer overflow increments the counter and drops nothing
  silently; shutdown flushes.
- Load-ish test: 1 000 requests produce zero response-path latency regression (measured).

**Acceptance criteria.**
- For a fixed set of requests, the summed cost matches a hand-computed expected value exactly.
- Usage writing never appears in the request critical path (verified by trace: no
  `usage.persist` span inside the response span's blocking path).
- Streaming requests without provider-reported usage are marked `estimated`, never `reported`.

**Must NOT be implemented yet.** Invoicing, payment, budget UI, cross-currency support.

---

## Phase 9 — Streaming + Caching + `/v1/responses`

**Objective.** Real-time token delivery, cache-served repeats, and the Responses API subset.

**Dependencies.** Phase 8.

**Deliverables.**
- SSE streaming for `/v1/chat/completions`, byte-compatible framing incl. `[DONE]`,
  `stream_options.include_usage`
- Normalized `Stream` implementations in every adapter; backpressure; no full-response buffering
- Correct client-disconnect handling: upstream context cancelled, partial usage recorded
- TTFT measurement and metric
- Response cache (FR-51): eligibility rules, canonical key hashing, per-key scoping,
  TTL, negative-caching prohibition, `X-InferRoute-Cache: hit|miss|bypass`
- `POST /v1/responses` stateless subset, mapped onto the normalized request; explicit
  `unsupported_parameter` errors for `store` / `previous_response_id`
- Streaming for `/v1/responses` if and only if the chat streaming path is stable

**Tests.**
- Unit: SSE framer/parser, chunk aggregation, `[DONE]` handling, usage-in-stream,
  cache key canonicalization (field order, whitespace, param inclusion/exclusion),
  eligibility matrix.
- Integration: streamed completion matches the non-streamed one for a fixed seed
  upstream fixture; mid-stream upstream error surfaces as a documented terminal SSE
  error and is not retried; client disconnect cancels upstream within 100 ms.
- Cache tests: hit/miss/bypass, cross-key isolation (key A never reads key B's entry),
  TTL expiry, Redis-down bypass.

**Acceptance criteria.**
- An OpenAI SDK's `stream=True` example works unmodified against InferRoute.
- Memory is flat while streaming a 100 000-token response (measured).
- Cache hit ratio is observable and cross-key leakage is proven impossible by test.

**Must NOT be implemented yet.** Semantic cache. Stateful Responses API. Cache warming/precomputation.

---

## Phase 10 — Observability

**Objective.** Operate the system from telemetry instead of guesswork. Completes the 1.0 MVP.

**Dependencies.** Phase 9.

**Deliverables.**
- Every metric in [OBSERVABILITY.md](OBSERVABILITY.md) implemented with exact names,
  labels, and histogram buckets; cardinality guard test
- OpenTelemetry tracing: OTLP exporter, span tree per
  [architecture/request-lifecycle.md](architecture/request-lifecycle.md), GenAI semantic
  conventions, trace/span IDs in logs, configurable sampling
- Log schema finalized + redaction test suite
- Prometheus scrape config, alert rules, and 3 Grafana dashboards (Traffic & Errors,
  Latency & Providers, Cost & Usage) as provisioned JSON in `deploy/`
- Compose profile bringing up the full observability stack

**Tests.**
- Unit: metric registration (no duplicate/renamed metrics), label cardinality guard,
  redaction of every documented sensitive field.
- Integration: one request produces the expected span tree and increments the expected
  counters (asserted via a test exporter and the registry).
- Dashboard JSON lint + every panel query validated against a live Prometheus in CI.

**Acceptance criteria.**
- Every alert rule fires against a synthetic failure scenario in a test run.
- A `request_id` from a log line locates the corresponding trace and vice versa.
- No metric exceeds the documented label-cardinality budget under the load test's traffic mix.

**Must NOT be implemented yet.** Log shipping/aggregation backend choice (deployment
concern, Phase 14). Profiling endpoints on the public listener (never).

---

## Phase 11 — Dashboard

**Objective.** A read-mostly operator UI over existing APIs. **Decompose into tasks first.**

**Dependencies.** Phase 10.

**Deliverables (coarse).** Next.js + TypeScript app; `/admin/v1` API surface with its
own auth (resolves Q4); views: overview, requests explorer, models & routes, provider
health, usage & cost, API keys (create/disable — the only mutations in this phase);
audit-log view.

**Tests.** Component tests for data-display logic; Playwright E2E against a seeded
gateway; API contract tests shared with the backend.

**Acceptance criteria.** Every displayed number is traceable to a documented API field;
no dashboard-only business logic; no direct database access from the frontend.

**Must NOT be implemented yet.** Route editing, prompt inspection UI, multi-tenant
switching, custom chart builders.

---

## Phase 12 — Load Testing

**Objective.** Replace performance *objectives* with measurements.

**Dependencies.** Phase 10 (11 not required).

**Deliverables (coarse).** k6 scenarios per [testing/load-testing.md](testing/load-testing.md):
baseline throughput, streaming concurrency, failover under provider failure, rate-limit
saturation, cache-heavy mix, soak; stub upstream with configurable latency/error
injection; results committed as a dated report.

**Acceptance criteria.** P1–P6 in `PROJECT_SPEC.md §9.1` are each measured and either
met or recorded in [KNOWN_ISSUES.md](KNOWN_ISSUES.md) with a follow-up task. No
regression gate is claimed until a baseline exists in CI.

**Must NOT be implemented yet.** Performance micro-optimizations without a profile
that justifies them.

---

## Phase 13 — Security Hardening

**Objective.** Close the gap between the security model and the implementation.

**Dependencies.** Phase 12.

**Deliverables (coarse).** Threat-model review against the built system; SSRF allow-list
enforcement audit; secret-handling audit; dependency and container scanning gates in CI;
fuzz tests for all parsers; `govulncheck`; security headers and CORS audit; rate-limit
bypass testing; authz matrix tests; log-redaction audit; documented incident response.

**Acceptance criteria.** Every S-requirement in `PROJECT_SPEC.md §9.3` has a passing
automated test. Zero known high/critical vulnerabilities. Findings are tracked, not
narrated.

---

## Phase 14 — Production Deployment

**Objective.** Make the system deployable and operable by someone who did not build it.

**Dependencies.** Phase 13.

**Deliverables (coarse).** Multi-arch non-root images; release pipeline with
versioning/tagging; production compose reference; TLS/ingress guidance; backup and
restore procedure (tested restore); migration procedure with rollback;
[operations/runbook.md](operations/runbook.md) validated by a dry run; capacity guidance
from Phase 12 numbers; on-call alert routing.

**Acceptance criteria.** A clean environment goes from zero to serving traffic using only
[deployment/production.md](deployment/production.md). A restore from backup is performed
and verified. Rollback is exercised.

**Must NOT be implemented yet.** Kubernetes/Helm (Phase 15+), autoscaling, multi-region.

---

## Phase 15 — Advanced Routing (and beyond)

**Objective.** Use the telemetry and load data now available to route better.

**Dependencies.** Phases 10 and 12 (needs real latency/cost data).

**Deliverables (coarse).** `latency_aware` strategy (EWMA P95 per provider/model, shared
via Redis); `cost_aware` strategy; canary/shadow routing; per-key routing overrides;
Kubernetes manifests/Helm chart.

**Explicitly FUTURE — do not implement in this phase either.** Adaptive/bandit/ML routing,
semantic routing, request hedging, semantic caching, multi-region active-active.

**Acceptance criteria.** Each new strategy demonstrably improves a measured metric on a
replayed traffic mix, versus `priority`, without increasing error rate.
