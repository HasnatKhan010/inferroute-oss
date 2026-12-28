<p align="center">
  <img src=".github/inferroute.svg" width="100%" alt="InferRoute — an inference gateway built in Go">
</p>

<p align="center">
  <a href="https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/security.yml"><img alt="Security checks" src="https://github.com/HasnatKhan010/inferroute-oss/actions/workflows/security.yml/badge.svg?branch=main"></a>
  <a href="go.mod"><img alt="Go module" src="https://img.shields.io/github/go-mod/go-version/HasnatKhan010/inferroute-oss?logo=go&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="Apache 2.0 license" src="https://img.shields.io/badge/license-Apache_2.0-547896"></a>
</p>

<p align="center">
  <a href="https://hasnatkhan010.github.io/inferroute-oss/"><strong>Project website</strong></a> · <a href="#running-it"><strong>Quickstart</strong></a> ·
  <a href="#request-flow">Request flow</a> ·
  <a href="docs/ROADMAP.md">Roadmap</a> ·
  <a href="#documentation">Docs</a> ·
  <a href="#contributing"><strong>Contribute</strong></a>
</p>

**InferRoute** gives developers an OpenAI-compatible API to explore model discovery, request
validation, and failure handling locally. The goal is to let applications keep the same model
name while the gateway selects a provider based on cost, latency, and availability.

> [!IMPORTANT]
> **Early development.** You can test the HTTP gateway today. Live inference is still in progress.
> A valid chat request returns `503 no_provider_available`.

## Running it

Install Go and Git. You can run these checks without an API key or GPU.

**1. Start the gateway**

```sh
git clone https://github.com/HasnatKhan010/inferroute-oss.git
cd inferroute-oss
go run ./cmd/gateway -http-addr=127.0.0.1:18080 -metrics-addr=127.0.0.1:19464
```

**2. Check the gateway from a second terminal**

```sh
curl -i http://127.0.0.1:18080/ready
curl -i http://127.0.0.1:18080/v1/models
```

Use `curl.exe` on Windows. Both requests return HTTP 200. Readiness reports `config` and
`registry` as `ok`, and the static model catalogue lists `ir-chat-large`. Use Ctrl+C to stop
the gateway.

## Request flow

The quickstart opens two listeners on your machine. Your client uses port `18080`.
Process metrics are available separately at `http://127.0.0.1:19464/metrics`.

```mermaid
flowchart LR
    A["Client"] --> B["Gateway · 18080"]
    B --> C["GET /ready"]
    B --> D["GET /v1/models"]
    B --> E["POST /v1/chat/completions"]
    C --> F["Config + registry checks"]
    D --> G["Static model catalogue"]
    E --> H["Request validation"]
    H -->|Valid| I["503 · no provider"]
    H -->|Invalid| J["Structured API error"]
    classDef entry fill:#102638,color:#fff,stroke:#59e4be
    classDef result fill:#d5f8ee,color:#102638,stroke:#35967d
    class B entry
    class F,G result
```

### Why can readiness pass while chat returns 503?

Readiness checks configuration and the model registry. The catalogue can list
`ir-chat-large` before a provider can serve it. This lets you test how a client handles
an unavailable model without sending a prompt upstream.

<details>
<summary><strong>Inspect the model catalogue response</strong></summary>

```json
{
  "object": "list",
  "data": [
    {
      "id": "ir-chat-large",
      "object": "model",
      "created": 1772582400,
      "owned_by": "inferroute"
    }
  ]
}
```

</details>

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

**New here?** Try one of these tasks. Check the issue status and comment before starting.

| If you have… | Start here |
| --- | --- |
| A Linux or macOS machine | [Test the quickstart and share your results](https://github.com/HasnatKhan010/inferroute-oss/issues/4) |
| An eye for setup details | [Clarify the Go prerequisite](https://github.com/HasnatKhan010/inferroute-oss/issues/6) |
| A working local gateway | [Document a healthy readiness response](https://github.com/HasnatKhan010/inferroute-oss/issues/7) |
| Experience with local networking | [Explain how to handle a busy port](https://github.com/HasnatKhan010/inferroute-oss/issues/8) |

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
