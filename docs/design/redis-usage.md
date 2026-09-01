# Redis Usage

Status: **Authoritative** (design; no code yet — Phase 7)
Last updated: 2026-09-01
Related: [ADR-0004](../adr/0004-postgres-system-of-record-redis-ephemeral.md)

Redis holds **ephemeral, shared, reconstructible state**. Every key has a TTL. Losing the
entire Redis instance must degrade InferRoute, never corrupt it, and never lose data that
matters.

**Redis is not a database of record.** If a piece of data must survive a restart or be
correct in an audit, it belongs in PostgreSQL. This document is the complete list of Redis
usages — adding one requires updating this file.

---

## 1. Approved usages

| # | Usage | Phase | Keys | TTL | Loss impact |
|---|-------|-------|------|-----|-------------|
| 1 | Distributed rate limiting | 7 | `rl:{v}:{dim}:{key_id}:{window}` | 2 × window | Falls back to per-instance limits; over-admission up to N× instances |
| 2 | Response cache | 9 | `cache:v1:{scope}:{hash}` | 300 s default | Cache misses; extra provider spend |
| 3 | Circuit-breaker state | 7 | `cb:{v}:{provider}` | 5 min (refreshed) | Breakers become per-instance |
| 4 | Provider health state | 7 | `health:{v}:{provider}` | 3 × probe interval | Each instance uses its own probe results |
| 5 | Round-robin cursors | 7 | `rr:{v}:{model}` | 1 h | Falls back to a local atomic counter; distribution still fair per instance |
| 6 | Latency statistics (EWMA P95) | 15 | `lat:{v}:{provider}:{model}` | 10 min | `latency_aware` degrades to `priority` |
| 7 | Spend-cap counters | 8 | `spend:{v}:{key_id}:{yyyymm}` | 40 days | Cap enforcement falls back to a PostgreSQL query (slower, still correct) |
| 8 | Registry-reload coordination | 7 | `reload:{v}:signal` (pub/sub) | n/a | Instances reload on their own poll interval instead |

`{v}` is a schema version segment (`v1`) so an incompatible format change is a key-space
change rather than a migration.

## 2. Explicitly forbidden usages

| Forbidden | Why | Correct home |
|-----------|-----|--------------|
| Users, API keys, or key hashes | Must survive restart; auditable; authoritative | PostgreSQL |
| Providers, models, routes, prices | Configuration of record | PostgreSQL (+ YAML bootstrap) |
| Request/usage/cost records | Billing data; must never be lost | PostgreSQL |
| Audit logs | Compliance | PostgreSQL |
| Prompt/completion content beyond the response cache | Privacy (N6/S3) | Nowhere |
| Provider credentials or the API-key pepper | Secrets never leave process memory | Env / secret manager |
| Distributed locks around business logic | We have no operation that requires mutual exclusion; a lock would add an availability dependency and a correctness trap (clock skew, lost locks) | Design the operation to be idempotent instead |
| Job queue / task broker | No async work needs durability; in-process bounded buffers suffice | See [../ARCHITECTURE.md §4](../ARCHITECTURE.md#4-synchronous-vs-asynchronous) |
| Session storage | Dashboard auth is unresolved (Q4); do not pre-empt it | TBD by ADR |
| Pub/sub as the primary transport for anything correctness-critical | Redis pub/sub is fire-and-forget with no delivery guarantee | Poll + TTL convergence |

The distributed-lock prohibition is deliberate and worth restating: **InferRoute has no
operation that requires a distributed lock.** Rate limiting is atomic via Lua, breakers are
convergent, counters are approximate, and usage writes are idempotent by unique key. If
someone believes a lock is needed, that is a design smell requiring an ADR.

## 3. Key namespace

```
{prefix}:{usage}:{version}:{identifier...}
```

- `{prefix}` = `INFERROUTE_REDIS_PREFIX` (default `ir`), so one Redis instance can host
  multiple environments without collision.
- Every key is created through a constructor in `internal/store/redis/keys.go`. No ad-hoc
  string concatenation anywhere else — that is how key-space typos become silent cache misses.
- Every write sets a TTL in the same command or immediately after, inside the same Lua script.
  A key without a TTL is a leak; a test asserts every produced key has one.

Examples:

```
ir:rl:v1:rpm:0193f0c1-…:1772582400
ir:rl:v1:tpm:0193f0c1-…:1772582400
ir:cache:v1:k:0193f0c1-…:9f2b1c…
ir:cb:v1:provider_a
ir:health:v1:provider_a
ir:rr:v1:ir-chat-large
ir:spend:v1:0193f0c1-…:202609
```

## 4. Rate limiting (usage 1)

Token bucket, evaluated atomically in a Lua script so that check-and-decrement cannot race
across instances.

```lua
-- KEYS[1] = bucket key
-- ARGV = capacity, refill_per_sec, requested, now_ms, ttl_sec
-- Returns: {allowed(0|1), remaining, reset_after_ms}
local state = redis.call('HMGET', KEYS[1], 'tokens', 'ts')
local capacity = tonumber(ARGV[1])
local refill   = tonumber(ARGV[2])
local want     = tonumber(ARGV[3])
local now      = tonumber(ARGV[4])
local tokens   = tonumber(state[1]) or capacity
local ts       = tonumber(state[2]) or now
tokens = math.min(capacity, tokens + (now - ts) / 1000 * refill)
local allowed = 0
if tokens >= want then tokens = tokens - want; allowed = 1 end
redis.call('HMSET', KEYS[1], 'tokens', tokens, 'ts', now)
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[5]))
return {allowed, math.floor(tokens), math.ceil((want - tokens) / refill * 1000)}
```

- Two dimensions per principal: `rpm` (1 token per request) and `tpm` (estimated tokens
  pre-request, reconciled after completion).
- Scripts are loaded with `SCRIPT LOAD` and invoked by `EVALSHA`, falling back to `EVAL` on
  `NOSCRIPT` (which happens after a Redis restart).
- Call timeout: `INFERROUTE_REDIS_TIMEOUT` (50 ms). On timeout/error the limiter **fails
  open** to the per-instance limiter.

**Fail-open rationale and risk.** Failing closed would turn a Redis blip into a total
outage of a system whose core function does not need Redis. Failing open admits up to N×
the configured limit (N = instance count) during the outage. That is the accepted trade;
it is bounded, observable (`inferroute_ratelimit_degraded_total`), and alert-worthy. Any
deployment that needs strict enforcement must configure per-instance limits at
`limit / instances` and accept the fairness loss — documented in
[../deployment/production.md](../deployment/production.md).

## 5. Circuit-breaker state (usage 3)

- Each instance keeps **local, authoritative** breaker state for its own decisions and
  publishes transitions to `cb:v1:{provider}` as a small hash
  (`state`, `opened_at`, `instance_id`, `ratio`, `samples`).
- On each evaluation an instance reads the shared state; a remote `OPEN` is respected
  (fail-safe direction), a remote `CLOSED` never overrides a local `OPEN` (a healthy
  instance must not force a failing instance to send traffic).
- Convergence, not consensus. There is no quorum, no leader, no lock.
- TTL 5 minutes, refreshed on write, so a dead instance's opinion expires on its own.

## 6. Health state (usage 4)

Each instance writes its own probe result to a hash field keyed by `instance_id`; readers
aggregate: a provider is treated as `unhealthy` when a majority of reporting instances say
so, `degraded` when any do. TTL is 3× the probe interval so silent instances drop out
automatically.

## 7. Operational rules

| Rule | Reason |
|------|--------|
| `maxmemory-policy allkeys-lru` | Every key is expendable; eviction must never block a write |
| No `KEYS` in application code (`SCAN` only, and only in admin tooling) | `KEYS` on a large keyspace stalls the server |
| No `FLUSHDB` / `FLUSHALL` in application code, ever | It would also flush other usages and other environments |
| No Lua script longer than ~40 lines | Scripts block the server; complexity belongs in Go |
| No blocking commands (`BLPOP`, `WAIT`) | We are not using Redis as a queue |
| All commands have a context deadline | A slow Redis must not become a slow gateway |
| Pipeline independent reads | Fewer round trips on the hot path |
| Redis Cluster: all keys in a multi-key operation share a hash tag | Cluster compatibility is kept possible without being required in 1.0 |
| No persistence required (`appendonly no` is fine) | Nothing here needs to survive a restart |

## 8. Metrics

| Metric | Labels | Purpose |
|--------|--------|---------|
| `inferroute_redis_commands_total` | `op`, `result` | Volume and error rate |
| `inferroute_redis_command_duration_seconds` | `op` | Latency; alert on P99 > 10 ms |
| `inferroute_redis_degraded_total` | `subsystem` | How often a fallback engaged — the key reliability signal |
| `inferroute_ratelimit_degraded_total` | — | Over-admission risk window |
| `inferroute_redis_pool_connections` | `state` | Pool saturation |

## 9. Failure behavior summary

| Scenario | Behavior |
|----------|----------|
| Redis unreachable at boot | `/ready` reports `degraded` but the gateway **serves traffic**; Redis is not required for the core proxy |
| Redis unreachable at runtime | Every usage falls back per §1; `redis_degraded_total` increments; warn log, alert fires |
| Redis returns an error for one command | That command's fallback engages; no request fails because of Redis |
| Redis latency spike | Commands hit the 50 ms deadline and fall back; gateway latency is bounded |
| Redis data loss / flush | Limits reset (one window of over-admission), cache cold, breakers re-learn. No durable data lost. |
| Redis failover | Client reconnects; `EVALSHA` falls back to `EVAL` on `NOSCRIPT` |

## 10. Test expectations (Phase 7)

| Test | Assertion |
|------|-----------|
| Atomicity | 200 concurrent goroutines against one bucket admit exactly `capacity` requests |
| Two-instance limiting | Two gateway instances, one key, configured limit not exceeded (±1 request) |
| TTL coverage | Every key produced by the key constructors has a TTL (asserted by scanning a test Redis) |
| `NOSCRIPT` recovery | After `SCRIPT FLUSH`, the next call succeeds via `EVAL` |
| Degradation | With Redis stopped: requests still succeed, each fallback engages, counters increment |
| Breaker convergence | Instance A opens a breaker; instance B stops routing to that provider within the documented window |
| No forbidden keys | A test asserts the produced key prefixes are exactly the set in §1 |
| Cache scope isolation | See [../architecture/caching.md](../architecture/caching.md) — key A cannot read key B's entry |
| Timeout bound | With Redis artificially delayed by 1 s, request latency increases by ≤ the configured timeout |
