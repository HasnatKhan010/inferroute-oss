# CLAUDE.md — Per-task procedure

Read [AGENTS.md](AGENTS.md) first. It contains the rules; this file contains the **procedure**.
Both apply to every contributor. Nothing here is optional, and none of it is skippable because a
task "looks small".

Project: **InferRoute** — an OpenAI-compatible AI inference gateway and model router.
Current state: **Phase 1 bootstrap.** Documentation, the Go skeleton, configuration validation,
the structured logging library, public/internal HTTP listeners, process telemetry and the
documentation checker exist. Application readiness and provider calls are not implemented.
See `docs/TASKS.md` for current status.
Do not write application code for a task that is not in [docs/TASKS.md](docs/TASKS.md).

---

## The loop

```
READ → UNDERSTAND → PLAN → IMPLEMENT → TEST → VERIFY → DOCUMENT → UPDATE TASK STATUS
```

Every step, every time, in this order. Two properties of the order matter:

- **VERIFY is separate from TEST.** Tests prove what you thought to check. Verification means running
  the real thing and observing the real output.
- **DOCUMENT precedes UPDATE TASK STATUS**, so a `DONE` row is never ahead of the documentation.

---

## Before starting any task — the 13 steps

Do all of them, in order. Steps 1–9 cost minutes. Skipping them costs days, and has a specific
symptom: you write something that already exists, or you contradict a decision that was already made.

1. **Read [AGENTS.md](AGENTS.md) and this file** if you have not already in this session.
2. **Read [docs/TASKS.md](docs/TASKS.md)** and find the **exact task ID** you are working on. No
   row → stop; unlisted work is not approved work.
3. **Confirm every dependency of that row is `DONE`.** If one is not, work that one instead — or
   state why the dependency is unnecessary and change the plan first.
4. **Read the task's full entry in [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md)** —
   description, files, notes, tests required, acceptance criteria.
5. **Read the design documents the task references.** Routing → `docs/architecture/routing-system.md`.
   Providers → `docs/architecture/provider-system.md`. Reliability →
   `docs/architecture/failure-handling.md`. API → `docs/api/`. Data → `docs/database/schema.md`.
   Security → `docs/SECURITY_MODEL.md`. Telemetry → `docs/OBSERVABILITY.md`.
6. **Inspect the existing implementation.** Read the packages you are about to touch. Assume
   something related already exists until you have looked and confirmed it does not.
7. **Search the entire repository for duplicates** of anything you plan to create — function, type,
   interface, package, middleware, route, table, column, env var, metric, adapter, utility. Search
   the **concept**, not just the name. If uncertain: search, do not guess.
8. **Read [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md)** for anything already recorded about this
   area, including accepted limitations you must not "fix" by accident.
9. **Read [docs/DECISIONS.md](docs/DECISIONS.md) and `docs/adr/`** for decisions that constrain your
   approach. A decision recorded there is not up for silent revision.
10. **Set the task row to `IN_PROGRESS`.**
11. **Write down your plan**: files to add, files to change, tests to write, and explicitly what you
    will **not** touch.
12. **If the plan requires a decision that is not already recorded** — a new interface, table, env
    var, dependency, error code, or a behavior change — **stop and record the decision** (an ADR if
    it constrains future work) before implementing.
13. **Only now write code.**

---

## While implementing

- Implement **only** the task's scope. Everything else you notice becomes a new task row.
- Follow [docs/CODING_STANDARDS.md](docs/CODING_STANDARDS.md): stdlib first, one way to do each
  thing, explicit errors, injected clock/randomness/IDs, one-way package dependencies.
- Handle the **failure paths** as you go, not afterwards. In a gateway, error handling is the
  product.
- Instrument as you go: the log line, the metric, the span. A failure you cannot see is a failure you
  cannot fix.
- If you find that a document is wrong, stop and resolve it explicitly
  ([docs/DEVELOPMENT_WORKFLOW.md §6](docs/DEVELOPMENT_WORKFLOW.md#6-when-reality-contradicts-a-document)).
  Never leave code and documentation disagreeing.

## ANTI-LOOP RULE

**If an approach fails twice, stop. Do not attempt it a third time with a small variation.**

Instead, write down:

1. What you expected to happen.
2. What actually happened — the **actual** error text, not your summary of it.
3. The smallest reproduction you can construct.
4. Whether a document already answers this.
5. One hypothesis, and how you will test it.

Ninety percent of the time, writing down the gap between (1) and (2) names the bug.

You are in a loop — stop now — if:

- the same test fails with the same message after a third change;
- you are adding sleeps, retries, or extra branches to make a test pass rather than to fix behavior;
- you are about to write a second implementation because the first "isn't working";
- you are widening scope to make a problem disappear;
- you are re-reading the same file hoping to notice something different;
- you cannot state in one sentence why your last change should have worked.

**Repeatedly retrying a failed approach without diagnosing the root cause is prohibited.**

## TEST

- Write the tests the task lists, plus tests for the failure paths you introduced.
- If you are fixing a bug, write the failing test **first** and commit it.
- `make test` with `-race`. No `t.Skip` without a tracked task ID in the message.
- No test may depend on sleeping, execution order, network access, or another test's state.
- Full policy: [docs/TESTING_STRATEGY.md](docs/TESTING_STRATEGY.md).

## VERIFY

This is the step that gets skipped, and it is the one the project's credibility rests on.

- **Run the real thing.** Make the request, start the container, apply the migration, trigger the
  failure.
- Inspect the actual output: status line, headers, body, log line, metric value.
- Confirm each of the task's acceptance criteria **by execution**, not by reading your own code.
- Record exactly what you ran and what you observed. That text goes in the task's Verification cell
  and in your report.
- **If you cannot verify** — the toolchain is missing, credentials are unavailable — say so plainly
  and mark the work unverified. Do not substitute confidence for evidence.

## DOCUMENT

In the **same change**:

- API change → `docs/api/`. Schema change → `docs/database/schema.md`. Architecture change →
  `docs/architecture/`. New metric, log field, or span attribute → `docs/OBSERVABILITY.md`. New
  config → the env table and `.env.example`.
- Decision made → `docs/DECISIONS.md` (and an ADR if it constrains the future).
- Limitation found → `docs/KNOWN_ISSUES.md` with a task ID.
- User- or operator-visible change → `docs/CHANGELOG.md`.
- `README.md` must not claim anything that is not implemented and tested as of this change.

## UPDATE TASK STATUS

- `docs/TASKS.md` → `DONE`, with a Verification cell stating what was run and what was observed.
- Only if **every** applicable item in [docs/DEFINITION_OF_DONE.md](docs/DEFINITION_OF_DONE.md) is
  satisfied. Otherwise it stays `IN_PROGRESS`.

## Report

```markdown
### IR-0XX — <title> → DONE | IN_PROGRESS

**What changed:** <behavior, not a file list>
**Files changed:** <paths>
**Tests run:** <exact commands and results>
**Verification:** <what was executed and observed>
**Docs updated:** <paths>
**Remaining issues:** <none, or KNOWN_ISSUES entries with task IDs>
```

---

## Fast reference

| Question | Answer lives in |
|----------|-----------------|
| What am I allowed to work on? | [docs/TASKS.md](docs/TASKS.md) |
| What exactly does this task include? | [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) |
| What is this phase for, and what must **not** be built yet? | [docs/ROADMAP.md](docs/ROADMAP.md) |
| How does the system fit together? | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| What happens to a request, step by step? | [docs/architecture/request-lifecycle.md](docs/architecture/request-lifecycle.md) |
| What must a provider adapter do? | [docs/architecture/provider-system.md](docs/architecture/provider-system.md) |
| How are failures handled? | [docs/architecture/failure-handling.md](docs/architecture/failure-handling.md) |
| What is the API contract? | [docs/api/endpoints.md](docs/api/endpoints.md), [docs/api/errors.md](docs/api/errors.md) |
| What does the schema look like? | [docs/database/schema.md](docs/database/schema.md) |
| What is Redis allowed to hold? | [docs/design/redis-usage.md](docs/design/redis-usage.md) |
| What are the security rules? | [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) |
| What must I instrument? | [docs/OBSERVABILITY.md](docs/OBSERVABILITY.md) |
| What tests are required? | [docs/TESTING_STRATEGY.md](docs/TESTING_STRATEGY.md), [docs/testing/test-matrix.md](docs/testing/test-matrix.md) |
| How do I write the code? | [docs/CODING_STANDARDS.md](docs/CODING_STANDARDS.md) |
| When is it done? | [docs/DEFINITION_OF_DONE.md](docs/DEFINITION_OF_DONE.md) |
| Why is it built this way? | [docs/DECISIONS.md](docs/DECISIONS.md), [docs/adr/](docs/adr/) |
| What is already broken or missing? | [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md) |
| How do I run it locally? | [docs/deployment/local.md](docs/deployment/local.md) |
| Something is broken in production | [docs/operations/runbook.md](docs/operations/runbook.md), [docs/operations/troubleshooting.md](docs/operations/troubleshooting.md) |

## The five rules that matter most

1. **Read `docs/TASKS.md` and find your task ID before doing anything.**
2. **Search before you create.** Duplicate implementations are the primary failure mode here.
3. **Verify by running it.** Never claim success without evidence.
4. **Stay in scope**, and never mark partial work `DONE`.
5. **If it fails twice, stop and diagnose.** Do not loop.
