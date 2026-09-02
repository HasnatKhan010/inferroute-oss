<!-- Follow docs/DEFINITION_OF_DONE.md. Supply evidence; do not tick unverified items. -->

### IR-0XX — Task title

**What changed:**

**Files changed:**

**Tests run:** <!-- Exact commands and results. -->

**Verification:** <!-- Executed behavior, including failure paths and actual output. -->

**Docs updated:**

**Remaining issues:** <!-- Tracked IDs, or none. Explain any unavailable gate. -->

### Definition of Done

- [ ] **Correctness:** acceptance criteria and failure paths verified by execution; scope matches
      the task; no duplication or contradiction with the design.
- [ ] **Tests:** required and regression tests pass with race detection; coverage meets its floor;
      no sleeping, ordering, network, or shared-state dependency; skips name a tracked task.
- [ ] **Security:** input limits and deny-by-default authorization checked where applicable;
      no secret or request content exposed; vulnerability and secret scans pass.
- [ ] **Observability:** new telemetry is documented, bounded in cardinality, and redacted;
      failures are diagnosable where applicable.
- [ ] **Documentation:** affected contracts, decisions, changelog, and known issues updated;
      README describes implemented behavior; task status includes executed verification evidence.
- [ ] **Process:** diff reviewed, no untracked TODOs or dead code, applicable task-specific
      gates in the Definition of Done satisfied, and available CI jobs green.

### Owner review

<!-- Hasnat Khan reviews the diff and evidence in the solo contributor workflow.
Do not claim independent approval. Keep commits attributed to the owner without bot co-authors.
State any unavailable gate explicitly instead of marking it passed. -->
