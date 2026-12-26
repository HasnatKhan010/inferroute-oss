# Routing System

Status: **Authoritative** (design contract; code does not exist yet)
Last updated: 2026-09-01
Related: [ADR-0005](../adr/0005-composable-routing-pipeline.md)

The router answers exactly one question: **given a resolved logical model and a request,
in what order should candidate routes be attempted?**

It does not perform HTTP calls, retries, or breaker bookkeeping. It consumes state
(health, breaker, latency, cursors) and produces an ordered list plus an explanation.

---

## 1. Vocabulary

| Term | Meaning |
|------|---------|
| **Logical model** | Client-facing model identity, e.g. `ir-chat-large`. |
| **Alias** | Alternate name resolving to a logical model, e.g. `gpt-4o` → `ir-chat-large`. |
| **Route** | A binding of a logical model to one (provider, upstream model) with priority, weight, prices, and enabled flag. |
| **Candidate** | A route that survived filtering for this request. |
| **Attempt list** | Ordered candidates the reliability executor will try, bounded by the attempt budget. |
| **Strategy** | The function that orders candidates. |
| **Decision record** | The structured explanation of one selection, emitted to logs/traces. |

## 2. Pipeline

```mermaid
flowchart LR
    A["Resolved logical model<br/>+ request features"] --> B["Routes for model<br/>(from registry snapshot)"]
    B --> C["Filter: enabled"]
    C --> D["Filter: capability satisfied"]
    D --> E["Filter: key permission"]
    E --> F["Filter: health != unhealthy"]
    F --> G["Filter: breaker != OPEN"]
    G --> H{"any left?"}
    H -->|no| I["503 no_provider_available<br/>+ reason"]
    H -->|yes| J["Strategy ordering"]
    J --> K["Deprioritize degraded/unknown"]
    K --> L["Truncate to attempt budget"]
    L --> M["Attempt list + decision record"]
```

Filters are **pure predicates** evaluated in the order above — cheapest and most
deterministic first, so failures are attributed to the most specific cause. Strategies
are **pure ordering functions** over the surviving set plus a state snapshot. Purity is
what makes routing testable: same inputs ⇒ same output.

## 3. Decision inputs

| Input | Source | Freshness | Used by |
|-------|--------|-----------|---------|
| Routes (provider, upstream model, priority, weight, prices, enabled) | Registry snapshot | Reload/`SIGHUP` | all |
| Required capabilities | Request + registry declarations | Per request | capability filter |
| Key model allow-list, key routing overrides (Phase 15) | Principal | Per request (cached ≤ 30 s) | permission filter |
| Provider health state | Health checker (+ Redis fan-out) | Probe interval (15 s default) | health filter, deprioritization |
| Breaker state | `internal/reliability` (+ Redis) | Real time, eventually consistent across instances | breaker filter |
| Round-robin cursor | Redis `INCR`, per (model, strategy); local fallback | Real time, approximate | `round_robin` |
| Weighted draw | Deterministic RNG seeded per request (`request_id`) | Per request | `weighted` |
| Observed latency (P95 EWMA per provider+model) | Metrics pipeline / Redis (Phase 15) | Rolling window | `latency_aware` |
| Effective price per 1M tokens | Route prices | Reload | `cost_aware` |

Note on `weighted`: seeding the draw from `request_id` makes selection reproducible in
tests and in incident reconstruction, while remaining uniformly distributed across requests.

## 4. Strategies

| Strategy | Phase | Ordering rule | Determinism | Use when |
|----------|-------|---------------|-------------|----------|
| `priority` | 4 (default) | Ascending `priority`; ties broken by stable route id | Fully deterministic | A clear primary provider with defined backups |
| `round_robin` | 4 | Rotate by `cursor mod len(candidates)`, then remaining in rotated order | Deterministic given the cursor | Equivalent providers, spread load evenly |
| `weighted` | 4 | Weighted random draw without replacement using route `weight` | Deterministic given the seed | Gradual migration, 90/10 splits, capacity ratios |
| `latency_aware` | 15 | Ascending observed P95 with a hysteresis band to prevent flapping; unknown latency treated as median | Deterministic given the stats snapshot | Latency-sensitive traffic across providers of similar quality |
| `cost_aware` | 15 | Ascending estimated cost for this request, subject to a max-latency guard | Deterministic given prices | Cost-sensitive, quality-equivalent routes |

**Capability-aware routing is a filter, not a strategy** — it removes ineligible
candidates rather than reordering. Making it a strategy would let an ineligible route be
attempted, which is a correctness bug.

Configuration:

```yaml
models:
  - id: ir-chat-large
    aliases: [gpt-4o, claude-sonnet-latest]
    strategy: priority          # priority | round_robin | weighted
    routes:
      - provider: provider_a
        upstream_model: a-large-1
        priority: 100
        weight: 90
        input_price_per_1m: 3.00
        output_price_per_1m: 15.00
        enabled: true
      - provider: provider_b
        upstream_model: b-large-2
        priority: 200
        weight: 10
        input_price_per_1m: 2.50
        output_price_per_1m: 10.00
        enabled: true
```

Validation at load: at least one enabled route per model; unique `(model, provider,
upstream_model)`; `weight ≥ 0` with at least one positive weight when `strategy: weighted`;
prices non-negative or absent; every referenced provider exists.

Per [ADR-0010](../adr/0010-configuration-authority.md), YAML is the authoritative registry source
through Phase 6 and reloads atomically on `SIGHUP`. In Phase 7, YAML seeds an empty registry once;
afterward PostgreSQL is authoritative and `SIGHUP` rebuilds the snapshot from the database. The two
sources are never merged. A failed reload keeps the last good snapshot.

## 5. Selection algorithm

```
Select(model, request, principal, state) -> (attemptList, decision, error)

 1. routes  := snapshot.Routes(model.ID)                      // ordered by route id
 2. if len(routes) == 0 -> error(no_routes_configured)
 3. required := requiredCapabilities(request)
 4. candidates := []
    for r in routes:
        if !r.Enabled                          -> drop(r, "disabled");        continue
        if !r.Capabilities.Satisfies(required) -> drop(r, "capability");      continue
        if !principal.Allows(model, r)         -> drop(r, "not_permitted");   continue
        if state.Health(r.Provider) == UNHEALTHY-> drop(r, "unhealthy");      continue
        if state.Breaker(r.Provider) == OPEN   -> drop(r, "circuit_open");    continue
        if state.Breaker(r.Provider) == HALF_OPEN && !state.ProbeSlotAvailable(r.Provider)
                                               -> drop(r, "probe_limit");    continue
        candidates.append(r)
 5. if len(candidates) == 0 -> error(no_provider_available, dominantDropReason)
 6. ordered := strategy.Order(candidates, state, request)      // pure
 7. ordered = stableSort(ordered, byHealthTier)                // healthy < unknown < degraded
 8. attemptList := ordered[:min(len(ordered), maxAttempts)]
 9. decision := {model, strategy, attempt_list, dropped, health_tiers, cursor_or_seed}
10. return
```

Notes:
- Step 7 is a **stable** sort, so it never destroys the strategy's ordering within a tier.
- Step 8 truncation is intentional: the attempt budget bounds worst-case latency. Dropped
  tail candidates are recorded in the decision so an operator can see they existed.
- `dominantDropReason` is the most common drop reason, used for the metric label and the
  operator-facing log — it turns "503" into "all circuits open" without extra digging.

## 6. Decision record

Emitted once per request as a structured log event `route_decision` and as span attributes:

```json
{
  "event": "route_decision",
  "request_id": "01J...",
  "logical_model": "ir-chat-large",
  "strategy": "weighted",
  "seed": "01J...",
  "attempt_list": [
    {"provider": "provider_a", "upstream_model": "a-large-1", "position": 1},
    {"provider": "provider_b", "upstream_model": "b-large-2", "position": 2}
  ],
  "dropped": [
    {"provider": "provider_c", "reason": "circuit_open"}
  ],
  "candidate_count": 2,
  "truncated": false
}
```

Requirement: **any routing outcome must be explainable from this record alone.** If an
operator has to read code to understand why a provider was chosen, the record is
incomplete — that is a defect.

## 7. Interaction with reliability

The router produces the list; `internal/reliability` consumes it:

- Attempt 1 = `attemptList[0]`.
- A retryable failure with retries remaining on the **same** provider (e.g. `KindNetwork`,
  a single 500) retries in place, per [failure-handling.md](failure-handling.md).
- A provider-level failure (breaker trip, `KindOverloaded`, repeated 429) advances to
  `attemptList[1]` — this is fallback.
- The router is **not** re-invoked mid-request. Re-selecting mid-flight would make the
  decision record a lie and could loop. If every listed candidate is exhausted, the request
  fails with the last error's mapping.
- Exception: if the entire attempt list is exhausted **and** no attempt was actually made
  (all slots unavailable), the outcome is `503 no_provider_available`, not the last error.

## 8. Multi-instance behavior

| Mechanism | Consistency | Consequence |
|-----------|-------------|-------------|
| `priority` | Perfect (config-derived) | All instances agree always |
| `round_robin` | Approximate (shared Redis cursor; local fallback on Redis failure) | Distribution is fair in aggregate, not per-instance |
| `weighted` | Statistically correct per instance (seeded per request) | No coordination needed |
| Health / breaker filters | Eventually consistent (Redis fan-out) | An instance may briefly try a provider another instance has excluded |

This is accepted: routing is a load-distribution concern, not a correctness-critical
consensus problem. Documented so nobody "fixes" it with distributed locks.

## 9. FUTURE — explicitly not to be implemented

| Item | Why deferred |
|------|--------------|
| Adaptive / multi-armed-bandit / RL routing | Needs a long baseline of trustworthy latency, cost, and quality data plus offline replay to evaluate. Unfalsifiable without Phase 12 data. |
| Semantic routing (classify the prompt, pick a model) | Adds a model call to the request path; changes the latency profile and the privacy story. Needs its own ADR. |
| Quality-aware routing (eval-score-based) | Requires an eval harness that does not exist. |
| Request hedging (parallel speculative attempts) | Multiplies provider cost and can double-charge; needs cost-control design first. |
| Per-request client-chosen strategy header | Lets clients bypass operator policy; security review required. |
| Sticky routing by conversation | Requires conversation state, which the stateless design excludes. |

A pull request implementing any of the above before its phase is a scope violation and
must be rejected regardless of quality.

## 10. Test expectations (Phase 4)

| Test | Assertion |
|------|-----------|
| Priority ordering | Ascending priority; stable tie-break |
| Round-robin fairness | Over 10 000 requests with 3 candidates, each first-position count within 3% of 1/3 |
| Weighted distribution | 90/10 weights over 10 000 draws land within 1.5% of expected |
| Weighted determinism | Same `request_id` + same candidates ⇒ same order |
| Filter precedence | With multiple failing conditions, the recorded drop reason is the first in filter order |
| Empty candidates | `503` with the dominant drop reason; never a 500 or a panic |
| Truncation | Attempt list length ≤ `max_attempts`; dropped tail recorded with `truncated: true` |
| Health tiering | A degraded provider is ordered after all healthy ones, and the strategy order within each tier is preserved |
| Probe limiting | With a HALF_OPEN provider at its probe limit, that route is dropped with `probe_limit` |
| Decision completeness | The record contains every candidate, either in `attempt_list` or in `dropped` |
