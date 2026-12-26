# Contributing to InferRoute

Start with the [quickstart](README.md#running-it). You can test the gateway locally without a provider key.

## Choose a contribution

- [Browse good first issues](https://github.com/HasnatKhan010/inferroute-oss/issues?q=is%3Aissue%20is%3Aopen%20label%3A%22good%20first%20issue%22). Comment with your approach before starting so people can coordinate.
- [Report a bug](https://github.com/HasnatKhan010/inferroute-oss/issues/new?template=bug_report.md) with your OS, Go version, reproduction steps, and expected and actual results. Remove secrets and request content.
- For vulnerabilities, follow the [private reporting process](SECURITY.md).

## Send a pull request

1. Read [AGENTS.md](AGENTS.md) and [CLAUDE.md](CLAUDE.md). Find the issue's ID in the [tracker](docs/TASKS.md) and read its [scope](docs/IMPLEMENTATION_PLAN.md). If the issue needs a task ID, ask the maintainer to add one before editing.
2. Fork the repository, clone your fork, and create a branch from current main. Use your own Git identity.
3. Mark the task in progress and keep the diff focused. For a docs fix, rerun the affected example and check links with `go run ./tools/docscheck` and `git diff --check`. Follow the [testing strategy](docs/TESTING_STRATEGY.md) for code changes.
4. Record the results and any limitations in the tracker. Follow the [definition of done](docs/DEFINITION_OF_DONE.md) before marking work complete.
5. Open a PR from your fork into `HasnatKhan010/inferroute-oss:main`. Link the issue, fill out the template, and explain how you verified your change. The maintainer reviews the PR and CI results.

Please follow the [code of conduct](CODE_OF_CONDUCT.md) in all project spaces.
