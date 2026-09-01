// Command gateway is the InferRoute inference gateway.
//
// Today it reports build information and nothing else. Configuration loading (IR-011),
// structured logging (IR-012), and the HTTP listeners (IR-013) are separate tasks, so
// starting the process without a listener returns an error and exits non-zero rather
// than zero: a process that exits successfully without serving looks healthy to a
// supervisor, and a false healthy signal is exactly the class of defect this project
// treats as unacceptable.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
)

// Build metadata, injected at link time by the Makefile with -ldflags -X. The defaults
// are what an unstamped `go build` or `go run` produces, and they say so rather than
// pretending to be a release.
var (
	version   = "dev"
	commit    = "unknown"
	buildDate = "unknown"
)

// errNoListener is returned by run when the process is asked to serve. It is a sentinel
// so a test can assert on the behavior instead of on message text (CODING_STANDARDS §4).
var errNoListener = errors.New("serving is not implemented yet: the HTTP listeners are IR-013")

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "gateway: %v\n", err)
		os.Exit(1)
	}
}

// run is everything main would otherwise do. main is left with argument passing and the
// exit code only, because logic in main cannot be tested (ADR-0008: cmd/ is wiring only).
func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gateway", flag.ContinueOnError)
	fs.SetOutput(stderr)
	showVersion := fs.Bool("version", false, "print build information and exit")

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	if *showVersion {
		if _, err := fmt.Fprintln(stdout, buildInfo()); err != nil {
			return fmt.Errorf("write version: %w", err)
		}
		return nil
	}

	return errNoListener
}

// buildInfo renders the injected build metadata alongside the toolchain and target that
// produced the binary, which is the first thing anyone needs when a deployed build
// misbehaves.
func buildInfo() string {
	return fmt.Sprintf("inferroute %s (commit %s, built %s, %s %s/%s)",
		version, commit, buildDate, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
