# Changelog

All notable changes to InferRoute are recorded here.

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) ·
Versioning: [Semantic Versioning](https://semver.org/spec/v2.0.0.html)

Rules for this file:

- An entry is added in the **same pull request** as the change, not reconstructed at release time.
- Entries describe **behavior a user or operator can observe**, not internal refactoring, and are
  written for someone who did not read the diff.
- Every entry references its task ID.
- **Known limitations are part of a release**, not an afterthought. A release note that omits them
  is dishonest.
- Nothing is listed as Added until it is `DONE` in [TASKS.md](TASKS.md) — implemented, tested, and
  verified. Documentation describing planned work belongs to [ROADMAP.md](ROADMAP.md).

Versioning plan: `v0.<phase>.<patch>` while phases are landing; `v1.0.0` when Phases 0–10 are
complete and the production deployment has been validated per
[deployment/production.md](deployment/production.md).

---

## [Unreleased]

### Added

- The internal Chat Completions adapter supports bounded text generation and single-function turns (IR-035). Gateway registration is pending. OpenRouter verification is tracked in #13.

- Windows loopback verification (IR-026): the native Windows gate now follows the full race suite
  with independent raw TCP and curl health probes, failing on the first timeout or non-200 status.

- Native Windows verification (IR-023): CI now runs the complete race suite on Windows Server
  2025. The local guide identifies Smart App Control blocks from Code Integrity event 3077 without
  recommending retries, broad exclusions, or disabling workstation protection.

- Supported-toolchain security update (IR-025): InferRoute now supports Go 1.26 and 1.27, verifies
  both in CI, scans the native Windows dependency graph, and upgrades Prometheus dependencies to
  remove GO-2026-5024.

- In-process integration harness (IR-022): ordinary tests now boot the complete Phase 1 public HTTP
  chain, and a deterministic test-only upstream can script statuses, malformed bodies, blocked
  responses, disconnects, and captured requests without external services.

- Public HTTP policy middleware (IR-020): requests receive application deadlines and streaming body
  limits; responses carry the documented security headers; unknown paths use canonical errors; CORS
  is silent by default and supports validated exact origins when configured.

- Static model registry (IR-019): `GET /v1/models` lists the built-in `ir-chat-large` identity and
  `GET /v1/models/{id}` retrieves it or returns the canonical `404 model_not_found` envelope. Loading
  the static registry also satisfies the Phase 1 registry readiness check.

- Cross-document contract checking (IR-024): `make docs-check` now rejects drift in registered
  ports, environment and metric names, error codes, table names, and reliability defaults, naming
  both the authoritative catalogue row and conflicting document.

- Retention and partition defaults (IR-008): deployment operators verify monthly partitions,
  archive and validate expired request/usage partitions before dropping them, and keep append-only
  audit logs for at least 400 days and indefinitely by default.

- Token estimation decision (IR-007): supported text-only model families use a deterministic
  heuristic with enforced corpus bounds; all estimates stay visibly distinct from provider usage.

- Configuration authority decision (IR-006): YAML owns the registry through Phase 6, then
  transactionally seeds an empty PostgreSQL registry whose contents become authoritative.

- Health and readiness endpoints (IR-018): `/health` returns a dependency-free liveness result;
  `/ready` reports named application checks as ready, degraded, or not ready and fails closed during
  startup and irreversible drain. The gateway remains not ready until its registry is configured.

- Chat completions Phase 1 endpoint (IR-017): `POST /v1/chat/completions` strictly decodes and
  validates JSON, enforces the configured body limit, and returns canonical request-correlated
  errors for invalid media types, methods, bodies, and requests. Valid requests honestly return
  `503 no_provider_available`; the endpoint cannot return a fabricated completion.

- HTTP listeners and graceful shutdown (IR-013): public `:8080`, internal `:9464`, bounded
  headers and transport timeouts, process metrics and optional internal-only profiling.
  SIGINT/SIGTERM fail readiness before draining both listeners and flushing; expiry forces
  connections closed and exits nonzero. Bootstrap `/ready` stays 503 until IR-018.
  Linux race/coverage checks and real SIGTERM pass; Windows runtime endpoints verified.
  Native Windows test stalls remain KI-010, and an unreachable Windows dependency advisory
  is tracked as KI-009. OpenAI handlers and request middleware remain their Phase 1 tasks.

- Structured logging library (IR-012): JSON/text output, request-scoped loggers, one INFO
  completion per request even under concurrent cleanup and warn/error thresholds, and explicit
  nulls for unavailable measurements. The handler redacts unknown metadata, dynamic messages,
  errors and objects without invoking custom serializers. Verified with real local HTTP test
  requests; production listener/request-ID wiring remains IR-013/IR-014.

- Typed runtime configuration (IR-011): defaults, bounded YAML, environment and flags with
  fail-fast validation. `gateway -check-config` verifies settings without serving. Secrets come
  only from environment/mounted files and redact in formatting, logs and serialization.
  Content logging is refused in every environment; shutdown timeout is consistently named
  `INFERROUTE_SHUTDOWN_TIMEOUT`, defaults to 120 s and must cover the request deadline.
  Authentication and provider construction remain later tasks.

- CI verification (IR-021): SHA-pinned GitHub Actions run the shared build, lint, race-test,
  documentation, security, and coverage targets. Scanner versions are pinned in the Makefile.
  Coverage now enforces the documented overall and critical-package floors and uploads reports.

- Repository conventions and ownership (IR-009): Hasnat Khan (`@HasnatKhan010`) is the sole
  contributor; task branches, owner-attributed commits, verification, and per-task pushes are
  documented. `CODEOWNERS` names the real owner and the PR checklist groups the Definition of
  Done into six review sections. Branch protection is not enabled by this documentation.

- Documentation consistency is now machine-checked (IR-004): `make docs-check` reads repository
  Markdown files except generated, dependency, and fixture directories, and fails on a broken relative
  link, a link to a heading that does not exist, an `IR-###` that is duplicated or that appears in
  only one of `TASKS.md`/`IMPLEMENTATION_PLAN.md`, a dependency on a task ID no row defines, or a
  test ID in plan Tests fields or status Verification cells absent from `testing/test-matrix.md`,
  including members inside ranges. Anchors support the heading syntax used here; code fences and inline code spans are excluded so an example link in a
  fenced block is not mistaken for a real one. The checker is a Go program in `tools/docscheck`
  with no third-party dependency; the Go toolchain is its only prerequisite. Cross-document
  *values* (ports, env names, metric names, error codes) remain unchecked under KI-005/IR-024.
- Go module and repository skeleton (IR-010): the tree now builds and tests. `make build` produces
  `bin/gateway`, stamped with the version, the short commit, and the commit date, and
  `gateway -version` prints all three plus the Go and platform strings. `make test`, `make lint`,
  `make fmt`, `make cover`, `make tools`, and `make clean` are the entry points, and `make` with no
  target lists them.
- Machine-checked module boundaries (IR-010): the dependency graph from ADR-0008 is a `depguard`
  configuration in `.golangci.yml`, not a convention. An import that points the wrong way — a
  handler reaching past `gateway` into a provider, an adapter importing the router, anything
  importing `apperr` from above — fails `make lint` with the ADR reference in the message. Verified
  by deliberately writing each illegal import and observing the failure.
- Engineering documentation baseline (IR-003): project specification, roadmap, architecture set
  (system, request lifecycle, provider system, routing system, failure handling, caching), API
  contract (endpoints, OpenAI compatibility, errors), database schema, Redis usage design, security
  model and threat model, testing strategy with a test matrix and load-testing plan, observability
  contract, deployment guides for local and production, operations runbook and troubleshooting
  guide, implementation plan, task list, workflow, coding standards, definition of done, decision
  index, and known issues.
- Eight Architecture Decision Records covering language choice, the OpenAI-compatible contract, the
  provider abstraction, the storage split, the routing pipeline, API key storage, the observability
  stack, and the repository layout (IR-003).
- Agent operating instructions (`AGENTS.md`, `CLAUDE.md`) defining the mandatory
  read-understand-plan-implement-test-verify-document-update loop, the duplication-prevention
  search requirement, and the anti-loop rule (IR-003).
- Verified development toolchain (IR-001): Go 1.27.0, Docker Engine 29.7.2 with Compose v5.4.0,
  GNU Make 4.4.1, alongside Node 24.18.0 and git 2.55.0. Each was confirmed by running it — a Go
  program compiled and executed, a container pulled and run, a Compose service started and torn
  down — not by an installer's exit code. Verified versions and the commands used are in
  [deployment/local.md §1](deployment/local.md); `local.md §11` gains a Windows troubleshooting
  entry for Docker Desktop failing to start on orphaned AF_UNIX socket files.
- Repository initialization (IR-002): the project is under version control on `main`, with
  `.gitignore` (excludes `.env` before any credential exists locally), `.gitattributes` (LF in
  both the repository and the working tree, so a Windows checkout cannot produce a CRLF container
  entrypoint), `CODEOWNERS`, and PR and issue templates that carry the Definition of Done and the
  symptom-first bug-reporting rules.
- The project is licensed under **Apache License 2.0** (ADR-0012), chosen over MIT for its express
  patent grant. This also sets the compatibility rule for every future dependency: permissive
  licenses are acceptable, strong copyleft requires a superseding decision.

### Fixed

- The local setup guide now shows how to start the README quickstart on alternate ports
  and check readiness and models without stopping the other service (IR-203).

- A public readiness router constructed without its gate now fails closed with the existing 503
  JSON response instead of panicking (IR-027). Server construction still requires an explicit
  shared gate, so normal startup cannot silently lose drain coordination.

### Known limitations at this point

- **The gateway serves nothing.** `bin/gateway` accepts `-version` and otherwise exits **1** with
  `serving is not implemented yet: the HTTP listeners are IR-013`. The non-zero exit is deliberate:
  a process that exits 0 without serving looks healthy to a supervisor.
- Apart from that entry point, there is no application code. Phases 1–15 add it; `ROADMAP.md` is
  the order.
- `go test -race` requires cgo and therefore a C compiler. On Windows it also fails intermittently
  **after** all tests pass, when an unidentified holder locks the temporary executable
  (KI-008, IR-023).
- `psql`, `redis-cli`, and k6 are not installed. They are optional — the Postgres and Redis
  containers ship their own clients, and k6 is not needed before Phase 12.
- The repository is hosted on GitHub; IR-021 adds automated verification. Branch protection has
  not been configured. `CODEOWNERS` names the real owner (IR-009); a legal copyright-holder
  declaration remains absent (AL-13).
- IR-005 resolved provider selection. Live provider fixtures remain blocked on test credentials (KI-004).
  Configuration authority and token estimation are resolved by ADR-0010 and ADR-0011.
- No operational procedure, metric name, query, or performance target in these documents has been
  validated against a running system (KI-006). They are designs.

See [KNOWN_ISSUES.md](KNOWN_ISSUES.md) for the full list, including the deliberate trade-offs in
§2 that will remain true after 1.0.

---

## Entry template

```markdown
## [v0.X.Y] — YYYY-MM-DD

### Added
- <capability a client or operator can now use> (IR-0NN)

### Changed
- <observable behavior that is now different, and what a user must do about it> (IR-0NN)

### Deprecated
- <what still works but will be removed, and the replacement> (IR-0NN)

### Removed
- <what no longer exists, and the migration path> (IR-0NN)

### Fixed
- <the symptom that no longer occurs, not the code that changed> (IR-0NN)

### Security
- <the exposure that is now closed, at the detail level appropriate to disclose> (IR-0NN)

### Known limitations
- <what does not work in this release, with the tracking ID>
```

## Compatibility policy

- **The OpenAI-compatible surface is a contract.** Within a major version, a field is never renamed
  or removed, and a documented error code never changes its HTTP status. Additive changes only.
- Any deviation from OpenAI's behavior is documented in
  [api/openai-compatibility.md](api/openai-compatibility.md) at the time it is introduced, and
  appears in the `Changed` section here.
- **Configuration and environment variables** are additive within a major version. A renamed
  variable keeps its old name working for one minor release, logs a deprecation warning, and appears
  under `Deprecated`.
- **Database migrations are forward-only** and follow expand/contract, so a rollback of the
  application binary never requires a schema rollback. Any release that breaks this rule says so
  explicitly under `Changed` with the required procedure.
- **Metric and log-field removals are breaking for operators.** A removed or renamed metric appears
  under `Changed` or `Removed`, never silently, because dashboards and alerts depend on it.
