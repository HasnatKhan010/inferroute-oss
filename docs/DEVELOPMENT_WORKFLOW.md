# Development Workflow

Status: **Authoritative**
Last updated: 2026-09-01
Companion documents: [TASKS.md](TASKS.md) (status) ·
[IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) (scope) ·
[DEFINITION_OF_DONE.md](DEFINITION_OF_DONE.md) (completion) ·
[CODING_STANDARDS.md](CODING_STANDARDS.md) (how code is written)

This document describes how work moves from "a task exists" to "the task is done", for humans and
for AI agents alike. The rules exist to prevent one specific failure: **doing the same work twice,
or undoing work that was already correct.**

---

## 1. The loop

```
READ → UNDERSTAND → PLAN → IMPLEMENT → TEST → VERIFY → DOCUMENT → UPDATE STATUS
```

No step is optional and the order is not negotiable. In particular:

- **VERIFY is separate from TEST.** Tests prove what you thought to check. Verification means
  running the real thing and observing the real output.
- **DOCUMENT happens before UPDATE STATUS**, so a `DONE` row is never ahead of the documentation.

## 2. Before starting any task

Perform these steps in order. Steps 1–5 cost minutes; skipping them costs days.

1. Read [AGENTS.md](../AGENTS.md) and [CLAUDE.md](../CLAUDE.md) if you have not in this session.
2. Read [TASKS.md](TASKS.md) and find the **exact task ID** you are working on. If there is no row,
   stop: unlisted work is not approved work. Add a row (with a plan entry) first.
3. Confirm every dependency of that row is `DONE`. If one is not, work that one instead or say why
   the dependency is unnecessary.
4. Read the task's full entry in [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md) — description,
   files, notes, tests, acceptance.
5. Read the design documents the task references. For a routing task that means
   [architecture/routing-system.md](architecture/routing-system.md); for a provider task,
   [architecture/provider-system.md](architecture/provider-system.md); and so on.
6. **Inspect what already exists.** Read the packages you are about to touch. Assume something
   related already exists until you have looked.
7. **Search the repository for duplicates** before creating anything:

   ```bash
   rg -n --type go 'func (New)?<Thing>|type <Thing> ' internal/
   ```

   Search for the concept as well as the name — `retry`, `backoff`, and `attempt` may all be the
   same thing under three names. If you are uncertain whether something exists: **search, do not
   guess.**
8. Check [KNOWN_ISSUES.md](KNOWN_ISSUES.md) for anything already recorded about this area.
9. Check [DECISIONS.md](DECISIONS.md) and `docs/adr/` for a decision that constrains your approach.
10. Set the row to `IN_PROGRESS`.
11. Write down your plan: files to add, files to change, tests to write, what you will *not* touch.
12. If the plan requires a decision not already recorded — a new interface, table, env var,
    dependency, or a behavior change — **stop and record the decision** (ADR if it constrains the
    future) before implementing.
13. Only then write code.

## 3. The anti-loop rule

If an approach fails twice, **stop and diagnose**. Do not try it a third time with a small
variation.

Diagnosing means: read the actual error, reproduce it in the smallest possible test, check whether
a document already answers the question, and form one hypothesis you can test. Then act.

Symptoms that you are in a loop and must stop:

- The same test fails with the same message after a third change.
- You are adding retries, sleeps, or `if` branches to make a test pass rather than to fix behavior.
- You are about to write a second implementation of something because the first "isn't working".
- You are widening a scope to make a problem disappear.
- You cannot say, in one sentence, why the last change should have worked.

The correct move in every case is to write down what you observed, what you expected, and the gap.
Ninety percent of the time the gap names the bug.

## 4. Branches and commits

Branches: `<type>/IR-###-short-slug` where type ∈ `feat`, `fix`, `docs`, `test`, `refactor`,
`chore`, `perf`, `security`.

```
feat/IR-017-chat-completions-skeleton
fix/IR-061-backoff-jitter-range
```

Commits: imperative subject ≤ 72 characters, the task ID in the body (or the subject prefix),
and *why* in the body when the change is not obvious.

```
feat(reliability): add full-jitter backoff to the retry executor

IR-061. Equal jitter still synchronizes retries across instances after a
provider blip; full jitter spreads them across the whole window. Range and
non-constancy are asserted in E-04.
```

Rules:

- One task per branch. A commit that touches two task IDs is two commits.
- No commit that leaves `main` unbuildable or with failing tests.
- Never commit a secret, a `.env`, or a real credential — even in a test fixture. Fixtures use
  obvious placeholders.
- Rewriting history on a shared branch is forbidden.

### Solo contributor workflow

The project owner and sole contributor is **Hasnat Khan (`@HasnatKhan010`)**, as requested by
the owner on 2026-09-02. New local commits use the existing identity
`Hasnat Khan <hk5610504@gmail.com>`. Automation must not add bot authors or `Co-authored-by`
trailers. Existing history is preserved; attribution is never rewritten to hide another author.

For each completed task, review the diff and verification evidence, commit on its task branch,
push it, open a PR, and merge only after the applicable checks pass. The owner performs the review
in this solo workflow; do not invent an independent approval. Check `TASKS.md` before starting the
next task. A phase release still requires every phase task and phase acceptance check (§9).

For the owner's 2026-09-03 Phase 1 continuation, keep task-sized commits and push each verified
checkpoint, but accumulate implementation on the phase branch and prepare the PR at the end of
the phase work. This explicitly requested batching changes PR timing, not task scope or gates:
each task still needs its own verification, status and green branch CI before a dependent task.

`CODEOWNERS` records ownership; it does not activate branch protection. On 2026-09-02 the repository
API reported that `main` was not protected. No protection settings were changed by IR-009.
CI is added in IR-021; until it exists, record the local checks and state that CI was unavailable.

## 5. Pull requests

A PR contains: the task ID, the [Definition of Done](DEFINITION_OF_DONE.md) checklist honestly
ticked, and the completion report from `DEFINITION_OF_DONE.md §4`.

PRs stay small. If a PR touches more than roughly ten files or mixes refactoring with behavior
change, split it: reviewers cannot see a behavior change hidden inside a rename.

Review expectations — a reviewer checks, in this order:

1. Does the change match the task's documented scope, and nothing more?
2. Are the failure paths handled and tested, not just the happy path?
3. Is anything duplicated that already exists?
4. Would a production failure in this code be diagnosable from logs and metrics alone?
5. Could a secret reach a log, metric, span, or error body?
6. Are the documents updated in this same PR?
7. Is the verification evidence real, or is it "tests pass"?

Approval means the reviewer believes the Definition of Done was met. A PR is not merged with a red
CI job, ever — including lint and `docs-check`.

## 6. When reality contradicts a document

This will happen. The document may be wrong, or the implementation may be. Resolve it explicitly:

1. Stop implementing.
2. Decide which is correct — usually by asking what behavior we actually want, not which text is
   older.
3. If the document is wrong: update it in this PR, and note the change in the PR description. If it
   was a *decision*, supersede the ADR rather than editing it in place.
4. If the implementation is wrong: fix the implementation.
5. Never leave them disagreeing. A document that is quietly wrong is worse than no document,
   because the next person trusts it.

**Silently changing architecture is forbidden.** If your implementation needs a different design
than the one documented, that is a decision requiring a written record.

## 7. Handling discovered work

You will find bugs, missing tests, and ugly code that are not your task. Do not fix them inline —
the change becomes unreviewable and the finding becomes invisible.

| Finding | Action |
|---------|--------|
| A bug in another area | New row in `TASKS.md` + a `KNOWN_ISSUES.md` entry. Fix now only if your task is blocked by it. |
| A missing test | New row. Add it immediately if it covers behavior your task depends on. |
| A design flaw | Write it down as a decision to make; do not redesign as a side effect. |
| Dead code | Delete it in a separate `chore/` PR referencing its own task ID. |
| A security problem | Record it, then escalate immediately. Do not sit on it until your task is finished. |

## 8. Working with a shared, imperfect world

- **Provider APIs change.** Fixtures come from the real provider, and when a provider's format
  changes, the fixture is updated first so the failing test documents the change.
- **Flaky tests are bugs.** Never retry a job to get green. Fix the test or the race.
- **Dependencies are added reluctantly**, stdlib first, and each one is justified in the PR.
- **Configuration is code**: a new env var without documentation and validation is an incident
  waiting to happen.

## 9. Release flow

1. Every task in the phase is `DONE`; the phase's acceptance criteria pass on a clean clone.
2. `CHANGELOG.md` gets the release entry, split into Added / Changed / Fixed / Security / Known
   limitations. Known limitations are not optional — an honest release states them.
3. Tag `v0.<phase>.<patch>` until Phase 14; `v1.0.0` requires Phases 0–10 complete plus the
   production deployment validated per [deployment/production.md](deployment/production.md).
4. `README.md` is reconciled with what exists. Nothing unimplemented is advertised.
5. `KNOWN_ISSUES.md` is reconciled: fixed items removed, new items added with task IDs.

## 10. Reporting

Every completed piece of work is reported with: what changed, which files changed, which tests were
run and their result, how it was verified, and what remains. That format is in
[DEFINITION_OF_DONE.md §4](DEFINITION_OF_DONE.md#4-reporting-a-completed-task) and it is the same
whether the author is a person or an agent.

Two prohibitions bear repeating because they are the ones most often violated under time pressure:

- **Never claim something works without having run it.**
- **Never mark a task `DONE` when part of it works.**
