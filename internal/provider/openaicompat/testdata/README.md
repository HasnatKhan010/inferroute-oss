# Chat Completions evidence

The two compat files are sanitized HTTP 200 captures from
[Google's compatibility endpoint](https://ai.google.dev/gemini-api/docs/openai).
Keep the total reported by each provider. Do not infer a missing usage breakdown.
The original identifiers and generated text are replaced with inert values.

Flash-Lite produced cc-tool and cc-length. The original opaque signature is excluded.
A separate live adapter run verified a signed tool round trip. The offline signature
test injects an inert value. cc-health retains one model from the models list.
cc-auth and cc-invalid retain the observed HTTP 400 array shape and only fields
needed for classification. The former used an invalid test token.

The shared suite injects HTTP 429 with and without a delay, 500, 503, an unknown
status, context and filter errors, a credential canary and transport faults into
recorded data. These cases test local behavior only. No live OpenRouter response
is claimed. [Issue 13](https://github.com/HasnatKhan010/inferroute-oss/issues/13)
tracks that verification separately.