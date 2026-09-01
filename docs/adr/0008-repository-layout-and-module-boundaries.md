# ADR-0008 — Single Go module, `internal/` layout, one-way dependencies

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-010, and every task that adds a package

## Context

The gateway has roughly a dozen distinct concerns: HTTP surface, error representation,
authentication, configuration, provider adapters, routing, reliability, registry, rate limiting,
caching, usage and cost, storage, observability. They need boundaries, because the specific failure
this project is structured to prevent is **duplicate, competing implementations of the same thing**
— two retry helpers, two error types, two ways to build a Redis key.

Boundaries only hold if they are enforced. A layout convention that lives in a document is a
convention; a layout that fails `make lint` is a boundary. The distinction matters most under time
pressure, which is exactly when the shortcut is taken.

There is also a second, quieter failure mode: **speculative structure**. Creating packages for
phases that have not started produces empty abstractions that later have to be dismantled, and they
are harder to remove than they were to add.

## Decision

**One Go module. Everything under `internal/`. Dependencies flow in one direction, enforced by
`depguard`.**

Layout (full listing in [../CODING_STANDARDS.md §2](../CODING_STANDARDS.md)):

```
cmd/gateway/            wiring only — no business logic
cmd/migrate/            migration runner, shipped in the same image
internal/api/           HTTP: server, router, middleware, handlers, OpenAI types
internal/apperr/        canonical error type, code catalogue, envelope renderer
internal/gateway/       per-request orchestration (the composition root of a request)
internal/router/        candidate selection and strategies
internal/reliability/   retry, backoff, breaker, health, deadlines
internal/provider/      abstraction, adapters, contract suite, HTTP client factory
internal/registry/      models, aliases, routes, snapshots
internal/auth/          keys, hashing, principal, authorization
internal/ratelimit/     limiter interface and implementations
internal/cache/         response cache
internal/usage/         usage extraction, cost, async writer
internal/store/         postgres and redis access, repositories, migrations
internal/config/        typed configuration, loading, validation
internal/observability/ logging, metrics, tracing, readiness
```

Dependency direction:

```
api → gateway → {router, reliability, provider, registry, usage, cache, auth, ratelimit}
                     → {store, config, observability, apperr}
```

Enforced rules:

1. **A lower layer importing a higher one is a lint failure**, not a review comment. `depguard`
   encodes the graph, and IR-010's acceptance criterion is that a deliberately added illegal import
   fails lint.
2. **`internal/provider/*` adapters may not import `api`, `router`, `gateway`, or `store`.** An
   adapter that can see the router will eventually make a routing decision.
3. **Everything is `internal/`** unless there is a concrete reason to export it. There is currently
   no reason: nothing outside this repository imports InferRoute. This keeps the public API surface
   at zero, so no accidental compatibility obligation is created.
4. **`cmd/` contains wiring only.** If logic lives in `main`, it cannot be tested.
5. **No `utils`, `common`, `helpers`, `misc`, or `base` packages.** They become dumping grounds and
   then import cycles. Shared code lives in the package that owns the concept.
6. **Create a package when it has a coherent responsibility**, not to hold one file, and not for a
   phase that has not started.
7. **Interfaces are defined by the consumer**, kept as small as the consumer needs. `KeyStore` lives
   in `auth` because `auth` uses it; the PostgreSQL implementation in `store` depends on `auth`, not
   the reverse.

Single module rather than several: the whole thing deploys as one binary, versions together, and has
no external consumers. Multiple modules would add version-graph management for no benefit.

## Alternatives considered

**Standard Go project layout with `pkg/`.** Widely recognizable. Rejected: `pkg/` signals "importable
by others", which is not true here and creates an implicit compatibility promise. `internal/` makes
the compiler enforce what is actually the case.

**Flat package structure (a handful of large packages).** Fewer boundaries to argue about, and less
import friction. Rejected: it removes exactly the enforcement this decision exists to provide. With
`api` and `gateway` in one package, nothing prevents a handler from calling a provider directly and
bypassing routing, retries, and usage accounting.

**Domain-driven layout (`internal/inference/`, `internal/billing/`, `internal/identity/`) with each
domain holding its own HTTP, logic, and storage.** Good for large systems with independent teams.
Rejected: the domains here are not independent — every request crosses all of them — so the
duplication cost (an HTTP layer per domain, a storage layer per domain) is paid for boundaries that
do not match how the system actually changes.

**Multiple Go modules (one per major component).** Rejected: it introduces version resolution between
components that are always released together, and the module boundary would be enforcing the same
graph `depguard` already enforces, at much higher cost.

**Hexagonal / ports-and-adapters with a formal domain core.** Rejected as ceremony for this shape of
system. The parts of it that pay off — the provider abstraction, the `KeyStore` and `Limiter`
interfaces, consumer-defined ports — are already adopted where they earn their keep. Applying the
full pattern uniformly would add indirection to code that has exactly one implementation.

## Consequences

### Positive

- The dependency graph is checked by tooling on every commit, so architecture erosion is caught in
  CI rather than discovered during a refactor six months later.
- The layout tells a newcomer where things go, which reduces the chance of a duplicate
  implementation appearing in the wrong place.
- Zero exported API surface means no accidental compatibility obligations and complete freedom to
  refactor internals.
- One module, one binary, one version: releases and rollbacks are simple, and `cmd/migrate` shipping
  in the same image guarantees the migrator and the application agree on the schema.

### Negative

- **`depguard` rules must be maintained.** A new package needs a rule, and a forgotten rule silently
  permits a bad import. Mitigation: adding a package is rare, and the rule is part of the same task.
- Consumer-defined interfaces mean some interfaces are declared in more than one place for different
  needs. This is intended, but it looks like duplication to a reviewer unfamiliar with the pattern.
- `internal/` means these packages can never be reused by another repository without moving them.
  Accepted: there is no such consumer, and the move is mechanical if one appears.
- The one-way rule occasionally forces a callback or an interface where a direct call would be
  shorter — the usual price of a layered design, and the point at which the temptation to break the
  rule appears. It is a lint failure precisely so that temptation is resolved by design rather than
  by exception.

### Follow-on obligations

- IR-010 must prove the enforcement works by demonstrating that an illegal import fails lint. A
  `depguard` configuration that is present but ineffective is worse than none.
- Package directories are created when the phase that needs them begins — not up front.
- Any proposal to relax the dependency graph is a new ADR superseding this one, not a `//nolint`
  comment.
