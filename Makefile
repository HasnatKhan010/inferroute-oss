# InferRoute — the developer and CI entry points.
#
# CI runs these same targets, so a green `make lint test` locally is a green CI run. That is
# the point of this file: one definition of each command, rather than a README paragraph that
# drifts away from the workflow file.
#
# Requires Go (versions in docs/deployment/local.md §1) and a POSIX shell. GNU Make on Windows
# uses sh.exe when it is on PATH, which it is under Git Bash.

# Pinned deliberately. A floating linter version turns an unrelated commit red the day the
# linter adds a check — docs/operations/troubleshooting.md calls this out as version drift.
GOLANGCI_LINT_VERSION := v2.13.2
GOVULNCHECK_VERSION := v1.7.0
GITLEAKS_VERSION := v8.30.1

GO ?= go

# `go install` writes to GOBIN, or to GOPATH/bin when GOBIN is unset. Resolve that here
# instead of trusting PATH: a tool that is installed but not on PATH must not make `make lint`
# quietly succeed without linting.
GOBIN := $(shell $(GO) env GOBIN)
ifeq ($(strip $(GOBIN)),)
GOBIN := $(shell $(GO) env GOPATH)/bin
endif
GOLANGCI_LINT := $(GOBIN)/golangci-lint
GOVULNCHECK := $(GOBIN)/govulncheck
GITLEAKS := $(GOBIN)/gitleaks

BIN_DIR := bin
COVERAGE_PROFILE := coverage.out
COVERAGE_HTML := coverage.html

# Build metadata injected into cmd/gateway. BUILD_DATE is the commit date rather than the wall
# clock, so building the same commit twice produces the same binary.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILD_DATE ?= $(shell git show -s --format=%cI HEAD 2>/dev/null || echo unknown)

LDFLAGS := -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(BUILD_DATE)

.DEFAULT_GOAL := help
.PHONY: help build test test-integration test-all lint fmt docs-check run cover coverage-check security security-tools tools clean

help:
	@echo "InferRoute:"
	@echo "  make build       compile ./cmd/... into ./$(BIN_DIR), stamped with version and commit"
	@echo "  make test        unit tests: -race -short, order shuffled"
	@echo "  make test-integration  in-process integration tests with no external network"
	@echo "  make test-all    unit and in-process integration tests"
	@echo "  make lint        golangci-lint (includes go vet) and the gofumpt format check"
	@echo "  make fmt         apply gofumpt"
	@echo "  make docs-check  documentation links, IDs, and repeated contract values"
	@echo "  make run         run the gateway from source"
	@echo "  make cover       coverage profile, total, and $(COVERAGE_HTML)"
	@echo "  make coverage-check  verify existing coverage.out against documented floors"
	@echo "  make security    pinned vulnerability and Git-history secret scans"
	@echo "  make tools       install the pinned golangci-lint $(GOLANGCI_LINT_VERSION) into $(GOBIN)"
	@echo "  make clean       remove build and coverage artifacts"
	@echo
	@echo "'make run' serves public :8080 and internal :9464; the static registry makes /ready return 200."

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/ ./cmd/...

# -shuffle=on because docs/TESTING_STRATEGY.md forbids tests that depend on execution order,
# and the only way to keep that true is to break the order on every run.
test:
	$(GO) test -race -short -shuffle=on ./...

test-integration:
	$(GO) test -race -shuffle=on ./test/integration/...

test-all: test

# One command, three checks: `golangci-lint run` includes the govet linter and reports the
# enabled formatters as findings, so go vet and the gofumpt check each run exactly once. A
# separate `go vet` or `gofumpt -l` step here would be a second way to do the same thing, and
# the two would eventually disagree. `make fmt` is what fixes what this reports.
lint: tools
	$(GOLANGCI_LINT) run

fmt: tools
	$(GOLANGCI_LINT) fmt

# The checker is a repository tool rather than a shipped binary, so it runs from source:
# `go run` keeps the pinned Go toolchain as the only prerequisite, and there is no stale
# copy in $(BIN_DIR) to explain away when it disagrees with the tree.
docs-check:
	$(GO) run ./tools/docscheck

run:
	$(GO) run ./cmd/gateway

# Writes the HTML rather than opening a browser, so this target behaves identically on a
# developer machine and in CI.
cover:
	$(GO) test -race -covermode=atomic -coverprofile=$(COVERAGE_PROFILE) ./...
	$(GO) tool cover -func=$(COVERAGE_PROFILE) | tail -n 1
	$(GO) tool cover -html=$(COVERAGE_PROFILE) -o $(COVERAGE_HTML)
	$(MAKE) coverage-check
	@echo "coverage report: $(COVERAGE_HTML)"

coverage-check:
	$(GO) run ./tools/covercheck < $(COVERAGE_PROFILE)

security: security-tools
	$(GOVULNCHECK) ./...
	$(GITLEAKS) git . --redact --no-banner

security-tools:
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	$(GO) install github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

clean:
	$(GO) clean
	rm -rf $(BIN_DIR) $(COVERAGE_PROFILE) $(COVERAGE_HTML)
