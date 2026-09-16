# Troubleshooting

Status: **Authoritative**
Last updated: 2026-09-16
Runbook (alert response): [runbook.md](runbook.md) ·
Local setup: [../deployment/local.md](../deployment/local.md)

Symptom-first diagnosis. The runbook answers "an alert fired, what do I do"; this document
answers "this specific thing is happening and I don't know why". Aimed at developers and
operators, including the case where the reporter is a client with only a `request_id`.

For Windows development, `An Application Control policy has blocked this file` on a newly built
Go executable is diagnosed in [local setup §11](../deployment/local.md#11-troubleshooting-local-setup).
Check the Code Integrity Operational log for event 3077. InferRoute's Windows reference tests run
in CI; do not add test retries or weaken Smart App Control.

---

## 1. Start from a `request_id`

The fastest path from a client complaint to an explanation:

```bash
# 1. The canonical log line for that request
<log-query> request_id="0193f0c1-8a2e-7b3c-9d4e-5f6a7b8c9d0e"
```

```sql
-- 2. The durable record, including per-attempt detail
SELECT r.*, u.provider_id, u.upstream_model, u.prompt_tokens, u.completion_tokens, u.cost_usd
FROM requests r LEFT JOIN request_usage u ON u.request_id = r.id
WHERE r.id = '0193f0c1-8a2e-7b3c-9d4e-5f6a7b8c9d0e';
```

3. Use the `trace_id` from the log line to open the trace and see where the time went.

The canonical line contains `outcome`, `attempts`, `error_kind`, `error_code`, `provider`,
`cache`, and `duration_ms` — usually enough without any further lookup. If a `request_id` yields
**no log line and no row**, the request never reached a handler: look at the ingress/LB, not at
InferRoute.

## 2. Errors clients report

### 2.1 `401 invalid_api_key`

All auth failures return this one code by design ([../api/errors.md](../api/errors.md)); the
distinguishing reason is in our logs only.

| Log reason | Cause | Fix |
|------------|-------|-----|
| `missing_credential` | No `Authorization`/`X-Api-Key` header | Client is not sending it — check for a proxy stripping the header |
| `malformed_key` | Wrong prefix or segment count | Client is using a key from another system, or truncated it |
| `unknown_key_id` | Key never existed or was deleted | Reissue |
| `digest_mismatch` | Right `key_id`, wrong secret | Truncated/whitespace-damaged key; reissue |
| `key_disabled` / `key_revoked` | Deliberately deactivated | Check `audit_logs` for who and when |
| `key_expired` | Past `expires_at` | Reissue |
| `env_mismatch` | `ir_sk_test_*` against a production gateway | Use the right key for the environment |

If clients see `401` while Postgres is down, that is a **bug** — the documented behavior is
`503` on an auth-cache miss during an outage (test B-14). Escalate rather than working around it.

### 2.2 `403`

| Code | Meaning |
|------|---------|
| `insufficient_scope` | Key lacks the scope for that endpoint |
| `model_access_denied` | Model not in the key's `model_allowlist` |

Both are per-key configuration, not fleet problems. Check the key's row.

### 2.3 `404 model_not_found`

Order of checks:
1. Is the id a configured logical model or alias? `GET /v1/models` **with that key** — the list
   is filtered per key, so an operator's view can differ from the client's.
2. Is the model enabled in the active config snapshot? `inferroute_registry_snapshot_age_seconds`
   tells you whether the instance is running stale config.
3. Is it hidden by the key's allow-list? Some deployments return `404` instead of `403` when a
   model's existence is itself sensitive.

### 2.4 `413` / `400 depth_exceeded` / `415`

Limits are enforced **before** parsing ([../SECURITY_MODEL.md §5](../SECURITY_MODEL.md#5-request-limits-abuse-and-dos-resistance)).
Check `inferroute_http_rejected_total{reason}`. If legitimate traffic is being rejected, raise the
limit deliberately in config — do not remove the check.

### 2.5 `429 rate_limit_exceeded`

Read the response headers first: `X-RateLimit-Limit/-Remaining/-Reset` and `Retry-After` state
exactly which budget was exhausted.

| Situation | Explanation |
|-----------|-------------|
| Client is under its own accounting but still limited | tpm is charged on a **pre-request estimate** and reconciled afterwards; a large prompt consumes budget before completion |
| Limit appears higher than configured | Redis is degraded → per-instance limits → up to N× admitted. Check `ratelimit_degraded_total` |
| Limit appears lower than configured | Multiple keys share a user-level limit, or the burst is exhausted and refilling |
| `429` with `Retry-After` far in the future | Provider-origin 429 was translated; check `provider_errors_total{kind="rate_limit"}` |

### 2.6 `402 quota_exceeded`

Monthly spend cap reached. Confirm with the spend query in [runbook.md §11](runbook.md#11-costspike--spend--3-baseline).
Raising a cap is a business decision; do not raise it to clear an alert.

### 2.7 `502 upstream_error` / `upstream_invalid_response`

The gateway reached a provider and could not use the result. Client-facing messages never name
the provider; our logs do.

| `error_kind` | Meaning | Where to look |
|--------------|---------|---------------|
| `upstream_error` | Provider 5xx | Provider status page; `provider_errors_total` |
| `malformed_response` | Unparseable or oversized body | Adapter vs. provider format change — **suspect silent normalization drift** |
| `unknown` | Adapter could not classify | `provider_unclassified_errors_total`; adapter gap, file a task |

`malformed_response` from a previously-working provider usually means the provider changed its
wire format. Capture a sanitized sample, add it as a contract fixture, then fix the adapter.

### 2.8 `503 no_provider_available`

No provider was even attempted. Diagnose with drop reasons — see
[runbook.md §3](runbook.md#3-noprovideravailable--allprovidersunhealthy). During Phase 1 this is
the **expected** response for `/v1/chat/completions`; check the deployed version before treating
it as an incident.

### 2.9 `504 gateway_timeout`

The request deadline expired. `inferroute_request_timeouts_total{stage}` identifies which
deadline. Compare `provider_duration_seconds` with the configured attempt timeout: if the
provider's P99 exceeds the timeout, either the timeout is too tight for that model (long
completions are legitimately slow) or the provider is degraded.

## 3. Streaming problems

| Symptom | Likely cause | Check |
|---------|--------------|-------|
| Client receives nothing, then a JSON error | Failure **before** the first byte — correct behavior | Normal error path; headers are only written once the upstream stream is established |
| Stream stops mid-way, `stream_interrupted` event | Upstream truncated | `stream_broken_total{reason="upstream_truncated"}`; **no retry is possible after flushing** — by design |
| `stream_timeout` event | No chunk within the idle timeout | Provider stalled; compare `provider_ttfb_seconds` and inter-chunk timing |
| No `usage` in the final chunk | `stream_options.include_usage` not set, or the provider does not report it | Request field; then `usage_estimated_total` |
| Chunks arrive in bursts | Buffering by an intermediary proxy | Disable response buffering at the ingress; verify `X-Accel-Buffering: no` where applicable |
| Client hangs after the last chunk | Missing `data: [DONE]` handling in the client, or a proxy holding the connection | Reproduce with `curl -N` |
| Memory grows with concurrent streams | Per-stream buffering | `streams_active` vs. RSS; heap profile; LS-15 |

`curl` is the arbiter — SDKs and proxies add their own buffering:

```bash
curl -N -s localhost:8080/v1/chat/completions -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' -d '{"model":"ir-chat-large","stream":true,"messages":[{"role":"user","content":"hi"}]}'
```

## 4. Routing surprises

| Symptom | Likely cause | Check |
|---------|--------------|-------|
| Traffic not matching configured weights | Health/breaker filtering removed candidates before the strategy ran | `route_candidates_dropped_total` — filters run **before** ordering |
| Round-robin uneven across instances | Redis cursor unavailable → per-instance cursors | `redis_degraded_total{subsystem="rr"}` |
| Requests always hit one provider | `priority` strategy working as configured, or others filtered out | `route_selections_total` by provider |
| A route is never selected | Capability mismatch, `enabled: false`, weight 0, or an unresolvable model | Drop reasons; then the config snapshot |
| Config change had no effect | Instance running a stale snapshot, or the reload failed validation | `registry_snapshot_age_seconds`, `registry_reloads_total{result="error"}` — a failed reload keeps the **previous** snapshot on purpose |
| Different instances behave differently | Mid-rollout, or one instance failed its reload | Compare snapshot age across instances |

## 5. Cost and usage discrepancies

| Symptom | Explanation |
|---------|-------------|
| `requests.cost_usd` ≠ `SUM(request_usage.cost_usd)` | **Expected.** The first is client-attributable; the second includes failed and retried attempts. The delta is retry/fallback waste |
| Cost is 0 for real traffic | `pricing_missing_total` rising, or `usage_source='cached'` (cache hits are genuinely free) |
| Token counts differ from the client's own count | Providers count differently; and `usage_source='estimated'` means we estimated because the provider reported nothing |
| Usage rows missing for recent requests | Async writer lag (buffer depth) or dropped records (`usage_dropped_total`) |
| Dashboard total ≠ database total | Metric counters reset on restart; the database is authoritative for billing |
| Sudden spend increase with flat request count | Larger prompts, a shift to an expensive provider, or lost cache hits |

The database is the system of record for anything financial. Metrics are for trends and alerts;
never reconcile a bill from Prometheus.

## 6. Performance investigation order

Follow it in order; skipping steps produces confident wrong answers.

1. **Is it us or upstream?** `gateway_overhead_seconds` vs. `provider_duration_seconds`. This
   single comparison resolves most latency questions.
2. **Saturation?** `http_inflight_requests`, `provider_inflight` vs. cap, pool gauges for
   Postgres and Redis.
3. **Throttling?** Container CPU throttling metrics. A CPU-limited container shows high latency at
   low apparent utilization — the classic false negative.
4. **GC / memory?** `go_gc_duration_seconds`, `go_memstats_heap_inuse_bytes`, RSS trend.
5. **Dependency latency?** `redis_command_duration_seconds`,
   `postgres_query_duration_seconds{query}`. Anything on the hot path with P99 > 10 ms matters.
6. **Profile.** With `pprof` permitted, 30 s CPU and heap profiles; otherwise reproduce under
   load in staging (`test/load`).
7. **Retry amplification?** `attempts_per_request` — silent retries multiply upstream latency and
   cost while looking like "the provider is slow".

## 7. Startup failures

The gateway fails fast rather than degrading. The message names the field; the cause is usually
one of these:

| Message pattern | Cause |
|-----------------|-------|
| `pepper must be at least 32 bytes` | Secret missing or truncated |
| `pepper appears to be a development value` | Dev pepper in production — refused deliberately |
| `provider base_url not in allowlist` | `INFERROUTE_PROVIDER_URL_ALLOWLIST` missing the host (SSRF control) |
| `insecure provider url` | `http://` without the explicit dev flag |
| `route references unknown provider/model` | Config typo; the path is named |
| `duplicate model id or alias` | Two entries claim the same name |
| `log_prompts: must be false; content logging is forbidden` | Content logging was requested; both content-logging switches must remain false |
| `fake provider not permitted in production` | Test adapter enabled in a production build |
| `migration version mismatch` | Binary and schema disagree — run migrations first |
| `failed to connect to database` | DSN, network, TLS mode, or credentials |

Never work around a startup validation failure by disabling the check. Each one exists because
the alternative is a silent security or correctness hole.

## 8. Deployment-time problems

| Symptom | Cause | Action |
|---------|-------|--------|
| New instances never become ready | Config invalid, registry load failing, or migrations pending | Container logs; `/ready` body |
| Errors spike during a rollout | A migration not backward-compatible, or draining too fast | Roll back; the expand/contract rule exists for exactly this |
| `connection refused` from Postgres after scaling out | Connection budget exceeded | [production.md §4.3](../deployment/production.md#43-sizing-defaults) |
| Old and new instances behave differently | Expected mid-rollout; must be *compatible*, not identical | If incompatible, the change violated the compatibility rule |
| In-flight requests killed on deploy | Grace period shorter than request duration | Raise `INFERROUTE_SHUTDOWN_TIMEOUT` |
| Metrics disappear after deploy | Scrape target or port changed | Prometheus targets page |

## 9. Local development issues

See [../deployment/local.md §11](../deployment/local.md#11-troubleshooting-local-setup) for the
setup table. Additionally:

| Symptom | Cause | Fix |
|---------|-------|-----|
| Tests pass locally, fail in CI | Test depends on machine state, ordering, or timing | Add `t.Parallel()` and `-race` locally; look for a shared fixture or a real clock |
| Integration tests hang | Container not healthy, or a test waiting on a real network call | `docker compose ps`; assert no test performs real network I/O |
| `-race` failure only in CI | A genuine race that CI's timing exposes | Fix the race; never retry the job |
| Migration fails locally | Applied out of order after a rebase | `make db-reset` locally |
| Lint passes locally, fails in CI | Version drift | `.golangci.yml` is shared; align the local binary version |

## 10. When the cause is not obvious

The disciplined path, in order:

1. **Reproduce.** A failure you cannot reproduce cannot be verified as fixed.
2. **Narrow the blast radius.** One key? One model? One provider? One instance? One time window?
   Each answer eliminates whole subsystems.
3. **Read the canonical log line** for a failing `request_id` before theorizing. It usually
   contains the answer.
4. **Compare against a working case.** Identical request, different key/model/provider — the
   difference is the lead.
5. **Check what changed.** Deploy, config reload, provider-side change, traffic shape. Correlate
   with the start time.
6. **Form one hypothesis and test it.** Changing several things at once destroys the evidence.
7. **Do not repeatedly retry a failed approach** — diagnose the root cause first. This is an
   explicit project rule, not just advice.
8. **Write it down.** A new symptom belongs in this document; a new alert-worthy signal belongs
   in [../OBSERVABILITY.md](../OBSERVABILITY.md); an unresolved defect belongs in
   [../KNOWN_ISSUES.md](../KNOWN_ISSUES.md) with a task ID.

## 11. Diagnostic commands

```bash
curl -s localhost:9464/metrics | grep -E '^inferroute_(http_requests_total|circuit_breaker_state|usage_dropped_total)'
```

```bash
curl -s localhost:8080/ready | jq
```

```sql
SELECT date_trunc('minute', created_at) AS m, status, count(*)
FROM requests WHERE created_at > now() - interval '30 minutes'
GROUP BY 1, 2 ORDER BY 1 DESC;
```

```sql
SELECT provider_id, error_kind, count(*) FROM requests
WHERE created_at > now() - interval '1 hour' AND status >= 400
GROUP BY 1, 2 ORDER BY 3 DESC;
```

```bash
redis-cli --scan --pattern 'ir:cb:*' | xargs -I{} redis-cli hgetall {}
```

## 12. Windows tests pass but Go exits with a sharing violation

See the recorded [IR-023 investigation](../deployment/local.md#windows-executable-cleanup-investigation-ir-023).
Distinguish test failures from Go failing to delete its temporary executable after tests finish.
Retaining the work directory can isolate cleanup, but does not prove a fix. Keep the race
detector enabled and capture the lock owner before changing settings; do not rerun until green.
