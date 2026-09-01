# InferRoute

An OpenAI-compatible AI inference gateway and model router.

> ## Current status: Phase 0 — documentation and architecture
>
> **No application code exists in this repository yet.** Nothing described below as "planned" is
> implemented, and nothing has been built, run, or benchmarked.
>
> What exists today is the engineering documentation set: the specification, the architecture, the
> API contract, the database schema, the security model, the testing strategy, the observability
> contract, the deployment and operations guides, the decision records, and a decomposed
> implementation plan with 100+ tracked tasks.
>
> This section is updated as phases land. Anything not listed under
> [What works today](#what-works-today) does not work.

---

## What it is

InferRoute sits in front of multiple LLM providers and presents a single OpenAI-compatible API to
clients. A client changes a base URL and an API key; nothing else. Behind that boundary the gateway
resolves a logical model name to a concrete provider and upstream model, routes according to a
configured strategy, retries and falls back when a provider fails, enforces per-key authentication
and rate limits, and records what every request cost.

The design goal is a **production-style piece of infrastructure**: explainable routing decisions,
honest failure behavior, real observability, and correct billing data — not a thin proxy.

## What works today

| Capability | Status |
|-----------|--------|
| Engineering documentation and architecture | **Complete** (Phase 0, IR-003) |
| Development toolchain, installed and verified | **Complete** (Phase 0, IR-001) |
| Repository under version control, licensed, with PR/issue templates | **Complete** (Phase 0, IR-002) |
| Everything else | **Not implemented** |

The toolchain is Go 1.27.0, Docker Engine 29.7.2 with Compose v5.4.0, GNU Make 4.4.1, and Node
24.18.0 — each verified by running it rather than by trusting an installer's exit code. The verified
versions and the commands used are in [docs/deployment/local.md §1](docs/deployment/local.md).

There is **no remote and no CI yet** (GitHub Actions is IR-021), so nothing automatically enforces
lint, tests, or the documentation check. `CODEOWNERS` exists but names a placeholder owner and
therefore enforces no review — see [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md) (KI-007).

This does not mean any of this project has been built. There is still **no application code here**,
so nothing has been compiled from this repository — there is nothing in it to compile yet.

## What is planned

Phases and their acceptance criteria are in [docs/ROADMAP.md](docs/ROADMAP.md). In outline:

| Phase | Scope |
|-------|-------|
| 0 | Documentation and architecture ◐ |
| 1 | HTTP surface, validation, error contract, health and readiness, `/v1/models` |
| 2 | Provider abstraction, contract test suite, first two adapters, real completions |
| 3 | Model registry, aliases, capabilities, hot-reloadable configuration |
| 4 | Routing: candidate filters and `priority` / `round_robin` / `weighted` strategies |
| 5 | Reliability: deadlines, bounded retries with full jitter, circuit breakers, health checks, fallback |
| 6 | API-key authentication, scopes, model allow-lists, token-bucket rate limiting |
| 7 | PostgreSQL as the system of record, Redis for shared ephemeral state, degradation paths |
| 8 | Usage and cost tracking, spend caps, asynchronous usage writing |
| 9 | SSE streaming, response caching, `/v1/responses` (stateless subset) |
| 10 | Full metric catalogue, OpenTelemetry tracing, dashboards and alerts — **1.0 MVP** |
| 11–15 | Admin dashboard, load testing, security hardening, production deployment, advanced routing |

Deliberately **out of scope**: adaptive/ML-based routing, semantic caching, request hedging,
multi-region active/active, and prompt/completion capture in logs or traces. The last is a privacy
decision, not a missing feature. See [docs/KNOWN_ISSUES.md §2](docs/KNOWN_ISSUES.md) for the full
list of accepted limitations.

## Planned API surface

```
POST /v1/chat/completions     non-streaming and SSE streaming
POST /v1/responses            stateless subset
GET  /v1/models               GET /v1/models/{id}
GET  /health                  liveness — checks nothing but the process
GET  /ready                   readiness — dependency state
GET  /metrics                 Prometheus, internal listener only
```

The contract is OpenAI's, verified in CI by the official Python and Node SDKs rather than by our own
client. Every deliberate deviation is enumerated in
[docs/api/openai-compatibility.md](docs/api/openai-compatibility.md) — most notably that unknown
request fields are **rejected** rather than silently ignored, so a client typo fails loudly.

## Planned technology

Go (standard library first, no web framework) · PostgreSQL (system of record, hand-written SQL, no
ORM) · Redis (ephemeral shared state only, every key with a TTL) · Prometheus + Grafana ·
OpenTelemetry · Docker Compose · Next.js + TypeScript for the admin dashboard (Phase 11) · GitHub
Actions.

Why each of these, and what was rejected: [docs/adr/](docs/adr/).

## Running it

There is nothing to run yet. When there is, the local setup is
[docs/deployment/local.md](docs/deployment/local.md), which starts with installing the toolchain
(IR-001) and then `make dev`.

## Documentation

**Start here**

| Document | Purpose |
|----------|---------|
| [AGENTS.md](AGENTS.md) | Operating rules for anyone working in this repository |
| [CLAUDE.md](CLAUDE.md) | The mandatory per-task procedure |
| [docs/PROJECT_SPEC.md](docs/PROJECT_SPEC.md) | Requirements: must / should / nice / future, with IDs |
| [docs/ROADMAP.md](docs/ROADMAP.md) | Phases 0–15, each with deliverables, tests, acceptance criteria, and what must **not** be built yet |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | How the system fits together |

**Architecture**

| Document | Purpose |
|----------|---------|
| [docs/architecture/system.md](docs/architecture/system.md) | Components, boundaries, and deployment shape |
| [docs/architecture/request-lifecycle.md](docs/architecture/request-lifecycle.md) | A request, stage by stage |
| [docs/architecture/provider-system.md](docs/architecture/provider-system.md) | The adapter abstraction and its contract |
| [docs/architecture/routing-system.md](docs/architecture/routing-system.md) | Filters, strategies, and the decision record |
| [docs/architecture/failure-handling.md](docs/architecture/failure-handling.md) | Timeouts, retries, circuit breakers, fallback |
| [docs/architecture/caching.md](docs/architecture/caching.md) | Response cache design and its limits |
| [docs/design/redis-usage.md](docs/design/redis-usage.md) | What Redis is and is not allowed to hold |

**Contracts**

| Document | Purpose |
|----------|---------|
| [docs/api/endpoints.md](docs/api/endpoints.md) | Every endpoint, with examples |
| [docs/api/openai-compatibility.md](docs/api/openai-compatibility.md) | What matches OpenAI, and every deviation |
| [docs/api/errors.md](docs/api/errors.md) | The complete error code catalogue |
| [docs/database/schema.md](docs/database/schema.md) | Tables, constraints, indexes, partitioning, retention |
| [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) | Authentication, authorization, SSRF, redaction, limits |
| [docs/security/threat-model.md](docs/security/threat-model.md) | STRIDE analysis and mitigations |
| [docs/OBSERVABILITY.md](docs/OBSERVABILITY.md) | Metric catalogue, log schema, span tree, alerts |

**Process**

| Document | Purpose |
|----------|---------|
| [docs/TASKS.md](docs/TASKS.md) | **Single source of truth for task status** |
| [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md) | Single source of truth for task scope |
| [docs/DEVELOPMENT_WORKFLOW.md](docs/DEVELOPMENT_WORKFLOW.md) | How work moves from task to done |
| [docs/CODING_STANDARDS.md](docs/CODING_STANDARDS.md) | How code is written here |
| [docs/DEFINITION_OF_DONE.md](docs/DEFINITION_OF_DONE.md) | When a task may be called done |
| [docs/TESTING_STRATEGY.md](docs/TESTING_STRATEGY.md) | Test levels, coverage floors, what must never be done |
| [docs/testing/test-matrix.md](docs/testing/test-matrix.md) | Every required test, with stable IDs |
| [docs/testing/load-testing.md](docs/testing/load-testing.md) | Load scenarios, thresholds, and method |
| [docs/DECISIONS.md](docs/DECISIONS.md) | Index of every binding decision |
| [docs/adr/](docs/adr/) | Architecture Decision Records |
| [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md) | Defects, gaps, and accepted limitations |
| [docs/CHANGELOG.md](docs/CHANGELOG.md) | Release history |

**Operations**

| Document | Purpose |
|----------|---------|
| [docs/deployment/local.md](docs/deployment/local.md) | Local development setup |
| [docs/deployment/production.md](docs/deployment/production.md) | Production requirements, sizing, rollout, go-live checklist |
| [docs/operations/runbook.md](docs/operations/runbook.md) | One procedure per alert |
| [docs/operations/troubleshooting.md](docs/operations/troubleshooting.md) | Symptom-first diagnosis |

## Contributing

Read [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md) before making any change. In short: find your
task ID in [docs/TASKS.md](docs/TASKS.md), search the repository before creating anything, stay in
scope, verify by running it, and update the documentation in the same change.

Two rules carry most of the weight:

- **Never claim something works without having run it.**
- **Never mark a task done when only part of it works.**

## License

[Apache License 2.0](LICENSE) — the canonical text, unmodified. Why this and not MIT, and what it
means for which dependency licenses are acceptable:
[ADR-0012](docs/adr/0012-apache-2-license.md).
