# Decisions

Status: **Authoritative index**
Last updated: 2026-09-01
Formal records: [adr/](adr/) · Open questions: [PROJECT_SPEC.md §12](PROJECT_SPEC.md)

This file is the **index and log of every decision that constrains future work**. Significant,
hard-to-reverse decisions get a full [ADR](adr/README.md); smaller but still binding decisions are
recorded inline in §2 rather than being spread through prose where nobody will find them.

Rules:

- A decision that is not written down here or in an ADR **does not exist**, and the next person is
  free to decide differently. That is exactly the rework this project is structured to avoid.
- Decisions are **never edited in place** once `Accepted`. They are superseded by a new record that
  states what changed and why.
- Inventing an API, interface, table, environment variable, or provider behavior without recording
  the decision is prohibited ([AGENTS.md](../AGENTS.md)).

---

## 1. Architecture Decision Records

| ADR | Title | Status | Constrains |
|-----|-------|--------|-----------|
| [0001](adr/0001-use-go-for-the-gateway.md) | Use Go for the gateway | Accepted | All backend code, dependency policy, deployment shape |
| [0002](adr/0002-openai-compatible-api-as-the-contract.md) | OpenAI-compatible API as the external contract | Accepted | Every endpoint, error shape, and field name; SDK compatibility tests |
| [0003](adr/0003-provider-adapter-abstraction.md) | Provider adapter abstraction with normalized types | Accepted | Every adapter; where retries and classification live |
| [0004](adr/0004-postgres-system-of-record-redis-ephemeral.md) | PostgreSQL is the system of record; Redis holds ephemeral state only | Accepted | Schema, Redis key policy, degradation behavior |
| [0005](adr/0005-composable-routing-pipeline.md) | Composable filter + strategy routing pipeline, decided once per request | Accepted | Router, strategies, fallback, explainability |
| [0006](adr/0006-api-key-storage-hmac-sha256.md) | API keys stored as HMAC-SHA256 digests with a server pepper | Accepted | Auth path, key format, rotation and compromise procedures |
| [0007](adr/0007-otel-tracing-prometheus-metrics.md) | OpenTelemetry for traces, Prometheus for metrics | Accepted | Instrumentation, dashboards, alerting |
| [0008](adr/0008-repository-layout-and-module-boundaries.md) | Single Go module, `internal/` layout, one-way dependencies | Accepted | Package structure, `depguard` rules |
| [0009](adr/0009-initial-provider-adapters.md) | Initial provider adapters | Accepted (targets updated by ADR-0013 and ADR-0014) — IR-005 | Which two adapters Phase 2 ships; contract fixtures |
| [0010](adr/0010-configuration-authority.md) | PostgreSQL becomes registry authority after YAML bootstrap | Accepted | Registry loading, reload semantics, Phase 7 scope |
| [0011](adr/0011-token-estimation.md) | Bounded text heuristic with mandatory estimate labeling | Accepted | Usage accuracy, `usage_source` labeling, tpm limiting |
| [0012](adr/0012-apache-2-license.md) | Apache License 2.0 for the project | Accepted | Distribution and contribution terms; which dependency licenses are acceptable |
| [0013](adr/0013-gemini-verification-model.md) | Gemini verification model | Accepted | IR-034 and IR-040 |
| [0014](adr/0014-compatible-verification.md) | Generic adapter verification | Accepted | IR-035 |

The remaining `Proposed` record must be decided before the work it constrains starts. It is tracked
as a Phase 0 task; concrete provider adapters may not be built around an assumed answer. ADR-0012 is
numbered after it because ADR numbers are permanent and 0009–0011 were already reserved when the
license was decided.

## 2. Recorded decisions that do not need an ADR

Binding, but narrow enough that a table entry is the right weight. Each was a real choice with a
real alternative.

### 2.1 Project and process

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-01 | Project name is **InferRoute**; task IDs are `IR-###` | The working directory and the owner's instruction | "NexusAI" appeared in the initial brief and is treated as stale template text — flagged for override |
| D-02 | `TASKS.md` is the single source of truth for status; `IMPLEMENTATION_PLAN.md` for scope | One place to look, and status churn does not touch scope text | Status in the plan (merge conflicts, drift) |
| D-03 | Phases 0–6 fully decomposed; 11–15 deliberately coarse | Decomposing Phase 15 now would invent detail we do not have | Full decomposition up front (fiction) |
| D-04 | Documentation is written before implementation and updated in the same PR as code | Prevents the "docs later" debt that makes documents untrustworthy | Docs at the end of a phase |
| D-05 | Task IDs are permanent and never reused, even when withdrawn | Historical references in commits and incidents stay resolvable | Renumbering |
| D-06 | The Go module path is plain `inferroute`, with no hosting prefix | The repository is not yet published, and a wrong prefix would be baked into every import line in the tree. A rename later is one `go mod edit -module` plus a mechanical import rewrite | `github.com/<owner>/inferroute` — would require inventing an owner (KI-007) |
| D-07 | One lint command, one pinned version: `golangci-lint run` from the version in the `Makefile` | It runs the linters, the `govet` checks, and the formatter check, so there is exactly one thing to keep in sync with CI. A floating version turns an unrelated commit red the day the linter adds a check | Separate `go vet` and `gofumpt -l` steps (three ways to disagree), or `@latest` |
| D-08 | `internal/store` may import the domain packages whose interfaces it implements; those packages may never import `store` | Interfaces are declared by the consumer, so `auth` owns the repository interface and `store` satisfies it. The opposite direction is an import cycle | A `store`-owned interface package that everything imports (inverts the dependency and leaks SQL shapes upward) |
| D-09 | The GitHub repository is `inferroute`, described and tagged for what is **built**, not what is planned | A description that advertises routing, caching, and cost tracking before Phase 4 is a false claim in the most public place in the project | A feature-list description written from `ROADMAP.md` |

### 2.2 API surface

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-10 | Reject unknown JSON fields on client input | A client typo fails loudly instead of being silently ignored; documented deviation from OpenAI | Silent ignore (OpenAI-like, but hides bugs) |
| D-11 | Distinguish absent from zero using pointer scalars | `temperature: 0` and no `temperature` must reach a provider differently | Value types with sentinel defaults |
| D-12 | `/v1/responses` implements a **stateless subset**; `store` and `previous_response_id` return `unsupported_parameter` | Server-side conversation state is a different product; silent ignore would corrupt client expectations | Silently accepting and ignoring the fields |
| D-13 | One `401 invalid_api_key` for every authentication failure mode | A distinguishable "unknown key" is a key-enumeration oracle | Specific messages per failure |
| D-14 | `X-InferRoute-*` response headers expose provider, model, attempts, cache | Debuggability for clients without breaking OpenAI compatibility | Extra JSON fields (would break strict SDK parsers) |
| D-15 | Client-supplied `user` is telemetry only, never an authorization input | It is unauthenticated client input | Treating it as a tenant identifier |

### 2.3 Reliability

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-20 | **Full** jitter on backoff, not equal or decorrelated jitter | Synchronized retries across instances turn a provider blip into a retry storm | Equal jitter (still clusters) |
| D-21 | `MAX_ATTEMPTS=3` total, ≤1 retry on the same provider, then fall back | Bounds worst-case latency and cost while still surviving a single bad instance | Unbounded or per-provider retry counts |
| D-22 | Retry budget of 20% of request volume | A global cap makes a retry storm structurally impossible, not just unlikely | Per-request limits only |
| D-23 | The circuit breaker is keyed **per provider**, not per route or per model | One model's traffic protects every other model using that provider | Per-route breakers (slow to trip, N× state) |
| D-24 | Health probes and breakers are independent signals | They measure different things (synthetic vs. real); their disagreement is diagnostic | Deriving health from breaker state |
| D-25 | The router is invoked **exactly once** per request; fallback walks a pre-computed list | Re-selection mid-request is unexplainable and can bypass filters | Re-running selection per attempt |
| D-26 | No retry or fallback after the first response byte is flushed, enforced by a writer flag | Duplicated tokens the client already received is corruption, not a retry | Best-effort convention |
| D-27 | Rate limiting **fails open** when Redis is unavailable; per-instance limits apply | Availability over precision for a protective control; the alternative is a total outage | Fail closed |
| D-28 | Auth **fails closed** on cache miss during a Postgres outage, returning `503` not `401` | A wrongful `401` tells a client their key is invalid, which is worse than an honest outage | Fail open (security hole) or `401` (lies) |

### 2.4 Data and storage

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-30 | No ORM; hand-written parameterized SQL with named queries | Predictable plans, reviewable queries, no hidden N+1 | GORM / sqlc-style generation |
| D-31 | Monthly declarative partitions for `requests` and `request_usage` | Retention becomes `DETACH`+`DROP` instead of a mass `DELETE` | Single large tables |
| D-32 | `text` + `CHECK` constraints instead of PostgreSQL enums | Adding a value is a cheap migration, not a type alteration | Native enums |
| D-33 | `numeric(18,8)` for money; never floating point | Financial arithmetic must be exact | `double precision` |
| D-34 | Prices are snapshotted onto each usage row | Historical cost must not change when a price changes | Joining to a live price table |
| D-35 | Two database roles: `inferroute_migrate` (DDL) and `inferroute_app` (DML only) | The application cannot alter its own schema at runtime | One superuser role |
| D-36 | Usage is written asynchronously through a bounded buffer, and overflow is **counted, never silent** | Billing writes must not add latency to responses, but data loss must be visible | Synchronous writes (latency) or unbounded buffers (OOM) |
| D-37 | No distributed locks in Redis | Correct distributed locking is subtle; every place tempted to use one has a lock-free design | Redlock-style locking |
| D-38 | Every Redis key has a TTL, produced only by `keys.go` constructors | Prevents both key leaks and prefix sprawl | Ad-hoc key strings |
| D-39 | Keep request/usage monthly partitions for at least 90 days, archive and verify before drop, and retain append-only audit logs for at least 400 days and indefinitely by default; the deployment operator owns the monthly verification | Whole-partition retention stays cheap without silently losing accounting or audit evidence | Row-level deletes, unverified drops, or application-managed audit deletion |

### 2.5 Security

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-40 | HMAC-SHA256 + pepper for key digests, not bcrypt/argon2 | Keys are 256-bit random values, so brute force is already infeasible; per-request adaptive hashing would add latency to every call | argon2id (correct for human passwords, wrong here) — see ADR-0006 |
| D-41 | A dummy HMAC is computed on unknown-key paths | Removes the timing oracle distinguishing "unknown key" from "wrong secret" | Early return |
| D-42 | SSRF protection checks the **resolved IP at dial time**, and refuses redirects | Pre-flight hostname checks leave DNS rebinding open; redirects are the classic hop to a metadata endpoint | URL string validation |
| D-43 | Prompt and completion content is never logged or placed in spans; no unsafe flag makes it default | Privacy is a design property, not a configuration option | Debug-level content logging |
| D-44 | `audit_logs` is append-only and exempt from retention deletion | An audit trail that can be trimmed is not an audit trail | Uniform retention |
| D-45 | Production configuration validation **refuses to start** on unsafe values | A warning in a log nobody reads is not a control | Warn and continue |

### 2.6 Observability

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-50 | Metrics and `pprof` bind to an internal listener (`:9464`) only | Operational surface is not public surface | Same port with path-based restriction |
| D-51 | One canonical `info` log line per request, with a frozen field set | Makes log-based diagnosis and aggregation reliable | Multiple ad-hoc lines per request |
| D-52 | `api_key_id` is a **log field and database column, never a metric label** | Unbounded cardinality would kill Prometheus | Per-key metrics |
| D-53 | Liveness (`/health`) checks nothing but the process | A dependency-checking liveness probe converts a partial outage into a total one by restarting healthy instances | Deep health checks |
| D-54 | `requests.cost_usd` (client-attributable) and `SUM(request_usage.cost_usd)` (all attempts) are both kept and expected to differ | The difference *is* retry/fallback waste, which is worth measuring | A single cost figure |

### 2.7 Repository verification

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-60 | Gitleaks inherits all default rules and allows only the exact truncated SDK example `ir_sk_live_a1b2c3d4_...` for the generic API-key rule | IR-004 verification found this literal placeholder in existing documentation history; it cannot authenticate | Ignoring a whole file, commit, or key prefix would hide real credentials |
| D-61 | Hasnat Khan (`@HasnatKhan010`) is the sole contributor; completed tasks are pushed individually with owner attribution and no automation co-author trailers | Explicit owner instruction on 2026-09-02; authenticated GitHub login and existing Git identity agree | Bot attribution or an invented second reviewer; rewriting historical authorship |
| D-62 | CI uses SHA-pinned actions, Go 1.27.0, read-only repository permissions, and the same Makefile targets as local verification; security tools are pinned there to govulncheck v1.7.0 and Gitleaks v8.30.1 | IR-021 makes existing checks reproducible without exposing write credentials to pull requests | Floating action/tool versions and separate CI-only checks |
| D-63 | Coverage checks use the Go statement profile: at least 80% overall and 90% for each package within router, reliability, provider, auth, and usage; no-statement packages do not invent coverage | Enforces the existing testing policy with one local/CI command; malformed or empty profiles fail | Rounded report percentages or unchecked uploaded reports |

### 2.8 Configuration bootstrap (IR-011)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-64 | Canonical shutdown setting is `INFERROUTE_SHUTDOWN_TIMEOUT`, default 120 s, at least the non-streaming request timeout | Existing documents required 30 s to cover 120 s; correct that contradiction before the first implementation | A second `SHUTDOWN_GRACE` name or disabling the deadline invariant |
| D-65 | Both content-logging switches must remain false in every environment | Enforces AGENTS.md and D-43; removes contradictory unsafe-override prose before implementation | Allowing development or acknowledged production prompt logging |
| D-66 | Runtime YAML is a single flat mapping of the supported snake_case fields in the local deployment guide; flags use kebab-case, environment uses `INFERROUTE_` plus upper snake case; `-config` selects the file and `-check-config` validates without serving | One field catalogue keeps precedence and validation consistent; settings for later phases are added by their owning tasks | Implementing future registry, provider or storage configuration prematurely |
| D-67 | Use `go.yaml.in/yaml/v3` v3.0.5 for YAML syntax only; reject unknown/duplicate fields, aliases, nulls, nested values and multiple documents; config files are capped at 1 MiB and secret files at 4 KiB | The stdlib has no YAML parser. YAML.org's stable v3 receives security fixes; its MIT/Apache-2.0 licensing is compatible. Own typed scalar parsing avoids YAML implicit boolean surprises | A home-grown YAML parser or the current v4 release candidate; revisit v4 when stable |
| D-68 | Loader takes context and injected environment/file access; CLI arguments are parsed against the same field catalogue without echoing input. `Secret` exposes values only through explicit `Reveal`, and redacts formatting, structured logs, JSON and text marshaling | Configuration loads before logging and must not leak on malformed values, unknown keys or file errors. Secret sources are environment or `_FILE`, mutually exclusive, never YAML or flags | Logging raw parse errors, dumping config values or permitting command-line credentials |
| D-69 | Peppers are optional until authentication (IR-070), but supplied values must be at least 32 bytes and production rejects `dev-only` values; `ValidatePeppers` supplies the required-secret hook now | Phase 1 defaults remain usable without implementing authentication; the later startup gate has one implementation | Requiring unused credentials to validate the Phase 1 skeleton |
| D-70 | Batch the current Phase 1 continuation into a phase PR, while retaining task-sized commits, per-task verification and checkpoint pushes | Owner instruction on 2026-09-03: focus on implementation and prepare the proper PR at the end | Interrupting implementation with a separate PR for every task; skipping individual task gates |

### 2.9 Logging bootstrap (IR-012)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-71 | The logger factory takes validated config, a writer and an injected `Now` function; request contexts carry their logger, and `StartRequest` returns a once-only completion handle | Keeps time/output deterministic and gives request owners one completion path, ready for IR-013/IR-014 wiring | A global logger, call-site time reads, or independently emitted completion lines |
| D-72 | The redaction handler allows only documented metadata names and stable event messages; unknown names/messages, arbitrary objects and raw error values are redacted. Metadata strings are bounded to 512 bytes. Sensitive values must still use `Secret`, and callers must never put content into a metadata field | A key-name denylist alone misses new body/credential shapes. Handler protection covers `With`, groups and records before serialization | Serializing arbitrary maps/structs, forwarding exception strings, or permitting dynamic event text |
| D-73 | Request completions are always INFO and bypass the ordinary level threshold; the once-only handle returns a write error without retrying. Unavailable usage/cost/overhead fields are null | The canonical request record is required even when ordinary logging is set to warn/error; zero would invent measured usage | Filtering the forensic record, emitting duplicates, or advertising unavailable measurements |
| D-74 | Phase 1 log outcomes distinguish `success`, `client_error`, `no_provider` and `internal_error` from status and canonical error code | An internal gateway failure must not be mislabeled as failed provider attempts; later phases extend the classifier when their outcomes exist | A generic undocumented `error` value or labeling every 500 as `all_failed` |

### 2.10 HTTP bootstrap (IR-013)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-75 | Server construction accepts explicit public/internal handlers, shared readiness, logger, optional flush hook and shutdown-context factory. Both sockets bind before serving; cancellation marks draining before listener shutdown, drains both servers within one budget, then flushes | Tests can control deadlines without sleeps; signal cancellation must not cancel in-flight request contexts before their grace period. The bounded shutdown context deliberately detaches from the canceled process context | Partially serving after the second bind fails, immediate request cancellation on SIGTERM, or resetting the grace budget per listener |
| D-76 | Both servers use 5 s ReadHeaderTimeout, 60 s IdleTimeout, configured request timeout for ReadTimeout/WriteTimeout, and configured MaxHeaderBytes; forced shutdown closes both servers and cancels request contexts | Bounds Phase 1 non-streaming connections; application deadlines remain IR-020 and streaming timeout changes remain Phase 9 | Unbounded reads/writes or implementing streaming prematurely |
| D-77 | Use Prometheus client_golang v1.23.2 (Apache-2.0), the latest release compatible with the Go 1.23 minimum; register Go/process collectors plus the documented build/start gauges in a private registry | ADR-0007 requires Prometheus; the stdlib supplies no Prometheus collector implementation. v1.24.1 requires Go 1.25, so it would silently break the declared minimum | Raising the Go minimum incidentally, hand-writing metrics encoding or using the global registry |
| D-78 | Bootstrap `/ready` returns only ready/not_ready from the shared readiness gate; default is not ready until IR-018 wires application checks. Unknown public routes retain stdlib 404 until the canonical HTTP surface lands. pprof uses only an explicit internal mux | Provides the lifecycle gate required by IR-013 without claiming API handlers or dependency readiness exist | Fake health/readiness success, duplicate error envelopes or using DefaultServeMux |
| D-79 | SIGINT and SIGTERM initiate graceful shutdown; normal draining exits 0, deadline/flush/serve failure exits nonzero with sanitized messages. HTTP server diagnostics become a fixed structured event, never raw stdlib text | Operators can distinguish clean shutdown from lost work; stdlib panic diagnostics can contain private data | Silently succeeding after a forced close or leaking raw server errors |
| D-80 | Transport parsing failures precede the application error renderer: oversized headers receive stdlib plain-text 431 and header-read timeouts close the connection, without a request ID | A malformed or over-limit HTTP request never reaches middleware; IR-013's live 80 KiB header test observes 431 | Claiming every transport error has an application envelope or implementing a second HTTP parser |
| D-81 | A public router given a nil readiness gate returns the existing 503 not_ready response; NewServer still requires an explicit shared gate | PR #5 review identified a handler panic in direct router use; absence must never signal readiness | Allocating a second gate, returning success or relaxing startup validation |

### 2.11 Strict chat request validation (IR-016)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-82 | Function names in chat tools, tool calls and named tool choices must match `^[A-Za-z0-9_-]{1,64}$`; nested wire objects reject unknown fields while JSON Schema bodies remain opaque JSON objects | The authoritative lifecycle requires a bounded tool-name pattern, and schemas need arbitrary user-defined keywords while protocol objects must fail loudly on typos | Accepting unbounded/provider-specific names, silently ignoring nested fields, or rejecting valid custom JSON Schema keywords |

### 2.12 Health and readiness (IR-018)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-83 | Readiness is a concurrency-safe registry of named `ok`, `degraded`, or `not_ready` checks. Any not-ready or unknown state returns 503; degraded returns 200; draining adds a not-ready lifecycle check and cannot be reversed. `/health` returns only `{"status":"ok"}` | Later phases can publish dependency state without editing the HTTP handler; fail-closed states prevent accidental admission, while the minimal liveness body cannot disclose versions or dependencies | Hard-coded dependency checks in the handler, treating unknown states as healthy, or exposing build/dependency details from liveness |

### 2.13 Supported Go and metrics dependency (IR-025)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-84 | Supersede D-77's version constraint: support Go 1.26 and 1.27, use client_golang v1.24.1 and x/sys v0.47.0, and verify the oldest supported release in CI | Go 1.27 is current stable, so PROJECT_SPEC C4 permits no minimum older than Go 1.26. The dependency upgrade removes GO-2026-5024 and keeps the Prometheus client on its supported line | Preserve the obsolete Go 1.23 contract with a vulnerable dependency, suppress the advisory, or maintain a private dependency fork |

### 2.14 Native Windows test reference (IR-023)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|---------------------|
| D-85 | Native Windows race tests run on the clean Windows Server 2025 CI reference; a workstation enforcing Smart App Control runs repository tests through Linux or relies on CI | Smart App Control intentionally blocks each new unsigned Go test executable and offers no per-file exception. The CI reference preserves native Windows coverage without reducing workstation protection | Turn off Smart App Control, add broad scanner exclusions, retry failed tests, or claim Linux-only testing covers Windows behavior |

### 2.15 Provider error classification (IR-031)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|----------------------|
| D-86 | IR-031 returns an explicit `KindUnknown` for unclassified failures; IR-038 owns registration and incrementing of `inferroute_provider_unclassified_errors_total` when that kind is observed | Keeps error classification independent of the concrete metrics registry while ensuring unknowns cannot be silently folded into another kind; IR-038 is already the task that owns provider metric registration and attempt instrumentation | Registering a second provider counter inside the classifier, global mutable metric state, or hiding an unclassified failure behind `KindUpstreamError` |

### 2.16 Provider HTTP transport (IR-032)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|----------------------|
| D-87 | The shared provider transport keeps at most 100 idle connections globally and 32 per provider host, with a 90 s idle timeout; the decoded response cap defaults to the documented 16 MiB | Provider calls should reuse TLS connections without leaving an unbounded pool, and the shared factory must carry the global upstream-body limit from the security/API contracts | Go's much smaller default idle pool, an unbounded pool, adapter-specific transport tuning, or the undocumented 10 MiB cap present in the initial PR |

### 2.17 Provider contract testing (IR-033)

| # | Decision | Reason | Alternative rejected |
|---|----------|--------|----------------------|
| D-88 | The shared contract package owns a fixed scenario catalogue and all assertions; each adapter supplies only a factory that loads its recorded fixture and exposes normalized wire observations. Phase 2 and Phase 9 streaming cases are separate mandatory groups activated by their owning phases, never per-adapter exemptions | Vendor wire shapes differ, but expected normalized behavior must not. A phase gate keeps the already-documented streaming deferral explicit while preventing adapters from selecting easier cases | Adapter-owned assertions, optional case lists, reflection over vendor JSON, or requiring unimplemented streaming behavior in Phase 2 |

### 2.18 External contributions (IR-200)

D-89 supersedes D-61 for public development. Contributors use their own Git identity and submit changes through forks. The owner reviews changes and merges after checks pass. This preserves authorship as participation expands beyond the original solo workflow.

### 2.19 Gemini non-streaming adapter (IR-034)

D-90. The client probes the models list with a one-item page and uses injected per-model
capability declarations. Streaming stays unsupported until Phase 9. Preserve native function
IDs and opaque thought signatures across tool turns by encoding signed pairs in the normalized
tool call ID. Never log that value. Plain IDs remain valid for unsigned calls. Decode only
at the Gemini boundary. The API key travels exclusively in the Google authentication header.
Keep upstream error details local to classification and return sanitized errors.

### 2.20 Supplemental Chat Completions evidence (IR-035)

D-91 (verification scope superseded by ADR-0014). Use the two live Google Chat Completions captures to test generic text parsing.
Keep the provider-reported token total because it can exceed the sum of visible prompt
and completion counts. Recomputing the total would change an observed 100 to 10.
These captures supplement the OpenRouter target in ADR-0009. Neither model is a route
default, and native generateContent fixtures remain separate.

### 2.21 Project site renderer (IR-206)

D-92. Bundle Three.js (MIT) with esbuild (MIT) at site build time and retain the Three.js
license in the distributed file. This avoids a runtime CDN and keeps development packages
out of Pages. Use a single browser animation loop for the layer transitions and particles
instead of adding a second animation dependency. Keep the existing illustration as the
fallback for unavailable WebGL and data saving. No gateway dependencies change.

## 3. Decisions deliberately deferred

| Question | Deferred until | Why not now |
|----------|---------------|-------------|
| Admin API authentication model (Q4) | IR-120, before Phase 11 | Depends on how the dashboard is deployed; deciding now would be guessing |
| Latency-aware routing algorithm | Phase 15 (IR-160) | Requires real latency distributions from Phases 10 and 12 |
| Multi-tenancy beyond per-key isolation | A concrete requirement | Speculative structure is harder to remove than to add |
| Kubernetes as the deployment target | Phase 15 | Compose is sufficient through Phase 14; the container is the contract either way |
| Provider-side prompt caching passthrough | After Phase 9 | Provider semantics differ; needs measurement before a shared abstraction |

Deferral is a decision and is recorded as one. What is **not** acceptable is an undecided question
that quietly gets answered by whoever writes the code first.

## 4. Adding a decision

1. Is it hard to reverse, or does it constrain multiple phases? → **Write an ADR**
   ([adr/README.md](adr/README.md)) and add a row to §1.
2. Is it binding but narrow? → Add a row to the right table in §2, with the reason **and** the
   alternative rejected. A decision without a stated alternative is usually not a decision.
3. Does it change an existing decision? → Supersede it. Never edit an `Accepted` record.
4. Does it resolve an open question in [PROJECT_SPEC.md](PROJECT_SPEC.md)? → Update that question to
   point at the record.
