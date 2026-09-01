# Definition of Done

Status: **Authoritative**
Last updated: 2026-09-01
Applies to: every task in [TASKS.md](TASKS.md), without exception.

A task is `DONE` when **all** of the applicable items below are true and each has been proven by
running something. "Applicable" is judged honestly: a documentation task has no migration, but a
task that touches an endpoint always has API documentation.

If any item is not satisfied, the task is `IN_PROGRESS`. There is no partial `DONE`.

---

## 1. The universal checklist

### Correctness

- [ ] The task's **Acceptance criteria** in [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) are
      each satisfied, and each was checked by executing something — not by reading the code.
- [ ] Only the requested scope was implemented. Anything discovered along the way is a new task
      row, not a silent addition.
- [ ] Failure paths behave as documented, not merely "don't crash": correct status, correct error
      code, correct log, correct metric.
- [ ] No behavior contradicts a document in `docs/`. If reality had to differ, the document was
      updated in the same change and the reason recorded.

### Tests

- [ ] Every test listed in the task's **Tests required** exists and passes.
- [ ] `make test` passes locally with `-race`, with no skipped tests other than ones whose `t.Skip`
      names a tracked task ID.
- [ ] New failure paths have tests, not just the success path.
- [ ] If this task fixed a bug, a test that **fails without the fix** was written first and is
      committed.
- [ ] No test depends on wall-clock sleeping, execution order, network access, or another test's
      state.
- [ ] Coverage for the touched package is at or above its floor in
      [TESTING_STRATEGY.md §3](TESTING_STRATEGY.md).

### Verification by execution

- [ ] The feature was exercised for real — a request made, a command run, a container started —
      and the observed output is recorded in the task's Verification cell.
- [ ] "It compiles" and "the tests pass" are necessary, never sufficient, for anything with a
      runtime surface.
- [ ] For anything user-visible, the exact response was inspected (status line, headers, body),
      not assumed from the handler code.

### Observability

- [ ] Every new metric, log field, and span attribute is documented in
      [OBSERVABILITY.md](OBSERVABILITY.md) with its name, type, and labels.
- [ ] Label cardinality is bounded — no client-controlled value became a metric label.
- [ ] A failure introduced by this task would be visible: it produces a log line with enough
      context to diagnose, and a metric that would move.
- [ ] Nothing sensitive reaches logs, metrics, spans, or error bodies. The redaction canary test
      covers any new surface.

### Security

- [ ] No secret is logged, echoed, committed, or placed in an error message.
- [ ] Input from clients is validated before use, and limits are enforced before parsing.
- [ ] Authorization is checked, deny-by-default, on any new route or new data access path.
- [ ] Anything touching a security requirement in [SECURITY_MODEL.md](SECURITY_MODEL.md) has a
      test asserting the requirement, not just the happy path.
- [ ] `govulncheck` and the secret scanner pass.

### Documentation

- [ ] The affected documents are updated in the **same change**: API changes → `docs/api/`, schema
      changes → `docs/database/schema.md`, architectural changes → `docs/architecture/`, new
      configuration → the env table plus `.env.example`.
- [ ] A decision was recorded as an ADR if it constrains future work
      ([adr/README.md](adr/README.md)).
- [ ] `README.md` claims nothing that is not implemented and tested as of this change.
- [ ] Any known limitation introduced or discovered is in [KNOWN_ISSUES.md](KNOWN_ISSUES.md) with a
      task ID.

### Process

- [ ] [TASKS.md](TASKS.md) row updated to `DONE` with a Verification cell that states what was run
      and what was observed.
- [ ] [CHANGELOG.md](CHANGELOG.md) updated if the change is user- or operator-visible.
- [ ] CI is green on the branch — every job, including lint, security, and `docs-check`.
- [ ] No dead code, no commented-out code, no `TODO` that is not tracked by a task ID in
      `TASKS.md`.
- [ ] No duplicate of an existing utility, type, middleware, or query was introduced. This was
      checked by searching the repository, not by memory.

---

## 2. Additional gates by task type

| Task type | Extra requirements |
|-----------|--------------------|
| **New endpoint** | Documented in `api/endpoints.md` with a real request/response example; every error it can return is in `api/errors.md`; auth and rate limiting applied; integration test through the full middleware chain; both SDK compatibility scripts still pass |
| **Provider adapter** | Passes the shared contract suite with **no exemptions**; fixtures recorded from the real provider and scrubbed; capabilities declared; one live call performed and recorded; zero provider-specific logic outside its package (verified by search) |
| **Database change** | Forward-only migration; applies cleanly on an empty database *and* on a populated copy; rollback plan stated (expand/contract, not a down migration); every documented query has a supporting index; `schema.md` updated |
| **Routing / reliability change** | Deterministic under an injected clock and seeded randomness; the decision remains reconstructible from logs; failure-injection test present; parameters documented with their defaults |
| **Redis usage** | Key built only via `keys.go`; TTL set on every write; the Redis-unavailable path tested and degradation observable; the new prefix added to the approved list |
| **Configuration change** | Validated at startup with a message naming the field; documented in the env table and `.env.example`; production-unsafe values refused; a bad value tested |
| **Performance work** | Measured before and after with the method recorded; the result written to `test/load/RESULTS.md`; no claim of improvement without numbers |
| **Security fix** | A test reproducing the vulnerability committed first; threat model updated if the model changed; no workaround that disables a check |
| **Documentation task** | Internally consistent with every other document (ports, env names, metric names, error codes, table names, parameters); `make docs-check` passes |
| **Dependency addition** | Justified in the PR against the stdlib-first rule; license checked; `govulncheck` clean; the decision recorded in an ADR if it is architecturally significant |

---

## 3. What does not count as Done

| Claim | Why it fails |
|-------|--------------|
| "The code is written." | Nothing was verified. |
| "The tests pass." | Tests can pass while the feature is broken in a way no test covers. Verify the behavior. |
| "It works on my machine." | Not reproducible; CI must be green. |
| "It works, I just haven't tested the error path." | Failure paths are the product in a gateway. |
| "The happy path works; edge cases later." | "Later" is a new task ID or it is not real. |
| "I'll update the docs in a follow-up." | The next reader trusts the document and is misled today. |
| "It's behind a flag, so it's fine." | A flag does not exempt code from tests or documentation. |
| "The mock version works." | A mock is not the functionality. See the fake-provider rules in `TESTING_STRATEGY`. |
| "It mostly works." | That is `IN_PROGRESS` with a known issue recorded. |
| "The old implementation is still there but unused." | Two implementations of one thing is the duplication rule violated. Delete one. |

---

## 4. Reporting a completed task

Every completed task is reported in this shape, and this text is what goes into the PR
description:

```markdown
### IR-0XX — <title> → DONE

**What changed:** <behavior, not a file list>
**Files changed:** <paths>
**Tests run:** <exact commands and results, e.g. `make test` → ok, 214 tests, 0 failures>
**Verification:** <what was executed and observed — the real request, the real output>
**Docs updated:** <paths>
**Remaining issues:** <none, or KNOWN_ISSUES entries with task IDs>
```

The **Verification** line is the one that matters most. If it can only be filled in with "the
tests passed", the task is probably not done.

---

## 5. Phase completion

A phase is complete when every one of its tasks is `DONE` **and** the phase's acceptance criteria
in [ROADMAP.md](ROADMAP.md) are demonstrated on a clean clone — not on the machine where the work
happened to accumulate state.

Additionally, per phase:

- [ ] The full test suite passes from a fresh checkout, including integration tests.
- [ ] `README.md` and `ROADMAP.md` reflect what actually exists.
- [ ] Every item in the phase's "what must NOT be implemented yet" list is genuinely absent —
      checked by searching, because the failure mode is scope leaking in unnoticed.
- [ ] Known issues discovered during the phase are recorded with owners and task IDs.
- [ ] `CHANGELOG.md` has an entry for the phase.

A phase that is "done except for" something is not done. Record the exception as a task in the
next phase, or finish it.
