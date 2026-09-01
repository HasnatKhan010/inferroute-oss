# ADR-0007 — OpenTelemetry for traces, Prometheus for metrics

Status: Accepted
Date: 2026-09-01
Deciders: Project owner, lead architect
Tasks: IR-038, IR-067, IR-076, IR-096, IR-104, IR-110–IR-114

## Context

A gateway is only operable if three questions are answerable quickly under pressure:

1. **Is it us or the provider?** — needs latency decomposed into gateway overhead vs. upstream time.
2. **What happened to *this* request?** — needs per-request correlation across auth, routing,
   attempts, and usage.
3. **What is the aggregate trend?** — needs cheap, high-cardinality-safe counters and histograms for
   dashboards and alerts.

Traces answer (2) well and (3) badly. Metrics answer (3) well and (2) not at all. Logs answer (2)
well when the fields are right. All three are needed, and the failure mode is picking one and
straining it to cover the others: sampling traces to build dashboards, or adding a `request_id`
label to a metric.

The project also has an explicit privacy constraint: **prompt and completion content must never
appear in telemetry** ([../SECURITY_MODEL.md](../SECURITY_MODEL.md)). This matters because the
OpenTelemetry GenAI semantic conventions define optional attributes for exactly that content.

## Decision

**Three signals, each used for what it is good at:**

| Signal | Technology | Purpose |
|--------|-----------|---------|
| Metrics | **Prometheus** (pull, `inferroute_` prefix) | Aggregate rates, latencies, saturation; dashboards and alerts |
| Traces | **OpenTelemetry** → OTLP → any backend (Jaeger locally) | Per-request causality and latency attribution |
| Logs | `log/slog` JSON, one canonical line per request | Per-request facts, diagnosis, and audit-adjacent detail |

Binding choices:

- **Prometheus is scraped from an internal listener (`:9464`) only.** `/metrics` and `pprof` are
  never on the public port; operational surface is not public surface.
- **Metric names come from a documented catalogue** in [../OBSERVABILITY.md](../OBSERVABILITY.md),
  and a test fails in **both** directions: a registered metric missing from the document, and a
  documented metric that is not registered.
- **Label values come only from our own enums or the registry — never from client input.**
  `api_key_id` is a log field and a database column, **never** a metric label; per-key analysis is a
  database query.
- Histogram buckets are tuned for LLM latencies (`0.05` … `120` seconds), not for typical web
  request ranges — a default bucket set would put every LLM call in the last bucket.
- **Correlation identifiers** are `request_id` (UUIDv7, client-visible via `X-Request-Id`),
  `trace_id`, `api_key_id`, and `attempt_id`. An inbound `X-Request-Id` is accepted only if it
  matches `^[A-Za-z0-9_.:-]{8,64}$`; otherwise one is generated. Unvalidated inbound identifiers let
  one client poison log search for everyone.
- `trace_id` and `span_id` appear in log lines, and `request_id` is a span attribute, so navigation
  works in both directions.
- **The span tree is fixed and documented**: `inferroute.request` → `auth`, `ratelimit`,
  `cache.lookup`, `route.select`, `provider.attempt` (one per attempt), `stream`, `cache.store`,
  `usage.enqueue`. The asynchronous usage write is a **linked root span**, not a child, because it
  outlives the request.
- **GenAI semantic conventions are followed for attribute naming**, but the optional
  prompt/completion capture attributes are **deliberately not implemented**. No configuration flag
  enables them.
- Sampling: 100% locally; parent-based ~5% in production with errors and slow requests always
  sampled. Metrics are never sampled, which is why alerting is built on metrics rather than traces.
- Alerts live in the repository as code, and **every alert names a section in
  [../operations/runbook.md](../operations/runbook.md)**. An alert without a runbook section is a
  documentation bug.

## Alternatives considered

**OpenTelemetry for all three signals, including metrics.** One SDK, one pipeline, one mental model,
and a genuine option now that the OTel metrics API is stable. Rejected for this project because the
Prometheus pull model is what the target deployment already uses; PromQL is what the alerting rules
and dashboards are written in; and the OTel metric-to-Prometheus mapping introduces naming and type
translation subtleties (`_total` suffixes, delta vs. cumulative temporality) that would make the
documented catalogue harder to guarantee. Revisit if a deployment standardizes on an OTLP-native
metrics backend.

**Prometheus only, no tracing.** Cheaper to operate and sufficient for dashboards and alerts.
Rejected: it cannot answer "what happened to this request", which is the question asked during every
incident and every client complaint. Metrics tell you the error rate is 3%; only a trace or a
canonical log line tells you *which* attempt to *which* provider consumed the deadline.

**A commercial APM (Datadog, New Relic, Honeycomb) with vendor agents.** Excellent turnkey
experience. Rejected as the built-in choice because it is a vendor lock-in decision the operator
should make, not the software. Emitting OTLP and exposing Prometheus keeps every one of those
backends available — most ingest both — without the project depending on any.

**Logs only, with metrics derived by the log pipeline.** Rejected: log-derived metrics are expensive,
lossy under load, and arrive too late for alerting. Also, sampling logs to control cost silently
corrupts the derived rates.

**Add `request_id` or `api_key_id` as metric labels for "better visibility".** Explicitly rejected.
Unbounded label cardinality is the standard way to kill a Prometheus server, and the per-request and
per-key questions are already answered by traces and by SQL respectively.

## Consequences

### Positive

- Each question has an obvious place to look, and the runbook can therefore give one query per
  symptom instead of a search strategy.
- `gateway_overhead_seconds` vs. `provider_duration_seconds` resolves the "is it us or them?"
  question in a single comparison — the highest-value pair of metrics in the system.
- The vendor decision stays with the operator: OTLP out, Prometheus scraped in.
- Bounded cardinality by policy means the metrics system cannot be brought down by a client's
  behavior.
- Content never reaching telemetry is a structural property, not a configuration setting, so no
  misconfiguration can leak a prompt into a trace.

### Negative

- **Three instrumentation surfaces to maintain**, and a new feature must be instrumented in all three
  that apply. Mitigation: the Definition of Done requires it, and the metric-catalogue test enforces
  the documentation half.
- Sampled traces mean the trace for a specific complained-about request may not exist. Mitigation:
  the canonical log line is never sampled and contains the fields needed for most diagnosis; errors
  and slow requests are always sampled.
- Debugging a content-related problem (a malformed prompt causing a provider error) is genuinely
  harder without content in telemetry. Accepted deliberately (AL-06); the mitigation is
  reproduction, not observation.
- Cost: traces and metrics both cost storage. Mitigation: sampling for traces, bounded cardinality
  for metrics, and an explicit review of any new label.
- The Prometheus/OTel split means two configuration surfaces in deployment. Documented in
  [../deployment/production.md](../deployment/production.md).

### Follow-on obligations

- Every new metric, log field, and span attribute is documented in the same change that adds it
  (Definition of Done).
- The redaction canary test (K-06) covers every new surface, including span attributes — not just
  logs.
- Every alert added must have a runbook section added in the same change.
- Adding a metric label requires a cardinality argument in the pull request. "It would be useful"
  is not one.
