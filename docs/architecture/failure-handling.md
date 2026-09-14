# Failure Handling

Status: **Authoritative** (policy contract; code does not exist yet)
Last updated: 2026-09-01

This document is the single source of truth for **error classification, timeouts,
retries, backoff, circuit breaking, fallback, and health transitions**. Numbers here are
the defaults that must appear in `internal/config` and in
[../deployment/production.md](../deployment/production.md). If those disagree with this
document, this document wins until an ADR changes it.

---

## 1. Classification matrix

Every failure resolves to exactly one `provider.Kind` (see
[provider-system.md §5](provider-system.md#5-normalized-error)). The `Kind` alone
determines policy — nothing downstream re-inspects HTTP status codes.

| Kind | Typical upstream signal | Retry same provider | Fall back to next provider | Client status | Counts against breaker |
|------|------------------------|:-------------------:|:--------------------------:|---------------|:----------------------:|
| `KindNetwork` | DNS/dial/TLS failure, connection reset, EOF | **yes** (up to budget) | yes | 502 | yes |
| `KindTimeout` | our per-attempt deadline exceeded | no¹ | yes | 504 | yes |
| `KindOverloaded` | 503, 529, "overloaded", "capacity" | no | **yes (first choice)** | 503 | yes |
| `KindUpstreamError` | 500, 502, other 5xx | **yes** (1 retry) | yes | 502 | yes |
| `KindRateLimit` | 429 | yes, only if `Retry-After` ≤ `max_retry_after` and budget allows | **yes (preferred)** | 429 | yes (weighted 0.5) |
| `KindQuotaExceeded` | hard billing stop, insufficient credit | no | yes | 502² | yes |
| `KindMalformedResponse` | unparseable/oversized body | no | yes | 502 | yes |
| `KindAuth` | 401 from provider | no | yes | 502² | yes (fast-trip) |
| `KindPermission` | 403 from provider | no | yes | 502² | yes |
| `KindNotFound` | upstream model does not exist | no | yes | 502² | yes (config error) |
| `KindUnsupported` | adapter/model cannot do it | no | yes | 400³ | no |
| `KindInvalidRequest` | 400 caused by client input | **no** | **no** | 400 | no |
| `KindContextLength` | prompt/output too large | no | no⁴ | 400 | no |
| `KindContentFilter` | policy refusal | no | no | 400 | no |
| `KindCanceled` | client disconnected | no | no | 499 (logged only) | no |
| `KindUnknown` | unmapped | no | yes | 502 | yes |

¹ A timeout is not retried against the same provider — it already consumed the largest
share of the deadline. Falling back to a different provider is the only useful action.
² Provider-side auth/quota/config failures are **our** operational faults, not the
client's. The client sees a generic upstream failure; the real cause is logged, alerted,
and (for `KindAuth`) fast-trips the breaker so the whole fleet stops hammering a provider
with bad credentials.
³ `KindUnsupported` should have been caught by the capability filter. Reaching it means a
capability declaration is wrong — increment `capability_declaration_mismatch_total` and
alert; it is a configuration defect.
⁴ Not retried, but if a *different* candidate has a larger context window the capability
filter would already have preferred it, so no fallback occurs here.

**Client-caused failures are never retried and never fall back.** Retrying a 400 is pure
waste and inflates provider error rates.

## 2. Timeout hierarchy

```
client HTTP deadline (client-owned)
└── request deadline           INFERROUTE_REQUEST_TIMEOUT        default 120s (non-stream)
    │                          INFERROUTE_STREAM_REQUEST_TIMEOUT default 600s (stream)
    ├── per-attempt timeout    provider.timeouts.attempt         default 60s
    │   ├── connect timeout    provider.timeouts.connect         default 2s
    │   ├── TLS handshake                                        default 3s
    │   └── response header timeout                              default 30s
    ├── stream idle timeout    provider.timeouts.stream_idle     default 30s
    └── auxiliary calls (never extend the deadline)
        ├── Redis op timeout   INFERROUTE_REDIS_TIMEOUT          default 50ms
        └── Postgres op timeout INFERROUTE_PG_TIMEOUT            default 500ms
```

Rules:
1. **Every attempt's effective timeout is `min(attempt_timeout, remaining request deadline − reserve)`**
   where `reserve` (default 250 ms) preserves time to write the error response.
2. The request deadline is absolute from ingress; retries consume it. A retry is never
   started if the remaining deadline is below `min_attempt_budget` (default 2 s) — starting
   an attempt guaranteed to time out wastes provider capacity.
3. Auxiliary dependency calls (Redis, Postgres) have their own short timeouts and always
   degrade rather than propagate.
4. Streaming uses an idle timeout, not a total-time timeout, for the body: a long
   generation is normal, a stalled connection is not.
5. `INFERROUTE_SHUTDOWN_TIMEOUT` (default 120 s) must be ≥ the non-streaming request
   deadline, or rolling deploys will sever in-flight requests.

## 3. Retry policy

| Parameter | Env | Default | Notes |
|-----------|-----|---------|-------|
| Max attempts per request (total, all providers) | `INFERROUTE_MAX_ATTEMPTS` | 3 | Includes the first attempt <!-- contract-ref max_attempts_default=3 --> |
| Max retries against the same provider | `INFERROUTE_MAX_SAME_PROVIDER_RETRIES` | 1 | Prevents hammering one sick provider |
| Backoff base | `INFERROUTE_RETRY_BASE` | 200 ms | |
| Backoff multiplier | `INFERROUTE_RETRY_MULTIPLIER` | 2.0 | |
| Backoff cap | `INFERROUTE_RETRY_MAX` | 5 s | |
| Jitter | — | full jitter (mandatory) | |
| Respect `Retry-After` | per provider | true | Capped by `max_retry_after` (10 s) |
| Retry budget | `INFERROUTE_RETRY_BUDGET_RATIO` | 0.20 | Retries ≤ 20% of successful requests in a rolling 60 s window <!-- contract-ref retry_budget_ratio_default=0.20 --> |

**Full jitter** is normative:

```go
// attempt is 1-based; attempt 1 never sleeps.
func backoff(attempt int) time.Duration {
    if attempt <= 1 { return 0 }
    exp := float64(base) * math.Pow(multiplier, float64(attempt-2))
    capped := math.Min(exp, float64(maxBackoff))
    return time.Duration(rand.Int63n(int64(capped) + 1)) // uniform in [0, capped]
}
```

Resulting sleep windows: attempt 2 ∈ [0, 200 ms], attempt 3 ∈ [0, 400 ms], … capped at
[0, 5 s]. Equal jitter and decorrelated jitter are **not** used; one scheme, documented,
tested.

`Retry-After` overrides the computed backoff when present and within the cap. If it exceeds
`max_retry_after`, do not sleep — fall back to the next provider immediately. Waiting 60 s
because a provider said so is worse than trying a different provider.

**Retry budget.** A rolling counter enforces that retries never exceed
`retry_budget_ratio × successes`. When the budget is exhausted, retries are skipped
(fallback still allowed) and `inferroute_retry_budget_exhausted_total` increments. This is
the anti-retry-storm control: without it, a provider brownout turns into a self-inflicted
DDoS.

**Absolute prohibition.** No retry and no fallback once any response byte has been flushed
to the client (streaming or otherwise). Duplicate or spliced token streams are worse than
an error. Enforced by a `committed` flag on the response writer, asserted in tests.

## 4. Circuit breaker

**Scope.** One breaker per **provider** (key = `provider_name`), not per model. Most
failures (auth, network, capacity, 5xx) are provider-wide, and a per-model breaker
fragments the signal so nothing ever reaches a threshold. Refining to
`provider:upstream_model` is a documented FUTURE that requires evidence from Phase 12 and
an ADR.

### 4.1 State diagram

```mermaid
stateDiagram-v2
    [*] --> CLOSED
    CLOSED --> OPEN: failure_ratio >= 0.5<br/>over >= 20 requests in 30s window<br/>OR fast-trip condition
    OPEN --> HALF_OPEN: open_timeout elapsed<br/>(15s x consecutive_open_backoff, cap 120s)
    HALF_OPEN --> CLOSED: 2 consecutive probe successes
    HALF_OPEN --> OPEN: any probe failure<br/>(backoff multiplier increments)
    CLOSED --> CLOSED: success / below-threshold failures
    note right of HALF_OPEN
        max 3 concurrent probes
        all other traffic is filtered out
    end note
    note right of CLOSED
        rolling 30s window
        min 20 requests before evaluation
        consecutive_open_backoff resets
        after 5 min CLOSED
    end note
```

### 4.2 Parameters

| Parameter | Env | Default |
|-----------|-----|---------|
| Rolling window | `INFERROUTE_BREAKER_WINDOW` | 30 s |
| Minimum requests before evaluation | `INFERROUTE_BREAKER_MIN_REQUESTS` | 20 |
| Failure ratio to open | `INFERROUTE_BREAKER_FAILURE_RATIO` | 0.5 |
| Open timeout (first) | `INFERROUTE_BREAKER_OPEN_TIMEOUT` | 15s <!-- contract-ref breaker_open_timeout_default=15s --> |
| Open timeout backoff | — | ×2 per consecutive open, cap 120 s |
| Backoff reset after | — | 5 min continuously CLOSED |
| HALF_OPEN concurrent probes | `INFERROUTE_BREAKER_PROBES` | 3 |
| Consecutive successes to close | `INFERROUTE_BREAKER_SUCCESS_THRESHOLD` | 2 |
| Fast-trip on `KindAuth` | — | open immediately after 3 consecutive |
| 429 failure weight | — | 0.5 (rate limiting is not brokenness) |

### 4.3 Semantics

- Only `Kind`s marked "counts against breaker" in §1 register as failures. Client-caused
  errors must never open a breaker — otherwise one bad client takes a provider offline for
  everyone.
- The breaker is evaluated **before** an attempt (filter) and **updated after** it.
- Rejected-by-breaker requests do not count as failures — no self-reinforcing loops.
- `HALF_OPEN` admits at most `probes` concurrent requests; others are filtered with reason
  `probe_limit` and fall through to the next candidate.
- Breaker state is exported as `inferroute_circuit_breaker_state{provider}` (0=closed,
  1=half_open, 2=open) and every transition is logged at warn with the triggering ratio and
  sample count.
- **Local state is authoritative for the in-flight decision.** Redis publication (Phase 7)
  makes the state visible fleet-wide with best-effort convergence; a Redis outage degrades
  to per-instance breakers, never to no breakers.

## 5. Fallback policy

Order of preference when an attempt fails retryably:

1. **Same provider retry** — only for `KindNetwork` / `KindUpstreamError`, only if
   `MAX_SAME_PROVIDER_RETRIES` and the retry budget allow.
2. **Next candidate** from the router's attempt list (different provider, or a different
   upstream model on the same provider if configured that way).
3. **Fail** with the mapping of the *most informative* error observed — prefer a terminal
   client-actionable error (e.g. `KindContextLength`) over a generic 502 collected later.

Constraints:
- Fallback never re-invokes the router (see [routing-system.md §7](routing-system.md#7-interaction-with-reliability)).
- Fallback never crosses a capability boundary: every candidate already satisfies the
  request's requirements by construction.
- Fallback is bounded by the attempt budget **and** the request deadline.
- Each fallback increments `inferroute_fallbacks_total{from_provider,to_provider,reason}`.
- The full attempt chain is recorded in the request log and (Phase 8) persisted, so
  "why did this take 8 seconds" is answerable.

## 6. Provider health transitions

Health (proactive probing) is independent from the breaker (reactive to real traffic).
Both can exclude a provider; they must never be merged, because a provider can pass a
cheap health probe while failing real inference, and vice versa.

State machine, thresholds, and boot behavior: see
[provider-system.md §8](provider-system.md#8-health-checking).

| Signal | Health | Breaker |
|--------|--------|---------|
| Driven by | Background probes | Live request outcomes |
| Reacts in | Probe interval (≈15 s) | Sub-second |
| Excludes when | `unhealthy` | `OPEN`, or `HALF_OPEN` at probe limit |
| Recovers via | Consecutive successful probes | HALF_OPEN probes |
| Persisted to | `provider_health` (history) | Redis (live), metrics |

## 7. Client-visible failure contract

| Situation | Status | Code | Body detail |
|-----------|--------|------|-------------|
| All candidates filtered out | 503 | `no_provider_available` | Generic; reason only in logs/metrics |
| Attempt budget exhausted, last error retryable | 502 | `upstream_error` | Generic upstream failure |
| Request deadline exceeded | 504 | `gateway_timeout` | Includes the configured deadline |
| Provider rate limit, no alternative | 429 | `rate_limit_exceeded` | `Retry-After` when known |
| Client-caused (validation, context length, content filter) | 400 | specific code | Actionable detail |
| Panic / unexpected | 500 | `internal_error` | `request_id` only, never internals |

Full envelope shapes and the complete code list: [../api/errors.md](../api/errors.md).

## 8. Anti-patterns (forbidden)

| Anti-pattern | Why it is forbidden |
|--------------|---------------------|
| Retrying inside an adapter | Makes the global retry budget and attempt count meaningless |
| Retrying `KindInvalidRequest` / `KindContextLength` | Guaranteed to fail again; inflates provider error rates |
| Unbounded retries or "retry until deadline" | Retry storms; amplifies provider outages |
| Sleeping on a `Retry-After` of minutes | Blocks a worker and blows the deadline; fall back instead |
| Retry without jitter | Synchronized thundering herd across the fleet |
| Breaker keyed per request/user | Never accumulates enough samples to trip |
| Counting breaker-rejected requests as failures | Self-reinforcing OPEN state that never recovers |
| Health-checking inline in the request path | Adds a provider round trip to every request |
| Falling back after the response has started | Corrupt/duplicated output for the client |
| Swallowing an error and returning an empty completion | Silent data loss; the client cannot detect it |
| Mapping every failure to 500 | Destroys client retry logic and our own dashboards |

## 9. Test expectations (Phase 5)

| Test | Assertion |
|------|-----------|
| Classification matrix | Every row in §1 asserted: retry decision, fallback decision, client status, breaker impact |
| Backoff bounds | For 10 000 samples per attempt number, all values lie in `[0, cap]` and the mean is within 10% of `cap/2` |
| Attempt budget | With all providers failing, exactly `MAX_ATTEMPTS` upstream calls are made |
| Same-provider cap | Never more than `MAX_SAME_PROVIDER_RETRIES` consecutive calls to one provider |
| Retry budget | Under a 100%-failure load, retries stop once the budget ratio is reached and the counter increments |
| Deadline respect | Client-observed latency ≤ request deadline + 100 ms in all failure permutations |
| No-retry-after-flush | A fault injected after the first byte produces a terminated stream, zero retries |
| Breaker transitions | Full table incl. min-request gating, fast-trip on auth, probe limits, re-open backoff, backoff reset |
| Breaker isolation | 400-storm from a client leaves the breaker CLOSED |
| Fallback success | Provider A 100% failing, B healthy ⇒ 0% client-visible errors |
| Timeout hierarchy | Attempt timeout truncated by remaining deadline; reserve preserved for the error response |
| Redis outage | Breaker degrades to local, rate limiting degrades, requests still served, counters increment |
| Health independence | Probe-failing but traffic-healthy provider is excluded by health only; breaker stays CLOSED |
