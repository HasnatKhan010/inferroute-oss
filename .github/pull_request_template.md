<!--
Read docs/DEFINITION_OF_DONE.md before filling this in. A pull request that cannot
answer the Verification section is not ready for review, however good the code is.
-->

### Task

<!-- The task ID from docs/TASKS.md. Work with no task ID is not approved work. -->

IR-0__

**What changed:** <!-- behavior, not a file list -->

**Files changed:** <!-- paths -->

**Tests run:** <!-- exact commands and results, e.g. `make test` → ok, 214 tests, 0 failures -->

**Verification:** <!-- what was executed and what was observed: the real request, the real
output, the status line, the log line, the metric value. "The tests passed" is not
verification. -->

**Docs updated:** <!-- paths, or "none — no documented behavior changed" -->

**Remaining issues:** <!-- none, or KNOWN_ISSUES.md entries with their task IDs -->

---

### Checklist

Copied from [docs/DEFINITION_OF_DONE.md](../docs/DEFINITION_OF_DONE.md). Tick only what is
true. An unticked box with a reason is fine; a ticked box that is not true is not.

**Correctness**

- [ ] Every acceptance criterion for this task in `docs/IMPLEMENTATION_PLAN.md` was checked by
      executing something, not by reading the code
- [ ] Only this task's scope is included; anything else discovered became a new task row
- [ ] Failure paths behave as documented — correct status, error code, log, and metric
- [ ] Nothing here contradicts a document in `docs/`; where reality differed, the document was
      updated in this same change

**Tests**

- [ ] Every test listed under the task's *Tests* exists and passes
- [ ] `make test` passes with `-race`; no `t.Skip` without a tracked task ID
- [ ] New failure paths have tests, not only the success path
- [ ] If this fixes a bug, the test that fails without the fix was written first
- [ ] No test depends on sleeping, ordering, network access, or another test's state

**Security**

- [ ] No secret is logged, echoed, committed, or placed in an error message
- [ ] Client input is validated before use; limits enforced before parsing
- [ ] Authorization is deny-by-default on any new route or data access path
- [ ] `govulncheck` and the secret scanner pass

**Observability**

- [ ] Every new metric, log field, and span attribute is in `docs/OBSERVABILITY.md`
- [ ] No client-controlled value became a metric label
- [ ] A failure introduced here would be visible in a log line and would move a metric

**Documentation and process**

- [ ] Affected documents updated in this change (API → `docs/api/`, schema →
      `docs/database/schema.md`, config → the env table and `.env.example`)
- [ ] Any decision that constrains future work is recorded in `docs/DECISIONS.md`, with an ADR
      if it is architectural
- [ ] `README.md` claims nothing that is not implemented and tested as of this change
- [ ] Any limitation found is in `docs/KNOWN_ISSUES.md` with a task ID
- [ ] `docs/TASKS.md` updated, with a Verification cell stating what was run and observed
- [ ] `docs/CHANGELOG.md` updated if this is user- or operator-visible
- [ ] No duplicate of an existing type, utility, middleware, or query — checked by searching the
      repository, not from memory
- [ ] CI is green: build, lint, unit `-race`, security, docs-check, coverage

---

### Reviewer notes

<!-- What deserves the most attention? Where would you look first if this broke in
production? Anything you are unsure about is more useful stated than hidden. -->
