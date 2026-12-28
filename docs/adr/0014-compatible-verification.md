# ADR-0014 — Verify the generic adapter on two Gemini models

Status: Accepted
Date: 2026-12-29
Deciders: InferRoute maintainer
Tasks: IR-035

## Context

The selected OpenRouter free route returned 429. The maintainer requested completion
against two available models and independent tracking of OpenRouter.

## Decision

Supersede the IR-035 verification target in [ADR-0009](0009-initial-provider-adapters.md)
and the supplemental-only scope in D-91. Use Google's OpenAI-compatible Chat Completions
endpoint with gemini-3.5-flash-lite and gemini-3.6-flash. Track OpenRouter separately in
[issue 13](https://github.com/HasnatKhan010/inferroute-oss/issues/13).
Keep an explicit operator-provided HTTPS base URL and bearer credential. Health checks list
models. Preserve the opaque tool signature in the normalized ID across stateless requests.
Handle both single-object and observed array error envelopes and discard upstream messages.

## Alternatives considered

Waiting for OpenRouter blocks work on a shared protocol. Native Gemini generation would
exercise a different wire format. Both models have a free tier on the selected endpoint.

## Consequences

Use real sanitized replays and identify injected transport and error scenarios separately.
Provider-specific errors still require evidence before treating a deployment as verified.
There is no new gateway route or default model. Configuration and registration remain IR-036/037.