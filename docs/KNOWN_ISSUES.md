# Known Issues

Status: **Authoritative**
Last updated: 2026-09-01
Related: [TASKS.md](TASKS.md) · [ROADMAP.md](ROADMAP.md) ·
[operations/troubleshooting.md](operations/troubleshooting.md)

Every known defect, gap, limitation, and unverified assumption lives here. The purpose is honesty:
a limitation that is written down is manageable, and one that is not written down surfaces during
an incident.

Rules:

- **Every entry has a task ID** in [TASKS.md](TASKS.md), or it is explicitly marked as an accepted
  limitation with a reason.
- An entry is removed only when the fix has shipped **and** a test prevents the regression.
- "Not yet implemented" belongs in [ROADMAP.md](ROADMAP.md), not here. This file is for things that
  are wrong, surprising, or incomplete *relative to what we claim*.
- Discovering a defect while working on something else means adding an entry, not fixing it inline
  ([DEVELOPMENT_WORKFLOW.md §7](DEVELOPMENT_WORKFLOW.md#7-handling-discovered-work)).

Severity: **S1** breaks correctness, security, or billing · **S2** operationally significant ·
**S3** annoyance or gap · **S4** cosmetic or documentation.

---

## 1. Open issues

| ID | Sev | Issue | Impact | Task | Status |
|----|-----|-------|--------|------|--------|
| KI-004 | S3 | The Go adapter passed live on Flash-Lite. gemini-3.8-flash metadata returned 200 but generation timed out or returned overload. A negative authentication probe captured 401. Flash-Lite returned quota 429 without Retry-After on an input-limit probe and allowed the safety test. OpenRouter authentication passed but free generation returned 429. | Use Flash-Lite per ADR-0013 and collect matching Gemini errors for transient rate limits with and without Retry-After, 500, context and safety. Injected faults cannot close this gap. IR-035 passed the shared suite with injected faults and live 3.5 Flash-Lite tool turns. After direct 3.6 generation succeeded, adapter probes hit the response-header timeout. Track OpenRouter separately under #13. | IR-034, IR-035 | Open |
| KI-005 | S3 | **Repeated contract values required a machine-checkable authority.** IR-004 originally checked links, task definitions, dependencies, and test references only. | Contract values could drift even when the link and identifier checks passed. | IR-024 | Resolved 2026-09-15 — `docs/CONTRACTS.md` declarations and adjacent references cover implemented and explicitly planned values |
| KI-006 | S4 | **No document has been validated against a running system.** All runbook procedures, troubleshooting tables, deployment steps, and performance targets are designed, not observed. | Commands, metric names, and query shapes may need correction on first real use. Every operational document is marked accordingly. | IR-114, IR-130, IR-150 | Open — expected |
| KI-008 | S3 | **The original Windows Go temporary executable cleanup failure is superseded by enforced Smart App Control.** Sharing violations were reproduced on 2026-09-02; the former lock owner was not captured. The machine now deterministically blocks newly built unsigned test executables under `VerifiedAndReputableDesktop`. | Native local source builds cannot be a reliable verification surface while Smart App Control is enforced. IR-023 uses a clean Windows CI reference and keeps the workstation protection enabled. | IR-023 | Resolved 2026-09-16 — 20 consecutive native Windows CI race runs passed |
| KI-009 | S3 | **Prometheus's Windows dependency included an unreachable advisory.** `govulncheck -show verbose ./...` reported GO-2026-5024 in `golang.org/x/sys/windows` v0.35.0, but no call to its affected `NewNTUnicodeString` symbol. | IR-025 raised the supported minimum to Go 1.26 under PROJECT_SPEC C4, upgraded client_golang to v1.24.1 and x/sys to v0.47.0, and added native Windows scanning. | IR-025 | Resolved 2026-09-16 |
| KI-010 | S3 | **Windows localhost tests intermittently timed out before reaching handlers on the original workstation.** IR-013 focused tests passed while multi-package and serial-package diagnostics failed. | IR-023 identified enforced Smart App Control as the workstation execution constraint. IR-026 moved native verification to a clean Windows reference: 20 full race suites passed, and permanent raw TCP plus curl probes complete without loss. | IR-026 | Resolved 2026-09-17 — native push and PR gates passed |

## 2. Accepted limitations

Deliberate trade-offs. Each is a decision, not an oversight, and each is documented where it
matters operationally.

| ID | Limitation | Why it is accepted | Revisit when |
|----|-----------|--------------------|--------------|
| AL-01 | Rate limiting **fails open** when Redis is unavailable: limits become per-instance, so the effective ceiling is up to N× the configured value. | A protective control taking the whole service down is worse than temporary over-admission. `ratelimit_degraded_total` makes it visible. | Never — unless a deployment requires strict limits, in which case per-instance limits are set to `limit / instances` during the outage. |
| AL-02 | Round-robin cursors and circuit breaker state are **per-instance until Phase 7**. | Sharing state requires Redis, which arrives with its own degradation tests in Phase 7. Building it earlier means building it untested. | Phase 7 (IR-087). |
| AL-03 | Token counts may be **estimated** rather than reported, and are labeled `usage_source='estimated'`. | Some providers do not report usage for streaming responses. Estimation with a stated error bound and honest labeling beats silence. | ADR-0011 sets the bound; provider support may improve. |
| AL-04 | The response cache is **exact-match only**. Semantically similar prompts do not hit. | Similarity caching can return a wrong answer, which is a correctness bug, not a performance feature. | After Phase 12 quantifies the value of caching at all. |
| AL-05 | `/v1/responses` supports a **stateless subset**; `store` and `previous_response_id` are rejected explicitly. | Server-side conversation state is a different product with its own storage and privacy implications. Silently ignoring the fields would corrupt client expectations. | Only against a concrete requirement. |
| AL-06 | Prompt and completion content is **never** logged, traced, or cached in a diagnosable form. | Privacy by design. This makes some debugging harder, and that cost is accepted deliberately. | Never. |
| AL-07 | `requests.cost_usd` and `SUM(request_usage.cost_usd)` **differ by design**. | The first is client-attributable, the second includes retried and failed attempts. The delta is retry/fallback waste and is worth measuring. | Never — it is documented in the dashboard and troubleshooting guide. |
| AL-08 | A failed configuration reload keeps the **previous** snapshot and only increments a counter. | Partially applied configuration is more dangerous than stale configuration. | Never. |
| AL-09 | Once the first response byte is flushed, **no retry or fallback is possible**. | The client has already received tokens; a second attempt would duplicate or contradict them. | Never. |
| AL-10 | Latency- and cost-aware routing are **not in the 1.0 MVP**. | They need real latency and price distributions to be anything other than guesswork. | Phase 15 (IR-160). |
| AL-11 | Single-region, stateless-instance deployment only. | Multi-region active/active is a large design with no current requirement. | Against a concrete requirement. |
| AL-12 | Aggregate spend enforcement is **eventually consistent** during a Redis outage (Postgres fallback is slower). | Correctness is preserved; only the reaction time degrades. | Phase 8 (IR-094) measures the lag. |
| AL-13 | A separate legal copyright-holder declaration remains absent. | ADR-0012 keeps the canonical license unchanged. Contributor attribution is now confirmed, but legal ownership is not inferred from a Git identity. | The owner supplies a legal attribution statement, if desired. |

## 3. Resolved

| ID | Issue | Resolution | Date |
|----|-------|-----------|------|
| KI-012 | Desktop and mobile visual review was pending for the project page. | IR-205 rendered at 320, 390, 768, 1024 and 1440 px. Endpoint switching, keyboard validation, shell selection and mobile menu focus return passed. | 2026-12-29 |
| KI-011 | A public router constructed directly with a nil readiness gate panicked on `/ready`. | IR-027 checks the pointer and fails closed with the existing 503 response; it does not create a second gate or weaken NewServer validation. The regression first reproduced the panic, then a real HTTP fixture verified status, headers and body. Linux race/coverage and PR CI/security pass. | 2026-09-03 |
| KI-003 | Initial providers were undecided. | IR-005 records Gemini and OpenRouter in ADR-0009. | 2026-12-26 |
| KI-007 | Placeholder CODEOWNERS rules named no real account. | IR-009 replaces them with a single all-path owner rule for authenticated account `@HasnatKhan010`; the owner requested sole contributor attribution. Branch protection is explicitly not claimed. The separate legal attribution limitation is AL-13. | 2026-09-02 |
| KI-000 | Phase numbers in `testing/test-matrix.md` and `OBSERVABILITY.md` disagreed with `ROADMAP.md` (auth/reliability/rate-limiting phases were transposed, and configuration hot-reload was attributed to Phase 7 instead of Phase 3). | Corrected against `ROADMAP.md`, which is authoritative for phase numbering. Verified by re-reading every phase label in both documents. The underlying risk is tracked as KI-005. | 2026-09-01 |
| KI-001 | The development toolchain was not installed — `go`, `docker`, and `make` were absent, so no acceptance criterion in Phases 1+ was verifiable. | Installed via `winget --source winget`: Go 1.27.0, Docker Desktop 4.88.1 (Engine 29.7.2, Compose v5.4.0), GNU Make 4.4.1. Verified by execution, not by installer exit code: `go version` / `docker compose version` / `make --version` all succeed; a Go program compiles and runs and `go vet` is clean; the module proxy and checksum database are reachable over TLS; `docker run --rm hello-world` pulls from the registry and executes; `docker compose up` starts a container, captures its stdout, and removes its network with exit code 0. Versions recorded in [deployment/local.md §1](deployment/local.md). Being an environment task there is no regression test — re-verification is the recorded command output, and a new machine encounters this as a documented prerequisite rather than a defect. `psql`, `redis-cli`, and k6 remain uninstalled and are optional (the containers ship their own clients; k6 is Phase 12). | 2026-09-01 |
| KI-002 | The repository was not under version control — `H:\InferRoute` had no `.git`, so the documentation set had no history and no protection against accidental loss. | `git init -b main` plus the repository scaffolding (`.gitignore`, `.gitattributes`, `LICENSE`, `CODEOWNERS`, PR and issue templates). All 54 files committed as `84d818a` on `main`. Verified by execution: `git status --porcelain` produces no output; `git check-ignore -q .env` exits 0 while `.env.example` exits 1, so the negation works; `git ls-files --eol` reports `i/lf w/lf` for all 54 files, no committed blob contains a CR byte, and a deliberately CRLF file is normalized to LF in the index. The review controls the scaffolding implies are **not** yet active — see KI-007. | 2026-09-01 |

## 4. Recording a new issue

```markdown
| KI-0NN | S? | <what is wrong, specifically> | <what it costs a user or operator> | IR-0NN | Open |
```

Guidelines:

- Describe the **observable symptom**, not your theory of the cause. "Streams stall after 30 s under
  concurrency > 100" is useful; "probably a channel bug" is not.
- State the impact in terms someone else can weigh: which requests, which clients, how much money,
  how much data.
- Create the `TASKS.md` row in the same change. An entry without a task ID is a note nobody owns.
- If it is a security issue, escalate immediately rather than filing and moving on
  ([SECURITY_MODEL.md](SECURITY_MODEL.md)).
- If it turns out to be an intentional trade-off, move it to §2 with the reasoning — do not delete
  it.
