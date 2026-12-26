# Coding Standards

Status: **Authoritative**
Last updated: 2026-09-01
Enforced by: `make lint` (`gofmt`, `golangci-lint` with `depguard`), `make test -race`, CI.
Anything in this document that can be enforced by a linter **should** be, and unenforced rules are
reviewer responsibilities.

Related: [CODING conventions in DEVELOPMENT_WORKFLOW.md](DEVELOPMENT_WORKFLOW.md) ·
[TESTING_STRATEGY.md](TESTING_STRATEGY.md) · [OBSERVABILITY.md](OBSERVABILITY.md)

---

## 1. Principles

1. **Boring, obvious code.** This is infrastructure: it must be debuggable at 3 a.m. by someone who
   did not write it. Cleverness that saves five lines and costs ten minutes of reading is a net
   loss.
2. **Standard library first.** A dependency must earn its place. `net/http`, `log/slog`,
   `encoding/json`, `context`, `errors`, `sync/atomic`, `crypto/*` cover most of what a gateway
   needs.
3. **Explicit over implicit.** No hidden global state, no init-order dependencies, no magic. If
   behavior depends on configuration, the configuration is a parameter.
4. **Errors are values and part of the design.** In a gateway, error handling *is* the product.
5. **Make the illegal state unrepresentable** where a type can do it — a `Secret` that cannot be
   printed beats a rule that says "don't print secrets".
6. **One way to do each thing.** One error type, one renderer, one HTTP client factory, one Redis
   key builder, one config loader. Two is the bug.

## 2. Repository layout

```
cmd/gateway/          main: wiring only, no business logic
cmd/migrate/          main: migration runner
internal/api/         HTTP layer: server, router, middleware, handlers, OpenAI types
internal/apperr/      canonical error type, codes, envelope renderer
internal/auth/        keys, hashing, principal, authorization
internal/cache/       response cache
internal/config/      typed configuration, loading, validation
internal/gateway/     request orchestration (the composition root of a request)
internal/observability/ logging, metrics, tracing, readiness
internal/provider/    provider abstraction, adapters, contract suite, http client
internal/ratelimit/   limiter interface and implementations
internal/registry/    models, aliases, routes, snapshots
internal/reliability/ retry, backoff, breaker, health, deadlines
internal/router/      candidate selection and strategies
internal/store/       postgres and redis access, repositories, migrations
internal/usage/       usage extraction, cost, async writer
test/integration/     cross-component tests
test/load/            k6 scenarios and the upstream stub
tools/                small internal tools (docs checker)
web/                  Next.js dashboard (Phase 11)
```

Rules:

- Everything is `internal/` unless there is a reason to export it. There is currently no reason.
- **Dependency direction is one-way**, enforced by `depguard` in `.golangci.yml`:
  `api → gateway → {router, reliability, provider, registry, usage, cache, auth, ratelimit} → {config, observability, apperr}`.
  A lower layer importing a higher one is a lint failure, not a style opinion.
- **`internal/store` is below the request path but imports upward into the domain packages**, and
  this is deliberate. Interfaces are declared by the consumer (§1), so `auth` declares the key
  repository it needs and `store` implements it — `store → auth`, never `auth → store`. Reading the
  arrow the other way makes it an import cycle, which the compiler rejects anyway. What `store` may
  not import is the request path itself: `api`, `gateway`, `router`, `reliability`, `provider`.
- `internal/provider/*` adapters may not import `api`, `router`, `gateway`, or `store`.
- Create a package when it has a coherent responsibility, not to hold one file. Do not create
  packages for phases that have not started.
- No `utils`, `common`, `helpers`, `misc`, or `base` packages. They become dumping grounds and then
  import cycles.

## 3. Go: naming and shape

- Standard Go naming: `MixedCaps`, no underscores, initialisms uppercase (`ID`, `URL`, `HTTP`,
  `TTL`, `SSE`). `apiKeyID`, not `apiKeyId`.
- Package names are singular, lowercase, no underscores: `provider`, `registry`, `ratelimit`.
- Avoid stutter: `provider.Provider` is acceptable for the central interface; `provider.NewProvider`
  is not — use `provider.New`.
- Interfaces are named for behavior (`Provider`, `Stream`, `KeyStore`, `Limiter`), and are **defined
  by the consumer**, kept as small as the consumer needs.
- Constructors return concrete types and take dependencies as parameters. `New(cfg Config, deps
  Deps) (*Thing, error)`.
- Functions do one thing. A function longer than roughly 60 lines or nested more than three levels
  deep is a signal, not a crime — but look at it.
- Comments explain **why**, not what. Exported identifiers get a doc comment starting with the
  name. Comments that restate the code are deleted.
- No package-level mutable state. Configuration and dependencies are injected. The only acceptable
  package-level variables are `errors.New` sentinels and genuinely immutable tables.

## 4. Errors

- Wrap with context: `fmt.Errorf("resolve model %q: %w", id, err)`. The message reads as a chain:
  lowercase, no trailing punctuation, no "failed to" prefix.
- Use `errors.Is` / `errors.As`. Never compare error strings.
- **Client-facing errors go through `internal/apperr` and the single renderer.** No handler builds
  a response body by hand.
- The internal cause is never in the client response, and an upstream provider body is never echoed
  to a client.
- `panic` only for programmer error that cannot be recovered meaningfully (an impossible switch
  case, a nil dependency at construction). Never for input handling.
- Never ignore an error. `_ =` is allowed only with a comment saying why it cannot matter — and
  `defer resp.Body.Close()` is one of the few legitimate cases.
- Sentinel errors are defined next to the code that returns them, not in a shared error dump.

## 5. Context

- Every function that performs I/O takes `ctx context.Context` as its first parameter.
- Never store a `context.Context` in a struct field, and never pass `nil` — `context.TODO()` in
  non-test code is a lint failure.
- `context.Value` carries only request-scoped identity and the request logger, with unexported key
  types. It is not a way to pass parameters.
- **Respect cancellation everywhere.** A goroutine that outlives its request must be deliberate,
  bounded, and have its own timeout — the async usage writer is the only such case, and it uses a
  detached context on purpose with that reason documented in code.
- Do not create a timeout that is longer than the parent's remaining budget; derive, do not
  replace.

## 6. Concurrency

- Prefer no concurrency. Add it when there is a measured reason.
- Every goroutine has: a documented owner, a stop condition, and an exit path on context
  cancellation. A goroutine started without knowing how it ends is a leak.
- Use `sync/atomic` or a mutex for shared state, and keep the critical section small. Never hold a
  lock across I/O.
- The registry snapshot is read via `atomic.Pointer` and never mutated after publication — copy on
  write, always.
- Channels for ownership transfer, mutexes for protecting state. Unbuffered channels between
  request-scoped goroutines need a `select` on `ctx.Done()`.
- All tests run with `-race`. A race is a bug, never a flake.
- `time.Sleep` is banned outside tests of the sleeping mechanism itself. Use timers, tickers, and
  the injected clock.

## 7. Determinism and injection

Anything non-deterministic is injected, because untestable code is unverifiable code:

| Dependency | Interface | Why |
|------------|-----------|-----|
| Time | `Clock` (`Now`, `Since`, `NewTimer`, `After`) | Breaker windows, backoff, TTLs, rate limits |
| Randomness | `rand.Source` / a seeded generator | Jitter, weighted selection |
| ID generation | `IDGen` | Request IDs, key IDs |
| Outbound HTTP | `*http.Client` from the shared factory | Timeouts, SSRF guard, no bypass |
| Storage | Repository interfaces | Fakes in unit tests, real in integration |

Never call `time.Now()`, `rand.Float64()`, or `uuid.New()` directly in a package that has a `Clock`,
random source, or `IDGen` available. This is checked in review and, where feasible, by lint.

## 8. HTTP

- `net/http` with the stdlib `ServeMux` route patterns. No web framework.
- Handlers: decode → validate → delegate → render. Business logic lives below the handler.
- Middleware order is a **security property** and is asserted by a test:
  request ID → recover → limits/timeout → logging → auth → rate limit → handler. Size limits before
  parsing; auth before routing; rate limits before provider work.
- Always `defer resp.Body.Close()`, and always drain or explicitly discard the body so connections
  are reused.
- Read response bodies through a byte-capped reader. An unbounded `io.ReadAll` on an upstream
  response is a memory-exhaustion bug.
- Set explicit timeouts on every client and server. A missing `ReadHeaderTimeout` is a Slowloris
  vector.
- Streaming writes flush explicitly and check for client disconnection; never buffer a whole
  streamed response.

## 9. JSON

- Explicit struct tags on every field. No reliance on default field names.
- Pointer scalars where "absent" differs from "zero" (`*float64` for `temperature`).
- `omitempty` only when omission is the correct wire behavior — not to tidy output.
- Decode with `DisallowUnknownFields` on client input (a documented deviation from OpenAI, so a
  client typo fails loudly) and bound the decode depth and size.
- Never `map[string]any` for a documented shape. Use a type.
- Never `json.Marshal` a struct that contains a secret. `Secret` types marshal to `[REDACTED]`.

## 10. Configuration

- One package (`internal/config`) reads the environment. Everywhere else receives typed values.
- Precedence: defaults → file → environment → flags. Validation is fail-fast at startup and the
  error names the field and the constraint.
- Every variable is prefixed `INFERROUTE_`, documented in the env table, and present in
  `.env.example` with a safe placeholder.
- Secrets are `Secret`, never `string`. They are read from the environment or a file reference,
  never from a command-line flag (process tables leak).
- Production-unsafe configurations are **refused at startup**, not warned about.

## 11. SQL and data access

- Hand-written SQL, no ORM. Queries live in the repository package that owns them, as named
  constants.
- **Parameterized queries only.** Building SQL with `fmt.Sprintf` is a lint failure; there is no
  exception for "internal" values.
- Every query has a name used in metrics and logs, and a supporting index verified by `EXPLAIN`.
- Explicit column lists — never `SELECT *` — so a schema addition cannot silently change behavior.
- `timestamptz` everywhere, UTC. `numeric` for money, never `float`.
- Migrations are forward-only, append-only, and reviewed as carefully as code. Expand/contract for
  anything a running instance might see.
- Transactions are short and never wrap a provider call.

## 12. Redis

- Every key is produced by a constructor in `internal/store/redis/keys.go`. Nothing else builds a
  key string. The set of prefixes is an approved allow-list with a test.
- **Every write sets a TTL.** A key without an expiry is a leak.
- Redis is ephemeral shared state, never a system of record. Anything that must survive a `FLUSHALL`
  belongs in PostgreSQL.
- Multi-step read-modify-write is a single Lua script via `EVALSHA` with an `EVAL` fallback on
  `NOSCRIPT`.
- Every Redis call has a timeout and a documented behavior when Redis is unavailable, and that path
  is tested.
- No distributed locks. If a design seems to need one, the design is wrong.

## 13. Logging, metrics, tracing

The full contract is in [OBSERVABILITY.md](OBSERVABILITY.md). The coding rules:

- `slog` with the request-scoped logger from context. No `fmt.Println`, no `log.Printf`.
- Structured attributes, never formatted strings: `slog.Int("attempts", n)`, not
  `fmt.Sprintf("attempts=%d", n)`.
- Levels: `error` = we must act; `warn` = degraded but handled; `info` = the canonical request line
  and lifecycle events; `debug` = diagnostics. **A client `4xx` is `info`.**
- Never log a credential, prompt, completion, raw request body, or full `Authorization` header. Not
  even at `debug`. The redaction canary test enforces this.
- Metric and label names come from the documented catalogue. Label *values* come only from our own
  enums or the registry — never from client input.
- One span per meaningful operation, with the documented name. No content in span attributes.

## 14. Tests

Full policy in [TESTING_STRATEGY.md](TESTING_STRATEGY.md). The mechanical rules:

- `TestType_Method_Scenario`, table-driven, `t.Parallel()` by default, subtests named in
  `snake_case`.
- Fakes over mocks; no mocking framework.
- Never sleep to synchronize; use the injected clock, channels, or `t.Cleanup`.
- No network access in unit or integration tests. Integration tests use containers for our own
  dependencies only.
- `t.Skip` requires a tracked task ID in the message.
- Assert on behavior and on the documented contract, not on log output or internal call counts.

## 15. TypeScript / Next.js (Phase 11)

Deliberately brief — the dashboard is not started, and detail written now would be invented. The
constraints that already hold:

- TypeScript `strict`, no `any` (use `unknown` and narrow), ESLint + Prettier in CI.
- The dashboard is a **client of the admin API**. It never talks to PostgreSQL or Redis, and it
  never holds business logic that belongs in the gateway.
- Generated types from the admin API schema; no hand-maintained duplicates of server types.
- Server-side rendering for data fetching where practical; no admin credential ever reaches the
  browser bundle.
- `npm ci` with a committed lockfile; the same Node version in CI and in the container image.

## 16. Prohibited

| Prohibited | Reason |
|-----------|--------|
| A second implementation of something that exists | The duplication rule. Extend or replace, then delete the old one. |
| `utils` / `common` / `helpers` packages | Dumping grounds; import cycles follow. |
| `interface{}` / `any` for a documented shape | Loses the contract and the compiler's help. |
| String-concatenated SQL | Injection, immediately. |
| `time.Sleep` in production code or as test synchronization | Non-determinism and flakes. |
| Ignoring an error without a stated reason | Silent failure is the worst failure. |
| Logging a secret, prompt, or completion | Security and privacy requirement. |
| Client input as a metric label | Unbounded cardinality kills Prometheus. |
| `InsecureSkipVerify`, or an HTTP client built outside the factory | Bypasses TLS verification and the SSRF guard. |
| An untracked `TODO` / `FIXME` | Invisible work. Reference a task ID or fix it. |
| Commented-out code | Version control already remembers it. |
| A `DONE` task with a failing test | Definition of Done violation. |
| A retry loop inside a provider adapter | Retries belong to the reliability layer; nested retries multiply. |
| A new dependency without justification | Supply-chain surface and long-term maintenance. |
