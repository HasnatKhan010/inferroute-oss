# ADR-0011 — Use a bounded text heuristic and label every estimate

Status: Accepted
Date: 2026-09-15
Deciders: Project owner, lead architect
Tasks: IR-007, IR-074, IR-090, IR-092

## Context

Some providers omit token usage, especially while streaming. InferRoute still needs an approximate
count for usage visibility, cost estimates, context-window checks, and token-per-minute protection.
Provider tokenizers differ, model revisions can change tokenization, and the first two provider
adapters have not yet been selected. Treating one tokenizer as universal would create false
precision; recording nothing would leave predictable operational gaps.

The project already requires `usage_source` to distinguish reported, estimated, cached, and unknown
usage. The remaining decision is whether estimation ships, what inputs it supports, and what error
claim is honest enough to enforce with tests.

## Decision

InferRoute will ship a deterministic, dependency-free text heuristic in IR-092. It estimates the
normalized text and canonical serialized tool/schema content actually sent to the provider. Prompt
and completion counts are calculated separately and then summed. Non-text media and any input shape
the estimator cannot account for produce null token counts with `usage_source='unknown'`; the
gateway never fabricates zero.

The heuristic is accepted for a supported model family only while its committed fixture corpus,
captured from real provider usage, meets both bounds:

- for samples with at least 32 reported tokens, `estimate / reported` is between 0.50 and 1.50 for
  every sample;
- for shorter samples, absolute error is at most 16 tokens for every sample.

These are corpus bounds, not a promise that an estimate equals a provider bill. A family that fails
either bound remains `unknown` until its profile or fixture coverage is corrected. Each supported
family includes ordinary prose, code, structured JSON, tool definitions, and multilingual text in
the corpus.

Every persisted estimate uses `usage_source='estimated'`. Provider counts always take precedence
and use `usage_source='reported'`. API responses are not modified to claim provider usage when the
provider supplied none. Costs derived from estimates retain the source label in storage and
reporting and are never presented as exact or invoice-grade provider charges.

Pre-request protective checks use the conservative upper value
`max(2 × estimate, estimate + 16)` derived from the documented lower-bound cases. Persistence and
observability use the unpadded estimate so operational reports do not confuse a safety allowance
with expected usage.

## Alternatives considered

**Bundle an exact tokenizer for every model family.** This can be accurate for known revisions but
adds large, frequently changing data dependencies and still cannot represent proprietary or
OpenAI-compatible providers whose tokenizer is unknown. Provider-reported counts remain the only
authoritative source.

**Use one vendor tokenizer for every provider.** Rejected because a precise result from the wrong
tokenizer is misleading and can drift silently when a provider changes its model.

**Leave missing usage unknown in every case.** This is maximally honest but removes useful cost and
capacity signals for text requests even when a measured approximation is available.

**Return estimated counts in the OpenAI-compatible response.** Rejected because clients reasonably
interpret that field as provider usage. InferRoute keeps the distinction in its own usage records,
logs, metrics, and admin reporting.

## Consequences

### Positive

- Missing provider usage still produces bounded operational estimates for supported text models.
- The implementation stays small and deterministic, with no tokenizer data dependency.
- Unsupported modalities and model families fail honestly to `unknown`.
- Conservative admission checks do not inflate persisted usage figures.

### Negative

- The permitted error is deliberately wide and unsuitable for exact billing.
- Each supported family needs real usage fixtures and can lose estimator support when drift breaks
  the bound.
- Estimated totals may differ materially from provider invoices and must be filtered by source when
  financial precision matters.

### Follow-on obligations

- IR-092 commits the fixture corpus and tests every sample against both bounds.
- IR-090 gives provider-reported usage precedence and preserves `estimated` versus `unknown`.
- H-05 verifies that estimated records and any derived costs remain visibly non-exact.
- `inferroute_usage_estimated_total{provider}` makes estimator use observable without high-cardinality
  labels.
