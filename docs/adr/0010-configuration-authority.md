# ADR-0010 — PostgreSQL becomes registry authority after YAML bootstrap

Status: Accepted
Date: 2026-09-15
Deciders: Project owner, lead architect
Tasks: IR-006, IR-040–IR-045, IR-084

## Context

InferRoute needs provider, model, alias, route, capability, and price configuration before the
PostgreSQL-backed registry exists. Phase 3 also requires operators to update that configuration
through a YAML file and `SIGHUP`. Phase 7 introduces durable registry tables, and Phase 11 later
adds operator-facing mutations. Without a single precedence rule, two writable sources could
disagree and different instances could route the same request differently.

YAML is useful for a clean installation, disaster recovery, and configuration reviewed with the
deployment. PostgreSQL is better once the service has durable state: it provides transactions,
constraints, audit integration, and one shared view for every gateway instance.

## Decision

YAML is the authoritative registry source through Phase 6. A successful `SIGHUP` parses and
validates the complete file, builds an immutable snapshot, and swaps it atomically. A failed reload
keeps the previous snapshot.

Starting in Phase 7, PostgreSQL is authoritative whenever registry data is present. YAML is then a
bootstrap seed only:

1. On startup, an empty registry is populated from one fully validated YAML document in a single
   transaction.
2. After that transaction commits, the registry is loaded from PostgreSQL and YAML is no longer
   consulted for precedence or overlay.
3. If PostgreSQL already contains registry data, it wins in full. Conflicting YAML values do not
   overwrite, merge with, or shadow database rows.
4. A reload rebuilds the complete immutable snapshot from the current authoritative source. In
   database-authoritative mode, `SIGHUP` reloads PostgreSQL; it does not reapply YAML.
5. An invalid bootstrap, database read failure, or snapshot validation failure publishes nothing.
   Startup fails when no previous snapshot exists; a running process retains its last good
   snapshot and reports the reload failure.

The switch is one-way for a populated database. Returning to YAML authority requires an explicit
operator recovery procedure that empties or replaces the registry state; it cannot happen because
of a transient database failure. Provider credentials remain external secret references and are
never copied into registry tables.

## Alternatives considered

**Keep YAML authoritative and mirror it into PostgreSQL.** This keeps Git-style configuration as
the control plane, but makes database-backed admin changes temporary or impossible. It also turns
PostgreSQL into a cache while the rest of the durable configuration model treats it as the system
of record.

**Merge a database overlay onto YAML on every load.** This appears flexible, but deletion and
conflict semantics become ambiguous. Operators cannot tell which source produced a route, and two
instances can diverge while either source changes.

**Require PostgreSQL from the first registry implementation.** This gives one source immediately,
but jumps Phase 3 ahead into Phase 7 storage work and prevents the earlier phases from running as a
small standalone gateway.

**Reapply YAML whenever the database is unavailable.** Rejected because an outage would silently
change routing policy. The last good database-derived snapshot is the documented degradation path.

## Consequences

### Positive

- Every running mode has exactly one authoritative source.
- A clean installation remains bootstrappable from reviewed YAML.
- Database mutations persist across restarts and converge across instances.
- Reload failure is atomic and cannot expose a partly updated registry.

### Negative

- Editing YAML after the database is populated has no effect, which operators must understand.
- Recovering a lost registry requires an explicit procedure rather than automatic YAML fallback.
- Phase 7 must distinguish an empty registry from a failed database read before seeding.

### Follow-on obligations

- IR-040 defines and validates the bootstrap YAML schema without introducing database access.
- IR-041 keeps the source-independent immutable snapshot and atomic reload behavior.
- IR-084 implements transactional seed-on-empty, database precedence, and database-backed reloads.
- Tests must prove that existing database rows are never overwritten by YAML, failed loads retain
  the last good snapshot, and two instances converge on the same committed registry state.
