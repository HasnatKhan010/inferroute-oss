# ADR-0012 — Apache License 2.0 for the project

Status: Accepted
Date: 2026-09-01
Deciders: Project owner (selected Apache-2.0 when asked to choose between Apache-2.0, MIT, and
leaving the project unlicensed)
Tasks: IR-002 (adds the `LICENSE` file), IR-009 (contribution conventions)

## Context

`H:\InferRoute` had no `LICENSE` file, and `README.md` said the license was "not yet chosen".
IR-002 creates the file, so the choice had to be made before that task could complete rather
than after.

The choice is not architectural, but it satisfies the ADR criteria in
[README.md](README.md): it is expensive to reverse, and it constrains future work.

- **Expensive to reverse.** Once contributions arrive from anyone other than the owner,
  relicensing requires the agreement of every copyright holder. The practical window for
  changing this closes with the first outside contribution.
- **Constrains future work.** The
  [Definition of Done](../DEFINITION_OF_DONE.md) dependency gate requires a license check on
  every added dependency. That check is meaningless without knowing the project's own license,
  and the answer determines which dependency licenses are compatible.

Absent a license, default copyright applies: nobody may use, modify, or redistribute the code,
which contradicts the project's stated intent of being a reference-quality piece of
infrastructure that others can read and run.

## Decision

InferRoute is licensed under the **Apache License, Version 2.0**.

- `LICENSE` contains the canonical Apache-2.0 text, byte-for-byte as published at
  `https://www.apache.org/licenses/LICENSE-2.0.txt` (11 358 bytes, sha256
  `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30`). It is not retyped,
  reformatted, or abridged.
- The license text is **never edited**, including the appendix. The copyright-holder line in
  the appendix boilerplate is left as published; it is a template, not an assertion.
- Dependencies must carry a license compatible with Apache-2.0 distribution. Permissive
  licenses (MIT, BSD, ISC, Apache-2.0) are acceptable. Strong copyleft (GPL, AGPL, LGPL for
  static linking) is **not** acceptable for a linked dependency and requires a superseding
  decision, not a judgement call at review time.

## Alternatives considered

**MIT.** Shorter, more permissive in feel, and the most common choice for small projects. It
lost because it grants no patent rights explicitly. For a gateway that will be deployed inside
other organizations' infrastructure, an express patent grant and a defensive termination clause
are worth more than brevity — that is precisely the gap Apache-2.0 was written to close.

**No license (all rights reserved).** Rejected: it makes the repository legally unusable by
anyone else while still being publicly readable, which is the worst of both positions and
contradicts the project's purpose.

**AGPL / GPL.** Not seriously considered, and recorded here only to be explicit: strong copyleft
on a gateway that is intended to be embedded in other systems would deter exactly the use the
project is built for.

## Consequences

### Positive

- Express patent grant and clear contribution terms (§5), so contributions do not need a
  separate CLA for the license grant to be unambiguous.
- Compatible with the permissive Go and Node ecosystems the project depends on.
- The dependency-license gate in the Definition of Done now has a concrete rule to apply.

### Negative

- Apache-2.0 is long, and its `NOTICE` mechanics are more involved than MIT's single paragraph.
  Anyone redistributing a modified version must state the changes (§4b).
- Adding a `NOTICE` file later creates a propagation obligation for downstream users, so it
  should be added deliberately or not at all. None exists today.

### Neutral / follow-on obligations

- `README.md` states the license and links to `LICENSE`.
- The copyright holder is **not** recorded anywhere yet: the owner's legal name for copyright
  purposes is not known to this repository, and inventing one would be worse than omitting it.
  Tracked as KI-007 against IR-009.
- Source-file license headers are **not** required by Apache-2.0 and are not adopted; the
  repository-level `LICENSE` governs. If that changes, it needs a superseding ADR, because
  retrofitting headers across the tree is a mechanical change nobody should make twice.
