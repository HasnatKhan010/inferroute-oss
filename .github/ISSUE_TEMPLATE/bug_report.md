---
name: Bug report
about: Something behaves differently from what a document in docs/ says it should
title: ""
labels: bug
assignees: ""
---

<!--
Describe the observable symptom, not your theory of the cause. "Streams stall after 30 s
under concurrency > 100" is useful; "probably a channel bug" is not. See
docs/KNOWN_ISSUES.md §4.

Never paste a real API key, `Authorization` header, pepper, DSN, prompt, or completion into
this issue. Redact before pasting, and if a secret has already been exposed, treat it as
compromised and rotate it — see docs/SECURITY_MODEL.md.
-->

### What happened

<!-- The observable symptom. Include the exact status line, error code, and error body. -->

### What should have happened

<!-- And which document says so — quote the line, with the file path. -->

### Reproduction

<!-- The smallest sequence that reproduces it. A curl command with the key redacted is ideal. -->

```bash

```

### Evidence

<!-- The canonical request log line (with `request_id`), the relevant metric values, and the
trace ID if tracing was enabled. Redact anything sensitive. -->

```

```

### Environment

- InferRoute version / commit:
- Deployment: <!-- local compose / staging / production -->
- Provider involved, if any:
- Postgres and Redis reachable at the time: <!-- yes / no / unknown -->

### Scope of impact

<!-- Which requests, which clients, how many, how much money, any data affected. This is what
decides the severity in docs/KNOWN_ISSUES.md. -->

### Severity you would assign

<!-- S1 breaks correctness, security, or billing · S2 operationally significant ·
S3 annoyance or gap · S4 cosmetic or documentation -->
