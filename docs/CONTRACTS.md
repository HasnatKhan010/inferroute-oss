# Cross-document contract values

Status: **Authoritative catalogue**
Last updated: 2026-09-15

This catalogue gives repeated contract values one machine-checkable authority. It does not replace
the detailed contract documents; it prevents a copy in one document from drifting away from them.
Every row has a stable key, category, exact value, implementation status, and declaration marker.
A repeated value opts into checking with an adjacent `contract-ref` marker. Planned values are
valid contracts and do not imply that their feature is implemented.

Changing a value requires changing its catalogue row and every reference in the same task. Adding
a reference without a definition, defining the same key twice, leaving a definition unused, or
changing visible prose without its marker fails `make docs-check`.

| Key | Category | Exact value | Status | Declaration |
|-----|----------|-------------|--------|-------------|
| `public_listener_port` | Port | `8080` | Implemented (IR-013) | <!-- contract public_listener_port=8080 --> |
| `internal_listener_port` | Port | `9464` | Implemented (IR-013) | <!-- contract internal_listener_port=9464 --> |
| `http_address_env` | Environment variable name | `INFERROUTE_HTTP_ADDR` | Implemented (IR-011) | <!-- contract http_address_env=INFERROUTE_HTTP_ADDR --> |
| `metrics_address_env` | Environment variable name | `INFERROUTE_METRICS_ADDR` | Implemented (IR-011) | <!-- contract metrics_address_env=INFERROUTE_METRICS_ADDR --> |
| `http_requests_metric` | Metric name | `inferroute_http_requests_total` | Planned (IR-020) | <!-- contract http_requests_metric=inferroute_http_requests_total --> |
| `usage_dropped_metric` | Metric name | `inferroute_usage_dropped_total` | Planned (IR-096) | <!-- contract usage_dropped_metric=inferroute_usage_dropped_total --> |
| `invalid_json_code` | Error code | `invalid_json` | Implemented (IR-015) | <!-- contract invalid_json_code=invalid_json --> |
| `requests_table` | Database table | `requests` | Planned (IR-080) | <!-- contract requests_table=requests --> |
| `max_attempts_default` | Reliability default | `3` | Planned (IR-061) | <!-- contract max_attempts_default=3 --> |
| `retry_budget_ratio_default` | Reliability default | `0.20` | Planned (IR-061) | <!-- contract retry_budget_ratio_default=0.20 --> |
| `breaker_open_timeout_default` | Reliability default | `15s` | Planned (IR-062) | <!-- contract breaker_open_timeout_default=15s --> |

The initial set covers every contract category required by IR-024 and the values used in its
acceptance probes. Each later task registers a repeated value here when it introduces one; a
single-use detail stays in its owning document and does not need a catalogue row.
