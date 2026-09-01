# Caching

Status: **Authoritative** (design contract; code does not exist yet — Phase 9)
Last updated: 2026-09-01

InferRoute caches **whole responses to identical deterministic requests**. Nothing else.
The purpose is to avoid paying a provider twice for the same answer, not to be clever.

Default state: **disabled.** Caching changes observable behavior (a cached response is not
freshly generated), so it is opt-in per API key and per logical model.

---

## 1. What is and is not cached

| Cached | Not cached |
|--------|-----------|
| Successful non-streaming chat completions that meet every eligibility rule below | Streaming responses (Phase 9 scope decision; revisit only with an ADR) |
| — | Any non-2xx response (never negative-cache: a 429/500 must not be replayed) |
| — | Responses to requests with `tools`/`tool_choice` (tool results are side-effect-bearing) |
| — | Non-deterministic requests (`temperature` > 0 without `seed`) |
| — | `n > 1` (rejected in 1.0 anyway) |
| — | Requests whose key or model has caching disabled |
| — | Anything where the response was itself served from cache (no re-write) |

## 2. Eligibility rules

A request is cache-eligible only if **all** hold:

1. `stream == false`
2. `n == 1` (or absent)
3. `tools` and `tool_choice` are absent
4. Determinism: `temperature == 0` **or** (`seed` is set **and** the route's model declares
   `seed` capability)
5. Caching is enabled for the API key **and** for the logical model
6. Total canonical request size ≤ `INFERROUTE_CACHE_MAX_REQUEST_BYTES` (default 256 KiB)
7. Expected response size ≤ `INFERROUTE_CACHE_MAX_ENTRY_BYTES` (default 512 KiB) — checked
   at write time, not at lookup

Rule 4 is the important one. Caching a `temperature=0.7` response makes the gateway silently
non-random, which breaks sampling-dependent applications in ways that are extremely hard to
debug. `temperature=0` is not perfectly deterministic upstream either, but the client has
already declared it wants the most likely answer.

Response header always reflects the outcome: `X-InferRoute-Cache: hit | miss | bypass`
(`bypass` = ineligible or cache unavailable). Clients can therefore always tell.

## 3. Cache key

```
cache_key = "cache:v1:" + scope + ":" + hex(sha256(canonical_payload))
```

`scope` (privacy boundary, see §4):
- `k:<api_key_id>` — default
- `u:<user_id>` — when `cache.scope: user`
- `g:<model_id>` — when `cache.scope: global` (explicit opt-in only)

`canonical_payload` is a deterministic serialization of exactly the fields that affect the
generated content:

**Included:** logical model id, resolved upstream provider + model¹, messages (roles,
ordered content parts, names, tool_call ids), `max_tokens`, `temperature`, `top_p`, `seed`,
`stop` (sorted), `presence_penalty`, `frequency_penalty`, `response_format`, allow-listed
`provider_params`, and the cache-format version.

**Excluded:** `request_id`, `user`, `stream`/`stream_options`, `metadata`, API key, headers,
timestamps, `X-Request-Id`, anything not affecting generation.

¹ Including the resolved provider+model in the key means a fallback to a different provider
does not serve the other provider's cached answer. This trades hit rate for correctness,
deliberately: two providers' outputs for the same prompt are different artifacts.

Canonicalization rules (all mandatory, all tested):
- JSON object keys sorted lexicographically; no insignificant whitespace
- Absent optional fields omitted entirely (never emitted as `null` or `0`)
- Floats formatted with a single fixed representation (shortest round-trip, `-0` normalized to `0`)
- Strings NFC-normalized; no case folding
- `stop` array sorted; `messages` order preserved (order is semantic)
- The version prefix (`v1`) is bumped whenever canonicalization changes, which invalidates
  all old entries by construction rather than by a migration

## 4. Scoping and privacy

Prompts and completions are user data. A cache is a place where one tenant can read another
tenant's data if scoping is wrong.

| Scope | Key prefix | Sharing | When to use |
|-------|-----------|---------|-------------|
| `key` (**default**) | `k:<api_key_id>` | None | Always, unless there is a specific reason not to |
| `user` | `u:<user_id>` | Between keys owned by one user | Multiple services, one owner |
| `global` | `g:<model_id>` | Across all callers | Only for provably non-sensitive shared workloads, enabled explicitly per model with an operator acknowledgement in config |

Requirements:
- Cross-scope reads are impossible by construction (the scope is inside the key).
- An explicit integration test proves key A can never read an entry written by key B under
  the default scope (Phase 9 acceptance criterion).
- Entries store no credential and no principal beyond the scope identifier already in the key.
- Enabling `global` scope requires `cache.acknowledge_shared_content: true` in config;
  otherwise startup fails. Making the operator type it is the point.

## 5. Storage

Redis, `cache:v1:*` namespace.

| Property | Value |
|----------|-------|
| Value format | Compressed (gzip) JSON of the normalized response + metadata |
| Metadata | `cached_at`, `provider`, `upstream_model`, `usage` (original token counts), `cost_usd` (original), `format_version` |
| TTL | `INFERROUTE_CACHE_TTL`, default 300 s; per-model override; hard max 24 h |
| Eviction | Redis `maxmemory-policy allkeys-lru` — the cache must be safe to lose entirely |
| Write path | Fire-and-forget via a bounded worker pool (default 8); never blocks the response |
| Read timeout | `INFERROUTE_REDIS_TIMEOUT` (50 ms); on timeout → `bypass` |
| Size guard | Entries above `CACHE_MAX_ENTRY_BYTES` are not written; `cache_skipped_total{reason="too_large"}` |

There is no in-process L1 cache in Phase 9. It would add a second consistency domain and a
second invalidation problem for a saving of ~1 ms on a path already dominated by provider
latency. If Phase 12 shows Redis lookups matter, propose it with an ADR and measurements.

## 6. Accounting for cache hits

A cache hit must not corrupt usage or cost data.

- A `requests` row **is** written, with `outcome='cache_hit'`, `provider=NULL`,
  `attempts=0`, and the served latency.
- `request_usage` records the original token counts with `usage_source='cached'` and
  `cost_usd = 0` — the tokens were consumed once, and once only, at write time.
- Reporting must be able to answer both "tokens delivered" (including cached) and "tokens
  paid for" (excluding cached). That is why `usage_source` exists and why cached cost is 0
  rather than the original cost.
- Cache hits **do** consume the requester's rate limit (they are still requests) but **do
  not** consume `tokens_per_minute` against provider capacity — configurable, defaults to
  counting tokens so a client cannot bypass its quota by repeating identical requests.
- Cache hits count toward spend caps at zero cost.

## 7. Invalidation

There is no per-entry invalidation API, on purpose. Prompts are immutable inputs; the only
reasons an entry becomes wrong are model/route changes and format changes.

| Trigger | Mechanism |
|---------|-----------|
| TTL expiry | Redis TTL |
| Route or upstream model change | The provider + upstream model are part of the key, so old entries become unreachable |
| Canonicalization or response-format change | Bump `cache:v1` → `cache:v2` |
| Operator flush | `redis-cli --scan --pattern 'cache:v1:*' | xargs redis-cli DEL` (documented in the runbook; never `FLUSHDB`) |
| Key revocation | Entries become unreachable (scope prefix contains `api_key_id`); TTL reclaims them |

A background scan-and-delete admin endpoint is FUTURE and needs a rate-limited design; a
naive `KEYS` on a production Redis is an outage.

## 8. Metrics

| Metric | Type | Labels | Meaning |
|--------|------|--------|---------|
| `inferroute_cache_lookups_total` | counter | `result` = `hit`/`miss`/`bypass`/`error` | Lookup outcomes; hit ratio = hit/(hit+miss) |
| `inferroute_cache_writes_total` | counter | `result` = `ok`/`skipped`/`error` | Write outcomes |
| `inferroute_cache_skipped_total` | counter | `reason` | Why an eligible-looking response was not stored |
| `inferroute_cache_entry_bytes` | histogram | — | Stored entry sizes (compressed) |
| `inferroute_cache_operation_duration_seconds` | histogram | `op` = `get`/`set` | Redis latency for cache ops |
| `inferroute_cache_saved_cost_usd_total` | counter | `model` | Cost avoided by hits (from stored original cost) |

`cache_saved_cost_usd_total` is the metric that justifies the feature's existence. If it
stays near zero in production, caching should be turned off rather than tuned.

## 9. Other caches in the system (do not confuse these)

| Cache | Where | Purpose | TTL | Notes |
|-------|-------|---------|-----|-------|
| Response cache | Redis | Avoid duplicate provider calls | 300 s | This document |
| API key cache | In-process | Avoid a Postgres read per request | 30 s | Invalidated on local mutation; bounded staleness is documented in `PROJECT_SPEC` R4 |
| Registry snapshot | In-process | Lock-free model/route resolution | until reload | Immutable, atomically swapped |
| Provider health state | In-process + Redis | Routing filter | probe interval | Not a cache of responses |
| HTTP connection pools | In-process | Reuse TLS connections | — | `net/http` transport tuning |

Only the first is "the cache". Using the same word for all five is how systems get two
competing cache layers, so the vocabulary is fixed here.

## 10. FUTURE — not to be implemented

| Item | Blocked on |
|------|-----------|
| Semantic / embedding-similarity cache | Needs an embedding model call in the request path, a similarity threshold policy, and a correctness story for "close enough" answers. Own ADR required. |
| Streaming response caching (replaying stored chunks) | Needs a chunk-storage format and TTFT semantics; only worth it if measured hit rates justify it. |
| Prompt-prefix cache coordination with providers | Provider-specific; belongs in adapters, needs per-provider design. |
| Cross-provider cache sharing | Explicitly rejected: different providers produce different artifacts. |
| Cache warming / precomputation | No use case yet. |

## 11. Test expectations (Phase 9)

| Test | Assertion |
|------|-----------|
| Canonicalization | Reordered JSON keys, added whitespace, and `null` optional fields all produce the same key; changing any semantic field changes it |
| Float formatting | `1.0`, `1`, `1.00` produce the same key; `-0` == `0` |
| Eligibility matrix | Every rule in §2 independently produces `bypass` |
| Hit path | Second identical request returns the identical body, `X-InferRoute-Cache: hit`, zero provider calls |
| Scope isolation | Key B cannot read key A's entry (default scope) — mandatory |
| Global scope guard | `scope: global` without the acknowledgement flag fails startup |
| No negative caching | 429/500/502 responses are never stored |
| TTL | Entry is gone after TTL expiry |
| Redis down | Lookup and write both degrade to `bypass`, request succeeds, `cache_lookups_total{result="error"}` increments |
| Oversized response | Not stored, `cache_skipped_total{reason="too_large"}` increments, response still returned |
| Accounting | Hit produces a `requests` row with `outcome='cache_hit'`, `cost_usd=0`, `usage_source='cached'` |
| Non-blocking write | Response latency with cache writes enabled is statistically indistinguishable from writes disabled |
| Provider in key | After a route change to a different provider, the old entry is not served |
