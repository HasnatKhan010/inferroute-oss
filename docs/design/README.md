# Design Documents

Status: **Authoritative** (process)
Last updated: 2026-09-01

A **design doc** describes how one non-trivial feature or subsystem will work, *before* it
is implemented. It sits between an ADR (a single decision and its consequences) and the
implementation (the code).

| Document type | Answers | Lives in |
|---------------|---------|----------|
| Spec | What the product must do | [../PROJECT_SPEC.md](../PROJECT_SPEC.md) |
| Architecture doc | How the system is structured, permanently | `docs/architecture/` |
| **Design doc** | How *this feature* will work, decided before coding | `docs/design/` |
| ADR | One decision, its alternatives, and its consequences | `docs/adr/` |
| Runbook | What an operator does when something happens | `docs/operations/` |

## When a design doc is required

Write one before starting implementation if **any** of these is true:

- The feature spans three or more packages.
- It introduces a new external dependency or a new data store usage.
- It changes a normalized type, a wire contract, or a database table.
- It has non-obvious failure modes, concurrency, or consistency behavior.
- Two reasonable implementations exist and the choice is not obvious.
- It is estimated at more than roughly two days of work.

If none apply, skip it — the task entry in [../IMPLEMENTATION_PLAN.md](../IMPLEMENTATION_PLAN.md)
plus its implementation notes is enough. Writing a design doc for a middleware function is
overhead, not rigor.

If the choice being made is a *decision* rather than a *mechanism* (which language, which
storage engine, which hashing scheme), write an ADR instead — or both, with the design doc
referencing the ADR.

## Existing design documents

| Document | Covers | Phase |
|----------|--------|-------|
| [redis-usage.md](redis-usage.md) | Complete, closed list of what Redis is used for and what it must never be used for | 7 |

Expected additions as their phases approach (do not write them early):

| Anticipated | Phase | Trigger |
|-------------|-------|---------|
| `usage-accounting.md` | 8 | Async writer, batching, backpressure, and exactly-once-ish semantics |
| `streaming.md` | 9 | SSE framing, backpressure, cancellation, partial-usage accounting |
| `admin-api.md` | 11 | `/admin/v1` surface, auth mechanism (resolves Q4), RBAC enforcement |
| `dashboard-ux.md` | 11 | Information architecture and which API each view consumes |

## Template

Copy this structure. Keep it short — a design doc that nobody reads is worse than none.

```markdown
# <Feature name>

Status: Draft | Accepted | Implemented | Superseded
Task: IR-0XX
Author: <name>
Last updated: YYYY-MM-DD

## Problem
What is broken or missing today. One paragraph. No solution.

## Requirements
Functional and non-functional, referencing PROJECT_SPEC IDs where they exist.
Explicit non-requirements — what this design deliberately does not do.

## Design
How it works. Types, interfaces, data flow, diagrams where they help.
Name the packages and files that will change.

## Failure modes
What happens when each dependency fails, each limit is hit, each assumption breaks.

## Alternatives considered
At least one, with the reason it was rejected. "None" means the design is unexamined.

## Observability
Metrics, log fields, and span attributes this feature adds.

## Testing
What proves this works. Which test level covers which behavior.

## Rollout
Config flags, defaults, migration steps, and how to turn it off.

## Open questions
Anything unresolved, with who decides and by when.
```

## Rules

1. A design doc is written **before** the implementation task starts, and reviewed before
   coding begins.
2. When the implementation diverges from an accepted design, update the document in the same
   change and note it in the task's verification. A stale design doc is worse than none —
   it makes readers confidently wrong.
3. Set `Status: Implemented` when the task is `DONE`, and link the task ID.
4. `Superseded` documents are kept, never deleted, with a pointer to their replacement.
5. Do not restate content that already lives in an architecture doc — link to it.
