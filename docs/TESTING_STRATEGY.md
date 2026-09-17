# Testing Strategy

Status: **Authoritative**
Last updated: 2026-09-01
Matrix: [testing/test-matrix.md](testing/test-matrix.md) · Load: [testing/load-testing.md](testing/load-testing.md)

Tests are the only mechanism by which a task can be called `DONE`
([DEFINITION_OF_DONE.md](DEFINITION_OF_DONE.md)). "It works, I checked manually" is not
evidence that survives the next change.

---

## 1. Principles

1. **Test behavior, not implementation.** A test that breaks on a refactor with unchanged
   behavior is a liability. Assert on inputs and outputs, not on internal call sequences.
2. **Every bug becomes a test first.** Reproduce, then fix. A fix without a regression test
   is an invitation for the bug to return.
3. **Failure paths get equal weight.** This is a reliability product; the retry, breaker, and
   degradation paths are the product, not edge cases.
4. **No network in unit or integration tests.** Real provider calls are manual verification
   steps recorded in the task, never CI dependencies. CI must be deterministic and offline.
5. **Fakes over mocks.** Prefer a small in-process fake provider/store with real behavior
   over expectation-based mocks. Mocks assert how code is called; fakes let you assert what
   happened.
6. **Deterministic by construction.** Clock, randomness, and IDs are injected
   (`Clock`, `rand.Source`, `IDGen`). No `time.Sleep` for synchronization — use channels,
   fake clocks, and `synctest`-style stepping.
7. **Table-driven Go tests** with named cases; the case name is what appears in CI output, so
   it must identify the scenario without reading code.
8. **Parallel by default** (`t.Parallel()`), `-race` always on in CI. A test that fails under
   `-race` is a bug in the code until proven otherwise.
9. **A test with no assertion is not a test.** Compilation and absence of panics is not
   verification.
10. **Coverage is a diagnostic, not a target.** 80% overall / 90% on `router`, `reliability`,
    `provider`, `auth`, `usage` is the expectation; gaming it with getters-and-setters tests
    is worse than lower coverage.

## 2. Test levels

| Level | Location | Runtime | Dependencies | Gates |
|-------|----------|---------|--------------|-------|
| **Unit** | `internal/**/ *_test.go` | < 5 s total | none | every push |
| **Contract (provider)** | `internal/provider/**/contract_test.go` | < 10 s | recorded fixtures | every push |
| **Integration (in-process)** | `test/integration/` | < 60 s | `httptest` + fakes | every push |
| **Integration (with stores)** | `test/integration/` tagged `//go:build integration` | < 3 min | Postgres + Redis via Testcontainers/compose | every push (separate CI job) |
| **API / compatibility** | `test/integration/api/` | < 60 s | official OpenAI SDKs against a running gateway | every push (Phase 2+) |
| **Security** | `test/integration/security/` | < 60 s | fakes | every push |
| **Load** | `test/load/` (k6) | 5–60 min | stub upstream | nightly + before release |
| **Soak** | `test/load/soak.js` | 2–8 h | stub upstream | before release |
| **Manual verification** | recorded in the task entry | — | live providers | per task, once |

## 3. Unit tests

Scope: one package, no I/O, no sleeping, no shared state.

Mandatory unit coverage per subsystem:

| Package | Must cover |
|---------|-----------|
| `config` | Every field's parsing, defaults, and validation failure; missing required secrets |
| `apperr` | Every code's status/type/envelope; `errors.Is/As` behavior; no `Cause` leakage into the body |
| `api/openai` | Every validation rule, both accept and reject; strict-field rejection; golden request/response marshaling |
| `auth` | Key parse, HMAC verify, constant-time compare, expiry/disable/revoke, dummy-hash timing path |
| `ratelimit` | Bucket refill math, burst, clock skew, header values, boundary at exactly the limit |
| `registry` | Alias/model resolution, duplicate detection, capability satisfaction per capability, config validation |
| `router` | Each strategy's ordering, filter precedence, empty-candidate handling, decision-record completeness, distribution statistics |
| `reliability` | Classification→policy matrix, backoff bounds, breaker transition table, deadline arithmetic |
| `provider` | Normalization, classification, `Kind` mapping, capability declarations |
| `cache` | Key canonicalization invariance and sensitivity, eligibility matrix, scoping |
| `usage` | Cost math incl. missing prices, estimator bounds, rounding, buffer overflow accounting |
| `observability` | Redaction of every sensitive field, metric registration, label cardinality guard |

## 4. Contract tests (providers)

One shared table-driven suite runs against **every** adapter, driven by recorded HTTP
fixtures in each adapter's `testdata/`. The full case list is in
[architecture/provider-system.md §10](architecture/provider-system.md#10-contract-test-suite-shared-phase-2).

Rules:
- Adding an adapter without passing the suite is not a completed task.
- **No adapter-specific exemptions** without an ADR. An exemption means normalization is
  leaking, which is the one thing the provider abstraction exists to prevent.
- Fixtures are captured from real providers once, sanitized of credentials, and committed.
  A hand-written "what I think the provider returns" fixture tests our imagination.

## 5. Integration tests

Black-box HTTP tests against a fully wired gateway (`httptest.Server` or a real process),
using fake providers with injectable behavior: latency, status codes, malformed bodies,
truncated streams, connection resets, slow bodies.

Store-backed tests use real PostgreSQL and Redis — never in-memory substitutes. SQL behavior
(constraints, partitions, index usage, transaction semantics) cannot be verified against a
fake, and Lua atomicity certainly cannot.

Every store-backed test creates its own schema/namespace and cleans up, so tests are
parallel-safe and order-independent.

## 6. Failure and degradation tests

A first-class category, not an afterthought. Each scenario has an explicit expected outcome:

| Scenario | Expected |
|----------|----------|
| Provider returns 500 / 503 / 429 / connection reset | Retry or fallback per policy; client sees success when an alternate exists |
| Provider hangs past the attempt timeout | Attempt abandoned, fallback attempted, deadline respected |
| Provider returns malformed JSON / oversized body | `502 upstream_invalid_response`, memory bounded |
| Provider truncates a stream mid-way | Terminal SSE error event, **no retry**, partial usage recorded |
| All providers unhealthy | `503 no_provider_available` with the dominant reason |
| Redis stopped | Rate limiting, cache, breaker, cursors each degrade per [design/redis-usage.md](design/redis-usage.md); requests succeed |
| PostgreSQL stopped | Cached auth/registry serve within TTL; usage buffers then drops with a counter; admin fails |
| Client disconnects mid-stream | Upstream cancelled within 100 ms; `client_disconnect` recorded |
| Usage buffer full | Overflow counted, response unaffected |
| SIGTERM during in-flight requests | In-flight complete, usage flushed, no new connections accepted |
| Clock jump | Rate limits and breakers do not admit unbounded traffic |

## 7. Security tests

Enumerated in [SECURITY_MODEL.md §12](SECURITY_MODEL.md#12-security-testing-requirements).
Two are mandatory and non-negotiable:

- **Redaction canary**: a unique secret string injected into every input surface (headers,
  body, provider response, provider error) must appear in **no** log line, metric label, span
  attribute, or HTTP response body.
- **Auth coverage**: an assertion that every registered route except the documented public set
  rejects an unauthenticated request. Implemented by enumerating the router's route table, so
  a newly added endpoint cannot silently be unauthenticated.

## 8. Load and performance tests

See [testing/load-testing.md](testing/load-testing.md). Load tests exist to *measure*, not to
pass — Phase 12 turns the objectives in `PROJECT_SPEC §9.1` into numbers, and every
unmet objective becomes an entry in [KNOWN_ISSUES.md](KNOWN_ISSUES.md) with a follow-up task.

## 9. Test data and fixtures

| Kind | Location | Rules |
|------|----------|-------|
| Provider HTTP fixtures | `internal/provider/<name>/testdata/` | Captured from real providers, credentials scrubbed, committed |
| Golden API responses | `test/integration/testdata/golden/` | Regenerated only with `-update` and reviewed as a diff |
| SQL seed data | `test/integration/testdata/seed/` | Minimal; each test creates what it needs |
| Config fixtures | `internal/config/testdata/` | Include invalid configs; validation failures are behavior |

Golden files are reviewed like code. An unexplained golden-file diff in a PR is a red flag,
not a formality.

## 10. CI pipeline

IR-021 implements `build`, `lint`, `unit`, `docs-check`, `security`, and `coverage` on Ubuntu
24.04. Primary jobs use Go 1.27.1; minimum-version build and race jobs use Go 1.26.8. Each job runs
its Makefile target; action revisions and scanner versions are pinned. Pushes
and pull requests receive the same checks with read-only permissions. The security workflow also
runs `govulncheck` on Windows Server 2025 so Windows-only dependency paths are scanned natively.
Other rows below remain phase-specific planned jobs. In particular, container image scanning
starts when there is a container image; it is not claimed by the current security job.

`make cover` also runs `make coverage-check`, which reads the statement counts in `coverage.out`:
80% overall and 90% for each package under `router`, `reliability`, `provider`, `auth`, and `usage`.
The checker fails on empty or malformed profiles, and uses unrounded counts at threshold boundaries.
Coverage artifacts are retained for 14 days. Test bodies remain network-independent; installing
tools and querying the vulnerability database are explicit CI setup/security operations.

| Job | Runs | Blocking |
|-----|------|----------|
| `build` | `go build ./...` (+ `web` build from Phase 11) | yes |
| `lint` | `golangci-lint run` (one command: the linters, the `govet` checks, and the `gofumpt` check) | yes |
| `unit` | `go test -race -short ./...` | yes |
| `minimum-build` / `minimum-unit` | Build and race tests on Go 1.26.8 | yes |
| `docs-check` | `make docs-check` | yes |
| `integration` | `go test -race -tags=integration ./test/...` with Postgres + Redis services | yes |
| `sdk-compat` | Official OpenAI SDK scripts against a running gateway (Phase 2+) | yes |
| `security` | `govulncheck`, `gitleaks`, Trivy image scan | yes (high/critical) |
| `windows-vulnerability` | Native Windows `govulncheck` | yes |
| `windows-unit` | Native Windows race tests plus raw TCP/curl loopback probes | yes |
| `migrations` | Fresh migrate + upgrade-from-previous-release | yes (Phase 7+) |
| `coverage` | Report + per-package thresholds | yes (thresholds), advisory otherwise |
| `load-smoke` | Short k6 smoke (1 min) | advisory (Phase 12+) |
| `load-nightly` | Full k6 suite | non-blocking, results published |

Flaky tests are quarantined with a tracking task within one day, or deleted. A tolerated
flaky test destroys trust in the whole suite, and then nobody reads failures.

## 11. Local commands

```bash
make test              # unit, short, race, order shuffled
```

```bash
make lint              # golangci-lint run: linters + govet checks + gofumpt check
```

```bash
make cover             # coverage profile, printed total, and coverage.html
```

```bash
make docs-check        # documentation: links, IDs, and repeated contract values
```

`make docs-check` validates relative inline Markdown links and heading anchors across repository
Markdown files (excluding generated, dependency, and fixture directories). It cross-checks task
definitions between the plan and status tables, and checks test IDs such as `A-01` in the plan's
Tests fields and the status table's Verification column against
[testing/test-matrix.md](testing/test-matrix.md), including every member of a test ID range. It also
checks explicit contract references against [CONTRACTS.md](CONTRACTS.md), including the visible
value beside each marker, so implemented and planned ports, environment names, metric names, error
codes, table names, and reliability defaults share one authority. Test prefixes come from the
matrix; other identifier families are ignored. Reference-style links, full CommonMark parsing, and
external URLs are not checked.

`make test` and `make cover` pass `-race`, which requires cgo and therefore a C compiler
([deployment/local.md §1](deployment/local.md)).

```bash
make test-integration  # in-process gateway suite; fakes only, no external network
```

```bash
make test-all          # unit plus in-process integration (same complete set as make test)
```

IR-022 supplies both targets and makes the in-process integration package part of ordinary
`make test`. Store-backed integration targets are added with the Phase 7 stores; they will use real
PostgreSQL and Redis rather than replacing them with fakes.

## 12. Test naming and structure

```go
func TestRouter_Select_WeightedDistribution(t *testing.T) {
    t.Parallel()
    tests := []struct {
        name    string
        weights []int
        want    map[string]float64 // expected share, ±tolerance
    }{
        {name: "ninety_ten_split", weights: []int{90, 10}, want: map[string]float64{"a": 0.90, "b": 0.10}},
        {name: "zero_weight_never_selected", weights: []int{100, 0}, want: map[string]float64{"a": 1.0, "b": 0.0}},
    }
    // ...
}
```

- `Test<Type>_<Method>_<Scenario>`; scenario names in `snake_case`, describing the situation,
  not the expectation ("empty_candidate_list", not "returns_error").
- One behavior per case. A case asserting five unrelated things reports one failure and hides four.
- Assertion failures state expected vs actual, with the inputs. `t.Fatalf("got %v, want %v (input %v)", …)`.

## 13. What must never be done

| Never | Why |
|-------|-----|
| Call a real provider in an automated test | Non-deterministic, costs money, breaks offline CI |
| `time.Sleep` to wait for a goroutine | Flaky by construction; use channels or a fake clock |
| Assert on log output as the primary verification | Logs are for humans; assert on behavior and metrics |
| Share mutable state between tests | Order-dependent failures |
| Skip tests to make CI green | Either fix, quarantine with a task, or delete |
| Commit `t.Skip` without a task ID in the message | A silently skipped test is a lie about coverage |
| Write a test that mirrors the implementation line by line | Locks in the implementation and verifies nothing |
| Mark a task `DONE` with a failing or missing test | Violates the Definition of Done |
