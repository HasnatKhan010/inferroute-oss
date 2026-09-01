# Load Testing

Status: **Authoritative** (plan; harness built in Phase 12)
Last updated: 2026-09-01
Strategy: [../TESTING_STRATEGY.md](../TESTING_STRATEGY.md) · Objectives: [../PROJECT_SPEC.md](../PROJECT_SPEC.md) §9

Load tests exist to **measure and characterize**, not to produce a green checkmark. Their
output is numbers recorded against a commit, plus a decision: accept, optimize, or document
as a known limitation.

---

## 1. What we measure and why

| Objective | Source | Metric |
|-----------|--------|--------|
| Gateway overhead | P1 | `gateway_latency = total_latency − upstream_latency`, P50 and P99 |
| Streaming overhead | P2 | Time to first byte relative to upstream first byte |
| Throughput ceiling | P3 | Sustainable req/s per 4 vCPU at a stable P99 and 0 errors |
| Concurrent streams | P4 | Max simultaneous SSE connections with bounded memory |
| Memory behavior | P5 | RSS at steady state; growth trend over a soak |
| Degradation | R1–R7 | Latency and error behavior with dependencies removed or slowed |

**The upstream must be a stub.** Testing against real providers measures the provider, costs
money, and is not reproducible. The one thing we cannot measure with a stub — real provider
latency distributions — is characterized separately from production telemetry in Phase 10.

## 2. Harness

| Component | Choice | Why |
|-----------|--------|-----|
| Load generator | **k6** (JS scripts in `test/load/`) | Scriptable, low overhead, good percentile reporting, first-class SSE-capable HTTP, CI-friendly |
| Upstream stub | Purpose-built Go service `test/load/upstream/` | Configurable latency distribution, token counts, error injection, streaming; deterministic |
| Metrics | Prometheus scraping the gateway + k6 output | Correlate client-observed and server-observed numbers |
| Profiling | `pprof` on the internal listener, enabled only for load runs | CPU/heap/goroutine/block profiles captured per scenario |
| Orchestration | `deploy/compose/load.yml` + `make load-<scenario>` | One command, identical every time |

The upstream stub must support: fixed and log-normal latency, configurable prompt/completion
token counts, streaming with configurable inter-chunk delay, error injection by rate and
status, connection resets, mid-stream truncation, and slow-body responses. Without these the
failure scenarios below cannot be run.

## 3. Environment and method

Rules that make results comparable across runs:

1. **Pinned resources.** Gateway container limited to 4 vCPU / 2 GiB. Any change to this
   invalidates comparison with earlier results.
2. **Generator off-box or resource-limited** so it does not compete with the gateway. If the
   generator saturates first, the number measured is the generator.
3. **Warm-up excluded.** 60 s warm-up, discarded, so JIT-free Go still gets connection pools,
   caches, and the scheduler into steady state.
4. **One variable per run.** Change concurrency or a dependency, never both.
5. **Record the commit SHA, config, container limits, host CPU model, and stub settings** with
   every result. A number without its environment is an anecdote.
6. **Three runs minimum** for headline numbers; report the median and the spread.
7. **Both sides of the wire.** Compare k6's client-observed latency with the gateway's own
   histogram; a large gap means queueing outside the process (accept queue, proxy, generator).

## 4. Scenarios

| ID | Scenario | Shape | Duration | Primary question |
|----|----------|-------|----------|------------------|
| LS-1 | **Smoke** | 10 VUs constant | 1 min | Does the harness work? Runs in CI on every push |
| LS-2 | **Baseline non-streaming** | Ramp 50→1000 VUs | 15 min | Throughput ceiling and overhead (P1, P3) |
| LS-3 | **Baseline streaming** | Ramp to target concurrent streams | 15 min | TTFB overhead, per-stream memory (P2, P4) |
| LS-4 | **Sustained peak** | Constant at 80% of the LS-2 ceiling | 30 min | Is the ceiling sustainable or a burst? |
| LS-5 | **Soak** | Constant at 40% of ceiling | 2–8 h | Memory, goroutine, FD, connection leaks (P5) |
| LS-6 | **Spike** | 50 → 1000 VUs in 10 s, hold 2 min, drop | 5 min | Recovery, queue behavior, breaker false trips |
| LS-7 | **Provider slow** | Stub P99 at 30 s for one provider | 10 min | Do timeouts, breakers, and fallback bound client latency? |
| LS-8 | **Provider failing** | 50% `503` from one of two providers | 10 min | Does fallback keep the success rate high? Does the retry budget cap amplification? |
| LS-9 | **Rate-limited** | Traffic at 3× the configured key limit | 10 min | Clean `429`s; compliant traffic unaffected |
| LS-10 | **Redis removed** | Stop Redis mid-run at steady state | 10 min | Documented degradation holds under load |
| LS-11 | **Postgres removed** | Stop Postgres mid-run | 10 min | Cached auth/registry serve; usage buffers then drops with a counter |
| LS-12 | **Cache-heavy** | 90% repeated identical eligible requests | 10 min | Cache hit latency and upstream offload |
| LS-13 | **Mixed realistic** | 70% non-streaming, 25% streaming, 5% errors; mixed prompt sizes | 30 min | The number to quote as "capacity" |
| LS-14 | **Payload extremes** | 1 KiB, 100 KiB, 1 MiB, 4 MiB bodies | 10 min | Cost of large-body handling; limit enforcement under load |
| LS-15 | **Slow client** | Streaming clients reading at 1 KiB/s | 10 min | Backpressure; bounded memory per stream (J-09) |

LS-1 is the only scenario in the per-push CI job. LS-2, LS-3, LS-8, LS-13 run nightly.
The full suite runs before a release.

## 5. Thresholds

k6 `thresholds` fail a run when violated. Values are the Phase 12 starting targets, taken from
`PROJECT_SPEC §9.1`; they are revised **only** by editing the spec, not by loosening the test.

```javascript
export const options = {
  thresholds: {
    // Gateway overhead (custom metric: total − upstream, reported by the stub via a header)
    'gateway_overhead_ms': ['p(50)<2', 'p(99)<15'],
    // End-to-end with a 100 ms stub upstream
    'http_req_duration{scenario:baseline}': ['p(99)<200'],
    'http_req_failed{scenario:baseline}': ['rate<0.001'],
    // Fallback scenario: client-visible success despite a failing provider
    'http_req_failed{scenario:provider_failing}': ['rate<0.01'],
    // Rate-limit scenario: only 429s, no 5xx
    'checks{check:no_5xx}': ['rate>0.999'],
  },
};
```

Server-side thresholds checked from Prometheus after each run:

| Signal | Threshold |
|--------|-----------|
| `inferroute_usage_dropped_total` | 0 in all scenarios except LS-11 |
| Goroutine count at end vs. baseline | Within 5% after a 60 s drain |
| RSS growth over LS-5 | No positive linear trend beyond noise |
| Open FDs at end vs. baseline | Within 5% |
| `inferroute_retry_budget_exhausted_total` | 0 in LS-2/LS-13; expected > 0 in LS-8 |
| Breaker openings in LS-2 | 0 (a healthy run must not trip breakers) |
| Panics / `error` level logs | 0 in all scenarios |

## 6. Reporting

Each run appends a row to `test/load/RESULTS.md`:

```
| Date | Commit | Scenario | Env | RPS | p50 | p99 | overhead p99 | err % | RSS peak | Notes |
```

Rules:
- A regression greater than 10% on any headline number blocks a release until explained.
- An unmet spec objective becomes a [../KNOWN_ISSUES.md](../KNOWN_ISSUES.md) entry with a task
  ID and a measured number. Silently missing a documented objective is not acceptable; neither
  is quietly editing the objective to match reality.
- Profiles for anomalous runs are committed under `test/load/profiles/<date>-<scenario>/` so a
  later regression can be diffed against them.

## 7. Interpretation guide

| Observation | Likely cause | Where to look |
|-------------|--------------|---------------|
| Throughput plateaus with low CPU | Connection pool or per-provider concurrency cap | `inferroute_provider_inflight`, pool metrics, block profile |
| P99 far above P50 with a stable P50 | Queueing, GC pauses, or lock contention | Block/mutex profile, `go_gc_duration_seconds` |
| Client latency ≫ server-side histogram | Queueing outside the process | Accept queue, generator saturation, container CPU throttling |
| RSS grows in LS-5 | Leak: goroutines, unclosed bodies, unbounded buffer | Heap and goroutine profiles, diff against baseline |
| Errors rise before CPU saturates | Timeout too tight, breaker false-tripping, or pool exhaustion | Breaker state metric, error-kind breakdown |
| Streaming memory scales super-linearly | Per-stream buffering | Heap profile by allocation site |
| Redis latency dominates | Serialized commands on the hot path | `inferroute_redis_command_duration_seconds`, pipelining opportunities |

## 8. Commands

```bash
make load-smoke        # LS-1, ~1 minute, used in CI
```

```bash
make load-baseline     # LS-2 + LS-3 with the stub upstream and pinned limits
```

```bash
make load-soak         # LS-5, long-running; captures periodic heap profiles
```

```bash
make load-all          # full suite; writes rows into test/load/RESULTS.md
```

## 9. Explicit non-goals

- **Not** a benchmark against other gateways. Comparative marketing numbers require identical
  configurations we cannot honestly reproduce.
- **Not** a test of provider performance. That is the provider's characteristic, measured in
  production telemetry.
- **Not** a substitute for functional failure tests. LS-7/LS-8/LS-10/LS-11 confirm that
  behavior proven in integration tests still holds *under load* — they do not replace it.
- **Not** run against production or against real provider accounts. Ever.
