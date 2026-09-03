//nolint:goconst // CLI contract tests retain literal public flags instead of sharing implementation constants.
package main

import (
	"bytes"
	"errors"
	"inferroute/internal/config"
	"strings"
	"testing"
)

func TestRun_Version_PrintsBuildInfoAndSucceeds(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-version"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-version) = %v, want nil", err)
	}

	got := stdout.String()
	for _, want := range []string{"inferroute", version, commit, buildDate} {
		if !strings.Contains(got, want) {
			t.Errorf("version output %q does not contain %q", got, want)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRun_Serve_ReportsThatServingIsNotImplemented(t *testing.T) {
	t.Parallel()

	// No listener exists yet (IR-013). The contract asserted here is that asking the
	// process to serve fails loudly rather than exiting zero without serving.
	var stdout, stderr bytes.Buffer
	err := runWithConfig(nil, &stdout, &stderr, noEnvironment())

	if !errors.Is(err, errNoListener) {
		t.Fatalf("run(nil) = %v, want errNoListener", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
	}
}

func noEnvironment() config.Options {
	return config.Options{LookupEnv: func(string) (string, bool) { return "", false }}
}

func TestRunConfiguration(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, want string
		args       []string
		wantErr    bool
	}{
		{"check defaults", "configuration valid\n", []string{"-check-config"}, false},
		{"help", "Usage: gateway", []string{"-help"}, false},
		{"invalid", "", []string{"-check-config", "-request-timeout=secret-canary"}, true},
		{"unsafe", "", []string{"-env=production", "-enable-fake-provider"}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			err := runWithConfig(tt.args, &stdout, &stderr, noEnvironment())
			if (err != nil) != tt.wantErr || !strings.Contains(stdout.String(), tt.want) || stderr.Len() != 0 {
				t.Fatalf("run = %v, stdout %q, stderr %q", err, stdout.String(), stderr.String())
			}
			if err != nil && strings.Contains(err.Error(), "secret-canary") {
				t.Fatal("raw argument leaked")
			}
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("output unavailable") }

func TestRunOutputFailures(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"-version", "-help", "-check-config"} {
		if err := runWithConfig([]string{arg}, brokenWriter{}, brokenWriter{}, noEnvironment()); err == nil {
			t.Fatalf("%s ignored output failure", arg)
		}
	}
}

func TestRun_Args_RejectsBadInput(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"unknown_flag":         {"-nope"},
		"positional_argument":  {"serve"},
		"argument_after_flags": {"-version", "extra"},
	}

	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			if err := run(args, &stdout, &stderr); err == nil {
				t.Fatalf("run(%q) = nil, want an error", args)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
		})
	}
}
