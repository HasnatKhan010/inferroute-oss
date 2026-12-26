// Command gateway is the InferRoute inference gateway.
//
// It validates configuration and serves separate public and operational listeners.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"inferroute/internal/api"
	"inferroute/internal/api/middleware"
	"inferroute/internal/config"
	"inferroute/internal/gateway"
	"inferroute/internal/observability"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

// Build metadata, injected at link time by the Makefile with -ldflags -X. The defaults
// are what an unstamped `go build` or `go run` produces, and they say so rather than
// pretending to be a release.
var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "gateway: %v\n", err)
		os.Exit(1)
	}
}

// run is everything main would otherwise do. main is left with argument passing and the
// exit code only, because logic in main cannot be tested (ADR-0008: cmd/ is wiring only).
func run(args []string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runWithConfig(ctx, args, stdout, stderr, config.Options{})
}

func runWithConfig(ctx context.Context, args []string, stdout, _ io.Writer, opts config.Options) error {
	opts.Args = args
	loaded, err := config.Load(ctx, opts)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	if loaded.Help {
		if _, writeErr := io.WriteString(stdout, config.Help()); writeErr != nil {
			return fmt.Errorf("write help: %w", writeErr)
		}
		return nil
	}
	if loaded.Version {
		if _, writeErr := fmt.Fprintln(stdout, buildInfo()); writeErr != nil {
			return fmt.Errorf("write version: %w", writeErr)
		}
		return nil
	}
	if loaded.CheckConfig {
		if _, writeErr := fmt.Fprintln(stdout, "configuration valid"); writeErr != nil {
			return fmt.Errorf("write configuration result: %w", writeErr)
		}
		return nil
	}

	now := time.Now //nolint:forbidigo // Composition root supplies the real clock; components receive it as a dependency.
	logger, err := observability.New(&loaded.Config, stdout, now)
	if err != nil {
		return err
	}
	if loaded.Config.Env == "production" && !loaded.Config.AssumeTLSTerminated {
		logger.Slog().WarnContext(ctx, "TLS termination not acknowledged")
	}
	metrics, err := observability.NewMetrics(observability.BuildInfo{
		Version: version, Commit: commit, GoVersion: runtime.Version(),
	}, now())
	if err != nil {
		return fmt.Errorf("initialize metrics: %w", err)
	}
	readiness := &observability.Readiness{}
	readiness.Set("config", observability.CheckOK)
	models := gateway.NewStaticModels()
	readiness.Set("registry", observability.CheckOK)
	internal, err := api.NewInternalRouter(metrics, loaded.Config.EnablePprof)
	if err != nil {
		return err
	}
	public := middleware.RequestIDMiddleware(loaded.Config.TrustInboundRequestID, middleware.UUIDv7(now, rand.Reader), logger.Slog(),
		middleware.RecoverMiddleware(metrics, logger.Slog(), api.NewPublicRouter(readiness, &loaded.Config, models)))
	server, err := api.NewServer(&loaded.Config, api.ServerDeps{
		Public: public, Internal: internal,
		Readiness: readiness, Logger: logger.Slog(),
	})
	if err != nil {
		return err
	}
	return server.Run(ctx)
}

// buildInfo renders the injected build metadata alongside the toolchain and target that
// produced the binary, which is the first thing anyone needs when a deployed build
// misbehaves.
func buildInfo() string {
	return fmt.Sprintf("inferroute %s (commit %s, built %s, %s %s/%s)",
		version, commit, buildDate, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
