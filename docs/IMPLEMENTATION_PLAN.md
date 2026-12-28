# Implementation Plan

Status: **Authoritative**
Last updated: 2026-09-01
Tracking: [TASKS.md](TASKS.md) is the single source of truth for **status**. This document is
the source of truth for **scope**.

Task IDs are `IR-###`, permanent and never reused. ID blocks are allocated per phase so that a
task ID alone identifies its phase:

| Phase | Block | Phase | Block |
|-------|-------|-------|-------|
| 0 Documentation / Architecture | IR-001–009 | 8 Usage + Cost | IR-090–099 |
| 1 Basic Gateway | IR-010–029 | 9 Streaming + Caching + `/v1/responses` | IR-100–109 |
| 2 Provider Abstraction | IR-030–039 | 10 Observability | IR-110–119 |
| 3 Model Registry + Aliases | IR-040–049 | 11 Dashboard | IR-120–129 |
| 4 Routing | IR-050–059 | 12 Load Testing | IR-130–139 |
| 5 Reliability | IR-060–069 | 13 Security Hardening | IR-140–149 |
| 6 Auth + Rate Limiting | IR-070–079 | 14 Production Deployment | IR-150–159 |
| 7 PostgreSQL + Redis | IR-080–089 | 15 Advanced Routing | IR-160–169 |

Granularity, per [ROADMAP.md](ROADMAP.md): **Phases 0–6 fully decomposed** below; Phases 7–10
at medium granularity; Phases 11–15 deliberately coarse — the first task of each of those
phases is to decompose it, using knowledge that does not exist yet.

Every task states: **Dependencies · Files · Notes · Tests · Acceptance**. Test IDs reference
[testing/test-matrix.md](testing/test-matrix.md). A task is not startable until its
dependencies are `DONE`, and not `DONE` until every listed test passes and its acceptance
criteria are verified by execution ([DEFINITION_OF_DONE.md](DEFINITION_OF_DONE.md)).

---

## Phase 0 — Documentation / Architecture

### IR-001 — Provision the development toolchain
**Description.** Install and verify Go ≥ 1.23, Docker + Compose v2, and `make` on the
development machine; confirm `git` and Node ≥ 20. Record verified versions.
**Dependencies.** None.
**Files.** `docs/deployment/local.md` (versions section), `docs/KNOWN_ISSUES.md` (close KI-001).
**Notes.** The machine used to author the documentation set has Node and git only — `go`,
`docker`, `psql`, `redis-cli`, and `make` are absent. **No code task can be verified until this
is done**, so it is the first task in the project, ahead of IR-002.
**Tests.** None (environment task). Verification is command output.
**Acceptance.** `go version`, `docker compose version`, `make --version` all succeed and their
output is recorded in the task's verification note.

### IR-002 — Initialize the repository
**Description.** `git init`, default branch `main`, `.gitignore` (Go, Node, `.env`, `bin/`,
coverage, IDE), `.gitattributes` (LF normalization — the authoring machine is Windows),
`LICENSE`, `CODEOWNERS`, PR and issue templates.
**Dependencies.** IR-001.
**Files.** `.gitignore`, `.gitattributes`, `LICENSE`, `CODEOWNERS`,
`.github/pull_request_template.md`, `.github/ISSUE_TEMPLATE/`.
**Notes.** `H:\InferRoute` was not a git repository when this task was written, so nothing was
under version control. Commit the existing documentation set as the first commit. `.gitignore`
must exclude `.env` before any credential ever exists locally.
**Tests.** None.
**Acceptance.** `git status` is clean after the initial commit; `git check-ignore -v .env`
confirms exclusion; CRLF/LF handling verified on the Windows checkout.

### IR-003 — Author the engineering documentation baseline
**Description.** Create the complete documentation set: `AGENTS.md`, `CLAUDE.md`, `README.md`,
and the `docs/` tree (spec, roadmap, architecture, API, database, design, security, testing,
deployment, operations, ADRs, plan, tasks).
**Dependencies.** None.
**Files.** `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/**`.
**Notes.** Documentation only — no application code, per the Phase 0 prohibition. Contradictions
between documents are the failure mode to avoid: ports, env var names, metric names, error
codes, table names, and breaker/retry parameters must agree everywhere.
**Tests.** None (review-based).
**Acceptance.** Every file listed in `README.md#documentation` exists and is non-placeholder; a
reader can answer the six questions in `ROADMAP.md` Phase 0 acceptance from the docs alone.

### IR-004 — Documentation consistency tooling
**Description.** A `make docs-check` target that fails on: broken relative links, duplicate or
missing task IDs across `IMPLEMENTATION_PLAN.md`/`TASKS.md`, a `TASKS.md` row with no plan
entry, and test-matrix IDs referenced but absent.
**Dependencies.** IR-001, IR-003.
**Files.** `Makefile`, `tools/docscheck/` (small Go program — no new dependency),
`.gitleaks.toml` (exact existing example allowance needed by the security verification gate,
recorded in D-60; no scanner rule disabled).
**Notes.** Cheap to build, and it prevents exactly the drift that makes documentation
untrustworthy. Wire it into CI in IR-021. Phase 11–15 tasks (IR-120–IR-160) are represented as
table rows in the coarse section below, **not** as `### IR-###` headings — that is deliberate
(D-03). The checker must accept both forms; treating the missing heading as an error would push
whoever sees the failure into inventing granular entries the project has decided not to have yet.
**Tests.** Unit tests for the checker using fixture docs (a broken link and a duplicate ID must
both fail).
**Acceptance.** `make docs-check` passes on the current tree and fails on a deliberately
introduced broken link.

### IR-005 — Decide the first two provider adapters (resolves Q1)
**Description.** Choose the two providers implemented in Phase 2 and record the decision as
ADR-0009, including credential-acquisition and cost implications for testing.
**Dependencies.** IR-003.
**Files.** `docs/adr/0009-initial-provider-adapters.md`, `docs/PROJECT_SPEC.md` (Q1 → resolved).
**Notes.** Selection criteria: OpenAI-compatible wire format for one (so the generic adapter
carries most of the work), and a genuinely *different* shape for the other — otherwise the
abstraction is never actually exercised and normalization bugs surface in Phase 3+ instead of
Phase 2. Blocks IR-034/IR-035.
**Tests.** None (decision).
**Acceptance.** ADR-0009 has status `Accepted`, names both providers, and `PROJECT_SPEC.md` Q1
points to it.

### IR-006 — Decide configuration authority (resolves Q2)
**Description.** Decide whether YAML or PostgreSQL is authoritative for providers/models/routes,
and how the other is derived. Record as ADR-0010.
**Dependencies.** IR-003.
**Files.** `docs/adr/0010-configuration-authority.md`, `docs/PROJECT_SPEC.md`,
`docs/architecture/routing-system.md` (config section), `docs/ROADMAP.md` (Phase 7).
**Notes.** Affects Phase 3 (loader) and Phase 7 (database registry). The documented intent is
file-as-bootstrap plus database-as-authority-once-present; the ADR must state precedence,
reload semantics, and what happens when the two disagree. Deciding this late would mean
rewriting the registry.
**Tests.** None (decision).
**Acceptance.** ADR-0010 accepted; Phase 3 and Phase 7 task scopes updated to match.

### IR-007 — Decide the token estimation approach (resolves Q3)
**Description.** Choose how tokens are estimated when a provider reports none (streaming, or
providers that omit `usage`), and document the accuracy bound and its labeling.
**Dependencies.** IR-003.
**Files.** `docs/adr/0011-token-estimation.md`, `docs/PROJECT_SPEC.md`,
`docs/database/schema.md` (`usage_source`).
**Notes.** Candidates: a real tokenizer per model family (accurate, heavy, per-provider drift)
vs. a character/word heuristic with a stated error bound (light, honest). Whichever is chosen,
estimated usage must be labeled `estimated` and **never** presented as measured — that is a
billing-integrity requirement, not a nicety.
**Tests.** None (decision); the estimator's own tests belong to IR-092.
**Acceptance.** ADR-0011 accepted with a stated error bound and the labeling rule.

### IR-008 — Confirm retention and partitioning defaults (resolves Q5)
**Description.** Confirm 90-day retention for `requests`/`request_usage`, ≥ 400 days for
`audit_logs`, monthly partitions, and the archival path before drop.
**Dependencies.** IR-003.
**Files.** `docs/database/schema.md`, `docs/operations/runbook.md` (§16),
`docs/PROJECT_SPEC.md`.
**Notes.** Retention drives partition granularity and disk sizing. Changing it after data
accumulates is a migration; deciding it now is a paragraph.
**Tests.** None (decision).
**Acceptance.** Values confirmed in `schema.md`; Q5 marked resolved; the maintenance procedure
names who runs it and how failure is detected.

### IR-009 — Establish repository conventions
**Description.** Branch naming (`<type>/IR-###-slug`), commit message format (imperative
subject + `IR-###` reference), PR checklist mirroring the Definition of Done, review
expectations.
**Dependencies.** IR-002, IR-003.
**Files.** `docs/DEVELOPMENT_WORKFLOW.md`, `.github/pull_request_template.md`, `CODEOWNERS`,
`README.md`, `docs/DECISIONS.md`, `docs/KNOWN_ISSUES.md`.
**Notes.** The checklist must be short enough to be used honestly. A 30-item checklist gets
tick-boxed without reading.
**Acceptance.** The PR template contains the Definition-of-Done items; the workflow document
states the branch/commit conventions. Ownership uses the authenticated project owner's handle;
the solo contributor and per-task push workflow follows the owner's 2026-09-02 instruction.

---

### IR-199 — Redesign the public README for first-time visitors

**Dependencies.** IR-029.

**Scope.** Reorganize the README around the verified quickstart, current capabilities, documentation, and contribution paths.

**Acceptance.** Check GitHub rendering, run the documentation checker, and preserve the verified quickstart and accurate project status.

### IR-200 — Community onboarding

**Dependencies.** IR-199. Add contributor, conduct and private reporting guidance. Update owner review rules for forks. Verify documentation links and private reporting availability.

### IR-201 — Quickstart prerequisites

**Dependencies.** IR-199. Update the README prerequisite line to match the Go directive in go.mod. Run startup with a supported Go version and report the tested version and readiness response.

### IR-202 — Readiness example

**Dependencies.** IR-199. Add one concise JSON example beside the README readiness check. Compare it with a running gateway and check Markdown rendering.

### IR-203 — Port conflicts

**Dependencies.** IR-199. Add a short troubleshooting note for an occupied quickstart port in docs/deployment/local.md. Verify both README requests with alternate loopback ports.

### IR-204 — Illustrate the gateway quickstart and contributor paths

**Dependencies.** IR-200. Add an accessible banner, a request flow diagram and links to beginner tasks. Preserve quickstart commands and anchors. Check GitHub rendering, SVG markup and documentation links.

### IR-205 — Publish the InferRoute project page

**Dependencies.** IR-204. Publish only the static site directory through GitHub Pages. Explain current gateway behavior, provide a local quickstart and link to contribution tasks. Verify mobile and desktop layouts, keyboard controls and public access. Remove only branches verified as merged. Preserve unresolved issues. Refine the responsive design with an illustrated request path, a side-by-side API explorer, a local setup guide and explicit distinctions between verified and planned behavior. Preview examples offline without sending prompts.

### IR-206 — Interactive gateway illustration

**Dependencies.** IR-205. Replace the opening illustration progressively with a real 3D
gateway, animated request paths and layers that separate on scroll. Offer a touch and
keyboard walkthrough. Keep native scrolling, reduced motion and the static fallback.
Build locally hosted assets for GitHub Pages. Test the scene and fallback at desktop and
phone sizes and retain all existing API examples. No backend or live inference changes.

## Phase 1 — Basic Gateway

### IR-010 — Bootstrap the Go module and repository layout
**Description.** `go.mod` (Go 1.23+), the package layout from ADR-0008, `Makefile` targets
(`build test lint fmt run cover`), `.golangci.yml` including `depguard` rules encoding the
dependency direction.
**Dependencies.** IR-001, IR-002.
**Files.** `go.mod`, `Makefile`, `.golangci.yml`, `cmd/gateway/main.go` (skeleton),
`internal/` package directories with doc comments.
**Notes.** Create only the directories the phase actually needs — empty packages "for later"
are speculative structure. `depguard` must fail an import that violates layering, so the
architecture is enforced by tooling rather than by memory.
**Tests.** `go build ./...` and `make lint` succeed.
**Acceptance.** Clean clone → `make build lint` green; a deliberately added illegal import
(`internal/apperr` → `internal/api`) fails lint.

### IR-011 — Configuration loader
**Description.** Typed config from defaults → file → env → flags, validated with fail-fast
errors that name the field and the constraint. All `INFERROUTE_*` names exactly as documented.
**Dependencies.** IR-010.
**Files.** `internal/config/{config.go,load.go,validate.go,secret.go}`,
`internal/config/testdata/`, `.env.example`, `cmd/gateway/main.go` and corresponding tests.
**Notes.** Secrets live in `Secret` types that redact in `String()`, `LogValue()`, and
`MarshalJSON` — redaction belongs to the type, because call-site redaction is forgotten exactly
once and that is enough. Only this package reads environment configuration. Production-only
refusals (fake provider, insecure URLs, CORS `*`, dev pepper) live here; content logging is
refused in every environment (D-65).
**Implementation plan (2026-09-03).** Add the typed Phase 1 runtime settings and a single
field catalogue shared by YAML, environment and CLI parsing. Bound file reads, reject unknown
and duplicate YAML fields, accept secrets only from environment or mounted files, and never
echo raw input in errors. Wire `-check-config` into the real binary while preserving `-version`
and the explicit no-listener failure. Test precedence, every field's invalid values, production
refusals, secret formatting and input/read failures. Document the supported settings in the
local deployment guide. Provider construction, registry definitions, storage, authentication,
logging handlers and serving stay with their existing tasks.
**Tests.** L-01, L-02, L-03 (pepper cases land with IR-070; the validation hook exists now).
**Acceptance.** Defaults boot; every invalid value produces a precise error; a `Secret` printed
via `%v`, `%s`, `slog`, and `json.Marshal` yields `[REDACTED]` in all four.

### IR-012 — Structured logging with redaction
**Description.** `slog` JSON handler, level from config, request-scoped logger in `context`,
the canonical request-completion line, and the redaction handler.
**Dependencies.** IR-011.
**Files.** `internal/observability/{log.go,redact.go}`.
**Implementation plan (2026-09-03).** Add a logger factory using the validated level/format,
injected output and clock function; a request-scoped context logger; and an idempotent request
completion record with the documented schema. The handler redacts unknown messages/attributes,
raw errors and arbitrary objects, including bound and grouped attributes. Verify one completion
record through an actual local HTTP test fixture, including a client 400 and canary headers/body,
and test concurrency, output failure, level filtering and serialization. Production listener
wiring and request-ID generation remain IR-013/IR-014; metrics/tracing remain their own tasks.
**Notes.** One log line per request at `info`, emitted at completion, with the exact field set
in `OBSERVABILITY.md §3.2`. A client `400` is `info`, not `error` — mislabeled severity trains
operators to ignore errors. The canary redaction test (K-06) starts here and grows with each
new surface.
**Tests.** K-05, K-06 (initial surfaces), K-07.
**Acceptance.** A request produces exactly one `info` line containing `request_id`; a canary
secret injected into headers and body appears in no log output.

### IR-013 — HTTP server, two listeners, graceful shutdown
**Description.** Public `:8080` and internal `:9464` listeners, `ReadHeaderTimeout`, header
limits, signal handling, ordered drain.
**Dependencies.** IR-011, IR-012.
**Files.** `cmd/gateway/main.go`, `internal/api/server.go`, `internal/api/router.go`.
**Implementation plan.** Reuse config/logging; bind both listeners before serving, add an
isolated process-metrics registry and opt-in internal pprof, a shared readiness drain gate,
and bounded shutdown with an injectable final flush hook. Wire SIGINT/SIGTERM in the binary.
Add deterministic drain/failure tests and a Linux subprocess SIGTERM test; verify real ports,
headers, metrics and profiling exposure. Supporting files are `internal/observability/metrics.go`,
`readiness.go`, `serverlog.go` and corresponding tests. `/ready` exposes the bootstrap gate now
(false until IR-018 supplies application readiness); `/health`, API handlers, correlation/recovery,
application request limits and dependency readiness remain their existing tasks.
**Notes.** Drain order matters: `/ready` flips to 503 **first** so the load balancer stops
sending work, then connections drain, then buffers flush. `/metrics` and `pprof` bind to the
internal listener only — never the public one.
**Tests.** L-05, L-06, K-08.
**Acceptance.** `SIGTERM` completes in-flight requests and exits 0 within the grace period;
`/metrics` is absent from `:8080`; exceeding the grace period forces a close and logs it.

### IR-014 — Request ID and panic recovery middleware
**Description.** Generate or validate `X-Request-Id` (UUIDv7; inbound accepted only if it
matches the documented pattern), echo it on every response including errors; recover panics
into a `500` in the standard envelope and count them.
**Dependencies.** IR-013.
**Files.** `internal/api/middleware/{requestid.go,recover.go}`.
**Notes.** Unvalidated inbound IDs let one client poison log search for everyone.
`inferroute_panics_recovered_total` must exist from day one — it is the metric that tells you a
bug reached production.
**Tests.** A-13, plus a panic-injecting handler test.
**Acceptance.** Every response carries `X-Request-Id`; a panicking handler returns the
documented `500` envelope, increments the counter, and does not kill the process.

### IR-015 — Canonical error type and envelope renderer
**Description.** `internal/apperr`: error kinds, codes, HTTP statuses, `errors.Is/As` support,
and the **single** renderer that produces the OpenAI-shaped envelope.
**Dependencies.** IR-012.
**Files.** `internal/apperr/{error.go,codes.go,render.go}`,
`internal/api/testdata/golden/errors/`.
**Notes.** One renderer, one code catalogue. `Cause` never reaches the response body; upstream
bodies are never echoed. A code absent from `api/errors.md` must fail the test — the doc is the
contract.
**Tests.** A-24, N-11, golden files for every code defined so far.
**Acceptance.** Table-driven test over the documented catalogue passes with zero drift; adding
an undocumented code fails CI.

### IR-016 — OpenAI chat-completions types and strict validation
**Description.** Request/response types with pointer scalars (unset vs. zero), strict unknown-
field rejection, JSON depth limiting, and every documented validation rule.
**Dependencies.** IR-015.
**Files.** `internal/api/openai/{types.go,validate.go,decode.go}`,
`internal/api/openai/testdata/`.
**Notes.** Distinguishing "absent" from "zero" is not pedantry: `temperature: 0` and no
`temperature` must reach providers differently. Reject unknown fields (documented deviation) so
a client typo fails loudly instead of being silently ignored.
**Tests.** A-02–A-06, A-08, A-09, and a fuzz target for the decoder.
**Acceptance.** Every rule has an accept case and a reject case; the fuzz target survives 1 M
executions without panic or unbounded allocation.

### IR-017 — `POST /v1/chat/completions` skeleton
**Description.** Route, decode, validate, then return `503 no_provider_available` — the honest
Phase 1 terminus.
**Dependencies.** IR-016.
**Files.** `internal/api/handler/chat.go`.
**Notes.** **No fabricated completion, ever.** A stub that returns fake content would be a mock
masquerading as production functionality, and it would silently pass Phase 2's tests. The
handler shape must be the real one so Phase 2 fills in a provider call rather than rewriting.
**Tests.** A-01, A-07, A-10, A-11, A-14, N-02.
**Acceptance.** A valid body returns the documented `503` with a `request_id`; an invalid body
returns the documented `400`; no code path can emit a response body containing model-generated
text.

### IR-018 — `/health` and `/ready`
**Description.** `/health` = process liveness only. `/ready` = should this instance receive
traffic, with a `{status, checks}` body and the degraded-vs-unready distinction.
**Dependencies.** IR-013.
**Files.** `internal/api/handler/health.go`, `internal/observability/readiness.go`.
**Notes.** **`/health` must never touch Postgres, Redis, or providers.** A dependency-checking
liveness probe restarts every healthy instance during a dependency outage, turning a partial
outage into a total one. Registering checks is a registry so later phases add without editing
the handler.
**Tests.** A-17, A-18 (the degraded case completes in Phase 7).
**Acceptance.** `/health` returns 200 with no dependency detail; `/ready` returns 503 while a
declared dependency is unconfigured.

### IR-019 — Static registry and `/v1/models`
**Description.** A minimal in-memory model list behind the interface Phase 3 will implement,
serving `GET /v1/models` and `GET /v1/models/{id}`.
**Dependencies.** IR-016.
**Files.** `internal/registry/{registry.go,static.go}`, `internal/api/handler/models.go`.
**Notes.** Define the interface Phase 3 needs now, so Phase 3 replaces the implementation
without touching handlers. Do **not** build alias resolution, capabilities, or routes here —
that is Phase 3, and building it now means building it without its tests.
**Tests.** A-15, A-16.
**Acceptance.** `/v1/models` returns the documented shape; an unknown id returns
`404 model_not_found`.

### IR-020 — Request limits, timeouts, and CORS middleware
**Description.** Body size limit via `MaxBytesReader`, request deadline, content-type check,
method-not-allowed with `Allow`, security headers, CORS (disabled by default).
**Dependencies.** IR-014, IR-015.
**Files.** `internal/api/middleware/{limits.go,timeout.go,headers.go,cors.go}`.
**Notes.** Order is a security property: **size limits before parsing, auth before routing,
rate limits before provider work.** Parsing a 4 GiB body to discover the key is invalid is the
classic gateway DoS.
**Tests.** A-07, A-10, A-11, A-12, plus the security-header assertions.
**Acceptance.** An oversized body is rejected without being read into memory; all documented
security headers are present; CORS emits nothing by default.

### IR-021 — GitHub Actions CI
**Description.** Jobs: `build`, `lint`, `unit` (`-race`), `security` (`govulncheck`,
`gitleaks`), `docs-check`, `coverage`. Integration and SDK jobs are added by their phases.
**Dependencies.** IR-010, IR-004.
**Files.** `.github/workflows/ci.yml`, `.github/workflows/security.yml`, `Makefile`,
`tools/covercheck/` (enforce the existing coverage floors), verification documentation.
**Notes.** CI must run the same commands as the Makefile so "green locally, red in CI" can only
mean an environment difference — never a lint-config difference. Pin action versions by SHA.
**Tests.** The workflow itself, verified on a branch.
**Acceptance.** CI green on a clean clone; a deliberately introduced lint error, failing test,
and committed fake secret each fail the correct job.

### IR-022 — Test-only fake provider and integration harness
**Description.** `internal/provider/fake` with scriptable latency, error kinds, malformed
responses, and (later) streams; plus an integration harness that boots the full server on
`httptest`.
**Dependencies.** IR-017, IR-018, IR-019.
**Files.** `internal/provider/fake/`, `test/integration/{harness.go,gateway_test.go}`.
**Notes.** Registered **only** under the `test` build tag or when
`INFERROUTE_ENABLE_FAKE_PROVIDER=true` and `INFERROUTE_ENV != production`; production config
validation refuses it. This is what keeps "no mock as production functionality" structurally
true rather than aspirational.
**Tests.** The harness runs the existing Phase 1 integration cases; a config test asserts the
fake provider cannot be enabled in production.
**Acceptance.** `make test` runs the integration suite in-process with no network; a production
config enabling the fake provider fails startup.

### IR-023 — Deterministic `-race` test runs on Windows
**Description.** Remove the intermittent failure recorded as KI-008: with `-race`, roughly one
run in four exits 1 *after* every test has reported `ok`, with
`go: unlinkat …\<pkg>.test.exe: The process cannot access the file because it is being used by
another process`.
**Dependencies.** IR-010.
**Files.** `docs/deployment/local.md`, `docs/operations/troubleshooting.md`, and — only if the
cause is ours rather than the toolchain's — the `Makefile`.
**Notes.** Diagnose before changing anything. The candidates are a virus scanner holding a handle
on a freshly linked `.test.exe`, `GOTMPDIR` on a volume that releases handles late, and the build
cache. A retry loop around `go test` is explicitly **not** the fix: it would hide the first real
failure that follows, which is the same defect class as a green CI run that tested nothing.
The local reference later entered Smart App Control enforcement, which intentionally blocks every
new unsigned Go test executable and cannot be fixed with a per-file exception. D-85 therefore uses
the clean Windows Server 2025 CI runner as the native Windows reference without disabling the
workstation's protection.
**Tests.** None to add — this is a toolchain defect, not a behavior of ours. The evidence is the
repeated run in the acceptance criterion.
**Acceptance.** 20 consecutive `make test` runs exit 0 on the Windows CI reference, the ordinary
native Windows gate remains enabled, and the local Smart App Control cause and secure development
path are recorded in `deployment/local.md §11`.

### IR-024 — Cross-document contract value consistency
**Description.** Extend the documentation checker to detect conflicting documented ports,
environment variable names, metric names, error codes, and reliability defaults (KI-005).
**Dependencies.** IR-004.
**Files.** `tools/docscheck/`, the affected contract documents.
**Notes.** Define authoritative value locations before implementing comparisons. IR-004 checks
links and identifiers only; it must not claim to validate repeated contract values.
**Tests.** Fixtures with a conflicting value fail; consistent values and explicitly planned
features pass without requiring implementation.
**Acceptance.** `make docs-check` detects a deliberately conflicting port and reliability default,
with a diagnostic naming both the authoritative value and the conflicting document.

---

### IR-025 — Resolve Windows dependency advisory and Go minimum compatibility
**Description.** Resolve KI-009 without silently breaking the Go 1.23 contract. The Prometheus
Windows process collector imports x/sys v0.35.0; GO-2026-5024 affects a symbol not called by this
application. The fixed v0.44.0 requires Go 1.25.
**Dependencies.** IR-013.
**Files.** `go.mod`, `go.sum`, `docs/DECISIONS.md`, supported-toolchain documentation and KI-009.
**Notes.** Decide a compatible dependency update or explicitly revise the supported minimum
before changing it. Do not suppress `govulncheck` or hand-copy an unmaintained dependency fork.
**Tests.** Windows/Linux vulnerability scans, build and race tests on the supported toolchains.
**Acceptance.** Advisory removed from the dependency graph, support contract documented and
minimum-version build verified. Source: [Go advisory](https://pkg.go.dev/vuln/GO-2026-5024).

### IR-026 — Diagnose Windows loopback test timeouts
**Description.** Isolate KI-010: focused HTTP tests pass but native full-suite runs intermittently
time out before handler entry, including with serialized package execution. This differs from
IR-023's executable-cleanup failure.
**Dependencies.** IR-013.
**Files.** `docs/deployment/local.md`, diagnostic fixtures only if needed after isolation.
**Notes.** Avast logs confirm executable analysis and loopback inspection, not causation.
Compare raw TCP and HTTP behavior against an independent client; identify the responsible
component before changing anything. No retries, blanket scanner exclusions or weaker limits.
**Tests.** Minimal reproduction plus native full-suite race tests after a demonstrated fix.
**Acceptance.** Cause and fix documented; ordinary native tests pass without masking failures.

### IR-027 — Nil public-router readiness fails closed
**Description.** Address PR #5's nil-readiness handler panic (KI-011). Normal startup already
supplies a gate; direct router callers must receive 503 when it is absent.
**Dependencies.** IR-013.
**Files.** `internal/api/router.go`, `internal/api/server_test.go`, API docs and task records.
**Notes.** Check the supplied pointer before querying it. Do not create a second gate or weaken
`NewServer` dependency validation. This changes no normal startup behavior.
**Tests.** Commit a failing nil-router regression first; assert 503 JSON/no-store and retain a
specific test rejecting a missing server readiness dependency. Run Linux race tests and lint.
**Acceptance.** Missing readiness returns 503 without a panic; normal initialization/drain and
required server validation still pass; PR checks are green.

### IR-029 — Verify and document the public contributor quickstart

**Dependencies.** IR-019, IR-021.

**Scope.** Replace stale README startup instructions with a local smoke test and direct
prospective contributors to the existing task tracker and issue templates.

**Acceptance.** From a fresh clone, verify HTTP 200 and expected response bodies on
`/ready` and `/v1/models`. Run the documentation checker and verify the diff.

## Phase 2 — Provider Abstraction

### IR-030 — Provider interfaces and normalized types
**Description.** `Provider`, `Stream`, `Request`, `Message`, `ContentPart`, `Response`,
`Choice`, `Usage`, `Capabilities`, `Error`, and the 16 `Kind` values, exactly as specified in
`architecture/provider-system.md`.
**Dependencies.** IR-016.
**Files.** `internal/provider/{provider.go,types.go,errors.go,capabilities.go}`.
**Notes.** Types and interfaces only — no adapter. `Stream` is defined here and **implemented**
in Phase 9; defining it now prevents a retrofit that would change every adapter's signature.
Adapters must not import `internal/api`, `internal/router`, or `internal/store`
(`depguard`-enforced).
**Tests.** Compile-time interface assertions; `Kind` exhaustiveness test.
**Acceptance.** The interface matches the document verbatim; a lint rule proves no adapter can
import upward.

### IR-031 — Error classification and mapping helpers
**Description.** Shared helpers mapping upstream status codes, bodies, and transport failures
to `Kind` + retryability, and `Kind` → client-facing `apperr` code.
**Dependencies.** IR-030, IR-015.
**Files.** `internal/provider/{classify.go,client_error.go}`, `internal/apperr/error.go`.
**Notes.** Classification lives here, not in each adapter, so adapters only supply
provider-specific hints. Unclassifiable failures become the explicit `KindUnknown`; IR-038
increments `inferroute_provider_unclassified_errors_total` whenever that kind is observed.
Registration stays in IR-038's single metrics site rather than creating a second collector here.
**Tests.** C-03, C-04, E-01 (the matrix), plus `Kind`→status mapping.
**Acceptance.** The full documented matrix passes; every `Kind` maps to exactly one documented
client code.

### IR-032 — Outbound HTTP client factory with SSRF controls
**Description.** Shared `*http.Client` construction: connection pooling, per-attempt timeout,
dial/TLS timeouts, redirects refused, dial-time resolved-IP deny-list, response byte cap,
bounded decompression.
**Dependencies.** IR-011, IR-030.
**Files.** `internal/provider/httpclient.go`, `internal/provider/dialguard.go`.
**Notes.** The IP check must run on the **resolved address at dial time** via `DialContext` —
pre-flight hostname validation leaves the DNS-rebinding hole open. `InsecureSkipVerify` is
banned by lint. Refusing redirects blocks the classic hop to `169.254.169.254`.
**Tests.** C-08, N-07, plus redirect-refusal and deny-list unit tests.
**Acceptance.** A provider host resolving to a private IP is refused at dial; a redirect to a
metadata address is refused; an oversized body yields `KindMalformedResponse` with bounded
allocation.

### IR-033 — Shared provider contract test suite
**Description.** The table-driven suite from `provider-system.md §10`, runnable against any
adapter via fixtures in that adapter's `testdata/`.
**Dependencies.** IR-030, IR-031, IR-032.
**Files.** `internal/provider/providertest/{suite.go,cases.go}`.
**Notes.** Written **before** the adapters, so the first adapter is developed against the
contract rather than the contract being reverse-engineered from the first adapter. No
adapter-specific exemptions without an ADR — an exemption means normalization is leaking.
**Tests.** The suite is the test; it must fail against a deliberately broken adapter.
**Acceptance.** A stub adapter that mis-normalizes one field, mis-classifies one error, or
retries internally fails the suite.

### IR-034 — Adapter A
**Description.** Native Google Gemini adapter (ADR-0009, ADR-0013), with declared capabilities,
recorded fixtures, and full contract-suite compliance.
**Dependencies.** IR-033, IR-005.
**Files.** `internal/provider/gemini/{adapter.go,translate.go,classify.go}`,
`internal/provider/gemini/testdata/`.
**Notes.** Adapters never retry, never log above debug, and never surface upstream bodies to
clients. Fixtures are captured from the real provider once and scrubbed; hand-written fixtures
test our imagination, not the provider.
**Tests.** Full contract suite (C-01, C-03–C-08, C-10–C-13).
**Acceptance.** Suite green; a manual live call is performed once and recorded in the task's
verification note.

### IR-035 — Generic OpenAI-compatible adapter

**Description.** Verify both Gemini Chat Completions targets in ADR-0014. Track OpenRouter independently in issue #13.
**Dependencies.** IR-033, IR-005.
**Files.** `internal/provider/openaicompat/` including scrubbed real fixtures under `testdata/`.
**Tests.** Full shared contract suite and one successful live call.
**Acceptance.** Record both checks and verify by search that vendor conditionals stay inside
`internal/provider/*`. Keep the adapter reusable for self-hosted endpoints.

### IR-036 — Provider construction from configuration
**Description.** Build adapters from config: type → constructor, `credential_ref` resolution
from env/file, base-URL allow-list validation at startup, per-provider concurrency caps.
**Dependencies.** IR-034, IR-035, IR-011.
**Files.** `internal/provider/factory.go`, `internal/config/providers.go`.
**Notes.** Adapters receive their credential at construction and have no access to the config
tree, so a misconfigured adapter can only ever present its own credential. Startup fails on a
disallowed URL — failing per-request would let a misconfiguration sit unnoticed.
**Tests.** L-04, plus construction tests for each adapter type.
**Acceptance.** A disallowed `base_url` fails startup; no credential appears in any log, error,
or `/metrics` output.

### IR-037 — Wire the single-provider request path
**Description.** Replace the Phase 1 `503` with a real single-candidate provider call:
normalize in, call, normalize out, map errors, set `X-InferRoute-*` headers.
**Dependencies.** IR-036, IR-017.
**Files.** `internal/api/handler/chat.go`, `internal/gateway/execute.go`.
**Notes.** Single candidate only — **no strategies, no retries, no fallback** (Phases 4 and 5).
One attempt, one provider, correct error mapping. Resist adding "just a quick retry"; it would
be untested, unconfigured, and later duplicated by the retry executor.
**Tests.** A-19, A-20, A-25.
**Acceptance.** A real completion flows end-to-end from a live provider (verified manually and
recorded); upstream failures surface as the documented client errors.

### IR-038 — Provider metrics and spans
**Description.** `inferroute_provider_*` metrics and the `inferroute.provider.attempt` span with
GenAI attributes.
**Dependencies.** IR-037.
**Files.** `internal/observability/metrics.go`, `internal/provider/instrument.go`.
**Notes.** Label values come only from the registry and our enums — never client input. The
GenAI convention's optional prompt/completion capture is deliberately **not** implemented; it
would put content in traces.
**Tests.** K-01 (subset), K-02, K-03 (attempt span).
**Acceptance.** Documented provider metrics are registered with documented labels; no span
attribute contains content.

### IR-039 — SDK compatibility CI job
**Description.** Scripts exercising the official Python and Node OpenAI SDKs against a running
gateway backed by the fake provider, as a blocking CI job.
**Dependencies.** IR-037, IR-022.
**Files.** `test/sdk/{python/,node/}`, `.github/workflows/ci.yml`.
**Notes.** Compatibility claims must be tested by the actual SDKs. Our own client would share
our own misunderstandings, which is precisely the class of bug this catches.
**Tests.** A-22, A-23.
**Acceptance.** Both SDKs complete a non-streaming request unmodified; the job fails if a
response field is renamed or dropped.

---

## Phase 3 — Model Registry + Aliases

### IR-040 — Registry configuration schema
**Description.** YAML schema for logical models (id, display name, aliases, capabilities,
context window, max output, deprecated) and routes (provider, upstream model, priority, weight,
prices, enabled), with strict validation. See ADR-0013 for the Gemini verification target.
**Dependencies.** IR-036, IR-006.
**Files.** `internal/config/registry.go`, `config/inferroute.example.yaml`,
`internal/config/testdata/registry/`.
**Notes.** Prices are declared here and consumed in Phase 8 — declaring them now avoids a
schema change later. `credential_ref` only; never an inline secret. Per ADR-0010, this YAML is the
authoritative source through Phase 6 and becomes bootstrap input only in Phase 7.
**Tests.** D-02, D-03, plus one fixture per validation failure.
**Acceptance.** Malformed configs fail at load with the offending path named; a valid example
config is committed and loads.

### IR-041 — Registry snapshot with atomic swap
**Description.** Immutable snapshot type built from validated config, published via
`atomic.Pointer[Snapshot]`, with the `SIGHUP` reload path.
**Dependencies.** IR-040, IR-019.
**Files.** `internal/registry/{snapshot.go,build.go,reload.go}`.
**Notes.** A request takes the snapshot pointer **once** and keeps it for its lifetime, so a
mid-request reload cannot produce inconsistent decisions. A failed reload keeps the previous
snapshot and increments `registry_reloads_total{result="error"}` — partial application is worse
than staleness.
**Tests.** D-14, D-15, L-08 (config half).
**Acceptance.** Reload swaps atomically with no torn reads under `-race`; an invalid reload
leaves behavior unchanged and is observable.

### IR-042 — Model and alias resolution
**Description.** Resolve a client-supplied model string to a logical model and its candidate
routes: exact id, alias, unknown, deprecated, disabled.
**Dependencies.** IR-041.
**Files.** `internal/registry/resolve.go`.
**Notes.** Case sensitivity must be decided and documented, not left emergent. Deprecated
models resolve but are flagged; disabled ones do not resolve.
**Tests.** D-01, D-02, A-16.
**Acceptance.** Every resolution case has a test; remapping an alias plus `SIGHUP` changes the
upstream model with no restart and no client change.

### IR-043 — Capability declaration and satisfaction
**Description.** Compute the capabilities a request requires (tools, streaming, JSON mode,
image input, context length) and reject before any provider call when no candidate satisfies
them.
**Dependencies.** IR-042.
**Files.** `internal/registry/capability.go`.
**Notes.** Failing fast here saves a wasted upstream call and an ambiguous provider error. The
declared-vs-observed mismatch counter (C-10) is how declarations are kept honest.
**Tests.** D-07, plus one case per capability.
**Acceptance.** A `tools` request against a tools-incapable model is rejected with the
documented error before any provider call.

### IR-044 — `/v1/models` from the registry
**Description.** Serve `/v1/models` and `/v1/models/{id}` from the snapshot, including the
`inferroute` extension block, replacing the static implementation.
**Dependencies.** IR-042, IR-019.
**Files.** `internal/api/handler/models.go`, `internal/registry/static.go` (**removed**).
**Notes.** Delete the static implementation in the same change. Two registry implementations
would be exactly the duplicate-competing-implementation the project rules forbid. Per-key
filtering arrives with IR-073.
**Tests.** A-15, A-16.
**Acceptance.** Output matches the loaded config; `internal/registry/static.go` no longer
exists.

### IR-045 — Registry startup validation and diagnostics
**Description.** Cross-reference validation at startup (routes → known providers and models;
duplicate ids/aliases; unreachable models) plus a `registry` summary log line and
`registry_snapshot_age_seconds`.
**Dependencies.** IR-041.
**Files.** `internal/registry/validate.go`, `internal/observability/metrics.go`.
**Notes.** A model with no enabled route is a configuration bug that would otherwise appear as
a runtime `503`. Surface it at startup as a warning (or a failure, per the ADR) rather than at
2 a.m.
**Tests.** D-02, D-03, plus a no-enabled-route case.
**Acceptance.** Each cross-reference failure names the offending config path; the summary line
lists models, routes, and providers loaded.

---

## Phase 4 — Routing

### IR-050 — Candidate assembly and filter chain
**Description.** Build the candidate list from the snapshot and apply filters in the documented
order, recording a drop reason per rejected candidate.
**Dependencies.** IR-043.
**Files.** `internal/router/{router.go,filter.go,decision.go}`.
**Notes.** Filters run **before** strategy ordering, which is why observed traffic can diverge
from configured weights — a fact that must be visible in
`route_candidates_dropped_total{reason}` or every routing question becomes guesswork. Health
and breaker filters are registered here and populated in Phase 5.
**Tests.** D-07, D-11, D-12.
**Acceptance.** Every dropped candidate has exactly one documented reason; no candidates yields
`503 no_provider_available` with the dominant reason, never a `500`.

### IR-051 — `priority` strategy
**Description.** Strict ascending priority ordering with a documented deterministic tie-break.
**Dependencies.** IR-050.
**Files.** `internal/router/strategy_priority.go`.
**Notes.** The default strategy, and the fallback for any strategy that cannot function (e.g.
`latency_aware` without data in Phase 15). Tie-breaks must be deterministic so behavior is
reproducible in tests and in incident reconstruction.
**Tests.** D-04.
**Acceptance.** Attempt order is fully determined and reproducible.

### IR-052 — `round_robin` strategy
**Description.** Per-logical-model rotation using a local atomic cursor, behind an interface a
shared cursor can implement in Phase 7.
**Dependencies.** IR-050.
**Files.** `internal/router/strategy_roundrobin.go`.
**Notes.** Per-instance in this phase — a **documented limitation**, not an oversight. Do not
reach for Redis here; that dependency arrives in Phase 7 with its degradation tests.
**Tests.** D-05 (unit half).
**Acceptance.** Distribution is even within tolerance over N calls; the limitation is stated in
the routing doc.

### IR-053 — `weighted` strategy
**Description.** Weighted selection with a seedable random source; weight 0 never selected.
**Dependencies.** IR-050.
**Files.** `internal/router/strategy_weighted.go`.
**Notes.** The random source is injected so tests are deterministic under a fixed seed while
production remains properly random.
**Tests.** D-06 (10 000 draws within tolerance; weight-0 exclusion).
**Acceptance.** Observed shares match configured weights within tolerance; a fixed seed
reproduces an identical sequence.

### IR-054 — Routing decision record, logs, and metrics
**Description.** The `route_decision` structure: candidates with outcomes, chosen route,
strategy, ordered fallbacks; emitted as a debug event and as
`route_selections_total`/`route_candidates_dropped_total`/`no_provider_available_total`.
**Dependencies.** IR-050–IR-053.
**Files.** `internal/router/decision.go`, `internal/observability/metrics.go`.
**Notes.** The bar is that **every request's routing decision is reconstructible from logs
alone**. That is what makes "why did this request go there?" answerable a week later.
**Tests.** D-12, K-01 (routing subset).
**Acceptance.** A test reconstructs the decision from captured log output alone.

### IR-055 — Integrate the router into the request path
**Description.** Replace single-candidate execution with router selection, attempting only the
first candidate (retries/fallback are Phase 5), and set `X-InferRoute-Provider/-Model/-Attempts`.
**Dependencies.** IR-054, IR-037.
**Files.** `internal/gateway/execute.go`, `internal/api/handler/chat.go`.
**Notes.** **The router is invoked exactly once per request.** Re-selection mid-request would
make behavior unexplainable and could bypass filters; D-13 exists to enforce it.
**Tests.** D-13, A-20, plus a two-fake-provider ordering test.
**Acceptance.** Selection order matches the configured strategy; headers reflect the actual
route; the router is provably invoked once.

---

## Phase 5 — Reliability

### IR-060 — Timeout hierarchy and deadline propagation
**Description.** Client deadline → request deadline → attempt timeout → dial/TLS timeouts, with
remaining-budget checks before each attempt.
**Dependencies.** IR-055.
**Files.** `internal/reliability/deadline.go`, `internal/gateway/execute.go`.
**Notes.** No attempt may start without enough remaining budget to plausibly finish — starting
one guarantees a timeout and burns the client's remaining time for nothing.
**Tests.** E-07, L-05 interaction, `request_timeouts_total{stage}`.
**Acceptance.** Total client-visible latency never exceeds the request deadline; the timing-out
stage is identifiable from metrics.

### IR-061 — Retry executor
**Description.** Bounded retries with exponential backoff, full jitter, `Retry-After` respect,
and a retry-budget guard.
**Dependencies.** IR-060, IR-031.
**Files.** `internal/reliability/{retry.go,backoff.go,budget.go}`.
**Notes.** `MAX_ATTEMPTS=3`, same-provider retries ≤ 1, base 200 ms, ×2, cap 5 s, full jitter,
`RETRY_BUDGET_RATIO=0.20`. Full jitter (not equal jitter) because synchronized retries across
instances are how a provider blip becomes a retry storm. Terminal kinds are never retried.
**Tests.** E-02–E-06.
**Acceptance.** Attempts never exceed the maximum; every delay falls in the documented range
and is not constant; budget exhaustion stops retries and increments the counter.

### IR-062 — Circuit breaker
**Description.** Per-provider breaker with CLOSED/OPEN/HALF_OPEN, sliding window, minimum-sample
guard, 429 weighting, fast-trip on consecutive auth failures, open-duration backoff, and
half-open probe admission.
**Dependencies.** IR-061.
**Files.** `internal/reliability/breaker.go`.
**Notes.** Parameters exactly as documented (window 30 s, min 20 requests, ratio 0.5, open 15 s
×2 up to 120 s, 3 probes, 2 successes to close). Keyed **per provider**, not per route, so one
model's traffic protects the others. In-process state here; Redis sharing is Phase 7.
**Tests.** E-08–E-12, D-10.
**Acceptance.** The full transition table passes with an injected clock; fewer than
`min_requests` never opens the breaker.

### IR-063 — Health checker
**Description.** Periodic per-provider probes, the health state machine, probe-interval backoff,
and exclusion of unhealthy providers from selection.
**Dependencies.** IR-062, IR-030.
**Files.** `internal/reliability/health.go`, `internal/router/filter.go`.
**Notes.** Probes and breakers measure different things — synthetic vs. real traffic — and their
disagreement is diagnostic information (runbook §5), so neither may be derived from the other.
Probes must distinguish auth failure from unavailability.
**Tests.** E-16, D-09, C-12.
**Acceptance.** State transitions match the documented thresholds; an unhealthy provider is
dropped with reason `unhealthy`.

### IR-064 — Fallback across candidates
**Description.** On a retryable failure with budget remaining, advance to the next candidate,
recording every attempt.
**Dependencies.** IR-061, IR-055.
**Files.** `internal/gateway/execute.go`, `internal/reliability/fallback.go`.
**Notes.** Fallback uses the attempt list the router produced once; it never re-runs selection.
Same-provider retry is exhausted before moving on, per the documented policy.
**Tests.** E-13, plus `fallbacks_total`.
**Acceptance.** Provider A returning 100% `503` produces 0% client errors while B is healthy;
`X-InferRoute-Attempts` reflects reality.

### IR-065 — Commit-point guard
**Description.** Once any response byte is flushed, no retry and no fallback may occur; the
request is committed.
**Dependencies.** IR-064.
**Files.** `internal/gateway/execute.go`, `internal/api/responsewriter.go`.
**Notes.** Enforced by a flushed-bytes flag on the writer, checked by the executor — not by
convention. Violating it duplicates tokens the client already received, which is corruption,
not a retry. Fully exercised once streaming lands (E-14).
**Tests.** N-04 (non-streaming now, streaming in IR-100).
**Acceptance.** A failure injected after the first flush produces no further attempt.

### IR-066 — Per-provider concurrency limiting
**Description.** Bounded in-flight attempts per provider, with a documented queue-or-shed policy
and `provider_inflight`.
**Dependencies.** IR-064.
**Files.** `internal/provider/limiter.go`, `internal/observability/metrics.go`.
**Notes.** Protects both the provider's rate limits and our own goroutine/connection budget when
a provider slows down. Without it, one slow provider consumes all capacity — the classic
cascade.
**Tests.** E-17.
**Acceptance.** The cap is never exceeded under concurrent load; the policy at the cap is the
documented one.

### IR-067 — Reliability observability
**Description.** `retries_total`, `retry_budget_exhausted_total`, `fallbacks_total`,
`circuit_breaker_state`, `circuit_breaker_transitions_total`, `provider_health_state`,
`health_probe_duration_seconds`, `request_timeouts_total`, plus the attempt-summary log field.
**Dependencies.** IR-060–IR-066.
**Files.** `internal/observability/metrics.go`, `internal/observability/log.go`.
**Notes.** Breaker transitions log at `warn` once per transition — not per rejected request, or
one open breaker floods the logs.
**Tests.** K-01 (reliability subset).
**Acceptance.** All documented reliability metrics exist with documented labels; a fallback chain
is visible in one log line.

---

## Phase 6 — Authentication + Rate Limiting

### IR-070 — API key format, generation, and verification
**Description.** `ir_sk_{env}_{key_id}_{secret}` generation with `crypto/rand`, HMAC-SHA256 with
pepper, constant-time comparison, and the dummy-HMAC path for malformed/unknown keys.
**Dependencies.** IR-011.
**Files.** `internal/auth/{key.go,hash.go}`.
**Notes.** Per ADR-0006. Pepper ≥ 32 bytes, validated at startup, refused if it looks like a
development value. The dummy HMAC removes the timing oracle that would otherwise distinguish
"unknown key" from "wrong secret".
**Tests.** B-02, B-06, L-03.
**Acceptance.** Round-trip generate/verify works; timing between unknown-key and wrong-secret
paths is statistically indistinguishable; the full key is never returned after creation.

### IR-071 — Key store interface with an in-memory/file implementation
**Description.** `KeyStore` lookup by `key_id` returning the key record (digest, scopes,
allow-list, limits, status, expiry), with a file/in-memory implementation for this phase.
**Dependencies.** IR-070.
**Files.** `internal/auth/store.go`, `internal/auth/filestore.go`.
**Notes.** Postgres implements this interface in Phase 7 — the interface exists now so the
middleware never changes. The file store is a development and test implementation and must be
refused in production config, like the fake provider.
**Tests.** B-05, plus store round-trip tests.
**Acceptance.** Status and expiry are honored; the file store cannot be selected in production.

### IR-072 — Authentication middleware
**Description.** Extract the credential from `Authorization: Bearer` or `X-Api-Key`, verify, and
attach the principal to the request context. Uniform `401` for every failure mode, with the
reason logged and counted only.
**Dependencies.** IR-071, IR-015.
**Files.** `internal/api/middleware/auth.go`, `internal/auth/principal.go`.
**Notes.** Keys are never accepted in a query string (they land in access logs and browser
history). One `401 invalid_api_key` for all cases, because a distinguishable "unknown key"
response is a key-enumeration oracle.
**Tests.** B-01–B-08, N-03, N-10.
**Acceptance.** Every non-public route rejects an unauthenticated request (enumerated from the
route table); all failure modes return byte-identical bodies.

### IR-073 — Scopes, roles, and model allow-list
**Description.** Deny-by-default scope checks per endpoint, per-key `model_allowlist`
enforcement, and per-key filtering of `/v1/models`.
**Dependencies.** IR-072, IR-044.
**Files.** `internal/auth/authz.go`, `internal/api/handler/{models.go,chat.go}`.
**Notes.** The client-supplied `user` field is telemetry only and **never** an authorization
input. Scope without an ownership check is a horizontal privilege escalation waiting to happen.
**Tests.** B-09, B-10, B-12.
**Acceptance.** The full scope × endpoint matrix passes; a disallowed model is rejected per the
documented policy; `/v1/models` is filtered per key.

### IR-074 — Token-bucket rate limiter (in-process)
**Description.** `Limiter` interface plus an in-process token bucket for rpm and tpm, with an
injected clock.
**Dependencies.** IR-072.
**Files.** `internal/ratelimit/{limiter.go,bucket.go}`.
**Notes.** The interface is what Redis implements in Phase 7; building the local limiter first
also gives Phase 7 its documented fail-open fallback for free. tpm is charged on a pre-request
estimate and reconciled afterwards (IR-093).
**Tests.** F-01, F-02, F-08 (estimate half).
**Acceptance.** Refill math is exact across time steps; the Nth request in a window is admitted
and the N+1th is not.

### IR-075 — Rate-limit middleware, headers, and errors
**Description.** Apply limits after auth and before provider work; emit `429` with `Retry-After`
and `X-RateLimit-Limit/-Remaining/-Reset`.
**Dependencies.** IR-074.
**Files.** `internal/api/middleware/ratelimit.go`.
**Notes.** Header values must agree with the actual bucket state — inconsistent headers make
well-behaved clients back off incorrectly. Not bypassable by changing `user`, casing, IP, or
path.
**Tests.** F-03, F-09.
**Acceptance.** Headers are consistent with enforcement; no bypass vector passes.

### IR-076 — Auth and rate-limit observability
**Description.** `ratelimit_decisions_total`, auth failure counters by reason, and the
`api_key_id`/`user_id` fields on the canonical log line.
**Dependencies.** IR-072, IR-075.
**Files.** `internal/observability/metrics.go`, `internal/observability/log.go`.
**Notes.** Never log the key, and never use `api_key_id` as a metric label — it is unbounded
cardinality. Per-key visibility belongs in the database and the dashboard.
**Tests.** K-01 (auth subset), K-02, K-06 (key canary).
**Acceptance.** A valid key's plaintext appears in no log line, metric label, span attribute, or
error body.

---

## Phase 7 — PostgreSQL + Redis *(medium granularity)*

### IR-080 — Migration tooling and initial schema
Forward-only migrations implementing `database/schema.md`, `cmd/migrate` as a separate binary in
the same image, two database roles, monthly partitions for `requests`/`request_usage`.
**Dependencies.** IR-076. **Tests.** G-01–G-05, G-09.
**Acceptance.** `make migrate-up` on an empty database yields exactly the documented schema;
every documented constraint rejects bad data.

### IR-081 — `pgx` pool, query conventions, and instrumentation
Pool with tuned limits, statement timeouts, named queries only, `postgres_*` metrics, and a lint
rule banning `fmt.Sprintf`-built SQL.
**Dependencies.** IR-080. **Tests.** G-08, G-10, K-01 (postgres subset).
**Acceptance.** No query is built by string concatenation; every documented query has an index
(G-07).

### IR-082 — Repositories
Users, api_keys, providers, models, model_routes, provider_health, audit_logs — hand-written SQL,
no ORM.
**Dependencies.** IR-081. **Tests.** G-04, plus per-repository integration tests.
**Acceptance.** Repository tests pass against real Postgres; no secret material is present in any
table (verified by an explicit test).

### IR-083 — Postgres-backed key store with a short-TTL cache
Implement `KeyStore` over Postgres, add a bounded in-process cache with explicit invalidation, and
the documented degradation: cache miss during a Postgres outage returns `503`, **never** `401`.
**Dependencies.** IR-082, IR-071. **Tests.** B-13, B-14.
**Acceptance.** Revocation takes effect within ≤ 30 s; a Postgres outage never produces a wrongful
`401`.

### IR-084 — Registry from the database (per ADR-0010)
Transactionally seed an empty registry from validated YAML, then load exclusively from PostgreSQL,
keeping the atomic-snapshot semantics and source-independent reload path from IR-041. Existing
database rows are never merged with or overwritten by YAML.
**Dependencies.** IR-082, IR-041, IR-006. **Tests.** D-14, D-15 (store-backed), G-04.
**Acceptance.** Precedence behaves exactly as ADR-0010 specifies; a failed load keeps the previous
snapshot.

### IR-085 — Redis client, key constructors, and TTL discipline
Client with timeouts and pooling, `keys.go` constructors as the only key-building site, TTL on
every write, `redis_*` metrics.
**Dependencies.** IR-081. **Tests.** N-09, plus the key-prefix allow-list test.
**Acceptance.** Every produced key has a TTL; produced prefixes match exactly the approved set in
`design/redis-usage.md`.

### IR-086 — Distributed rate limiting
The documented Lua token bucket via `EVALSHA` with `EVAL` fallback, implementing `Limiter`, failing
open to the in-process limiter.
**Dependencies.** IR-085, IR-074. **Tests.** F-04–F-07.
**Acceptance.** 200 concurrent goroutines admit exactly `capacity`; two instances share one budget
within ±1; Redis down degrades with `ratelimit_degraded_total` and no request failures.

### IR-087 — Shared breaker, health, and cursor state
Publish breaker transitions and health results to Redis with the documented convergence rules;
shared round-robin cursors.
**Dependencies.** IR-085, IR-062, IR-063, IR-052. **Tests.** E-15, D-05 (store-backed).
**Acceptance.** A breaker opened by instance A stops traffic from instance B within the documented
window; a remote CLOSED never overrides a local OPEN.

### IR-088 — Dependency degradation matrix
Implement and test every R3/R4 degradation path end to end, and make `/ready` reflect real
dependency state with the degraded-vs-unready distinction.
**Dependencies.** IR-083–IR-087. **Tests.** A-18, F-06, plus the Redis/Postgres rows of
`TESTING_STRATEGY §6`.
**Acceptance.** With Redis stopped, requests still succeed and each fallback engages; with Postgres
stopped, cached auth/registry serve within TTL and the degradation is observable.

---

## Phase 8 — Usage + Cost Tracking *(medium granularity)*

### IR-090 — Usage extraction and normalization
Extract token counts from every adapter, set `usage_source` ∈ `reported` | `estimated` |
`unknown`, never conflated.
**Dependencies.** IR-088. **Tests.** H-05, C-01. **Acceptance.** Estimated usage is never labeled
as reported.

### IR-091 — Cost calculation from price snapshots
`numeric(18,8)` USD arithmetic from route prices captured per attempt, with documented rounding and
the missing-price path.
**Dependencies.** IR-090. **Tests.** H-03, H-04, G-06. **Acceptance.** A hand-computed expected
total matches exactly; a later price change does not alter historical rows; a missing price yields
null cost plus `pricing_missing_total`, never a silent zero.

### IR-092 — Token estimator (per ADR-0011)
Deterministic text heuristic with per-family real-usage fixtures, used only when a provider reports
nothing. Unsupported inputs and profiles that fail the ADR bounds remain `unknown`; protective
pre-request checks use the ADR's conservative upper value.
**Dependencies.** IR-090, IR-007. **Tests.** unit bounds, H-05. **Acceptance.** Error stays within
the documented bound on a fixture corpus.

### IR-093 — Asynchronous usage writer
Bounded buffer → batched inserts, overflow counting, shutdown flush, idempotent writes, and zero
added latency on the response path.
**Dependencies.** IR-091, IR-082. **Tests.** H-01, H-02, H-07–H-10.
**Acceptance.** N requests produce exactly N `requests` rows; a stalled writer does not change
response latency; overflow increments `usage_dropped_total` and nothing is lost silently.

### IR-094 — Spend caps
Per-key monthly spend enforcement with Redis counters and a Postgres fallback, returning `402
quota_exceeded`.
**Dependencies.** IR-093, IR-086. **Tests.** F-10. **Acceptance.** An over-cap key is rejected;
enforcement remains correct (slower) with Redis down.

### IR-095 — Usage aggregation queries and `GET /admin/v1/usage`
Indexed rollups by key/model/provider/day, exposed read-only and scoped.
**Dependencies.** IR-093, IR-073. **Tests.** G-07, B-11. **Acceptance.** Every aggregate query
uses an index; ownership is enforced.

### IR-096 — Cost and usage observability
`tokens_total`, `cost_usd_total`, `usage_records_written_total`, `usage_dropped_total`,
`usage_buffer_depth`, `pricing_missing_total`, `usage_estimated_total`, and the retry/fallback waste
panel.
**Dependencies.** IR-093. **Tests.** K-01 (usage subset). **Acceptance.** `requests.cost_usd` and
`SUM(request_usage.cost_usd)` are both visible and their difference is explained in the dashboard.

---

## Phase 9 — Streaming + Caching + `/v1/responses` *(medium granularity)*

### IR-100 — SSE streaming for `/v1/chat/completions`
`Stream` implementations in every adapter, byte-compatible framing with `data: [DONE]`,
`stream_options.include_usage`, headers written only after the upstream stream is established,
backpressure with no full-response buffering.
**Dependencies.** IR-096, IR-030. **Tests.** J-01–J-03, C-02, C-09, E-14, N-04.
**Acceptance.** An SDK `stream=True` example works unmodified; memory is flat while streaming a
100 000-token response (measured).

### IR-101 — Stream lifecycle and failure handling
Client-disconnect cancellation within 100 ms, idle timeout, terminal `stream_interrupted` /
`stream_timeout` events, partial usage accounting, no retry after first flush.
**Dependencies.** IR-100. **Tests.** J-04–J-08, H-11.
**Acceptance.** No goroutine or connection leak after N streams; a mid-stream upstream failure is
never retried.

### IR-102 — Response cache
Eligibility rules, canonical SHA-256 key including the resolved provider and model, per-key
scoping, TTL, `X-InferRoute-Cache`, and cached-response accounting (`cost_usd = 0`).
**Dependencies.** IR-101, IR-085. **Tests.** I-01–I-10, H-06, N-05.
**Acceptance.** Cross-key isolation is proven by test; a corrupt entry is treated as a miss; Redis
down means all misses and zero failures.

### IR-103 — `POST /v1/responses` (stateless subset)
The documented subset mapped onto the normalized request, with explicit `unsupported_parameter`
errors for `store` and `previous_response_id`, and streaming only once chat streaming is stable.
**Dependencies.** IR-100. **Tests.** A-21. **Acceptance.** The documented subset works; every
unsupported field returns the documented error rather than being silently ignored.

### IR-104 — Streaming observability
`streams_active`, `stream_duration_seconds`, `stream_broken_total`, `provider_ttfb_seconds`,
`unknown_finish_reason_total`, cache metrics including `cache_saved_cost_usd_total`.
**Dependencies.** IR-100–IR-102. **Tests.** K-01 (streaming/cache subsets).
**Acceptance.** All documented metrics exist; TTFB is measurable per provider.

---

## Phase 10 — Observability *(medium granularity)*

### IR-110 — Complete the metric catalogue and cardinality guard
Every metric in `OBSERVABILITY.md §2.2` with exact names, labels, and buckets, plus the test that
fails on an undocumented or renamed metric.
**Dependencies.** IR-104. **Tests.** K-01, K-02. **Acceptance.** Both directions of the
documented-vs-registered check pass; no label accepts unbounded input.

### IR-111 — OpenTelemetry tracing
OTLP exporter, the documented span tree, GenAI attributes, an attribute allow-list, sampling
configuration, and trace/span IDs in logs.
**Dependencies.** IR-110. **Tests.** K-03, K-04. **Acceptance.** A `request_id` locates its trace
and vice versa; no span attribute contains content.

### IR-112 — Finalize the log schema and redaction suite
Freeze the canonical line's field set; extend the canary test to every input and output surface.
**Dependencies.** IR-111. **Tests.** K-05–K-07, N-01. **Acceptance.** The canary appears in no log
line, metric label, span attribute, or response body.

### IR-113 — Prometheus rules and Grafana dashboards as code
Scrape config, every alert rule from `OBSERVABILITY.md §6`, and the six provisioned dashboards.
**Dependencies.** IR-110. **Tests.** dashboard JSON lint; every panel query validated against a
live Prometheus in CI. **Acceptance.** Every alert fires against a synthetic failure scenario, and
each one names a runbook section.

### IR-114 — Observability compose profile
The `observability` profile (Prometheus, Grafana, collector, Jaeger) wired to a locally running
gateway.
**Dependencies.** IR-113. **Tests.** a smoke test asserting metrics are scraped and a trace is
visible. **Acceptance.** `docker compose --profile observability up` yields working dashboards and
traces from a clean clone. **Completes the 1.0 MVP.**

---

## Phases 11–15 *(coarse by design)*

Each of these phases begins with a decomposition task. Decomposing them now would mean inventing
detail from information we do not have yet — the exact failure modes measured in Phase 12, the API
shapes the dashboard actually needs, the findings of the Phase 13 review.

| ID | Task | Notes |
|----|------|-------|
| **IR-120** | Decompose Phase 11 (Dashboard) into granular tasks | Must resolve Q4 (admin auth) via ADR first; then `/admin/v1` surface, views, and E2E scope |
| IR-121–129 | *Reserved for the Phase 11 decomposition* | Constraints: read-mostly; keys create/disable are the only mutations; no dashboard-only business logic; no direct database access from the frontend |
| **IR-130** | Decompose Phase 12 (Load Testing) into granular tasks | Harness, stub upstream, and the LS-1…LS-15 scenarios in `testing/load-testing.md` |
| IR-131–139 | *Reserved for the Phase 12 decomposition* | Every P1–P6 objective is measured and either met or recorded in `KNOWN_ISSUES.md` with a follow-up task |
| **IR-140** | Decompose Phase 13 (Security Hardening) into granular tasks | Driven by a threat-model re-review against the built system |
| IR-141–149 | *Reserved for the Phase 13 decomposition* | Every S-requirement gets a passing automated test; findings are tracked, not narrated |
| **IR-150** | Decompose Phase 14 (Production Deployment) into granular tasks | Image, release pipeline, reference deployment, backup/restore, runbook dry run |
| IR-151–159 | *Reserved for the Phase 14 decomposition* | Acceptance: a clean environment serves traffic using only `deployment/production.md`; a restore and a rollback are both exercised |
| **IR-160** | Decompose Phase 15 (Advanced Routing) into granular tasks | Requires real latency and cost data from Phases 10 and 12 |
| IR-161–169 | *Reserved for the Phase 15 decomposition* | `latency_aware`, `cost_aware`, canary/shadow, per-key overrides, Kubernetes manifests. **Adaptive/ML routing, semantic routing, hedging, and semantic caching remain FUTURE and out of scope** |

---

## Maintenance rules

1. **Scope changes edit this file**; status changes edit [TASKS.md](TASKS.md). Never the reverse.
2. A new task gets the next free ID **in its phase's block**. IDs are never reused, even after a
   task is deleted (mark it `WITHDRAWN` with the reason instead).
3. Discovering that a task needs sub-tasks means adding new IDs and listing them as dependencies —
   not silently widening the original task's scope.
4. If implementation reveals that a task's design is wrong, stop and update the design document (and
   an ADR if it is a decision) **before** continuing. Code that contradicts the documents is the
   failure mode this whole plan exists to prevent.
5. Every task's **Acceptance** must be verifiable by running something. "Looks correct" is not
   acceptance.
