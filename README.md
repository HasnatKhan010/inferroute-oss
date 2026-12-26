# InferRoute

**An OpenAI-compatible inference gateway and model router, built in Go.**

[![CI](https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/ci.yml)
[![Security checks](https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/security.yml/badge.svg?branch=main)](https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/security.yml)

[Quickstart](#running-it) · [What works today](#what-works-today) · [Roadmap](docs/ROADMAP.md) · [Contributing](#contributing)

InferRoute is designed to give applications one API endpoint while the gateway decides which model
and provider should handle a request. The project focuses on explainable routing, predictable failure
handling, and per-request cost visibility.

> [!NOTE]
> **Early development.** You can run the gateway locally, inspect its model catalogue, and test
> request validation. Valid chat requests return `503 no_provider_available` until a live
> provider is wired into the request path.

## Running it

Install Go and Git. This quickstart needs no provider credentials or external services.

```sh
git clone https://github.com/HasnatKhan010/inferroute-oss.git
cd inferroute-oss
go run ./cmd/gateway -http-addr=127.0.0.1:18080 -metrics-addr=127.0.0.1:19464
```

In a second terminal:

```sh
curl -i http://127.0.0.1:18080/ready
curl -i http://127.0.0.1:18080/v1/models
```

Use `curl.exe` on Windows. Both requests return HTTP 200. Readiness reports `config` and
`registry` as `ok`, and the static model catalogue lists `ir-chat-large`. Use Ctrl+C to stop
the gateway.

## What works today

| Capability | Available now |
| --- | --- |
| Health and readiness | `GET /health` and `GET /ready`, with readiness checks for configuration and the model registry |
| Model discovery | `GET /v1/models` and `GET /v1/models/{id}` read a static catalogue |
| Chat request validation | `POST /v1/chat/completions` validates the request and returns structured API errors |
| Operations | Request IDs, structured logs, graceful shutdown, and process metrics on a separate listener |
| Provider foundation | Shared adapter types, error classification, a guarded outbound HTTP client, and a reusable provider contract test suite |

The [implementation tracker](docs/TASKS.md) records verified work. The
[roadmap](docs/ROADMAP.md) covers live provider calls, routing and fallback, access controls,
usage and cost tracking, and streaming.

## Documentation

| Start here | Read about |
| --- | --- |
| [Local development](docs/deployment/local.md) | Toolchain, configuration, and development commands |
| [Architecture](docs/ARCHITECTURE.md) | Gateway boundaries and design decisions |
| [HTTP API](docs/api/endpoints.md) | Endpoints and examples |
| [OpenAI compatibility](docs/api/openai-compatibility.md) | Compatibility goals and documented deviations |
| [Security model](docs/SECURITY_MODEL.md) | Trust boundaries and safeguards |
| [Known issues](docs/KNOWN_ISSUES.md) | Current gaps and limitations |

## Contributing

[Good first issues](https://github.com/HasnatKhan010/inferroute-oss/contribute) · [Contributor guide](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Report a vulnerability](SECURITY.md)

InferRoute is maintained by [Hasnat Khan](https://github.com/HasnatKhan010).

- **Report a bug.** Use the [bug report template](.github/ISSUE_TEMPLATE/bug_report.md) and include
  the command you ran, your platform, and what you observed.
- **Pick a task.** Check [TASKS.md](docs/TASKS.md) and its [implementation plan](docs/IMPLEMENTATION_PLAN.md).
  Read [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md) before making changes.
- **Open a pull request.** Follow the [development workflow](docs/DEVELOPMENT_WORKFLOW.md) and
  include what you ran to verify the result.

Common checks with Make installed:

```sh
make build
make test
make lint
make docs-check
```

## License

InferRoute is licensed under the [Apache License 2.0](LICENSE).
