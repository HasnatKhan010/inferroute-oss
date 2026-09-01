# InferRoute — Architecture

Status: **Authoritative**
Last updated: 2026-09-01

This is the intended architecture. Code that deviates from it is either a bug or a
pending ADR. See [architecture/system.md](architecture/system.md) for deployment
topology and process/concurrency model, and
[architecture/request-lifecycle.md](architecture/request-lifecycle.md) for the
step-by-step request path.

---

## 1. Component diagram

```mermaid
flowchart TB
    Client["Client application<br/>(OpenAI SDK / HTTP)"]

    subgraph GW["InferRoute gateway (Go, stateless)"]
        direction TB
        HTTP["HTTP server<br/>:8080 public"]
        MW["Middleware chain<br/>request ID · recovery · body limit<br/>timeout · access log · CORS"]
        AUTH["Authentication<br/>API key → principal"]
        VAL["Validation<br/>OpenAI schema · limits"]
        RL["Rate limiter<br/>rpm · tpm"]
        RES["Model resolver<br/>alias → logical model → routes<br/>capability check"]
        CACHE["Cache lookup"]
        ROUTER["Router<br/>filters → strategy → attempt list"]
        REL["Reliability executor<br/>timeout · retry · breaker · fallback"]
        ADPT["Provider adapters<br/>normalize req/resp/err/stream"]
        NORM["Response normalization"]
        USAGE["Usage extraction<br/>+ cost calculation"]
        TEL["Telemetry emitter<br/>logs · metrics · traces"]
        WRITER["Async usage writer<br/>buffered → batched"]
        HEALTH["Health checker<br/>background loop"]
        INT["Internal listener<br/>:9464 /metrics /debug"]
    end

    subgraph DEPS["Stateful dependencies"]
        PG[("PostgreSQL<br/>system of record")]
        RD[("Redis<br/>ephemeral shared state")]
    end

    subgraph PROV["LLM providers"]
        P1["Provider A"]
        P2["Provider B"]
        P3["OpenAI-compatible<br/>self-hosted"]
    end

    subgraph OBS["Observability"]
        PROM["Prometheus"]
        GRAF["Grafana"]
        OTLP["OTLP collector"]
    end

    DASH["Admin dashboard<br/>(Next.js + TS)"]

    Client -->|"HTTPS"| HTTP --> MW --> AUTH --> VAL --> RL --> RES --> CACHE --> ROUTER --> REL --> ADPT
    ADPT -->|"HTTPS"| P1 & P2 & P3
    ADPT --> NORM --> USAGE --> Client
    USAGE --> WRITER --> PG
    AUTH -.->|"key lookup, cached"| PG
    RES -.->|"registry load, cached"| PG
    RL -.->|"atomic counters"| RD
    CACHE -.->|"get/set"| RD
    REL -.->|"breaker state"| RD
    ROUTER -.->|"rr/weighted counters"| RD
    HEALTH --> P1 & P2 & P3
    HEALTH -.-> RD
    HEALTH -.-> PG
    TEL --> OTLP
    INT --> PROM --> GRAF
    DASH -->|"/admin/v1"| HTTP
    GW -.-> TEL
```

## 2. The request path, in one line

`Client → HTTP → Middleware → Auth → Validation → Rate limit → Model resolution →
Capability check → Cache lookup → Router → Health/breaker filter → Provider adapter
→ Provider → Normalize → Usage + cost → Telemetry → Response`

Detailed per-stage behavior and failure semantics:
[architecture/request-lifecycle.md](architecture/request-lifecycle.md).

## 3. Component responsibilities and boundaries

Each component has exactly one reason to change. "Boundary" states what it must
**never** do — those prohibitions are what keep the design from collapsing into a
ball of mud.

| Component | Package (planned) | Responsibility | Boundary — must never |
|-----------|-------------------|----------------|------------------------|
| HTTP server | `internal/api/http` | Listeners, TLS-terminated plaintext serving, graceful shutdown, routing to handlers | Contain business logic or provider knowledge |
| Middleware | `internal/api/middleware` | Cross-cutting per-request concerns | Make routing or provider decisions |
| API types | `internal/api/openai` | OpenAI wire types, (de)serialization, validation rules | Know about providers or the database |
| Errors | `internal/apperr` | Canonical error type, kinds, HTTP/code mapping, envelope rendering | Import `api`, `provider`, or `store` (leaf package) |
| Auth | `internal/auth` | Parse/verify keys, build the principal, scopes | Perform rate limiting or persistence directly |
| Rate limiter | `internal/ratelimit` | Admission decisions under `Limiter` interface | Know what an LLM is |
| Registry | `internal/registry` | Logical models, aliases, capabilities, routes, resolution | Select a route or call a provider |
| Router | `internal/router` | Filter + order candidate routes; explain the decision | Perform HTTP calls, retries, or breaker logic |
| Reliability | `internal/reliability` | Timeouts, retries, backoff, breaker, fallback orchestration | Know provider wire formats |
| Provider | `internal/provider` | Interface + normalized types + registry + classification | Contain any single provider's specifics |
| Adapters | `internal/provider/<name>` | Translate normalized ⇄ provider wire format; classify that provider's errors | Import `router`, `api`, or `store` |
| Cache | `internal/cache` | Key canonicalization, eligibility, get/set, TTL | Decide routing or mutate responses semantically |
| Usage | `internal/usage` | Token extraction, cost math, async write buffering | Block the response path |
| Store (PG) | `internal/store/postgres` | Repositories, SQL, migrations wiring | Contain business rules |
| Store (Redis) | `internal/store/redis` | Atomic scripts, key namespacing, TTLs | Be used for durable data |
| Observability | `internal/observability` | Logger, metric registry, tracer, redaction | Be imported by `apperr` (avoid cycles) |
| Config | `internal/config` | Load, validate, expose typed config; fail fast | Be read from anywhere except wiring/composition |
| Composition root | `cmd/gateway` | Construct and wire everything; own no logic | Contain anything unit-testable in isolation |

Dependency rule: **inward only**. `cmd` → `api` → (`auth`, `registry`, `router`,
`reliability`, `provider`, `cache`, `usage`) → (`store`, `observability`, `apperr`,
`config`). No cycles. `apperr` and `observability` are leaves. Enforced by lint
(`depguard`) — see [CODING_STANDARDS.md](CODING_STANDARDS.md).

## 4. Synchronous vs asynchronous

**Synchronous (blocks the client response — every millisecond is client-visible):**

1. Middleware chain
2. Authentication (in-process cache hit expected; a Postgres read only on cache miss)
3. Validation
4. Rate-limit check (one Redis round trip, hard-capped by a short timeout)
5. Model resolution + capability check (in-memory)
6. Cache lookup (one Redis round trip, short timeout, bypass on error)
7. Route selection (in-memory; one Redis `INCR` for round-robin/weighted)
8. Breaker check (in-memory view of state)
9. Provider attempt(s) — dominant cost
10. Response normalization
11. Cache write for eligible responses (fire-and-forget with a bounded worker; never blocks)
12. Response write

**Asynchronous (never blocks the client):**

| Work | Mechanism | Failure behavior |
|------|-----------|------------------|
| Usage + cost persistence | Bounded buffered channel → batch insert worker | Overflow drops with `inferroute_usage_dropped_total` increment + warn log |
| Access/telemetry log emission | Non-blocking writer to stdout | Dropped on backpressure, counted |
| Trace export | OTel batch span processor | Dropped by the SDK, counted |
| Provider health checks | Background ticker per provider | Marks provider unhealthy; never fails a request directly |
| Breaker state publication | Async write to Redis; local state is authoritative for the current request | Local-only operation on Redis failure |
| Registry reload | `SIGHUP` / periodic poll; atomic pointer swap | Keeps serving the last valid snapshot |
| Key/registry cache refresh | TTL + explicit invalidation | Serves stale within the documented TTL bound |
| Retention/cleanup | Scheduled job (outside the request path) | Alert on failure |

Rule: **anything not needed to produce this response is asynchronous.** Anything
asynchronous must have a bounded queue, a drop counter, and a shutdown flush.

## 5. State ownership

Single owner per fact — no fact is authoritative in two places.

| State | Owner | Notes |
|-------|-------|-------|
| Users, API keys, providers, models, routes, prices | PostgreSQL | Cached in-process with short TTL |
| Request records, usage, cost | PostgreSQL | Append-only, retention-managed |
| Audit log | PostgreSQL | Append-only, never mutated or deleted by the app |
| Rate-limit counters | Redis | Ephemeral, TTL-bounded, reconstructible |
| Response cache entries | Redis | Ephemeral, TTL-bounded, safe to lose |
| Circuit-breaker state | Redis (shared view) + in-process (authoritative for the in-flight decision) | Convergent, not transactional |
| Round-robin / weighted cursors | Redis | Approximate by design |
| Provider health | Redis (live) + PostgreSQL (history) | Live state drives decisions; history drives dashboards |
| Provider credentials | Environment / secret manager only | Never in PostgreSQL, Redis, logs, or traces |
| Registry snapshot | In-process immutable snapshot | Swapped atomically on reload |

Redis is a cache and coordination layer, never a database of record. See
[design/redis-usage.md](design/redis-usage.md).

## 6. Cross-cutting invariants

These hold everywhere. A change that breaks one requires an ADR.

1. **Every request has exactly one `request_id`**, generated at ingress (or adopted from
   a trusted inbound `X-Request-Id`), present in every log line, span, error body, and
   response header.
2. **Every error returned to a client is an `apperr.Error`** rendered through one
   function. No handler writes an ad-hoc error body.
3. **No provider-specific type crosses a package boundary.** Only normalized types leave
   `internal/provider/<name>`.
4. **No secret is ever logged, traced, or made a metric label.** Redaction is applied at
   construction, not at output.
5. **Nothing in the request path performs unbounded work.** Every I/O call has a timeout;
   every buffer has a capacity; every loop has a bound.
6. **Once a response byte is flushed, the request is committed.** No retry, no fallback,
   no cache write of a partial response.
7. **Metric label sets are fixed at registration** and contain no per-request or per-key
   identifiers.
8. **Configuration is validated at startup**, not on first use. Invalid config = refuse
   to start.
9. **The registry snapshot is immutable**; readers never lock.
10. **All persistence in the request path is optional.** Losing Postgres or Redis degrades
    features, never availability of the core proxy.

## 7. Technology choices

| Concern | Choice | ADR |
|---------|--------|-----|
| Gateway language/runtime | Go (stdlib `net/http`, `slog`) | [0001](adr/0001-use-go-for-the-gateway.md) |
| Client-facing contract | OpenAI-compatible `/v1` | [0002](adr/0002-openai-compatible-api-as-the-contract.md) |
| Provider integration | Adapter interface + normalized types | [0003](adr/0003-provider-adapter-abstraction.md) |
| Durable state / ephemeral state | PostgreSQL / Redis | [0004](adr/0004-postgres-system-of-record-redis-ephemeral.md) |
| Route selection | Composable filter→score pipeline | [0005](adr/0005-composable-routing-pipeline.md) |
| API key storage | HMAC-SHA256 + pepper, `key_id` lookup | [0006](adr/0006-api-key-storage-hmac-sha256.md) |
| Telemetry | OTel traces + Prometheus metrics + slog JSON | [0007](adr/0007-otel-tracing-prometheus-metrics.md) |
| Repository layout | Single repo, `cmd/` + `internal/` + `web/` | [0008](adr/0008-repository-layout-and-module-boundaries.md) |
| Database access | `pgx` directly, hand-written SQL, no ORM | [0004](adr/0004-postgres-system-of-record-redis-ephemeral.md) |
| Dashboard | Next.js + TypeScript, talks only to `/admin/v1` | [0008](adr/0008-repository-layout-and-module-boundaries.md) |

## 8. Planned repository layout

Documented here so implementation does not improvise it. Nothing below exists yet.

```
cmd/
  gateway/            composition root: wiring, signals, shutdown
  migrate/            migration runner (separate binary, separate step)
internal/
  api/
    http/             server, listeners, routes
    middleware/       requestid, recovery, bodylimit, timeout, accesslog, cors, auth adapter
    openai/           chat completions + responses wire types, validation
    admin/            /admin/v1 handlers
  apperr/             canonical error type, kinds, mapping, envelope
  auth/               key parsing, verification, principal, scopes
  cache/              eligibility, canonical key, store interface
  config/             typed config, env loading, validation
  observability/
    logging/          slog setup, redaction
    metrics/          registry, collectors
    tracing/          OTel setup, span helpers
  provider/           interface, normalized types, classification, registry
    fake/             test-only adapter (never production-registered)
    openaicompat/     generic OpenAI-compatible adapter
    <providerA>/
    <providerB>/
  ratelimit/          Limiter interface, local + redis implementations
  registry/           logical models, aliases, capabilities, routes, resolver
  reliability/        timeouts, retry, backoff, breaker, health, fallback executor
  router/             filters, strategies, selection pipeline, decision record
  store/
    postgres/         pool, repositories, queries
    redis/            client, key namespaces, Lua scripts
  usage/              token extraction, cost, async writer
migrations/           NNNN_name.up.sql (forward-only)
deploy/
  docker/             Dockerfiles
  compose/            docker-compose.yml + profiles
  prometheus/         scrape config, alert rules
  grafana/            provisioned dashboards
web/                  Next.js + TypeScript dashboard
test/
  integration/        black-box HTTP tests against a wired gateway
  load/               k6 scenarios + stub upstream
docs/                 this documentation tree
```

## 9. Known architectural risks

| Risk | Mitigation | Revisit at |
|------|------------|-----------|
| Provider APIs drift; normalization leaks provider quirks upward | Contract tests per adapter; quirks confined to adapters; capabilities declared, not inferred | Every new adapter |
| Cross-instance state (limits, breakers, cursors) is eventually consistent | Documented as approximate; limits enforced within a stated tolerance, not exactly | Phase 7, Phase 12 |
| `requests` table growth | Monthly partitions + retention policy from day one | Phase 7 |
| Streaming inflates memory and connection counts | Streaming pass-through with no buffering; measured in Phase 12 | Phase 9, 12 |
| Metric cardinality explosion | Fixed label sets + cardinality guard test | Phase 10 |
| Retry storms amplify a provider outage | Retry budget cap + breakers + jitter | Phase 5, 12 |
| Cache serving another key's data | Per-key cache scoping + explicit isolation test | Phase 9 |
