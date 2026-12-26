# System Architecture — Context, Topology, Process Model

Status: **Authoritative**
Last updated: 2026-09-01

Companion to [../ARCHITECTURE.md](../ARCHITECTURE.md), which covers components and
their boundaries. This document covers **where things run, what talks to what, and
how concurrency and scaling work.**

---

## 1. System context

```mermaid
flowchart LR
    subgraph Consumers
        APP["Application services"]
        SDK["OpenAI SDKs / LangChain / curl"]
        OPS["Operators (browser)"]
    end

    IR["InferRoute"]

    subgraph External
        PA["Provider A API"]
        PB["Provider B API"]
        PS["Self-hosted OpenAI-compatible endpoint"]
    end

    subgraph Operated["Operated dependencies"]
        PG[("PostgreSQL")]
        RD[("Redis")]
        PROM["Prometheus + Grafana"]
        COL["OTLP collector"]
        SEC["Secret manager / env"]
    end

    APP & SDK -->|"OpenAI-compatible HTTPS"| IR
    OPS -->|"HTTPS dashboard"| IR
    IR -->|"HTTPS"| PA & PB & PS
    IR --> PG & RD & COL
    PROM -->|"scrape :9464"| IR
    SEC -->|"provider credentials, pepper"| IR
```

**Trust boundaries** (each crossing requires validation, authentication, or both):

| Boundary | Direction | Control |
|----------|-----------|---------|
| Internet / client → gateway public listener | inbound | TLS at ingress, API key auth, schema validation, size limits, rate limits |
| Operator browser → dashboard/admin API | inbound | Separate admin auth, RBAC, CSRF/CORS policy, audit log |
| Gateway → provider | outbound | Base-URL allow-list (SSRF), per-provider credential, pinned timeouts, response size caps |
| Gateway → Postgres/Redis | outbound | Private network only, credentialed, TLS where available, never exposed publicly |
| Prometheus → internal listener `:9464` | inbound | Private network only; never routed through public ingress |

## 2. Deployment topology

### 2.1 Local development

Single `docker compose` project, one network:

| Service | Image/source | Host port | Notes |
|---------|--------------|-----------|-------|
| `gateway` | built from `deploy/docker/gateway.Dockerfile` | 8080 (public), 9464 (internal) | Hot-reload optional via a dev target |
| `postgres` | `postgres:17-alpine` | 5432 | Dev credentials only, volume-backed |
| `redis` | `redis:7-alpine` | 6379 | No persistence needed |
| `prometheus` | `prom/prometheus` | 9090 | Scrapes `gateway:9464` |
| `grafana` | `grafana/grafana` | 3001 | Provisioned dashboards; 3000 is reserved for `web` |
| `web` | `web/` (Next.js) | 3000 | Phase 11+ |
| `otel-collector` | `otel/opentelemetry-collector` | 4317 | Optional profile |

Port assignments are fixed project-wide; see [../deployment/local.md](../deployment/local.md).
Do not introduce a different port in code, compose, or docs without updating all three.

### 2.2 Production reference

```mermaid
flowchart TB
    LB["Ingress / load balancer<br/>TLS termination"]
    subgraph Tier["Gateway tier — stateless, N ≥ 2"]
        G1["gateway 1"]
        G2["gateway 2"]
        GN["gateway N"]
    end
    PGP[("PostgreSQL primary")]
    PGR[("read replica — FUTURE")]
    RDP[("Redis primary + replica")]
    OBS["Prometheus / Grafana / traces"]

    LB --> G1 & G2 & GN
    G1 & G2 & GN --> PGP
    G1 & G2 & GN --> RDP
    PGP -.-> PGR
    G1 & G2 & GN -.-> OBS
```

Properties:
- **Stateless gateway.** No sticky sessions, no local disk state, no leader election.
  Any instance can serve any request. Scale horizontally.
- **Rolling deploys** are safe because state lives in Postgres/Redis and migrations
  follow expand/contract (see [../database/schema.md](../database/schema.md)).
- **Zero-downtime shutdown**: SIGTERM → stop accepting new connections → drain in-flight
  (bounded by `INFERROUTE_SHUTDOWN_TIMEOUT`, default 120 s, must be at least the request deadline)
  → flush usage buffer → flush traces → exit.
- **Readiness gates traffic**: `/ready` fails while dependencies are unreachable at boot,
  so the load balancer never sends traffic to a half-initialized instance.

## 3. Process model

One process, one binary, several goroutine populations:

| Population | Count | Lifetime | Purpose |
|------------|-------|----------|---------|
| HTTP handler goroutines | 1 per in-flight request (Go runtime managed) | request | Serve requests |
| Public listener | 1 | process | `:8080` |
| Internal listener | 1 | process | `:9464` — `/metrics`, `/debug` (internal only) |
| Usage writer | 1 (configurable) | process | Drain usage channel, batch insert |
| Cache writer pool | bounded (default 8) | process | Fire-and-forget cache sets |
| Health checkers | 1 per configured provider | process | Periodic probes |
| Registry reloader | 1 | process | `SIGHUP` + poll interval |
| Breaker state syncer | 1 | process | Publish/subscribe breaker state via Redis |
| Retention/cleanup | 0 in-process | — | External scheduled job, not a gateway goroutine |
| OTel batch processor | SDK-managed | process | Span export |

Rules:
- Every long-lived goroutine is started from the composition root, takes a `context.Context`,
  and exits on cancellation. No `go func()` without an owner and a shutdown path.
- No goroutine is spawned per request beyond what `net/http` does, except explicitly
  bounded fire-and-forget work submitted to an existing pool.
- Background goroutines never write to the client response.

## 4. Concurrency and data-sharing model

| Shared thing | Mechanism | Rationale |
|--------------|-----------|-----------|
| Registry snapshot | `atomic.Pointer[Snapshot]`, immutable value | Lock-free reads on the hot path |
| Config | Immutable after startup | No locking; reload only via registry snapshot |
| Breaker state | Per-provider struct with a mutex, sharded by provider | Contention is per-provider, low |
| Round-robin cursor | Redis `INCR` (shared) with an in-process fallback `atomic.Uint64` | Approximate fairness is acceptable |
| Rate-limit buckets | Redis Lua (atomic) with an in-process fallback | Correctness under concurrency requires atomicity |
| Key cache | `sync.Map`-style TTL cache with single-flight loading | Prevents thundering herd on Postgres |
| Metrics | Prometheus client (internally synchronized) | — |
| Usage channel | Buffered channel, single consumer | Backpressure is explicit and observable |

Single-flight is mandatory for every cache-miss path that hits Postgres (keys,
registry) — a cold cache under load must not become a Postgres stampede.

## 5. Failure domains

| Domain fails | Blast radius | Behavior |
|--------------|--------------|----------|
| One provider | Models whose routes are all on that provider | Breaker opens; other routes serve; affected models return `503 no_provider_available` |
| All providers for a model | That model only | `503` with the documented envelope; other models unaffected |
| Redis | Global, degraded | Rate limiting → per-instance limits (documented over-admission); cache → bypass; breaker → local-only; cursors → local |
| PostgreSQL | Global, degraded | Auth/registry served from cache within TTL; then new keys cannot authenticate; usage buffers then drops; admin API fails |
| One gateway instance | 1/N of capacity | LB removes it via `/ready`/`/health`; in-flight requests on that instance fail |
| OTLP collector | Observability only | Spans dropped, counted; request path unaffected |
| Prometheus | Observability only | Metrics not scraped; request path unaffected |

Design consequence: **the core proxy path depends on nothing but the provider.**
Every other dependency has a defined degradation, and each degradation has its own
integration test (Phase 7).

## 6. Scaling model

| Dimension | Scaling approach | Bottleneck to watch |
|-----------|------------------|---------------------|
| Request throughput | Add gateway instances | Redis ops/sec, Postgres connections |
| Streaming concurrency | Add instances; keep per-connection memory small | File descriptors, upstream connection pools |
| Usage write volume | Increase batch size before increasing writers | Postgres write IOPS, index maintenance |
| Registry size | In-memory snapshot; O(1) resolution via maps | Snapshot rebuild time on reload |
| Query/dashboard load | Read from aggregates, not raw `requests` | Sequential scans on `requests` — indexes are mandatory |

Connection budget arithmetic must be documented per deployment:
`gateway_instances × pg_pool_max ≤ postgres_max_connections − reserved`. Violating
this is a common production outage; [../deployment/production.md](../deployment/production.md)
carries the formula.

## 7. Configuration model

- **Source of truth**: environment variables, prefixed `INFERROUTE_`, loaded and validated
  at startup. Invalid or missing required config → log a precise message and exit non-zero.
- **Provider/model/route definitions**: YAML file (Phases 3–6), then PostgreSQL with the
  YAML acting as bootstrap/seed (Phase 7 resolves open question Q2).
- **Secrets**: never in YAML committed to the repo. Provider credentials and the API-key
  pepper are referenced by name and resolved from the environment or a secret file
  (`*_FILE` convention for container secrets).
- **Reload**: `SIGHUP` re-reads the registry file and swaps the snapshot atomically.
  Env-derived config is **not** reloadable — changing it requires a restart, by design.

Every configuration key is documented once, in [../deployment/local.md](../deployment/local.md)
(development defaults) and [../deployment/production.md](../deployment/production.md)
(production guidance). Adding a key without documenting it is a review-blocking defect.

## 8. What this architecture deliberately does not do

- No message broker. Async work is in-process with bounded buffers; introducing Kafka/NATS
  would add an availability dependency for no current requirement.
- No service mesh or sidecars. One binary, direct connections.
- No plugin system or scripting. Extension happens by writing a Go adapter behind the
  provider interface.
- No multi-region coordination. Single-region deployment; multi-region is FUTURE and would
  need its own ADR.
- No ORM, no code generation from the database, no dynamic query building.
