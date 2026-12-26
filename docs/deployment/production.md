# Production Deployment

Status: **Authoritative** (target state; Docker in Phase 14, Kubernetes is FUTURE)
Last updated: 2026-09-01
Local: [local.md](local.md) · Runbook: [../operations/runbook.md](../operations/runbook.md) ·
Security: [../SECURITY_MODEL.md](../SECURITY_MODEL.md)

This document describes how InferRoute is intended to run in production and what the operator
is responsible for. Nothing here claims to be implemented before its phase — Phase 14 delivers
the container image, the Compose-based reference deployment, and this checklist as executable
reality.

---

## 1. Deployment model

InferRoute is a **stateless Go process**. All shared state lives in PostgreSQL (durable) and
Redis (ephemeral). Consequences:

- Scale horizontally by adding instances behind a load balancer. No sticky sessions, no leader.
- Any instance can serve any request. Rolling restarts are safe.
- **Redis is optional for correctness** and required only for cross-instance rate-limit
  accuracy, shared breaker state, and the response cache.
- PostgreSQL is required for authentication (with a bounded-TTL cache) and for durable usage
  records.

```mermaid
flowchart LR
    C["Clients"] --> LB["TLS ingress / LB"]
    LB --> G1["gateway 1"]
    LB --> G2["gateway 2"]
    LB --> Gn["gateway N"]
    G1 & G2 & Gn --> PG[("PostgreSQL<br/>primary + replica")]
    G1 & G2 & Gn --> RD[("Redis")]
    G1 & G2 & Gn --> OT["OTel collector"]
    G1 & G2 & Gn --> P["LLM providers (HTTPS)"]
    PR["Prometheus"] -.->|":9464 scrape"| G1 & G2 & Gn
```

## 2. Prerequisites the operator must provide

InferRoute does not solve these, and pretending otherwise would be dishonest:

| Requirement | Why |
|-------------|-----|
| TLS termination at the ingress | The gateway serves plaintext on a private network (A1) |
| Volumetric DDoS protection at the edge | Application-level limits cannot stop a network flood (RR-1) |
| A secret manager injecting env vars or files | Secrets are never in images or the repository (A8) |
| Private network for Postgres, Redis, and `:9464` | `:9464` exposes models, providers, volumes, and cost (A2, B7) |
| PostgreSQL backups with tested restores | Usage and billing data live there |
| Log aggregation | The app writes JSON to stdout and never manages files |
| Time synchronization (NTP) | Rate-limit windows and breaker timers assume a sane clock |

## 3. Container image

| Property | Value |
|----------|-------|
| Build | Multi-stage; static binary, `CGO_ENABLED=0`, `-trimpath`, version/commit via `-ldflags` |
| Runtime base | `gcr.io/distroless/static:nonroot`, pinned by digest |
| User | non-root (65532), read-only root filesystem, no shell |
| Ports | 8080 (public), 9464 (internal) |
| Entrypoint | `/gateway` |
| Healthcheck | `GET :8080/health` — never a dependency check (§9) |
| Image size target | < 30 MB |
| Signing / SBOM | Cosign signature + SBOM published per release |

Migrations ship in the same image as a separate entrypoint (`/migrate`) so the deployed binary
and its schema are always the same build. Two artifacts drift; one cannot.

## 4. Configuration

Precedence: defaults → config file → environment → flags. Secrets: environment or `*_FILE`
only. The config file (routes, models, providers) is mounted read-only.

### 4.1 Required in production

| Variable | Notes |
|----------|-------|
| `INFERROUTE_ENV=production` | Enables strict validation |
| `INFERROUTE_POSTGRES_DSN` | `sslmode=require` minimum |
| `INFERROUTE_API_KEY_PEPPER[_FILE]` | ≥ 32 bytes; rejected if it contains `dev-only` |
| `INFERROUTE_IP_PEPPER[_FILE]` | ≥ 32 bytes |
| `INFERROUTE_PROVIDER_URL_ALLOWLIST` | Explicit host list; SSRF control |
| Provider credential vars | One per `credential_ref` in the config file |

### 4.2 Production validation refuses to start when

- `INFERROUTE_LOG_PROMPTS=true` or `INFERROUTE_UNSAFE_ALLOW_PROMPT_LOGGING=true` (refused in every environment)
- `INFERROUTE_ENABLE_FAKE_PROVIDER=true`
- `INFERROUTE_ALLOW_INSECURE_PROVIDER_URLS=true`
- `INFERROUTE_CORS_ALLOWED_ORIGINS=*`
- A pepper is missing, short, or a known development value
- A provider `base_url` is not in the allow-list, or is `http://`
- `INFERROUTE_ENABLE_PPROF=true` without `INFERROUTE_PPROF_ACKNOWLEDGE_RISK=true`

**Fail fast at startup, never degrade silently.** A gateway that boots with prompt logging
enabled has already leaked data by the time anyone notices.

### 4.3 Sizing defaults

| Setting | Default | Guidance |
|---------|---------|----------|
| `INFERROUTE_HTTP_ADDR` | `:8080` | — |
| `INFERROUTE_METRICS_ADDR` | `:9464` | Private only |
| `GOMAXPROCS` | container CPU limit | Set via `automaxprocs`; the Go default over-reads cgroup limits |
| `INFERROUTE_PG_POOL_MAX` | 20 | See the connection budget below |
| `INFERROUTE_REDIS_POOL_MAX` | 50 | Higher than PG; commands are short |
| `INFERROUTE_PROVIDER_MAX_CONNS` | 200 per provider | Match provider concurrency limits |
| `INFERROUTE_REQUEST_TIMEOUT` | 120 s / 600 s streaming | Client-facing deadline |
| `INFERROUTE_SHUTDOWN_TIMEOUT` | 120 s | Must be at least the non-streaming request timeout |

**Connection budget (must hold):**

```
gateway_instances × INFERROUTE_PG_POOL_MAX  ≤  postgres_max_connections − reserved
```

Exceeding it produces connection-refused errors under load, which look like an application bug
and are not one. With a connection pooler (PgBouncer, transaction mode) the ceiling is the
pooler's, but statement-level pooling breaks prepared-statement caching — measure before
adopting it.

Container resources: start at **2 vCPU / 512 MiB** per instance, request = limit for CPU to
avoid throttling-induced latency tails. Memory scales with concurrent streams and body size;
size against LS-3 results.

## 5. PostgreSQL

| Aspect | Requirement |
|--------|-------------|
| Version | 15+ (declarative partitioning, `MERGE` not required) |
| Roles | `inferroute_migrate` (DDL) and `inferroute_app` (DML, no DDL, no `UPDATE`/`DELETE` on `audit_logs`) |
| TLS | Required |
| `statement_timeout` | Set per role: 5 s for the app role, unlimited for migrations |
| Backups | Daily full + WAL archiving; **restore tested quarterly** |
| Replica | Optional; used only for admin/reporting reads, never for auth |
| Partition maintenance | Monthly job creates next month's partitions and detaches expired ones |
| Retention | 90 days for `requests`/`request_usage`, ≥ 400 days for `audit_logs` |

Migrations run as a **separate step before** the new version rolls out, using the expand/contract
discipline from [../database/schema.md](../database/schema.md): every migration must be
compatible with both the currently deployed and the incoming code version. Otherwise a rolling
deploy breaks the old instances mid-rollout.

```bash
docker run --rm --env-file prod.env inferroute:1.0.0 /migrate up
```

## 6. Redis

| Aspect | Requirement |
|--------|-------------|
| Version | 7+ |
| Persistence | Not required (`appendonly no` acceptable) — nothing here must survive a restart |
| `maxmemory-policy` | `allkeys-lru` |
| `maxmemory` | Sized for cache entries; see `inferroute_cache_entry_bytes` |
| TLS / AUTH | Required if it leaves the private network |
| HA | Optional. Failover causes a brief degradation window, not an outage |
| Cluster | Supported in principle (hash tags on multi-key ops), not required in 1.0 |

**If Redis is unavailable, rate limiting fails open** to per-instance limits: total admitted
traffic may reach N× the configured limit. Deployments needing strict enforcement must set
per-instance limits to `limit / instances` and accept the fairness loss. This is a documented
trade-off ([../design/redis-usage.md §4](../design/redis-usage.md#4-rate-limiting-usage-1)),
not a defect.

## 7. Rollout and rollback

**Rolling deploy:**
1. Run migrations (backward-compatible by policy).
2. Roll instances one at a time, or in batches ≤ 25%.
3. Wait for `/ready` = 200 and a clean 60-second error-rate window before continuing.
4. Watch `inferroute_http_requests_total{status=~"5.."}`, `provider_errors_total`, and
   `usage_dropped_total` throughout.

**Draining** (correct order matters):
1. `SIGTERM` → `/ready` immediately returns 503 so the LB stops sending new work.
2. Stop accepting new connections; in-flight non-streaming requests complete.
3. Streaming requests get up to `INFERROUTE_SHUTDOWN_TIMEOUT`, then are terminated with a
   `stream_interrupted` event.
4. The usage buffer flushes.
5. Exit 0. Exceeding the grace period forces a close and logs it.

**Rollback:** redeploy the previous image. Because migrations are forward-only and
backward-compatible, the old binary runs against the new schema. **Never run a down migration
in production** — it is untested against real data and can destroy usage records. If a schema
change must be undone, write a new forward migration.

## 8. Scaling

| Symptom | Scale |
|---------|-------|
| CPU-bound, latency rising | Add gateway instances (watch the connection budget) |
| Provider `429`s | More provider capacity or more providers in the route; not more instances |
| Postgres CPU / lock waits | Read replica for admin queries; check partition pruning |
| Redis latency | Larger instance or pipeline; check for hot keys |
| Usage buffer backlog | Increase writer batch size/concurrency, then Postgres write capacity |
| Streams memory-bound | More memory per instance, or lower `MAX_STREAMS_PER_KEY` |

Kubernetes manifests and an HPA are **FUTURE** (Phase 15+). Publishing untested manifests would
be exactly the false advertising these documents forbid; the 1.0 reference deployment is
Compose plus this checklist.

## 9. Health probes

| Probe | Endpoint | Config |
|-------|----------|--------|
| Liveness | `/health` | period 10 s, timeout 2 s, failures 3 |
| Readiness | `/ready` | period 5 s, timeout 2 s, failures 2 |
| Startup | `/ready` | failures 30, period 2 s (allows migration waits and registry load) |

**Liveness must never check Postgres, Redis, or providers.** A dependency outage would restart
every healthy instance simultaneously, converting a partial outage into a total one. That is the
single most common self-inflicted gateway outage, and the reason `/health` is deliberately dumb.

## 10. Observability wiring

- Prometheus scrapes `:9464/metrics` (private). Alert rules from
  [../OBSERVABILITY.md §6](../OBSERVABILITY.md#6-alerts) must be loaded before go-live;
  an unmonitored gateway is an outage waiting to be reported by a customer.
- Logs: JSON to stdout, collected by the platform. `INFERROUTE_LOG_LEVEL=info`.
- Traces: `INFERROUTE_OTEL_ENDPOINT` set to the collector; 5% parent-based sampling with
  tail-based sampling of errors and slow requests at the collector.
- Dashboards provisioned from `deploy/grafana/`.

## 11. Security checklist before go-live

Every item is `MUST`. This list is the gate, not a suggestion.

- [ ] TLS terminated at the ingress; HSTS emitted
- [ ] `:9464`, Postgres, and Redis unreachable from the internet (verified from outside, not assumed)
- [ ] Peppers generated with `crypto/rand`, ≥ 32 bytes, stored in the secret manager
- [ ] Provider credentials in the secret manager; absent from images, Compose files, and git
- [ ] `INFERROUTE_PROVIDER_URL_ALLOWLIST` set to explicit hosts
- [ ] `INFERROUTE_LOG_PROMPTS` unset/false; no `UNSAFE_ALLOW_PROMPT_LOGGING`
- [ ] `INFERROUTE_ENABLE_FAKE_PROVIDER` unset; `ALLOW_INSECURE_PROVIDER_URLS` unset
- [ ] `pprof` disabled
- [ ] CORS empty or an explicit origin list — never `*`
- [ ] Per-key rate limits and spend caps set for every issued key
- [ ] Postgres `sslmode=require`; app role has no DDL and cannot mutate `audit_logs`
- [ ] Redis on a private network with AUTH if it leaves the host
- [ ] Image scanned (no high/critical), signed, and pinned by digest
- [ ] Backups running with a **tested** restore
- [ ] Alerts firing to a real destination (verified with a test alert)
- [ ] Log aggregation verified to contain no secrets (grep for a canary)
- [ ] Runbook links resolve and on-call knows where they are

## 12. Capacity planning inputs

| Input | Source |
|-------|--------|
| Requests/s per instance | LS-2 / LS-13 results in `test/load/RESULTS.md` |
| Concurrent streams per instance | LS-3 results |
| Postgres write rate | `usage_records_written_total` rate |
| Redis memory | `cache_entry_bytes` × expected keys, plus rate-limit keys |
| Cost | `inferroute_cost_usd_total` trend, with the retry/fallback waste delta |

Plan for the **peak minute**, not the daily average. LLM traffic is bursty, streams are
long-lived, and a 5-minute average hides the concurrency that actually sizes memory.

## 13. Known operational limitations (1.0)

Stated plainly rather than discovered in an incident:

| Limitation | Impact | Mitigation |
|------------|--------|------------|
| Rate limiting fails open when Redis is down | Over-admission up to N× | Alert; per-instance limits if strictness is required |
| Authentication depends on Postgres beyond the cache TTL | Auth fails (503) during a long Postgres outage | Postgres HA; the cache TTL bounds the window |
| No native TLS in the gateway | Requires an ingress | Documented prerequisite |
| No Kubernetes manifests | Compose-based reference only | Phase 15+ |
| No multi-region coordination | Redis state is per region | Deploy independent regional stacks |
| Usage records are best-effort under extreme backpressure | Counted loss (`usage_dropped_total`), alerted | Scale the writer/Postgres before saturation |
| Admin authentication unresolved | No mutating admin endpoints in 1.0 | Q4 / Phase 11 ADR |
