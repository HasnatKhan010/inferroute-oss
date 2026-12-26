# Architecture Decision Records

Status: **Authoritative**
Last updated: 2026-09-01
Index of all decisions, including the non-ADR ones: [../DECISIONS.md](../DECISIONS.md)

An ADR records a decision that is **hard to reverse or constrains multiple phases**, together with
the alternatives that were rejected and why. The value is not the decision — it is the reasoning,
which is what a future reader needs in order to know whether the decision still holds.

## When to write one

Write an ADR when the decision:

- constrains more than one phase, or
- would be expensive to reverse later (schema shape, external contract, security mechanism), or
- was a genuine choice between viable alternatives, or
- someone will later ask "why on earth is it done this way?"

Do **not** write one for a narrow implementation choice with no downstream constraint. Those go in
[../DECISIONS.md §2](../DECISIONS.md) as a table row, which is cheap enough that it actually gets
done.

**Do not create fake ADRs.** An ADR that records a decision nobody made, or invents alternatives
that were never considered, is worse than nothing: it makes the whole set untrustworthy, and future
readers will stop reading them.

## Format

```markdown
# ADR-NNNN — <Title>

Status: Proposed | Accepted | Rejected | Superseded by ADR-NNNN | Deprecated
Date: YYYY-MM-DD
Deciders: <who>
Tasks: <IR-### that this decision governs>

## Context
The forces at play: constraints, requirements, what we know, what we do not know yet.
Written so that someone unfamiliar with the discussion understands the problem before
seeing the answer.

## Decision
What we will do, stated in the active voice and specifically enough to be checkable.

## Alternatives considered
Each real alternative, what it would have given us, and the specific reason it lost.
"We didn't consider any" means this should not have been an ADR.

## Consequences
### Positive
### Negative
### Neutral / follow-on obligations
What this now forces us to do, test, or document.
```

## Rules

1. Numbers are sequential and permanent. A rejected or superseded ADR keeps its number and stays in
   the repository.
2. An `Accepted` ADR is **never edited to change its decision**. Write a new ADR that supersedes it,
   and set the old one to `Superseded by ADR-NNNN`. The history of thinking is the point.
3. Typo and clarity fixes to an accepted ADR are fine; changing what it decided is not.
4. Every ADR is listed in [../DECISIONS.md §1](../DECISIONS.md) with its status.
5. An ADR that constrains an implementation task is referenced from that task in
   [../IMPLEMENTATION_PLAN.md](../IMPLEMENTATION_PLAN.md).
6. `Proposed` means the work it governs **has not started**. Do not build around a proposed ADR.

## Records

| ADR | Title | Status |
|-----|-------|--------|
| [0001](0001-use-go-for-the-gateway.md) | Use Go for the gateway | Accepted |
| [0002](0002-openai-compatible-api-as-the-contract.md) | OpenAI-compatible API as the external contract | Accepted |
| [0003](0003-provider-adapter-abstraction.md) | Provider adapter abstraction with normalized types | Accepted |
| [0004](0004-postgres-system-of-record-redis-ephemeral.md) | PostgreSQL is the system of record; Redis holds ephemeral state | Accepted |
| [0005](0005-composable-routing-pipeline.md) | Composable routing pipeline decided once per request | Accepted |
| [0006](0006-api-key-storage-hmac-sha256.md) | API keys stored as HMAC-SHA256 digests with a server pepper | Accepted |
| [0007](0007-otel-tracing-prometheus-metrics.md) | OpenTelemetry for traces, Prometheus for metrics | Accepted |
| [0008](0008-repository-layout-and-module-boundaries.md) | Single Go module, `internal/` layout, one-way dependencies | Accepted |
| 0009 | Initial provider adapters | Proposed — IR-005 |
| [0010](0010-configuration-authority.md) | PostgreSQL becomes registry authority after YAML bootstrap | Accepted |
| [0011](0011-token-estimation.md) | Bounded text heuristic with mandatory estimate labeling | Accepted |
| [0012](0012-apache-2-license.md) | Apache License 2.0 for the project | Accepted |

ADR-0009 is not yet written because the provider decision has not been made. It is tracked as a
Phase 0 task, and the work it governs is blocked until it exists. ADR-0012 was decided later but
takes a higher number because numbers are permanent and never reassigned (rule 1).
