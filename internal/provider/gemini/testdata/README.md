# Gemini replay evidence

Only sanitized response fields are stored. Credentials, generated text, real identifiers,
signatures and error messages are excluded or replaced with stable test values.

- `model.json` and `success.json` come from gemini-3.8-flash metadata and direct generation. The original adapter test retains this regression case.
- `lite-model.json`, `tool-*.json`, `length-*.json` and `text-*.json` come from gemini-3.1-flash-lite. Shared text cases use the Flash-Lite capture.
- `health.json` comes from a one-item models list.
- `auth.json` is Google's HTTP 400 invalid-key response. The numbered error files
  preserve status and code for HTTP 400, 401, 403, 404 and 503.
  The 401 came from a generateContent call to gemini-3.8-flash using an invalid
  test bearer token without an API key. The shared unauthorized case replays
  this response. Health authentication still exercises the invalid-key 400.

- `error-429-quota.json` came from a Flash-Lite generateContent input-limit probe.
  The response was HTTP 429 with RESOURCE_EXHAUSTED and no Retry-After header.
  The capture retains only the quota keyword from the message. Google included
  google.rpc.RetryInfo in the body, omitted here along with the other details.
  TestFlashLiteQuotaCapture verifies quota classification and response closure.
  This response cannot establish how an oversized input or a transient rate limit
  is reported. Both transient rate-limit scenarios still use injected faults.

## Verification gaps

The fault-injection run uses these bodies to test transport resets, truncation, size limits,
HTTP 429 with and without a retry hint, 500 and an unknown status. It alters a 400 status
field for context classification, changes a finish reason for safety handling and injects
a credential canary for redaction. Those mutations establish local behavior only.
The real-capture requirement remains open under KI-004. Replace simulated error cases
with matching scrubbed responses before declaring IR-034 complete.