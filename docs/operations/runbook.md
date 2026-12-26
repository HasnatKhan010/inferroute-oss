# Operations Runbook

Status: **Authoritative** (procedures; validated against a running system in Phase 13/14)
Last updated: 2026-09-01
Alerts: [../OBSERVABILITY.md §6](../OBSERVABILITY.md#6-alerts) ·
Diagnosis: [troubleshooting.md](troubleshooting.md) ·
Deployment: [../deployment/production.md](../deployment/production.md)

One section per alert and per recurring operational procedure. Each alert in
`OBSERVABILITY.md §6` links here; **an alert without a section here is a documentation bug**.

Every procedure follows the same shape: **Assess → Contain → Diagnose → Fix → Verify →
Record.** Skipping *Verify* is how incidents get declared over twice.

---

## 0. Severity and first moves

| Sev | Definition | First move |
|-----|------------|------------|
| **SEV1** | Clients cannot get completions, or billing data is being lost | Page. Contain before diagnosing. |
| **SEV2** | Degraded: elevated errors/latency, one provider down, limits inaccurate | Investigate now; contain if it worsens |
| **SEV3** | Single-tenant or cosmetic; no aggregate impact | Ticket |

Always capture, before changing anything:

```bash
curl -s localhost:9464/metrics > /tmp/metrics-$(date +%s).txt
```

The metrics snapshot at the moment of impact is the one artifact you cannot recover later.
Note the time, the alert, and the last deploy — an incident that started within 15 minutes of a
deploy is a deploy problem until proven otherwise.

## 1. `GatewayErrorRateHigh` — 5xx > 1%

**Assess.** Which status and which route?

```
sum by (route, status) (rate(inferroute_http_requests_total{status=~"5.."}[5m]))
```

**Diagnose by status:**

| Status | Meaning | Next |
|--------|---------|------|
| 503 `no_provider_available` | Routing/health/breaker problem | §3, §5 |
| 502 upstream errors | Providers failing | §4 |
| 504 timeouts | Provider slow or deadlines too tight | §6 |
| 500 internal | Our bug | Check `inferroute_panics_recovered_total` and `error` logs; §2 |

**Contain.** If it began with a deploy, roll back the image
([production.md §7](../deployment/production.md#7-rollout-and-rollback)). If one provider is the
cause and alternatives exist, disable it (§14) — the breaker should have done this already, so
also record why it did not.

**Verify.** Error rate back under 0.1% for 10 minutes, and a real client request succeeds.

## 2. `PanicRecovered` — any increase

A panic reached production. The recovery middleware kept the process alive; that is damage
control, not a fix.

1. Find the stack: `level=error` with `panic` in the message, note `request_id` and `route`.
2. Judge blast radius: is it one route, one provider, one input shape? Count affected requests.
3. If it is triggerable by client input, treat it as **SEV1** — it is a remote DoS.
4. Roll back if the panic appeared with the current version.
5. Fix forward: a regression test reproducing the panic **first**, then the fix (TESTING_STRATEGY
   §1.2).
6. Record in [../KNOWN_ISSUES.md](../KNOWN_ISSUES.md) until the fix ships.

## 3. `NoProviderAvailable` / `AllProvidersUnhealthy`

Requests are being rejected without reaching any provider. **SEV1** if it affects a whole model.

**Assess** the dominant reason — it tells you which subsystem to look at:

```
sum by (model, dominant_reason) (rate(inferroute_no_provider_available_total[5m]))
sum by (model, reason) (rate(inferroute_route_candidates_dropped_total[5m]))
```

| Dominant reason | Cause | Action |
|-----------------|-------|--------|
| `unhealthy` | Health probes failing | §5 |
| `circuit_open` | Breakers open | §4 |
| `capability` | Route cannot satisfy the request (e.g. tools) | Config gap: add a capable route |
| `not_permitted` | Key's model allow-list | Single-tenant; fix the key, not the fleet |
| `disabled` | Someone disabled the provider | Check `audit_logs`; re-enable if unintended |

**Contain.** Add capacity to the route: enable a standby provider, or point the logical model at
a provider that is healthy. Never "fix" this by disabling health checks — you would be routing
to a provider you know is failing.

**Verify.** `no_provider_available_total` rate returns to 0; a live request succeeds; the
provider's health metric returns to `0`.

## 4. `ProviderBreakerOpen` / `ProviderBreakerFlapping` / provider errors

**Assess.**

```
inferroute_circuit_breaker_state
sum by (provider, kind) (rate(inferroute_provider_errors_total[5m]))
```

| Dominant `kind` | Meaning | Action |
|-----------------|---------|--------|
| `auth` | Credential expired, revoked, or wrong | §13 — **SEV1** for that provider; the breaker fast-trips on 3 consecutive auth failures by design |
| `rate_limit` | We exceed the provider's quota | Lower per-provider concurrency or weight; request a quota increase |
| `quota_exceeded` | Provider account limit hit | Billing/quota issue at the provider |
| `overloaded` | Provider capacity | Shift weight to alternatives; the breaker is doing its job |
| `timeout` | Provider slow | §6 |
| `network` | DNS/TLS/connectivity | Check egress, DNS, and the provider's status page |
| `malformed_response` | Provider changed its wire format, or a proxy is interfering | Check the adapter against the provider's changelog; **SEV2** — normalization may be silently wrong |
| `unknown` | Adapter classification gap | Fix the adapter's classification; file a task |

**Flapping** (>5 transitions/15 m) means the provider is marginal or thresholds are wrong. Do
not widen the thresholds to silence it — that removes the protection. Either take the provider
out of rotation or lower its weight.

**Contain.** Rebalance weights or disable the provider (§14). Do not manually force a breaker
closed; it will reopen and each probe cycle costs real requests.

**Verify.** `circuit_breaker_state{provider}` = 0, error rate for that provider < 1%, no
transitions for 15 minutes.

## 5. Provider health `unhealthy` but the provider looks fine

Health probes and breakers measure different things
([failure-handling.md](../architecture/failure-handling.md)): probes are synthetic, breakers are
real traffic. Disagreement is information.

1. Check what the probe actually does and whether it needs a capability the provider dropped.
2. Reproduce the probe by hand from inside the network — egress and DNS differ from your laptop.
3. If real traffic succeeds while probes fail, the probe is wrong: fix the probe, and file a task
   rather than lowering the threshold.
4. If probes succeed while real traffic fails, trust the breaker; the probe is too shallow.

## 6. `GatewayLatencyHigh` and timeouts

First question, always: **is it us or the provider?**

```
histogram_quantile(0.99, sum by (le) (rate(inferroute_gateway_overhead_seconds_bucket[5m])))
histogram_quantile(0.99, sum by (le, provider) (rate(inferroute_provider_duration_seconds_bucket[5m])))
```

- Overhead high, provider normal → **us**. Check `http_inflight_requests`, CPU throttling, GC
  (`go_gc_duration_seconds`), pool saturation (`postgres_pool_connections`,
  `redis_pool_connections`), and `redis_command_duration_seconds`. Capture a CPU profile if
  `pprof` is permitted; otherwise scale out and profile in staging.
- Provider high, overhead normal → **provider**. Shift weight; consider lowering the attempt
  timeout so fallback engages sooner (measure — too low turns slow-but-working into failing).
- Both high → likely queueing from provider slowness consuming concurrency slots. Check
  `provider_inflight` against the cap.

Timeout distribution tells you which deadline fired:

```
sum by (stage) (rate(inferroute_request_timeouts_total[5m]))
```

## 7. `UsageDropped` — SEV1, billing data lost

The only alert where the *response path is healthy* and it is still SEV1: we are losing money
records.

**Assess.**

```
sum by (reason) (increase(inferroute_usage_dropped_total[15m]))
inferroute_usage_buffer_depth
```

| Reason | Cause | Action |
|--------|-------|--------|
| `buffer_full` | Writer slower than intake | §8 |
| `postgres_error` | Database rejecting writes | §9; check disk, connections, partitions |
| `shutdown_timeout` | Grace period too short | Raise `INFERROUTE_SHUTDOWN_TIMEOUT`; slow the roll |
| `missing_partition` | Next month's partition absent | Create it immediately (§16) |

**Contain.** Reduce intake (tighten limits) or increase write capacity. Losing revenue records is
worse than rejecting some traffic — that trade is explicit.

**Diagnose the loss window.** Compare `inferroute_requests_by_outcome_total` for the window
against `SELECT count(*) FROM requests` for the same window; the gap is what was lost. Record the
gap in the incident notes; it cannot be reconstructed later.

**Verify.** `usage_dropped_total` flat for 30 minutes, buffer depth < 20%, row counts match
request counts for a sample window.

## 8. `UsageBufferBacklog`

Early warning for §7. Depth > 70% means the writer is losing ground.

1. Is Postgres slow? `postgres_query_duration_seconds{query="insert_request_usage"}`.
2. Is a lock or a long transaction blocking? `pg_stat_activity` for `wait_event_type = 'Lock'`.
3. Did traffic spike? Compare with `http_requests_total`.
4. Actions, in order: increase writer batch size/concurrency → add Postgres write capacity →
   tighten rate limits. Increasing the buffer only delays the drop.

## 9. `PostgresDegraded` — auth/registry serving from cache

The gateway keeps serving with cached credentials and registry data, but only until the TTLs
expire. This is a **countdown**, not a steady state.

1. Confirm scope: is Postgres down, slow, or out of connections?

```bash
psql "$INFERROUTE_POSTGRES_DSN" -c "select 1"
```

```sql
select count(*), state from pg_stat_activity group by state;
```

2. If connections are exhausted, check the budget from
   [production.md §4.3](../deployment/production.md#43-sizing-defaults) — a recent scale-out is
   the usual cause. Terminate idle-in-transaction sessions if a client is leaking them.
3. If it is a failover, wait for the DSN to resolve to the new primary; the pool reconnects.
4. Expect `401`→`503` behavior at TTL expiry, never a wrongful `401`; if clients report `401`s,
   that is a **bug** — record it and escalate.

**Verify.** `postgres_degraded_total` flat, a fresh (uncached) key authenticates, usage rows are
being written again.

## 10. `RedisDegraded` / `RateLimitDegraded`

Redis is optional for correctness; the risk is over-admission and cold caches.

1. `redis-cli -h <host> ping`, then `INFO memory` and `INFO clients`.
2. Common causes: OOM/eviction storms, a failover, or network saturation.
3. While degraded: rate limits are per-instance (up to N× total), the cache is cold (higher
   provider spend), breakers are per-instance. Watch `cost_usd_total` — the money impact is the
   real one.
4. If the outage will be long and strict limits matter, temporarily set per-instance limits to
   `limit / instances`.

**Verify.** `redis_degraded_total` flat, `redis_command_duration_seconds` P99 < 10 ms, cache
hit-rate recovering.

## 11. `CostSpike` — spend > 3× baseline

**Assess** who and what:

```
topk(10, sum by (model, provider) (rate(inferroute_cost_usd_total[30m])))
```

```sql
SELECT api_key_id, count(*), sum(cost_usd) AS spend
FROM requests
WHERE created_at > now() - interval '1 hour'
GROUP BY 1 ORDER BY spend DESC LIMIT 10;
```

| Pattern | Cause | Action |
|---------|-------|--------|
| One key dominates | Runaway client or leaked key | Tighten that key's limits; revoke if leaked (§12) |
| Attempts/request elevated | Retry/fallback waste | §4; compare `requests.cost_usd` with `SUM(request_usage.cost_usd)` |
| Traffic shifted to an expensive provider | Weights or a failover | Rebalance; verify intent |
| Cache hit-rate collapsed | Redis degraded or key-affecting change | §10 |
| `pricing_missing_total` rising | Un-priced model — cost is **understated** | Add the price; the spike may be larger than reported |

## 12. Client API key compromise

1. **Contain:** set `revoked_at` on the key. Effective within the auth cache TTL (≤ 30 s);
   confirm with a request using that key.
2. **Assess:** review `requests` for that `api_key_id` — volume, models, cost, `client_ip_hash`
   diversity. Note the window of unauthorized use.
3. **Notify** the key owner with the window and the observed usage.
4. **Reissue:** create a new key with appropriate scopes and limits. Never "un-revoke."
5. **Record:** audit entries exist automatically; add an incident note.

## 13. Provider credential compromise or expiry

Symptom: `provider_errors_total{kind="auth"}` and a fast-tripped breaker.

1. **Contain:** disable the provider (§14) so retries stop burning latency on guaranteed
   failures. Alternatives take the traffic.
2. **Rotate** at the provider; write the new value into the secret manager.
3. **Reload:** `SIGHUP` (Phase 7+) or a rolling restart. Never put a credential on a command
   line or in an environment listing — both leak into process tables and logs.
4. **Verify:** re-enable, watch a probe succeed, breaker returns to `CLOSED`, real traffic
   flows.
5. **Audit:** review `request_usage` for that provider for unexplained spend during the exposure
   window.

## 14. Take a provider out of / into rotation

**Preferred (config):** set `enabled: false` for the provider (or weight 0 on its routes),
then reload. Auditable, reversible, survives restarts.

**Verify before declaring success:**
- `route_selections_total{provider}` rate goes to 0.
- `no_provider_available_total` does **not** rise — if it does, that provider was carrying
  traffic the remaining routes cannot, and you have just traded one outage for another.

Re-enabling: reverse it, then watch that provider's error rate for 15 minutes.

## 15. Pepper compromise — highest severity

If `INFERROUTE_API_KEY_PEPPER` is exposed, **every stored digest must be considered forgeable**.

1. Declare SEV1. Assume any key can be forged from a database copy.
2. Generate a new pepper (`crypto/rand`, ≥ 32 bytes) and place it in the secret manager.
3. **Every client key must be re-issued.** Digests are not re-derivable from the old pepper —
   this is intentional; it is also why this procedure is expensive.
4. Sequence to minimize downtime: deploy with dual-pepper verification (new primary, old
   secondary) if that support exists; otherwise schedule a coordinated cutover with clients.
5. Revoke all old keys once clients have migrated; confirm no traffic authenticates with them.
6. Post-incident: find how it leaked and close that path (see
   [../security/threat-model.md](../security/threat-model.md) AW-5).

## 16. Routine procedures

The deployment operator is accountable for the monthly partition and retention run, even when a
scheduler performs the SQL. Before the start of each month, verify that next month's partitions for
both `requests` and `request_usage` exist and accept a probe row in a transaction that is rolled
back. A missing partition is also detected at runtime by
`inferroute_usage_dropped_total{reason="missing_partition"}` and handled under §7.

For retention, calculate the cutoff as `now() - INFERROUTE_RETENTION_DAYS` (90 days by default).
Detach a monthly partition only when its exclusive upper bound is at or before that cutoff. Export
each detached `requests`/`request_usage` pair to the deployment's durable archive, record the table
name, bound, row count, byte size, and SHA-256 digest in a manifest, then read back a sample and
confirm the exported row count. Drop the detached tables only after those checks pass. On any
failure, leave them detached and open an incident; do not retry a drop or bypass archive
verification. `audit_logs` is append-only, retained for at least 400 days, and excluded from this
procedure.

| Procedure | Cadence | Steps |
|-----------|---------|-------|
| Partition maintenance | Monthly (automated; operator verifies) | Create and probe next month's `requests`/`request_usage` partitions; verify both bounds before the month starts |
| Retention enforcement | Monthly (operator accountable) | Detach eligible whole-month partitions, export and verify the archive manifest, then drop; **never** touch `audit_logs` |
| Backup restore test | Quarterly | Restore to a scratch instance, run migrations, verify row counts. An untested backup is a hope |
| Price updates | As providers change prices | Insert a new price row with a new `effective_from`; never update historical rows |
| Dependency updates | Monthly | `go get -u`, `govulncheck`, full test suite, canary deploy |
| Image rebuild | Weekly | Rebuild for base-image patches even with no code change |
| Alert test | Quarterly | Fire a synthetic alert; confirm it reaches on-call |
| Key audit | Quarterly | List active keys; revoke unused ones; confirm limits and spend caps are set |
| Docs reconciliation | Per release | Reconcile `TASKS.md`, `KNOWN_ISSUES.md`, `CHANGELOG.md` with what actually shipped |

## 17. Reading the system in 60 seconds

The five queries to run before forming any hypothesis:

```
sum by (status) (rate(inferroute_http_requests_total[5m]))
```

```
histogram_quantile(0.99, sum by (le) (rate(inferroute_gateway_overhead_seconds_bucket[5m])))
```

```
inferroute_circuit_breaker_state
```

```
sum by (subsystem) (rate(inferroute_redis_degraded_total[5m])) + sum by (subsystem) (rate(inferroute_postgres_degraded_total[5m]))
```

```
increase(inferroute_usage_dropped_total[15m])
```

In order: are clients failing → is it us or upstream → which providers are out → are we degraded
→ are we losing data.

## 18. Incident record template

```markdown
## INC-YYYYMMDD-NN — <one-line summary>
Severity: SEV1|SEV2|SEV3
Detected: <time, by alert or report>
Resolved: <time>
Client impact: <requests affected, models, duration>

Timeline (UTC): <what was observed and done, with times>
Root cause: <mechanism, not "a bug">
Contributing factors: <what made it worse or slower to detect>
Fix: <what changed, with the task ID>
Follow-ups: <task IDs in IMPLEMENTATION_PLAN.md>
Detection gap: <what would have caught this sooner>
```

Every incident produces at least one follow-up task, and any missing-signal finding is added to
[../OBSERVABILITY.md](../OBSERVABILITY.md). An incident that produces no change to code, config,
docs, or alerts was not fully understood.
