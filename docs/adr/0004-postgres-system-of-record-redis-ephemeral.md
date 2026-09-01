# ADR-0004 — PostgreSQL is the system of record; Redis holds ephemeral state only

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-080–IR-088, IR-093, IR-102

## Context

InferRoute has two kinds of state with genuinely different requirements:

**Durable state** — users, API keys, providers, models, routes, prices, per-request records, usage
and cost rows, provider health history, audit logs. This is billing data and security data. Losing
it means losing revenue records or the ability to answer "who did what". It needs transactions,
constraints, relational queries, backups, and retention control.

**Ephemeral shared state** — rate-limit counters, circuit-breaker state shared between instances,
cached responses, health-probe results, round-robin cursors, spend counters. This is read and written
on the hot path, is worthless a minute after it is written, and must not add latency to a request.
Losing it costs a moment of imprecision, not money.

Trying to serve both with one store fails in a predictable way in each direction: a relational
database on the hot path adds latency and write amplification for data nobody will read; an
in-memory store as a system of record loses billing data on eviction or restart.

## Decision

**Two stores, with an explicit and enforced division.**

**PostgreSQL is the system of record.** Everything financial, security-relevant, or auditable lives
here and nowhere else. Anything that must survive a `FLUSHALL`, a Redis failover, or a full Redis
outage is in PostgreSQL. Specific choices, detailed in
[../database/schema.md](../database/schema.md):

- Monthly declarative partitioning for `requests` and `request_usage`, so retention is
  `DETACH`+`DROP` rather than a mass `DELETE`.
- `numeric(18,8)` for all money; never floating point.
- `timestamptz` everywhere, UTC.
- `text` + `CHECK` constraints instead of native enums, so adding a value is a cheap migration.
- Prices snapshotted onto each usage row, so historical cost does not change when a price does.
- Two roles: `inferroute_migrate` (DDL) and `inferroute_app` (DML only) — the application cannot
  alter its own schema at runtime.
- Forward-only, expand/contract migrations.

**Redis holds ephemeral shared state only**, per
[../design/redis-usage.md](../design/redis-usage.md):

- Every key is produced by a constructor in one file, from an approved prefix allow-list.
- **Every write sets a TTL.** A key without an expiry is a leak.
- Multi-step read-modify-write is a single Lua script via `EVALSHA` with an `EVAL` fallback on
  `NOSCRIPT`.
- Every call has a timeout **and a documented, tested behavior when Redis is unavailable**.
- **No distributed locks.** Every place tempted to use one has a lock-free design instead.

**Degradation is specified per subsystem, not left emergent:**

| Subsystem | Redis unavailable | Postgres unavailable |
|-----------|-------------------|----------------------|
| Rate limiting | Fail **open** to per-instance limits; `ratelimit_degraded_total` | Unaffected |
| Response cache | All misses; zero request failures | Unaffected |
| Circuit breaker | Per-instance state | Unaffected |
| Health results | Per-instance probes | History not recorded |
| Authentication | Unaffected | Serve from the short-TTL cache; on a **miss**, return `503` — **never `401`** |
| Registry | Unaffected | Serve the last good snapshot |
| Usage writing | Unaffected | Buffer, then count drops in `usage_dropped_total` — never silently |

The two asymmetric choices are deliberate: **rate limiting fails open** because a protective control
should not take the service down, and **authentication fails closed with `503`** because a wrongful
`401` tells a client their key is invalid, which is a worse lie than an honest outage.

## Alternatives considered

**PostgreSQL only.** One store, one backup story, transactional everything. Rejected on the hot
path: a rate-limit check per request means a write transaction per request, and a shared token
bucket in SQL means row contention at exactly the moment traffic is highest. Response caching in
PostgreSQL adds write amplification for data with a 5-minute lifespan. The performance objectives
(P1: P99 overhead < 15 ms) are not reachable this way.

**Redis only.** Fast and simple to operate. Rejected: billing and audit data in a store designed to
evict is unacceptable, and the relational queries usage reporting needs (join, group, aggregate over
90 days) are impractical. This is the "Redis as a replacement for PostgreSQL" anti-pattern the
project explicitly forbids.

**Make Redis a hard dependency, so degradation logic is unnecessary.** Rejected: it converts a Redis
outage into a total outage of a service whose core function does not need Redis at all. The
degradation paths cost a modest amount of code and are individually tested; that is a good trade.

**In-process state only, no Redis, and accept per-instance limits permanently.** Rejected: with N
instances the effective rate limit is N× the configured value, which makes the limit meaningless as
a commercial or protective control. This *is* the accepted behavior during a Redis outage (AL-01),
but as a temporary degradation, not a design.

**A separate time-series database for request records.** Rejected as premature: PostgreSQL with
monthly partitions handles the projected volume, and adding a third store multiplies operational
burden. Revisit only against measured evidence.

## Consequences

### Positive

- Each store does what it is good at; neither is on the wrong side of the latency/durability
  trade-off.
- The gateway keeps serving completions during a full Redis outage, and keeps authenticating
  (within TTL) during a PostgreSQL outage. Neither dependency is a single point of total failure.
- Retention and archival become partition operations rather than long-running deletes competing with
  live traffic.
- Financial correctness has one home. "The database is authoritative for billing; metrics are for
  trends" is a rule with no ambiguity.

### Negative

- **Two dependencies to operate**, back up, monitor, and size. Both appear in the deployment
  prerequisites and in the readiness logic.
- Degradation paths are real code with real tests — roughly one path per subsystem — and each is a
  place a bug can hide. Mitigation: `TESTING_STRATEGY §6` requires each to be tested explicitly, and
  IR-088 tests them end to end.
- Rate limits are approximate by construction: the fail-open behavior means the effective limit can
  exceed the configured one during an outage. Documented as AL-01, made visible by a counter.
- Some state is duplicated conceptually (breaker state in Redis and health history in PostgreSQL),
  which requires care to keep the *meaning* distinct: Redis holds current state, PostgreSQL holds
  history. Neither is derived from the other.

### Follow-on obligations

- The Redis prefix allow-list has a test; a new prefix requires updating both the constructor file
  and `design/redis-usage.md`.
- A TTL-on-every-write test (N-09) prevents key leaks from re-appearing.
- Every degradation path has a test that stops the dependency and asserts the documented behavior,
  including the specific assertion that a PostgreSQL outage never produces a `401` (B-14).
- The connection budget rule
  (`instances × INFERROUTE_PG_POOL_MAX ≤ postgres_max_connections − reserved`) is part of the
  production sizing documentation, because scaling out is the usual cause of connection exhaustion.
