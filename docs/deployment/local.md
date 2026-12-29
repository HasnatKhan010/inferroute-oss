# Local Development Setup

Status: **Authoritative** (target state; the stack lands incrementally across Phases 0–10)
Last updated: 2026-09-16
Production: [production.md](production.md) · Runbook: [../operations/runbook.md](../operations/runbook.md)

Goal: **clone → `make dev` → a working gateway**, with no manual database setup and no real
provider credentials required.

---

## 1. Prerequisites

| Tool | Version | Required for | Verify |
|------|---------|--------------|--------|
| Go | ≥ 1.26 | Everything | `go version` |
| A C compiler | any | `go test -race` (`make test`, `make cover`) | `gcc --version` |
| Docker + Compose v2 | recent | Postgres, Redis, observability stack | `docker compose version` |
| Make | any | Task entry points | `make --version` |
| Node.js | ≥ 20 | Dashboard (Phase 11+) | `node --version` |
| `psql` | ≥ 15 | Manual inspection (optional) | `psql --version` |
| `redis-cli` | any | Manual inspection (optional) | `redis-cli --version` |
| k6 | ≥ 0.50 | Load testing (Phase 12+) | `k6 version` |

The C compiler is not optional in practice: Go's race detector requires cgo, so without one
`make test` fails with `-race requires cgo`. Linux and macOS have this by default. Windows does
not — install a MinGW-w64 toolchain (for example a [winlibs](https://winlibs.com/) build) and put
its `bin` directory on `PATH`. Verify it can **link**, not just run: `gcc --version` succeeds on a
partially extracted toolchain, while compiling a trivial `int main(void){return 0;}` does not.

### Versions verified on the reference machine

Installed and verified by IR-001 on 2026-09-01 (Windows 11 Pro 26200, Git Bash):

| Tool | Verified version | Command |
|------|------------------|---------|
| Go | `go1.27.0 windows/amd64` | `go version` |
| gcc (MinGW-w64, UCRT) | `16.1.0` (winlibs `x86_64-ucrt-posix-seh r4`) | `gcc --version` |
| Docker Engine | `29.7.2` (client and server, API 1.55, server `linux/amd64`) | `docker version` |
| Docker Compose | `v5.4.0` | `docker compose version` |
| Make | `GNU Make 4.4.1` | `make --version` |
| Node.js | `v24.18.0` (npm `11.16.0`) | `node --version` |
| git | `2.55.0.windows.3` | `git --version` |

The C compiler was **not** part of the IR-001 install — the gap surfaced in IR-010, when `make test`
failed with `-race requires cgo`. It was added then, and verified by linking a trivial C program
rather than by reading `gcc --version`: a partially extracted MinGW passes the version check and
then fails with `cannot find -lkernel32`.

`psql`, `redis-cli`, and k6 are **not** installed. They are optional: `psql` and `redis-cli`
are for manual inspection only (§7, §8) — the containers ship their own clients, reachable
with `docker compose exec postgres psql` and `docker compose exec redis redis-cli`. k6 is not
needed before Phase 12.

On Windows, use Git Bash or WSL2. The Makefile targets assume a POSIX shell; Docker Desktop
with the WSL2 backend is the tested configuration (`wsl --list --verbose` shows the
`docker-desktop` distribution in state `Running`, version 2).

> **After installing, open a new shell.** The installers append to the persisted user `PATH`,
> which an already-open shell does not inherit. `go`, `docker`, and `make` resolve in a new
> shell; in an existing one they appear absent even though the install succeeded.

## 2. First run

```bash
git clone <repo-url> InferRoute && cd InferRoute
```

```bash
cp .env.example .env
```

```bash
make dev
```

`make dev` will:
1. Start Postgres and Redis via Compose and wait for their health checks.
2. Apply migrations (`cmd/migrate up`).
3. Seed a development user and API key, printing the key **once**.
4. Start the gateway with `INFERROUTE_ENV=development` on `:8080` (internal listener `:9464`).

Verify:

```bash
curl -s localhost:8080/health
```

```bash
curl -s localhost:8080/v1/models | jq
```

Until Phase 2 lands, `POST /v1/chat/completions` deliberately answers
`503 no_provider_available` — that is the honest Phase 1 behavior, not a bug.

## 3. Compose services and ports

Fixed across all documents ([../architecture/system.md](../architecture/system.md)); changing
one means changing it everywhere.

| Service | Port | Purpose | Phase |
|---------|------|---------|-------|
| `gateway` | 8080 | Public API | 1 |
| `gateway` (internal) | 9464 | `/metrics`, `pprof` (opt-in) | 1 |
| `postgres` | 5432 | System of record | 7 |
| `redis` | 6379 | Ephemeral shared state | 7 |
| `prometheus` | 9090 | Metrics | 10 |
| `grafana` | 3001 | Dashboards (3000 is taken by the web app) | 10 |
| `otel-collector` | 4317 | OTLP/gRPC ingest | 10 |
| `jaeger` | 16686 | Trace UI (dev only) | 10 |
| `web` | 3000 | Dashboard | 11 |
| `upstream-stub` | 8090 | Fake provider for tests and load runs | 12 |

Compose profiles keep the default footprint small:

```bash
docker compose up -d                        # postgres + redis only
```

```bash
docker compose --profile observability up -d  # + prometheus, grafana, collector, jaeger
```

```bash
docker compose --profile full up -d           # everything incl. web and the stub
```

## 4. Configuration

Precedence: **defaults → config file → environment → flags** (later wins). Secrets come only
from the environment or `*_FILE`, never from the config file.

### 4.1 Implemented runtime settings (IR-011)

`gateway -check-config` validates and prints `configuration valid` without starting a listener.
`-version` and `-help` work without reading configuration. Ordinary startup validates, then
serves public and internal listeners. The binary does **not** auto-load `.env` files.
Export environment variables or use a deployment tool's env-file support.

`-config PATH` (or `INFERROUTE_CONFIG_FILE`) selects an optional YAML file; there is no default
file. A supplied path must be nonempty and readable. A flag overrides the environment selector.
YAML is a single flat mapping, at most 1 MiB. Unknown/duplicate keys, nested values, aliases,
anchors, custom tags, nulls and multiple documents are rejected. List values are comma-separated
strings, not YAML sequences. All supplied sources must parse; constraints apply to the final
merged settings. Unknown flags fail; environment variables outside the table are not consumed.

For each row, the environment name is `INFERROUTE_` plus the **uppercase YAML key**;
the flag is `-` plus the key with underscores replaced by hyphens. For example,
`log_level` → `INFERROUTE_LOG_LEVEL` → `-log-level`. Flags accept `-name=value` or
`-name value`; booleans accept a bare flag for true and `-name=false` for false.
Repeated flags use the last value. Positional arguments are refused.

| YAML key | Default | Constraint / scope |
|----------|---------|--------------------|
| `env` | `development` | `development`, `test`, `production` |
| `log_level` | `info` | `debug`, `info`, `warn`, `error` |
| `log_format` | `json` | `json` or `text`; production requires `json` |
| `http_addr` / `INFERROUTE_HTTP_ADDR` | `:8080` | Host/IP and numeric port 1–65535; IPv6 in brackets <!-- contract-ref http_address_env=INFERROUTE_HTTP_ADDR --> |
| `metrics_addr` / `INFERROUTE_METRICS_ADDR` | `:9464` | Same address syntax; must differ from `http_addr`; keep private <!-- contract-ref metrics_address_env=INFERROUTE_METRICS_ADDR --> |
| `request_timeout` | `120s` | Positive Go duration |
| `shutdown_timeout` | `120s` | At least `request_timeout` (D-64) |
| `max_body_bytes` | `4194304` | Positive 64-bit integer; enforcement is IR-020 |
| `max_header_bytes` | `65536` | Positive platform integer; enforced by both HTTP servers |
| `max_messages` | `512` | Positive platform integer; enforcement is IR-020 |
| `max_tools` | `128` | Positive platform integer; enforcement is IR-020 |
| `max_json_depth` | `32` | Positive platform integer; enforcement is IR-020 |
| `trust_inbound_request_id` | `false` | Strict `true`/`false`; middleware is IR-014 |
| `cors_allowed_origins` | empty | Exact http(s) origins, no credentials/path/query/fragment; ports 1–65535; `*` only outside production; middleware is IR-020 |
| `enable_fake_provider` | `false` | Strict boolean; production refuses true; implementation is IR-022 |
| `allow_insecure_provider_urls` | `false` | Strict boolean; production refuses true; URL/dial guards are IR-032/IR-036 |
| `provider_url_allowlist` | empty | Exact hostnames or IPs, no schemes/ports/wildcards; URL enforcement is IR-036 |
| `enable_pprof` | `false` | Strict boolean; internal listener only; production also requires acknowledgement |
| `pprof_acknowledge_risk` | `false` | Strict boolean |
| `assume_tls_terminated` | `false` | Strict boolean; no TLS termination implemented here |
| `log_prompts` | `false` | Must remain false in every environment |
| `unsafe_allow_prompt_logging` | `false` | Must remain false in every environment; no override |

Example runtime file:

```yaml
env: development
log_level: debug
http_addr: 127.0.0.1:8080
metrics_addr: 127.0.0.1:9464
request_timeout: 120s
shutdown_timeout: 120s
```

The only implemented secret inputs are `INFERROUTE_API_KEY_PEPPER` and `INFERROUTE_IP_PEPPER`,
or their `_FILE` alternatives. They are forbidden in YAML and flags. Supplying both sources,
an empty secret or fewer than 32 bytes fails. Production refuses case-insensitive `dev-only`
values. Mounted secret files are capped at 4 KiB; one terminal LF or CRLF is removed, all other
bytes are preserved. Peppers remain optional until authentication (IR-070); the required-secret
validation hook exists now. Secret formatting, slog, JSON and text serialization redact values.
Configuration errors name fields and constraints without echoing values or file paths.

### 4.2 Planned development environment

The following includes later-phase storage and provider settings, **not all supported today**.
Use the committed `.env.example` for the implemented runtime subset:

```bash
INFERROUTE_ENV=development
INFERROUTE_LOG_LEVEL=debug
INFERROUTE_LOG_FORMAT=text                 # human-readable locally; json in production

INFERROUTE_POSTGRES_DSN=postgres://inferroute:inferroute@localhost:5432/inferroute?sslmode=disable
INFERROUTE_REDIS_URL=redis://localhost:6379/0

INFERROUTE_API_KEY_PEPPER=dev-only-pepper-change-me-0123456789abcdef
INFERROUTE_IP_PEPPER=dev-only-ip-pepper-0123456789abcdef

INFERROUTE_CONFIG_FILE=./config/inferroute.dev.yaml
INFERROUTE_PROVIDER_URL_ALLOWLIST=localhost,127.0.0.1
INFERROUTE_ALLOW_INSECURE_PROVIDER_URLS=true   # needed for the local stub over http

# Provider credentials, referenced by credential_ref in the config file:
# PROVIDER_A_API_KEY=sk-...
# PROVIDER_B_API_KEY=...
```

The dev pepper is fine locally and **fatal in production** — production config validation
rejects any pepper containing `dev-only`.

## 5. Developing without provider credentials

Most work needs no real provider. Two options:

**Fake provider (in-process, tests).** `internal/provider/fake` is registered only under the
`test` build tag or when `INFERROUTE_ENABLE_FAKE_PROVIDER=true` **and**
`INFERROUTE_ENV != production`. It is scriptable: latency, errors by kind, streaming, malformed
responses.

**Upstream stub (out-of-process, load and manual).** `test/load/upstream` speaks the
OpenAI-compatible wire format on `:8090`. Point a provider at it:

```yaml
providers:
  - name: stub
    type: openai_compatible
    base_url: http://localhost:8090/v1
    credential_ref: STUB_API_KEY
    enabled: true
```

Neither is ever enabled in a production build. A mock must never masquerade as production
functionality — the environment guard exists to make that structurally impossible.

## 6. Common commands

`make` with no target prints this list from the `Makefile` itself, which is the copy to trust if
the two ever disagree.

### 6.1 Available now (IR-010)

```bash
make build            # build ./cmd/... into ./bin, stamped with version and commit
```

```bash
make test             # unit tests, -race -short, order shuffled
```

```bash
make lint             # golangci-lint run: the linters, the govet checks, and the gofumpt check
```

```bash
make fmt              # apply gofumpt
```

```bash
make run              # run the gateway from source
```

```bash
make cover            # coverage profile, printed total, and coverage.html
```

```bash
make tools            # install the pinned golangci-lint into $(go env GOBIN)
```

```bash
make docs-check       # documentation: relative links, anchors, task IDs, test-matrix IDs
make security         # pinned govulncheck and Git-history Gitleaks scans
make coverage-check   # enforce floors on an existing coverage.out (also part of make cover)
```

```bash
make clean            # remove ./bin and the coverage artifacts
```

Two notes on these:

- `make run` serves public `:8080` and internal `:9464`. The static model registry makes `/ready`
  return 200; `/health`, `/v1/models`, and the honest chat-completions stub are available. Internal `/metrics` exposes process metrics;
  `/debug/pprof/` requires `enable_pprof`. Public metrics/profiling paths return 404.
- Both listeners allow 5 s for headers, 60 s for idle connections, and `request_timeout` for
  reads/writes. SIGINT/SIGTERM first fail readiness, then drain both listeners and flush within
  one `shutdown_timeout` budget. Deadline expiry closes connections and exits 1; clean drain
  exits 0. The Linux subprocess test exercises actual SIGTERM; Windows transport tests inject
  cancellation because Windows does not implement Unix SIGTERM delivery.
- `make lint` is one command on purpose. `golangci-lint run` includes the `govet` checks and
  reports the enabled formatter's findings, so a separate `go vet` or `gofumpt -l` step would be a
  second way to run the same check — and the two would eventually disagree about the version.
- `make cover` writes `coverage.html` rather than opening a browser, so it behaves identically on
  a developer machine and in CI.
- `make docs-check` runs `go run ./tools/docscheck`, so the pinned Go toolchain is its only
  prerequisite and there is no stale binary in `./bin` to explain away when it disagrees with the
  tree. It reads repository Markdown except generated, dependency, and fixture directories, and fails on
  a broken relative link, a link to a heading that does not exist, a duplicate or orphaned `IR-###`,
  a dependency on an `IR-###` that no row defines, or a test ID in plan Tests fields or status
  Verification cells missing from [../testing/test-matrix.md](../testing/test-matrix.md).
  The supported syntax and limitations are in [../TESTING_STRATEGY.md](../TESTING_STRATEGY.md).

### 6.2 Arrive with the task that needs them

These are specified, not yet written. The owning task adds the target and updates this list in the
same change.

| Command | Purpose | Task |
|---------|---------|------|
| `make test-integration` | runs the in-process gateway suite with test fakes and no external network | IR-022 |
| `make test-all` | runs the complete unit and in-process integration suite | IR-022 |
| `make migrate-up` | apply migrations | IR-080 |
| `make migrate-status` | show applied and pending migrations | IR-080 |
| `make migrate-new name=…` | scaffold a new migration pair | IR-080 |
| `make dev` | full local stack + gateway with live reload | IR-089 |
| `make seed` | dev user, key, provider, model, routes | IR-089 |
| `make db-reset` | drop, recreate, migrate, seed (destructive, local only) | IR-089 |

## 7. Database work

```bash
psql "$INFERROUTE_POSTGRES_DSN"
```

Useful during development:

```sql
SELECT id, status, model, provider, attempts, duration_ms, cost_usd
FROM requests ORDER BY created_at DESC LIMIT 20;
```

```sql
SELECT provider, state, consecutive_failures, checked_at FROM provider_health;
```

Migrations are forward-only, one purpose per file, named
`NNNN_snake_case_description.up.sql` (with a `.down.sql` for local convenience only — down
migrations are never run in production; see
[../database/schema.md](../database/schema.md) §Migration policy).

```bash
make migrate-new name=add_provider_region
```

## 8. Redis inspection

```bash
redis-cli -n 0 --scan --pattern 'ir:*' | head -50
```

```bash
redis-cli -n 0 ttl 'ir:rl:v1:rpm:<key_id>:<window>'
```

Every key must have a TTL. A key with `ttl == -1` is a bug (test F/N-09 exists to catch it in
CI, but seeing it locally is the faster feedback).

Never run `FLUSHALL` against a shared Redis; `make db-reset` handles local cleanup with the
correct namespace.

## 9. Observability locally

```bash
docker compose --profile observability up -d
```

| What | Where |
|------|-------|
| Metrics | http://localhost:9464/metrics |
| Prometheus | http://localhost:9090 |
| Grafana | http://localhost:3001 (admin/admin, dev only) |
| Traces | http://localhost:16686 |

Set `INFERROUTE_OTEL_ENDPOINT=localhost:4317` to emit traces; leave it unset and tracing is a
no-op. Locally, sampling is 100%.

`pprof` is opt-in on the internal listener:

```bash
INFERROUTE_ENABLE_PPROF=true make run
```

```bash
go tool pprof -http=:7000 http://localhost:9464/debug/pprof/profile?seconds=30
```

## 10. Editor and tooling

- `gofumpt` on save; `golangci-lint` configured in `.golangci.yml` and identical in CI, so
  "works locally, fails in CI" cannot happen from lint drift.
- `depguard` rules encode the dependency direction from
  [../ARCHITECTURE.md](../ARCHITECTURE.md) §3 — an import that violates layering fails lint
  rather than surviving to review.
- Pre-commit (optional, recommended): `gofumpt`, `go vet`, `gitleaks`, and the docs link check.

## 11. Troubleshooting local setup

| Symptom | Cause | Fix |
|---------|-------|-----|
| `dial tcp 127.0.0.1:5432: connect: connection refused` | Postgres not up yet | `docker compose ps`; wait for `healthy`; `make dev` waits automatically |
| `pepper must be at least 32 bytes` at startup | `.env` not copied or truncated | `cp .env.example .env` |
| `provider base_url not in allowlist` | `INFERROUTE_PROVIDER_URL_ALLOWLIST` unset | Add the host; for the stub, `localhost` |
| `503 no_provider_available` on every request | Expected before Phase 2, or no route matches | Check `/v1/models`; check the config file's routes |
| `401` with the seeded key | Reseeded database, old key | `make seed` and use the newly printed key |
| Port already in use (3000/8080/9090) | Another local service | Override via `INFERROUTE_HTTP_ADDR` or the Compose port mapping |
| Integration tests fail with "database does not exist" | Dependencies not running | `make test-integration` (it manages them) |
| Slow first request after startup | Cold connection pools and registry load | Expected; `/ready` reports when warm |
| `go`/`docker`/`make: command not found` right after installing them | The shell was open before the installer appended to `PATH` | Open a new shell. See the note in §1 |
| `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1` | No C compiler on `PATH` | Install a MinGW-w64 toolchain and add its `bin` to `PATH` (§1). If `gcc --version` works but `gcc` cannot link (`cannot find -lkernel32`), the extraction was incomplete — re-extract |
| `An Application Control policy has blocked this file` for `go-build…\<pkg>.test.exe` | **Windows 11 with Smart App Control enforced.** Code Integrity rejects each new unsigned Go executable by design | Keep Smart App Control enabled. Run tests in Linux locally and use the native Windows CI gate; see below |
| `go: unlinkat …\go-build…\<pkg>.test.exe: The process cannot access the file…` **after** every test printed `ok` | **Windows only.** The earlier sharing violation was superseded before its lock owner was captured (KI-008) | Do not add retries or scanner exclusions. Check Code Integrity event 3077 first; use the native Windows CI gate |
| Docker Desktop never becomes ready; `docker version` hangs or reports the daemon is unreachable | **Windows only.** A previously killed Docker backend left orphaned AF_UNIX socket files. Windows implements these as reparse points that cannot be opened, stat'd, or deleted once orphaned, so the backend aborts at startup trying to re-bind one | Read `%LOCALAPPDATA%\Docker\backend.error.json` — it names the exact socket path. Quit Docker Desktop, then **rename the socket's parent directory** aside (`Rename-Item`); deleting the file itself fails with `The file cannot be accessed by the system.`, but renaming the parent does not require opening its children. Known locations: `%LOCALAPPDATA%\Docker\run\` and `%LOCALAPPDATA%\docker-secrets-engine\`. Clear **all** of them before restarting — the backend aborts on the first one it hits, so fixing them one at a time just moves the error. A reboot also clears them |

### README quickstart port already in use (IR-203)

If another service uses a [quickstart](../../README.md#running-it) port, the gateway
can report `http_addr: could not bind listener` for `18080` or
`metrics_addr: could not bind listener` for `19464`. Leave that service running
and pick two distinct free ports on `127.0.0.1`. From the repository root, run

```sh
go run ./cmd/gateway -http-addr=127.0.0.1:18081 -metrics-addr=127.0.0.1:19465
```

In a second terminal, send both requests to the HTTP port (`18081` here).
The metrics listener uses `19465`. Use `curl.exe` on Windows.

```sh
curl -i http://127.0.0.1:18081/ready
curl -i http://127.0.0.1:18081/v1/models
```

Expect HTTP 200 for both. With the quickstart defaults, `/ready` reports `ok` for
`config` and `registry`, and the model list includes `ir-chat-large`. Stop the
gateway with Ctrl+C in the first terminal.

### Windows executable cleanup investigation (IR-023)

On 2026-09-02, ordinary `make test` printed `ok` for both tested packages, then exited 2
because Go could not delete `docscheck.test.exe`. A targeted run without `-race` also hit
this cleanup error, so the race detector is not a necessary trigger.

`GOFLAGS=-work make test cover lint build` passed with race detection still enabled.
Go printed its `WORK` directories and retained them, isolating deletion as the failing step.
This flag is for diagnosis only: it leaves build artifacts behind, and is not set in the
Makefile, the persistent environment, or CI. The successful diagnostic run does not satisfy
IR-023's requirement for 20 consecutive ordinary `make test` runs.

The installed Go 1.27.0 source in `src/cmd/internal/robustio/` already retries Windows sharing
violations for up to two seconds. Adding another test retry loop would hide failures.

On 2026-09-16, the current failure became deterministic and named its source. Code Integrity
events 3033 and 3077 record Go and PowerShell attempting to launch freshly linked test/tool
executables that fail the enterprise signing level under policy
`{0283ac0f-fff1-49ae-ada1-8a933130cad6}`. Microsoft identifies that policy as
`VerifiedAndReputableDesktop`, the Smart App Control enforcement policy. The registry reports
`VerifiedAndReputablePolicyState = 1`; the generated executables report `NotSigned`.

This is not a Defender or Avast exclusion problem. Smart App Control blocks unknown unsigned
code and has no per-file development exception. Turning it off through Settings is a one-way
security change, so the reference machine keeps it enabled. Native Windows race verification runs
on the clean Windows Server 2025 CI reference; local testing uses Linux. No antivirus exclusion,
retry, persistent `GOFLAGS=-work`, or security-setting change is part of the fix.

### Windows loopback investigation (IR-026)

On 2026-09-03, focused `go test -work -race -v -timeout 45s ./internal/api` passed, while
full-suite and `GOFLAGS="-work -p=1" make test` runs timed out on localhost HTTP requests.
Handler-entry checks now report the actual client error instead of waiting indefinitely.
This is KI-010, separate from temporary-file cleanup. Linux CI on the same code passes
unit/race tests, real SIGTERM subprocess tests and coverage (API 92.0%, overall 93.3%).

Avast `detections.log` records analysis of `bin/gateway.exe` at 08:44:47 UTC, and
`StreamFilter.log` records inspection of the oversized-header test at 08:47:13 UTC.
These establish scanner involvement, not the cause of the stall. No scanner settings changed.
The real Windows gateway's `/ready`, `/metrics` and opt-in profiling were verified after startup.

On 2026-09-17, the Smart App Control-approved gateway binary completed 100 raw `TcpClient`
HTTP exchanges and 100 independent `curl` requests against `/health`; every request returned
`HTTP/1.1 200 OK`/status 200. The Windows Server 2025 reference also completed 20 consecutive full
race suites in [CI run 35135835056](https://github.com/HasnatKhan010/inferroute/actions/runs/35135835056).
Together these isolate the historical stalls to the original workstation enforcement environment,
not the listener, HTTP stack, or test concurrency. The permanent Windows gate runs
`tools/diagnostics/windows-loopback.ps1` after the full race suite and build. It uses both raw TCP
and `curl`, performs no request retry, and fails on the first missing or non-200 response.

Local Linux verification used `golang:1.27.0-bookworm` (image digest
`sha256:ded31c68586d2e49e760acc2e65a884b23d032e9bbbed0ae0c55abd3fcaf4452`), a read-only source
mount copied into the container, and the existing Go download cache as a read-only file proxy.
The container's HTTPS certificate verification failed, so dependencies came from that verified
cache with Go checksum checks preserved and container networking disabled. `make test cover
build docs-check` passed; the built binary returned the expected 503/200/404 responses and
exited 0 after SIGTERM. The signal test also proved held-response completion and forced closure.

Deeper problems: [../operations/troubleshooting.md](../operations/troubleshooting.md).

## 12. Local hygiene rules

1. Never commit `.env`, real credentials, or a real API key. `gitleaks` runs in CI but the
   commit history is forever.
2. Never point a local gateway at production Postgres or Redis. `INFERROUTE_ENV=development`
   plus a production DSN fails validation for exactly this reason.
3. Prices and provider configuration are seeded, not hand-edited in the database — otherwise
   local behavior diverges from what the config files describe.
4. Run `make lint test` before pushing; CI runs the same commands, so a red CI after a green
   local run means an environment difference worth investigating, not a retry.
