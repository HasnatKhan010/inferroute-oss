# InferRoute — Project Specification

Status: **Authoritative**
Last updated: 2026-09-01
Owner: Lead architect

This document defines *what* InferRoute is. It does not define *how* it is built
(see [ARCHITECTURE.md](ARCHITECTURE.md)) or *when* (see [ROADMAP.md](ROADMAP.md)).

If an implementation disagrees with this document, one of the two is wrong.
Resolve the conflict explicitly — via an ADR or a spec amendment — never silently.

---

## 1. Problem statement

Teams that build on LLMs end up wiring provider SDKs directly into their
applications. That produces a set of recurring, expensive problems:

1. **Provider lock-in.** Switching or adding a provider means touching
   application code.
2. **No failure isolation.** A provider outage, rate limit, or latency spike
   becomes an application outage.
3. **No central policy.** Keys, quotas, spend limits, and model access rules are
   duplicated per service and drift apart.
4. **No usage truth.** Token and cost data is scattered across provider
   dashboards, so nobody can answer "which team spent what on which model".
5. **No operational visibility.** There is no single place to see latency
   percentiles, error rates, retries, or failovers across providers.

InferRoute is a self-hosted gateway that sits between applications and LLM
providers and solves those five problems without requiring application changes.

## 2. Goals

| # | Goal |
|---|------|
| G1 | Be a drop-in replacement for the OpenAI API: point an existing OpenAI SDK at InferRoute by changing `base_url` and the API key, and it works. |
| G2 | Abstract providers behind one adapter interface so adding a provider never touches routing, auth, or HTTP code. |
| G3 | Route each request to the best available provider for the requested logical model, using explicit, inspectable strategies. |
| G4 | Survive provider failure: classify errors, retry safely, break circuits, fall back to alternates. |
| G5 | Enforce access centrally: API keys, scopes, rate limits, quotas. |
| G6 | Record every request's tokens and cost durably and accurately enough to bill against. |
| G7 | Be operable: structured logs, Prometheus metrics, OpenTelemetry traces, runbooks. |
| G8 | Add negligible latency relative to upstream inference time. |

## 3. Non-goals

These are **out of scope permanently** unless a future ADR reverses the decision.
They are listed so nobody "helpfully" adds them.

| # | Non-goal | Why |
|---|----------|-----|
| N1 | Serving/hosting models ourselves (no inference engine, no GPU scheduling) | InferRoute routes; it does not infer. |
| N2 | Being a general-purpose API gateway (arbitrary HTTP proxying, plugins) | Scope explosion; use Envoy/Kong for that. |
| N3 | Agent frameworks, prompt templating, chains, RAG pipelines | Application-layer concerns. |
| N4 | A hosted multi-tenant SaaS with billing/payments | Self-hosted single-organization deployment is the target. |
| N5 | Fine-tuning, batch, assistants, or vector-store APIs | Not required by the use cases; may be reconsidered post-1.0. |
| N6 | Training on, or persisting, prompt/completion bodies by default | Privacy default. Opt-in only, see [SECURITY_MODEL.md](SECURITY_MODEL.md). |
| N7 | Rewriting or "improving" user prompts | The gateway is transparent to content. |

## 4. Target users

| User | Needs |
|------|-------|
| **Application engineer** | An OpenAI-compatible endpoint and a key. Should not know or care which provider served a request. |
| **Platform/infra engineer** | Deploys and operates the gateway. Needs configuration, health, metrics, dashboards, runbooks. |
| **Engineering lead / FinOps** | Needs per-key and per-model usage and cost, and the ability to cap spend. |
| **Security engineer** | Needs key lifecycle, audit trail, credential isolation, and no secrets in logs. |

## 5. Primary use cases

- **UC1 — Transparent proxy.** An existing app using the OpenAI SDK changes
  `base_url` to InferRoute and keeps working unchanged.
- **UC2 — Multi-provider failover.** Provider A returns 529/timeout; the request
  is transparently completed by provider B under the same logical model name.
- **UC3 — Logical model names.** Clients request `ir-chat-large`; operators
  remap it from one upstream model to another with zero client changes.
- **UC4 — Cost attribution.** Every request is attributed to an API key with
  token counts and computed cost, queryable by key/model/provider/day.
- **UC5 — Quota enforcement.** A misbehaving client is throttled by
  requests/minute and tokens/minute without affecting other clients.
- **UC6 — Incident diagnosis.** An operator takes a `request_id` from a client
  complaint and reconstructs the full attempt chain: providers tried, error
  kinds, retries, timings.
- **UC7 — Cache-served repeats.** Identical deterministic requests are served
  from cache instead of paying the provider again.

## 6. System boundaries

**Inside the system**
- HTTP API surface (OpenAI-compatible) and its validation
- Authentication, authorization, rate limiting, quota enforcement
- Model registry (logical models, aliases, capabilities, routes)
- Routing and provider selection
- Provider adapters and normalization
- Reliability logic (timeouts, retries, circuit breakers, fallback)
- Response cache
- Usage/cost accounting and persistence
- Telemetry emission (logs, metrics, traces)
- Admin dashboard (read-mostly)

**Outside the system**
- LLM providers and their availability, pricing, and semantics
- PostgreSQL, Redis, Prometheus, Grafana, an OTLP collector (dependencies we
  consume and deploy, not components we build)
- Identity providers, secret managers, ingress/TLS termination, Kubernetes
- Client applications

## 7. Supported interfaces

| Interface | Purpose | Stability |
|-----------|---------|-----------|
| `POST /v1/chat/completions` | Primary inference endpoint, OpenAI-compatible | Public, versioned by `/v1` |
| `POST /v1/responses` | OpenAI Responses API (stateless subset) | Public, subset documented |
| `GET /v1/models`, `GET /v1/models/{id}` | Model discovery | Public |
| `GET /health`, `GET /ready` | Liveness / readiness | Public (unauthenticated, no detail leaks) |
| `GET /metrics` | Prometheus scrape, **internal listener only** | Internal |
| `/admin/v1/*` | Dashboard/administration API | Internal, unstable until Phase 11 |

Exact semantics live in [api/endpoints.md](api/endpoints.md) and
[api/openai-compatibility.md](api/openai-compatibility.md).

## 8. Functional requirements

Priority legend: **MUST** = required for 1.0 MVP · **SHOULD** = wanted for 1.0,
droppable · **NICE** = post-1.0 · **FUTURE** = explicitly deferred, do not build.

### 8.1 API surface

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-1 | `POST /v1/chat/completions` accepts the OpenAI request schema and returns the OpenAI response schema | MUST |
| FR-2 | Errors use the OpenAI error envelope with a stable internal code | MUST |
| FR-3 | `GET /v1/models` lists logical models the calling key may use | MUST |
| FR-4 | `/health` and `/ready` distinguish liveness from dependency readiness | MUST |
| FR-5 | SSE streaming for `chat.completions` byte-compatible with OpenAI framing | MUST |
| FR-6 | `POST /v1/responses` stateless subset (no server-side conversation state) | SHOULD |
| FR-7 | Tool/function calling passed through and normalized | SHOULD |
| FR-8 | Multimodal image inputs passed through | NICE |
| FR-9 | Embeddings, audio, image generation endpoints | FUTURE |
| FR-10 | Stateful Responses API (`store`, `previous_response_id`) | FUTURE |

### 8.2 Providers

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-11 | One `Provider` interface; all provider specifics live in adapters | MUST |
| FR-12 | Normalized request, response, error, and stream event types | MUST |
| FR-13 | At least two independent provider adapters shipped | MUST |
| FR-14 | Generic "OpenAI-compatible" adapter usable for self-hosted/OSS endpoints | SHOULD |
| FR-15 | Active provider health checks with recorded state | SHOULD |
| FR-16 | Declared per-model capabilities (streaming, tools, JSON mode, context window, max output) | MUST |
| FR-17 | Provider credentials referenced by name, resolved from env/secret manager, never stored in the database | MUST |

### 8.3 Model registry and routing

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-18 | Logical models decoupled from upstream model names | MUST |
| FR-19 | Aliases resolve to a logical model | MUST |
| FR-20 | A logical model has ≥1 ordered route to (provider, upstream model) | MUST |
| FR-21 | Requests are rejected when the requested capability is unsupported by every candidate | MUST |
| FR-22 | Strategies: `priority`, `round_robin`, `weighted` | MUST |
| FR-23 | Unhealthy/open-circuit candidates are excluded from selection | MUST |
| FR-24 | Strategy `latency_aware` using observed P95 | SHOULD |
| FR-25 | Strategy `cost_aware` | NICE |
| FR-26 | Adaptive / ML / bandit routing | FUTURE |
| FR-27 | Semantic routing (route by prompt classification) | FUTURE |

### 8.4 Reliability

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-28 | Deterministic error classification into retryable vs terminal | MUST |
| FR-29 | Bounded retries with exponential backoff + full jitter, honoring `Retry-After` | MUST |
| FR-30 | Per-attempt timeout and an overall request deadline | MUST |
| FR-31 | Circuit breaker per provider with CLOSED/OPEN/HALF_OPEN | MUST |
| FR-32 | Fallback to the next candidate route on retryable failure | MUST |
| FR-33 | Never retry after response bytes have been flushed to the client | MUST |
| FR-34 | Breaker state shared across gateway instances via Redis | SHOULD |
| FR-35 | Load shedding / admission control under saturation | NICE |
| FR-36 | Request hedging (speculative parallel attempts) | FUTURE |

### 8.5 Access control and quotas

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-37 | API keys presented as `Authorization: Bearer …`, stored only as a keyed hash | MUST |
| FR-38 | Key lifecycle: create, list, disable, revoke, expire; secret shown once | MUST |
| FR-39 | Scopes on keys (e.g. `chat:write`, `models:read`, `usage:read`, `admin:*`) | MUST |
| FR-40 | Per-key rate limits: requests/minute and tokens/minute | MUST |
| FR-41 | Per-key model allow-list | SHOULD |
| FR-42 | Monthly spend cap per key with enforcement | SHOULD |
| FR-43 | User roles (`admin`, `member`) for the dashboard | SHOULD |
| FR-44 | Organizations / teams / hierarchical quotas | FUTURE |
| FR-45 | SSO / OIDC dashboard login | FUTURE |

### 8.6 Usage, cost, caching

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-46 | Persist one record per client request with outcome and timings | MUST |
| FR-47 | Persist token usage per provider attempt that reported usage | MUST |
| FR-48 | Compute cost from configured per-million input/output prices | MUST |
| FR-49 | Mark usage as `reported` or `estimated` and never conflate them | MUST |
| FR-50 | Usage persistence is asynchronous and must not block the response path | MUST |
| FR-51 | Exact-match response cache for eligible deterministic requests, off by default | SHOULD |
| FR-52 | Cache scoped per API key by default | MUST (if FR-51 built) |
| FR-53 | Semantic / embedding-similarity cache | FUTURE |
| FR-54 | Prompt-prefix cache coordination with providers | FUTURE |

### 8.7 Observability and administration

| ID | Requirement | Priority |
|----|-------------|----------|
| FR-55 | Structured JSON logs with request/trace correlation IDs | MUST |
| FR-56 | Prometheus metrics on a separate internal listener | MUST |
| FR-57 | OpenTelemetry traces spanning gateway → provider attempts | MUST |
| FR-58 | Grafana dashboards for traffic, errors, latency, cost | SHOULD |
| FR-59 | Dashboard: keys, models, routes, usage, provider health | SHOULD |
| FR-60 | Audit log for administrative mutations | MUST |
| FR-61 | Alert rules shipped with the deployment assets | SHOULD |

## 9. Non-functional requirements

### 9.1 Performance objectives

Objectives are *targets to be validated by load tests* (Phase 12), not claims.
Until measured, they are unproven and must not be advertised.

| ID | Objective |
|----|-----------|
| P1 | Gateway-added latency (excluding upstream time) P99 ≤ 15 ms for non-streaming requests |
| P2 | Gateway-added latency P99 ≤ 5 ms for time-to-first-token on streaming requests |
| P3 | ≥ 1 000 req/s sustained per instance on 4 vCPU / 8 GiB against a stub upstream |
| P4 | ≥ 10 000 concurrent in-flight streaming connections per instance |
| P5 | Memory stable under sustained streaming load (no unbounded buffering of responses) |
| P6 | Cold start to serving ≤ 3 s |

### 9.2 Reliability requirements

| ID | Requirement |
|----|-------------|
| R1 | Gateway availability target 99.9% monthly for the request path |
| R2 | A single provider outage degrades only models that have no healthy alternate route |
| R3 | Redis unavailable → degrade, do not fail: rate limiting falls back to per-instance limits, cache is bypassed, breaker state becomes local. Log and alert. |
| R4 | PostgreSQL unavailable → the request path keeps serving using cached auth/registry state for a bounded TTL; usage records buffer and are dropped with a counter increment when the buffer overflows. Admin writes fail. |
| R5 | No request is silently lost: every terminal outcome is either persisted or counted as a persistence failure |
| R6 | Graceful shutdown drains in-flight requests up to a configured deadline |
| R7 | Stateless gateway instances; horizontal scale-out with no sticky sessions |

### 9.3 Security requirements

| ID | Requirement |
|----|-------------|
| S1 | Client API keys stored only as HMAC-SHA256 digests with a server-side pepper |
| S2 | Provider credentials never leave the process boundary; never persisted to the database; never logged |
| S3 | Prompt and completion content is never logged by default |
| S4 | Every request enforces an authentication decision before any provider work |
| S5 | Request body size and field-count limits enforced before parsing cost is incurred |
| S6 | Outbound provider base URLs restricted to an operator-configured allow-list (SSRF defense) |
| S7 | All admin mutations produce an audit-log record |
| S8 | Security headers and an explicit CORS policy on the public listener |
| S9 | Dependencies scanned in CI; no known high/critical vulnerabilities at release |

Full model, assumptions, and threat analysis: [SECURITY_MODEL.md](SECURITY_MODEL.md),
[security/threat-model.md](security/threat-model.md).

### 9.4 Observability requirements

| ID | Requirement |
|----|-------------|
| O1 | Every request has a `request_id`, echoed as `X-Request-Id`, present in every log line and trace |
| O2 | Metrics enable P50/P95/P99 latency, error rate, retry rate, fallback rate, cache hit ratio, tokens, and cost |
| O3 | Metric label cardinality is bounded; per-key and per-request identifiers are never metric labels |
| O4 | A trace shows one span per provider attempt with error kind and timing |
| O5 | Logs are machine-parseable JSON on stdout; no multi-line stack spam at info level |

Definitions: [OBSERVABILITY.md](OBSERVABILITY.md).

### 9.5 Deployment requirements

| ID | Requirement |
|----|-------------|
| D1 | `docker compose up` brings up gateway + Postgres + Redis + Prometheus + Grafana for local development |
| D2 | Gateway ships as a single static binary in a distroless/minimal image, non-root |
| D3 | Configuration via environment variables prefixed `INFERROUTE_`; no secrets in images or the repo |
| D4 | Schema migrations are versioned, forward-only, and run as a separate step — never implicitly on boot |
| D5 | Multi-arch images (`linux/amd64`, `linux/arm64`) |
| D6 | Kubernetes manifests / Helm chart | FUTURE (Phase 15+) |

### 9.6 Compatibility and maintenance

| ID | Requirement |
|----|-------------|
| C1 | `/v1` request/response shapes do not break without a new path or documented major version |
| C2 | Database migrations are backwards-compatible with the previous release (expand/contract) |
| C3 | Adding a provider adapter requires no changes outside `internal/provider/<name>` plus registration and docs |
| C4 | Supported Go version: current stable minus one minor at most |

## 10. Explicit MVP boundary

**1.0 MVP = Phases 0–10** of [ROADMAP.md](ROADMAP.md): OpenAI-compatible chat
completions with streaming, ≥2 provider adapters, model registry, priority /
round-robin / weighted routing, retries + breaker + fallback, key auth + rate
limits, Postgres + Redis, usage and cost accounting, caching, and full
observability.

**Not in 1.0:** dashboard polish beyond read-only views, load-test-derived
tuning, Kubernetes, latency-aware and cost-aware routing, and everything marked
FUTURE above.

Anything marked FUTURE that appears in a pull request is a defect, not a feature.

## 11. Open questions

Tracked, not guessed. Each must be resolved by an ADR before the phase that needs it.

| ID | Question | Needed by |
|----|----------|-----------|
| Q1 | [ADR-0009](adr/0009-initial-provider-adapters.md) selects native Gemini and the generic OpenAI-compatible adapter via OpenRouter for `ir-chat-large`. See [ADR-0013](adr/0013-gemini-verification-model.md) for the revised Gemini model and [ADR-0014](adr/0014-compatible-verification.md) for the generic adapter verification targets. | Phase 2 |
| Q2 | **Resolved by [ADR-0010](adr/0010-configuration-authority.md):** YAML is authoritative through Phase 6; PostgreSQL becomes authoritative after a transactional seed-on-empty bootstrap in Phase 7. | Phase 7 |
| Q3 | **Resolved by [ADR-0011](adr/0011-token-estimation.md):** ship a bounded text heuristic, use `unknown` outside verified profiles, and never present estimates as reported usage. | Phase 8 |
| Q4 | Dashboard authentication mechanism before SSO exists (admin key vs session cookie)? | Phase 11 |
| Q5 | **Resolved by IR-008 / D-39:** keep request and usage rows for at least 90 days in monthly partitions; retain audit logs for at least 400 days and indefinitely by default; the deployment operator verifies archive-before-drop maintenance. | Phase 7 |
