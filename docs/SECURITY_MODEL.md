# Security Model

Status: **Authoritative**
Last updated: 2026-09-01
Threat analysis: [security/threat-model.md](security/threat-model.md)
Related: [ADR-0006](adr/0006-api-key-storage-hmac-sha256.md)

InferRoute holds credentials for expensive third-party APIs and sits in the path of
potentially sensitive prompt data. Both facts make it a target. This document defines the
controls; the threat model explains what they defend against.

---

## 1. Security assumptions

Stated explicitly, because a control that rests on an unstated assumption is a control that
silently fails.

| # | Assumption | If false |
|---|-----------|----------|
| A1 | TLS is terminated by an ingress in front of InferRoute; the gateway itself may serve plaintext HTTP on a private network | Credentials transit in cleartext. TLS is mandatory in production; the gateway logs a warning at startup if `INFERROUTE_ASSUME_TLS_TERMINATED` is not set. |
| A2 | PostgreSQL, Redis, and the internal listener (`:9464`) are reachable only from the private network | Metrics disclose infrastructure; Redis exposes cached prompts; Postgres exposes key digests |
| A3 | The host and container runtime are not compromised; process memory is trustworthy | Provider credentials and the pepper are readable — game over, and no application control helps |
| A4 | Operators with `admin` role are trusted; they can read usage and manage keys | Insider misuse. Mitigated only by audit logs, not prevented. |
| A5 | Clients are semi-trusted: authenticated but potentially buggy or hostile | Covered by validation, limits, and quotas — this is a designed-for case |
| A6 | Providers are honest but may be compromised or return malicious content | Response bodies are treated as untrusted data: size-capped, never `eval`'d, never rendered as HTML by our components |
| A7 | Prompt content may be sensitive (PII, secrets, proprietary data) | Content is never logged or persisted by default; the response cache is the only place it is stored, TTL-bounded and key-scoped |
| A8 | Secrets are injected via environment or mounted files by a secret manager | Secrets in images or the repo. CI scans for them. |
| A9 | The dashboard is served to trusted operators on a trusted network in 1.0 | Its auth mechanism is deliberately unresolved (Q4) rather than guessed |

## 2. Authentication

### 2.1 Client API keys

Format:

```
ir_sk_{env}_{key_id}_{secret}
     |     |        |
     |     |        +-- 32 chars base62, >=190 bits entropy from crypto/rand
     |     +----------- 8 chars base62, public lookup handle, unique
     +----------------- 'live' | 'test'
```

- The full key is shown **once**, at creation. Only `key_id`, a display prefix, and
  `HMAC-SHA256(pepper, secret)` are stored.
- Lookup is by `key_id` (indexed, O(1)); verification is a constant-time comparison of the
  HMAC digest.
- The pepper comes from `INFERROUTE_API_KEY_PEPPER` (≥ 32 bytes) or
  `INFERROUTE_API_KEY_PEPPER_FILE`. Startup fails if it is missing or too short.
- Why HMAC and not bcrypt/argon2: the secret is 190+ bits of `crypto/rand` output, so there
  is no dictionary to attack and no need for a slow KDF — and a slow KDF on the hottest path
  in the system would cost tens of milliseconds per request. The pepper (not in the database)
  means a database dump alone is not sufficient to forge a key. Full reasoning:
  [ADR-0006](adr/0006-api-key-storage-hmac-sha256.md).
- Rotation: create a new key, migrate clients, revoke the old one. Keys are never mutated in
  place. Pepper rotation requires re-issuing all keys and is documented in the runbook.
- Transport: `Authorization: Bearer <key>`, or `X-Api-Key` for constrained clients. Keys are
  **never** accepted in a query string (they end up in access logs and browser history).

### 2.2 Uniform authentication failures

Every failure mode — missing, malformed, unknown `key_id`, digest mismatch, disabled,
revoked, expired — returns an identical `401 invalid_api_key` body. The reason is logged and
counted, never disclosed. A distinguishable "unknown key" response is a key-enumeration
oracle, and differing latency is a timing oracle: the malformed-key path therefore performs a
dummy HMAC so that rejection cost does not depend on whether the `key_id` existed.

### 2.3 Admin/dashboard authentication

Unresolved (open question Q4), by design. Two candidates — a bootstrap admin key with
scopes, or session cookies with CSRF protection — will be decided by an ADR in Phase 11.
Until then no admin endpoint that mutates state exists. Guessing this now would produce a
half-built auth system, which is worse than none.

## 3. Authorization

Two layers, both enforced server-side on every request.

**Key scopes** (what a credential may do):

| Scope | Grants |
|-------|--------|
| `chat:write` | `POST /v1/chat/completions`, `POST /v1/responses` |
| `models:read` | `GET /v1/models`, `GET /v1/models/{id}` |
| `models:read:detail` | Additionally see which providers back a model |
| `usage:read` | Read own usage via the admin API |
| `admin:*` | Administrative operations (Phase 11) |

**User roles** (who may administer):

| Role | May |
|------|-----|
| `admin` | Manage users, keys, providers, models, routes; read all usage; read audit logs |
| `member` | Manage own keys; read own usage |
| `readonly` | Read own usage |

Rules:
- Deny by default. A request with no matching scope is rejected; there is no implicit grant.
- Resource ownership is checked in addition to scope — `member` with `usage:read` sees only
  their own keys' usage. Scope without an ownership check is a horizontal privilege
  escalation waiting to happen.
- Per-key `model_allowlist` restricts which models a credential may invoke. A model outside
  the list returns `404 model_not_found` when its existence is itself sensitive, `403
  model_access_denied` otherwise.
- The client-supplied `user` field is telemetry only. It is **never** an authorization input.
  Treating a client-controlled string as identity is a trivial impersonation bug.

## 4. Secret handling

| Secret | Source | Storage | Exposure controls |
|--------|--------|---------|-------------------|
| Provider API keys | `providers.credential_ref` → env var or `*_FILE` | Process memory only | Never in DB (`ck_providers_no_secrets`), never logged, never in traces or errors, never returned by any API |
| API-key pepper | `INFERROUTE_API_KEY_PEPPER[_FILE]` | Process memory only | Never logged; length-validated at startup |
| Client key secrets | Generated once, returned once | Never stored (only the HMAC) | Not recoverable, by design |
| Postgres/Redis DSNs | Env | Process memory | Redacted in all diagnostic output |
| IP hashing pepper | `INFERROUTE_IP_PEPPER[_FILE]` | Process memory | Enables correlation without storing addresses |

Rules:
1. Secrets are read once at startup into typed fields. No code reads `os.Getenv` for a secret
   outside `internal/config`.
2. Secret-bearing types implement `String()`/`LogValue()`/`MarshalJSON` to return
   `"[REDACTED]"`. Redaction happens at the type, not at each call site, because call-site
   redaction is forgotten exactly once and that is enough.
3. No secret is ever a metric label, a span attribute, an error message, or a URL component.
4. `.env` files are git-ignored; CI runs secret scanning (`gitleaks`) on every push and blocks
   on a finding.
5. Container images contain no secrets. Compose files reference env vars and ship a
   `.env.example` with placeholder values only.
6. Provider credentials are isolated per provider: a compromised or misconfigured adapter can
   only present the credential it was constructed with. Adapters receive their credential at
   construction and have no access to the config tree.

## 5. Request limits (abuse and DoS resistance)

| Control | Env | Default |
|---------|-----|---------|
| Max body bytes | `INFERROUTE_MAX_BODY_BYTES` | 4 MiB |
| Max header bytes | `INFERROUTE_MAX_HEADER_BYTES` | 64 KiB |
| Max messages | `INFERROUTE_MAX_MESSAGES` | 512 |
| Max tools | `INFERROUTE_MAX_TOOLS` | 128 |
| Max JSON nesting depth | `INFERROUTE_MAX_JSON_DEPTH` | 32 |
| Max upstream response bytes | `INFERROUTE_MAX_UPSTREAM_BYTES` | 16 MiB |
| Request deadline | `INFERROUTE_REQUEST_TIMEOUT` | 120 s (600 s streaming) |
| Read header timeout | — | 5 s |
| Per-key rpm / tpm | key row | 60 / 60 000 |
| Per-IP limit on unauthenticated endpoints | `INFERROUTE_HEALTH_RPM` | 600 |
| Max concurrent streams per key | `INFERROUTE_MAX_STREAMS_PER_KEY` | 100 |

Enforcement order matters: **size limits before parsing, auth before routing, rate limits
before provider work.** Parsing a 4 GiB body to discover the key is invalid is the classic
gateway DoS.

Body limits use `http.MaxBytesReader` (streaming) rather than reading then measuring.
JSON depth is bounded to prevent stack-exhaustion parsing.

## 6. SSRF protection

The gateway makes outbound HTTP calls with operator-supplied URLs — a textbook SSRF surface.

1. Provider `base_url` must match `INFERROUTE_PROVIDER_URL_ALLOWLIST` (comma-separated
   host or host-suffix patterns). A non-matching URL **fails startup**, not the request.
2. Only `https` is permitted, except for explicitly allow-listed hosts when
   `INFERROUTE_ALLOW_INSECURE_PROVIDER_URLS=true` (local development of self-hosted endpoints).
3. Resolved addresses are checked against a deny-list of private and special-use ranges
   (RFC 1918, loopback, link-local `169.254.0.0/16` incl. cloud metadata, `::1`, `fc00::/7`,
   CGNAT `100.64.0.0/10`) unless the host is explicitly allow-listed. The check runs on the
   **resolved IP at dial time** via a custom `DialContext`, which closes the DNS-rebinding hole
   that pre-flight hostname validation leaves open.
4. Redirects are **not followed** on provider calls (`CheckRedirect` returns an error). A
   redirect to `169.254.169.254` is the classic escalation.
5. No client-supplied value ever influences the outbound URL, host, or path. Clients choose a
   *logical model*; operators choose URLs. This is the strongest control and the reason the
   registry indirection exists.
6. Image URLs in multimodal content are passed to the provider as strings and are never
   fetched by InferRoute.

## 7. Log redaction

Never logged, at any level:

- `Authorization` / `X-Api-Key` header values, or any key material
- Provider credentials or the pepper
- Prompt or completion content, tool arguments, tool results
- Raw upstream error bodies (they may echo our credential)
- Full client IP addresses (only `HMAC(ip_pepper, ip)`)
- Database DSNs with credentials

Always logged: `request_id`, `trace_id`, `api_key_id` (the uuid, never the key), `user_id`,
model, provider, upstream model, attempt count, status, error kind and code, durations, token
counts, cost, cache result, route strategy.

Controls:
- A single `slog` handler applies redaction; secret-bearing types redact themselves.
- Content logging is forbidden in every environment. Both `INFERROUTE_LOG_PROMPTS` and
  `INFERROUTE_UNSAFE_ALLOW_PROMPT_LOGGING` default to false; setting either to true fails
  configuration validation. There is no unsafe override (D-65).
- A redaction test suite asserts that a canary secret injected into every input surface
  (headers, body, provider response, error text) appears in **no** log line, metric, span
  attribute, or HTTP response. This test is mandatory and runs in CI.

## 8. Audit logging

Every administrative mutation writes an `audit_logs` row: actor, action, resource, redacted
before/after snapshots, `request_id`, hashed IP, user agent.

- Append-only: the runtime role has `INSERT`/`SELECT` only; no `UPDATE`/`DELETE` statement
  exists in the codebase.
- Snapshots are redacted before insert — an audit log containing a secret is a vulnerability.
- Retention ≥ 400 days; never truncated by the application.
- Failure to write an audit record **fails the mutation**. An unlogged administrative change
  is worse than a rejected one.

## 9. CORS and browser-facing security headers

The `/v1` API is not designed for direct browser use (that would expose keys to end users);
CORS therefore defaults to **disabled**.

| Setting | Default |
|---------|---------|
| `INFERROUTE_CORS_ALLOWED_ORIGINS` | empty (no CORS headers emitted) |
| Allowed methods (when enabled) | `POST, GET, OPTIONS` |
| Allowed headers | `Authorization, Content-Type, X-Request-Id` |
| Exposed headers | `X-Request-Id, X-InferRoute-*, X-RateLimit-*, Retry-After` |
| Credentials | never `Allow-Credentials: true` together with `Origin: *` |
| Wildcard | rejected in production config validation |

Response headers on every response:

```
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
Referrer-Policy: no-referrer
Cache-Control: no-store           (on API responses)
Strict-Transport-Security: max-age=63072000; includeSubDomains   (when TLS is terminated upstream)
Content-Security-Policy: default-src 'none'                       (API responses)
```

The dashboard gets its own CSP, allowing only its own origin for scripts and styles, defined
with the dashboard in Phase 11.

IR-020 implements this public-listener policy. Origin matching is exact; configured non-wildcard
responses add `Vary: Origin`, allowed preflights return 204, and disallowed origins receive no CORS
headers. Request bodies are bounded with the streaming `http.MaxBytesReader` before handlers read
them, and application contexts carry the configured request deadline.

## 10. Data protection

| Data | Retention | Notes |
|------|-----------|-------|
| Prompt/completion content | Not stored, except cached responses (TTL ≤ 24 h, key-scoped) | N6/S3 |
| Request metadata (tokens, cost, model, provider, status) | 90 days default | No content |
| Client IP | Hashed only | Correlation without storage |
| API key secrets | Never stored | HMAC digest only |
| Audit logs | ≥ 400 days | Includes actor identity |

Providers see the prompts — that is inherent to the function. Which provider a given key's
traffic may reach is an operator decision expressible through per-key model allow-lists,
which is the control for "this data must not leave region X".

## 11. Dependency and supply-chain security

- `go.sum` committed; builds are reproducible; `GOFLAGS=-mod=readonly` in CI.
- `govulncheck` and `npm audit` gate CI; high/critical findings block merges.
- Container images scanned (Trivy) in CI; base images pinned by digest and rebuilt weekly.
- Dependency additions require justification in the PR — each one is attack surface and
  maintenance debt. Prefer the standard library.
- Images run as a non-root user with a read-only root filesystem and no shell (distroless).

## 12. Security testing requirements

Every control above has a test. See [testing/test-matrix.md](testing/test-matrix.md) §Security.

| Area | Test |
|------|------|
| Auth bypass | Every endpoint without credentials → 401; no endpoint reaches a provider unauthenticated |
| Enumeration | Unknown `key_id` and wrong secret are indistinguishable in body and (statistically) in timing |
| Authorization | Full scope × endpoint matrix; ownership checks for cross-user access |
| Redaction | Canary secret in every input surface appears in no output surface |
| SSRF | Disallowed base URL fails startup; a provider host resolving to a private IP is refused at dial; redirect to metadata IP is refused |
| Limits | Oversized body, deep JSON, too many messages/tools each rejected before parsing/routing |
| Rate limits | Enforced per key; not bypassable by changing `user`, IP, casing, or path |
| Injection | Fuzz all parsers (JSON body, SSE, key format); no panic, no unbounded allocation |
| Headers | Security headers present; CORS wildcard rejected in production config |
| Audit | Every mutating admin endpoint produces exactly one audit row; a failed audit write fails the mutation |
| Secrets | Repository and image scans find no secret; `providers` table rejects secret-like config keys |

## 13. Incident response (outline; expanded in Phase 13)

1. **Suspected client key compromise** — revoke the key (`revoked_at`), verify effect within
   the cache TTL, review that key's `requests` rows for anomalies, notify the owner.
2. **Suspected provider credential compromise** — rotate at the provider, update the secret
   store, restart or `SIGHUP` instances, audit `request_usage` for unexplained spend.
3. **Suspected pepper compromise** — all key digests must be considered forgeable: rotate the
   pepper and re-issue every key. This is the highest-severity case; it is why the pepper is
   not in the database.
4. **Data exposure via logs** — identify the code path, ship a fix, purge the affected log
   store, add the case to the redaction test suite so it cannot recur.

Full procedures, contacts, and severity definitions land in
[operations/runbook.md](operations/runbook.md) during Phase 13/14.
