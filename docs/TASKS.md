# Tasks

Status: **Authoritative — this file is the single source of truth for task status.**
Last updated: 2026-09-01
Scope of each task: [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) · Phase context:
[ROADMAP.md](ROADMAP.md) · Completion bar: [DEFINITION_OF_DONE.md](DEFINITION_OF_DONE.md)

**Read this file before starting any work.** If a task is not listed here, it is not approved
work. If a task's status here says `DONE`, it is finished — do not rebuild it.

## Status values

| Status | Meaning |
|--------|---------|
| `PLANNED` | Approved, not started. Dependencies may or may not be satisfied. |
| `IN_PROGRESS` | Being worked on right now. **At most a few at a time**; one per developer. |
| `BLOCKED` | Cannot proceed. The blocker is named in the Verification column. |
| `DONE` | Implemented, tested, verified by execution, documented. Never revisited without a new task ID. |
| `DEFERRED` | Deliberately postponed. The reason and the revisit condition are recorded. |
| `WITHDRAWN` | Cancelled. The ID is retired, never reused. |

## Rules

1. Set a task to `IN_PROGRESS` **before** writing code, and back to `PLANNED` if you stop.
2. A task may only become `DONE` when every item in the Definition of Done is satisfied. Partial
   completion is `IN_PROGRESS`, never `DONE`.
3. Never start a task whose dependencies are not `DONE`. If you believe a dependency is
   unnecessary, change [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) first and say why.
4. The Verification column records **how completion was proven** — the command run and its
   outcome, not an intention. `DONE` with an empty Verification cell is invalid.
5. Discovering new work means adding a new row with a new ID. It does not mean widening the row
   you are working on.
6. Deleting a row is forbidden. Use `WITHDRAWN` with the reason.

---

## Phase 0 — Documentation / Architecture

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-001 | 0 | Provision the development toolchain (Go ≥1.23, Docker+Compose, make) | DONE | — | Installed via `winget --source winget`. Acceptance commands: `go version` → `go1.27.0 windows/amd64`; `docker compose version` → `v5.4.0`; `make --version` → `GNU Make 4.4.1`. Confirmed `git 2.55.0.windows.3`, `node v24.18.0` (≥20), `npm 11.16.0`. Engine verified by execution, not version strings: `docker version` → client/server `29.7.2`, API 1.55, server `linux/amd64`; `docker run --rm hello-world` pulled from the registry and ran; `docker compose up --exit-code-from probe` started an `alpine:3` service, captured its stdout, and removed its network, rc=0; `wsl --list --verbose` → `docker-desktop` Running v2. Go verified end to end: compiles, runs, `go vet` clean, `proxy.golang.org`+`sum.golang.org` reachable over TLS. Versions recorded in `deployment/local.md §1`; KI-001 closed. `psql`/`redis-cli`/k6 not installed — optional (container-shipped clients; k6 is Phase 12) |
| IR-002 | 0 | Initialize the repository (git, ignore/attributes, LICENSE, templates) | DONE | IR-001 | `git init -b main`; 54 files committed as `84d818a`. (1) `git status --porcelain` → no output, working tree clean. (2) `git check-ignore -q .env` → rc=0, matched by `.gitignore:12`; `.env.local`, `.env.production`, `*.pem`, `bin/`, `node_modules/`, `coverage.out` also ignored; `.env.example`, `.golangci.yml`, `go.sum`, `test/load/RESULTS.md` → rc=1, i.e. committable (negation verified on exit code, not on `-v` output). (3) CRLF/LF: `git ls-files --eol` → `i/lf w/lf` for all 54 files; no committed blob contains a CR byte; a deliberately CRLF-authored file was normalized to LF in the index on `git add`. LICENSE is the canonical Apache-2.0 text (11 358 bytes, sha256 `cfc7749b…3d30`) per ADR-0012. KI-002 closed. **`CODEOWNERS` is inert** — placeholder owner, tracked as KI-007/IR-009 |
| IR-003 | 0 | Author the engineering documentation baseline | DONE | — | 45 documents present (`docs/**` + `AGENTS.md`, `CLAUDE.md`, `README.md`); every file in `README.md#documentation` exists and is non-placeholder; all internal links resolve (checked by script, 2026-09-01 — automated check is IR-004, see KI-005) |
| IR-004 | 0 | Documentation consistency tooling (`make docs-check`) | DONE | IR-001, IR-003 | 2026-09-02: `make docs-check` passes (49 documents, 351 relative links, 92 tasks, 390 test references); an injected missing-document link exits 2 and names its file/line, then passes after removal. Unit fixtures cover duplicate/orphan IDs, missing dependencies, absent test IDs and range members. `GOFLAGS=-work make test cover lint build` passes with the race detector; checker coverage 91.6%, overall 91.1%, lint 0 issues. `govulncheck` v1.7.0 clean; Gitleaks v8.30.1 clean on source/history using the exact placeholder allowance, a synthetic key is rejected. Windows cleanup remains KI-008/IR-023; `-work` is diagnostic only, not its fix. CI wiring remains IR-021. |
| IR-005 | 0 | Decide initial provider paths | DONE | IR-003 | Accepted ADR-0009 names native Gemini and OpenRouter via the generic adapter. Q1 links to the decision. Documentation checker passed. |
| IR-006 | 0 | Decide configuration authority: file vs. database (Q2) → ADR-0010 | DONE | IR-003 | 2026-09-15: ADR-0010 accepted with YAML authoritative through Phase 6 and PostgreSQL authoritative after transactional seed-on-empty in Phase 7. `PROJECT_SPEC.md` Q2 points to the decision; Phase 3/7 roadmap and IR-040/IR-084 scopes state precedence and reload behavior. `make docs-check` passes: 50 documents, 360 relative links, 95 task IDs, 380 test references. `git diff --check` clean. |
| IR-007 | 0 | Decide the token estimation approach (Q3) → ADR-0011 | DONE | IR-003 | 2026-09-15: ADR-0011 accepted a deterministic text heuristic with per-family real-usage fixtures, a per-sample 0.50–1.50 ratio bound for ≥32-token samples and ≤16-token absolute error below that, plus `unknown` outside verified profiles. Provider usage remains `reported`; estimates remain `estimated` and never appear as exact provider usage. `make docs-check` passes: 51 documents, 364 relative links, 95 task IDs, 380 test references. `git diff --check` clean. |
| IR-008 | 0 | Confirm retention and partitioning defaults (Q5) | DONE | IR-003 | 2026-09-15: `database/schema.md` and the recorded retention decision confirm at least 90 days for monthly request/usage partitions (90–about 121 days at whole-month granularity), archive-manifest verification before drop, and append-only audit retention of at least 400 days and indefinitely by default. `PROJECT_SPEC.md` Q5 is resolved. Runbook §16 makes the deployment operator accountable and treats missing partitions, export/count/digest mismatches, and read-back failures as detected stop conditions. `make docs-check` passes: 51 documents, 364 relative links, 95 task IDs, 380 test references. `git diff --check` clean. |
| IR-009 | 0 | Establish repository conventions (branches, commits, PR checklist) | DONE | IR-002, IR-003 | 2026-09-02: `gh api user` confirms HasnatKhan010; contributor API lists only that account; CODEOWNERS has one all-path rule for it. PR template has six grouped Definition-of-Done checks and all six report fields. `make docs-check` passes; `git diff --check` clean. Workflow records task branches, commit format, owner review, no bot co-authors, and per-task pushes. Branch protection is absent and CI remains IR-021, explicitly documented. KI-007 ownership fixed; legal attribution remains AL-13. |
| IR-199 | 0 | Redesign the public README for first-time visitors | DONE | IR-029 | GitHub GFM rendered headings, navigation, badges, and capability table. go run ./tools/docscheck and git diff --check passed. Preserved the verified IR-029 runtime commands. |
| IR-200 | 0 | Publish community guides and update contributor workflow | DONE | IR-199 | GitHub private reporting enabled and confirmed by API. Documentation checker passed on 55 documents. |
| IR-201 | 0 | Document the minimum Go version in the README quickstart | PLANNED | IR-199 | Match go.mod and verify startup |
| IR-202 | 0 | Add a sample readiness response to the README | PLANNED | IR-199 | Compare with live /ready JSON |
| IR-203 | 0 | Document a quickstart port conflict workaround | IN_PROGRESS | IR-199 | Ubuntu 26.04, Go 1.27.5. Reproduced both port conflicts. Moved the HTTP and metrics listeners to 18081 and 19465. Both HTTP checks returned 200 on 18081 with config and registry ok and ir-chat-large listed. Docs check and git diff --check passed. CI pending. |
| IR-204 | 0 | Illustrate the gateway quickstart and contributor paths | DONE | IR-200 | SVG parsed, GitHub Markdown contains banner, diagram block and issue links. Documentation checker passed. |
| IR-205 | 0 | Publish the project overview on GitHub Pages | DONE | IR-204 | Published via GitHub Pages. Redesign reviewed at five widths from 320 to 1440 px. Verified four endpoint previews, keyboard navigation, both shell options and all four copy payloads. KI-012 resolved. |
| IR-206 | 0 | Interactive 3D gateway on the project site | DONE | IR-205 | Built the local Pages bundle. Verified five viewport widths, simulated touch, keyboard controls, reduced motion, fallback and the three-step request trace. |

## Phase 1 — Basic Gateway

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-010 | 1 | Bootstrap the Go module, layout, Makefile, lint config | DONE | IR-001, IR-002 | `make build` → `bin/gateway.exe`; `bin/gateway.exe -version` → `inferroute c8cf84f (commit c8cf84fd583e, built 2026-09-01T21:49:37+05:00, go1.27.0 windows/amd64)`; no-arg run → `gateway: serving is not implemented yet: the HTTP listeners are IR-013`, rc=1. `make lint` → `0 issues.` (`golangci-lint config verify` rc=0). `make test` → `ok inferroute/cmd/gateway`, rc=0 under `-race -short -shuffle=on`; `make cover` → `total: (statements) 80.0%` + `coverage.html`. `make help`/`fmt`/`clean` verified. **Enforcement proven by execution, not by reading the config:** nine illegal imports were each written and lint failed with the ADR-0008 reference — `apperr→api`, `config→observability`, `observability→store`, `store→provider`, `router→gateway`, `ratelimit→store`, `provider→router`, `gateway→api`, `api→store`; `git status --porcelain` clean afterwards. Both exclusions proven load-bearing the same way. Windows defect found and fixed: depguard matches `files` globs against the **native** path, so a `/`-only glob silently enforces nothing — every glob now carries both separators. Gap found: `-race` needs a C compiler, which IR-001 missed (installed; recorded in `deployment/local.md §1`) and is intermittently flaky on Windows (KI-008 → IR-023) |
| IR-011 | 1 | Configuration loader with fail-fast validation and `Secret` type | DONE | IR-010 | L-01/L-02, L-03 hook and K-07 pass; config coverage 96.6%. `GOFLAGS=-work make test cover lint build docs-check` and `make security` pass (KI-008 still open). Real binary: defaults/YAML `-check-config` → exit 0, `configuration valid`; production fake, prompt logging, short drain and invalid duration → redacted field errors, exit 1; normal startup still refuses missing IR-013 listener. Linux CI 33729457708 and Security 33729457682 green on 6bc0f2a |
| IR-012 | 1 | Structured logging with redaction and the canonical request line | DONE | IR-011 | K-05/K-06: live local HTTP fixture returned 200 and 400 with `X-Request-Id`, exactly one INFO completion each, no header/body/error/serializer canary; K-07 uses the config guard. Concurrent completion calls write once; output failure is surfaced without retry. `GOFLAGS=-work make test cover lint build docs-check` passes; logging coverage 98.9%, total 93.88%. Linux CI 33730759812 and Security 33730759806 green on 2d99f1f. Production request wiring remains IR-013/IR-014; KI-008 remains open |
| IR-013 | 1 | HTTP server, public + internal listeners, graceful shutdown | DONE | IR-011, IR-012 | 2026-09-03: local Linux Go 1.27 container `make test cover build docs-check` passes, API coverage 92.0%, overall 93.26%; Windows/Linux lint clean. L-05/L-06/K-08 pass: held requests drain before flush; real SIGTERM fixture returns 200/exit 0 or forced connection close/nonzero exit. Built Linux binary: `/ready` 503 JSON/no-store, internal `/metrics` 200/process gauges, public `/metrics` 404, SIGTERM logs stopping/stopped and exits 0. Windows binary also verifies pprof 404 by default, opt-in 200 internally/404 publicly; live 80 KiB header test returns 431. CI 33735797801 and Security 33735797764 green on e92faf0. Native Windows full-suite stalls remain KI-010/IR-026; cleanup KI-008/IR-023 and unreachable Windows dependency advisory KI-009/IR-025 remain open |
| IR-014 | 1 | Request ID and panic recovery middleware | DONE | IR-013 | 2026-09-05 owner correction: focused `go test -race -v` passes for trusted/generated request IDs, UUIDv7 and registered-route panic recovery. Execution observed canonical 500 with request ID, safe stack-bearing correlated log, no panic canary, and `inferroute_panics_recovered_total{route="GET /panic"} 1`. `golangci-lint run ./...` reports 0 issues; `make build docs-check` passes. The full native suite again hit documented Windows localhost stalls (KI-010); Linux CI is the full-suite gate. |
| IR-015 | 1 | Canonical error type and single envelope renderer | DONE | IR-012 | 2026-09-05 owner correction: native `GOFLAGS=-work make test cover build docs-check` passes with race detection, 93.08% overall coverage and docscheck reporting no problems; `golangci-lint run ./...` reports 0 issues. Focused renderer execution covers every documented code, exact envelope fields, typed constructor exhaustiveness, bidirectional documentation drift, `errors.Is/As`, Retry-After and cause redaction. Docker verification was unavailable because Docker Desktop did not become ready; the equivalent installed Go toolchain gates passed. |
| IR-016 | 1 | OpenAI chat-completions types and strict validation | DONE | IR-015 | 2026-09-05 owner correction: request/response wire types preserve optional scalars; strict tests cover unknown and known-unsupported fields, messages/content/image URLs, tool calls/definitions/choice, token and sampling ranges, stop, streaming, response formats and depth. Focused `go test -race -cover -v` output passes (openai 85.9%); Windows cleanup then reports KI-008. `go test ./internal/api/openai -run='^$' -fuzz='^FuzzDecode$' -fuzztime=1000000x -parallel=1` completed 1,000,000 executions in 3m47s with no failure. Lint reports 0 issues; build and docs-check pass. |
| IR-017 | 1 | `POST /v1/chat/completions` skeleton returning honest `503` | DONE | IR-016 | 2026-09-08 owner correction: focused endpoint tests pass for A-01/A-07/A-10/A-11/A-14/N-02 and lint reports 0 issues. A built gateway with `max_body_bytes=256` returned canonical JSON and request IDs for valid 503, invalid 400, wrong-media 415, method 405 with `Allow: POST`, and oversized 413; no completion fields were emitted. Build and docs-check pass. Native full-suite localhost cases again hit KI-010 after the endpoint cases passed, and executable cleanup reported KI-008; Linux PR CI is the full-suite gate. |
| IR-018 | 1 | `/health` (liveness) and `/ready` (readiness) | DONE | IR-013 | 2026-09-08: focused race tests pass for dependency-free A-17 liveness, initial not-ready, ready, degraded and irreversible-drain states. Built gateway execution returned `/health` 200 `{"status":"ok"}` and `/ready` 503 with `config:ok` and `registry:not_ready`, JSON content type, request IDs and no-store readiness caching. Lint, build and docs-check pass; native cleanup still reports KI-008. Full Linux PR CI is the suite gate. |
| IR-019 | 1 | Static registry behind the Phase 3 interface + `/v1/models` | DONE | IR-016 | 2026-09-15: focused A-15/A-16 registry/gateway/API race tests pass (registry 100%, gateway 93.8%); lint reports 0 issues, build and docs-check pass. The built gateway returned the documented 200 list and exact-id objects for `ir-chat-large`, canonical request-correlated `404 model_not_found` for an unknown id, and `/ready` 200 with `config:ok` and `registry:ok`; shutdown logged stopping/stopped. The full native API package again hit tracked Windows loopback timeouts (KI-010); Linux PR CI is the full-suite gate. |
| IR-020 | 1 | Request limits, timeouts, security headers, CORS | DONE | IR-014, IR-015 | 2026-09-16: A-07/A-10/A-11/A-12 and policy race tests pass; middleware coverage is 95.0%, lint reports 0 issues, build/docs/security pass. A counting 1 MiB body proves the streaming limiter reads only limit+1 bytes. A built gateway with a 64-byte limit returned canonical 413 for a 100-byte body, canonical request-correlated 404, exact-origin CORS, 204 preflight, all documented security headers and HSTS. Native full-suite HTTP cases again hit KI-010; all other packages passed and Linux PR CI is the full-suite gate. |
| IR-021 | 1 | GitHub Actions CI (build, lint, unit `-race`, security, docs, coverage) | DONE | IR-010, IR-004 | 2026-09-02: clean GitHub runner checks all green: [CI 33597595997](https://github.com/HasnatKhan010/inferroute/actions/runs/33597595997), [security 33597595926](https://github.com/HasnatKhan010/inferroute/actions/runs/33597595926). Coverage 436/478 statements (91.21%); report artifact uploaded. Disposable probe commit a81ab07 failed lint on an unused variable, unit on an explicit assertion, and security on one synthetic key ([CI 33597633656](https://github.com/HasnatKhan010/inferroute/actions/runs/33597633656), [security 33597633649](https://github.com/HasnatKhan010/inferroute/actions/runs/33597633649)); probe was not merged. CLI coverage probes rejected both low total and low critical-package coverage. Local diagnostic race tests, build, lint, docs, and scans also pass; ordinary Windows cleanup remains IR-023. |
| IR-022 | 1 | Test-only fake provider and in-process integration harness | DONE | IR-017, IR-018, IR-019 | 2026-09-16: `make test-integration` passes the fully wired Phase 1 HTTP matrix with no external service; the scripted fake covers error statuses, malformed bodies, deterministic blocking, cancellation, disconnect, request capture and exhaustion at 92.7% coverage. `go list -deps ./cmd/gateway` excludes the fake, and the built production config rejects `enable_fake_provider=true`. Lint/build/docs/security pass; Linux PR CI is the complete race/coverage gate. |
| IR-023 | 1 | Make `-race` test runs deterministic on Windows (KI-008) | DONE | IR-010 | 2026-09-16: Code Integrity event 3077 identifies enforced Smart App Control policy `{0283ac0f-fff1-49ae-ada1-8a933130cad6}` blocking new unsigned Go executables. [Windows CI run 35135835056](https://github.com/HasnatKhan010/inferroute/actions/runs/35135835056) completed 20 consecutive native `make test` race runs (markers 1/20 through 20/20) in 8m21s. The permanent Windows Server 2025 gate runs once per push/PR; no retry, exclusion, or security change was added. |
| IR-024 | 1 | Cross-document contract value consistency (KI-005) | DONE | IR-004 | 2026-09-15: `make docs-check` passes with 52 documents, 366 links, 95 task IDs, 380 test references, and 11 cross-document contract references. Deliberately changing public port 8080→8081 and max attempts 3→4 made it exit 1 with `docs/CONTRACTS.md:18` + `docs/api/endpoints.md:9` and `docs/CONTRACTS.md:26` + `docs/architecture/failure-handling.md:87`; both changes were restored and the gate passed. Changed-package `GOFLAGS=-work go test -race -cover ./tools/docscheck` passes at 91.8%; lint reports 0 issues; build passes. The full native suite hit the existing KI-010 loopback timeouts after all docscheck tests passed; Linux PR CI is the full-suite gate. |
| IR-025 | 1 | Resolve Windows dependency advisory and Go minimum compatibility (KI-009) | DONE | IR-013 | 2026-09-16: the supported-toolchain decision moves the floor to Go 1.26 under PROJECT_SPEC C4; client_golang v1.24.1 and x/sys v0.47.0 remove GO-2026-5024. Go 1.26.8 completed a full build and native Windows `govulncheck -show verbose ./...` found no vulnerabilities. CI builds and race-tests Go 1.26.8 and 1.27.1 and scans Linux and Windows; native local test execution remains blocked by KI-008. |
| IR-026 | 1 | Diagnose Windows loopback test timeouts (KI-010) | DONE | IR-013 | 2026-09-17: the protected workstation's approved gateway completed 100 raw TCP and 100 independent curl requests with zero failures; Windows CI completed 20 consecutive full race suites. Permanent push and PR gates [35176580219](https://github.com/HasnatKhan010/inferroute/actions/runs/35176580219) and [35176584080](https://github.com/HasnatKhan010/inferroute/actions/runs/35176584080) each passed the full race suite, build, and both 100-request probes without retries or weakened checks. |
| IR-027 | 1 | Return not-ready for a nil public-router readiness gate (KI-011) | DONE | IR-013 | PR #5 review follow-up: regression commit e0ecbd9 reproduces the nil-pointer panic; e50c116 returns the existing 503 JSON/no-store response without creating a second gate. Live Linux HTTP fixture observed 503 and the exact headers/body; missing Server readiness is still rejected. `make test cover build docs-check`, focused race tests and lint pass; API coverage 92.0%, overall 93.26%. CI 33757643660 and Security 33757643666 green on e50c116 |
| IR-029 | 1 | Verify and document the public contributor quickstart | DONE | IR-019, IR-021 | Fresh Windows clone with no .env: the README source command started the gateway on Go 1.27.0. Both routes returned 200 JSON: /ready reported config and registry ok, and /v1/models listed ir-chat-large. go run ./tools/docscheck and git diff --check passed. |

## Phase 2 — Provider Abstraction

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-030 | 2 | Provider interfaces, normalized types, 16 error kinds | DONE | IR-016 | 2026-09-20: compile-time `Provider`/`Stream` assertions and the 16-kind exhaustiveness/redaction/error-chain tests pass under `go test -race ./internal/provider`; provider coverage is 100.0% on this branch and `make lint` reports 0 issues, including the provider depguard rules. GitHub CI 35507410846 and Security 35507410856 are green on 499dd4b: build, race unit, coverage, lint, docs-check, minimum-Go, native Windows race, Linux/Windows vulnerability and secret scans all passed. This task defines types only, so it has no runtime request surface to exercise. |
| IR-031 | 2 | Error classification and `Kind` → client code mapping | DONE | IR-030, IR-015 | 2026-09-20: `go test -race ./internal/provider ./internal/apperr` passes; provider coverage is 100.0% on this branch, `make lint` reports 0 issues, `make docs-check` and `git diff --check` pass. The executed 16-row policy matrix verifies same-provider retry, fallback, breaker participation, client code and HTTP status for every `Kind`; focused cases prove unknown-status classification, compatible status-bound hints, transport cancellation/deadline/network classification, cause wrapping, and malformed-response mapping. GitHub CI 35508537602 and Security 35508537598 are green on 020a0b0, including coverage, minimum-Go, native Windows race, vulnerability and secret scans. The provider-error decision records that IR-031 emits explicit `KindUnknown` and IR-038 owns the corresponding registered metric. |
| IR-032 | 2 | Outbound HTTP client factory with SSRF controls | DONE | IR-011, IR-030 | 2026-09-20: `go test -race ./internal/provider ./internal/apperr` passes; provider coverage is 98.9%, `make lint` reports 0 issues, `make docs-check` and `git diff --check` pass. Executed tests prove DNS is resolved once and only vetted IP literals are dialed; mixed/private/loopback/link-local/CGNAT/multicast/unspecified answers are refused before dial; metadata redirects return `ErrRedirectDenied`; the configured 16 MiB default and custom decoded-body caps yield `KindMalformedResponse`, remain failed after overflow, and close bodies. Timeout/pool defaults and error paths are covered. GitHub CI 35509044235 and Security 35509044218 are green on 24799fb, including coverage, minimum-Go, native Windows race, vulnerability and secret scans. |
| IR-033 | 2 | Shared provider contract test suite | DONE | IR-030, IR-031, IR-032 | 2026-09-20: the fixed Phase 2 catalogue passes against the conforming test adapter and rejects deliberate field-normalization, error-classification, internal-retry, capability-declaration, and health-classification defects. Missing factories, adapters, and required observers fail closed; the shared fuzz wrapper executes its bounded seed corpus. `make lint` reports 0 issues, `make docs-check` and `git diff --check` pass. GitHub CI 35523824784 and Security 35523824818 are green on 299b296: race unit tests, 97.1% `providertest` coverage, 90.0% overall coverage, minimum-Go build/tests, native Windows race tests, Linux/Windows vulnerability checks, and secret scanning all passed. |
| IR-034 | 2 | Native Gemini adapter | IN_PROGRESS | IR-033, IR-005 | Live Go health, text and two-turn function calling passed on gemini-3.1-flash-lite with reported usage. Direct gemini-3.8-flash generation returned 200 but subsequent Go generation attempts timed out or returned overload. Captured HTTP 401 and a Flash-Lite quota 429 without Retry-After. Live probes stopped on quota exhaustion. Race coverage 95.0%. Injected faults exercise the shared assertions. Matching captures remain open under KI-004. |
| IR-035 | 2 | Generic OpenAI-compatible adapter (ADR-0014) | DONE | IR-033, IR-005 | Google Chat Completions returned HTTP 200 on Gemini 3.5 Flash-Lite and 3.6 Flash. Live adapter health, text and signed tool turns passed on 3.5. All 26 contract scenarios passed with replays and explicit fault injection. Race coverage 94.3%. KI-004 tracks later 3.6 timeouts and #13 tracks OpenRouter. |
| IR-036 | 2 | Provider construction from config, credential refs, URL allow-list | PLANNED | IR-034, IR-035, IR-011 | L-04; disallowed `base_url` fails startup; no credential in any output |
| IR-037 | 2 | Wire the single-provider request path (replaces the `503`) | PLANNED | IR-036, IR-017 | A-19, A-20, A-25; a real completion recorded end to end |
| IR-038 | 2 | Provider metrics and attempt spans | PLANNED | IR-037 | K-01 (provider subset), K-02, K-03; no content in any attribute |
| IR-039 | 2 | SDK compatibility CI job (Python + Node) | PLANNED | IR-037, IR-022 | A-22, A-23; both official SDKs work unmodified |

## Phase 3 — Model Registry + Aliases

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-040 | 3 | Registry configuration schema (models, aliases, routes, prices) | PLANNED | IR-036, IR-006 | D-02, D-03; one fixture per validation failure |
| IR-041 | 3 | Immutable snapshot with atomic swap and `SIGHUP` reload | PLANNED | IR-040, IR-019 | D-14, D-15, L-08; no torn reads under `-race`; failed reload keeps previous |
| IR-042 | 3 | Model and alias resolution | PLANNED | IR-041 | D-01, D-02, A-16; alias remap + `SIGHUP` changes upstream with no restart |
| IR-043 | 3 | Capability declaration and satisfaction checks | PLANNED | IR-042 | D-07; incapable model rejected before any provider call |
| IR-044 | 3 | `/v1/models` from the registry; **delete** the static implementation | PLANNED | IR-042, IR-019 | A-15, A-16; `internal/registry/static.go` no longer exists |
| IR-045 | 3 | Registry startup validation and diagnostics | PLANNED | IR-041 | D-02, D-03 + no-enabled-route case; each failure names its config path |

## Phase 4 — Routing

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-050 | 4 | Candidate assembly and ordered filter chain with drop reasons | PLANNED | IR-043 | D-07, D-11, D-12; empty candidate set yields `503`, never `500` |
| IR-051 | 4 | `priority` strategy | PLANNED | IR-050 | D-04; attempt order fully deterministic |
| IR-052 | 4 | `round_robin` strategy (per-instance, documented limitation) | PLANNED | IR-050 | D-05 (unit half); even within tolerance |
| IR-053 | 4 | `weighted` strategy with injected random source | PLANNED | IR-050 | D-06; 10 000 draws within tolerance; weight 0 never selected |
| IR-054 | 4 | Routing decision record, logs, and metrics | PLANNED | IR-050–IR-053 | D-12, K-01 (routing subset); decision reconstructible from logs alone |
| IR-055 | 4 | Integrate the router into the request path (first candidate only) | PLANNED | IR-054, IR-037 | D-13, A-20; router provably invoked exactly once per request |

## Phase 5 — Reliability

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-060 | 5 | Timeout hierarchy and deadline propagation | PLANNED | IR-055 | E-07; client-visible latency never exceeds the request deadline |
| IR-061 | 5 | Retry executor: bounded attempts, full jitter, retry budget | PLANNED | IR-060, IR-031 | E-02–E-06; delays in range and non-constant; terminal kinds never retried |
| IR-062 | 5 | Circuit breaker (per provider) | PLANNED | IR-061 | E-08–E-12, D-10; full transition table under an injected clock |
| IR-063 | 5 | Health checker and health filter | PLANNED | IR-062, IR-030 | E-16, D-09, C-12; unhealthy provider dropped with reason `unhealthy` |
| IR-064 | 5 | Fallback across candidates | PLANNED | IR-061, IR-055 | E-13; provider A at 100% failure yields 0% client errors while B is healthy |
| IR-065 | 5 | Commit-point guard (no retry after first flushed byte) | PLANNED | IR-064 | N-04; post-flush failure produces no further attempt |
| IR-066 | 5 | Per-provider concurrency limiting | PLANNED | IR-064 | E-17; cap never exceeded under concurrent load |
| IR-067 | 5 | Reliability metrics and attempt-summary logging | PLANNED | IR-060–IR-066 | K-01 (reliability subset); a fallback chain visible in one log line |

## Phase 6 — Authentication + Rate Limiting

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-070 | 6 | API key format, generation, HMAC-SHA256 verification, dummy-HMAC path | PLANNED | IR-011 | B-02, B-06, L-03; unknown-key vs. wrong-secret timing indistinguishable |
| IR-071 | 6 | `KeyStore` interface + file/in-memory implementation | PLANNED | IR-070 | B-05; file store refused in production config |
| IR-072 | 6 | Authentication middleware with uniform `401` | PLANNED | IR-071, IR-015 | B-01–B-08, N-03, N-10; every non-public route enumerated from the route table |
| IR-073 | 6 | Scopes, roles, and per-key model allow-list | PLANNED | IR-072, IR-044 | B-09, B-10, B-12; full scope × endpoint matrix |
| IR-074 | 6 | Token-bucket rate limiter (in-process) behind the `Limiter` interface | PLANNED | IR-072 | F-01, F-02, F-08 (estimate half); exact refill math across time steps |
| IR-075 | 6 | Rate-limit middleware, headers, and `429` semantics | PLANNED | IR-074 | F-03, F-09; headers consistent with enforcement; no bypass vector |
| IR-076 | 6 | Auth and rate-limit observability | PLANNED | IR-072, IR-075 | K-01 (auth subset), K-02, K-06; key plaintext absent from every surface |

## Phase 7 — PostgreSQL + Redis

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-080 | 7 | Migration tooling, initial schema, roles, monthly partitions | PLANNED | IR-076 | G-01–G-05, G-09; `make migrate-up` yields exactly the documented schema |
| IR-081 | 7 | `pgx` pool, query conventions, instrumentation | PLANNED | IR-080 | G-08, G-10, K-01 (postgres subset); no concatenated SQL |
| IR-082 | 7 | Repositories (hand-written SQL, no ORM) | PLANNED | IR-081 | G-04 + per-repository integration tests; no secret material in any table |
| IR-083 | 7 | Postgres-backed key store with a short-TTL cache | PLANNED | IR-082, IR-071 | B-13, B-14; revocation ≤ 30 s; **a Postgres outage never yields a wrongful `401`** |
| IR-084 | 7 | Registry from the database per ADR-0010 | PLANNED | IR-082, IR-041, IR-006 | D-14, D-15 (store-backed), G-04; precedence matches the ADR |
| IR-085 | 7 | Redis client, key constructors, TTL discipline | PLANNED | IR-081 | N-09 + prefix allow-list test; every key has a TTL |
| IR-086 | 7 | Distributed rate limiting (Lua token bucket, fail-open) | PLANNED | IR-085, IR-074 | F-04–F-07; 200 goroutines admit exactly `capacity`; two instances share one budget ±1 |
| IR-087 | 7 | Shared breaker, health, and round-robin state | PLANNED | IR-085, IR-062, IR-063, IR-052 | E-15, D-05 (store-backed); remote CLOSED never overrides local OPEN |
| IR-088 | 7 | Dependency degradation matrix and real `/ready` | PLANNED | IR-083–IR-087 | A-18, F-06 + Redis/Postgres rows of `TESTING_STRATEGY §6`; Redis stopped ⇒ requests still succeed |

## Phase 8 — Usage + Cost Tracking

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-090 | 8 | Usage extraction and `usage_source` normalization | PLANNED | IR-088 | H-05, C-01; estimated usage never labeled as reported |
| IR-091 | 8 | Cost calculation from per-attempt price snapshots | PLANNED | IR-090 | H-03, H-04, G-06; hand-computed total matches exactly; history immutable |
| IR-092 | 8 | Token estimator per ADR-0011 | PLANNED | IR-090, IR-007 | Bound tests + H-05 on a fixture corpus |
| IR-093 | 8 | Asynchronous usage writer (bounded buffer, batched, idempotent) | PLANNED | IR-091, IR-082 | H-01, H-02, H-07–H-10; N requests ⇒ exactly N rows; zero added latency |
| IR-094 | 8 | Spend caps with `402 quota_exceeded` | PLANNED | IR-093, IR-086 | F-10; correct (slower) with Redis down |
| IR-095 | 8 | Usage aggregation queries and `GET /admin/v1/usage` | PLANNED | IR-093, IR-073 | G-07, B-11; every aggregate uses an index; ownership enforced |
| IR-096 | 8 | Cost and usage observability | PLANNED | IR-093 | K-01 (usage subset); the two cost totals are both visible and explained |

## Phase 9 — Streaming + Caching + `/v1/responses`

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-100 | 9 | SSE streaming for `/v1/chat/completions` | PLANNED | IR-096, IR-030 | J-01–J-03, C-02, C-09, E-14, N-04; flat memory on a 100k-token stream (measured) |
| IR-101 | 9 | Stream lifecycle: cancellation, idle timeout, terminal events | PLANNED | IR-100 | J-04–J-08, H-11; no goroutine or connection leak after N streams |
| IR-102 | 9 | Response cache (exact-match, per-key scoped) | PLANNED | IR-101, IR-085 | I-01–I-10, H-06, N-05; cross-key isolation proven; Redis down ⇒ all misses |
| IR-103 | 9 | `POST /v1/responses` (stateless subset) | PLANNED | IR-100 | A-21; every unsupported field returns the documented error |
| IR-104 | 9 | Streaming and cache observability | PLANNED | IR-100–IR-102 | K-01 (streaming/cache subsets); TTFB measurable per provider |

## Phase 10 — Observability

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-110 | 10 | Complete the metric catalogue and cardinality guard | PLANNED | IR-104 | K-01, K-02 in both directions; no label accepts unbounded input |
| IR-111 | 10 | OpenTelemetry tracing with an attribute allow-list | PLANNED | IR-110 | K-03, K-04; `request_id` ↔ trace navigable; no content in spans |
| IR-112 | 10 | Freeze the log schema; extend the redaction canary suite | PLANNED | IR-111 | K-05–K-07, N-01; canary absent from logs, labels, spans, bodies |
| IR-113 | 10 | Prometheus rules and Grafana dashboards as code | PLANNED | IR-110 | Every alert fires against a synthetic scenario and names a runbook section |
| IR-114 | 10 | Observability compose profile end to end | PLANNED | IR-113 | Clean clone ⇒ dashboards populated and a trace visible. **Completes the 1.0 MVP** |

## Phases 11–15 — decomposition first

| ID | Phase | Task | Status | Dependencies | Verification |
|----|-------|------|--------|--------------|--------------|
| IR-120 | 11 | Decompose Phase 11 (Dashboard) into granular tasks; resolve Q4 via ADR | PLANNED | IR-114 | New rows IR-121+ exist in the plan and here, each with tests and acceptance |
| IR-130 | 12 | Decompose Phase 12 (Load Testing) into granular tasks | PLANNED | IR-114 | New rows IR-131+ cover LS-1…LS-15 |
| IR-140 | 13 | Decompose Phase 13 (Security Hardening) after a threat-model re-review | PLANNED | IR-114 | New rows IR-141+ cover every S-requirement with an automated test |
| IR-150 | 14 | Decompose Phase 14 (Production Deployment) into granular tasks | PLANNED | IR-130, IR-140 | New rows IR-151+ include backup/restore and rollback exercises |
| IR-160 | 15 | Decompose Phase 15 (Advanced Routing) using real latency and cost data | PLANNED | IR-130 | New rows IR-161+; adaptive/ML, semantic routing, hedging remain out of scope |

---

## Currently actionable

IR-034 passed live on the [ADR-0013](adr/0013-gemini-verification-model.md) model and needs matching error captures. OpenRouter verification is separate from IR-035 under issue #13 (KI-004).
See [ADR-0009](adr/0009-initial-provider-adapters.md) for the selected paths.

## Deferred and out of scope

| Item | Status | Reason / revisit condition |
|------|--------|----------------------------|
| Adaptive and ML-based routing | DEFERRED | Requires production traffic data. Revisit after Phase 15 ships `latency_aware`. |
| Semantic / similarity caching | DEFERRED | Correctness risk without an embedding evaluation. Revisit after Phase 12 quantifies cache value. |
| Request hedging | DEFERRED | Doubles cost; needs the latency data from Phase 12 to justify. |
| Multi-region active/active | DEFERRED | Out of 1.0 scope. Revisit only against a concrete requirement. |
| Fine-tuning, embeddings, audio, image endpoints | DEFERRED | Not in the 1.0 API surface ([PROJECT_SPEC.md](PROJECT_SPEC.md) N-series). |
| Prompt/completion capture in traces or logs | **Out of scope by design** | A privacy decision, not a missing feature. See [SECURITY_MODEL.md](SECURITY_MODEL.md). |
