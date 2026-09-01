package main

import (
	"bytes"
	"errors"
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
	err := run(nil, &stdout, &stderr)

	if !errors.Is(err, errNoListener) {
		t.Fatalf("run(nil) = %v, want errNoListener", err)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty", stdout.String())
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
