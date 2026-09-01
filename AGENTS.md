# AGENTS.md — Operating rules for anyone working in this repository

Applies to: every contributor, human or AI. Nothing here is optional.
Companion: [CLAUDE.md](CLAUDE.md) (the per-task procedure) ·
[docs/DEVELOPMENT_WORKFLOW.md](docs/DEVELOPMENT_WORKFLOW.md) (the full workflow)

**The repository documentation is the source of truth.** Not your memory of it, not your intuition
about how a gateway should work, not what the code appeared to do the last time you looked.

InferRoute is an OpenAI-compatible AI inference gateway and model router: a production-style piece
of infrastructure, not a toy proxy. The rules below exist because of one specific failure mode —
**work being done twice, or correct work being undone** — and one specific risk: **claiming
something works when it has not been verified.**

---

## 1. Before you write anything

Read, in this order:

1. This file.
2. [CLAUDE.md](CLAUDE.md) — the mandatory per-task procedure.
3. [docs/TASKS.md](docs/TASKS.md) — the single source of truth for **status**. Find your exact task
   ID.
4. [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) — the single source of truth for
   **scope**. Read your task's full entry.
5. The design documents your task references (`docs/architecture/`, `docs/api/`,
   `docs/database/schema.md`, `docs/SECURITY_MODEL.md`, `docs/OBSERVABILITY.md`).
6. [docs/DECISIONS.md](docs/DECISIONS.md) and `docs/adr/` — decisions that constrain your approach.
7. [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md) — what is already known to be wrong.

If your work is not a task in `docs/TASKS.md`, **stop**. Unlisted work is not approved work. Add a
row and a plan entry first, or ask.

## 2. Search before you create

**Before creating a function, type, interface, package, middleware, handler, route, table, column,
migration, environment variable, metric, provider adapter, or utility: search the entire
repository.**

```bash
rg -n --type go 'func (New)?<Thing>|type <Thing> ' internal/
rg -ni '<concept>' docs/ internal/
```

Search for the **concept**, not only the name. `retry`, `backoff`, `attempt`, and `reattempt` may all
be the same thing under four names, and the fourth one is the duplicate you are about to write.

**If you are uncertain whether something already exists: search first. Do not guess.**

Things that already exist and must not be re-created:

| Concern | The one implementation |
|---------|------------------------|
| Client-facing errors | `internal/apperr` — one type, one code catalogue, one renderer |
| Outbound HTTP clients | The shared factory in `internal/provider` (timeouts, SSRF guard, body caps) |
| Retry / backoff / breaker | `internal/reliability` — **never inside an adapter** |
| Redis key construction | `internal/store/redis/keys.go` — nothing else builds a key string |
| Configuration and env reading | `internal/config` — nothing else calls `os.Getenv` |
| Logging, metrics, tracing | `internal/observability` |
| Time, randomness, IDs | The injected `Clock`, random source, and `IDGen` |

## 3. Never duplicate

- **Never create two competing implementations of the same feature.** If a better approach is
  needed, replace the old one and **delete it** in the same change. Leaving the old one "in case"
  is the duplication rule violated with extra steps.
- Do not create a table, column, or index that is not justified by a documented requirement.
- Do not add an environment variable that duplicates an existing one under a new name.
- Do not add a second way to do something because the first way is inconvenient in your case. Fix the
  first way, or record a decision.

## 4. Never invent

**Never invent an API, interface, database table, column, environment variable, error code, metric
name, or provider behavior without documenting the decision.**

- A new interface, table, env var, dependency, or behavior change → record it
  ([docs/DECISIONS.md](docs/DECISIONS.md) §2 for narrow decisions, an
  [ADR](docs/adr/README.md) if it constrains future work).
- Do not guess at a provider's behavior. Check its documentation, capture a real response as a
  fixture, and record what you observed.
- Do not assume an error code, metric name, or env var exists because it would be sensible. Grep for
  it.
- **Do not create fake ADRs.** An ADR recording a decision nobody made, or inventing alternatives
  nobody considered, makes the whole set untrustworthy.

## 5. Verify — never claim without evidence

- **Never claim something works without having run it.** Not "this should work", not "the
  implementation is correct" — run it and report what you observed.
- "It compiles" and "the tests pass" are necessary, never sufficient, for anything with a runtime
  surface. Make the request. Read the actual status line, headers, and body.
- **Never mark a task `DONE` when only part of it works.** Partial completion is `IN_PROGRESS` plus a
  [KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md) entry.
- **Do not use a mock or fake as if it were production functionality.** The fake provider exists for
  tests and is refused by production configuration validation, deliberately.
- **Do not leave a `TODO` unless it is tracked by a task ID in `docs/TASKS.md`.**
- Report in the format in
  [docs/DEFINITION_OF_DONE.md §4](docs/DEFINITION_OF_DONE.md#4-reporting-a-completed-task): what
  changed, files changed, tests run, verification, remaining issues.

If the toolchain needed to verify something is unavailable, **say so** and mark the work
unverified — do not substitute confidence for evidence. (The toolchain itself is installed and
verified as of 2026-09-01; see IR-001. The rule stands for anything else you cannot run, such as a
provider call without credentials — KI-004.)

## 6. Stay in scope

- Implement **only** what the task describes. Anything else you notice becomes a new task row.
- **Do not jump ahead to a future phase.** Each phase in [docs/ROADMAP.md](docs/ROADMAP.md) lists
  what must **not** be implemented yet, and those lists are enforced at phase review by searching for
  the forbidden functionality.
- **Do not add a feature because it "would be nice".** Nice-to-have with no task ID is scope creep,
  and it arrives untested and undocumented.
- **Do not rewrite large parts of the system unnecessarily.** A refactor is its own task with its own
  ID.
- **Do not silently change architecture.** If your implementation needs a different design than the
  one documented, stop and record the decision first.
- **Preserve backwards compatibility** unless the task explicitly permits a breaking change. The
  OpenAI-compatible surface, environment variables, database schema, and metric names are all
  contracts — see [docs/CHANGELOG.md](docs/CHANGELOG.md).

## 7. Do not loop

**If an approach fails twice, stop and diagnose.** Do not try it a third time with a small variation.

Diagnosing means: read the actual error message, reproduce it in the smallest possible test, check
whether a document already answers the question, state what you expected and what you observed, and
form one hypothesis you can test.

You are looping if:

- the same test fails with the same message after a third change;
- you are adding sleeps, retries, or branches to make a test pass rather than to fix behavior;
- you are about to write a second implementation because the first "isn't working";
- you are widening the scope to make a problem disappear;
- you cannot say in one sentence why your last change should have worked.

## 8. Security rules that are never relaxed

- **Never log a secret**, API key, provider credential, pepper, prompt, completion, or raw request
  body — not even at `debug`. The redaction canary test exists to catch this.
- Never put a credential in a metric label, span attribute, error message, response body, command-line
  flag, or commit.
- Never use client input as a metric label (unbounded cardinality).
- Never build SQL by string concatenation.
- Never set `InsecureSkipVerify`, and never build an outbound HTTP client outside the shared factory —
  it carries the SSRF guard.
- Never work around a startup validation failure by disabling the check. Each one exists because the
  alternative is a silent security or correctness hole.
- Never weaken a limit, timeout, or authorization check to make a test pass.

## 9. Honesty in documentation

- **Do not advertise a feature that is not implemented.** [README.md](README.md) describes what
  exists today; [docs/ROADMAP.md](docs/ROADMAP.md) describes what is planned. Keep the line sharp.
- Update the affected documents **in the same change** as the code. A document that is quietly wrong
  is worse than no document, because the next reader trusts it.
- If reality and a document disagree, resolve it explicitly — fix one or the other, and never leave
  them contradicting.
- Record every known limitation. A limitation that is written down is manageable; one that is not
  surfaces during an incident.

## 10. When you are unsure

In order of preference:

1. **Read the documentation.** The answer is usually already written down.
2. **Search the repository.** The second most likely place the answer exists.
3. **Ask**, with the specific question and what you have already checked.
4. **Record an assumption explicitly** and proceed — stating it in your report so it can be
   corrected.

What is not acceptable is guessing silently, then building on the guess.

---

## The short version

| Never | Always |
|-------|--------|
| Repeat completed work | Read `docs/TASKS.md` first |
| Rebuild an existing module | Search before creating |
| Create a duplicate utility or service | Extend the one that exists, or replace and delete it |
| Silently change architecture | Record the decision |
| Claim success without verification | Run it and report what you observed |
| Mark a partly-working task `DONE` | Leave it `IN_PROGRESS` with a known issue |
| Jump ahead to a future phase | Stay inside the task's scope |
| Add a feature because it seems nice | Add a task row instead |
| Retry a failed approach a third time | Stop and diagnose |
| Log a secret or a prompt | Assume every log is read by someone who should not see it |
| Advertise what does not exist | Keep `README.md` honest |
