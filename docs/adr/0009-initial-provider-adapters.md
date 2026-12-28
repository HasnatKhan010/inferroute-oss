# ADR-0009 — Initial provider adapters

Status: Accepted (IR-035 verification superseded by [ADR-0014](0014-compatible-verification.md), Gemini model superseded by [ADR-0013](0013-gemini-verification-model.md))
Task: IR-005

## Context

The provider contract needs two distinct wire formats. Testing two services behind the
same Chat Completions interface would leave native message and error translation untested.

## Decision

Use the following integration paths for the initial logical model `ir-chat-large`.
These are targets for the registry in IR-040. The current catalogue is static.

| Task | Integration | Model to verify | Interface |
| --- | --- | --- | --- |
| IR-034 | Google Gemini | `gemini-3.8-flash` | [Native generateContent](https://ai.google.dev/api/generate-content) |
| IR-035 | OpenRouter | `google/gemma-4-26b-a4b-it:free` | [Chat Completions](https://openrouter.ai/docs/api-reference/overview) through the generic `openai_compatible` adapter |

Gemini exercises native content and parts translation. OpenRouter exercises the shared
wire protocol without a separate vendor adapter. Keep model IDs in registry configuration.
Verify availability, capability intersection, prices and privacy settings before enabling routes.

## Verification and consequences

Obtain test credentials through [Google AI Studio](https://aistudio.google.com/apikey)
and [OpenRouter](https://openrouter.ai/settings/keys). Keep them in local secret storage.
Use synthetic requests only. Check [Gemini pricing](https://ai.google.dev/gemini-api/docs/pricing)
and [OpenRouter free models](https://openrouter.ai/collections/free-models) before running
a probe. Free quotas can run out. Stop on quota exhaustion and require explicit approval
before switching to a paid model.

Capture and scrub real provider responses before implementing each adapter. Run the shared
contract suite offline against those fixtures and record a separate successful live check.
Keep retries in the reliability layer. A provider failure must never expose an upstream
body or credential to a client.
