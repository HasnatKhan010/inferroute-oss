# ADR-0005 — Composable routing pipeline, decided once per request

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-050–IR-055, IR-064, IR-160

## Context

A request names a logical model (`ir-chat-large`). One or more routes can serve it, each pointing at
a provider and an upstream model. The gateway must pick one, and must be able to try others if the
first fails.

Requirements that shape the design:

- **Explainability.** "Why did this request go to provider B?" must be answerable a week later from
  logs alone. Without this, every routing question becomes archaeology.
- Filtering is not the same as ordering. Some candidates are *ineligible* (disabled, incapable, not
  permitted for this key, unhealthy, breaker open); among the eligible ones, a *policy* decides
  order.
- Strategies will grow (priority, round-robin, weighted now; latency- and cost-aware later), and new
  ones must not require touching the filters.
- Fallback must be possible without re-deciding, because re-deciding mid-request can produce a
  different answer for reasons unrelated to the failure that triggered it.

The naive design — pick a provider, and on failure pick again — looks simpler and is the source of
two specific bugs: a re-selection can hand back the provider that just failed, and it can bypass a
filter whose state changed mid-request.

## Decision

**Routing is a pipeline of filters followed by a strategy, evaluated exactly once per request,
producing an ordered attempt list plus a decision record.**

```
candidates (from the registry snapshot)
  → filter: enabled
  → filter: capability satisfied
  → filter: permitted for this key
  → filter: provider healthy
  → filter: circuit breaker closed
  → strategy: order the survivors
  → attempt list + route_decision
```

Binding properties:

1. **The router is invoked exactly once per request** (asserted by test D-13). Fallback walks the
   pre-computed attempt list; it never re-runs selection.
2. **Filters run before ordering.** This is why observed traffic can legitimately diverge from
   configured weights, and why that divergence must be visible rather than mysterious.
3. **Every dropped candidate records exactly one reason** (`disabled`, `capability`,
   `not_permitted`, `unhealthy`, `circuit_open`), exported as
   `route_candidates_dropped_total{reason}`.
4. **An empty candidate set is a `503 no_provider_available`** carrying the dominant drop reason —
   never a `500`, because "no eligible provider" is a known state, not an internal error.
5. **The decision record is emitted** with candidates, outcomes, chosen route, strategy, and ordered
   fallbacks, such that a test can reconstruct the decision from captured log output alone.
6. Strategies implement one small interface and are selected per logical model by configuration.
7. A strategy that cannot function falls back to `priority` and says so — for example
   `latency_aware` with no latency data yet.
8. The request holds the registry snapshot pointer for its whole lifetime, so a mid-request
   configuration reload cannot produce an inconsistent decision.

Phase 4 ships `priority`, `round_robin`, and `weighted`. `latency_aware` and `cost_aware` are
Phase 15 and are deliberately excluded from the MVP, because they need real latency and price
distributions to be anything other than guesswork. Adaptive/ML routing, semantic routing, and
hedging remain out of scope entirely.

## Alternatives considered

**Select a provider, and on failure select again.** Simplest to write. Rejected: re-selection can
return the provider that just failed, can bypass a filter whose state changed during the request,
and makes the attempt sequence unexplainable after the fact. The pre-computed attempt list gets the
same behavior with none of these properties.

**A single monolithic selection function.** Fewer moving parts. Rejected: eligibility and preference
are different concerns with different reasons for changing, and merging them means every new
strategy has to re-implement every filter — with the filters then drifting between strategies.

**Interleave filtering with ordering (score candidates, including health and breaker state, in one
pass).** Superficially elegant. Rejected because it loses the drop reason. A candidate that scored
zero is indistinguishable from one that scored low, and the operational question is always *which*.

**Client-specified routing (the request names a provider or a policy).** Rejected: routing policy is
an operator concern. A client that can pin a provider can route around a breaker, a health signal,
or a cost control. Clients express intent through the logical model name; the mapping is
server-side. Per-key overrides are a Phase 15 consideration, under operator control.

**Weighted-only, with priority expressed as extreme weights.** Rejected: it makes strict ordered
fallback awkward to express and impossible to read from configuration, and it turns a deterministic
behavior into a probabilistic one for no gain.

## Consequences

### Positive

- Every routing decision is reconstructible from logs, which turns "why did this go there?" from an
  investigation into a lookup.
- Adding a strategy is a new file implementing one interface, with no change to filters or the
  request path.
- Drop-reason metrics make configuration problems visible as configuration problems: a
  `capability`-dominated `503` is a missing route, not an outage, and the runbook can say so.
- Fallback is deterministic and bounded, and it composes cleanly with the retry budget because the
  attempt list is finite and known before the first call.

### Negative

- Slightly more machinery than a single selection function: a filter chain, a strategy interface, a
  decision record. Justified by the explainability requirement, which is not optional in
  infrastructure.
- The attempt list is computed from state at decision time, so a provider that becomes healthy
  mid-request is not reconsidered. Accepted: a stale-but-explainable decision is better than a
  fresh-but-unexplainable one, and the window is one request long.
- Observed traffic will not match configured weights whenever filtering is active, which surprises
  operators the first time. Mitigation: it is documented in
  [../operations/troubleshooting.md §4](../operations/troubleshooting.md) and visible in the
  drop-reason metric.
- `round_robin` cursors are per-instance until Phase 7 (AL-02), so distribution is only even
  per-instance in the interim. Documented rather than papered over.

### Follow-on obligations

- D-13 asserts single invocation; it is a permanent regression guard, not a one-off check.
- Health and breaker filters are registered in Phase 4 and populated in Phase 5 — the registration
  point exists before the state does, so Phase 5 adds no plumbing.
- Every new filter must define its drop reason and add it to the documented enum; a reason absent
  from the enum is a documentation bug.
- Phase 15 must not weaken the single-decision rule to implement `latency_aware`. Latency data
  informs the *ordering*, computed once, as with every other strategy.
