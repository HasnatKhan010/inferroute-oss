# ADR-0002 — OpenAI-compatible API as the external contract

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-016, IR-017, IR-019, IR-039, IR-103, and every endpoint task

## Context

InferRoute's value is that it sits in front of several providers without the client knowing or
caring. That only works if adopting the gateway costs a client nothing more than changing a base
URL and an API key.

The OpenAI Chat Completions API is the de facto interface for LLM inference: the official Python
and Node SDKs, LangChain, LlamaIndex, and most tooling speak it, and several providers already
expose OpenAI-compatible endpoints of their own. A client that already works against OpenAI is the
client we want to serve.

The competing pull is that a bespoke API would let us express routing intent directly — preferred
providers, cost ceilings, fallback policy — instead of hiding it behind a logical model name.

## Decision

**The external contract is the OpenAI API surface**, specifically:

- `POST /v1/chat/completions` (non-streaming and SSE streaming) is the primary endpoint.
- `GET /v1/models`, `GET /v1/models/{id}`.
- `POST /v1/responses` as a documented **stateless subset**.
- Request and response field names, types, and JSON shapes match OpenAI's, including
  `object`, `choices`, `finish_reason`, and `usage`.
- The error envelope is OpenAI's `{"error": {message, type, param, code}}`.
- Authentication is `Authorization: Bearer <key>`.

Compatibility is **verified by the official SDKs in CI** (IR-039), not by our own client, because
our own client would share our own misunderstandings.

InferRoute-specific information is exposed only in ways a strict OpenAI client will ignore:

- Response headers: `X-InferRoute-Provider`, `X-InferRoute-Model`, `X-InferRoute-Attempts`,
  `X-InferRoute-Cache`, `X-Request-Id`.
- An `inferroute` extension object inside `/v1/models` entries.
- A separate `/admin/v1` surface for gateway-specific operations, which is explicitly **not**
  OpenAI-compatible.

Every intentional deviation is enumerated in
[../api/openai-compatibility.md](../api/openai-compatibility.md). Two deviations are accepted at
the outset:

1. **Unknown request fields are rejected** rather than silently ignored, so a client typo fails
   loudly instead of changing behavior invisibly.
2. Some parameters are unsupported and return an explicit `unsupported_parameter` error rather than
   being accepted and ignored.

## Alternatives considered

**A bespoke InferRoute API.** Would express routing intent directly and avoid inheriting another
company's design decisions. Rejected because it destroys the core value proposition: every client
would need custom integration, no existing SDK or framework would work, and adoption cost would
exceed the benefit of the gateway.

**A bespoke API with an OpenAI-compatible facade in front of it.** Rejected as the worst of both:
two surfaces to document, test, and keep in sync, with the facade inevitably lagging. Two competing
representations of the same request is exactly the duplication this project forbids.

**Silently ignoring unsupported and unknown parameters (full OpenAI behavior).** Maximum
compatibility. Rejected because in a gateway a silently ignored `response_format` or a mistyped
`max_tokens` produces a wrong answer with no signal — the client believes a constraint is being
honored that is not. An explicit error is worse for compatibility and better for correctness, and
the trade-off is documented.

**Passing provider-native requests straight through.** Rejected: it makes routing between
differently shaped providers impossible, which is the entire product.

## Consequences

### Positive

- Adoption is a base-URL change; existing SDKs, frameworks, and tooling work unmodified.
- The contract is already documented and widely understood, so the API surface needs no invention
  and no client education.
- The normalized internal request maps naturally onto OpenAI's shape, so translation cost is lowest
  for the most common providers.

### Negative

- **We inherit OpenAI's design decisions**, including awkward ones (`n`, `logprobs`, the
  evolving content-part shapes) and its historical inconsistencies.
- **We are tracking a moving target.** OpenAI adds fields; clients begin sending them; we must
  decide per field whether to support, reject, or pass through. This is ongoing work, not a
  one-time cost.
- Routing intent cannot be expressed directly by the client. It is carried by the logical model
  name plus server-side configuration — a deliberate constraint that keeps policy under operator
  control.
- The `object`/`id`/`created` fields must be synthesized when a provider does not supply them, and
  the synthesis rules must be documented so clients cannot mistake them for provider-assigned
  values.

### Follow-on obligations

- Every deviation is documented in `api/openai-compatibility.md` **at the time it is introduced**,
  and appears in `CHANGELOG.md`.
- SDK compatibility tests (A-22, A-23) are blocking CI jobs, and cover both streaming and
  non-streaming.
- Within a major version, no response field is renamed or removed and no documented error code
  changes its HTTP status. Additive changes only.
- Every error the gateway can return is registered in [../api/errors.md](../api/errors.md), and the
  test suite fails on an undocumented code.
