# Threat Model

Status: **Authoritative** (analysis; to be re-reviewed against the built system in Phase 13)
Last updated: 2026-09-01
Controls: [../SECURITY_MODEL.md](../SECURITY_MODEL.md)

Method: assets → trust boundaries → STRIDE per boundary → attacker-goal walkthroughs →
residual risk. Scope is InferRoute itself; provider-side and host-level security are
assumptions (A1–A9 in the security model), not controls we implement.

---

## 1. Assets, ranked

| # | Asset | Why an attacker wants it | Loss impact |
|---|-------|--------------------------|-------------|
| 1 | Provider API credentials | Free inference at the operator's expense; access to the operator's provider account | Direct financial loss, possible account termination |
| 2 | API-key pepper | Forge any client key from a database dump | Total authentication bypass |
| 3 | Client API keys | Impersonate an application; consume its quota and budget | Financial loss, data exposure |
| 4 | Prompt / completion content | Business secrets, PII, credentials pasted into prompts | Confidentiality breach, regulatory exposure |
| 5 | Provider capacity / quota | Denial of service to legitimate users; cost inflation | Availability + financial |
| 6 | Usage and cost data | Competitive intelligence about volumes and models | Confidentiality |
| 7 | Configuration (routes, providers, base URLs) | Redirect traffic to an attacker-controlled endpoint to harvest prompts | Total compromise of confidentiality |
| 8 | Audit log integrity | Hide traces of the above | Loss of accountability |

Assets 1 and 2 are the crown jewels; every control decision favors protecting them.

## 2. Trust boundaries

```mermaid
flowchart LR
    subgraph U["Untrusted"]
        I["Internet"]
    end
    subgraph SP["Semi-trusted"]
        C["Authenticated client apps"]
        O["Operators (admin)"]
    end
    subgraph T["Trusted (private network)"]
        GW["Gateway process"]
        PG[("PostgreSQL")]
        RD[("Redis")]
        M["Internal listener :9464"]
    end
    subgraph E["External, semi-trusted"]
        P["LLM providers"]
    end

    I -->|"B1"| GW
    C -->|"B2"| GW
    O -->|"B3"| GW
    GW -->|"B4"| P
    GW -->|"B5"| PG
    GW -->|"B6"| RD
    I -.->|"B7 must be impossible"| M
```

| ID | Boundary | Primary controls |
|----|----------|------------------|
| B1 | Internet → public listener (unauthenticated) | TLS at ingress, size/rate limits before parsing, no info-leaking health endpoints |
| B2 | Authenticated client → gateway | Key auth, scopes, model allow-list, quotas, strict validation |
| B3 | Operator → admin API | Admin auth (Q4), RBAC, audit log, CSRF/CORS policy |
| B4 | Gateway → provider | URL allow-list, dial-time IP deny-list, no redirects, credential isolation, response size cap |
| B5 | Gateway → PostgreSQL | Private network, least-privilege role, no secrets stored, parameterized SQL |
| B6 | Gateway → Redis | Private network, TTL on everything, key-scoped cache entries |
| B7 | Internet → internal listener | Network policy; separate listener; pprof off by default |

## 3. STRIDE by boundary

### B1 — Internet → public listener

| Threat | Vector | Control | Residual |
|--------|--------|---------|----------|
| **S**poofing | Forged `X-Request-Id` to poison correlation, forged `X-Forwarded-For` | Inbound request ID untrusted by default and pattern-validated; only the configured trusted-proxy hop is honored for client IP | Low |
| **T**ampering | Oversized/malformed body to corrupt parsing | `MaxBytesReader` before parse, depth-limited JSON, fuzz-tested parsers | Low |
| **R**epudiation | Anonymous abuse | Unauthenticated surface is only `/health`, `/ready`; both per-IP rate limited | Low |
| **I**nformation disclosure | Health/error responses leaking versions, dependency status, provider names | `/health` returns minimal data; errors never name providers or echo upstream bodies | Low |
| **D**oS | Slowloris, connection flood, huge bodies, deep JSON | `ReadHeaderTimeout` 5 s, header cap, body cap, depth cap, per-IP limits, ingress-level protection assumed | **Medium** — a determined volumetric attack requires upstream DDoS protection we do not implement |
| **E**levation | Reaching `/v1` or `/admin` without credentials | Auth middleware applied by construction (route table asserts every non-public route is wrapped); test proves every endpoint 401s without a key | Low |

### B2 — Authenticated client → gateway

| Threat | Vector | Control | Residual |
|--------|--------|---------|----------|
| **S**poofing | Setting `user` to another identity; forging `api_key_id` | `user` is telemetry only, never an authz input; identity derives solely from the verified key | Low |
| **T**ampering | Requesting a model outside the allow-list; injecting provider-specific params to reach a different upstream | Server-side allow-list check; `provider_params` restricted to an operator-configured allow-list; clients never influence the outbound URL | Low |
| **R**epudiation | Denying requests that incurred cost | Every request recorded with `api_key_id`, timing, tokens, cost; append-only | Low |
| **I**nformation disclosure | Reading another tenant's cached response; enumerating models; enumerating keys | Cache key includes the scope (`api_key_id`) with a mandatory isolation test; `/v1/models` filtered per key; uniform 401s and a dummy HMAC on the malformed path | **Medium** for cache if `scope: global` is enabled — hence the explicit acknowledgement flag |
| **D**oS | Cost-exhaustion via huge prompts or streams; quota starvation of co-tenants | Per-key rpm/tpm, spend caps, max concurrent streams, body caps, per-provider concurrency caps | **Medium** — a key with a large budget can still exhaust provider capacity shared with other keys |
| **E**levation | Scope escalation; horizontal access to another user's usage | Deny-by-default scopes plus ownership checks; full scope×endpoint test matrix | Low |

### B3 — Operator → admin API

| Threat | Vector | Control | Residual |
|--------|--------|---------|----------|
| **S**poofing | Session/credential theft, CSRF from a browser | Auth mechanism decided in Phase 11 (Q4) with CSRF protection and same-site cookies if sessions are chosen | **Open** until Q4 is resolved — mitigated today by the absence of mutating admin endpoints |
| **T**ampering | Repointing a provider `base_url` at an attacker host to harvest prompts | Startup and admin-time URL allow-list validation; change is audited; dial-time IP deny-list | Medium — an admin with allow-list edit rights is trusted (A4) |
| **R**epudiation | Denying an administrative change | Audit log with actor, before/after, request id; failed audit write fails the mutation | Low |
| **I**nformation disclosure | Reading other users' usage; retrieving a provider credential via the API | Ownership checks; no API ever returns a credential (only `credential_ref`) | Low |
| **D**oS | Expensive admin queries against `requests` | Pagination mandatory, statement timeouts, indexed queries only | Low |
| **E**levation | `member` performing admin actions | Role checks server-side on every handler; matrix test | Low |

### B4 — Gateway → provider

| Threat | Vector | Control | Residual |
|--------|--------|---------|----------|
| **S**poofing | Provider impersonation via DNS hijack or TLS downgrade | HTTPS enforced, system trust store, no `InsecureSkipVerify` (a lint rule forbids it), plaintext only for explicitly allow-listed dev hosts | Low |
| **T**ampering | Malicious/huge response, decompression bomb, malformed SSE | Response byte cap enforced while streaming, bounded decompression, strict normalization, fuzzed SSE parser | Low |
| **R**epudiation | Provider denies serving a request | Per-attempt records with upstream model, timing, tokens, price snapshot | Low |
| **I**nformation disclosure | **Credential leaked in an error message or log** | Adapters never echo upstream bodies to clients; credential type self-redacts; canary test covers upstream error paths | Low, actively tested |
| **I**nformation disclosure | **SSRF: outbound call to an internal address / cloud metadata** | Startup URL allow-list, dial-time resolved-IP deny-list (defeats DNS rebinding), redirects refused, no client control over URLs | Low |
| **D**oS | Provider hangs, causing goroutine/connection exhaustion | Per-attempt timeout, idle timeout for streams, per-provider concurrency cap, breaker | Low |
| **E**levation | Provider response influencing gateway control flow | Responses are data only: never `eval`'d, never used to pick routes, never written to config | Low |

### B5/B6 — Gateway → PostgreSQL / Redis

| Threat | Vector | Control | Residual |
|--------|--------|---------|----------|
| SQL injection | String-built SQL | Parameterized queries only (`pgx`); a lint rule bans query construction via `fmt.Sprintf`; no ORM to hide behavior | Low |
| Credential theft from a database dump | Stolen backup | Only HMAC digests stored; **pepper is not in the database**, so a dump alone cannot forge keys | Low |
| Cached prompt exposure via Redis | Redis exposed or dumped | Private network, TTL ≤ 24 h, key-scoped, disabled by default | Medium if caching is enabled — accepted and documented |
| Redis command injection via key names | Untrusted input in keys | Keys built only by constructors; identifiers are uuids/hashes; no user text in keys | Low |
| Resource exhaustion | Unbounded queries or key growth | Statement timeouts, pagination, every Redis key has a TTL, LRU eviction | Low |

### B7 — Internet → internal listener

Must be structurally impossible. Controls: separate listener and port, never added to public
ingress, `pprof` behind an off-by-default flag, and a deployment checklist item in
[../deployment/production.md](../deployment/production.md). Exposure of `/metrics` leaks model
names, provider names, traffic volumes, and cost — valuable reconnaissance.

## 4. Attacker walkthroughs

### AW-1 — "Get free inference on the operator's account"

1. Obtain a valid client key (leaked repo, compromised client host, or a captured request).
2. Send traffic until the key's quota is exhausted.

Blockers: per-key rpm/tpm, monthly spend cap, model allow-list, and the anomaly signal of a
key exceeding its baseline. Detection: per-key usage dashboards and rate-limit metrics.
Response: revoke the key (effective within the ≤ 30 s cache TTL).
**Residual:** a key with a generous budget can burn that budget before anyone notices.
Mitigation is the spend cap (FR-42), which is why it is a SHOULD for 1.0, not a NICE.

### AW-2 — "Steal the provider credential"

Paths and blockers:
- Read it from the database → **not stored there**.
- Read it from a log or error → self-redacting type + canary test on every output surface.
- Read it from `/admin/v1` → no endpoint returns credentials, only `credential_ref`.
- Read it from a trace attribute → attribute allow-list, canary test.
- Read it from process memory → requires host compromise (A3), out of scope.
- Trick the gateway into sending it to an attacker host → SSRF controls at B4, plus the fact
  that only operators can set base URLs.

**Residual:** an operator with admin rights and allow-list control can exfiltrate by
repointing a provider. Accepted under A4; audited.

### AW-3 — "Read another tenant's prompts"

- Via the response cache → scope prefix makes the key unreachable; mandatory isolation test.
  Enabling `scope: global` intentionally removes this control, which is why it requires an
  explicit acknowledgement flag in config.
- Via logs → content never logged (double-flag guard in production).
- Via the database → content never stored.
- Via error messages → upstream bodies never echoed.
- Via the admin API → ownership checks.

**Residual:** low, unless `cache.scope: global` is enabled without understanding it. The
config flag name exists to force that understanding.

### AW-4 — "Take the gateway down"

- Volumetric flood → per-IP limits and ingress protection (external, assumed).
- Slowloris → header/read timeouts.
- Huge bodies → size caps before parsing.
- Deeply nested JSON → depth cap.
- Provider-induced hang → attempt timeouts, idle timeouts, concurrency caps, breakers.
- Retry storm amplification → retry budget + jitter + breakers.
- Redis/Postgres kill → documented degradation, core proxy keeps serving.

**Residual: medium.** Application-level controls cannot stop a large volumetric attack;
that requires upstream DDoS protection, which the deployment docs state as a prerequisite
rather than pretending we solve it.

### AW-5 — "Forge API keys from a stolen database"

Requires both the digest table **and** the pepper. The pepper lives only in the environment
or a secret file, never in the database, and 190+ bits of secret entropy makes offline
brute force infeasible. If both are stolen, the response is pepper rotation and full key
re-issuance (documented in the runbook) — the reason that procedure exists.

### AW-6 — "Poison routing to a malicious upstream"

Requires editing provider config, i.e. admin access (A4) or config-store write access. Even
then the base URL must pass the allow-list, the change is audited, and dial-time IP checks
apply. A client cannot influence routing beyond choosing a logical model.

## 5. Residual risk register

| ID | Risk | Level | Owner decision |
|----|------|-------|----------------|
| RR-1 | Volumetric DoS is not solved in-application | Medium | Accepted; ingress DDoS protection is a documented deployment prerequisite |
| RR-2 | Admins are fully trusted | Medium | Accepted (A4); mitigated by audit logs only |
| RR-3 | Global-scope cache can share content across keys | Medium | Off by default; requires an explicit acknowledgement flag |
| RR-4 | Rate limiting fails open during a Redis outage | Medium | Accepted; bounded over-admission, observable, alertable |
| RR-5 | Admin auth mechanism undecided | Open | No mutating admin endpoints exist until Q4 is resolved by ADR in Phase 11 |
| RR-6 | Host/container compromise defeats all controls | High impact, out of scope | A3; handled by platform security |
| RR-7 | Provider-side data handling is outside our control | Medium | Documented; per-key model allow-lists let operators constrain data flow |
| RR-8 | Prompt-injection attacks against the *client's* application | Out of scope | InferRoute is content-transparent (N7); it must not "sanitize" prompts |

## 6. Review cadence

| Trigger | Action |
|---------|--------|
| New provider adapter | Re-check B4 controls: URL allow-list, credential isolation, error redaction |
| New endpoint | Add to the auth/authz matrix test; re-check B1/B2 |
| New Redis or Postgres usage | Re-check B5/B6 and update [../design/redis-usage.md](../design/redis-usage.md) |
| New logged field | Re-check redaction; add to the canary test |
| Phase 13 | Full re-review of this document against the implemented system |
| Any security incident | Update the relevant walkthrough and add a regression test |
