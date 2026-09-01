---
name: Proposed task
about: Work that should become a row in docs/TASKS.md
title: ""
labels: task
assignees: ""
---

<!--
Work is only approved once it has a row in docs/TASKS.md and an entry in
docs/IMPLEMENTATION_PLAN.md. This issue is the proposal for that row — it is not itself
approval to start, and nothing should be implemented from it until the row exists.

Before opening this: search the repository for the thing you are proposing. Duplicate
implementations are this project's primary failure mode (AGENTS.md).
-->

### What should exist that does not

<!-- Stated as a capability or a constraint, not as an implementation. -->

### Why now

<!-- What it unblocks, or what it costs to keep deferring. If the honest answer is "it would
be nice", this belongs in docs/ROADMAP.md as a future item, not here. -->

### Proposed phase and dependencies

- Phase: <!-- see docs/ROADMAP.md; note what that phase says must NOT be built yet -->
- Depends on: <!-- IR-### task IDs that must be DONE first -->

### Scope

**In scope:**

**Explicitly out of scope:** <!-- the boundary is the useful half of this section -->

### Files this would touch

<!-- Packages and documents. If it touches a documented contract — API, schema, config,
metrics — say which document changes with it. -->

### Tests it would require

<!-- Reference test-matrix IDs from docs/testing/test-matrix.md where they exist, and say
which new ones are needed, including the failure paths. -->

### How completion would be verified

<!-- What would be executed, and what output would prove it works. If this cannot be answered,
the task is not yet well enough understood to start. -->

### Decision needed first?

<!-- Does this require a new interface, table, environment variable, error code, dependency, or
a behavior change? Then a decision must be recorded in docs/DECISIONS.md — an ADR if it
constrains future work — before implementation begins. -->

- [ ] No new decision required
- [ ] Needs a `DECISIONS.md` entry
- [ ] Needs an ADR
