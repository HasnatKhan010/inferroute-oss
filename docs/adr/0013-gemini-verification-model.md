# ADR-0013 — Verify native generation on Gemini 3.1 Flash-Lite

Status: Accepted
Date: 2026-12-28
Deciders: InferRoute maintainer
Tasks: IR-034, IR-040

## Context

The Gemini model catalogue listed both Flash 3.8 and Flash-Lite 3.1 for
`generateContent`. Flash 3.8 metadata was accessible, but live Go generation
timed out or returned overload. The maintainer requested a working alternative.

## Decision

Use `gemini-3.1-flash-lite` for native Gemini verification. This supersedes only
the Gemini model selection in [ADR-0009](0009-initial-provider-adapters.md).
The Go adapter completed text generation, health and a two-turn function call
with reported usage. Google lists free-tier input and output for this model
on its [pricing page](https://ai.google.dev/gemini-api/docs/pricing#gemini-3.1-flash-lite).

## Alternatives considered

Waiting for Flash 3.8 would keep the previous target but leave the verification
dependent on its availability. A moving model alias would make replay provenance
harder to establish.

## Consequences

Keep the previous text capture for regression testing and use Flash-Lite for
shared success cases. Quotas and availability can change. Keep model selection
outside the adapter and recheck capabilities, pricing and privacy before enabling
any route in IR-040. The OpenRouter choice and real error capture requirements
remain unchanged.